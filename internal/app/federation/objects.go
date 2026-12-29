// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/domain/federation"
)

// OutboxPageSize is the number of activities on one page of an outbox.
const OutboxPageSize = 20

// followerScanBatch is how many followers one query checks for a requester's domain.
const followerScanBatch = 1000

// Requester is who fetches an object or a collection (content.ViewerRemote): the
// server of a verified signature, or no one for an unsigned request.
type Requester struct {
	// Domain is the canonical host of the signer's actor, "" for an anonymous request.
	Domain string
	// AccountID is the signer's account when this server knows it, "" otherwise.
	AccountID string
	// Origin is the scheme and authority of the signer's actor, "" for an anonymous request.
	Origin string
	// Refused reports a signer on a suspended domain (federation.md §1), which is anonymous.
	Refused bool
}

// Anonymous reports whether the request carries no verified signature.
func (r Requester) Anonymous() bool { return r.Domain == "" }

// ObjectStatuses is the part of the content module's public API that object fetches read.
// *appcontent.Service implements it.
type ObjectStatuses interface {
	ObjectStatus(ctx context.Context, id string) (appcontent.Status, appcontent.Revision, bool, error)
	AuthorRestrictions(ctx context.Context, accountID string) (appcontent.AuthorRestrictions, error)
	PostCount(ctx context.Context, accountID string) (int64, error)
}

// unpublishedStatuses tells the held local replies, which their author alone sees (ADR-0155 §7), as
// *appcontent.Service does.
type unpublishedStatuses interface {
	Unpublished(ctx context.Context, st appcontent.Status) (bool, error)
}

// boardStatuses tells the posts of the boards of the events, which never leave their event
// (ADR-0161 §17), as *appcontent.Service does.
type boardStatuses interface {
	OnBoard(ctx context.Context, st appcontent.Status) (bool, error)
}

// boardFacts returns the facts of st as a post of the board of an event for a viewer outside
// this server's own reads, which content.CanView denies: nil for an ordinary status and for
// statuses that cannot tell.
func boardFacts(ctx context.Context, statuses any, st appcontent.Status) (*appcontent.BoardFacts, error) {
	b, ok := statuses.(boardStatuses)
	if !ok {
		return nil, nil
	}
	on, err := b.OnBoard(ctx, st)
	if err != nil || !on {
		return nil, err
	}
	return &appcontent.BoardFacts{}, nil
}

// ObjectAccounts is the part of the account module's public API that object fetches read.
// *appaccount.Service implements it.
type ObjectAccounts interface {
	FindByID(ctx context.Context, id string) (appaccount.Actor, error)
	FindByURI(ctx context.Context, uri string) (appaccount.Actor, error)
	AnyOnDomain(ctx context.Context, domain string, ids []string) (bool, error)
}

// ObjectGraph is the part of the graph module's public API that object fetches read: the
// author's active followers, to find one on the requester's domain, and the signer's
// relationship with the author. *appgraph.Service implements it.
type ObjectGraph interface {
	ActiveFollowerIDs(ctx context.Context, accountID, before string, limit int) (ids []string, next string, err error)
	Relationship(ctx context.Context, accountID, targetID string) (appgraph.Relationship, error)
}

// blockReader is an ObjectGraph that reads the blocks between two accounts without the rest of
// their relationship, as *appgraph.Service does.
type blockReader interface {
	BlocksEitherWay(ctx context.Context, accountID, otherID string) (blocking, blockedBy bool, err error)
}

// ProfileTimeline lists an author's posts as a viewer may see them; *apptimeline.Service
// implements it.
type ProfileTimeline interface {
	Profile(ctx context.Context, viewer appcontent.Viewer, authorAccountID string, f apptimeline.ProfileFilter, q apptimeline.Query) (apptimeline.Page, error)
}

// FeaturedTagReader reads the hashtags that a local account features on its profile, in its
// order (ADR-0006 §17); *apptimeline.Service implements it.
type FeaturedTagReader interface {
	FeaturedTags(ctx context.Context, accountID string) ([]apptimeline.FeaturedTag, error)
}

// StatusReader presents statuses to a viewer and resolves the parts of the revisions that Notes
// present; *appcontent.Reader implements it.
type StatusReader interface {
	NoteParts
	Views(ctx context.Context, viewer appcontent.Viewer, ids []string) ([]appcontent.StatusView, error)
	Pinned(ctx context.Context, viewer appcontent.Viewer, accountID string) ([]appcontent.StatusView, error)
	// EmojiTags returns the Emoji tags of the custom emoji with an ID in ids that can be shown.
	EmojiTags(ctx context.Context, ids []string) ([]appcontent.EmojiTag, error)
}

