// SPDX-License-Identifier: AGPL-3.0-only

package activitypub

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/internal/domain/graph"
	"github.com/mycroblog/my/internal/domain/instance"
)

// Accounts is what the handlers need from the account module; *account.Service implements it.
type Accounts interface {
	FindByID(ctx context.Context, id string) (appaccount.Actor, error)
	FindByHandle(ctx context.Context, username, domain string) (appaccount.Actor, error)
	InstanceActor(ctx context.Context) (appaccount.Actor, error)
	CountLocalUsers(ctx context.Context) (int, error)
}

// Objects is what the handlers need from the federation module to serve local statuses and the
// collections made of them; *appfederation.Objects implements it.
type Objects interface {
	AuthorizedFetch(ctx context.Context) (bool, error)
	// Authenticate verifies a GET's signature, fetching an unknown key within the inbox's bound;
	// it serves authorized fetch.
	Authenticate(ctx context.Context, r *appfederation.SignedRequest) (appfederation.Requester, error)
	// AuthenticateStored verifies against the stored keys alone and leaves an unknown key
	// pending; AwaitKey waits for it within the GET's bound, and ResolveKeyLater has it fetched
	// after the answer.
	AuthenticateStored(ctx context.Context, r *appfederation.SignedRequest) (appfederation.Authentication, error)
	AwaitKey(ctx context.Context, r *appfederation.SignedRequest) (appfederation.Requester, error)
	ResolveKeyLater(ctx context.Context, keyID string)
	Status(ctx context.Context, req appfederation.Requester, statusID string) (appfederation.Object, error)
	StatusActivity(ctx context.Context, req appfederation.Requester, statusID string) (appfederation.Object, error)
	Authorization(ctx context.Context, kind appcontent.InteractionKind, id string) (appfederation.Object, error)
	Announce(ctx context.Context, req appfederation.Requester, id string) (appfederation.Object, error)
	PageStatusURI(ctx context.Context, statusID string) (string, error)
	OutboxTotal(ctx context.Context, accountID string) (int64, error)
	Outbox(ctx context.Context, accountID, before string) (appfederation.OutboxPage, error)
	Featured(ctx context.Context, accountID string) ([]federation.NoteDocument, error)
	FeaturedTags(ctx context.Context, a appaccount.Actor) ([]federation.TagDocument, error)
	Replies(ctx context.Context, statusID, after string) (federation.RepliesPage, error)
	Conversation(ctx context.Context, req appfederation.Requester, id string, paged bool, after string) (appfederation.ConversationCollection, error)
}

// Graph is what the followers and following collections need from the graph module;
// *appgraph.Service implements it.
type Graph interface {
	Counters(ctx context.Context, accountID string) (graph.Counters, error)
	Followers(ctx context.Context, accountID string, p appgraph.Page) ([]graph.Edge, error)
	Following(ctx context.Context, accountID string, p appgraph.Page) ([]graph.Edge, error)
}

// Suspensions tells the local accounts that moderation suspends (suspend, ban), whose actor is
// served emptied and marked suspended (federation.md §1); *moderation.FederationPolicy
// implements it.
type Suspensions interface {
	AccountFederationSuspended(ctx context.Context, accountID string) (bool, error)
}

// ProblemWriter writes the error response of an HTTP status, the same one the rest of the
// server uses for that status.
type ProblemWriter func(w http.ResponseWriter, r *http.Request, status int)

// FollowerLists lists the active followers of a local account on the server of origin;
// *appfederation.FollowerLists implements it.
type FollowerLists interface {
	List(ctx context.Context, accountID, origin string) ([]string, error)
}

// BlockLists lists the blocks by local accounts of the accounts on the server of origin, or a page
// of them; *appfederation.BlockLists implements it.
type BlockLists interface {
	List(ctx context.Context, origin string, page bool, after string) (appfederation.BlockList, error)
}

