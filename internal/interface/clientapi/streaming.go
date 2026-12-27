// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/stream"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/internal/domain/timeline"
)

// Defaults of the streaming endpoint.
const (
	// DefaultStreamHeartbeat is how often an idle stream sends a comment line, which keeps
	// proxies from closing it and lets the server notice a client that has gone.
	DefaultStreamHeartbeat = 30 * time.Second
	// DefaultStreamWriteTimeout bounds each write to a stream, so that a client that stops
	// reading releases its stream.
	DefaultStreamWriteTimeout = 10 * time.Second
	// streamRetryAfter is the Retry-After, in seconds, of a stream refused because the broker
	// is unavailable or shutting down.
	streamRetryAfter = 5
	// streamRecentEntries is the number of home timeline entries a stream remembers having
	// sent, so that a signal that a cross-process broker delivers twice sends its entry once.
	streamRecentEntries = 512
)

// ProblemTypeTooManyStreams is the problem type of a stream refused because the user already
// holds as many open streams as the server allows.
const ProblemTypeTooManyStreams = "/api/v1/problems/too-many-streams"

// StreamConnections is the my.stream.connections metric (ADR-0055 §3): the open streams of
// this process, by the kind of stream: user, the streaming endpoint of the viewer's home
// timeline and notifications, and voice, the room streams of the voice chat (voice_stream.go).
var StreamConnections = kernel.Instrument{
	Name: "my.stream.connections", Unit: "{connection}", Description: "Open streams (Server-Sent Events) of this process, by kind.",
	LabelKeys: []string{labelStreamKind},
}

// StreamSignals is the my.stream.signals metric: the signals that the open streams of this
// process handled, each counted once its stream has written what it means to the client, or
// written nothing because it means nothing to the viewer, by the kind of stream as in
// StreamConnections.
var StreamSignals = kernel.Instrument{
	Name: "my.stream.signals", Unit: "{signal}", Description: "Signals that the open streams (Server-Sent Events) of this process handled, by kind.",
	LabelKeys: []string{labelStreamKind},
}

const (
	labelStreamKind = "my.stream.kind"
	streamKindUser  = "user"
)

// streamingPattern is the http.ServeMux pattern of the streaming endpoint.
const streamingPattern = "GET " + BasePath + "/streaming"

// HomeEntries tells whether a home timeline lists a new entry. *apptimeline.Service implements it.
type HomeEntries interface {
	HomeEntry(ctx context.Context, viewer appcontent.Viewer, id string, q apptimeline.Query) (apptimeline.Entry, bool, error)
}

// registerStreaming registers GET /streaming (operation streamEvents), which the strict server
// does not generate (ADR-0016), behind the same guard as the generated operations.
func (s *Server) registerStreaming(r Router) {
	handleStream(r, streamingPattern, s.guard(streamingPattern, http.HandlerFunc(s.serveStreaming)))
}

