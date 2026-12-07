// SPDX-License-Identifier: AGPL-3.0-only

package voice

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/domain/voice"
)

// The P2P signaling relay (ADR-0101 §4).
const (
	// MaxSignalSize bounds the session description and the candidates of a signal together, in
	// bytes.
	MaxSignalSize = 16 << 10
	// MaxSignalCandidates bounds the candidates of one signal.
	MaxSignalCandidates = 32
	// MessageTTL is how long a message for a session waits in the KeyValueStore for the
	// stream of its session: a message that no stream read in time is lost, and the clients
	// restart ICE.
	MessageTTL = 30 * time.Second
	// kvMessages keys the messages for the sessions by message ID.
	kvMessages = "voice.message"
)

// SignalLimit bounds the signals of each session (ADR-0101 §4).
var SignalLimit = kernel.Limit{Name: "voice.signals", Max: 40, Window: time.Second}

// SignalKind is the kind of a signal (ADR-0101 §4).
type SignalKind string

// The kinds of a signal.
const (
	SignalOffer     SignalKind = "offer"
	SignalAnswer    SignalKind = "answer"
	SignalCandidate SignalKind = "candidate"
	SignalRestart   SignalKind = "restart"
)

// Valid reports whether k is a known kind.
func (k SignalKind) Valid() bool {
	switch k {
	case SignalOffer, SignalAnswer, SignalCandidate, SignalRestart:
		return true
	}
	return false
}

// ErrInvalidSignal matches a *SignalError.
var ErrInvalidSignal = errors.New("voice: the signal is not relayed")

// SignalError reports a signal that the relay does not pass on (ADR-0101 §4), by the field of
// the request that is wrong: "kind", "to", "sdp", "candidate", or "candidates".
type SignalError struct {
	Field string
	Err   error
}

func (e *SignalError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("voice: the signal is not relayed: %s: %v", e.Field, e.Err)
	}
	return "voice: the signal is not relayed: " + e.Field
}

// Is makes errors.Is(err, ErrInvalidSignal) hold.
func (e *SignalError) Is(target error) bool { return target == ErrInvalidSignal }

func (e *SignalError) Unwrap() error { return e.Err }

// SignalInput is a signal from the session Session to the session To. A candidate carries
// exactly one of Candidate and Candidates (several gathered together, in order).
type SignalInput struct {
	Session    string
	To         string
	Kind       SignalKind
	SDP        string
	Candidate  string
	Candidates []string
}

// Signal is a signal as its receiver sees it: the session that sent it, and its content.
type Signal struct {
	From      string     `json:"from"`
	Kind      SignalKind `json:"kind"`
	SDP       string     `json:"sdp,omitempty"`
	Candidate string     `json:"candidate,omitempty"`
	// Candidates holds the candidates of a signal that was sent with several, in order.
	Candidates []string `json:"candidates,omitempty"`
}

// Message is a message for one session of a room, which waits in the KeyValueStore for the
// stream of the session: a signal.
type Message struct {
	Room   string  `json:"room"`
	To     string  `json:"to"`
	Signal *Signal `json:"signal,omitempty"`
}