// FetchSettings reads the instance setting that restricts GETs to signed requests;
// *appinstance.Service implements it.
type FetchSettings interface {
	// AuthorizedFetch reports whether authorized fetch (FR-408) is on.
	AuthorizedFetch(ctx context.Context) (bool, error)
}

// AcceptSignatureGET is the Accept-Signature field value of a 401 answer to a GET: the
// RFC 9421 signature that the profile of ADR-0006 requires.
const AcceptSignatureGET = acceptSignatureGET

// ObjectsDeps are the ports and settings of Objects.
type ObjectsDeps struct {
	// Quotes reads the quotes and quote policies that Notes present, and the approvals this
	// server gives (ADR-0069); nil presents none and serves no QuoteAuthorization.
	Quotes ObjectQuotes
	// Conversations reads the conversations whose IRIs Notes carry and whose collections are
	// served (ADR-0154 §5, §9), and the replies of statuses (ADR-0018 §16); nil leaves context
	// and replies out of Notes and serves no collection.
	Conversations ObjectConversations
	// Boosts reads the boosts whose Announce is served (ADR-0018 §16); nil serves none.
	Boosts   ObjectBoosts
	Statuses ObjectStatuses
	Accounts ObjectAccounts
	Graph    ObjectGraph
	Timeline ProfileTimeline
	Reader   StatusReader
	// FeaturedTags reads the featured hashtags of the featuredTags collections; nil serves them
	// empty.
	FeaturedTags FeaturedTagReader
	// Images reads the avatars and headers of the actors that archives export; nil exports none.
	Images ProfileImages
	// Aliases reads the aliases of the actors that archives export; nil exports none.
	Aliases AliasReader
	// Moves tells the actor that an exported actor moved to (ADR-0089); nil exports no movedTo.
	Moves MoveReader
	// Signatures verifies the signatures of GET requests; nil treats every request as unsigned.
	Signatures *SignatureVerifier
	// Domains are the domain blocks; nil means NoDomainRestrictions.
	Domains DomainPolicy
	// Settings decide authorized fetch; nil keeps it off.
	Settings FetchSettings
	// Host is the serving domain of this server (ADR-0018).
	Host string
	// AccountDomain is the domain of local handles in mentions; empty means Host.
	AccountDomain string
	// Logger logs the signatures that do not verify; nil means slog.Default().
	Logger *slog.Logger
	// Clock tells the age of the documents of public and unlisted statuses that Objects keeps
	// (DocumentCacheTTL, DocumentCacheEntries); nil keeps none and builds each one it serves.
	Clock kernel.Clock
}

// Objects serves the ActivityPub documents of local statuses and the collections made of them
// (ADR-0018). Who may see a status is decided by appcontent.CanView in
// ContextObjectFetch alone: the requester is the signer's server, and its relation to the author
// is aggregated over that domain (an active follower or a mentioned account on it counts).
type Objects struct {
	d     ObjectsDeps
	notes notes
	// documents keeps the documents of public and unlisted statuses; nil without a Clock.
	documents *documentCache
}