// serveStreaming serves GET /api/v1/streaming: a Server-Sent Events stream of the viewer's new
// home timeline entries (event update, data a Status, and event list_update for each list of the
// viewer whose timeline lists the entry, data its ID and the Status), notifications (event notification,
// data a Notification), conversations of the direct messages (event conversation, data a
// Conversation), announcements (event announcement, data an Announcement, and event
// announcement_removed, data its ID), the counts of the notification requests when they
// change (event notification_requests, data a NotificationRequestSummary), the reads of the
// notifications on a device (event notifications_read, data a NotificationsRead), the changes of the
// viewer's blocks and mutes (event relationship, data a Relationship) and of their mutes of
// domains (event domain_mute, data the domain and whether it is muted), the edits of the statuses that the viewer may see
// (event status_update, data a Status, or delete when a hide filter now matches it) and the changes of their
// reactions, counts, and link cards (event status_update), and the deletions of
// the statuses that the viewer may have seen (event delete, data the status's ID). The stream subscribes to the signals of stream.Subscriber and reads
// each change back through the use cases, as the viewer would see it in the home timeline or
// the notification list. It ends when the client goes, the subscription ends (the broker shuts
// down, the client fell behind, or the broker may have missed signals), a write times out, or
// the access token is no longer valid, which every heartbeat checks again. A broker that is
// unavailable or shutting down makes it a 503 with Retry-After.
func (s *Server) serveStreaming(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	v, ok := ViewerFrom(ctx)
	if !ok {
		s.responseError(w, r, errNoViewer)
		return
	}
	if s.o.Streams == nil {
		s.writeProblem(w, r, http.StatusServiceUnavailable, ProblemTypeBlank, s.localizer(r).ServerErrorsStreamingUnavailable(), "")
		return
	}
	sub, err := s.o.Streams.Subscribe(ctx, v.AccountID)
	if s.subscribeRefused(w, r, err) {
		return
	}
	defer sub.Close()
	defer s.home.register(v.AccountID)()
	defer s.deleted.register(v.AccountID)()
	defer s.edited.register(v.AccountID)()
	defer s.changed.register(v.AccountID)()
	defer s.shared.register(localContentViewer(v), timeline.FilterContextHome)()

	home, err := s.timelineQuery(ctx, &v, nil, nil, true)
	if err != nil {
		s.responseError(w, r, err)
		return
	}
	st := &streamState{
		s: s, w: w, rc: http.NewResponseController(w), viewer: v, home: home,
		sentEntries: newRecentIDs(streamRecentEntries), sentEdits: newRecentIDs(streamRecentEntries),
		// Notifications from the moment the stream opens; earlier ones are in the list.
		lastNotification: kernel.UUIDv7Floor(time.Now()),
	}
	if s.o.NotificationPolicies != nil {
		// The counts from the moment the stream opens; the client reads them with the list.
		sum, err := s.o.NotificationPolicies.RequestSummary(ctx, v.AccountID)
		if err != nil {
			s.responseError(w, r, err)
			return
		}
		st.requests = &sum
	}
	s.runStream(w, r, st, sub, streamKindUser, st.handle, nil)
}

// subscribeRefused answers a subscription that failed with err and reports true, or reports
// false for a nil err: a 429 for too many streams of the user, a 503 with Retry-After for a
// broker that is unavailable or shutting down, nothing for a client that went while the broker
// got ready, and the error otherwise.
func (s *Server) subscribeRefused(w http.ResponseWriter, r *http.Request, err error) bool {
	ctx := r.Context()
	switch {
	case err == nil:
		return false
	case errors.Is(err, stream.ErrTooManySubscriptions):
		l := s.localizer(r)
		s.writeProblem(w, r, http.StatusTooManyRequests, ProblemTypeTooManyStreams, l.ServerErrorsRateLimited(), l.ServerErrorsStreamingTooMany())
	case errors.Is(err, stream.ErrClosed), errors.Is(err, stream.ErrUnavailable):
		if errors.Is(err, stream.ErrUnavailable) {
			s.o.Logger.WarnContext(ctx, "streaming broker unavailable", slog.Any("error", err))
		}
		w.Header().Set("Retry-After", strconv.Itoa(streamRetryAfter))
		s.writeProblem(w, r, http.StatusServiceUnavailable, ProblemTypeBlank, s.localizer(r).ServerErrorsStreamingUnavailable(), "")
	case ctx.Err() != nil:
		// The client went while the broker got ready.
	default:
		s.responseError(w, r, err)
	}
	return true
}