// Signal relays a signal of P2P (ADR-0101 §4) from in.Session, the current live session of
// accountID in a room, to in.To, another live session of the room, when one of the two is a
// speaker. The session description of an offer or an answer has audio sections only and, from
// a participant who may not speak, receives only. It fails with ErrNotFound for a session that
// is not the account's, with a *SignalError for a signal that the relay does not pass on, and
// with a *kernel.RateLimitedError past SignalLimit.
func (s *Service) Signal(ctx context.Context, accountID, roomID string, in SignalInput) error {
	if err := s.enabled(); err != nil {
		return err
	}
	if err := checkSignal(in); err != nil {
		return err
	}
	from, err := s.liveSession(ctx, accountID, roomID, in.Session)
	if err != nil {
		return err
	}
	d, err := s.d.RateLimiter.Take(ctx, SignalLimit, in.Session)
	if err != nil {
		return err
	}
	if !d.Allowed {
		return &kernel.RateLimitedError{RetryAfter: d.RetryAfter}
	}
	v, err := s.view(ctx, roomID)
	if err != nil {
		return err
	}
	to, err := s.sessionParticipant(ctx, v, in.To)
	if err != nil {
		return err
	}
	if to.ParticipationID == from.ParticipationID {
		return &SignalError{Field: "to"}
	}
	for _, p := range v.Participants {
		if p.ParticipationID == from.ParticipationID {
			from = p
		}
	}
	// Two sessions connect when at least one of them is a speaker (ADR-0101 §4).
	if from.Role != voice.RoleSpeaker && to.Role != voice.RoleSpeaker {
		return &SignalError{Field: "to"}
	}
	if in.Kind == SignalOffer || in.Kind == SignalAnswer {
		mayPublish, err := s.mayPublish(ctx, v, from)
		if err != nil {
			return err
		}
		if err := voice.CheckSDP(in.SDP, mayPublish); err != nil {
			return &SignalError{Field: "sdp", Err: err}
		}
	}
	sig := Signal{From: in.Session, Kind: in.Kind, SDP: in.SDP, Candidate: in.Candidate, Candidates: in.Candidates}
	return s.send(ctx, Message{Room: roomID, To: in.To, Signal: &sig})
}

// checkSignal checks what a signal holds by itself.
func checkSignal(in SignalInput) error {
	size := len(in.SDP) + len(in.Candidate)
	for _, c := range in.Candidates {
		size += len(c)
	}
	switch {
	case !in.Kind.Valid():
		return &SignalError{Field: "kind"}
	case in.To == "":
		return &SignalError{Field: "to"}
	case size > MaxSignalSize:
		switch {
		case in.SDP != "":
			return &SignalError{Field: "sdp"}
		case in.Candidates != nil:
			return &SignalError{Field: "candidates"}
		}
		return &SignalError{Field: "candidate"}
	}
	describes := in.Kind == SignalOffer || in.Kind == SignalAnswer
	switch {
	case describes != (in.SDP != ""):
		// An offer and an answer carry a session description, and nothing else does.
		return &SignalError{Field: "sdp"}
	case in.Candidate != "" && in.Candidates != nil:
		return &SignalError{Field: "candidates"}
	case in.Candidates != nil && (in.Kind != SignalCandidate || len(in.Candidates) == 0 || len(in.Candidates) > MaxSignalCandidates):
		return &SignalError{Field: "candidates"}
	case (in.Kind == SignalCandidate) != (in.Candidate != "" || in.Candidates != nil):
		return &SignalError{Field: "candidate"}
	}
	if in.Candidate != "" {
		if err := voice.CheckCandidate(in.Candidate); err != nil {
			return &SignalError{Field: "candidate", Err: err}
		}
	}
	for _, c := range in.Candidates {
		if err := voice.CheckCandidate(c); err != nil {
			return &SignalError{Field: "candidates", Err: err}
		}
	}
	return nil
}

// sessionParticipant returns the participant of v whose current session is session and alive;
// a *SignalError for the field to otherwise.
func (s *Service) sessionParticipant(ctx context.Context, v RoomView, session string) (Participant, error) {
	b, err := s.d.Heartbeats.kv.Get(ctx, kvHeartbeats, session)
	if errors.Is(err, kernel.ErrKeyNotFound) {
		return Participant{}, &SignalError{Field: "to"}
	}
	if err != nil {
		return Participant{}, err
	}
	for _, p := range v.Participants {
		if p.ParticipationID != string(b) {
			continue
		}
		cur, err := s.d.Heartbeats.current(ctx, p.ParticipationID)
		if err != nil {
			return Participant{}, err
		}
		if cur != session {
			break
		}
		return p, nil
	}
	return Participant{}, &SignalError{Field: "to"}
}

