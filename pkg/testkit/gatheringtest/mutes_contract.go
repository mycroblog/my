// SPDX-License-Identifier: AGPL-3.0-only

package gatheringtest

import (
	"slices"
	"testing"
	"time"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/domain/gathering"
	"github.com/mycroblog/my/pkg/testkit"
)

// createAt creates a public event of organizer that starts hours after the start of schedule and
// lasts half an hour, and returns its ID.
func (e *env) createAt(t *testing.T, organizer string, hours int) string {
	t.Helper()
	start := e.schedule().StartsAt.Add(time.Duration(hours) * time.Hour)
	v, err := e.svc.Create(t.Context(), organizer, appgathering.CreateInput{
		Settings: settings("Muted", gathering.VisibilityPublic),
		Schedule: gathering.Schedule{StartsAt: start, EndsAt: start.Add(30 * time.Minute)},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return v.ID
}

// wantFullPages checks that q lists want to viewer in pages of every size, each full but the last.
func (e *env) wantFullPages(t *testing.T, what, viewer string, q appgathering.ListQuery, want []string) {
	t.Helper()
	for _, limit := range []int{1, 2, 3, 40} {
		q.Limit, q.After = limit, nil
		got := []string{}
		for n := 1; ; n++ {
			page, next, err := e.svc.List(t.Context(), viewer, q)
			if err != nil {
				t.Fatalf("%s, by %d: List: %v", what, limit, err)
			}
			if len(page) > limit || next != nil && len(page) < limit || n > 1 && len(page) == 0 {
				t.Errorf("%s, by %d: page %d has %d events (more after it: %v), want it full or the last", what, limit, n, len(page), next != nil)
			}
			for _, v := range page {
				got = append(got, v.ID)
			}
			if next == nil {
				break
			}
			if n > 60 {
				t.Fatalf("%s, by %d: the list does not end", what, limit)
			}
			q.After = next
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s, by %d: %v, want %v", what, limit, got, want)
		}
	}
}

func reversed(ids []string) []string {
	out := slices.Clone(ids)
	slices.Reverse(out)
	return out
}

// listMuted checks which events of a muted organizer the lists keep (ADR-0161 §18): those that the
// viewer answered, declined included, co-organizes, or holds an invitation to; that a mute of a
// co-organizer hides nothing; that the list of the organizer and the event itself still show every
// one; and that the others, and the viewer after the mute, list them all.
func listMuted(t *testing.T, e *env) {
	ctx := t.Context()
	stranger := e.createAt(t, alice, 0)
	going := e.createAt(t, alice, 1)
	maybe := e.createAt(t, alice, 2)
	declined := e.createAt(t, alice, 3)
	invited := e.createAt(t, alice, 4)
	revoked := e.createAt(t, alice, 5)
	coorganized := e.createAt(t, alice, 6)
	helped := e.createAt(t, carol, 7)
	other := e.createAt(t, dave, 8)
	e.answer(t, bob, going, gathering.AnswerGoing)
	e.answer(t, bob, maybe, gathering.AnswerMaybe)
	e.answer(t, bob, declined, gathering.AnswerDeclined)
	for _, id := range []string{invited, revoked} {
		if _, err := e.svc.Invite(ctx, alice, id, bob); err != nil {
			t.Fatalf("Invite: %v", err)
		}
	}
	if err := e.svc.RevokeInvitation(ctx, alice, revoked, bob); err != nil {
		t.Fatalf("RevokeInvitation: %v", err)
	}
	if _, err := e.svc.AssignCoorganizer(ctx, alice, coorganized, bob); err != nil {
		t.Fatalf("AssignCoorganizer: %v", err)
	}
	if _, err := e.svc.AssignCoorganizer(ctx, carol, helped, alice); err != nil {
		t.Fatalf("AssignCoorganizer: %v", err)
	}
	ofAlice := []string{stranger, going, maybe, declined, invited, revoked, coorganized}
	all := append(slices.Clone(ofAlice), helped, other)
	kept := []string{going, maybe, declined, invited, coorganized, helped, other}

	for _, ended := range []bool{false, true} {
		what, order := "upcoming", slices.Clone[[]string]
		if ended {
			what, order = "ended", reversed
			e.clock.Advance(48 * time.Hour)
		}
		q := appgathering.ListQuery{Ended: ended}
		e.relations.mute(bob, alice, true)
		e.wantFullPages(t, what+", for who mutes the organizer", bob, q, order(kept))
		e.wantFullPages(t, what+" of the muted organizer", bob, appgathering.ListQuery{Ended: ended, OrganizerID: alice}, order(ofAlice))
		e.wantFullPages(t, what+", for the muted organizer", alice, q, order(all))
		e.wantFullPages(t, what+", for someone else", frank, q, order(all))
		for _, id := range all {
			if !e.sees(t, bob, id) {
				t.Errorf("%s: who mutes the organizer does not see the event %s by its ID", what, id)
			}
		}
		if views, err := e.svc.VisibleAmong(ctx, bob, all); err != nil || len(views) != len(all) {
			t.Errorf("%s: VisibleAmong = %d events, %v; want the %d", what, len(views), err, len(all))
		}
		e.relations.mute(bob, alice, false)
		e.wantFullPages(t, what+", after the mute", bob, q, order(all))
	}
}

// listMutedPages checks that the pages stay full and in order across the events of muted organizers
// (ADR-0161 §18), one or many in a row, and that the last page says so when only hidden events
// follow it.
func listMutedPages(t *testing.T, e *env) {
	muted := []string{alice, erin, frank}
	for _, id := range muted {
		e.relations.mute(bob, id, true)
	}
	// Each of the five visible events comes after a run of hidden ones, and one more run ends the list
	// either way.
	var want []string
	hour, hidden := 0, 0
	for _, run := range []int{1, 3, 9, 0, 2, 4} {
		for range run {
			e.createAt(t, muted[hidden%len(muted)], hour)
			hour++
			hidden++
		}
		if len(want) < 5 {
			want = append(want, e.createAt(t, dave, hour))
			hour++
		}
	}
	e.wantFullPages(t, "upcoming", bob, appgathering.ListQuery{}, want)
	e.clock.Advance(72 * time.Hour)
	e.wantFullPages(t, "ended", bob, appgathering.ListQuery{Ended: true}, reversed(want))

	// Someone who mutes every organizer lists nothing.
	viewer := testkit.NamedID("gathering-mutes-all")
	for _, id := range append(muted, dave) {
		e.relations.mute(viewer, id, true)
	}
	e.wantFullPages(t, "ended, muting every organizer", viewer, appgathering.ListQuery{Ended: true}, []string{})
}

// listMutedVoted checks that an answer to the candidate dates alone, a no included, keeps the event
// of a muted organizer in the lists (ADR-0161 §18), before the date is confirmed, after it, and once
// the event ended.
func listMutedVoted(t *testing.T, e *dueEnv) {
	ctx := t.Context()
	v := e.createPoll(t, alice, settings("Poll", gathering.VisibilityPublic), 2)
	cs := e.candidateList(t, bob, v.ID)
	e.vote(t, bob, v.ID, cs[0].ID, gathering.VoteYes)
	e.vote(t, carol, v.ID, cs[1].ID, gathering.VoteNo)
	viewers := map[string][]string{bob: {v.ID}, carol: {v.ID}, dave: {}}
	for viewer := range viewers {
		e.relations.mute(viewer, alice, true)
		got, err := e.svc.Get(ctx, viewer, v.ID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if voted := len(viewers[viewer]) > 0; got.Viewer.Voted != voted {
			t.Errorf("Viewer.Voted = %v, want %v", got.Viewer.Voted, voted)
		}
	}
	check := func(what string, ended bool) {
		t.Helper()
		for viewer, want := range viewers {
			e.wantFullPages(t, what, viewer, appgathering.ListQuery{Ended: ended}, want)
		}
	}
	check("unscheduled", false)
	if _, err := e.svc.Confirm(ctx, alice, v.ID, cs[0].ID); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	check("confirmed", false)
	e.clock.Advance(72 * time.Hour)
	check("ended", true)
}
