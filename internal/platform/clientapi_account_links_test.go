// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"slices"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	domcontent "github.com/mycroblog/my/internal/domain/content"
)

// TestProfileListsThePostsWithALink checks GET /accounts/{id}/statuses?only_links=true on the real
// database: the account's posts and boosts of posts with a link in the text, including one with a
// poll, and no post whose only links are mentions, hashtags, or URLs of this instance; full pages
// while older ones remain; and an edit that adds or removes the link moves the post.
func TestProfileListsThePostsWithALink(t *testing.T) {
	t.Parallel()
	e := newTimelineAPI(t)
	alice, bob := e.user(t, "alice"), e.user(t, "bob")
	first := e.post(t, alice, "read https://example.com/first", domcontent.VisibilityPublic, "en")
	e.post(t, alice, "hello @bob and #cats", domcontent.VisibilityPublic, "en")
	e.post(t, alice, "my own https://example.test/@alice", domcontent.VisibilityPublic, "en")
	poll, err := e.app.Content.Create(t.Context(), appcontent.CreateInput{
		AuthorAccountID: alice.accountID, TextInput: appcontent.TextInput{Text: "which? https://example.org/options", Language: "en"},
		Visibility: domcontent.VisibilityPublic, Poll: &domcontent.PollInput{Options: []string{"this", "that"}, Duration: time.Hour},
	})
	if err != nil {
		t.Fatalf("Create(a poll): %v", err)
	}
	plain := e.post(t, alice, "just words", domcontent.VisibilityPublic, "en")
	boost := e.boost(t, alice, e.post(t, bob, "bob's https://example.net/news", domcontent.VisibilityPublic, "en"))
	e.boost(t, alice, e.post(t, bob, "bob's words", domcontent.VisibilityPublic, "en"))
	for range 3 {
		e.post(t, alice, "more words", domcontent.VisibilityPublic, "en")
	}

	path := "/accounts/" + alice.accountID + "/statuses?only_links=true"
	pages := e.all(t, &bob, path, 2, nil)
	if want := []string{boost, poll.Status.ID, first}; !slices.Equal(slices.Concat(pages...), want) {
		t.Errorf("posts with a link = %v, want %v", pages, want)
	}
	if len(pages[0]) != 2 {
		t.Errorf("first page = %v, want 2 posts while older ones remain", pages[0])
	}

	// An edit that adds a link brings the post in; one that removes it takes it out.
	edit := func(statusID, text string) {
		t.Helper()
		if _, err := e.app.Content.Edit(t.Context(), appcontent.EditInput{
			AccountID: alice.accountID, StatusID: statusID, TextInput: appcontent.TextInput{Text: text, Language: "en"},
		}); err != nil {
			t.Fatalf("Edit(%q): %v", text, err)
		}
	}
	edit(plain, "now https://example.com/added")
	edit(first, "no link any more #cats")
	if got, want := slices.Concat(e.all(t, nil, path, 5, nil)...), []string{boost, plain, poll.Status.ID}; !slices.Equal(got, want) {
		t.Errorf("posts with a link after the edits = %v, want %v", got, want)
	}
	// only_media narrows to the posts with media, which none of these has; together with
	// only_links, to those with both.
	for _, q := range []string{"?only_media=true", "?only_media=true&only_links=true"} {
		if page := e.page(t, &bob, "/accounts/"+alice.accountID+"/statuses"+q); len(page.Items) != 0 {
			t.Errorf("%s = %v, want none", q, itemIDs(page))
		}
	}
}
