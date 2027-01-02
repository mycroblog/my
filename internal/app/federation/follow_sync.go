// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/federation"
)

// Repairing the follows of a remote actor from the followers that its server lists (FEP-8fcf,
// ADR-0006).
const (
	// JobSyncFollows compares the local followers of a remote actor with the digest that its
	// server sent, and repairs them from the server's list when they differ.
	JobSyncFollows = "federation.sync_follows"
	// FollowSyncFetchEvery is the time between two fetches of the list of one actor;
	// FollowSyncNamespace keeps the fetches, keyed by the SHA-256 of the actor's URI.
	FollowSyncFetchEvery = 10 * time.Minute
	FollowSyncNamespace  = "federation.follow_sync"
	// FollowSyncMaxUndos bounds the Undos that one job sends; the next job sends the rest.
	FollowSyncMaxUndos = 1000
	// followSyncLookup is how many listed accounts one query looks up.
	followSyncLookup = 500
)

// The repairs of a follow, the my.outcome label of my.follow_sync.repairs.
const (
	// FollowSyncEnded is a local follow that the followee's server does not list.
	FollowSyncEnded = "ended"
	// FollowSyncAccepted is a pending follow that the followee's server lists.
	FollowSyncAccepted = "accepted"
	// FollowSyncUndone is a listed follow that this server does not have, taken back.
	FollowSyncUndone = "undone"
)

// FollowSyncRepairs counts the follows that the synchronization repaired (ADR-0006).
var FollowSyncRepairs = kernel.Instrument{
	Name: "my.follow_sync.repairs", Unit: "{follow}", Description: "Follows repaired from the followers that a remote server lists, by what was done.",
	LabelKeys: []string{LabelOutcome},
}

// followSyncPayload is the payload of JobSyncFollows: the actor and its header.
type followSyncPayload struct {
	ActorURI     federation.IRI `json:"actor_uri"`
	CollectionID federation.IRI `json:"collection_id"`
	URL          federation.IRI `json:"url"`
	Digest       string         `json:"digest"`
}

// followSyncJob returns the JobSyncFollows of the activity of actor that r delivered: ok is false
// unless r has a Collection-Synchronization header that its verified signature sig covers, whose
// list is on the actor's origin. The signer must be the actor. One job of an actor is pending at a
// time.
func followSyncJob(r *SignedRequest, sig *Signature, actor federation.IRI) (job queue.NewJob, ok bool) {
	value, ok := SignedHeader(r, sig, federation.CollectionSynchronizationHeader)
	if !ok {
		return queue.NewJob{}, false
	}
	c, err := federation.ParseCollectionSynchronization(value, CanonicalHost)
	if err != nil || !federation.SameOrigin(c.URL, actor) {
		return queue.NewJob{}, false
	}
	payload, err := json.Marshal(followSyncPayload{ActorURI: actor, CollectionID: c.CollectionID, URL: c.URL, Digest: c.Digest.String()})
	if err != nil {
		return queue.NewJob{}, false
	}
	return queue.NewJob{Type: JobSyncFollows, Payload: payload, IdempotencyKey: "sync_follows:" + uriKey(string(actor))}, true
}

// FollowSyncGraph is the part of the graph module's public API that FollowSync uses.
// *appgraph.Service implements it.
type FollowSyncGraph interface {
	FollowerEdges(ctx context.Context, accountID string, state appgraph.FollowState, before string, limit int) (edges []appgraph.FollowEdge, next string, err error)
	FindFollow(ctx context.Context, id string) (appgraph.FollowRecord, error)
	AcceptRemote(ctx context.Context, in appgraph.RemoteResponse) error
	RejectRemote(ctx context.Context, in appgraph.RemoteResponse) error
}

// FollowSyncAccounts is the part of the account module's public API that FollowSync reads.
// *appaccount.Service implements it.
type FollowSyncAccounts interface {
	FindByURI(ctx context.Context, uri string) (appaccount.Actor, error)
	FindByURIs(ctx context.Context, uris []string) (map[string]appaccount.Actor, error)
	AccountURIs(ctx context.Context, ids []string) (map[string]string, error)
	RemoteCollectionURLs(ctx context.Context, accountID string) (followers, following string, err error)
	RemoteInbox(ctx context.Context, accountID string) (appaccount.RemoteInbox, error)
}

// FollowListFetcher fetches the list of a remote server; *Fetcher implements it.
type FollowListFetcher interface {
	FetchBody(ctx context.Context, uri string) ([]byte, error)
}

