// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"slices"
	"testing"

	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// statusInsertsMentions checks InsertMentions, which a new status uses in place of
// ReplaceMentions: on a status that has no mentions yet it stores the same mentions as
// ReplaceMentions, and none for an empty list; and a status created with mentions has them.
func statusInsertsMentions(t *testing.T, e *StatusEnv) {
	ctx := t.Context()
	author, bob, carol := e.IDs.NewID(), e.IDs.NewID(), e.IDs.NewID()
	replaced := e.NewStatus(author, content.VisibilityPublic)
	e.mustCreate(t, replaced)
	inserted := e.NewStatus(author, content.VisibilityPublic)
	e.mustCreate(t, inserted)
	none := e.NewStatus(author, content.VisibilityPublic)
	e.mustCreate(t, none)
	if err := e.H.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := e.H.Statuses.ReplaceMentions(ctx, tx, replaced.ID, []string{bob, carol}); err != nil {
			return err
		}
		if err := e.H.Statuses.InsertMentions(ctx, tx, inserted.ID, []string{carol, bob}); err != nil {
			return err
		}
		return e.H.Statuses.InsertMentions(ctx, tx, none.ID, nil)
	}); err != nil {
		t.Fatal(err)
	}
	created := e.NewStatus(author, content.VisibilityDirect)
	e.mustCreate(t, created, bob, carol)

	mentions, err := e.H.Statuses.ListMentions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	of := func(s content.Status) []string {
		var out []string
		for _, m := range mentions {
			if m.StatusID == s.ID {
				out = append(out, m.AccountID)
			}
		}
		slices.Sort(out)
		return out
	}
	want := []string{bob, carol}
	slices.Sort(want)
	if got := of(replaced); !slices.Equal(got, want) {
		t.Errorf("mentions after ReplaceMentions = %v, want %v", got, want)
	}
	if got := of(inserted); !slices.Equal(got, want) {
		t.Errorf("mentions after InsertMentions = %v, want %v, as ReplaceMentions stores them", got, want)
	}
	if got := of(none); len(got) != 0 {
		t.Errorf("mentions after InsertMentions of none = %v, want none", got)
	}
	if got := of(created); !slices.Equal(got, want) {
		t.Errorf("mentions of a status created with mentions = %v, want %v", got, want)
	}
}
