// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	apphook "github.com/mycroblog/my/internal/app/hook"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/federation"
)

// Bounds of ingesting remote posts (ADR-0006 §9, §12).
const (
	// UpdateAsCreateWindow is how recent the published time of an Update of an unknown post
	// must be for the Update to be taken as its Create (Mastodon does the same).
	UpdateAsCreateWindow = 24 * time.Hour
	// MaxResolvedMentions bounds the unknown remote actors that one post's mentions fetch, and
	// MentionResolveTimeout the time they take together; the others are left out.
	MaxResolvedMentions   = 5
	MentionResolveTimeout = 10 * time.Second
	// MaxMentions bounds the mentions of one post that are stored.
	MaxMentions = federation.MaxTags
)

// RemoteStatuses is the part of the content module's public API that stores remote posts.
// *appcontent.Service implements it.
type RemoteStatuses interface {
	IngestRemoteStatus(ctx context.Context, tx uow.Tx, in appcontent.RemoteStatusInput) (appcontent.Post, error)
	ReviseRemoteStatus(ctx context.Context, tx uow.Tx, in appcontent.RemoteStatusInput) (bool, error)
	DeleteRemoteStatus(ctx context.Context, tx uow.Tx, uri, authorAccountID string) error
	FindStatus(ctx context.Context, id string) (appcontent.Status, error)
	FindStatusByURI(ctx context.Context, uri string) (appcontent.Status, error)
	Tombstoned(ctx context.Context, uri string) (bool, error)
	LocalStatusInConversationOf(ctx context.Context, statusID string) (bool, error)
}

// RelayedStatuses records the remote posts that only a relay brought in, which are kept for
// relay_status_retention_days (ADR-0006); *appcontent.Service implements it.
type RelayedStatuses interface {
	RecordRelayedStatus(ctx context.Context, tx uow.Tx, statusID, relayID string, at time.Time) error
}

// StatusAccounts is the part of the account module's public API that ingesting posts reads: the
// accounts that a post mentions and the followers and following collections of its author.
// *appaccount.Service implements it.
type StatusAccounts interface {
	FindByURI(ctx context.Context, uri string) (appaccount.Actor, error)
	RemoteCollectionURLs(ctx context.Context, accountID string) (followers, following string, err error)
}

// StatusHandlersDeps are the ports of StatusHandlers.
type StatusHandlersDeps struct {
	UnitOfWork uow.UnitOfWork
	Statuses   RemoteStatuses
	Accounts   StatusAccounts
	// Actors resolves the remote actors that a post in scope mentions and that are not stored
	// yet; *RemoteActors implements it.
	Actors InboxActors
	// Fetcher fetches the object of a Create or Update that carries only its id.
	Fetcher DocumentFetcher
	// Followers tells whether local accounts follow the author (ADR-0006).
	Followers Followers
	// Tombstones tells which URIs a Delete or Undo of an unknown object left (ADR-0006
	// §9), so that a fetch does not bring them in; nil knows none.
	Tombstones RemoteObjectTombstones
	// Outbox enqueues the fetch of the parent of an ingested reply in its transaction; Jobs
	// enqueues the fetches of a thread outside transactions; KV keeps the thread fetches of
	// the last ThreadFetchTTL (ADR-0006 §12). Without Outbox, parents are not fetched;
	// without Jobs and KV, threads are not.
	Outbox queue.Outbox
	Jobs   queue.JobQueue
	KV     kernel.KeyValueStore
	// Profiles reads the remote accounts whose outboxes FetchOutbox fetches, Relationships the
	// blocks between their viewers and them, and Restrictions their federation restriction
	// (ADR-0006). Without Profiles (and Jobs and KV), outboxes are not fetched; without
	// Relationships or Restrictions, no block or restriction keeps them.
	Profiles      OutboxAccounts
	Relationships Relationships
	Restrictions  AccountPolicy
	// Pins mirrors the featured collections of remote accounts (JobFetchFeatured, ADR-0006);
	// without Pins (or Profiles), featured collections are not fetched.
	Pins RemotePins
	// FeaturedTags mirrors the featuredTags collections of remote accounts
	// (JobFetchFeaturedTags, ADR-0006 §17); without FeaturedTags (or Profiles), featuredTags
	// collections are not fetched.
	FeaturedTags RemoteFeaturedTags
	// Relayed records the posts that only a relay brought in, and RelayPolicy keeps out those of
	// restricted authors (ADR-0006); without Relayed, nothing a relay brings in is stored.
	Relayed     RelayedStatuses
	RelayPolicy RelayPolicy
	// Votes records the votes of remote accounts in local polls; nil takes every Note in reply
	// to a local status as a post.
	Votes RemotePollVotes
	// Review is the hook inbound.status; its zero value asks nothing.
	Review StatusReview
	// Quotes records the approvals of the quotes of remote posts and takes a Delete of a
	// QuoteAuthorization as a revocation (ADR-0069); with Outbox, JobVerifyQuote fetches the
	// quoted posts and verifies the approvals, reading their authors through Profiles. Without
	// Quotes, quotes stay pending.
	Quotes RemoteQuotes
	// Approvals verifies the QuoteAuthorizations of this server that remote quotes of local
	// statuses name; nil leaves those quotes pending.
	Approvals QuoteApprovals
	// Interactions approves the remote replies to remote statuses whose replyAuthorization
	// verifies (ADR-0155 §6), reading the parents' authors through Profiles; nil leaves the held
	// ones held.
	Interactions InteractionApprovals
	Clock        kernel.Clock
	// Host is the serving domain: actors on it are local.
	Host   string
	Logger *slog.Logger
}

