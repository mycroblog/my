// SPDX-License-Identifier: AGPL-3.0-only

package activitypub

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/mycroblog/my/internal/app/kernel"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/internal/domain/instance"
)

// instanceActorUsername is the preferredUsername and WebFinger username of the instance actor:
// the account domain, as Mastodon names its instance actor. Local usernames cannot contain
// dots, so it never collides with a user unless the domain has no dot.
func (h *Handler) instanceActorUsername() string { return h.o.AccountDomain }

// actorDocument builds the document of a visible local actor.
func (h *Handler) actorDocument(ctx context.Context, a appaccount.Actor) (federation.ActorDocument, error) {
	images, err := appfederation.LocalActorImages(ctx, h.o.Images, a)
	if err != nil {
		return federation.ActorDocument{}, err
	}
	if images.Emojis, err = appfederation.LocalActorEmojis(ctx, h.o.EmojiTags, h.o.Host, a); err != nil {
		return federation.ActorDocument{}, err
	}
	if images.AlsoKnownAs, err = appfederation.LocalActorAliases(ctx, h.o.Aliases, a); err != nil {
		return federation.ActorDocument{}, err
	}
	if images.MovedTo, err = appfederation.LocalActorMovedTo(ctx, h.o.Moves, a); err != nil {
		return federation.ActorDocument{}, err
	}
	return appfederation.LocalActorDocument(h.o.Host, h.o.AccountDomain, a, h.instanceActorUsername(), images), nil
}

// keyDocument is the minimal actor document that authorized fetch serves to a request without
// a verified signature: what a server needs to verify the actor's signatures and to address it,
// with the properties Mastodon keeps in the same case (id, type, preferredUsername, inbox,
// publicKey, endpoints), the webfinger that names its handle (FEP-2c59), the assertionMethod that holds the key of the actor's integrity proofs
// (FEP-521a, FEP-8b32), the generator that names the signatures this server accepts (FEP-844e), and the movedTo of an actor that moved, which Misskey reads when the
// actor's Move arrives (ADR-0089) and which a federation mode that sends the Move must serve.
type keyDocument struct {
	Context           []any                         `json:"@context"`
	ID                federation.IRI                `json:"id"`
	Type              federation.ActorType          `json:"type"`
	PreferredUsername string                        `json:"preferredUsername"`
	Webfinger         string                        `json:"webfinger,omitempty"`
	Inbox             federation.IRI                `json:"inbox"`
	PublicKey         *federation.PublicKeyDocument `json:"publicKey,omitempty"`
	AssertionMethod   []federation.MultikeyDocument `json:"assertionMethod,omitempty"`
	Endpoints         map[string]federation.IRI     `json:"endpoints"`
	MovedTo           federation.IRI                `json:"movedTo,omitempty"`
	Generator         *federation.GeneratorDocument `json:"generator,omitempty"`
}

// keyDocumentOf returns the minimal document of a full actor document.
func keyDocumentOf(doc federation.ActorDocument) keyDocument {
	return keyDocument{
		Context: doc.Context, ID: doc.ID, Type: doc.Type, PreferredUsername: doc.PreferredUsername, Webfinger: doc.Webfinger,
		Inbox: doc.Inbox, PublicKey: doc.PublicKey, AssertionMethod: doc.AssertionMethod, Endpoints: doc.Endpoints, MovedTo: doc.MovedTo,
		Generator: doc.Generator,
	}
}

