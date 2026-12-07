// SPDX-License-Identifier: AGPL-3.0-only

package stream

import (
	"context"
	"sync"
	"time"
)

// Defaults of the zero fields of HubOptions.
const (
	DefaultMaxPerAccount = 8
	DefaultMaxTotal      = 1000
	DefaultBuffer        = 64
	// DefaultChangeInterval is the shortest time between two KindStatusChanged signals of one
	// status that a Hub delivers.
	DefaultChangeInterval = 2 * time.Second
)

// HubOptions bound a Hub. Zero fields take the defaults above.
type HubOptions struct {
	// MaxPerAccount is the number of subscriptions one account may hold open at once (tabs and
	// devices). A new one past it ends the account's oldest: a client that left may hold a slot
	// until its request is seen to end, and the client that connects now is the one that is there.
	MaxPerAccount int
	// MaxTotal is the number of subscriptions the process holds open at once.
	MaxTotal int
	// Buffer is the number of signals a subscription holds before its subscriber reads them.
	// A subscription whose buffer is full when a signal arrives ends, so that one slow
	// subscriber never delays the others or the publisher.
	Buffer int
	// ChangeInterval is the shortest time between two KindStatusChanged signals of one status
	// that the Hub delivers: it delivers the first at once, holds those that follow within the
	// interval, and delivers the last of them when the interval ends, so that a status that many
	// react to makes each stream read it again at most once an interval.
	ChangeInterval time.Duration
}

// Hub is the in-process broker: it implements Publisher and Subscriber for the subscribers of
// one process. A signal published in another process (another web replica, or a worker that
// processes the inbox) never reaches it. It is safe for concurrent use.
type Hub struct {
	o HubOptions

	mu   sync.Mutex
	subs map[*subscription]struct{}
	// accounts holds the account subscriptions, byAccount them and the timeline subscriptions by
	// account, byTimeline the timeline subscriptions by timeline, and byRoom the room
	// subscriptions by room.
	accounts   map[*subscription]struct{}
	byAccount  map[string]map[*subscription]struct{}
	byTimeline map[string]map[*subscription]struct{}
	byRoom     map[string]map[*subscription]struct{}
	// opened numbers the subscriptions in the order they opened.
	opened uint64
	closed bool
	// changes holds the statuses whose KindStatusChanged signal was delivered within the last
	// ChangeInterval, and changeSeq numbers the deliveries.
	changes   map[string]*heldChange
	changeSeq uint64
}

// heldChange is a status whose KindStatusChanged signal was delivered within the last
// ChangeInterval: timer ends the interval, and next, when held, is the signal to deliver then.
type heldChange struct {
	timer *time.Timer
	next  *Event
}

var (
	_ Publisher          = (*Hub)(nil)
	_ Subscriber         = (*Hub)(nil)
	_ RoomSubscriber     = (*Hub)(nil)
	_ TimelineSubscriber = (*Hub)(nil)
)

// NewHub returns an empty Hub bounded by o.
func NewHub(o HubOptions) *Hub {
	if o.MaxPerAccount <= 0 {
		o.MaxPerAccount = DefaultMaxPerAccount
	}
	if o.MaxTotal <= 0 {
		o.MaxTotal = DefaultMaxTotal
	}
	if o.Buffer <= 0 {
		o.Buffer = DefaultBuffer
	}
	if o.ChangeInterval <= 0 {
		o.ChangeInterval = DefaultChangeInterval
	}
	return &Hub{
		o: o, subs: map[*subscription]struct{}{}, accounts: map[*subscription]struct{}{},
		byAccount: map[string]map[*subscription]struct{}{}, byTimeline: map[string]map[*subscription]struct{}{},
		byRoom: map[string]map[*subscription]struct{}{}, changes: map[string]*heldChange{},
	}
}

// Subscribe implements Subscriber. A Hub is always ready, so it waits for nothing.
func (h *Hub) Subscribe(ctx context.Context, accountID string) (Subscription, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrClosed
	}
	if !h.roomForAccountLocked(accountID) {
		return nil, ErrTooManySubscriptions
	}
	h.opened++
	s := &subscription{hub: h, accountID: accountID, opened: h.opened, events: make(chan Event, h.o.Buffer), done: make(chan struct{})}
	h.subs[s] = struct{}{}
	h.accounts[s] = struct{}{}
	add(h.byAccount, accountID, s)
	return s, nil
}