// runStream serves the open subscription sub as the Server-Sent Events of st, counted in
// StreamConnections as kind: it hands each signal to handle, counted in StreamSignals once handle
// returns, and writes a heartbeat every
// StreamHeartbeat. It returns when the client goes, the subscription ends, handle fails, a
// write times out, or a heartbeat finds that the access token is no longer valid, that the
// server was closed, or that alive (nil for none) reports false.
func (s *Server) runStream(w http.ResponseWriter, r *http.Request, st *streamState, sub stream.Subscription, kind string,
	handle func(context.Context, stream.Event) error, alive func(context.Context) bool,
) {
	ctx := kernel.WithSharedConnections(r.Context())
	token, _, _ := bearerToken(r.Header)

	// The stream outlives the server's read timeout, which would otherwise end it.
	if err := st.rc.SetReadDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.responseError(w, r, err)
		return
	}
	labels := kernel.NewLabels(labelStreamKind, kind)
	s.streams.Add(ctx, 1, labels)
	defer s.streams.Add(context.WithoutCancel(ctx), -1, labels)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", cacheNoStore)
	h.Set("X-Accel-Buffering", "no") // nginx: do not buffer the stream
	w.WriteHeader(http.StatusOK)
	if st.write(": connected\n\n") != nil {
		return
	}

	heartbeat := s.o.StreamHeartbeat
	if heartbeat <= 0 {
		heartbeat = DefaultStreamHeartbeat
	}
	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	// The process checks the tokens of all its streams at once (streamMonitor) when it can; a
	// stream checks its own otherwise.
	var ended <-chan struct{}
	if s.monitor != nil {
		c := s.monitor.add(token)
		defer s.monitor.remove(c)
		ended = c.ended
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Done():
			return
		case <-ended:
			return // revoked, expired, the account became unusable, or the server was closed
		case <-ticker.C:
			if s.monitor == nil {
				if _, err := s.o.Authenticator.AuthenticateBearer(ctx, token); err != nil {
					return // revoked, expired, or the account became unusable
				}
				if s.streamClosed(ctx) {
					return // the server was closed (ADR-0088 §2)
				}
			}
			if alive != nil && !alive(ctx) {
				return
			}
			if st.write(": heartbeat\n\n") != nil {
				return
			}
		case e := <-sub.Events():
			err := handle(ctx, e)
			s.signals.Add(ctx, 1, labels)
			if err != nil {
				if !errors.Is(err, errStreamWrite) && ctx.Err() == nil {
					s.o.Logger.ErrorContext(ctx, "streaming", slog.String("account_id", st.viewer.AccountID), slog.Any("error", err))
				}
				return
			}
		}
	}
}

// streamClosed reports whether the service closure stops the open streams: guard refuses new
// ones, and every heartbeat ends an open one once the server is closed. A failed read keeps the
// stream; the next heartbeat reads again.
func (s *Server) streamClosed(ctx context.Context) bool {
	if s.o.Closures == nil {
		return false
	}
	c, err := s.o.Closures.Closure(ctx)
	return err == nil && !instance.ClosureAllows(c.CurrentState(), instance.ClosureStream)
}

// errStreamWrite reports a write to the client that failed: the client went or stopped reading.
var errStreamWrite = errors.New("clientapi: write to the stream")

// streamState is one open stream.
type streamState struct {
	s      *Server
	w      http.ResponseWriter
	rc     *http.ResponseController
	viewer Viewer
	// home selects the viewer's timeline languages.
	home apptimeline.Query
	// lastNotification is the ID of the last notification sent, or the floor of the time the
	// stream opened.
	lastNotification string
	// sentEntries holds the IDs of the home timeline entries recently sent.
	sentEntries *recentIDs
	// sentEdits holds the revisions of the edited statuses recently sent.
	sentEdits *recentIDs
	// requests is the last counts of the notification requests that the stream sent or read
	// when it opened; nil without NotificationPolicies.
	requests *notification.RequestSummary
}