// StatusHandlers are the inbox handlers of remote posts: Create and Update
// of Note, Question, Article (an article, ADR-0160 §10), and the converted types, Delete of a post, and Add and Remove of the pinned
// posts. Only posts related to a local
// account are ingested (ADR-0006).
type StatusHandlers struct {
	d      StatusHandlersDeps
	origin string
}

// NewStatusHandlers returns the StatusHandlers on d.
func NewStatusHandlers(d StatusHandlersDeps) *StatusHandlers {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &StatusHandlers{d: d, origin: federation.IRI("https://" + d.Host).Origin()}
}

// Register sets the handlers of Create, Update, and Delete, and of the Add and Remove of the
// pinned posts and featured hashtags (FeaturedChanged), on p.
func (h *StatusHandlers) Register(p *InboxProcessor) {
	p.Handle(federation.ActivityCreate, h.Create)
	p.Handle(federation.ActivityUpdate, h.Update)
	p.Handle(federation.ActivityDelete, h.Delete)
	p.Handle(federation.ActivityAdd, h.FeaturedChanged)
	p.Handle(federation.ActivityRemove, h.FeaturedChanged)
}

// Create ingests the post of a Create when it is in scope (ADR-0006). A post that is stored
// already is left as it is, and one that is deleted, or whose URI a deletion keeps, is dropped.
// A Note with a name in reply to a local status with a poll is a vote in it (vote).
func (h *StatusHandlers) Create(ctx context.Context, a *InboxActivity) error {
	obj, err := h.object(ctx, a)
	if err != nil {
		return err
	}
	if voted, err := h.vote(ctx, a, obj); voted || err != nil {
		return err
	}
	// Whether the post is stored and whether a deletion keeps its URI, read together.
	var stored, tombstoned bool
	err = kernel.Concurrently(ctx, "federation.inbox.create", func(ctx context.Context) error {
		_, err := h.d.Statuses.FindStatusByURI(ctx, string(obj.ID))
		if errors.Is(err, appcontent.ErrNotFound) {
			return nil
		}
		stored = err == nil
		return err
	}, func(ctx context.Context) (err error) {
		tombstoned, err = h.d.Statuses.Tombstoned(ctx, string(obj.ID))
		return err
	})
	switch {
	case err != nil:
		return err
	case tombstoned:
		return fmt.Errorf("%w: %s is deleted", ErrDropActivity, obj.ID)
	case stored:
		return nil
	}
	return h.ingestUntombstoned(ctx, a, obj)
}