// NewObjects returns Objects on d.
func NewObjects(d ObjectsDeps) *Objects {
	if d.Domains == nil {
		d.Domains = NoDomainRestrictions{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.AccountDomain == "" {
		d.AccountDomain = d.Host
	}
	o := &Objects{d: d, notes: notes{parts: d.Reader, graph: d.Graph, quotes: d.Quotes, conversations: d.Conversations, host: d.Host, accountDomain: d.AccountDomain}}
	if d.Clock != nil {
		o.documents = newDocumentCache(d.Clock)
	}
	return o
}

// AuthorizedFetch reports whether authorized fetch (FR-408, ADR-0006 §31) is on: GETs of
// objects, collections, and full actor documents need a verified signature, and no answer that
// depends on the signature may be cached publicly. It is read per request, so that a change of
// the setting applies at once.
func (o *Objects) AuthorizedFetch(ctx context.Context) (bool, error) {
	if o.d.Settings == nil {
		return false, nil
	}
	return o.d.Settings.AuthorizedFetch(ctx)
}

// Authentication is the requester of a GET as the keys this server has stored tell it
// (AuthenticateStored).
type Authentication struct {
	// Requester is the signer's server, anonymous while a key is pending.
	Requester Requester
	// PendingKeyID is the key ID of a signature that passed the policy and names a key that is
	// not stored, "" when there is none. The requester is anonymous until AwaitKey resolves the
	// key, or ResolveKeyLater has its owner fetched after the answer.
	PendingKeyID string
}

// KeyPending reports a signature whose key is not stored (PendingKeyID).
func (a Authentication) KeyPending() bool { return a.PendingKeyID != "" }

// Authenticate returns the requester of a GET. A request without a signature, or with one that
// does not verify, is anonymous: such a request may still read what anyone may read, unless
// AuthorizedFetch is on and the caller refuses it. A signer on a suspended domain
// (federation.md §1) or on this server is anonymous too. The owner of a key that is not stored
// is fetched within KeyResolveTimeout, as for the inbox. Only an unexpected failure is an
// error.
func (o *Objects) Authenticate(ctx context.Context, r *SignedRequest) (Requester, error) {
	a, err := o.authenticate(ctx, r, KeyWaitInbox)
	return a.Requester, err
}

// AuthenticateStored is Authenticate without fetching the owner of a key that is not stored:
// the request is then anonymous and KeyPending holds (ADR-0006 §4). The caller decides whether
// the answer waits for the key (AwaitKey) or not (ResolveKeyLater).
func (o *Objects) AuthenticateStored(ctx context.Context, r *SignedRequest) (Authentication, error) {
	return o.authenticate(ctx, r, KeyWaitNone)
}

// AwaitKey is Authenticate with the owner of a key that is not stored fetched within
// GETKeyResolveTimeout, for a GET whose answer depends on the signer. An owner that does not
// answer in time leaves the request anonymous and is fetched later by a job.
func (o *Objects) AwaitKey(ctx context.Context, r *SignedRequest) (Requester, error) {
	a, err := o.authenticate(ctx, r, KeyWaitGET)
	return a.Requester, err
}

// ResolveKeyLater has the owner of keyID, a pending key (Authentication.PendingKeyID), fetched
// after the answer, so that a later request signed with it is verified. A failure to enqueue is
// logged: the answer stands.
func (o *Objects) ResolveKeyLater(ctx context.Context, keyID string) {
	if keyID == "" || o.d.Signatures == nil {
		return
	}
	if err := o.d.Signatures.ResolveLater(ctx, keyID); err != nil {
		o.d.Logger.WarnContext(ctx, "enqueue the resolution of a GET signature's key", slog.Any("error", err))
	}
}

func (o *Objects) authenticate(ctx context.Context, r *SignedRequest, w KeyWait) (Authentication, error) {
	if o.d.Signatures == nil {
		return Authentication{}, nil
	}
	// Parse and Check fail only with a *SignatureError: a refusal, never an unexpected error.
	sig, perr := o.d.Signatures.Parse(r)
	if perr != nil {
		o.notAccepted(ctx, r, perr)
		return Authentication{}, nil
	}
	if cerr := o.d.Signatures.Check(r, sig); cerr != nil {
		o.notAccepted(ctx, r, cerr)
		return Authentication{}, nil
	}
	return o.verify(ctx, r, sig, w)
}

// verify verifies sig, which passed the policy, waiting for its key as w says.
func (o *Objects) verify(ctx context.Context, r *SignedRequest, sig *Signature, w KeyWait) (Authentication, error) {
	v, rejected, err := o.d.Signatures.VerifyWaiting(ctx, r, sig, w)
	if err != nil {
		return Authentication{}, err
	}
	if rejected != nil {
		if errors.Is(rejected, ErrPublicKeyNotStored) && !o.ownKey(sig.KeyID) {
			return Authentication{PendingKeyID: sig.KeyID}, nil
		}
		o.notAccepted(ctx, r, rejected)
		// A suspended domain's key that is not stored is not fetched either.
		refused := errors.Is(rejected, ErrFetchRefused) && !o.ownKey(sig.KeyID)
		return Authentication{Requester: Requester{Refused: refused}}, nil
	}
	req, err := o.requester(ctx, v)
	return Authentication{Requester: req}, err
}

// ownKey reports a key ID on this server, whose keys are all stored: one that is not is never
// fetched.
func (o *Objects) ownKey(keyID string) bool {
	u, err := url.Parse(keyID)
	if err != nil {
		return false
	}
	host, err := CanonicalHost(u.Hostname())
	return err == nil && strings.EqualFold(host, o.d.Host)
}

// requester returns the requester of a verified signature.
func (o *Objects) requester(ctx context.Context, v *VerifiedSignature) (Requester, error) {
	owner, ok := signer(v)
	domain := owner.Host()
	if !ok || strings.EqualFold(domain, o.d.Host) {
		return Requester{}, nil
	}
	suspended, err := o.d.Domains.FederationSuspended(ctx, domain)
	if err != nil {
		return Requester{}, err
	}
	if suspended {
		return Requester{Refused: true}, nil
	}
	req := Requester{Domain: domain, AccountID: v.OwnerAccountID, Origin: owner.Origin()}
	if req.AccountID != "" {
		return req, nil
	}
	switch a, err := o.d.Accounts.FindByURI(ctx, string(owner)); {
	case err == nil:
		req.AccountID = a.Account.ID
	case !errors.Is(err, appaccount.ErrNotFound):
		return Requester{}, err
	}
	return req, nil
}

// notAccepted logs a GET signature that is not accepted, unless there is none; the requester
// is anonymous. The log has the reason, not err, whose message quotes the request's signature
// headers.
func (o *Objects) notAccepted(ctx context.Context, r *SignedRequest, err error) {
	var se *SignatureError
	reason := ReasonSignaturePolicy
	if errors.As(err, &se) {
		reason = se.Reason()
	}
	if reason != ReasonNoSignature {
		o.d.Logger.DebugContext(ctx, "GET signature not accepted", slog.String("path", r.URL.Path), slog.String("reason", reason))
	}
}

// signer returns the canonical IRI of the key's owner, false unless it is an https IRI on the
// host of the key.
func signer(v *VerifiedSignature) (federation.IRI, bool) {
	owner, err := CanonicalIRI(v.Owner)
	if err != nil || !strings.HasPrefix(string(owner), "https://") || owner.Host() == "" {
		return "", false
	}
	key, err := url.Parse(v.KeyID)
	if err != nil {
		return "", false
	}
	keyHost, err := CanonicalHost(key.Hostname())
	return owner, err == nil && keyHost == owner.Host()
}

// Object is the answer to a GET of an object IRI.
type Object struct {
	// Document is the JSON body: the object, or a Tombstone when Gone. Other requests may share it:
	// it must not be changed.
	Document []byte
	// Gone reports a deleted object, served with 410 Gone.
	Gone bool
	// Public reports that an anonymous request gets the same answer, so that it may be cached
	// publicly (ADR-0018).
	Public bool
	// URL is the HTML page of the status, "" when Gone.
	URL string
}

// Status returns the Note of a local status for req (GET /ap/objects/{id}). A status that is
// missing, remote, or hidden from req fails with an error wrapping ErrNotFound alike, so that
// its existence does not leak (ADR-0018). A deleted status that req could see is Gone.
func (o *Objects) Status(ctx context.Context, req Requester, statusID string) (Object, error) {
	return o.object(ctx, req, statusID, false)
}

// PageStatusURI returns the ActivityPub id of a local status for a request of its HTML page that
// asks for ActivityPub, which is redirected to the id (ADR-0018). The page is anonymous, so the
// status must be one that an anonymous visitor may see; a status that is missing, remote,
// deleted, or hidden fails with an error wrapping ErrNotFound alike (ADR-0017). The fetch of the
// id then decides for the signed requester as Status does.
func (o *Objects) PageStatusURI(ctx context.Context, statusID string) (string, error) {
	st, rev, deleted, err := o.d.Statuses.ObjectStatus(ctx, statusID)
	if errors.Is(err, appcontent.ErrNotFound) {
		return "", fmt.Errorf("status %s: %w", statusID, ErrNotFound)
	}
	if err != nil {
		return "", err
	}
	if !st.IsLocal || deleted {
		return "", fmt.Errorf("status %s: %w", statusID, ErrNotFound)
	}
	restrictions, err := o.d.Statuses.AuthorRestrictions(ctx, st.AuthorAccountID)
	if err != nil {
		return "", err
	}
	facts, err := o.statusFacts(ctx, st)
	if err != nil {
		return "", err
	}
	ok, err := o.canView(ctx, Requester{}, facts, rev, restrictions)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("status %s: %w", statusID, ErrNotFound)
	}
	return st.URI, nil
}

// StatusActivity returns the Create of a local status for req (GET /ap/objects/{id}/activity),
// as Status decides.
func (o *Objects) StatusActivity(ctx context.Context, req Requester, statusID string) (Object, error) {
	return o.object(ctx, req, statusID, true)
}

func (o *Objects) object(ctx context.Context, req Requester, statusID string, activity bool) (Object, error) {
	st, rev, deleted, err := o.d.Statuses.ObjectStatus(ctx, statusID)
	if errors.Is(err, appcontent.ErrNotFound) {
		return Object{}, fmt.Errorf("status %s: %w", statusID, ErrNotFound)
	}
	if err != nil {
		return Object{}, err
	}
	if !st.IsLocal {
		return Object{}, fmt.Errorf("remote status %s: %w", statusID, ErrNotFound)
	}
	restrictions, err := o.d.Statuses.AuthorRestrictions(ctx, st.AuthorAccountID)
	if err != nil {
		return Object{}, err
	}
	facts, err := o.statusFacts(ctx, st)
	if err != nil {
		return Object{}, err
	}
	ok, err := o.canView(ctx, req, facts, rev, restrictions)
	if err != nil {
		return Object{}, err
	}
	if !ok {
		return Object{}, fmt.Errorf("status %s: %w", statusID, ErrNotFound)
	}
	out := Object{Gone: deleted, Public: req.Anonymous()}
	if !out.Public {
		if out.Public, err = o.canView(ctx, Requester{}, facts, rev, restrictions); err != nil {
			return Object{}, err
		}
	}
	if deleted {
		id := federation.IRI(st.URI)
		if activity {
			id = createURI(st)
		}
		out.Document, err = json.Marshal(federation.TombstoneOf(id).TopLevel())
		return out, err
	}
	vis := appcontent.EffectiveVisibility(st.Visibility, restrictions)
	build := func(ctx context.Context) (builtDocument, error) { return o.build(ctx, st, rev, vis, activity) }
	var doc builtDocument
	if o.documents != nil && cacheable(vis) {
		key := documentKey{statusID: st.ID, revisionID: rev.ID, visibility: vis, activity: activity}
		doc, err = o.documents.document(ctx, key, build)
	} else {
		doc, err = build(ctx)
	}
	if err != nil {
		return Object{}, err
	}
	out.Document, out.URL = doc.body, doc.url
	return out, nil
}

// build returns the document of the live local status st as of rev, addressed by the effective
// visibility vis: its Create when activity is set, and else its Note with its first replies. It is
// the same for every requester.
func (o *Objects) build(ctx context.Context, st appcontent.Status, rev appcontent.Revision, vis appcontent.Visibility, activity bool) (builtDocument, error) {
	author, err := o.d.Accounts.FindByID(ctx, st.AuthorAccountID)
	if err != nil {
		return builtDocument{}, fmt.Errorf("author of status %s: %w", st.ID, err)
	}
	note, err := o.notes.note(ctx, st, rev, author, vis, updatedOf(rev))
	if err != nil {
		return builtDocument{}, err
	}
	out := builtDocument{url: note.URL}
	if activity {
		out.body, err = createOf(st, federation.IRI(author.Account.URI), note).Marshal()
		return out, err
	}
	if note.Replies != nil {
		if note, err = o.embedReplies(ctx, note, st.ID); err != nil {
			return builtDocument{}, err
		}
	}
	out.body, err = json.Marshal(note.TopLevel())
	return out, err
}

// statusFacts reads what canView needs to know of the local status st, whoever asks for it.
func (o *Objects) statusFacts(ctx context.Context, st appcontent.Status) (appcontent.StatusFacts, error) {
	facts := appcontent.StatusFacts{AuthorAccountID: st.AuthorAccountID, AuthorIsLocal: st.IsLocal, Visibility: st.Visibility}
	var err error
	if u, ok := o.d.Statuses.(unpublishedStatuses); ok {
		if facts.Unpublished, err = u.Unpublished(ctx, st); err != nil {
			return appcontent.StatusFacts{}, err
		}
	}
	if facts.Board, err = boardFacts(ctx, o.d.Statuses, st); err != nil {
		return appcontent.StatusFacts{}, err
	}
	return facts, nil
}

// canView decides with appcontent.CanView whether req may see the status of facts, as of rev. The
// relation is aggregated over the requester's domain: the signer's own blocks with the author,
// then, only when they are needed, whether an account on the domain is mentioned or actively
// follows the author. Facts only ever widen what CanView grants, so reading them lazily decides
// the same. It reads nothing for an anonymous requester.
func (o *Objects) canView(ctx context.Context, req Requester, facts appcontent.StatusFacts, rev appcontent.Revision, restrictions appcontent.AuthorRestrictions) (bool, error) {
	if req.Anonymous() {
		anon := appcontent.Viewer{Kind: appcontent.ViewerAnonymous}
		return appcontent.CanView(appcontent.ContextObjectFetch, anon, facts, restrictions, appcontent.Relation{}), nil
	}
	viewer := appcontent.Viewer{Kind: appcontent.ViewerRemote, AccountID: req.AccountID}
	rel, err := o.signerBlocks(ctx, req.AccountID, facts.AuthorAccountID)
	if err != nil {
		return false, err
	}
	if appcontent.CanView(appcontent.ContextObjectFetch, viewer, facts, restrictions, rel) {
		return true, nil
	}
	if rel.Mentioned, err = o.d.Accounts.AnyOnDomain(ctx, req.Domain, rev.MentionedAccountIDs); err != nil {
		return false, err
	}
	if appcontent.CanView(appcontent.ContextObjectFetch, viewer, facts, restrictions, rel) {
		return true, nil
	}
	follows, err := o.followerOnDomain(ctx, facts.AuthorAccountID, req.Domain)
	if err != nil {
		return false, err
	}
	if follows {
		rel.Follow = appcontent.FollowActive
	}
	return appcontent.CanView(appcontent.ContextObjectFetch, viewer, facts, restrictions, rel), nil
}

// signerBlocks returns the blocks between the signer's account, "" when this server does not know
// it, and the author: alone when Graph can, from their whole relationship otherwise.
func (o *Objects) signerBlocks(ctx context.Context, accountID, authorID string) (appcontent.Relation, error) {
	if accountID == "" {
		return appcontent.Relation{}, nil
	}
	if b, ok := o.d.Graph.(blockReader); ok {
		blocking, blockedBy, err := b.BlocksEitherWay(ctx, accountID, authorID)
		return appcontent.Relation{Blocking: blocking, BlockedBy: blockedBy}, err
	}
	r, err := o.d.Graph.Relationship(ctx, accountID, authorID)
	return appcontent.Relation{Blocking: r.Blocking, BlockedBy: r.BlockedBy}, err
}

// followerOnDomain reports whether an account on domain actively follows the author.
func (o *Objects) followerOnDomain(ctx context.Context, authorID, domain string) (bool, error) {
	before := ""
	for {
		ids, next, err := o.d.Graph.ActiveFollowerIDs(ctx, authorID, before, followerScanBatch)
		if err != nil {
			return false, err
		}
		found, err := o.d.Accounts.AnyOnDomain(ctx, domain, ids)
		if err != nil || found || next == "" {
			return found, err
		}
		before = next
	}
}

// OutboxTotal returns the totalItems of an outbox: the author's statuses that are not deleted,
// as Mastodon reports it.
func (o *Objects) OutboxTotal(ctx context.Context, accountID string) (int64, error) {
	return o.d.Statuses.PostCount(ctx, accountID)
}

// OutboxPage is one page of an outbox.
type OutboxPage struct {
	// Items are the Create activities of the page, newest first, without a context.
	Items []federation.ActivityDocument
	// Next is the cursor of the next page, "" on the last page.
	Next string
}

// Outbox returns a page of the outbox of a local account, starting after the cursor before (""
// for the newest): the Create of each status that an anonymous visitor may see on the profile,
// which lists only public and unlisted statuses (ADR-0018, ADR-0017). Boosts are not
// listed.
func (o *Objects) Outbox(ctx context.Context, accountID, before string) (OutboxPage, error) {
	anon := appcontent.Viewer{Kind: appcontent.ViewerAnonymous}
	page, err := o.d.Timeline.Profile(ctx, anon, accountID, apptimeline.ProfileFilter{ExcludeBoosts: true},
		apptimeline.Query{Before: before, Limit: OutboxPageSize})
	if err != nil {
		return OutboxPage{}, err
	}
	ids := make([]string, 0, len(page.Entries))
	for _, e := range page.Entries {
		ids = append(ids, e.StatusID)
	}
	views, err := o.d.Reader.Views(ctx, anon, ids)
	if err != nil {
		return OutboxPage{}, err
	}
	out := OutboxPage{Items: []federation.ActivityDocument{}, Next: page.Next}
	notes, parts, err := o.pageNotes(ctx, views)
	if err != nil {
		return OutboxPage{}, err
	}
	for _, v := range views {
		actor := federation.IRI(v.Author.Account.URI)
		note, err := o.viewNote(ctx, notes, v, parts[v.Status.ID])
		if err != nil {
			return OutboxPage{}, err
		}
		out.Items = append(out.Items, createOf(v.Status, actor, note).Embedded())
	}
	return out, nil
}

// Featured returns the Notes of the statuses a local account pinned, newest pin first, that an
// anonymous visitor may see: the public and unlisted ones.
func (o *Objects) Featured(ctx context.Context, accountID string) ([]federation.NoteDocument, error) {
	views, err := o.d.Reader.Pinned(ctx, appcontent.Viewer{Kind: appcontent.ViewerAnonymous}, accountID)
	if err != nil {
		return nil, err
	}
	out := []federation.NoteDocument{}
	notes, parts, err := o.pageNotes(ctx, views)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		note, err := o.viewNote(ctx, notes, v, parts[v.Status.ID])
		if err != nil {
			return nil, err
		}
		out = append(out, note)
	}
	return out, nil
}