// Options configure a Handler.
type Options struct {
	// Host is the serving domain of every ActivityPub id (ADR-0018).
	Host string
	// AccountDomain is the domain of handles; empty means Host.
	AccountDomain string
	// WebOrigin is the origin of the web client, where the Activity Intents of WebFinger
	// (FEP-3b86) open; empty means https://{Host}.
	WebOrigin string
	// SoftwareVersion is the server version that NodeInfo reports.
	SoftwareVersion string
	// SourceURL is where users get the server's source code, an https URL or a mailto: address (NodeInfo
	// metadata.sourceCode, and software.repository when it is an https URL).
	SourceURL string
	// InstanceName returns the instance's display name in its default locale, which NodeInfo
	// reports as metadata.nodeName; nil or "" reports Host.
	InstanceName func(ctx context.Context) string
	// Metadata returns what NodeInfo's metadata says about the instance besides its name, in its
	// default locale; nil says nothing more.
	Metadata func(ctx context.Context) (NodeMetadata, error)
	// OpenRegistrations reports whether people may sign up on their own (NodeInfo
	// openRegistrations); nil reports false.
	OpenRegistrations func(ctx context.Context) (bool, error)
	// LocalPosts returns the number of local posts (NodeInfo usage.localPosts); nil reports 0.
	LocalPosts func(ctx context.Context) (int64, error)

	Accounts Accounts
	Objects  Objects
	Graph    Graph
	// FollowerLists lists the followers of a local actor on the server that asks (FEP-8fcf); nil
	// serves none.
	FollowerLists FollowerLists
	// BlockLists lists the blocks of the accounts on the server that asks (FEP-070c); nil serves
	// none.
	BlockLists BlockLists
	// Suspensions tells the suspended local actors; nil suspends none.
	Suspensions Suspensions
	// Images reads the avatars and headers of local actors; nil serves none.
	Images appfederation.ProfileImages
	// EmojiTags reads the custom emoji of local actors' profiles and serves the local custom
	// emoji at their ids (ADR-0051 §3); nil serves none.
	EmojiTags appfederation.EmojiTagReader
	// Aliases reads the aliases of local actors (alsoKnownAs, ADR-0089); nil serves none.
	Aliases appfederation.AliasReader
	// Moves tells the actor that a local actor moved to, its movedTo (ADR-0089); nil serves none.
	Moves appfederation.MoveReader
	// Inbox receives the activities POSTed to the inboxes; nil serves no inbox.
	Inbox Inbox
	// Modes reads the federation mode (ADR-0006) per request; nil federates both ways.
	Modes appfederation.ModeSettings
	// Closure reads the state of the service closure (ADR-0088 §2) per request, which comes
	// before the federation mode; nil never closes.
	Closure func(ctx context.Context) (instance.ClosureState, error)
	// HTML serves the web client's page for profile pages (/@alice) and other single-segment
	// paths when the request does not ask for ActivityPub; nil answers 404.
	HTML http.Handler
	// Problem writes error responses; nil writes a plain-text body.
	Problem ProblemWriter
	// Logger logs unexpected errors; nil means slog.Default().
	Logger *slog.Logger
	// Errors receives the errors behind a 500 answer (ADR-0103 §2); nil reports nothing.
	Errors kernel.ErrorReporter
}

// Handler serves the federation endpoints.
type Handler struct {
	o Options
}

// New returns a Handler on o.
func New(o Options) *Handler {
	if o.AccountDomain == "" {
		o.AccountDomain = o.Host
	}
	if o.WebOrigin == "" {
		o.WebOrigin = "https://" + o.Host
	}
	if o.Problem == nil {
		o.Problem = func(w http.ResponseWriter, _ *http.Request, status int) {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, http.StatusText(status), status)
		}
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Errors == nil {
		o.Errors = kernel.NopErrorReporter{}
	}
	return &Handler{o: o}
}

// Router registers handlers for http.ServeMux patterns.
type Router interface {
	Handle(pattern string, h http.Handler)
}

// Paths that the handlers serve, besides the ADR-0018 URIs under /ap/ and /@.
const (
	PathWebFinger     = "/.well-known/webfinger"
	PathHostMeta      = "/.well-known/host-meta"
	PathHostMetaJSON  = "/.well-known/host-meta.json"
	PathNodeInfoIndex = "/.well-known/nodeinfo"
	PathNodeInfo      = "/nodeinfo/2.1"
)