// RemotePollVotes records the votes of remote accounts in local polls; *appcontent.Interactions
// implements it.
type RemotePollVotes interface {
	RecordRemotePollVote(ctx context.Context, in appcontent.RemotePollVoteInput) (bool, error)
}

// vote records a Note of the actor that votes in a local poll (FR-112): a
// Note with a name in reply to a local status, as Mastodon, Misskey, Pleroma (Akkoma), and
// GoToSocial send votes. It reports whether obj was a vote. A reply to a local status without a
// poll is no vote: it is a post like any other. A vote in a poll that has ended, for a choice
// the poll does not have, a second one in a single-choice poll, or in a status the actor may not
// see is dropped.
func (h *StatusHandlers) vote(ctx context.Context, a *InboxActivity, obj *federation.Object) (bool, error) {
	if h.d.Votes == nil || obj.Type != federation.ObjectNote || obj.Name == "" || obj.InReplyTo == "" || !h.isLocal(obj.InReplyTo) {
		return false, nil
	}
	st, err := h.d.Statuses.FindStatusByURI(ctx, string(obj.InReplyTo))
	if errors.Is(err, appcontent.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = h.d.Votes.RecordRemotePollVote(ctx, appcontent.RemotePollVoteInput{
		URI: string(obj.ID), AccountID: a.Actor.Account.ID, StatusID: st.ID, Title: obj.Name, VotedAt: obj.Published,
	})
	switch {
	case errors.Is(err, appcontent.ErrNoPoll):
		return false, nil
	case errors.Is(err, appcontent.ErrPollClosed), errors.Is(err, appcontent.ErrInvalidPollChoices),
		errors.Is(err, appcontent.ErrAlreadyVoted):
		return true, fmt.Errorf("%w: vote %s in %s: %w", ErrDropActivity, obj.ID, st.URI, err)
	}
	return true, interactionError(err)
}

// Update records a new revision of a stored post (ADR-0006 §9): an Update older than the
// current revision makes none. The Update of a post that is not stored is taken as its Create
// when the post is in scope and was published within UpdateAsCreateWindow.
func (h *StatusHandlers) Update(ctx context.Context, a *InboxActivity) error {
	obj, err := h.object(ctx, a)
	if err != nil {
		return err
	}
	stored, err := h.d.Statuses.FindStatusByURI(ctx, string(obj.ID))
	switch {
	case errors.Is(err, appcontent.ErrNotFound):
		if obj.Published.IsZero() || h.d.Clock.Now().Sub(obj.Published) > UpdateAsCreateWindow {
			return fmt.Errorf("%w: Update of an unknown post %s published long ago", ErrDropActivity, obj.ID)
		}
		return h.ingest(ctx, a, obj)
	case err != nil:
		return err
	}
	cols, err := h.collections(ctx, a.Actor)
	if err != nil {
		return err
	}
	mentions, err := h.mentions(ctx, obj, cols.followers)
	if err != nil {
		return err
	}
	if err := h.resolveMentions(ctx, mentions); err != nil {
		return err
	}
	in := h.input(a, obj, cols, mentions)
	verdict, err := h.reviewUpdate(ctx, a, stored, obj, in, mentions)
	if err != nil {
		return err
	}
	if verdict.Effect == apphook.Drop {
		return reviewDropped(obj)
	}
	err = h.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		revised, err := h.d.Statuses.ReviseRemoteStatus(ctx, tx, in)
		if err != nil {
			return err
		}
		// An Update that arrives late makes no revision, and leaves nothing to act on.
		if revised {
			if err := h.applyReview(ctx, tx, verdict, stored.ID, a.Actor.Account); err != nil {
				return err
			}
		}
		return h.verifyQuoteTx(ctx, tx, obj.ID, obj.Quote, true)
	})
	switch {
	case errors.Is(err, appcontent.ErrNotFound):
		return fmt.Errorf("%w: Update of a deleted post %s", ErrDropActivity, obj.ID)
	case errors.Is(err, appcontent.ErrNotAuthor):
		return fmt.Errorf("%w: %s is not the author of %s", ErrDropActivity, a.Actor.Account.URI, obj.ID)
	case errors.Is(err, appcontent.ErrNotArticle), errors.Is(err, appcontent.ErrArticleEditedAsPost):
		// A post stays a post and an article an article (ADR-0160 §1).
		return fmt.Errorf("%w: Update of %s as a %s: %w", ErrDropActivity, obj.ID, obj.RawType, err)
	}
	return err
}