// FeaturedTags returns the Hashtags of the hashtags that the local account a features on its
// profile, in its order: name is the hashtag with its #, and href the page of the account's posts
// with it, as Mastodon's featuredTags collection has them (ADR-0006 §17).
func (o *Objects) FeaturedTags(ctx context.Context, a appaccount.Actor) ([]federation.TagDocument, error) {
	out := []federation.TagDocument{}
	if o.d.FeaturedTags == nil || a.Local == nil {
		return out, nil
	}
	tags, err := o.d.FeaturedTags.FeaturedTags(ctx, a.Account.ID)
	if err != nil {
		return nil, err
	}
	for _, t := range tags {
		out = append(out, federation.TagDocument{
			Type: federation.TagHashtag, Href: FeaturedTagURL(o.d.Host, a.Local.Username, t.Tag.NameNormalized), Name: "#" + t.Tag.Name,
		})
	}
	return out, nil
}

// FeaturedTagURL returns the page of the posts of a local username on host with a hashtag, for a
// normalized tag name: the href of the Hashtag of a featured hashtag.
func FeaturedTagURL(host, username, nameNormalized string) string {
	return ProfileURL(host, username) + "/tagged/" + url.PathEscape(nameNormalized)
}

// viewNote returns the Note of a status as an anonymous visitor sees it, from the parts that the
// reader resolved and parts, those of pageParts. The reader showed the status to an anonymous
// visitor, so it is public or unlisted and its effective visibility is its own (a ceiling would
// have made it followers-only): no mention is left out of tag (ADR-0017 is about local statuses).
// Like every Note, it says what the status quotes and who may quote it, through notes.
func (o *Objects) viewNote(ctx context.Context, notes notes, v appcontent.StatusView, parts appcontent.RevisionParts) (federation.NoteDocument, error) {
	note := statusNote(v.Status, v.Revision, v.Author, v.Status.Visibility, parts,
		updatedOf(v.Revision), o.d.Host, o.d.AccountDomain)
	note, err := notes.inConversation(ctx, note, v.Status)
	if err != nil {
		return federation.NoteDocument{}, err
	}
	return notes.withQuotes(ctx, notes.withReplies(note, v.Status.Visibility), v.Status, v.Author, v.Status.Visibility, parts.Mentions)
}

