// SPDX-License-Identifier: AGPL-3.0-only

package timelinetest

import (
	"fmt"
	"html"
	"reflect"
	"slices"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// richOpts are the text, media, and poll of a revision: text is what a local author typed, html
// the sanitized HTML of a remote post.
type richOpts struct {
	text, html string
	media      bool
	poll       bool
}

// richRevision fills rev with o, as the revision of a local post when s is local and of a remote
// post otherwise.
func (e *timelineEnv) richRevision(s content.Status, rev content.Revision, o richOpts) content.Revision {
	if s.IsLocal {
		rev.Source = &content.Source{Text: o.text, Format: content.SourceTextPlain}
		rev.Bodies = []content.Body{{Language: rev.Language, ContentHTML: "<p>" + html.EscapeString(o.text) + "</p>"}}
	} else {
		rev.Bodies = []content.Body{{Language: rev.Language, ContentHTML: o.html}}
	}
	rev.Attachments, rev.Poll = nil, nil
	if o.media {
		rev.Attachments = []content.Attachment{{Position: 0, MediaID: e.IDs.NewID(), Description: "a picture"}}
	}
	if o.poll {
		rev.Poll = &content.Poll{ID: e.IDs.NewID(), Options: []content.PollOption{{Position: 0, Title: "yes"}, {Position: 1, Title: "no"}}}
	}
	return rev
}

// rich creates a public status of author with o.
func (e *timelineEnv) rich(t *testing.T, author string, o richOpts) content.Status {
	t.Helper()
	s := e.NewStatus(author, content.VisibilityPublic)
	if !e.actors.Local(author) {
		s.IsLocal = false
		s.URI = "https://" + timelineRemoteDomain + "/statuses/" + s.ID
	}
	if err := e.create(t, s, e.richRevision(s, e.FirstRevision(s), o), "", ""); err != nil {
		t.Fatalf("create status: %v", err)
	}
	return s
}

// reviseRich inserts the next revision of s with o and emits StatusRevised.
func (e *timelineEnv) reviseRich(t *testing.T, s content.Status, o richOpts) {
	t.Helper()
	e.Clock.Advance(time.Millisecond)
	rev := e.richRevision(s, content.Revision{ID: e.IDs.NewID(), StatusID: s.ID, Language: "en", RevisedAt: e.Clock.Now()}, o)
	err := e.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		head, err := e.h.Statuses.Head(t.Context(), tx, s.ID)
		if err != nil {
			return err
		}
		rev.Seq = head.Seq + 1
		if err := e.h.Statuses.InsertRevision(t.Context(), tx, rev); err != nil {
			return err
		}
		return tx.Emit(t.Context(), appcontent.StatusRevised{Status: s, Revision: rev})
	})
	if err != nil {
		t.Fatalf("revise status %s: %v", s.ID, err)
	}
}

// profileNarrowed checks the profile of author for an anonymous viewer, narrowed by f.
func (e *timelineEnv) profileNarrowed(t *testing.T, when, author string, f apptimeline.ProfileFilter, want ...string) {
	t.Helper()
	p, err := e.svc.Profile(t.Context(), anonymous, author, f, apptimeline.Query{Limit: apptimeline.MaxLimit})
	expectPage(t, fmt.Sprintf("Profile(%+v) %s", f, when), p, err, want...)
}

const (
	remoteMention = `<a href="https://remote.example/@carol" class="u-url mention">@<span>carol</span></a>`
	remoteHashtag = `<a href="https://remote.example/tags/cats" class="mention hashtag" rel="tag">#<span>cats</span></a>`
)

