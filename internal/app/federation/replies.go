// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"fmt"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/domain/federation"
)

// EmbeddedReplies is the number of replies that the Note answering a GET of a status embeds
// (ADR-0018 §16).
const EmbeddedReplies = 5

// Replies returns the page after the cursor after ("" for the first) of the replies collection of
// a local status (GET /ap/objects/{id}/replies, ADR-0018 §16), with its ID: the IRIs of its direct
// replies, local and remote, that are public or unlisted and that an anonymous visitor may see,
// oldest first, appcontent.ConversationPageSize at a time. The answer is the same for every
// requester. An item left out still moves the cursor, so a page may be short or empty and still
// have a next page. A status that an anonymous visitor may not see, a deleted one, a remote one,
// and one that does not exist fail with an error wrapping ErrNotFound alike.
func (o *Objects) Replies(ctx context.Context, statusID, after string) (federation.RepliesPage, error) {
	if o.d.Conversations == nil {
		return federation.RepliesPage{}, fmt.Errorf("replies to %s: %w", statusID, ErrNotFound)
	}
	uri, err := o.PageStatusURI(ctx, statusID)
	if err != nil {
		return federation.RepliesPage{}, err
	}
	items, cursor, err := o.openReplies(ctx, statusID, after, appcontent.ConversationPageSize)
	if err != nil {
		return federation.RepliesPage{}, err
	}
	collection, next := federation.RepliesOf(federation.IRI(uri)), federation.IRI("")
	if cursor != "" {
		next = federation.OldestFirstPage(collection, cursor)
	}
	page := federation.NewRepliesPage(collection, items, next)
	page.ID = federation.OldestFirstPage(collection, after)
	return page, nil
}

// embedReplies returns note, the Note of the status statusID, with its first EmbeddedReplies
// replies in its replies collection.
func (o *Objects) embedReplies(ctx context.Context, note federation.NoteDocument, statusID string) (federation.NoteDocument, error) {
	items, cursor, err := o.openReplies(ctx, statusID, "", EmbeddedReplies)
	if err != nil {
		return federation.NoteDocument{}, err
	}
	if cursor == "" {
		return note.WithReplies(items, ""), nil
	}
	if len(items) == 0 {
		// None of the first replies may be listed: the next page is the first one.
		cursor = ""
	}
	return note.WithReplies(items, federation.OldestFirstPage(federation.RepliesOf(note.ID), cursor)), nil
}

// openReplies returns the IRIs of the replies of a page that an anonymous visitor may see, and the
// cursor of the next page, "" on the last one.
func (o *Objects) openReplies(ctx context.Context, statusID, after string, limit int) ([]federation.IRI, string, error) {
	replies, next, err := o.d.Conversations.OpenReplies(ctx, statusID, after, limit)
	if err != nil {
		return nil, "", err
	}
	visible, err := o.visibleAmong(ctx, Requester{}, appcontent.ConversationPage{Statuses: replies})
	if err != nil {
		return nil, "", err
	}
	var items []federation.IRI
	for _, st := range replies {
		if visible[st.ID] {
			items = append(items, federation.IRI(st.URI))
		}
	}
	return items, next, nil
}