// Delete deletes a stored post of the actor. A post that is not stored is
// ErrUnknownObject, so that the processor keeps a tombstone for a Create arriving later.
func (h *StatusHandlers) Delete(ctx context.Context, a *InboxActivity) error {
	id := a.Activity.Object().ID
	if id == "" || !federation.SameOrigin(id, a.Activity.Actor) {
		return fmt.Errorf("%w: Delete of %q by %s", ErrDropActivity, id, a.Activity.Actor)
	}
	err := h.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		return h.d.Statuses.DeleteRemoteStatus(ctx, tx, string(id), a.Actor.Account.ID)
	})
	switch {
	case errors.Is(err, appcontent.ErrNotFound):
		if revoked, err := h.revokeQuoteAuthorization(ctx, id, a.Actor); err != nil || revoked {
			return err
		}
		if h.d.Interactions != nil {
			// The reply of a ReplyRequest that waits for its approval is withdrawn (ADR-0155 §6).
			withdrew, err := h.d.Interactions.WithdrawRemoteInteraction(ctx, appcontent.InteractionReply, string(id), a.Actor.Account.ID)
			if err != nil || withdrew {
				return err
			}
		}
		return fmt.Errorf("%w: %s", ErrUnknownObject, id)
	case errors.Is(err, appcontent.ErrNotAuthor):
		return fmt.Errorf("%w: %s is not the author of %s", ErrDropActivity, a.Actor.Account.URI, id)
	case errors.Is(err, appcontent.ErrAlreadyDeleted):
		return nil
	}
	return err
}

// object returns the post of a Create or Update: the embedded one when it is trusted, otherwise
// the one its origin serves, fetched only when a local account follows the actor. It must be a
// post of the actor, from the actor's origin.
func (h *StatusHandlers) object(ctx context.Context, a *InboxActivity) (*federation.Object, error) {
	act := a.Activity
	ref := act.Object()
	if ref.ID == "" || !federation.SameOrigin(ref.ID, act.Actor) {
		return nil, fmt.Errorf("%w: %s of %q is not an object of the actor's origin", ErrDropActivity, act.Type, ref.ID)
	}
	doc := ref.Trusted()
	if doc == nil {
		// Only a post in scope is fetched (ADR-0006 §9); without the post, only the
		// follows of its author tell.
		followed, err := h.followed(ctx, a.Actor)
		if err != nil {
			return nil, err
		}
		if !followed {
			return nil, fmt.Errorf("%w: %s of %s by its id only, from an author no local account follows", ErrDropActivity, act.Type, ref.ID)
		}
		got, err := h.d.Fetcher.Fetch(ctx, string(ref.ID))
		if err != nil {
			return nil, err
		}
		doc = got.Document
	}
	obj := doc.Object
	switch {
	case obj == nil || obj.ID != ref.ID:
		return nil, fmt.Errorf("%w: %s is not an object", ErrDropActivity, ref.ID)
	case !isPost(obj.Type):
		return nil, fmt.Errorf("%w: %s is a %s, not a post", ErrDropActivity, obj.ID, obj.RawType)
	case obj.AttributedTo != "" && obj.AttributedTo != act.Actor:
		return nil, fmt.Errorf("%w: %s is attributed to %s, not to %s", ErrDropActivity, obj.ID, obj.AttributedTo, act.Actor)
	}
	return obj, nil
}

func isPost(t federation.ObjectType) bool {
	switch t {
	case federation.ObjectNote, federation.ObjectQuestion, federation.ObjectArticle, federation.ObjectPage,
		federation.ObjectEvent, federation.ObjectImage, federation.ObjectVideo, federation.ObjectAudio:
		return true
	}
	return false
}

