// SPDX-License-Identifier: AGPL-3.0-only

package timelinetest

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"

	appcontent "github.com/mycroblog/my/internal/app/content"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
)

// mediaLinksVisibilities are the visibilities that the media and links contracts list.
var mediaLinksVisibilities = []appcontent.Visibility{appcontent.VisibilityPublic, appcontent.VisibilityUnlisted}

// profileOf lists a page of the profile of author for viewer, narrowed by q.
func (r *timelineRepo) profileOf(t *testing.T, viewer, author timelineAuthor, q apptimeline.ProfileQuery) ([]apptimeline.Entry, error) {
	t.Helper()
	if q.Window.Limit == 0 {
		q.Window = r.window(viewer)
	}
	q.AuthorAccountID = author.id
	if q.Visibilities == nil {
		q.Visibilities = mediaLinksVisibilities
	}
	return r.repo.ListProfile(t.Context(), q)
}

// timelineRepoProfileMediaAndLinks checks OnlyMedia and OnlyLinks of ListProfile: each keeps the
// entries that have media or a link, a boost by those of the status it boosts, both together the
// entries with both, and they narrow the tagged posts and the posts without boosts as well.
func timelineRepoProfileMediaAndLinks(t *testing.T, r *timelineRepo) {
	alice, bob, viewer := r.local(), r.remote(), r.local()
	tag := r.ids.NewID()
	plain := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{})
	media := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{media: true})
	link := r.post(t, alice, appcontent.VisibilityUnlisted, entryOpts{link: true})
	both := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{media: true, link: true})
	taggedMedia := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{media: true, tags: []string{tag}})
	taggedLink := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{link: true, tags: []string{tag}})
	taggedPlain := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{tags: []string{tag}})
	replyWithMedia := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{media: true, reply: true})
	boostOfMedia := r.boost(t, alice, r.post(t, bob, appcontent.VisibilityPublic, entryOpts{media: true}))
	boostOfLink := r.boost(t, alice, r.post(t, bob, appcontent.VisibilityPublic, entryOpts{link: true}))
	boostOfPlain := r.boost(t, alice, r.post(t, bob, appcontent.VisibilityPublic, entryOpts{}))
	// Another author's posts with media and links are not alice's.
	r.post(t, viewer, appcontent.VisibilityPublic, entryOpts{media: true, link: true})

	for _, tc := range []struct {
		name string
		q    apptimeline.ProfileQuery
		want []apptimeline.Entry
	}{
		{"no filter", apptimeline.ProfileQuery{}, []apptimeline.Entry{
			plain, media, link, both, taggedMedia, taggedLink, taggedPlain, replyWithMedia, boostOfMedia, boostOfLink, boostOfPlain,
		}},
		{"OnlyMedia", apptimeline.ProfileQuery{OnlyMedia: true}, []apptimeline.Entry{media, both, taggedMedia, replyWithMedia, boostOfMedia}},
		{"OnlyLinks", apptimeline.ProfileQuery{OnlyLinks: true}, []apptimeline.Entry{link, both, taggedLink, boostOfLink}},
		{"OnlyMedia and OnlyLinks", apptimeline.ProfileQuery{OnlyMedia: true, OnlyLinks: true}, []apptimeline.Entry{both}},
		{"OnlyMedia without boosts or replies", apptimeline.ProfileQuery{OnlyMedia: true, ExcludeBoosts: true, ExcludeReplies: true}, []apptimeline.Entry{media, both, taggedMedia}},
		{"OnlyMedia of a tag", apptimeline.ProfileQuery{OnlyMedia: true, TagID: tag}, []apptimeline.Entry{taggedMedia}},
		{"OnlyLinks of a tag", apptimeline.ProfileQuery{OnlyLinks: true, TagID: tag}, []apptimeline.Entry{taggedLink}},
		{"OnlyLinks of the public posts", apptimeline.ProfileQuery{OnlyLinks: true, Visibilities: []appcontent.Visibility{appcontent.VisibilityPublic}}, []apptimeline.Entry{both, taggedLink, boostOfLink}},
	} {
		got, err := r.profileOf(t, viewer, alice, tc.q)
		checkTimeline(t, "ListProfile("+tc.name+")", got, err, tc.want...)
	}
}

// timelineRepoProfileMediaPages checks that ListProfile narrows in the query: a page of OnlyMedia or
// OnlyLinks holds Limit entries while older ones remain, however many entries without them lie
// between.
func timelineRepoProfileMediaPages(t *testing.T, r *timelineRepo) {
	alice, viewer := r.local(), r.local()
	var media, links []apptimeline.Entry
	for i := range 5 {
		media = append(media, r.post(t, alice, appcontent.VisibilityPublic, entryOpts{media: true}))
		for range 3 {
			r.post(t, alice, appcontent.VisibilityPublic, entryOpts{})
		}
		links = append(links, r.post(t, alice, appcontent.VisibilityPublic, entryOpts{link: true, language: []string{"en", "ja"}[i%2]}))
		for range 3 {
			r.post(t, alice, appcontent.VisibilityPublic, entryOpts{})
		}
	}
	for _, tc := range []struct {
		name string
		q    apptimeline.ProfileQuery
		want []apptimeline.Entry
	}{
		{"OnlyMedia", apptimeline.ProfileQuery{OnlyMedia: true}, media},
		{"OnlyLinks", apptimeline.ProfileQuery{OnlyLinks: true}, links},
	} {
		want := timelineNewestFirst(tc.want...)
		var pages [][]string
		before := ""
		for range len(want) + 1 {
			q := tc.q
			q.Window = apptimeline.Window{ViewerAccountID: viewer.id, Before: before, Limit: 2, Now: r.clock.Now()}
			got, err := r.profileOf(t, viewer, alice, q)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) == 0 {
				break
			}
			pages = append(pages, timelineIDsOf(got))
			before = got[len(got)-1].ID
		}
		if wantPages := [][]string{want[0:2], want[2:4], want[4:5]}; !reflect.DeepEqual(pages, wantPages) {
			t.Errorf("ListProfile(%s) pages of 2 = %v, want %v", tc.name, pages, wantPages)
		}
	}
}