// handle sends what signal e means for the viewer.
func (st *streamState) handle(ctx context.Context, e stream.Event) error {
	switch e.Kind {
	case stream.KindHomeEntry:
		// The streams of the accounts whose home timelines cannot list the entry skip it.
		batch, _ := st.s.o.HomeEntries.(homeAudienceBatch)
		if !st.s.home.mayList(ctx, batch, e, st.viewer.AccountID) {
			return nil
		}
		return st.homeEntry(ctx, e.EntryID)
	case stream.KindNotifications:
		if err := st.notifications(ctx); err != nil {
			return err
		}
		return st.notificationRequests(ctx)
	case stream.KindNotificationsRead:
		return st.notificationsRead(ctx, e.NotificationIDs)
	case stream.KindConversation:
		return st.conversation(ctx, e)
	case stream.KindBlock:
		return st.relationship(ctx, e, seesBlocks)
	case stream.KindMute:
		return st.relationship(ctx, e, seesMutes)
	case stream.KindDomainMute:
		return st.domainMute(ctx, e)
	case stream.KindAnnouncement:
		return st.announcement(ctx, e.AnnouncementID)
	case stream.KindStatusDeleted:
		return st.deleted(ctx, e)
	case stream.KindStatusEdited:
		return st.edited(ctx, e, timeline.FilterContextHome)
	case stream.KindStatusChanged:
		return st.changed(ctx, e, timeline.FilterContextHome)
	}
	return nil
}

// statusDeleted is the data of a delete event: the ID of the deleted status.
type statusDeleted struct {
	ID string `json:"id"`
}

// deleted sends the deletion of the status of e (event delete) when the viewer may have seen the
// status (DeletedAudience), which the streams of the process decide once together. A token
// without read:direct, which sees no direct post, gets no deletion of one. A cross-process broker
// may deliver the signal twice, and the client removes nothing the second time.
func (st *streamState) deleted(ctx context.Context, e stream.Event) error {
	da := st.s.o.DeletedAudience
	if da == nil || e.EntryID == "" || e.AuthorAccountID == "" {
		return nil
	}
	d := apptimeline.DeletedFrom(e)
	if d.Visibility == appcontent.VisibilityDirect && localContentViewer(st.viewer).DirectDenied {
		return nil
	}
	audience := func(ctx context.Context, ids []string) (map[string]bool, error) {
		return da.DeletedAudience(ctx, d, ids)
	}
	id := st.viewer.AccountID
	ok, err := st.s.deleted.decide(ctx, e.EntryID, id, audience)
	if errors.Is(err, errNotAsked) {
		// The stream opened after the decision: it decides for its viewer alone.
		var m map[string]bool
		m, err = audience(ctx, []string{id})
		ok = m[id]
	}
	if err != nil {
		return fmt.Errorf("the audience of the deleted status %s: %w", e.EntryID, err)
	}
	if !ok {
		return nil
	}
	return st.event("delete", statusDeleted{ID: e.EntryID})
}

// edited sends the status of the edit e as the viewer sees it now (event status_update), with the
// keyword filters of c, or its removal (event delete) when a hide filter of c matches it. A signal
// for every stream goes to the viewers that may see the status (DeletedAudience), which the
// streams of the process decide once together; one for a mentioned account goes to the streams of
// that account alone. Each reads the status back as its viewer may see it, so a viewer that may
// not gets nothing. A token without read:direct gets no edit of a direct post. The stream sends
// a revision once: a mentioned account that also follows the author gets two signals, and a
// cross-process broker may deliver one twice.
func (st *streamState) edited(ctx context.Context, e stream.Event, c timeline.FilterContext) error {
	if st.s.o.TimelineReader == nil || e.EntryID == "" || e.RevisionID == "" || e.AuthorAccountID == "" || st.sentEdits.has(e.RevisionID) {
		return nil
	}
	viewer := localContentViewer(st.viewer)
	if appcontent.Visibility(e.Visibility) == appcontent.VisibilityDirect && viewer.DirectDenied {
		return nil
	}
	id := st.viewer.AccountID
	if e.AccountID == "" {
		da := st.s.o.DeletedAudience
		if da == nil {
			return nil
		}
		d := apptimeline.DeletedFrom(e)
		audience := func(ctx context.Context, ids []string) (map[string]bool, error) {
			return da.DeletedAudience(ctx, d, ids)
		}
		ok, err := st.s.edited.decide(ctx, e.RevisionID, id, audience)
		if errors.Is(err, errNotAsked) {
			// The stream opened after the decision: it decides for its viewer alone.
			var m map[string]bool
			m, err = audience(ctx, []string{id})
			ok = m[id]
		}
		if err != nil {
			return fmt.Errorf("the audience of the edited status %s: %w", e.EntryID, err)
		}
		if !ok {
			return nil
		}
	} else if e.AccountID != id {
		return nil
	}
	var audience map[string]bool // a mentioned account's streams alone are told by a signal of its own
	if e.AccountID == "" {
		audience = st.s.edited.audienceOf(e.RevisionID)
	}
	if err := st.statusUpdate(ctx, viewer, e.EntryID, c, "edit "+e.RevisionID, audience, true); err != nil {
		return err
	}
	st.sentEdits.add(e.RevisionID)
	return nil
}