// ingest stores a post that is not stored yet, when it is in scope and its URI has no tombstone.
func (h *StatusHandlers) ingest(ctx context.Context, a *InboxActivity, obj *federation.Object) error {
	tombstoned, err := h.d.Statuses.Tombstoned(ctx, string(obj.ID))
	if err != nil {
		return err
	}
	if tombstoned {
		return fmt.Errorf("%w: %s is deleted", ErrDropActivity, obj.ID)
	}
	return h.ingestUntombstoned(ctx, a, obj)
}

// ingestUntombstoned is ingest of a post whose URI no deletion keeps.
func (h *StatusHandlers) ingestUntombstoned(ctx context.Context, a *InboxActivity, obj *federation.Object) error {
	cols, err := h.collections(ctx, a.Actor)
	if err != nil {
		return err
	}
	mentions, err := h.mentions(ctx, obj, cols.followers)
	if err != nil {
		return err
	}
	ok, err := h.inScope(ctx, a.Actor, obj, mentions)
	if err != nil {
		return err
	}
	// A post that no local account relates to is taken in from an accepted relay when it is
	// public (ADR-0006), without the fetches of its parent and of the unknown actors it mentions.
	relayed := !ok && a.Relay != nil && h.d.Relayed != nil
	if !ok && !relayed {
		return fmt.Errorf("%w: %s is not related to a local account", ErrDropActivity, obj.ID)
	}
	if !relayed {
		if err := h.resolveMentions(ctx, mentions); err != nil {
			return err
		}
	}
	in := h.input(a, obj, cols, mentions)
	if in.Visibility == appcontent.VisibilityDirect && len(mentions.accountIDs) == 0 && mentions.deactivated {
		return fmt.Errorf("%w: %s is addressed to deactivated accounts only", ErrDropActivity, obj.ID)
	}
	if relayed && in.Visibility != appcontent.VisibilityPublic {
		return fmt.Errorf("%w: the relayed %s is not public", ErrDropActivity, obj.ID)
	}
	verdict := allowed
	if !relayed {
		active, err := h.reviewActive(ctx)
		if err != nil {
			return err
		}
		if active {
			if verdict, err = h.review(ctx, a, obj, in, mentions); err != nil {
				return err
			}
		}
		if verdict.Effect == apphook.Drop {
			return reviewDropped(obj)
		}
	}
	err = h.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		p, err := h.d.Statuses.IngestRemoteStatus(ctx, tx, in)
		if err != nil {
			return err
		}
		if err := h.applyReview(ctx, tx, verdict, p.Status.ID, a.Actor.Account); err != nil {
			return err
		}
		if err := h.verifyQuoteTx(ctx, tx, obj.ID, obj.Quote, !relayed); err != nil {
			return err
		}
		if relayed {
			return h.recordRelayed(ctx, tx, p.Status, a.Relay)
		}
		return h.fetchParentTx(ctx, tx, p)
	})
	if errors.Is(err, appcontent.ErrStatusExists) {
		return nil // a concurrent activity stored it
	}
	if err == nil {
		h.verifyThirdPartyReply(ctx, obj)
	}
	return err
}

// recordRelayed records in tx that st came in through relay m alone.
func (h *StatusHandlers) recordRelayed(ctx context.Context, tx uow.Tx, st appcontent.Status, m *RelayMembership) error {
	if h.d.Relayed == nil {
		return fmt.Errorf("%w: nothing records relayed posts", ErrDropActivity)
	}
	return h.d.Relayed.RecordRelayedStatus(ctx, tx, st.ID, m.RelayID, kernel.Normalize(h.d.Clock.Now()))
}