// SubscribeTimeline implements TimelineSubscriber. A Hub is always ready, so it waits for
// nothing.
func (h *Hub) SubscribeTimeline(ctx context.Context, accountID string, t Timeline) (Subscription, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrClosed
	}
	if !h.roomForAccountLocked(accountID) {
		return nil, ErrTooManySubscriptions
	}
	h.opened++
	s := &subscription{hub: h, accountID: accountID, timeline: t, opened: h.opened, events: make(chan Event, h.o.Buffer), done: make(chan struct{})}
	h.subs[s] = struct{}{}
	add(h.byAccount, accountID, s)
	add(h.byTimeline, string(t), s)
	return s, nil
}

// SubscribeRoom implements RoomSubscriber. A Hub is always ready, so it waits for nothing.
func (h *Hub) SubscribeRoom(ctx context.Context, roomID, session string) (Subscription, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrClosed
	}
	if len(h.subs) >= h.o.MaxTotal {
		return nil, ErrTooManySubscriptions
	}
	s := &subscription{hub: h, roomID: roomID, session: session, events: make(chan Event, h.o.Buffer), done: make(chan struct{})}
	h.subs[s] = struct{}{}
	add(h.byRoom, roomID, s)
	return s, nil
}

// roomForAccountLocked makes room for a new subscription of accountID, ending the account's oldest
// ones past MaxPerAccount, and reports false when the process holds MaxTotal; h.mu is held.
func (h *Hub) roomForAccountLocked(accountID string) bool {
	for len(h.byAccount[accountID]) >= h.o.MaxPerAccount {
		var oldest *subscription
		for s := range h.byAccount[accountID] {
			if oldest == nil || s.opened < oldest.opened {
				oldest = s
			}
		}
		h.removeLocked(oldest)
	}
	return len(h.subs) < h.o.MaxTotal
}

// add adds s to the set of key in m.
func add(m map[string]map[*subscription]struct{}, key string, s *subscription) {
	if m[key] == nil {
		m[key] = map[*subscription]struct{}{}
	}
	m[key][s] = struct{}{}
}

// remove removes s from the set of key in m, and the set once it is empty.
func remove(m map[string]map[*subscription]struct{}, key string, s *subscription) {
	if set := m[key]; set != nil {
		delete(set, s)
		if len(set) == 0 {
			delete(m, key)
		}
	}
}

// Publish implements Publisher. A signal of KindNotifications, KindNotificationsRead, or
// KindConversation goes to the account subscriptions of its account, one of KindHomeEntry or
// KindAnnouncement to every account subscription, one of KindPublicEntry to the timeline subscriptions of the timelines it names,
// one of KindStatusDeleted, KindStatusChanged, and one of KindStatusEdited without AccountID, to every account and timeline subscription
// (one of KindStatusEdited with AccountID to the account subscriptions of AccountID), and a voice signal to the subscriptions of its room. An internal signal (Kind.IsInternal) goes
// to none. A KindStatusChanged signal is coalesced per status (HubOptions.ChangeInterval).
func (h *Hub) Publish(e Event) {
	if e.Kind.IsInternal() {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if e.Kind == KindStatusChanged {
		h.changeLocked(e)
		return
	}
	h.publishLocked(e)
}

// changeLocked delivers the KindStatusChanged signal e at once when no signal of its status was
// delivered within the last ChangeInterval, and holds it otherwise, in place of any held before,
// until the interval ends; h.mu is held.
func (h *Hub) changeLocked(e Event) {
	if h.closed || (len(h.accounts) == 0 && len(h.byTimeline) == 0) {
		return // no subscription to deliver to, as in a process that only publishes
	}
	if held, ok := h.changes[e.EntryID]; ok {
		held.next = &e
		return
	}
	held := &heldChange{}
	h.changes[e.EntryID] = held
	h.deliverChangeLocked(held, e)
}

// deliverChangeLocked delivers the KindStatusChanged signal e, numbered, and starts the interval
// of held, at whose end the signal held meanwhile is delivered; h.mu is held.
func (h *Hub) deliverChangeLocked(held *heldChange, e Event) {
	h.changeSeq++
	e.ChangeSeq = h.changeSeq
	h.publishLocked(e)
	held.timer = time.AfterFunc(h.o.ChangeInterval, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.changes[e.EntryID] != held {
			return // the Hub closed
		}
		if held.next == nil {
			delete(h.changes, e.EntryID)
			return
		}
		next := *held.next
		held.next = nil
		h.deliverChangeLocked(held, next)
	})
}