// pageNotes returns the notes that build the Notes of views, with the quotes of views read
// together when Quotes can (appcontent.Service.NoteQuotesOf), and the parts of their Notes by
// status (pageParts).
func (o *Objects) pageNotes(ctx context.Context, views []appcontent.StatusView) (notes, map[string]appcontent.RevisionParts, error) {
	parts, err := o.pageParts(ctx, views)
	if err != nil {
		return notes{}, nil, err
	}
	n := o.notes
	ids := make([]string, len(views))
	for i, v := range views {
		ids[i] = v.Status.ID
	}
	if n.conversations != nil && len(ids) > 0 {
		convs, err := n.conversations.ConversationsOf(ctx, ids)
		if err != nil {
			return notes{}, nil, err
		}
		n.conversations = &pageConversations{NoteConversations: n.conversations, page: ids, read: convs}
	}
	b, ok := n.quotes.(noteQuoteBatch)
	if !ok || len(views) == 0 {
		return n, parts, nil
	}
	q, err := b.NoteQuotesOf(ctx, ids)
	if err != nil {
		return notes{}, nil, err
	}
	n.quotes = &pageNoteQuotes{NoteQuotes: n.quotes, page: ids, read: q}
	return n, parts, nil
}

// pageParts returns, by status, the parts of the Notes of views from those the reader resolved,
// with the custom emoji of their revisions read together: each status gets the tags of its own
// emoji, in the order that EmojiTags returns them.
func (o *Objects) pageParts(ctx context.Context, views []appcontent.StatusView) (map[string]appcontent.RevisionParts, error) {
	var ids []string
	for _, v := range views {
		ids = append(ids, v.Revision.EmojiIDs...)
	}
	var tags []appcontent.EmojiTag
	if len(ids) > 0 {
		var err error
		if tags, err = o.d.Reader.EmojiTags(ctx, ids); err != nil {
			return nil, err
		}
	}
	out := make(map[string]appcontent.RevisionParts, len(views))
	for _, v := range views {
		parts := appcontent.RevisionParts{Attachments: v.Attachments, Cover: v.Cover, Mentions: v.Mentions, Tags: v.Tags, Poll: v.Poll}
		for _, t := range tags {
			if slices.Contains(v.Revision.EmojiIDs, t.ID) {
				parts.Emojis = append(parts.Emojis, t)
			}
		}
		out[v.Status.ID] = parts
	}
	return out, nil
}