// RelayedAnnounce takes in the post that an accepted relay announces (ADR-0006): it is fetched
// from its origin, whatever the Announce embeds, and stored as a relayed post when it is public
// and not stored yet. It is never recorded as a boost: the relay is not a reader of it.
func (h *StatusHandlers) RelayedAnnounce(ctx context.Context, in *InboxActivity) error {
	ref := in.Activity.Object()
	switch {
	case ref.ID == "":
		return fmt.Errorf("%w: Announce without an object", ErrDropActivity)
	case h.isLocal(ref.ID):
		return fmt.Errorf("%w: a relay announced the local post %s", ErrDropActivity, ref.ID)
	case h.d.Relayed == nil || in.Relay == nil:
		return fmt.Errorf("%w: nothing records relayed posts", ErrDropActivity)
	}
	switch _, err := h.d.Statuses.FindStatusByURI(ctx, string(ref.ID)); {
	case err == nil:
		return nil
	case !errors.Is(err, appcontent.ErrNotFound):
		return err
	}
	if err := h.untombstoned(ctx, ref.ID, ""); err != nil {
		return fmt.Errorf("%w: %w", ErrDropActivity, err)
	}
	got, err := h.d.Fetcher.Fetch(ctx, string(ref.ID))
	if err != nil {
		return err
	}
	if got.Document.ID() != ref.ID {
		return fmt.Errorf("%w: %s is not an object", ErrDropActivity, ref.ID)
	}
	_, err = h.fetchedWith(ctx, got, storeOptions{relay: in.Relay})
	if errors.Is(err, ErrNotTaken) && !errors.Is(err, ErrFetchFailed) && !errors.Is(err, ErrFetchUnavailable) {
		return fmt.Errorf("%w: %w", ErrDropActivity, err)
	}
	return err
}

// inScope reports whether a post is related to a local account (ADR-0006): a local account
// follows its author, it mentions or addresses a local account, or it replies to a local post or
// into a thread that has one.
func (h *StatusHandlers) inScope(ctx context.Context, author appaccount.Actor, obj *federation.Object, m *postMentions) (bool, error) {
	if m.local {
		return true, nil
	}
	if followed, err := h.followed(ctx, author); err != nil || followed {
		return followed, err
	}
	replyTo := h.inReplyTo(obj)
	if replyTo == "" {
		return false, nil
	}
	parent, err := h.d.Statuses.FindStatusByURI(ctx, string(replyTo))
	switch {
	case errors.Is(err, appcontent.ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	case parent.IsLocal:
		return true, nil
	}
	// The parent's conversation, not the one the post declares (ADR-0154 §2).
	return h.d.Statuses.LocalStatusInConversationOf(ctx, parent.ID)
}

// followed reports whether a local account follows the remote author: its followers are local.
func (h *StatusHandlers) followed(ctx context.Context, author appaccount.Actor) (bool, error) {
	followers, _, err := h.d.Followers.ActiveFollowerIDs(ctx, author.Account.ID, "", 1)
	return len(followers) > 0, err
}

// authorCollections are the followers and following collections of a remote author, "" when
// they are unknown.
type authorCollections struct {
	followers, following federation.IRI
}

// collections returns the followers and following collections of a remote author.
func (h *StatusHandlers) collections(ctx context.Context, author appaccount.Actor) (authorCollections, error) {
	followers, following, err := h.d.Accounts.RemoteCollectionURLs(ctx, author.Account.ID)
	if errors.Is(err, appaccount.ErrNotFound) {
		return authorCollections{}, nil
	}
	return authorCollections{followers: federation.IRI(followers), following: federation.IRI(following)}, err
}

// postMentions are the actors a post mentions or addresses: the stored accounts, and the remote
// actors that are not stored yet.
type postMentions struct {
	accountIDs []string
	unknown    []federation.IRI
	local      bool
	// localCount is how many of accountIDs are local accounts.
	localCount int
	// deactivated is true when the post names a local account that its owner deactivated, which
	// is left out of accountIDs.
	deactivated bool
}

// mentions looks up the actors a post mentions (its Mention tags, and the local actors it
// addresses) among the stored accounts.
func (h *StatusHandlers) mentions(ctx context.Context, obj *federation.Object, followers federation.IRI) (*postMentions, error) {
	m := &postMentions{}
	iris := obj.MentionedIRIs(followers, h.isLocal)
	found, err := h.accountsByURI(ctx, iris)
	if err != nil {
		return nil, err
	}
	for _, iri := range iris {
		if len(m.accountIDs)+len(m.unknown) == MaxMentions {
			break
		}
		a, ok := found[string(iri)]
		if !ok {
			if !h.isLocal(iri) {
				m.unknown = append(m.unknown, iri)
			}
			continue
		}
		if a.Account.IsLocal() {
			if !a.Lifecycle.Active() {
				// Nothing reaches a deactivated account, and it does not read this later
				// (ADR-0089 §16).
				m.deactivated = m.deactivated || a.Lifecycle.Deactivated()
				continue
			}
			m.local = true
			m.localCount++
		}
		m.accountIDs = append(m.accountIDs, a.Account.ID)
	}
	return m, nil
}

// uriBatch is an Accounts that reads many accounts by URI at once, as *appaccount.Service does.
type uriBatch interface {
	FindByURIs(ctx context.Context, uris []string) (map[string]appaccount.Actor, error)
}

// accountsByURI returns the stored actors of iris, by IRI: together when Accounts can, one by one
// otherwise. It reads every IRI: the IRIs that mentions skips (a deactivated or unknown local
// account) do not count towards MaxMentions.
func (h *StatusHandlers) accountsByURI(ctx context.Context, iris []federation.IRI) (map[string]appaccount.Actor, error) {
	uris := make([]string, len(iris))
	for i, iri := range iris {
		uris[i] = string(iri)
	}
	if b, ok := h.d.Accounts.(uriBatch); ok {
		return b.FindByURIs(ctx, uris)
	}
	out := make(map[string]appaccount.Actor, len(uris))
	for _, uri := range uris {
		a, err := h.d.Accounts.FindByURI(ctx, uri)
		switch {
		case errors.Is(err, appaccount.ErrNotFound):
		case err != nil:
			return nil, err
		default:
			out[uri] = a
		}
	}
	return out, nil
}

// resolveMentions fetches the remote actors of m that are not stored, at most
// MaxResolvedMentions of them within MentionResolveTimeout; those that cannot be resolved are
// left out of the mentions.
func (h *StatusHandlers) resolveMentions(ctx context.Context, m *postMentions) error {
	if len(m.unknown) == 0 || h.d.Actors == nil {
		return nil
	}
	budget, cancel := context.WithTimeout(ctx, MentionResolveTimeout)
	defer cancel()
	for _, iri := range m.unknown[:min(len(m.unknown), MaxResolvedMentions)] {
		a, err := h.d.Actors.Resolve(budget, string(iri))
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			h.d.Logger.InfoContext(ctx, "mentioned actor not resolved", slog.String("actor", string(iri)), slog.Any("reason", err))
			continue
		}
		m.accountIDs = append(m.accountIDs, a.Account.ID)
	}
	return nil
}

