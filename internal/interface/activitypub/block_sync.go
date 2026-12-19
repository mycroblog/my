// SPDX-License-Identifier: AGPL-3.0-only

package activitypub

import (
	"net/http"
	"net/url"
	"strings"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/domain/federation"
)

// paramAfter is the cursor of a page of the list of blocks after the first.
const paramAfter = "after"

// blockSync serves GET /ap/block_synchronization: the blocks that local accounts made of the
// accounts on the server of the request's signer, and no other (FEP-070c). It always needs a
// verified signature (401). A server that this one does not federate with gets 403, never an empty
// list, which would tell it to lift every block it recorded.
func (h *Handler) blockSync(w http.ResponseWriter, r *http.Request) {
	if h.o.BlockLists == nil {
		h.notFound(w, r)
		return
	}
	ctx := r.Context()
	req, err := h.o.Objects.Authenticate(ctx, appfederation.NewSignedRequest(&url.URL{Scheme: "https", Host: h.o.Host}, r, nil))
	switch {
	case err != nil:
		h.authenticateFailed(w, r, err)
		return
	case req.Refused:
		h.o.Problem(w, r, http.StatusForbidden)
		return
	case req.Anonymous() || req.Origin == "":
		h.unauthorized(w, r)
		return
	}
	q := r.URL.Query()
	after := q.Get(paramAfter)
	paged := q.Get(paramPage) != ""
	list, err := h.o.BlockLists.List(ctx, req.Origin, paged, after)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	etag := `"` + list.Digest.String() + `"`
	w.Header().Set("ETag", etag)
	if noneMatch(r.Header.Values("If-None-Match"), etag) {
		w.Header().Set("Cache-Control", cachePrivate)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	id := appfederation.BlockSyncURI(h.o.Host)
	c := orderedCollection{
		Context: federation.BlockSyncLDContext(), ID: id, Type: "OrderedCollection", TotalItems: int64(list.Total),
		BlockSynchronizationDigest: list.Digest.String(),
	}
	if list.Paged && !paged {
		c.First = blockPageURI(id, "")
		h.writeJSONCache(w, r, typeActivityJSON, cachePrivate, c)
		return
	}
	items := make([]any, len(list.Items))
	for i, p := range list.Items {
		items[i] = p.Document()
	}
	c.OrderedItems = &items
	if paged {
		c.ID, c.Type, c.PartOf = blockPageURI(id, after), "OrderedCollectionPage", id
		if list.Next != "" {
			c.Next = blockPageURI(id, list.Next)
		}
	}
	h.writeJSONCache(w, r, typeActivityJSON, cachePrivate, c)
}

// blockPageURI returns the IRI of the page of the list id after the cursor after ("" for the first).
func blockPageURI(id, after string) string {
	q := url.Values{paramPage: {"true"}}
	if after != "" {
		q.Set(paramAfter, after)
	}
	return id + "?" + q.Encode()
}

// noneMatch reports whether the If-None-Match values name etag, whose opaque part has no comma, by
// the weak comparison of RFC 9110 §13.1.2.
func noneMatch(values []string, etag string) bool {
	for _, v := range values {
		for tag := range strings.SplitSeq(v, ",") {
			if tag = strings.TrimSpace(tag); tag == "*" || strings.TrimPrefix(tag, "W/") == etag {
				return true
			}
		}
	}
	return false
}
