// SPDX-License-Identifier: AGPL-3.0-only

package activitypub

import (
	"net/http"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/federation"
)

// replies serves GET /ap/objects/{id}/replies: the direct replies to a public or unlisted local
// status that anyone may see, oldest first, as a Collection that embeds its first page, ?page=true,
// or with the page parameter as the page after ?min_id={cursor} (ADR-0018 §16). Every requester
// gets the same list, but as for a conversation only the answer to an unsigned request is cached
// publicly. The replies of any other status get 404.
func (h *Handler) replies(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	q := r.URL.Query()
	after, paged := q.Get(paramMinID), q.Get(paramPage) != ""
	if !kernel.ValidID(id) || (after != "" && !kernel.ValidID(after)) {
		h.notFound(w, r)
		return
	}
	acc, ok := h.authorize(w, r, true)
	if !ok {
		return
	}
	if acc.refused() {
		h.unauthorized(w, r)
		return
	}
	// The answer is the same for every requester: a key that is not stored is not waited for.
	cache := acc.cache(acc.requester.Anonymous() && !acc.keyPending())
	h.settle(w, r, &acc, true)
	if !paged {
		after = ""
	}
	page, err := h.o.Objects.Replies(r.Context(), id, after)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if paged {
		page.Context = contextActivityStreams
		h.writeJSONCache(w, r, typeActivityJSON, cache, page)
		return
	}
	out := federation.NewRepliesDocument(page.PartOf, page)
	out.Context = contextActivityStreams
	h.writeJSONCache(w, r, typeActivityJSON, cache, out)
}