func (h *StatusHandlers) isLocal(iri federation.IRI) bool { return iri.Origin() == h.origin }

// inReplyTo returns the post that obj replies to (localStatusIRI).
func (h *StatusHandlers) inReplyTo(obj *federation.Object) federation.IRI {
	return h.localStatusIRI(obj.InReplyTo)
}

// localStatusIRI returns the IRI of the post that iri names. Bonfire names a local status by this
// server's Create of it, the status's IRI with /activity (createURI, ADR-0018), when it learned the
// status from that Create, in a reply's inReplyTo and in an Announce's object: such an IRI is taken
// as the status's.
func (h *StatusHandlers) localStatusIRI(iri federation.IRI) federation.IRI {
	if status, ok := strings.CutSuffix(string(iri), "/activity"); ok && h.isLocal(iri) {
		return federation.IRI(status)
	}
	return iri
}

// input maps a normalized post that activity a carried to what the content module stores.
// A post without addressing takes the addressing of the activity only when
// the post's author signed the activity: the addressing of an activity that someone else signed
// is not the author's, even when the post itself was fetched from its origin.
func (h *StatusHandlers) input(a *InboxActivity, obj *federation.Object, cols authorCollections, m *postMentions) appcontent.RemoteStatusInput {
	var fallback federation.Audience
	if a.Received.Trust == federation.TrustSigned {
		fallback = a.Activity.Audience
	}
	return h.inputOf(a.Actor, fallback, string(a.Received.ActivityURI), obj, cols, m)
}