// actor serves GET /ap/actors/{id}: the actor document, or for a request that prefers HTML
// a 303 redirect to the profile page (ADR-0018). Under authorized fetch (FR-408), a request
// without a verified signature gets the minimal document that verifying the actor's signatures
// needs, so that any server can still fetch the key; the instance actor's document is minimal
// already and is served whole to everyone, so that servers that also use authorized fetch can
// fetch each other's instance actors to verify the instance actors' signed fetches.
//
// A local actor that moderation suspends (suspend, ban) is served, not hidden, until it is
// deleted: its document is emptied and marked suspended, with its key, so that other servers
// show the suspension and can verify the actor's Delete (federation.md §1, ADR-0058). So is a
// local actor that its owner deactivated, until it comes back or is deleted (ADR-0089 §17).
//
// A deleted local actor answers 410 with a Tombstone from its deleted event on, also after the
// erasure, so that a server that missed the Delete can tell gone from missing (ADR-0018 §12). A
// request that prefers HTML gets the 404 of a deleted post instead.
//
// The federation mode decides the rest (ADR-0006): Register serves the actors only when it
// identifies (404 when it is off), and when it does not publish (inbound) a user's document is
// the minimal one for everyone, as authorized fetch serves it to an unsigned request, so that
// remote servers verify the signatures of its Follows without seeing its profile.
func (h *Handler) actor(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Accept")
	a, suspended, err := h.lookupActor(r, r.PathValue("id"))
	if errors.Is(err, errActorGone) && parseAccept(r.Header.Get("Accept")).prefersHTML() {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	doc, err := h.actorDocument(r.Context(), a)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if suspended {
		doc = doc.Suspend()
	}
	if doc.URL != "" && parseAccept(r.Header.Get("Accept")).prefersHTML() {
		redirect(w, r, doc.URL, http.StatusSeeOther)
		return
	}
	if a.Account.ActorType == account.ActorApplication {
		h.writeJSON(w, r, typeActivityJSON, doc)
		return
	}
	mode, ok := h.mode(w, r)
	if !ok {
		return
	}
	if !federation.Allows(mode, federation.FlowPublish) {
		h.writeJSON(w, r, typeActivityJSON, keyDocumentOf(doc))
		return
	}
	acc, ok := h.authorize(w, r, false)
	if !ok {
		return
	}
	if acc.refused() {
		h.writeJSONCache(w, r, typeActivityJSON, acc.cache(false), keyDocumentOf(doc))
		return
	}
	h.writeJSONCache(w, r, typeActivityJSON, acc.cache(true), doc)
}

// closedActor serves GET /ap/actors/{id} while the service closure delivers its Deletes
// (ADR-0088 §2): a local user's document is the suspended one (ADR-0058: an empty profile marked
// suspended, with its key and the movedTo of an actor that moved), so that the receivers of its
// Delete can verify it and follow its move, to every requester, whatever the federation mode;
// the instance actor's document is served whole.
func (h *Handler) closedActor(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Accept")
	a, _, err := h.lookupActor(r, r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	doc, err := h.actorDocument(r.Context(), a)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if a.Account.ActorType != account.ActorApplication {
		doc = doc.Suspend()
	}
	h.writeJSONCache(w, r, typeActivityJSON, cachePrivate, doc)
}

// errActorGone reports a deleted local actor to the lookups that present an actor: Handler.fail
// answers it with 410.
var errActorGone = errors.New("activitypub: the local actor is deleted")

// findPresented is findVisible for the lookups that tell a deleted local actor from a missing one
// and that still answer for a deactivated one: the redirect of the profile page and WebFinger. A
// remote actor stays missing.
func findPresented(a appaccount.Actor, err error) (appaccount.Actor, error) {
	if err == nil && a.Account.IsLocal() && a.Deleted() {
		return appaccount.Actor{}, errActorGone
	}
	if err == nil && answers(a) {
		return a, nil
	}
	return findVisible(a, err)
}

// lookupID finds the visible local actor with an id from a URI.
func (h *Handler) lookupID(r *http.Request, id string) (appaccount.Actor, error) {
	if !kernel.ValidID(id) {
		return appaccount.Actor{}, appaccount.ErrNotFound
	}
	return findVisible(h.o.Accounts.FindByID(r.Context(), id))
}

// lookupResource finds the actor that a WebFinger resource names by its id: as lookupID, also one
// that its owner deactivated, and errActorGone for a deleted local actor.
func (h *Handler) lookupResource(r *http.Request, id string) (appaccount.Actor, error) {
	if !kernel.ValidID(id) {
		return appaccount.Actor{}, appaccount.ErrNotFound
	}
	return findPresented(h.o.Accounts.FindByID(r.Context(), id))
}

// lookupActor finds the local actor with an id from a URI that GET of the actor presents: a
// visible one, a suspended one that is not deleted, whatever its lifecycle (a ban schedules its
// deletion), or one that its owner deactivated. suspended tells the latter two. A deleted local
// actor fails with errActorGone.
func (h *Handler) lookupActor(r *http.Request, id string) (a appaccount.Actor, suspended bool, err error) {
	if !kernel.ValidID(id) {
		return appaccount.Actor{}, false, appaccount.ErrNotFound
	}
	a, err = h.o.Accounts.FindByID(r.Context(), id)
	if err != nil {
		return appaccount.Actor{}, false, err
	}
	if a.Account.IsLocal() && a.Deleted() {
		return appaccount.Actor{}, false, errActorGone
	}
	if h.o.Suspensions != nil && a.Account.IsLocal() && !a.IsInstanceActor() {
		if suspended, err = h.o.Suspensions.AccountFederationSuspended(r.Context(), a.Account.ID); err != nil {
			return appaccount.Actor{}, false, err
		}
	}
	suspended = suspended || (a.Account.IsLocal() && a.Lifecycle.Deactivated())
	if !suspended && !visible(a) {
		return appaccount.Actor{}, false, appaccount.ErrNotFound
	}
	return a, suspended, nil
}

// lookupUsername finds the local actor with a username that answers: a user, or the instance actor
// under instanceActorUsername. A deleted local actor fails with errActorGone.
func (h *Handler) lookupUsername(r *http.Request, username string) (appaccount.Actor, error) {
	a, err := h.o.Accounts.FindByHandle(r.Context(), username, account.LocalDomain)
	if errors.Is(err, appaccount.ErrNotFound) && strings.EqualFold(username, h.instanceActorUsername()) {
		a, err = h.o.Accounts.InstanceActor(r.Context())
	}
	return findPresented(a, err)
}

// profilePage serves GET /@{username}. An ActivityPub request is redirected to the actor id
// with 302 (ADR-0018), so that pasting a profile URL into a remote search finds the actor;
// any other request gets the HTML of the web client. Single-segment paths without "@" are
// the web client's.
func (h *Handler) profilePage(w http.ResponseWriter, r *http.Request) {
	if _, ok := cutAt(r.PathValue("name")); !ok {
		h.page(w, r)
		return
	}
	w.Header().Add("Vary", "Accept")
	if !AsksForActivityPub(r) {
		h.html(w, r)
		return
	}
	h.closure(instance.ClosureFederate, h.gate(federation.FlowIdentify, h.profileRedirect), nil)(w, r)
}

// profileRedirect redirects an ActivityPub request for the profile page /@{username} to the
// actor id.
func (h *Handler) profileRedirect(w http.ResponseWriter, r *http.Request) {
	username, _ := cutAt(r.PathValue("name"))
	if account.ValidateUsername(username) != nil {
		h.notFound(w, r)
		return
	}
	a, err := h.lookupUsername(r, username)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if a.Local == nil { // the instance actor has no profile page
		h.notFound(w, r)
		return
	}
	redirect(w, r, a.Account.URI, http.StatusFound)
}

// html serves the page of the web client, or 404 without one.
func (h *Handler) html(w http.ResponseWriter, r *http.Request) {
	if h.o.HTML == nil {
		h.notFound(w, r)
		return
	}
	h.o.HTML.ServeHTTP(w, r)
}

// cutAt returns the username of a profile page path segment "@username".
func cutAt(segment string) (string, bool) {
	s, ok := strings.CutPrefix(segment, "@")
	return s, ok && s != ""
}