// statusUpdate sends the status id as the viewer sees it now (event status_update), with the
// keyword filters of c; nothing when the viewer may not see it. When a hide filter of c matches
// it, it sends its removal (event delete) if hidden is true, and nothing otherwise. The streams of
// the accounts in audience read the status once together for the signal key (sharedStatuses).
func (st *streamState) statusUpdate(ctx context.Context, viewer appcontent.Viewer, id string, c timeline.FilterContext, key string, audience map[string]bool, hidden bool) error {
	items := []statusItem{{StatusID: id}}
	p, ok, err := st.s.shared.read(ctx, st.s, viewer, c, key, audience, items)
	if err != nil {
		return fmt.Errorf("the status %s: %w", id, err)
	}
	if !ok {
		if p.views, err = st.s.o.TimelineReader.Views(ctx, viewer, []string{id}); err != nil {
			return fmt.Errorf("the status %s: %w", id, err)
		}
	}
	if len(p.views) == 0 {
		return nil // the viewer may not see it, or it is gone
	}
	if !ok {
		if p.filter, err = st.s.statusFilter(ctx, viewer, c); err != nil {
			return err
		}
		if p.parts, err = st.s.statusParts(ctx, p.filter, p.views); err != nil {
			return err
		}
	}
	switch rows := st.s.rows(p, items); {
	case len(rows) > 0:
		return st.event("status_update", rows[0])
	case hidden:
		return st.event("delete", statusDeleted{ID: id})
	}
	return nil
}

// statusAudienceBatch tells which of many local accounts may see a status, with a number of
// queries that does not grow with them, as *appcontent.Reader does.
type statusAudienceBatch interface {
	VisibleToLocal(ctx context.Context, statusID string, viewerIDs []string) (map[string]bool, error)
}

var _ statusAudienceBatch = (*appcontent.Reader)(nil)