// mayPublish reports whether a participant may send audio: a speaker, or one who may speak
// freely (ADR-0100 §4, ADR-0101 §4).
func (s *Service) mayPublish(ctx context.Context, v RoomView, p Participant) (bool, error) {
	if p.Role == voice.RoleSpeaker {
		return true, nil
	}
	viewer, m, err := s.viewer(ctx, p.AccountID)
	if err != nil {
		return false, err
	}
	f, err := s.facts(ctx, v, viewer, m)
	if err != nil {
		return false, err
	}
	return voice.CanSpeakFreely(policyRoom(v), viewer, f), nil
}

// send puts a message for a session in the KeyValueStore for MessageTTL and signals its ID, with
// the session it is for, to the streams of the room (ADR-0101 §4): only the stream of that
// session reads it.
func (s *Service) send(ctx context.Context, m Message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	id := rand.Text()
	if err := s.d.Heartbeats.kv.Set(ctx, kvMessages, id, b, MessageTTL); err != nil {
		return err
	}
	s.publish(stream.Event{Kind: stream.KindVoiceSignal, RoomID: m.Room, MessageID: id, To: m.To})
	return nil
}

// Message returns the message id when it is for the session of st; false for a message of
// another session, or one that is gone. The streams of this process share the reads.
func (s *Service) Message(ctx context.Context, st RoomStream, id string) (Message, bool, error) {
	m, ok, err := s.messages.get(ctx, id, func(ctx context.Context) ([]byte, error) {
		return s.d.Heartbeats.kv.Get(ctx, kvMessages, id)
	})
	if err != nil || !ok || m.Room != st.RoomID || m.To != st.Session {
		return Message{}, false, err
	}
	return m, true, nil
}

// messages keeps the messages that the streams of this process read, until they expire; one
// read of a message serves the streams that ask for it at once.
type messages struct {
	mu   sync.Mutex
	read map[string]cachedMessage
	// loading holds the reads in progress, which the streams that ask meanwhile wait for.
	loading map[string]*messageLoad
}

type messageLoad struct {
	done chan struct{}
	m    cachedMessage
	err  error
}

type cachedMessage struct {
	m       Message
	ok      bool
	expires time.Time
}

func newMessages() *messages {
	return &messages{read: map[string]cachedMessage{}, loading: map[string]*messageLoad{}}
}

func (c *messages) get(ctx context.Context, id string, read func(context.Context) ([]byte, error)) (Message, bool, error) {
	c.mu.Lock()
	l, waiting := c.loading[id]
	if !waiting {
		l = &messageLoad{done: make(chan struct{})}
		c.loading[id] = l
	}
	c.mu.Unlock()
	if waiting {
		select {
		case <-l.done:
			return l.m.m, l.m.ok, l.err
		case <-ctx.Done():
			return Message{}, false, ctx.Err()
		}
	}
	l.m, l.err = c.load(ctx, id, read)
	c.mu.Lock()
	delete(c.loading, id)
	c.mu.Unlock()
	close(l.done)
	return l.m.m, l.m.ok, l.err
}

func (c *messages) load(ctx context.Context, id string, read func(context.Context) ([]byte, error)) (cachedMessage, error) {
	now := time.Now()
	c.mu.Lock()
	if m, ok := c.read[id]; ok && now.Before(m.expires) {
		c.mu.Unlock()
		return m, nil
	}
	for k, m := range c.read {
		if !now.Before(m.expires) {
			delete(c.read, k)
		}
	}
	c.mu.Unlock()
	b, err := read(ctx)
	var m cachedMessage
	switch {
	case errors.Is(err, kernel.ErrKeyNotFound):
	case err != nil:
		return cachedMessage{}, err
	default:
		if err := json.Unmarshal(b, &m.m); err != nil {
			return cachedMessage{}, fmt.Errorf("decode the voice message %s: %w", id, err)
		}
		m.ok = true
	}
	m.expires = now.Add(MessageTTL)
	c.mu.Lock()
	c.read[id] = m
	c.mu.Unlock()
	return m, nil
}