// timelineRepoMediaAndLinksRevisions checks that UpdateRevision gives the post and the boosts of a
// status what its revision has, moving them in and out of OnlyMedia and OnlyLinks, unless the
// entries already have that seq or a later one.
func timelineRepoMediaAndLinksRevisions(t *testing.T, r *timelineRepo) {
	ctx := t.Context()
	alice, bob, viewer := r.local(), r.remote(), r.local()
	post := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{})
	bobs := r.post(t, bob, appcontent.VisibilityPublic, entryOpts{})
	boost := r.boost(t, alice, bobs)
	update := func(statusID string, rev apptimeline.EntryRevision) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error { return r.repo.UpdateRevision(ctx, tx, statusID, rev) })
	}
	lists := func(when string, media, links []apptimeline.Entry) {
		t.Helper()
		got, err := r.profileOf(t, viewer, alice, apptimeline.ProfileQuery{OnlyMedia: true})
		checkTimeline(t, "ListProfile(OnlyMedia) "+when, got, err, media...)
		got, err = r.profileOf(t, viewer, alice, apptimeline.ProfileQuery{OnlyLinks: true})
		checkTimeline(t, "ListProfile(OnlyLinks) "+when, got, err, links...)
	}
	has := func(when string, en apptimeline.Entry, media, link bool) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			got, err := r.repo.Entry(ctx, tx, en.ID)
			if err != nil {
				return err
			}
			if got.HasMedia != media || got.HasLink != link {
				t.Errorf("Entry(%s) %s has media %t and a link %t, want %t and %t", en.ID, when, got.HasMedia, got.HasLink, media, link)
			}
			return nil
		})
	}
	lists("before any edit", nil, nil)

	update(post.StatusID, apptimeline.EntryRevision{Language: "en", Seq: 2, HasLink: true})
	update(bobs.StatusID, apptimeline.EntryRevision{Language: "en", Seq: 2, HasMedia: true})
	lists("after adding them", []apptimeline.Entry{boost}, []apptimeline.Entry{post})
	has("after adding media", boost, true, false)
	has("after adding media", bobs, true, false)

	// A revision that the entries already have, or an older one, changes nothing.
	update(post.StatusID, apptimeline.EntryRevision{Language: "en", Seq: 2})
	update(bobs.StatusID, apptimeline.EntryRevision{Language: "en", Seq: 1})
	lists("after stale revisions", []apptimeline.Entry{boost}, []apptimeline.Entry{post})

	update(post.StatusID, apptimeline.EntryRevision{Language: "en", Seq: 3, HasMedia: true})
	update(bobs.StatusID, apptimeline.EntryRevision{Language: "en", Seq: 3, HasLink: true})
	lists("after swapping them", []apptimeline.Entry{post}, []apptimeline.Entry{boost})

	update(post.StatusID, apptimeline.EntryRevision{Language: "en", Seq: 4})
	update(bobs.StatusID, apptimeline.EntryRevision{Language: "en", Seq: 4})
	lists("after removing them", nil, nil)
	has("after removing them", boost, false, false)
	if snap, err := r.repo.Snapshot(ctx); err != nil {
		t.Fatal(err)
	} else {
		for _, en := range snap.Entries {
			if en.HasMedia || en.HasLink {
				t.Errorf("Snapshot entry %s has media %t and a link %t, want neither", en.ID, en.HasMedia, en.HasLink)
			}
		}
	}
}

// timelineRepoMediaAndLinksReplayed checks that the entries that a rebuild writes (InsertReplayed)
// keep their media and links, which Snapshot and ListProfile read back.
func timelineRepoMediaAndLinksReplayed(t *testing.T, r *timelineRepo) {
	ctx := t.Context()
	alice, bob, viewer := r.local(), r.remote(), r.local()
	media := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{media: true})
	link := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{link: true})
	r.post(t, alice, appcontent.VisibilityPublic, entryOpts{})
	boost := r.boost(t, alice, r.post(t, bob, appcontent.VisibilityPublic, entryOpts{media: true, link: true}))
	before, err := r.repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		if err := r.repo.DeleteProjection(ctx, tx); err != nil {
			return err
		}
		return r.repo.InsertReplayed(ctx, tx, slices.Clone(before.Entries), nil, nil, nil)
	})
	after, err := r.repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after.Entries, before.Entries) {
		t.Errorf("Snapshot entries after InsertReplayed = %+v, want %+v", after.Entries, before.Entries)
	}
	for _, tc := range []struct {
		q    apptimeline.ProfileQuery
		want []apptimeline.Entry
	}{
		{apptimeline.ProfileQuery{OnlyMedia: true}, []apptimeline.Entry{media, boost}},
		{apptimeline.ProfileQuery{OnlyLinks: true}, []apptimeline.Entry{link, boost}},
	} {
		got, err := r.profileOf(t, viewer, alice, tc.q)
		checkTimeline(t, fmt.Sprintf("ListProfile(%+v) after InsertReplayed", tc.q), got, err, tc.want...)
	}
}