// changed sends the status of the change e (its reactions, counts, or link card) as the viewer
// sees it now (event status_update), with the keyword filters of c; nothing when a hide filter of
// c matches it, which the change did not make. It goes to the viewers that may see the status,
// its mentioned accounts and the recipients of a direct post included, which the streams of the
// process decide once together when the TimelineReader can (statusAudienceBatch); each reads the
// status back as its viewer may see it, so a viewer that may not gets nothing. A token without
// read:direct gets no change of a direct post. The Hub numbers each delivery (ChangeSeq), and
// coalesces those of one status, so the stream does not remember what it sent.
func (st *streamState) changed(ctx context.Context, e stream.Event, c timeline.FilterContext) error {
	if st.s.o.TimelineReader == nil || e.EntryID == "" || e.AuthorAccountID == "" {
		return nil
	}
	viewer := localContentViewer(st.viewer)
	if appcontent.Visibility(e.Visibility) == appcontent.VisibilityDirect && viewer.DirectDenied {
		return nil
	}
	seq := strconv.FormatUint(e.ChangeSeq, 10)
	if batch, ok := st.s.o.TimelineReader.(statusAudienceBatch); ok && e.ChangeSeq != 0 {
		audience := func(ctx context.Context, ids []string) (map[string]bool, error) {
			return batch.VisibleToLocal(ctx, e.EntryID, ids)
		}
		id := st.viewer.AccountID
		ok, err := st.s.changed.decide(ctx, seq, id, audience)
		if errors.Is(err, errNotAsked) {
			// The stream opened after the decision: Views decides for its viewer alone.
			ok, err = true, nil
		}
		if err != nil {
			return fmt.Errorf("the audience of the changed status %s: %w", e.EntryID, err)
		}
		if !ok {
			return nil
		}
	}
	return st.statusUpdate(ctx, viewer, e.EntryID, c, "change "+seq, st.s.changed.audienceOf(seq), false)
}

// conversation sends the conversation of e as the viewer's list of direct messages shows it
// (event conversation), when the list shows it. A token without read:direct sees no direct post,
// so it receives none.
func (st *streamState) conversation(ctx context.Context, e stream.Event) error {
	if st.s.o.Conversations == nil || e.AccountID != st.viewer.AccountID {
		return nil
	}
	viewer := localContentViewer(st.viewer)
	if viewer.DirectDenied {
		return nil
	}
	c, ok, err := st.s.o.Conversations.StreamConversation(ctx, viewer, e.ConversationID)
	if err != nil {
		return fmt.Errorf("conversation %s: %w", e.ConversationID, err)
	}
	if !ok {
		return nil
	}
	items, err := st.s.presentConversations(ctx, &st.viewer, viewer, []apptimeline.Conversation{c})
	if err != nil || len(items) == 0 {
		return err
	}
	return st.event("conversation", items[0])
}

// relationship sends the viewer's relationship with the account that the viewer blocked, muted, or
// no longer does (event relationship), as the token sees it; nothing to a token that sees, by
// sees, no such change. It reads the relationship as it is now, so a signal that a cross-process
// broker delivers twice or late sends no old state.
func (st *streamState) relationship(ctx context.Context, e stream.Event, sees func(identity.Scope) bool) error {
	v := st.viewer
	if st.s.o.Graph == nil || e.AccountID != v.AccountID || !sees(v.Scope) {
		return nil
	}
	r, err := st.s.o.Graph.Relationship(ctx, v.AccountID, e.TargetAccountID)
	if err != nil {
		return fmt.Errorf("the relationship of %s with %s: %w", v.AccountID, e.TargetAccountID, err)
	}
	notify, err := st.s.subscribed(ctx, v.AccountID, e.TargetAccountID)
	if err != nil {
		return err
	}
	return st.event("relationship", newRelationship(v.Scope, r, notify))
}

// domainMuteState is the data of a domain_mute event: whether the viewer mutes the domain now.
type domainMuteState struct {
	Domain string `json:"domain"`
	Muting bool   `json:"muting"`
}

// domainMute sends whether the viewer mutes the domain of e now (event domain_mute); nothing to a
// token that sees no mutes.
func (st *streamState) domainMute(ctx context.Context, e stream.Event) error {
	v := st.viewer
	if st.s.o.Graph == nil || e.AccountID != v.AccountID || !seesMutes(v.Scope) {
		return nil
	}
	muting, err := st.s.o.Graph.HasDomainMute(ctx, v.AccountID, e.Domain)
	if err != nil {
		return fmt.Errorf("the mute of %s by %s: %w", e.Domain, v.AccountID, err)
	}
	return st.event("domain_mute", domainMuteState{Domain: e.Domain, Muting: muting})
}

// announcementRemoved is the data of an announcement_removed event.
type announcementRemoved struct {
	ID string `json:"id"`
}

