// SPDX-License-Identifier: AGPL-3.0-only

package activitypub

import (
	"log/slog"
	"net/http"
	"net/url"

	appfederation "github.com/mycroblog/my/internal/app/federation"
)

// access is who asks for an ActivityPub document, and whether authorized fetch (FR-408) is on.
type access struct {
	requester appfederation.Requester
	// authorizedFetch makes an anonymous requester refused and every answer that depends on
	// the signature private (ADR-0018).
	authorizedFetch bool
	// auth is the signature as the stored keys tell it, when authorized fetch is off; its key
	// may be pending (awaitKey, settle).
	auth appfederation.Authentication
	// signed is the request, verified again when awaitKey waits for a pending key.
	signed *appfederation.SignedRequest
}

// refused reports whether the request must be answered with 401: authorized fetch is on and
// the request carries no signature that verifies.
func (a access) refused() bool { return a.authorizedFetch && a.requester.Anonymous() }

// keyPending reports a signature whose key is not stored yet: the requester is anonymous until
// awaitKey resolves it.
func (a access) keyPending() bool { return a.auth.KeyPending() }

// cache returns the Cache-Control of an answer that anyone would get alike when public holds.
// Under authorized fetch every answer depends on the signature, so none is public.
func (a access) cache(public bool) string {
	if public && !a.authorizedFetch {
		return cachePublic
	}
	return cachePrivate
}

// authorize decides the access of an ActivityPub GET; ok is false after it wrote a 500. The
// signature is verified only when its answer depends on it: always for objects
// (requesterMatters), and for actors and collections only under authorized fetch, since
// without it they are the same for everyone. Under authorized fetch the owner of a key that is
// not stored is fetched before the answer, as for the inbox. Without it an object's signature
// is checked against the stored keys alone, and a key that is not stored is left pending: the
// handler waits for it only when the answer depends on the signer (ADR-0006 §4).
func (h *Handler) authorize(w http.ResponseWriter, r *http.Request, requesterMatters bool) (access, bool) {
	ctx := r.Context()
	af, err := h.o.Objects.AuthorizedFetch(ctx)
	if err != nil {
		h.o.Logger.ErrorContext(ctx, "activitypub authorized fetch setting failed", slog.Any("error", err))
		h.report(ctx, err)
		h.o.Problem(w, r, http.StatusInternalServerError)
		return access{}, false
	}
	a := access{authorizedFetch: af}
	if !af && !requesterMatters {
		return a, true
	}
	origin := &url.URL{Scheme: "https", Host: h.o.Host}
	a.signed = appfederation.NewSignedRequest(origin, r, nil)
	if af {
		a.requester, err = h.o.Objects.Authenticate(ctx, a.signed)
	} else if a.auth, err = h.o.Objects.AuthenticateStored(ctx, a.signed); err == nil {
		a.requester = a.auth.Requester
	}
	if err != nil {
		h.authenticateFailed(w, r, err)
		return access{}, false
	}
	return a, true
}

// awaitKey waits for the pending key of acc, within the GET's bound, when the answer depends on
// the signer; ok is false after it wrote a 500. A key that does not resolve in time leaves the
// request anonymous, and its owner is fetched later.
func (h *Handler) awaitKey(w http.ResponseWriter, r *http.Request, acc *access) bool {
	if !acc.keyPending() {
		return true
	}
	req, err := h.o.Objects.AwaitKey(r.Context(), acc.signed)
	if err != nil {
		h.authenticateFailed(w, r, err)
		return false
	}
	acc.requester, acc.auth = req, appfederation.Authentication{Requester: req}
	return true
}

// settle decides for a pending key after an answer to the anonymous requester: answered
// reports that the anonymous requester got the document, which then stands while the key's
// owner is fetched after the answer. Otherwise the answer may depend on the signer, and settle
// waits for the key; again reports that the requester changed and the document must be read
// once more. ok is false after it wrote a 500.
func (h *Handler) settle(w http.ResponseWriter, r *http.Request, acc *access, answered bool) (again, ok bool) {
	if !acc.keyPending() {
		return false, true
	}
	if answered {
		h.o.Objects.ResolveKeyLater(r.Context(), acc.auth.PendingKeyID)
		return false, true
	}
	if !h.awaitKey(w, r, acc) {
		return false, false
	}
	return !acc.requester.Anonymous(), true
}

func (h *Handler) authenticateFailed(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	h.o.Logger.ErrorContext(ctx, "activitypub authenticate failed", slog.Any("error", err))
	h.report(ctx, err)
	h.o.Problem(w, r, http.StatusInternalServerError)
}

// unauthorized answers a request that authorized fetch refuses. Accept-Signature names the
// RFC 9421 signature that would be accepted, which a double-knocking client follows.
func (h *Handler) unauthorized(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Accept-Signature", appfederation.AcceptSignatureGET)
	h.o.Problem(w, r, http.StatusUnauthorized)
}