// Register registers every endpoint on r. The federation mode (ADR-0006) gates the GETs by their
// flow: the discovery documents and the actors identify (404 when the mode is off), and the
// statuses, their activities, the collections, the custom emoji, the approvals of quotes, and the
// Announce of boosts publish (404 when the mode does not send the local posts out; never 410, so that nothing tells
// what exists).
//
// The service closure comes first (ADR-0088 §2): once the server is closed, the inboxes, the
// statuses, the collections, WebFinger, and host-meta answer 410 Gone, the latter before any
// signature is verified; the actors are served as suspended while the closure's Deletes are
// delivered, so that their receivers can verify them, and are gone afterwards; NodeInfo states
// the closure. None of it depends on the federation mode.
func (h *Handler) Register(r Router) {
	identify := func(op instance.ClosureOperation, next http.HandlerFunc) http.HandlerFunc {
		return h.closure(op, h.gate(federation.FlowIdentify, next), next)
	}
	publish := func(next http.HandlerFunc) http.HandlerFunc {
		return h.closure(instance.ClosureFederate, h.gate(federation.FlowPublish, next), nil)
	}
	r.Handle("GET "+PathWebFinger, h.wellKnown(identify(instance.ClosureWebFinger, h.webFinger)))
	r.Handle("GET "+PathHostMeta, h.wellKnown(identify(instance.ClosureWebFinger, h.hostMeta)))
	r.Handle("GET "+PathHostMetaJSON, h.wellKnown(identify(instance.ClosureWebFinger, h.hostMetaJSON)))
	r.Handle("GET "+PathNodeInfoIndex, h.wellKnown(identify(instance.ClosureNodeInfo, h.nodeInfoIndex)))
	r.Handle("GET "+PathNodeInfo, identify(instance.ClosureNodeInfo, h.nodeInfo))
	r.Handle("GET "+actorsPrefix+"{id}", h.closure(instance.ClosureServeActors, h.gate(federation.FlowIdentify, h.actor), h.closedActor))
	r.Handle("GET "+actorsPrefix+"{id}/{collection}", publish(h.collection))
	if h.o.Inbox != nil {
		r.Handle("POST "+sharedInboxPath, h.closure(instance.ClosureFederate, h.sharedInbox, nil))
		r.Handle("POST "+actorsPrefix+"{id}/"+collInbox, h.closure(instance.ClosureFederate, h.actorInbox, nil))
	}
	r.Handle("GET "+blockSyncPath, h.closure(instance.ClosureFederate, h.gate(federation.FlowProtect, h.blockSync), nil))
	r.Handle("GET "+objectsPrefix+"{id}", publish(h.object))
	r.Handle("GET "+objectsPrefix+"{id}/"+activitySegment, publish(h.object))
	r.Handle("GET "+objectsPrefix+"{id}/"+repliesSegment, publish(h.replies))
	r.Handle("GET "+emojisPrefix+"{id}", publish(h.emoji))
	for _, kind := range appcontent.InteractionKinds {
		r.Handle("GET "+authorizationsPrefix(kind)+"{id}", publish(h.authorization(kind)))
	}
	r.Handle("GET "+activitiesPrefix+"{id}", publish(h.activity))
	r.Handle("GET "+contextsPrefix+"{id}", publish(h.conversation))
	// A wildcard cannot share a path segment with "@", so every single-segment GET that no
	// more specific pattern serves comes here; profilePage passes those that are not profile
	// pages to the HTML handler.
	r.Handle("GET /{name}", http.HandlerFunc(h.profilePage))
}

// Response headers.
const (
	cachePublic = "public, max-age=60"
	// cachePrivate marks a document that only its requester may see (ADR-0018).
	cachePrivate = "private, no-store"

	typeActivityJSON = "application/activity+json"
	typeJRD          = "application/jrd+json; charset=utf-8"
	typeXRD          = "application/xrd+xml; charset=utf-8"
	typeJSON         = "application/json; charset=utf-8"
	typeNodeInfo     = `application/json; profile="` + nodeInfoSchema + `#"`
)

// mode returns the federation mode for the request. A failure to read it is answered with 500,
// and ok is false.
func (h *Handler) mode(w http.ResponseWriter, r *http.Request) (mode federation.Mode, ok bool) {
	if h.o.Modes == nil {
		return federation.DefaultMode, true
	}
	mode, err := h.o.Modes.FederationMode(r.Context())
	if err != nil {
		h.o.Logger.ErrorContext(r.Context(), "activitypub: read the federation mode failed", slog.Any("error", err))
		h.report(r.Context(), err)
		h.o.Problem(w, r, http.StatusInternalServerError)
		return "", false
	}
	return mode, true
}

// gate serves next only when the federation mode lets flow through, and otherwise the 404 of a
// missing resource (ADR-0006).
func (h *Handler) gate(flow federation.Flow, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mode, ok := h.mode(w, r)
		if !ok {
			return
		}
		if !federation.Allows(mode, flow) {
			h.notFound(w, r)
			return
		}
		next(w, r)
	}
}

// closure serves open while the server is not closed (instance.ClosureFederate), closed while
// the closure runs op, and otherwise 410 Gone (ADR-0088 §2). A nil closed is gone whenever the
// server is closed.
func (h *Handler) closure(op instance.ClosureOperation, open, closed http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state := instance.ClosureNone
		if h.o.Closure != nil {
			var err error
			if state, err = h.o.Closure(r.Context()); err != nil {
				h.o.Logger.ErrorContext(r.Context(), "activitypub: read the service closure failed", slog.Any("error", err))
				h.report(r.Context(), err)
				h.o.Problem(w, r, http.StatusInternalServerError)
				return
			}
		}
		switch {
		case instance.ClosureAllows(state, instance.ClosureFederate):
			open(w, r)
		case closed != nil && instance.ClosureAllows(state, op):
			closed(w, r)
		default:
			h.gone(w, r)
		}
	}
}