// inputOf maps a normalized post by author to what the content module stores.
// A post without addressing takes fallback, the addressing of the activity that carried it;
// activityURI is that activity, "" for a post fetched by its id.
func (h *StatusHandlers) inputOf(author appaccount.Actor, fallback federation.Audience, activityURI string, obj *federation.Object, cols authorCollections, m *postMentions) appcontent.RemoteStatusInput {
	audience := obj.Audience
	if len(audience.To) == 0 && len(audience.Cc) == 0 {
		audience = fallback
	}
	in := appcontent.RemoteStatusInput{
		URI:                 string(obj.ID),
		AuthorAccountID:     author.Account.ID,
		AuthorDomain:        author.Account.Domain,
		Visibility:          appcontent.Visibility(audience.Visibility(cols.followers)),
		InReplyToURI:        string(h.inReplyTo(obj)),
		Conversation:        string(obj.Conversation),
		PublishedAt:         obj.Published,
		RevisedAt:           obj.Updated,
		ActivityURI:         activityURI,
		SpoilerText:         obj.SpoilerText,
		Sensitive:           obj.Sensitive,
		MentionedAccountIDs: m.accountIDs,
		Hashtags:            obj.Hashtags,
	}
	if obj.URL != obj.ID {
		in.URL = string(obj.URL)
	}
	for _, b := range obj.Bodies {
		in.Bodies = append(in.Bodies, appcontent.RemoteBody{Language: b.Language, HTML: b.HTML})
	}
	for _, e := range obj.Emojis {
		in.Emojis = append(in.Emojis, appcontent.RemoteEmojiInput{URI: string(e.ID), Shortcode: e.Shortcode, ImageURL: string(e.IconURL)})
	}
	for _, at := range obj.Attachments {
		in.Attachments = append(in.Attachments, appcontent.RemoteAttachmentInput{
			Type: at.Type, URL: string(at.URL), ContentType: at.MediaType, Description: at.Name, Blurhash: at.Blurhash,
			Width: at.Width, Height: at.Height, Focus: at.FocalPoint, PosterURL: string(at.Icon.Href), PosterContentType: at.Icon.MediaType,
		})
	}
	in.OmittedAttachments, in.AttachedLink = obj.OmittedAttachments, string(obj.AttachedLink)
	if p := obj.Poll; p != nil && len(p.Options) > 0 {
		in.Poll = pollInput(p)
	}
	in.Quote = quoteInput(obj.Quote)
	in.InteractionPolicy = interactionPolicyInput(obj, federation.IRI(author.Account.URI), cols)
	in.Article = articleInput(obj.Article)
	return in
}

// articleInput maps the article part of a received Article to what the content module stores
// (ADR-0160 §10), nil for a post. This is the inbound conversion; the Article that this server
// sends is built apart, with the documents of local posts.
func articleInput(a *federation.ReceivedArticle) *appcontent.RemoteArticleInput {
	if a == nil {
		return nil
	}
	in := &appcontent.RemoteArticleInput{Title: a.Title, Summary: a.Summary}
	if c := a.Cover; c != nil {
		in.Cover = &appcontent.RemoteAttachmentInput{
			Type: c.Type, URL: string(c.URL), ContentType: c.MediaType, Description: c.Name, Blurhash: c.Blurhash,
			Width: c.Width, Height: c.Height,
		}
	}
	return in
}

func pollInput(p *federation.Poll) *appcontent.RemotePollInput {
	in := &appcontent.RemotePollInput{Multiple: p.Multiple}
	closes := p.EndTime
	if closes.IsZero() {
		closes = p.Closed
	}
	if !closes.IsZero() {
		in.ClosesAt = &closes
	}
	var total int64
	for _, o := range p.Options {
		in.Options = append(in.Options, o.Name)
		in.Votes = append(in.Votes, int64(o.Votes))
		total += int64(o.Votes)
	}
	// Without votersCount, a single-choice poll has one voter per vote; a multiple-choice one has
	// an unknown number, unless nobody voted.
	switch voters := int64(p.VotersCount); {
	case voters > 0:
		in.VotersCount = &voters
	case !p.Multiple || total == 0:
		in.VotersCount = &total
	}
	return in
}