// timelineProfileMediaAndLinks checks the Media and Links tabs of a profile: OnlyLinks lists the
// posts, and the boosts of posts, whose text links to a page that is not a mention, a hashtag, or
// a URL of this instance, whatever their media or poll; OnlyMedia those with attachments; both
// together those with both.
func timelineProfileMediaAndLinks(t *testing.T, e *timelineEnv) {
	alice, bob := e.account(true), e.account(false)
	e.rich(t, alice, richOpts{text: "just words"})
	link := e.rich(t, alice, richOpts{text: "read https://example.com/post please"})
	e.rich(t, alice, richOpts{text: "hi @" + "bob@remote.example and #cats"})
	e.rich(t, alice, richOpts{text: "my own https://my.example/@alice/statuses/1"})
	linkMedia := e.rich(t, alice, richOpts{text: "https://example.com/gallery", media: true})
	linkPoll := e.rich(t, alice, richOpts{text: "vote on https://example.com/proposal", poll: true})
	media := e.rich(t, alice, richOpts{text: "a photo", media: true})
	e.rich(t, alice, richOpts{text: "a poll", poll: true})

	bobsLink := e.rich(t, bob, richOpts{html: `<p>` + remoteMention + ` <a href="https://example.net/article">example.net/article</a></p>`})
	bobsTags := e.rich(t, bob, richOpts{html: `<p>` + remoteMention + ` ` + remoteHashtag + ` <a href="https://remote.example/users/dave">@dave</a> <a href="https://my.example/@alice">my.example/@alice</a></p>`})
	bobsMedia := e.rich(t, bob, richOpts{html: `<p>look</p>`, media: true})
	boostOfLink := e.boost(t, alice, bobsLink)
	e.boost(t, alice, bobsTags)
	boostOfMedia := e.boost(t, alice, bobsMedia)

	e.profileNarrowed(t, "", alice, apptimeline.ProfileFilter{OnlyLinks: true}, link.ID, linkMedia.ID, linkPoll.ID, boostOfLink.ID)
	e.profileNarrowed(t, "", alice, apptimeline.ProfileFilter{OnlyMedia: true}, linkMedia.ID, media.ID, boostOfMedia.ID)
	e.profileNarrowed(t, "", alice, apptimeline.ProfileFilter{OnlyMedia: true, OnlyLinks: true}, linkMedia.ID)
	e.profileNarrowed(t, "", alice, apptimeline.ProfileFilter{OnlyLinks: true, ExcludeBoosts: true}, link.ID, linkMedia.ID, linkPoll.ID)
	e.profileNarrowed(t, "", bob, apptimeline.ProfileFilter{OnlyLinks: true}, bobsLink.ID)
	e.profileNarrowed(t, "", bob, apptimeline.ProfileFilter{OnlyMedia: true}, bobsMedia.ID)
}

// timelineProfileMediaPages checks that a page of the Media or the Links tab holds the limit while
// older entries with media or a link remain, however many entries without them lie between.
func timelineProfileMediaPages(t *testing.T, e *timelineEnv) {
	alice := e.account(true)
	var media, links []string
	for i := range 5 {
		media = append(media, e.rich(t, alice, richOpts{text: fmt.Sprintf("photo %d", i), media: true}).ID)
		for range 3 {
			e.public(t, alice)
		}
		links = append(links, e.rich(t, alice, richOpts{text: fmt.Sprintf("https://example.com/%d", i)}).ID)
		for range 3 {
			e.public(t, alice)
		}
	}
	for _, tc := range []struct {
		f    apptimeline.ProfileFilter
		want []string
	}{
		{apptimeline.ProfileFilter{OnlyMedia: true}, newestFirst(media...)},
		{apptimeline.ProfileFilter{OnlyLinks: true}, newestFirst(links...)},
	} {
		var pages [][]string
		q := apptimeline.Query{Limit: 2}
		for range 5 {
			p, err := e.svc.Profile(t.Context(), anonymous, alice, tc.f, q)
			if err != nil {
				t.Fatalf("Profile: %v", err)
			}
			pages = append(pages, entryIDs(p))
			if p.Next == "" {
				break
			}
			q.Before = p.Next
		}
		// A last page may come back empty when the previous one ended on the oldest entry.
		if n := len(pages); n > 1 && len(pages[n-1]) == 0 {
			pages = pages[:n-1]
		}
		if wantPages := [][]string{tc.want[0:2], tc.want[2:4], tc.want[4:5]}; !reflect.DeepEqual(pages, wantPages) {
			t.Errorf("Profile(%+v) pages of 2 = %v, want %v", tc.f, pages, wantPages)
		}
	}
}

