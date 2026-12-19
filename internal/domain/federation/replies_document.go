// SPDX-License-Identifier: AGPL-3.0-only

package federation

import "net/url"

// RepliesDocument is the replies collection of a local status (ADR-0018 §16): a Collection that
// embeds its first page and has no totalItems. Context is set on the top-level document only.
type RepliesDocument struct {
	Context string      `json:"@context,omitempty"`
	ID      IRI         `json:"id"`
	Type    string      `json:"type"`
	First   RepliesPage `json:"first"`
}

// RepliesPage is a CollectionPage of a replies collection: the IRIs of the replies, oldest first.
// Items is always present. Next is left out when no reply can follow. The page that a Note embeds
// has no ID, since it is not the page served at an IRI. Context is set on the top-level document
// only.
type RepliesPage struct {
	Context string `json:"@context,omitempty"`
	ID      IRI    `json:"id,omitempty"`
	Type    string `json:"type"`
	PartOf  IRI    `json:"partOf"`
	Next    IRI    `json:"next,omitempty"`
	Items   []IRI  `json:"items"`
}

// RepliesOf returns the IRI of the replies collection of the local object id (ADR-0018:
// {object}/replies).
func RepliesOf(id IRI) IRI { return id + "/replies" }

// NewRepliesPage returns the page of the replies collection with items, without an ID.
func NewRepliesPage(collection IRI, items []IRI, next IRI) RepliesPage {
	return RepliesPage{Type: "CollectionPage", PartOf: collection, Next: next, Items: nonNil(items)}
}

// NewRepliesDocument returns the replies collection id that embeds first.
func NewRepliesDocument(id IRI, first RepliesPage) RepliesDocument {
	return RepliesDocument{ID: id, Type: "Collection", First: first}
}

// WithReplies returns n with its replies collection embedded: a first page with items, then the
// page next ("" for none).
func (n NoteDocument) WithReplies(items []IRI, next IRI) NoteDocument {
	id := RepliesOf(n.ID)
	c := NewRepliesDocument(id, NewRepliesPage(id, items, next))
	n.Replies = &c
	return n
}

// OldestFirstPage returns the IRI of the page of a collection in the oldest-first order that
// starts after the cursor after ("" for the first page): ?min_id={cursor}&page=true, as Mastodon
// names them.
func OldestFirstPage(collection IRI, after string) IRI {
	q := url.Values{"page": {"true"}}
	if after != "" {
		q.Set("min_id", after)
	}
	return collection + IRI("?"+q.Encode())
}