// FollowSyncDeps are the ports and settings of FollowSync.
type FollowSyncDeps struct {
	UnitOfWork uow.UnitOfWork
	// Outbound records the Undos and their documents, and Outbox enqueues their fan-out in the
	// same transaction.
	Outbound Repository
	Outbox   queue.Outbox
	Graph    FollowSyncGraph
	Accounts FollowSyncAccounts
	Fetcher  FollowListFetcher
	KV       kernel.KeyValueStore
	// Domains and Restrictions are the moderation restrictions of servers and accounts; nil means
	// none.
	Domains      DomainPolicy
	Restrictions AccountPolicy
	// Modes reads the federation mode when a job runs; nil federates both ways.
	Modes ModeSettings
	Clock kernel.Clock
	IDs   kernel.IDGenerator
	// Host is the serving domain of the local accounts' ids (ADR-0018).
	Host   string
	Logger *slog.Logger
	// Meter records my.follow_sync.repairs; nil records nothing.
	Meter kernel.Meter
}

// FollowSync repairs the follows that local accounts have of a remote actor from the actor's
// server's list of them (FEP-8fcf, ADR-0006).
type FollowSync struct {
	d       FollowSyncDeps
	rec     recorder
	repairs kernel.Counter
}

// NewFollowSync returns the synchronization on d.
func NewFollowSync(d FollowSyncDeps) *FollowSync {
	if d.Domains == nil {
		d.Domains = NoDomainRestrictions{}
	}
	if d.Restrictions == nil {
		d.Restrictions = NoAccountRestrictions{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &FollowSync{
		d:       d,
		rec:     recorder{d: RecorderDeps{Repository: d.Outbound, Outbox: d.Outbox, IDs: d.IDs, Host: d.Host}},
		repairs: kernel.MeterOrNop(d.Meter).Counter(FollowSyncRepairs),
	}
}

// RegisterJobs registers the handler of JobSyncFollows.
func (s *FollowSync) RegisterJobs(h *queue.JobHandlerRegistry) { h.Register(JobSyncFollows, s.handle) }

// handle is the queue.Handler of JobSyncFollows. A list that cannot be fetched or used ends the job
// and changes nothing; the failures of the stores retry it, once the list may be fetched again.
func (s *FollowSync) handle(ctx context.Context, j queue.Job) queue.Result {
	var p followSyncPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.ActorURI == "" {
		return queue.Fail(fmt.Errorf("federation: sync_follows payload %s: %w", j.Payload, err))
	}
	digest, err := federation.ParseSetDigest(p.Digest)
	if err != nil {
		return queue.Fail(err)
	}
	actor, ok, err := s.differs(ctx, p, digest)
	if err != nil {
		return queue.Retry(0, err)
	}
	if !ok {
		return queue.Done()
	}
	if n, err := s.d.KV.IncrBy(ctx, FollowSyncNamespace, uriKey(string(p.ActorURI)), 1, FollowSyncFetchEvery); err != nil {
		return queue.Retry(0, err)
	} else if n > 1 {
		return queue.Done()
	}
	listed, err := s.list(ctx, p.URL, digest)
	switch {
	case isFetchError(err), errors.Is(err, errFollowListUnusable):
		s.d.Logger.InfoContext(ctx, "followers not synchronized", slog.String("account_id", actor.Account.ID), slog.Any("reason", err))
		return queue.Done()
	case err != nil:
		return queue.Retry(FollowSyncFetchEvery, err)
	}
	if err := s.repair(ctx, actor, listed); err != nil {
		return queue.Retry(FollowSyncFetchEvery, err)
	}
	return queue.Done()
}

// differs returns the actor of p when its local followers have another digest than digest, and when
// they may be synchronized with it: the mode lets follows go out, neither the server nor the
// account is suspended, and the header is about the followers collection that the actor declares.
func (s *FollowSync) differs(ctx context.Context, p followSyncPayload, digest federation.SetDigest) (appaccount.Actor, bool, error) {
	none := appaccount.Actor{}
	if ok, err := modeAllows(ctx, s.d.Modes, federation.FlowFollowOut); err != nil || !ok {
		return none, false, err
	}
	if suspended, err := s.d.Domains.FederationSuspended(ctx, p.ActorURI.Host()); err != nil || suspended {
		return none, false, err
	}
	actor, err := s.d.Accounts.FindByURI(ctx, string(p.ActorURI))
	if errors.Is(err, appaccount.ErrNotFound) {
		return none, false, nil
	}
	if err != nil || actor.Account.IsLocal() || !actor.Lifecycle.Active() || !federation.SameOrigin(p.URL, p.ActorURI) {
		return none, false, err
	}
	if suspended, err := s.d.Restrictions.AccountFederationSuspended(ctx, actor.Account.ID); err != nil || suspended {
		return none, false, err
	}
	followers, _, err := s.d.Accounts.RemoteCollectionURLs(ctx, actor.Account.ID)
	if errors.Is(err, appaccount.ErrNotFound) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	if c, err := CanonicalIRI(followers); err != nil || c != p.CollectionID {
		return none, false, nil
	}
	var own federation.SetDigest
	err = s.followers(ctx, actor.Account.ID, appgraph.FollowActive, func(_ appgraph.FollowEdge, uri string) error {
		own.Add(uri)
		return nil
	})
	return actor, own != digest, err
}

// followers calls each with the follows of the remote account accountID by local accounts in state,
// and the follower's URI.
func (s *FollowSync) followers(ctx context.Context, accountID string, state appgraph.FollowState, each func(e appgraph.FollowEdge, uri string) error) error {
	for before := ""; ; {
		edges, next, err := s.d.Graph.FollowerEdges(ctx, accountID, state, before, followerScanBatch)
		if err != nil {
			return err
		}
		ids := make([]string, len(edges))
		for i, e := range edges {
			ids[i] = e.FollowerAccountID
		}
		if len(ids) > 0 {
			uris, err := s.d.Accounts.AccountURIs(ctx, ids)
			if err != nil {
				return err
			}
			for _, e := range edges {
				if uri := uris[e.FollowerAccountID]; s.local(uri) {
					if err := each(e, uri); err != nil {
						return err
					}
				}
			}
		}
		if next == "" {
			return nil
		}
		before = next
	}
}

// local reports whether uri is on this server.
func (s *FollowSync) local(uri string) bool {
	return federation.IRI(uri).Origin() == "https://"+s.d.Host
}

// errFollowListUnusable reports a list that is incomplete, too long, or not the one that the header
// is about.
var errFollowListUnusable = errors.New("federation: the list of followers cannot be used")

// list reads every page of the list at uri and returns its items, whose digest must be digest.
func (s *FollowSync) list(ctx context.Context, uri federation.IRI, digest federation.SetDigest) (map[string]bool, error) {
	items, seen := map[string]bool{}, map[federation.IRI]bool{}
	target := uri
	for {
		if seen[target] || len(seen) == federation.FollowerSyncMaxPages {
			return nil, fmt.Errorf("%w: %s has too many pages", errFollowListUnusable, uri)
		}
		seen[target] = true
		body, err := s.d.Fetcher.FetchBody(ctx, string(target))
		if err != nil {
			return nil, err
		}
		page, err := federation.ReadCollectionPage(body)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", errFollowListUnusable, target, err)
		}
		next := page.First
		if next == "" {
			if page.Embedded != nil {
				page = *page.Embedded
			}
			next = page.Next
			for _, item := range page.Items {
				items[item] = true
			}
		}
		if len(items) > federation.FollowerSyncMaxItems {
			return nil, fmt.Errorf("%w: %s lists more than %d followers", errFollowListUnusable, uri, federation.FollowerSyncMaxItems)
		}
		if next == "" {
			break
		}
		if target, err = CanonicalIRI(next); err != nil || !federation.SameOrigin(target, uri) {
			return nil, fmt.Errorf("%w: %s continues at %q", errFollowListUnusable, uri, next)
		}
	}
	var d federation.SetDigest
	for item := range items {
		d.Add(item)
	}
	if d != digest {
		return nil, fmt.Errorf("%w: %s has the digest %s, not %s", errFollowListUnusable, uri, d, digest)
	}
	return items, nil
}

// repair makes the follows of the remote actor agree with listed, the ids of its followers here as
// its server has them: an active follow that is not listed ends as a received Reject ends it, a
// pending one that is listed becomes active, and a listed account without a follow sends an Undo.
func (s *FollowSync) repair(ctx context.Context, actor appaccount.Actor, listed map[string]bool) error {
	id := actor.Account.ID
	followed := map[string]bool{}
	var missing, accepted []appgraph.FollowEdge
	ended := s.d.Clock.Now().Add(-federation.FollowerSyncGrace)
	err := s.followers(ctx, id, appgraph.FollowPending, func(e appgraph.FollowEdge, uri string) error {
		followed[uri] = true
		if listed[uri] {
			accepted = append(accepted, e)
		}
		return nil
	})
	if err != nil {
		return err
	}
	err = s.followers(ctx, id, appgraph.FollowActive, func(e appgraph.FollowEdge, uri string) error {
		followed[uri] = true
		if !listed[uri] && e.Since.Before(ended) {
			missing = append(missing, e)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := s.respond(ctx, missing, s.d.Graph.RejectRemote, FollowSyncEnded); err != nil {
		return err
	}
	if err := s.respond(ctx, accepted, s.d.Graph.AcceptRemote, FollowSyncAccepted); err != nil {
		return err
	}
	var unknown []string
	for uri := range listed {
		if s.local(uri) && !followed[uri] {
			unknown = append(unknown, uri)
		}
	}
	return s.undo(ctx, actor, unknown)
}

// respond applies to each of edges the answer that the followee's server would have sent about it.
func (s *FollowSync) respond(ctx context.Context, edges []appgraph.FollowEdge, answer func(context.Context, appgraph.RemoteResponse) error, outcome string) error {
	for _, e := range edges {
		f, err := s.d.Graph.FindFollow(ctx, e.FollowID)
		if err == nil {
			// The URI names this very follow, so that one that ended meanwhile stays as it is.
			err = answer(ctx, appgraph.RemoteResponse{FollowURI: f.URI, FolloweeID: e.FolloweeAccountID})
		}
		if errors.Is(err, appgraph.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		s.repairs.Add(ctx, 1, kernel.NewLabels(LabelOutcome, outcome))
	}
	return nil
}

// undo sends the actor an Undo of the Follow of each local account of uris.
func (s *FollowSync) undo(ctx context.Context, actor appaccount.Actor, uris []string) error {
	if len(uris) == 0 {
		return nil
	}
	inbox, err := s.d.Accounts.RemoteInbox(ctx, actor.Account.ID)
	if errors.Is(err, appaccount.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	target := federation.InboxFor(federation.IRI(inbox.InboxURL), federation.IRI(inbox.SharedInboxURL))
	if target == "" {
		return nil
	}
	sent := 0
	for len(uris) > 0 && sent < FollowSyncMaxUndos {
		batch := uris[:min(len(uris), followSyncLookup)]
		uris = uris[len(batch):]
		accounts, err := s.d.Accounts.FindByURIs(ctx, batch)
		if err != nil {
			return err
		}
		for _, follower := range accounts {
			if sent == FollowSyncMaxUndos {
				break
			}
			if !follower.Account.IsLocal() || follower.IsInstanceActor() || follower.Deleted() {
				continue
			}
			if err := s.sendUndo(ctx, follower, actor, string(target)); err != nil {
				return err
			}
			s.repairs.Add(ctx, 1, kernel.NewLabels(LabelOutcome, FollowSyncUndone))
			sent++
		}
	}
	return nil
}

// sendUndo records the Undo of a Follow of followee by follower, which names both actors and has no
// follow here, and enqueues its delivery to inbox.
func (s *FollowSync) sendUndo(ctx context.Context, follower, followee appaccount.Actor, inbox string) error {
	now := kernel.Normalize(s.d.Clock.Now())
	from, to := federation.IRI(follower.Account.URI), federation.IRI(followee.Account.URI)
	return s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		act, err := s.rec.insert(ctx, tx, federation.OutboundActivity{
			Type: federation.ActivityUndo, ActorAccountID: follower.Account.ID,
			ObjectKind: federation.OutboundRefusal, ObjectID: followee.Account.ID, CreatedAt: now,
		})
		if err != nil {
			return err
		}
		aud := federation.Audience{To: []federation.IRI{to}}
		follow := federation.NewActivityDocument(
			federation.IRI(appcontent.ActivityURI(s.d.Host, s.d.IDs.NewID())), federation.ActivityFollow, from, time.Time{}, aud, to,
		).Embedded()
		b, err := federation.NewActivityDocument(act.ActivityURI, federation.ActivityUndo, from, now, aud, follow).Marshal()
		if err != nil {
			return err
		}
		if _, err := s.d.Outbound.InsertOutboundDocument(ctx, tx, act.ID, b, act.CreatedAt); err != nil {
			return err
		}
		return s.rec.enqueue(ctx, tx, act, fanOutPayload{Inbox: inbox})
	})
}