// announcement sends the announcement id as the viewer sees it (event announcement), or, when
// the users no longer see it, its removal (event announcement_removed).
func (st *streamState) announcement(ctx context.Context, id string) error {
	if st.s.o.Announcements == nil {
		return nil
	}
	a, ok, err := st.s.o.Announcements.ShownAnnouncement(ctx, st.viewer.UserID, id)
	if err != nil {
		return fmt.Errorf("announcement %s: %w", id, err)
	}
	if !ok {
		return st.event("announcement_removed", announcementRemoved{ID: id})
	}
	return st.event("announcement", newAnnouncement(a))
}

// listUpdate is the data of a list_update event: a new entry of the timeline of a list of the
// viewer, one event per list.
type listUpdate struct {
	ListID string `json:"list_id"`
	Status Status `json:"status"`
}

// homeEntry sends the entry id when the viewer's home timeline lists it and the stream has not
// sent it recently: a cross-process broker may deliver its signal twice. It sends it as update,
// and as list_update for each list of the viewer whose timeline lists it.
func (st *streamState) homeEntry(ctx context.Context, id string) error {
	if st.s.o.HomeEntries == nil || st.sentEntries.has(id) {
		return nil
	}
	viewer := localContentViewer(st.viewer)
	entry, ok, err := st.s.o.HomeEntries.HomeEntry(ctx, viewer, id, st.home)
	if err != nil || !ok {
		return err
	}
	items := entryItems([]apptimeline.Entry{entry})
	// Whether home lists the entry is each viewer's own; the entry is read once for all of them.
	p, ok, err := st.s.shared.read(ctx, st.s, viewer, timeline.FilterContextHome, "entry "+id, st.s.home.audienceOf(id), items)
	if err != nil {
		return fmt.Errorf("the entry %s: %w", id, err)
	}
	var statuses []Status
	if ok {
		statuses = st.s.rows(p, items)
	} else if statuses, err = st.s.statuses(ctx, viewer, timeline.FilterContextHome, items); err != nil {
		return err
	}
	var lists []string
	if st.s.o.EntryLists != nil && len(statuses) > 0 {
		if lists, err = st.s.o.EntryLists.EntryLists(ctx, viewer, entry); err != nil {
			return err
		}
	}
	for _, status := range statuses {
		if err := st.event("update", status); err != nil {
			return err
		}
		for _, listID := range lists {
			if err := st.event("list_update", listUpdate{ListID: listID, Status: status}); err != nil {
				return err
			}
		}
	}
	st.sentEntries.add(id)
	return nil
}

// recentIDs remembers the last IDs added to it, up to its capacity.
type recentIDs struct {
	ids  []string
	next int
	set  map[string]struct{}
}

func newRecentIDs(capacity int) *recentIDs {
	return &recentIDs{ids: make([]string, 0, capacity), set: make(map[string]struct{}, capacity)}
}

func (r *recentIDs) has(id string) bool {
	_, ok := r.set[id]
	return ok
}

// add remembers id, forgetting the oldest one when it is full.
func (r *recentIDs) add(id string) {
	if r.has(id) {
		return
	}
	if len(r.ids) < cap(r.ids) {
		r.ids = append(r.ids, id)
	} else {
		delete(r.set, r.ids[r.next])
		r.ids[r.next] = id
		r.next = (r.next + 1) % len(r.ids)
	}
	r.set[id] = struct{}{}
}