// publishLocked hands e to the subscriptions it goes to; h.mu is held.
func (h *Hub) publishLocked(e Event) {
	switch {
	case e.Kind == KindNotifications, e.Kind == KindNotificationsRead, e.Kind == KindConversation:
		h.deliverLocked(h.byAccount[e.AccountID], e)
	case e.Kind == KindPublicEntry:
		if e.OnLocal {
			h.deliverLocked(h.byTimeline[string(TimelineLocal)], e)
		}
		if e.OnFederated {
			h.deliverLocked(h.byTimeline[string(TimelineFederated)], e)
		}
	case e.Kind.IsVoice():
		h.deliverLocked(h.byRoom[e.RoomID], e)
	case e.Kind == KindStatusEdited && e.AccountID != "":
		h.deliverLocked(h.byAccount[e.AccountID], e)
	case e.Kind == KindStatusDeleted, e.Kind == KindStatusEdited, e.Kind == KindStatusChanged:
		h.deliverLocked(h.accounts, e)
		for _, subs := range h.byTimeline {
			h.deliverLocked(subs, e)
		}
	default:
		h.deliverLocked(h.accounts, e)
	}
}

// deliverLocked hands e to the subscriptions of targets that want it; h.mu is held.
func (h *Hub) deliverLocked(targets map[*subscription]struct{}, e Event) {
	for s := range targets {
		if !s.wants(e) {
			continue
		}
		select {
		case s.events <- e:
		default:
			h.removeLocked(s) // the subscriber fell behind; it reconnects and reads again
		}
	}
}

// Len returns the number of open subscriptions.
func (h *Hub) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Close ends every subscription and refuses new ones, for a shutdown: the open streams return,
// so that the HTTP server's graceful shutdown does not wait for them.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for s := range h.subs {
		h.removeLocked(s)
	}
	for id, held := range h.changes {
		held.timer.Stop()
		delete(h.changes, id)
	}
}

// endAll ends every subscription but keeps accepting new ones, for a Relay whose listener
// broke: the open streams may have missed signals, so they end and their clients read again.
func (h *Hub) endAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		h.removeLocked(s)
	}
}

// removeLocked ends s; h.mu is held.
func (h *Hub) removeLocked(s *subscription) {
	if _, ok := h.subs[s]; !ok {
		return
	}
	delete(h.subs, s)
	switch {
	case s.roomID != "":
		remove(h.byRoom, s.roomID, s)
	case s.timeline != "":
		remove(h.byTimeline, string(s.timeline), s)
		remove(h.byAccount, s.accountID, s)
	default:
		delete(h.accounts, s)
		remove(h.byAccount, s.accountID, s)
	}
	close(s.done)
}

type subscription struct {
	hub *Hub
	// accountID is the account of an account or timeline subscription, timeline the timeline of
	// a timeline subscription, and roomID the room of a room subscription.
	accountID string
	timeline  Timeline
	roomID    string
	// session is the session of a room subscription.
	session string
	// opened is the order in which an account or timeline subscription opened (Hub.opened).
	opened uint64
	events chan Event
	done   chan struct{}
}

// wants reports whether a subscription takes a signal: a timeline subscription no notifications,
// direct messages, or edits for a mentioned account of its account, and a room subscription no voice signal for another session;
// a room subscription without a session (a media node's) takes the mute of every session.
func (s *subscription) wants(e Event) bool {
	switch e.Kind {
	case KindNotifications, KindNotificationsRead, KindConversation:
		return s.timeline == ""
	case KindStatusEdited:
		return e.AccountID == "" || s.timeline == ""
	case KindVoiceSignal:
		return e.To == "" || e.To == s.session
	case KindVoiceMute:
		return s.session == "" || e.SessionID == s.session
	}
	return true
}

func (s *subscription) Events() <-chan Event  { return s.events }
func (s *subscription) Done() <-chan struct{} { return s.done }

func (s *subscription) Close() {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	s.hub.removeLocked(s)
}