// timelineMediaAndLinksFollowEdits checks that an edit that adds or removes a link or media moves
// the post and its boosts in or out of the tabs, and that the rebuild of the projections derives
// what the current revisions have again.
func timelineMediaAndLinksFollowEdits(t *testing.T, e *timelineEnv) {
	alice, bob := e.account(true), e.account(false)
	post := e.rich(t, alice, richOpts{text: "plain"})
	bobs := e.rich(t, bob, richOpts{html: "<p>plain</p>"})
	boost := e.boost(t, alice, bobs)
	links := apptimeline.ProfileFilter{OnlyLinks: true}
	media := apptimeline.ProfileFilter{OnlyMedia: true}
	tabs := func(when string, wantLinks, wantMedia []string) {
		t.Helper()
		e.profileNarrowed(t, when, alice, links, wantLinks...)
		e.profileNarrowed(t, when, alice, media, wantMedia...)
	}
	tabs("before the edits", nil, nil)

	e.reviseRich(t, post, richOpts{text: "now with https://example.com/news"})
	e.reviseRich(t, bobs, richOpts{html: "<p>now with a picture</p>", media: true})
	tabs("after adding a link and media", []string{post.ID}, []string{boost.ID})

	e.reviseRich(t, post, richOpts{text: "a picture instead", media: true})
	e.reviseRich(t, bobs, richOpts{html: `<p><a href="https://example.net/a">example.net/a</a></p>`})
	tabs("after swapping them", []string{boost.ID}, []string{post.ID})

	// A link that is only a mention, a hashtag, or of this instance is no link.
	e.reviseRich(t, post, richOpts{text: "see https://my.example/about #cats"})
	e.reviseRich(t, bobs, richOpts{html: `<p>` + remoteMention + ` ` + remoteHashtag + `</p>`})
	tabs("after removing them", nil, nil)

	e.reviseRich(t, post, richOpts{text: "https://example.com/again", media: true})
	e.reviseRich(t, bobs, richOpts{html: `<p><a href="https://example.net/b">example.net/b</a></p>`, poll: true})
	tabs("after the last edits", []string{post.ID, boost.ID}, []string{post.ID})

	incremental, err := e.h.Timeline.Snapshot(t.Context())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	flagged := slices.IndexFunc(incremental.Entries, func(en apptimeline.Entry) bool { return en.HasMedia && en.HasLink })
	if flagged < 0 {
		t.Fatalf("Snapshot = %+v, want an entry with media and a link", incremental.Entries)
	}
	// The rebuild derives the flags from the current revisions, not from what the table held: wipe
	// them first.
	for _, s := range []content.Status{post, bobs} {
		if err := e.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
			return e.h.Timeline.UpdateRevision(t.Context(), tx, s.ID, apptimeline.EntryRevision{Language: "en", Seq: 99})
		}); err != nil {
			t.Fatalf("UpdateRevision: %v", err)
		}
	}
	tabs("after wiping the flags", nil, nil)
	sources := []apptimeline.Source{apptimeline.ContentSource(e.h.Statuses, e.h.Interactions), apptimeline.GraphSource(e.h.Graph)}
	if err := apptimeline.RebuildProjections(t.Context(), e.h.UnitOfWork, e.h.Timeline, timelineLocalHosts, sources...); err != nil {
		t.Fatalf("RebuildProjections: %v", err)
	}
	rebuilt, err := e.h.Timeline.Snapshot(t.Context())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if !reflect.DeepEqual(rebuilt.Entries, incremental.Entries) {
		t.Errorf("rebuilt entries differ from the incremental ones:\n rebuilt:     %+v\n incremental: %+v", rebuilt.Entries, incremental.Entries)
	}
	tabs("after the rebuild", []string{post.ID, boost.ID}, []string{post.ID})
}
