// SPDX-License-Identifier: AGPL-3.0-only

package timelinetest

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
)

// timelineRepoNewEntry checks InsertTags and InsertDirectRecipients, which a new entry uses in
// place of ReplaceTags and ReplaceDirectRecipients: on an entry that has none yet they store the
// same rows and count the same tag usage as the Replace methods.
func timelineRepoNewEntry(t *testing.T, r *timelineRepo) {
	ctx := t.Context()
	alice, bob, carol := r.local(), r.remote(), r.local()
	tagA, tagB := r.ids.NewID(), r.ids.NewID()

	replaced := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{})
	replacedAt := r.clock.Now()
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return r.repo.ReplaceTags(ctx, tx, replaced, []string{tagA, tagB, tagA}, replacedAt)
	})
	inserted := r.post(t, bob, appcontent.VisibilityPublic, entryOpts{})
	insertedAt := r.clock.Now()
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return r.repo.InsertTags(ctx, tx, inserted, []string{tagA, tagB, tagA}, insertedAt)
	})
	none := r.post(t, alice, appcontent.VisibilityPublic, entryOpts{})
	dReplaced := r.post(t, alice, appcontent.VisibilityDirect, entryOpts{})
	dInserted := r.post(t, alice, appcontent.VisibilityDirect, entryOpts{})
	dNone := r.post(t, alice, appcontent.VisibilityDirect, entryOpts{})
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		if err := r.repo.ReplaceDirectRecipients(ctx, tx, dReplaced.ID, []string{bob.id, carol.id}); err != nil {
			return err
		}
		if err := r.repo.InsertDirectRecipients(ctx, tx, dInserted.ID, []string{carol.id, bob.id}); err != nil {
			return err
		}
		if err := r.repo.InsertDirectRecipients(ctx, tx, dNone.ID, nil); err != nil {
			return err
		}
		return r.repo.InsertTags(ctx, tx, none, nil, r.clock.Now())
	})

	snap, err := r.repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tagsOf := func(e apptimeline.Entry) []apptimeline.TagEntry {
		var out []apptimeline.TagEntry
		for _, te := range snap.TagEntries {
			if te.EntryID == e.ID {
				out = append(out, te)
			}
		}
		slices.SortFunc(out, func(a, b apptimeline.TagEntry) int { return cmp.Compare(a.TagID, b.TagID) })
		return out
	}
	wantTags := func(e apptimeline.Entry, author timelineAuthor, at time.Time) []apptimeline.TagEntry {
		var out []apptimeline.TagEntry
		for _, tag := range sorted([]string{tagA, tagB}) {
			out = append(out, apptimeline.TagEntry{
				TagID: tag, EntryID: e.ID, AuthorAccountID: author.id, Visibility: e.Visibility, IsLocal: e.IsLocal, RevisedAt: at,
			})
		}
		return out
	}
	if got, want := tagsOf(replaced), wantTags(replaced, alice, replacedAt); !equalTagEntries(got, want) {
		t.Errorf("tag entries after ReplaceTags = %+v, want %+v", got, want)
	}
	if got, want := tagsOf(inserted), wantTags(inserted, bob, insertedAt); !equalTagEntries(got, want) {
		t.Errorf("tag entries after InsertTags = %+v, want %+v, as ReplaceTags stores them", got, want)
	}
	if got := tagsOf(none); len(got) != 0 {
		t.Errorf("tag entries after InsertTags of no tags = %+v, want none", got)
	}

	usage, err := r.repo.TagUsageOf(ctx, []string{tagA, tagB})
	if err != nil {
		t.Fatal(err)
	}
	want := []apptimeline.TagUsage{
		{TagID: tagA, StatusesCount: 2, LastUsedAt: insertedAt},
		{TagID: tagB, StatusesCount: 2, LastUsedAt: insertedAt},
	}
	slices.SortFunc(want, func(a, b apptimeline.TagUsage) int { return cmp.Compare(a.TagID, b.TagID) })
	if !reflect.DeepEqual(usage, want) {
		t.Errorf("TagUsageOf after ReplaceTags and InsertTags = %+v, want %+v", usage, want)
	}

	recipientsOf := func(e apptimeline.Entry) []string {
		var out []string
		for _, d := range snap.DirectRecipients {
			if d.EntryID == e.ID {
				out = append(out, d.RecipientAccountID)
			}
		}
		return sorted(out)
	}
	if got, want := recipientsOf(dReplaced), sorted([]string{bob.id, carol.id}); !slices.Equal(got, want) {
		t.Errorf("direct recipients after ReplaceDirectRecipients = %v, want %v", got, want)
	}
	if got, want := recipientsOf(dInserted), sorted([]string{bob.id, carol.id}); !slices.Equal(got, want) {
		t.Errorf("direct recipients after InsertDirectRecipients = %v, want %v, as ReplaceDirectRecipients stores them", got, want)
	}
	if got := recipientsOf(dNone); len(got) != 0 {
		t.Errorf("direct recipients after InsertDirectRecipients of none = %v, want none", got)
	}
}

func equalTagEntries(a, b []apptimeline.TagEntry) bool {
	return slices.EqualFunc(a, b, func(x, y apptimeline.TagEntry) bool {
		xt, yt := x.RevisedAt, y.RevisedAt
		x.RevisedAt, y.RevisedAt = time.Time{}, time.Time{}
		return x == y && xt.Equal(yt)
	})
}