// noteQuoteBatch is a NoteQuotes that reads the quotes of many statuses at once, as
// *appcontent.Service does.
type noteQuoteBatch interface {
	NoteQuotesOf(ctx context.Context, statusIDs []string) (appcontent.NoteQuotes, error)
}

// pageNoteQuotes answers the quote reads of the statuses of a page from what NoteQuotesOf read
// for them, and every other read from NoteQuotes.
type pageNoteQuotes struct {
	NoteQuotes
	page []string
	read appcontent.NoteQuotes
}

func (p *pageNoteQuotes) FindQuote(ctx context.Context, statusID string) (appcontent.Quote, appcontent.QuoteState, error) {
	if !slices.Contains(p.page, statusID) {
		return p.NoteQuotes.FindQuote(ctx, statusID)
	}
	q, ok := p.read.Quotes[statusID]
	if !ok {
		return appcontent.Quote{}, appcontent.QuoteState{}, fmt.Errorf("quote of %s: %w", statusID, appcontent.ErrNotFound)
	}
	return q, p.read.States[statusID], nil
}

func (p *pageNoteQuotes) FindInteractionPolicy(ctx context.Context, statusID string) (appcontent.InteractionPolicy, error) {
	if !slices.Contains(p.page, statusID) {
		return p.NoteQuotes.FindInteractionPolicy(ctx, statusID)
	}
	return p.read.Policies[statusID], nil
}