// gone answers 410 Gone for a closed server or a deleted local actor: a GET under /ap/ gets a Tombstone of the requested
// id, and any other request the error response.
func (h *Handler) gone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, apPrefix) {
		h.o.Problem(w, r, http.StatusGone)
		return
	}
	id := federation.IRI((&url.URL{Scheme: "https", Host: h.o.Host, Path: r.URL.Path}).String())
	body, err := json.Marshal(tombstone{Context: as2Profile, ID: id, Type: federation.ObjectTombstone})
	if err != nil {
		h.o.Problem(w, r, http.StatusGone)
		return
	}
	writeBody(w, typeActivityJSON, cachePrivate, http.StatusGone, body)
}

// tombstone is the document of a gone object.
type tombstone struct {
	Context string                `json:"@context"`
	ID      federation.IRI        `json:"id"`
	Type    federation.ObjectType `json:"type"`
}

// notFound answers with the one 404 response that missing and hidden resources share.
func (h *Handler) notFound(w http.ResponseWriter, r *http.Request) {
	h.o.Problem(w, r, http.StatusNotFound)
}

// fail answers a lookup error: 404 for ErrNotFound, otherwise 500 after logging it.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errActorGone) {
		h.gone(w, r)
		return
	}
	if errors.Is(err, appaccount.ErrNotFound) || errors.Is(err, appfederation.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	h.o.Logger.ErrorContext(r.Context(), "activitypub lookup failed", slog.Any("error", err))
	h.report(r.Context(), err)
	h.o.Problem(w, r, http.StatusInternalServerError)
}

// report reports err, the cause of a 500 answer, to the operator (ADR-0103 §2); the reporter
// names the route.
func (h *Handler) report(ctx context.Context, err error) {
	h.o.Errors.Report(ctx, kernel.NewErrorEventSkip(err, "", 1)) // the stack starts with report's caller
}

// visible reports whether an actor may be presented: only active local actors are.
func visible(a appaccount.Actor) bool {
	return a.Account.IsLocal() && a.Lifecycle.Active()
}

// answers reports whether an actor answers for itself to the remote servers: a visible one, or a
// local one that its owner deactivated, which comes back (ADR-0089 §16, §17).
func answers(a appaccount.Actor) bool {
	return visible(a) || (a.Account.IsLocal() && a.Lifecycle.Deactivated())
}

// findVisible looks up an actor and hides the ones that may not be presented as missing.
func findVisible(a appaccount.Actor, err error) (appaccount.Actor, error) {
	if err != nil {
		return appaccount.Actor{}, err
	}
	if !visible(a) {
		return appaccount.Actor{}, appaccount.ErrNotFound
	}
	return a, nil
}

// writeJSON writes v as a cacheable public document of the content type ct.
func (h *Handler) writeJSON(w http.ResponseWriter, r *http.Request, ct string, v any) {
	h.writeJSONCache(w, r, ct, cachePublic, v)
}

// writeJSONCache writes v as a document of the content type ct with the Cache-Control
// cacheControl.
func (h *Handler) writeJSONCache(w http.ResponseWriter, r *http.Request, ct, cacheControl string, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		h.o.Logger.ErrorContext(r.Context(), "activitypub encode failed", slog.Any("error", err))
		h.report(r.Context(), err)
		h.o.Problem(w, r, http.StatusInternalServerError)
		return
	}
	writeBody(w, ct, cacheControl, http.StatusOK, body)
}

// writeBody writes a document with its status. Federation documents are fetched by other
// servers' backends and by browsers on other origins, so they are cross-origin resources
// (ADR-0019 §9).
func writeBody(w http.ResponseWriter, ct, cacheControl string, status int, body []byte) {
	hd := w.Header()
	hd.Set("Content-Type", ct)
	hd.Set("Cache-Control", cacheControl)
	hd.Set("Cross-Origin-Resource-Policy", "cross-origin")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}

// redirect answers with a redirect to location that may be cached like the document it
// points at.
func redirect(w http.ResponseWriter, r *http.Request, location string, status int) {
	w.Header().Set("Cache-Control", cachePublic)
	http.Redirect(w, r, location, status)
}

// wellKnown wraps a /.well-known endpoint: every response allows any origin to read it
// (RFC 7033 §5), and requests to a separate account domain are redirected to the host
// (ADR-0018).
func (h *Handler) wellKnown(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if h.o.AccountDomain != h.o.Host && strings.EqualFold(r.Host, h.o.AccountDomain) {
			// The target is always on the configured host; only the path and query are the request's.
			target := url.URL{Scheme: "https", Host: h.o.Host, Path: r.URL.Path, RawQuery: r.URL.RawQuery}
			http.Redirect(w, r, target.String(), http.StatusMovedPermanently)
			return
		}
		next(w, r)
	})
}