// notifications sends the viewer's notifications after the last one sent, oldest first, a
// page at a time until it has caught up, so that a burst larger than a page loses nothing.
func (st *streamState) notifications(ctx context.Context) error {
	for {
		ns, err := st.s.o.Notifications.List(ctx, st.viewer.AccountID, appnotification.Query{
			After: st.lastNotification, Limit: appnotification.MaxPageLimit, WithoutModerator: !st.viewer.FirstParty,
		})
		if err != nil {
			return fmt.Errorf("list the notifications of %s: %w", st.viewer.AccountID, err)
		}
		items, err := st.s.newNotifications(ctx, st.viewer, ns)
		if err != nil {
			return err
		}
		// A notification that a keyword filter hides has no item, and the next page starts
		// after it all the same.
		for _, item := range items {
			if err := st.event("notification", item); err != nil {
				return err
			}
			st.lastNotification = item.Id
		}
		if len(ns) > 0 {
			st.lastNotification = ns[len(ns)-1].ID
		}
		if len(ns) < appnotification.MaxPageLimit {
			return nil
		}
	}
}

// notificationsRead sends that the viewer read notifications on a device (event
// notifications_read, data a NotificationsRead): the marker and the unread count as the viewer's
// token reads them, with those of ids, the notifications read past the marker joined by commas, that
// the viewer's list shows ("" when the marker moved).
func (st *streamState) notificationsRead(ctx context.Context, ids string) error {
	v := st.viewer
	m, err := st.s.o.Notifications.ReadMarker(ctx, v.AccountID)
	if err != nil {
		return fmt.Errorf("the notification marker of %s: %w", v.AccountID, err)
	}
	marker, err := st.s.newNotificationMarker(ctx, v, m)
	if err != nil {
		return err
	}
	out := NotificationsRead{LastReadId: marker.LastReadId, UnreadCount: marker.UnreadCount}
	var listed []string
	for id := range strings.SplitSeq(ids, ",") {
		if id == "" {
			break
		}
		_, err := st.s.o.Notifications.Get(ctx, v.AccountID, id, !v.FirstParty)
		if errors.Is(err, appnotification.ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("notification %s of %s: %w", id, v.AccountID, err)
		}
		listed = append(listed, id)
	}
	switch {
	case ids != "" && len(listed) == 0:
		return nil // nothing this viewer lists changed
	case len(listed) == 1:
		out.Id = &listed[0]
	case len(listed) > 1:
		out.Ids = &listed
	}
	return st.event("notifications_read", out)
}

// notificationRequests sends the counts of the viewer's notification requests (event
// notification_requests, data a NotificationRequestSummary) when they differ from the last ones
// sent or read when the stream opened: the stream sends no filtered notification, only that the
// counts changed (ADR-0158 §7).
func (st *streamState) notificationRequests(ctx context.Context) error {
	if st.requests == nil {
		return nil
	}
	sum, err := st.s.o.NotificationPolicies.RequestSummary(ctx, st.viewer.AccountID)
	if err != nil {
		return fmt.Errorf("count the notification requests of %s: %w", st.viewer.AccountID, err)
	}
	if sum == *st.requests {
		return nil
	}
	if err := st.event("notification_requests", NotificationRequestSummary{AccountsCount: sum.Accounts, NotificationsCount: sum.Notifications}); err != nil {
		return err
	}
	*st.requests = sum
	return nil
}

// event writes one event with data as its JSON.
func (st *streamState) event(name string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return st.write("event: " + name + "\ndata: " + string(b) + "\n\n")
}

// write writes and flushes text, within the stream write timeout. A flushed write clears the
// deadline again: HTTP/2 resets a stream whose deadline passes even while it is idle, so a
// deadline left in place would end every idle stream before its next heartbeat.
func (st *streamState) write(text string) error {
	timeout := st.s.o.StreamWriteTimeout
	if timeout <= 0 {
		timeout = DefaultStreamWriteTimeout
	}
	if err := st.rc.SetWriteDeadline(time.Now().Add(timeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return errors.Join(errStreamWrite, err)
	}
	if _, err := st.w.Write([]byte(text)); err != nil {
		return errors.Join(errStreamWrite, err)
	}
	if err := st.rc.Flush(); err != nil {
		return errors.Join(errStreamWrite, err)
	}
	if err := st.rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return errors.Join(errStreamWrite, err)
	}
	return nil
}
