// SPDX-License-Identifier: AGPL-3.0-only

package gatheringtest

import (
	"context"
	"slices"
	"testing"
	"time"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/gathering"
	"github.com/mycroblog/my/pkg/testkit"
)

// readAll reads the pages of read by limit until a page is not full.
func readAll(t *testing.T, limit int, read func(after string, limit int) ([]string, error)) []string {
	t.Helper()
	var out []string
	after := ""
	for range 20 {
		ids, err := read(after, limit)
		if err != nil || len(ids) > limit {
			t.Fatalf("a page of %d after %q = %v, %v", limit, after, ids, err)
		}
		out = append(out, ids...)
		if len(ids) < limit {
			return out
		}
		after = ids[len(ids)-1]
	}
	t.Fatalf("the pages of %d do not end", limit)
	return nil
}

// voters checks Voters and Participants (ADR-0161 §18): whoever answered a candidate, no included,
// once however many they answered, a page at a time, in a transaction and outside; not who answered
// only a withdrawn candidate, nor the voters of another event; and once the date is confirmed, the
// participants are those who go or may go.
func voters(t *testing.T, e *dueEnv) {
	ctx := t.Context()
	v := e.createPoll(t, alice, settings("Meetup", gathering.VisibilityPublic), 3)
	other := e.createPoll(t, alice, settings("Other", gathering.VisibilityPublic), 1)
	cs := e.candidateList(t, alice, v.ID)
	e.vote(t, bob, v.ID, cs[0].ID, gathering.VoteYes)
	e.vote(t, bob, v.ID, cs[1].ID, gathering.VoteNo)
	e.vote(t, carol, v.ID, cs[0].ID, gathering.VoteNo)
	e.vote(t, dave, v.ID, cs[2].ID, gathering.VoteYes)
	e.vote(t, erin, v.ID, cs[2].ID, gathering.VoteYes)
	e.vote(t, erin, v.ID, cs[0].ID, gathering.VoteMaybe)
	e.vote(t, frank, other.ID, e.candidateList(t, alice, other.ID)[0].ID, gathering.VoteYes)

	check := func(what string, want []string) {
		t.Helper()
		for _, limit := range []int{1, 2, 10} {
			got := readAll(t, limit, func(after string, limit int) ([]string, error) {
				return e.h.Gathering.Voters(ctx, nil, v.ID, after, limit)
			})
			if !slices.Equal(got, want) {
				t.Errorf("%s: Voters by %d = %v, want %v", what, limit, got, want)
			}
		}
		if err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			got, err := e.h.Gathering.Voters(ctx, tx, v.ID, want[0], 10)
			if err == nil && !slices.Equal(got, want[1:]) {
				t.Errorf("%s: Voters in a transaction after the first = %v, want %v", what, got, want[1:])
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	participants := func(what string, want []string) {
		t.Helper()
		view, err := e.svc.Get(ctx, alice, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, limit := range []int{1, 10} {
			got := readAll(t, limit, func(after string, limit int) ([]string, error) {
				return e.svc.Participants(ctx, view, after, limit)
			})
			if !slices.Equal(got, want) {
				t.Errorf("%s: Participants by %d = %v, want %v", what, limit, got, want)
			}
		}
	}
	check("three candidates", sortedIDs(bob, carol, dave, erin))
	if err := e.svc.WithdrawCandidate(ctx, alice, v.ID, cs[2].ID); err != nil {
		t.Fatalf("WithdrawCandidate: %v", err)
	}
	check("one candidate withdrawn", sortedIDs(bob, carol, erin))
	participants("the date poll", sortedIDs(bob, carol, erin))

	if _, err := e.svc.Confirm(ctx, alice, v.ID, cs[0].ID); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	participants("confirmed", sortedIDs(bob, erin))
	e.answer(t, frank, v.ID, gathering.AnswerGoing)
	e.answer(t, bob, v.ID, gathering.AnswerDeclined)
	participants("after more answers", sortedIDs(erin, frank))
}

// blockedNotice is a notice of a blocked attendee: who is told, and of whom.
type blockedNotice struct{ recipient, attendee string }

// blockedNotifier keeps the notices of the blocked attendees that it is given.
type blockedNotifier struct {
	t       *testing.T
	notices []blockedNotice
}

func (n *blockedNotifier) NotifyEventTx(_ context.Context, _ uow.Tx, notice appnotification.EventNotice, recipients []string) error {
	if notice.Kind != appnotification.EventBlockedAttendee {
		return nil
	}
	if notice.SourceAccountID != "" {
		n.t.Errorf("the notice of a blocked attendee is from %s, want nobody", notice.SourceAccountID)
	}
	for _, r := range recipients {
		n.notices = append(n.notices, blockedNotice{recipient: r, attendee: notice.Ref})
	}
	return nil
}

// runNotifications runs the jobs of the notifications in the outbox, and those they enqueue, and
// returns the notices of the blocked attendees.
func (e *dueEnv) runNotifications(t *testing.T) []blockedNotice {
	t.Helper()
	rec := &blockedNotifier{t: t}
	svc := appgathering.NewService(appgathering.Deps{
		Repository: e.h.Gathering, UnitOfWork: e.h.UnitOfWork, Clock: e.clock, IDs: testkit.NewIDGenerator(e.clock),
		Members: e.members, Relations: e.relations, Outbox: e.outbox, Notifier: rec,
	})
	for range 20 {
		jobs := e.outbox.Take()
		if len(jobs) == 0 {
			return rec.notices
		}
		for _, j := range jobs {
			if j.Type != appgathering.JobNotify {
				continue
			}
			if res := svc.Notify(t.Context(), queue.Job{Type: j.Type, Payload: j.Payload, IdempotencyKey: j.IdempotencyKey, Attempt: 1}); !res.IsDone() {
				t.Fatalf("Notify(%s) = %+v", j.Payload, res)
			}
		}
	}
	t.Fatal("the jobs of the notifications do not end")
	return nil
}

// organizerBlocksAttendee checks that the organizer is told as any attendee is: an organizer whose
// own answer the confirmation carries over learns that someone they block goes too, and one who did
// not answer does not (ADR-0161 §18). The person who joined is told nothing.
func organizerBlocksAttendee(t *testing.T, e *dueEnv) {
	for _, attends := range []bool{true, false} {
		v := e.createPoll(t, alice, settings("Meetup", gathering.VisibilityPublic), 1)
		only := e.candidateList(t, alice, v.ID)[0].ID
		var want []blockedNotice
		if attends {
			e.vote(t, alice, v.ID, only, gathering.VoteYes)
			want = []blockedNotice{{recipient: alice, attendee: bob}}
		}
		e.relations.unblock(alice, bob)
		e.vote(t, bob, v.ID, only, gathering.VoteMaybe)
		e.relations.block(alice, bob)
		e.clock.Advance(time.Minute)
		if _, err := e.svc.Confirm(t.Context(), alice, v.ID, only); err != nil {
			t.Fatalf("Confirm: %v", err)
		}
		if got := e.runNotifications(t); !slices.Equal(got, want) {
			t.Errorf("the organizer attends %v: notices %+v, want %+v", attends, got, want)
		}
	}
}