func (p *pageNoteQuotes) ReplyAuthorization(ctx context.Context, statusID string) (string, error) {
	if !slices.Contains(p.page, statusID) {
		return p.NoteQuotes.ReplyAuthorization(ctx, statusID)
	}
	return p.read.ReplyAuthorizations[statusID], nil
}

func (p *pageNoteQuotes) FederatedQuotePage(ctx context.Context, uri string) (string, bool, error) {
	if l, ok := p.read.Links[uri]; ok {
		return l.Page, l.OK, nil
	}
	return p.NoteQuotes.FederatedQuotePage(ctx, uri)
}

// pageConversations answers the conversations of the statuses of a page from what
// ConversationsOf read for them, and reads those of any other.
type pageConversations struct {
	NoteConversations
	page []string
	read map[string]appcontent.Conversation
}

func (p *pageConversations) ConversationsOf(ctx context.Context, statusIDs []string) (map[string]appcontent.Conversation, error) {
	out := make(map[string]appcontent.Conversation, len(statusIDs))
	var other []string
	for _, id := range statusIDs {
		if !slices.Contains(p.page, id) {
			other = append(other, id)
		} else if c, ok := p.read[id]; ok {
			out[id] = c
		}
	}
	if len(other) == 0 {
		return out, nil
	}
	more, err := p.NoteConversations.ConversationsOf(ctx, other)
	if err != nil {
		return nil, err
	}
	maps.Copy(out, more)
	return out, nil
}

// updatedOf returns when an edited status was last revised, zero for one never edited.
func updatedOf(rev appcontent.Revision) time.Time {
	if rev.Seq > 1 {
		return rev.RevisedAt
	}
	return time.Time{}
}

// createURI returns the IRI of the Create of a local status (ADR-0018: {object}/activity).
func createURI(st appcontent.Status) federation.IRI { return federation.IRI(st.URI + "/activity") }

// createOf returns the Create of a local status around its Note, addressed as the Note is.
func createOf(st appcontent.Status, actor federation.IRI, note federation.NoteDocument) federation.ActivityDocument {
	aud := federation.Audience{To: note.To, Cc: note.Cc}
	return federation.NewActivityDocument(createURI(st), federation.ActivityCreate, actor, st.PublishedAt, aud, note)
}
