// SPDX-License-Identifier: AGPL-3.0-only

package gatheringtest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/account"
	appgathering "github.com/mycroblog/my/internal/app/gathering"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/gathering"
	"github.com/mycroblog/my/pkg/testkit"
)

// WithdrawalContract verifies what a block with an organizer ends (ADR-0161 §18) on the gathering
// repository of a database adapter, through its own methods and through appgathering.Service: the
// events that have not started, all and by host, the people with an answer, and the titles list as
// asked; a block either way with the organizer or a co-organizer withdraws the answer, the approval,
// and the votes, frees the place, and tells the person unless the block is theirs or they had
// declined; it removes a co-organizer; naming one does the same to the people in a block with them;
// a started or canceled event keeps its records; lifting the block brings nothing back; an answer
// that races the block does not survive it; and the upgrade step does the same and tells nobody.
func WithdrawalContract(t *testing.T, newHarness Factory) {
	t.Helper()
	cases := []struct {
		name string
		run  func(t *testing.T, e *withdrawalEnv)
	}{
		{"ListsTheUpcomingIDs", upcomingIDs},
		{"ListsTheRespondents", respondents},
		{"DeletesTheVotesOfAnAccount", deletesVotes},
		{"ReadsTheTitlesOfATime", titlesAt},
		{"WithdrawsAnswers", withdrawsAnswers},
		{"WithdrawsVotes", withdrawsVotes},
		{"RefusesAnswersAcrossABlock", refusesAcrossABlock},
		{"FreesThePlace", freesThePlace},
		{"BringsNothingBack", bringsNothingBack},
		{"KeepsTheInvitation", keepsTheInvitation},
		{"IgnoresALiftedBlock", ignoresALiftedBlock},
		{"RemovesACoorganizer", removesACoorganizer},
		{"RemovesOneOfTwoCoorganizers", removesOneOfTwoCoorganizers},
		{"AppliesToANamedCoorganizer", namesACoorganizer},
		{"KeepsStartedAndCanceledEvents", keepsStartedAndCanceled},
		{"AppliesToANewDateOfAStartedEvent", reschedulesAStartedEvent},
		{"RefusesAnAnswerThatABlockOvertakes", overtakesAnAnswer},
		{"WithdrawsAnAnswerThatRacesTheBlock", racesTheBlock},
		{"UpgradesWithoutTellingAnyone", upgradesBlockedAttendances},
		{"RebuildsAWithdrawal", rebuildsAWithdrawal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.run(t, newWithdrawalEnv(t, newHarness))
		})
	}
}

// withdrawalEnv is a dueEnv whose jobs run when the test drains them.
type withdrawalEnv struct {
	*dueEnv
	jobs *queue.JobHandlerRegistry
	told *endedNotifier
}

// endedNotifier records whom an event_attendance_ended is for, and checks that it says nothing but
// the event.
type endedNotifier struct {
	t   *testing.T
	mu  sync.Mutex
	got []string
}

func (n *endedNotifier) NotifyEventTx(_ context.Context, _ uow.Tx, ev appnotification.EventNotice, recipients []string) error {
	if ev.Kind != appnotification.EventAttendanceEnded {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if ev.SourceAccountID != "" || ev.Ref != "" || ev.Reason != "" || ev.Checkpoint != "" || ev.At.IsZero() ||
		ev.Mail.OrganizerID != "" || len(ev.Mail.CoorganizerIDs) != 0 || !ev.Mail.StartsAt.IsZero() {
		n.t.Errorf("the notice of an ended attendance = %+v, want the event and the time alone", ev)
	}
	n.got = append(n.got, recipients...)
	return nil
}

func newWithdrawalEnv(t *testing.T, newHarness Factory) *withdrawalEnv {
	t.Helper()
	projectors := &uow.Projectors{}
	h := newHarness(t, uow.Options{Retry: uow.RetryPolicy{MaxAttempts: 20}, Projectors: projectors})
	appgathering.RegisterProjectors(projectors, h.Gathering)
	appgathering.RegisterDueProjectors(projectors, h.Gathering)
	clock := testkit.NewClock(time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC))
	e := &withdrawalEnv{
		dueEnv: &dueEnv{
			env:    &env{h: h, clock: clock, members: newMembers(), relations: newRelations()},
			outbox: &testkit.RecordingOutbox{},
		},
		jobs: &queue.JobHandlerRegistry{}, told: &endedNotifier{t: t},
	}
	e.svc = appgathering.NewService(appgathering.Deps{
		Repository: h.Gathering, UnitOfWork: h.UnitOfWork, Clock: clock, IDs: testkit.NewIDGenerator(clock),
		Members: e.members, Relations: e.relations, Outbox: e.outbox, Notifier: e.told,
	})
	e.svc.RegisterNotificationProjectors(projectors)
	e.svc.RegisterBlockProjectors(projectors)
	e.svc.RegisterNotificationJobs(e.jobs, nil)
	e.svc.RegisterBlockJobs(e.jobs)
	return e
}

// drain runs the jobs in the outbox, and those they enqueue, until none is left.
func (e *withdrawalEnv) drain(t *testing.T) {
	t.Helper()
	for range 20 {
		jobs := e.outbox.Take()
		if len(jobs) == 0 {
			return
		}
		for _, j := range jobs {
			h, _, ok := e.jobs.Lookup(j.Type)
			if !ok {
				t.Fatalf("no handler of %s", j.Type)
			}
			if r := h(t.Context(), queue.Job{Type: j.Type, Payload: j.Payload, IdempotencyKey: j.IdempotencyKey, Attempt: 1}); !r.IsDone() {
				t.Fatalf("%s = %+v, want done", j.Type, r)
			}
		}
	}
	t.Fatal("the jobs kept enqueueing jobs")
}

// applyBlock makes blocker block blocked a minute after what came before, and runs what follows.
func (e *withdrawalEnv) applyBlock(t *testing.T, blocker, blocked string) {
	t.Helper()
	e.clock.Advance(time.Minute)
	e.relations.block(blocker, blocked)
	if err := e.svc.ApplyBlock(t.Context(), blocker, blocked); err != nil {
		t.Fatalf("ApplyBlock: %v", err)
	}
	e.drain(t)
}

// wantTold checks who was told since the last call that they no longer attend, once each.
func (e *withdrawalEnv) wantTold(t *testing.T, what string, want ...string) {
	t.Helper()
	e.drain(t)
	e.told.mu.Lock()
	got := sortedIDs(e.told.got...)
	e.told.got = nil
	e.told.mu.Unlock()
	if !slices.Equal(got, sortedIDs(want...)) {
		t.Errorf("%s: told %v, want %v", what, got, sortedIDs(want...))
	}
}

func (e *withdrawalEnv) name(t *testing.T, id, accountID string) {
	t.Helper()
	if _, err := e.svc.AssignCoorganizer(t.Context(), alice, id, accountID); err != nil {
		t.Fatalf("AssignCoorganizer: %v", err)
	}
	e.drain(t)
}

func (e *withdrawalEnv) coorganizerIDs(t *testing.T, id string) []string {
	t.Helper()
	rec, err := e.h.Gathering.FindGathering(t.Context(), nil, id)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, c := range rec.Coorganizers {
		out = append(out, c.AccountID)
	}
	return out
}

func (e *withdrawalEnv) respondents(t *testing.T, id string, limit int) []string {
	t.Helper()
	return readAll(t, limit, func(after string, limit int) ([]string, error) {
		return e.h.Gathering.Respondents(t.Context(), nil, id, after, limit)
	})
}

// wantAnswers checks the respondents of the event and their answers, "" for one who only voted: the
// records, the facts, the attendee list, and the count of those who go.
func (e *withdrawalEnv) wantAnswers(t *testing.T, what, id string, want map[string]gathering.Answer) {
	t.Helper()
	ctx := t.Context()
	var ids, attending []string
	going := 0
	for who, a := range want {
		ids = append(ids, who)
		if a.Attending() {
			attending = append(attending, who)
		}
		if a == gathering.AnswerGoing {
			going++
		}
	}
	if got := e.respondents(t, id, 10); !slices.Equal(got, sortedIDs(ids...)) {
		t.Errorf("%s: Respondents = %v, want %v", what, got, sortedIDs(ids...))
	}
	everyone := []string{alice, bob, carol, dave, erin, frank}
	facts, err := e.h.Gathering.AudienceFacts(ctx, nil, id, everyone)
	if err != nil {
		t.Fatal(err)
	}
	for _, who := range everyone {
		if facts[who].Answer != want[who] {
			t.Errorf("%s: AudienceFacts of %s answer %q, want %q", what, who, facts[who].Answer, want[who])
		}
		a, err := e.h.Gathering.FindAttendee(ctx, nil, id, who)
		if want[who] == "" {
			wantErr(t, what+": FindAttendee of "+who, err, appgathering.ErrNotFound)
		} else if err != nil || a.Answer != want[who] {
			t.Errorf("%s: FindAttendee(%s) = %+v, %v; want %s", what, who, a, err, want[who])
		}
	}
	as, err := e.h.Gathering.Attendees(ctx, nil, id, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, a := range as {
		listed = append(listed, a.AccountID)
	}
	if !slices.Equal(sortedIDs(listed...), sortedIDs(attending...)) {
		t.Errorf("%s: Attendees = %v, want %v", what, listed, attending)
	}
	rec, err := e.h.Gathering.FindGathering(ctx, nil, id)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Head.GoingCount != going {
		t.Errorf("%s: %d go, want %d", what, rec.Head.GoingCount, going)
	}
}

func upcomingIDs(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	soon := e.create(t, alice, settings("Soon", gathering.VisibilityPublic))
	shared := e.create(t, dave, settings("Shared", gathering.VisibilityInvited))
	if _, err := e.svc.AssignCoorganizer(ctx, dave, shared.ID, alice); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AssignCoorganizer(ctx, dave, shared.ID, carol); err != nil {
		t.Fatal(err)
	}
	left := e.create(t, dave, settings("Left", gathering.VisibilityPublic))
	if _, err := e.svc.AssignCoorganizer(ctx, dave, left.ID, carol); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RemoveCoorganizer(ctx, dave, left.ID, carol); err != nil {
		t.Fatal(err)
	}
	canceled := e.create(t, alice, settings("Canceled", gathering.VisibilityPublic))
	if _, err := e.svc.Cancel(ctx, alice, canceled.ID, ""); err != nil {
		t.Fatal(err)
	}
	poll := e.createPoll(t, bob, settings("Poll", gathering.VisibilityPublic), 1)
	start := soon.Confirmation.Schedule.StartsAt

	check := func(what string, now time.Time, hosts []string, want ...string) {
		t.Helper()
		read := func(tx uow.Tx, after string, limit int) ([]string, error) {
			if hosts == nil {
				return e.h.Gathering.UpcomingIDs(ctx, tx, now, after, limit)
			}
			return e.h.Gathering.HostedUpcomingIDs(ctx, tx, hosts, now, after, limit)
		}
		for _, limit := range []int{1, 2, 10} {
			got := readAll(t, limit, func(after string, limit int) ([]string, error) { return read(nil, after, limit) })
			if !slices.Equal(got, sortedIDs(want...)) {
				t.Errorf("%s, by %d: %v, want %v", what, limit, got, sortedIDs(want...))
			}
		}
		if err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			got, err := read(tx, "", 10)
			if err == nil && !slices.Equal(got, sortedIDs(want...)) {
				t.Errorf("%s, in a transaction: %v, want %v", what, got, sortedIDs(want...))
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	before := start.Add(-time.Minute)
	check("every event", before, nil, soon.ID, shared.ID, left.ID, poll.ID)
	check("alice's", before, []string{alice}, soon.ID, shared.ID)
	check("alice's and carol's, who share one", before, []string{alice, carol}, soon.ID, shared.ID)
	check("carol's, who left one", before, []string{carol}, shared.ID)
	check("bob's date poll", before, []string{bob}, poll.ID)
	check("frank's", before, []string{frank})
	// The date poll has no date, whatever its candidates.
	check("every event at the start", start, nil, poll.ID)
	check("alice's at the start", start, []string{alice})
	check("bob's long after", start.Add(100*24*time.Hour), []string{bob}, poll.ID)
}

func respondents(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	v := e.create(t, alice, settings("Picnic", gathering.VisibilityPublic))
	other := e.create(t, alice, settings("Other", gathering.VisibilityPublic))
	if _, err := e.svc.Invite(ctx, alice, v.ID, frank); err != nil {
		t.Fatal(err)
	}
	e.answer(t, bob, v.ID, gathering.AnswerGoing)
	e.answer(t, bob, v.ID, gathering.AnswerMaybe)
	e.answer(t, carol, v.ID, gathering.AnswerMaybe)
	e.answer(t, dave, v.ID, gathering.AnswerDeclined)
	e.answer(t, erin, other.ID, gathering.AnswerGoing)

	poll := e.createPoll(t, alice, settings("Poll", gathering.VisibilityPublic), 2)
	cs := e.candidateList(t, alice, poll.ID)
	e.vote(t, bob, poll.ID, cs[0].ID, gathering.VoteYes)
	e.vote(t, bob, poll.ID, cs[1].ID, gathering.VoteYes)
	e.vote(t, carol, poll.ID, cs[0].ID, gathering.VoteNo)
	e.vote(t, dave, poll.ID, cs[1].ID, gathering.VoteMaybe)
	if err := e.svc.WithdrawCandidate(ctx, alice, poll.ID, cs[1].ID); err != nil {
		t.Fatal(err)
	}
	check := func(what, id string, want ...string) {
		t.Helper()
		for _, limit := range []int{1, 2, 10} {
			if got := e.respondents(t, id, limit); !slices.Equal(got, sortedIDs(want...)) {
				t.Errorf("%s: Respondents by %d = %v, want %v", what, limit, got, sortedIDs(want...))
			}
		}
	}
	check("the answers", v.ID, bob, carol, dave)
	check("the votes, one of them on a withdrawn candidate", poll.ID, bob, carol, dave)
	if _, err := e.svc.Confirm(ctx, alice, poll.ID, cs[0].ID); err != nil {
		t.Fatal(err)
	}
	e.answer(t, frank, poll.ID, gathering.AnswerGoing)
	check("the votes and the answers of a confirmed date", poll.ID, bob, carol, dave, frank)
}

func deletesVotes(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	v := e.createPoll(t, alice, settings("Poll", gathering.VisibilityPublic), 3)
	other := e.createPoll(t, alice, settings("Other", gathering.VisibilityPublic), 1)
	cs := e.candidateList(t, alice, v.ID)
	for _, c := range cs {
		e.vote(t, bob, v.ID, c.ID, gathering.VoteYes)
	}
	e.vote(t, carol, v.ID, cs[0].ID, gathering.VoteYes)
	e.vote(t, bob, other.ID, e.candidateList(t, alice, other.ID)[0].ID, gathering.VoteYes)
	if err := e.svc.WithdrawCandidate(ctx, alice, v.ID, cs[2].ID); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{3, 0} {
		if err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			n, err := e.h.Gathering.DeleteVotes(ctx, tx, v.ID, bob)
			if err == nil && n != want {
				t.Errorf("DeleteVotes = %d, want %d", n, want)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.respondents(t, v.ID, 10); !slices.Equal(got, []string{carol}) {
		t.Errorf("Respondents = %v, want carol alone", got)
	}
	if got := e.respondents(t, other.ID, 10); !slices.Equal(got, []string{bob}) {
		t.Errorf("Respondents of the other event = %v, want bob", got)
	}
}

func titlesAt(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	unknown := testkit.NamedID("gathering-unknown")
	v := e.create(t, alice, settings("First", gathering.VisibilityPublic))
	created := e.clock.Now()
	other := e.create(t, bob, settings("Other", gathering.VisibilityInvited))
	for _, title := range []string{"Second", "Third"} {
		e.clock.Advance(time.Hour)
		if _, err := e.svc.Update(ctx, alice, v.ID, appgathering.Patch{Title: &title}); err != nil {
			t.Fatal(err)
		}
	}
	titles, err := e.h.Gathering.Titles(ctx, nil, []string{v.ID, unknown, other.ID})
	if err != nil {
		t.Fatal(err)
	}
	byEvent := map[string][]string{}
	for _, x := range titles {
		n := len(byEvent[x.GatheringID])
		if want := created.Add(time.Duration(n) * time.Hour); !x.Since.Equal(want) {
			t.Errorf("the title %q since %v, want %v", x.Title, x.Since, want)
		}
		byEvent[x.GatheringID] = append(byEvent[x.GatheringID], x.Title)
	}
	if want := map[string][]string{v.ID: {"First", "Second", "Third"}, other.ID: {"Other"}}; !reflect.DeepEqual(byEvent, want) {
		t.Errorf("Titles = %v, want %v", byEvent, want)
	}
	if titles, err := e.h.Gathering.Titles(ctx, nil, nil); err != nil || len(titles) != 0 {
		t.Errorf("Titles of no event = %v, %v", titles, err)
	}

	asked := []appgathering.TitleAt{
		{GatheringID: v.ID, At: created.Add(3 * time.Hour)},
		{GatheringID: other.ID, At: created.Add(time.Minute)},
		{GatheringID: v.ID, At: created},
		{GatheringID: unknown, At: created},
		{GatheringID: v.ID, At: created.Add(time.Hour)},
		{GatheringID: v.ID, At: created.Add(2*time.Hour - time.Second)},
	}
	check := func(what string, want ...string) {
		t.Helper()
		if got, err := e.svc.TitlesAt(ctx, asked); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: TitlesAt = %q, %v; want %q", what, got, err, want)
		}
	}
	check("the titles", "Third", "Other", "First", "", "Second", "Second")
	if got, err := e.svc.TitlesAt(ctx, nil); err != nil || len(got) != 0 {
		t.Errorf("TitlesAt of nothing = %q, %v", got, err)
	}
	if _, err := appgathering.NewEraser(e.h.UnitOfWork, e.h.Gathering).EraseAccountData(ctx, account.ErasureTarget{AccountID: alice}, "", 100); err != nil {
		t.Fatal(err)
	}
	check("alice erased", "", "Other", "", "", "", "")
}

// blockEither calls run for a block of the host and for one of the person.
func blockEither(t *testing.T, run func(t *testing.T, what string, byHost bool)) {
	t.Helper()
	run(t, "the host blocks", true)
	run(t, "the person blocks", false)
}

func (e *withdrawalEnv) applyBlockBetween(t *testing.T, host, person string, byHost bool) {
	t.Helper()
	if byHost {
		e.applyBlock(t, host, person)
	} else {
		e.applyBlock(t, person, host)
	}
}

// clearBlocks lifts every block, so that the next part of a test starts without them.
func (e *withdrawalEnv) clearBlocks() {
	e.relations.mu.Lock()
	defer e.relations.mu.Unlock()
	clear(e.relations.blocks)
}

func withdrawsAnswers(t *testing.T, e *withdrawalEnv) {
	for _, host := range []string{alice, bob} {
		blockEither(t, func(t *testing.T, what string, byHost bool) {
			e.clearBlocks()
			what = fmt.Sprintf("%s (co-organizer %v)", what, host == bob)
			v := e.create(t, alice, settings("Picnic", gathering.VisibilityPublic))
			e.name(t, v.ID, bob)
			answers := map[string]gathering.Answer{
				alice: gathering.AnswerGoing, bob: gathering.AnswerMaybe, carol: gathering.AnswerGoing,
				dave: gathering.AnswerMaybe, erin: gathering.AnswerDeclined, frank: gathering.AnswerGoing,
			}
			for who, a := range answers {
				e.answer(t, who, v.ID, a)
			}
			e.wantTold(t, what+", before")
			for _, person := range []string{carol, dave, erin} {
				e.applyBlockBetween(t, host, person, byHost)
				delete(answers, person)
				e.wantAnswers(t, what+" "+person, v.ID, answers)
				var told []string
				if byHost && person != erin {
					told = []string{person}
				}
				e.wantTold(t, what+" "+person, told...)
			}
			if got := e.coorganizerIDs(t, v.ID); !slices.Equal(got, []string{bob}) {
				t.Errorf("%s: co-organizers = %v, want bob", what, got)
			}
			// The same block again changes nothing.
			e.applyBlockBetween(t, host, carol, byHost)
			e.wantAnswers(t, what+" again", v.ID, answers)
			e.wantTold(t, what+" again")
		})
	}
}

func withdrawsVotes(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	for _, host := range []string{alice, bob} {
		blockEither(t, func(t *testing.T, what string, byHost bool) {
			e.clearBlocks()
			what = fmt.Sprintf("%s (co-organizer %v)", what, host == bob)
			v := e.createPoll(t, alice, settings("Meetup", gathering.VisibilityPublic), 3)
			e.name(t, v.ID, bob)
			cs := e.candidateList(t, alice, v.ID)
			e.vote(t, carol, v.ID, cs[0].ID, gathering.VoteYes)
			e.vote(t, carol, v.ID, cs[1].ID, gathering.VoteMaybe)
			e.vote(t, dave, v.ID, cs[0].ID, gathering.VoteNo)
			e.vote(t, frank, v.ID, cs[0].ID, gathering.VoteYes)
			e.vote(t, frank, v.ID, cs[1].ID, gathering.VoteNo)
			for _, person := range []string{carol, dave} {
				e.applyBlockBetween(t, host, person, byHost)
			}
			e.wantAnswers(t, what, v.ID, map[string]gathering.Answer{frank: ""})
			if byHost {
				e.wantTold(t, what, carol, dave)
			} else {
				e.wantTold(t, what)
			}
			cs = e.candidateList(t, alice, v.ID)
			if cs[0].Yes != 1 || cs[0].Maybe != 0 || cs[0].No != 0 || cs[1].Yes != 0 || cs[1].Maybe != 0 || cs[1].No != 1 {
				t.Errorf("%s: the tallies = %+v, want frank's answers alone", what, cs)
			}
			// The confirmed date carries nothing over of those who are gone.
			if _, err := e.svc.Confirm(ctx, alice, v.ID, cs[0].ID); err != nil {
				t.Fatal(err)
			}
			e.drain(t)
			e.wantAnswers(t, what+", confirmed", v.ID, map[string]gathering.Answer{frank: gathering.AnswerGoing})
		})
	}

	// Once the date is confirmed, an answer of no to its poll is no attendance to end.
	e.clearBlocks()
	v := e.createPoll(t, alice, settings("Closed poll", gathering.VisibilityPublic), 1)
	only := e.candidateList(t, alice, v.ID)[0].ID
	e.vote(t, carol, v.ID, only, gathering.VoteNo)
	e.vote(t, dave, v.ID, only, gathering.VoteYes)
	if _, err := e.svc.Confirm(ctx, alice, v.ID, only); err != nil {
		t.Fatal(err)
	}
	e.applyBlock(t, alice, carol)
	e.applyBlock(t, alice, dave)
	e.wantAnswers(t, "a closed poll", v.ID, nil)
	e.wantTold(t, "a closed poll", dave)
}

func refusesAcrossABlock(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	v := e.create(t, alice, settings("Picnic", gathering.VisibilityPublic))
	poll := e.createPoll(t, alice, settings("Poll", gathering.VisibilityPublic), 1)
	only := e.candidateList(t, alice, poll.ID)[0].ID
	e.name(t, v.ID, bob)
	e.name(t, poll.ID, bob)
	e.relations.block(alice, carol)
	e.relations.block(dave, alice)
	e.relations.block(bob, erin)
	e.relations.block(frank, bob)
	for _, who := range []string{carol, dave, erin, frank} {
		_, err := e.svc.Answer(ctx, who, v.ID, gathering.AnswerGoing)
		wantErr(t, "Answer across a block", err, appgathering.ErrNotFound)
		_, err = e.svc.Vote(ctx, who, poll.ID, only, gathering.VoteYes)
		wantErr(t, "Vote across a block", err, appgathering.ErrNotFound)
	}
	for _, a := range []gathering.Answer{gathering.AnswerWithdrawn, ""} {
		if _, err := e.svc.Answer(ctx, bob, v.ID, a); !errors.Is(err, appgathering.ErrInvalidAnswer) {
			t.Errorf("Answer(%q) = %v, want ErrInvalidAnswer", a, err)
		}
	}
}

func freesThePlace(t *testing.T, e *withdrawalEnv) {
	blockEither(t, func(t *testing.T, what string, byHost bool) {
		e.clearBlocks()
		s := settings("Small", gathering.VisibilityPublic)
		s.Capacity = 1
		v := e.create(t, alice, s)
		e.answer(t, carol, v.ID, gathering.AnswerGoing)
		e.answer(t, dave, v.ID, gathering.AnswerMaybe)
		_, err := e.svc.Answer(t.Context(), dave, v.ID, gathering.AnswerGoing)
		wantErr(t, what+": going to a full event", err, appgathering.ErrFull)
		e.applyBlockBetween(t, alice, carol, byHost)
		// Nobody is moved up: the place is of the next who asks for it.
		e.wantAnswers(t, what, v.ID, map[string]gathering.Answer{dave: gathering.AnswerMaybe})
		e.answer(t, erin, v.ID, gathering.AnswerGoing)
		_, err = e.svc.Answer(t.Context(), dave, v.ID, gathering.AnswerGoing)
		wantErr(t, what+": going once the place is taken", err, appgathering.ErrFull)
		// Nor does the person get it back.
		e.clearBlocks()
		_, err = e.svc.Answer(t.Context(), carol, v.ID, gathering.AnswerGoing)
		wantErr(t, what+": going again after the block", err, appgathering.ErrFull)
	})
}

func bringsNothingBack(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	v := e.create(t, alice, settings("Picnic", gathering.VisibilityPublic))
	e.answer(t, carol, v.ID, gathering.AnswerGoing)
	if _, err := e.svc.Approve(ctx, alice, v.ID, carol); err != nil {
		t.Fatal(err)
	}
	e.answer(t, dave, v.ID, gathering.AnswerGoing) // waits for an approval
	start := v.Confirmation.Schedule.StartsAt
	wantDue(t, "two go", e.due(t, v.ID), start.Add(-time.Hour))
	e.applyBlock(t, alice, carol)
	e.applyBlock(t, alice, dave)
	e.wantTold(t, "the first blocks", carol, dave)
	wantDue(t, "nobody goes", e.due(t, v.ID), start)
	_, err := e.svc.Approve(ctx, alice, v.ID, dave)
	wantErr(t, "Approve of who left", err, appgathering.ErrNotAttending)

	for _, who := range []string{carol, dave} {
		e.relations.unblock(alice, who)
		got, err := e.svc.Get(ctx, who, v.ID)
		if err != nil {
			t.Fatalf("Get after the block was lifted = %v", err)
		}
		if got.Viewer.Answer != "" || got.Viewer.Approved || got.Viewer.Voted || len(got.Places) != 1 {
			t.Errorf("after the block was lifted, the event as %s: %+v and %d places, want no answer", who, got.Viewer, len(got.Places))
		}
	}
	e.drain(t)
	e.wantAnswers(t, "the blocks lifted", v.ID, nil)
	e.clock.Advance(time.Minute)
	if got := e.answer(t, carol, v.ID, gathering.AnswerGoing); got.Viewer.Approved || len(got.Places) != 1 || got.Viewer.Answer != gathering.AnswerGoing {
		t.Errorf("the answer after the block = %+v and %d places, want going and waiting", got.Viewer, len(got.Places))
	}
	// A second block ends the new answer, and tells again.
	e.applyBlock(t, alice, carol)
	e.wantAnswers(t, "the second block", v.ID, nil)
	e.wantTold(t, "the second block", carol)
}

func keepsTheInvitation(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	v := e.create(t, alice, settings("Secret", gathering.VisibilityInvited))
	for _, who := range []string{carol, dave, erin} {
		if _, err := e.svc.Invite(ctx, alice, v.ID, who); err != nil {
			t.Fatal(err)
		}
	}
	e.answer(t, carol, v.ID, gathering.AnswerGoing)
	e.answer(t, dave, v.ID, gathering.AnswerGoing)
	e.applyBlock(t, alice, carol)
	e.applyBlock(t, dave, alice)
	e.applyBlock(t, alice, erin) // invited, and never answered
	e.wantTold(t, "the invitees", carol)
	e.wantAnswers(t, "the invitees", v.ID, nil)
	invs, _, err := e.svc.Invitations(ctx, alice, v.ID, "", 10)
	if err != nil || len(invs) != 3 {
		t.Errorf("Invitations after the blocks = %+v, %v; want the three", invs, err)
	}
	e.clearBlocks()
	for _, who := range []string{carol, dave, erin} {
		if got := e.answer(t, who, v.ID, gathering.AnswerMaybe); !got.Viewer.Invited || got.Viewer.Answer != gathering.AnswerMaybe {
			t.Errorf("%s answers again = %+v, want an invited who may go", who, got.Viewer)
		}
	}
}

func ignoresALiftedBlock(t *testing.T, e *withdrawalEnv) {
	v := e.create(t, alice, settings("Picnic", gathering.VisibilityPublic))
	e.answer(t, carol, v.ID, gathering.AnswerGoing)
	// The block was lifted before the job ran, and nobody blocks dave.
	for _, who := range []string{carol, dave} {
		if err := e.svc.ApplyBlock(t.Context(), alice, who); err != nil {
			t.Fatal(err)
		}
	}
	// A block between two attendees ends nothing.
	e.answer(t, erin, v.ID, gathering.AnswerGoing)
	e.applyBlock(t, erin, carol)
	e.wantTold(t, "no block with an organizer")
	e.wantAnswers(t, "no block with an organizer", v.ID, map[string]gathering.Answer{carol: gathering.AnswerGoing, erin: gathering.AnswerGoing})
}

func removesACoorganizer(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	for _, answers := range []bool{true, false} {
		blockEither(t, func(t *testing.T, what string, byHost bool) {
			e.clearBlocks()
			what = fmt.Sprintf("%s (answered %v)", what, answers)
			v := e.create(t, alice, settings("Picnic", gathering.VisibilityPublic))
			e.name(t, v.ID, bob)
			e.name(t, v.ID, frank)
			e.answer(t, alice, v.ID, gathering.AnswerGoing)
			if answers {
				e.answer(t, bob, v.ID, gathering.AnswerGoing)
			}
			e.applyBlockBetween(t, alice, bob, byHost)
			if got := e.coorganizerIDs(t, v.ID); !slices.Equal(got, []string{frank}) {
				t.Errorf("%s: co-organizers = %v, want frank alone", what, got)
			}
			e.wantAnswers(t, what, v.ID, map[string]gathering.Answer{alice: gathering.AnswerGoing})
			if byHost {
				e.wantTold(t, what, bob)
			} else {
				e.wantTold(t, what)
			}
			// The organizer keeps the event, and bob is none of its organizers once the block is gone.
			title := "Renamed"
			if got, err := e.svc.Update(ctx, alice, v.ID, appgathering.Patch{Title: &title}); err != nil || !got.Viewer.Organizer || got.Viewer.Answer != gathering.AnswerGoing {
				t.Errorf("%s: Update by the organizer = %+v, %v", what, got.Viewer, err)
			}
			e.clearBlocks()
			if got, err := e.svc.Get(ctx, bob, v.ID); err != nil || got.Viewer.Coorganizer || got.Viewer.Answer != "" || got.Viewer.Approved {
				t.Errorf("%s: the event as bob after the block = %+v, %v", what, got.Viewer, err)
			}
		})
	}
}

func removesOneOfTwoCoorganizers(t *testing.T, e *withdrawalEnv) {
	// bob is named before carol.
	for _, tc := range []struct {
		name         string
		blocks       [][2]string
		stays, leave string
	}{
		{"the first blocks the last", [][2]string{{bob, carol}}, bob, carol},
		{"the last blocks the first", [][2]string{{carol, bob}}, carol, bob},
		{"both, the first before", [][2]string{{bob, carol}, {carol, bob}}, bob, carol},
		{"both, the last before", [][2]string{{carol, bob}, {bob, carol}}, bob, carol},
	} {
		e.clearBlocks()
		v := e.create(t, alice, settings("Picnic", gathering.VisibilityPublic))
		e.name(t, v.ID, bob)
		e.name(t, v.ID, carol)
		e.answer(t, bob, v.ID, gathering.AnswerGoing)
		e.answer(t, carol, v.ID, gathering.AnswerMaybe)
		// Both blocks are in force before the events are looked at.
		for _, b := range tc.blocks {
			e.relations.block(b[0], b[1])
		}
		for _, b := range tc.blocks {
			e.applyBlock(t, b[0], b[1])
		}
		if got := e.coorganizerIDs(t, v.ID); !slices.Equal(got, []string{tc.stays}) {
			t.Errorf("%s: co-organizers = %v, want %s alone", tc.name, got, tc.stays)
		}
		want := map[string]gathering.Answer{bob: gathering.AnswerGoing, carol: gathering.AnswerMaybe}
		delete(want, tc.leave)
		e.wantAnswers(t, tc.name, v.ID, want)
		if len(tc.blocks) == 1 {
			e.wantTold(t, tc.name, tc.leave)
		} else {
			e.told.got = nil // who left blocks too
		}
	}
}

func namesACoorganizer(t *testing.T, e *withdrawalEnv) {
	e.relations.block(carol, bob)
	e.relations.block(bob, dave)
	e.relations.block(erin, bob)
	v := e.create(t, alice, settings("Picnic", gathering.VisibilityPublic))
	answers := map[string]gathering.Answer{
		bob: gathering.AnswerGoing, carol: gathering.AnswerGoing, dave: gathering.AnswerMaybe,
		erin: gathering.AnswerDeclined, frank: gathering.AnswerGoing,
	}
	for who, a := range answers {
		e.answer(t, who, v.ID, a)
	}
	poll := e.createPoll(t, alice, settings("Poll", gathering.VisibilityPublic), 1)
	only := e.candidateList(t, alice, poll.ID)[0].ID
	for _, who := range []string{carol, dave, frank} {
		e.vote(t, who, poll.ID, only, gathering.VoteNo)
	}
	e.drain(t)
	e.wantTold(t, "before bob is named")
	e.wantAnswers(t, "before bob is named", v.ID, answers)

	e.clock.Advance(time.Minute)
	e.name(t, v.ID, bob)
	e.wantAnswers(t, "bob named", v.ID, map[string]gathering.Answer{bob: gathering.AnswerGoing, frank: gathering.AnswerGoing})
	// Not carol's block ended her attendance, but bob's nomination.
	e.wantTold(t, "bob named", carol, dave)
	e.wantAnswers(t, "the event without bob", poll.ID, map[string]gathering.Answer{carol: "", dave: "", frank: ""})

	e.clock.Advance(time.Minute)
	e.name(t, poll.ID, bob)
	e.wantAnswers(t, "bob named in the poll", poll.ID, map[string]gathering.Answer{frank: ""})
	e.wantTold(t, "bob named in the poll", carol, dave)
}

func keepsStartedAndCanceled(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	started := e.create(t, alice, settings("Started", gathering.VisibilityPublic))
	canceled := e.create(t, alice, settings("Canceled", gathering.VisibilityPublic))
	poll := e.createPoll(t, alice, settings("Canceled poll", gathering.VisibilityPublic), 1)
	e.vote(t, carol, poll.ID, e.candidateList(t, alice, poll.ID)[0].ID, gathering.VoteYes)
	want := map[string]gathering.Answer{bob: gathering.AnswerGoing, carol: gathering.AnswerGoing, dave: gathering.AnswerMaybe}
	for _, id := range []string{started.ID, canceled.ID} {
		e.name(t, id, bob)
		for who, a := range want {
			e.answer(t, who, id, a)
		}
		if _, err := e.svc.Approve(ctx, alice, id, carol); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{canceled.ID, poll.ID} {
		if _, err := e.svc.Cancel(ctx, alice, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	e.clock.Set(started.Confirmation.Schedule.StartsAt)
	e.applyBlock(t, alice, carol)
	e.applyBlock(t, dave, alice)
	e.applyBlock(t, alice, bob)
	if err := e.svc.UpgradeBlockedAttendances(ctx); err != nil {
		t.Fatal(err)
	}
	e.wantTold(t, "started and canceled")
	for what, id := range map[string]string{"started": started.ID, "canceled": canceled.ID} {
		e.wantAnswers(t, what, id, want)
		if got := e.coorganizerIDs(t, id); !slices.Equal(got, []string{bob}) {
			t.Errorf("%s: co-organizers = %v, want bob", what, got)
		}
		if a, err := e.h.Gathering.FindAttendee(ctx, nil, id, carol); err != nil || !a.Approved {
			t.Errorf("%s: carol = %+v, %v; want approved still", what, a, err)
		}
		for _, who := range []string{bob, carol, dave} {
			if e.sees(t, who, id) {
				t.Errorf("%s: %s sees the event across a block", what, who)
			}
		}
	}
	e.wantAnswers(t, "canceled poll", poll.ID, map[string]gathering.Answer{carol: ""})
}

func reschedulesAStartedEvent(t *testing.T, e *withdrawalEnv) {
	v := e.create(t, alice, settings("Postponed", gathering.VisibilityPublic))
	e.name(t, v.ID, bob)
	for _, who := range []string{bob, carol, dave, frank} {
		e.answer(t, who, v.ID, gathering.AnswerGoing)
	}
	start := v.Confirmation.Schedule.StartsAt
	e.clock.Set(start.Add(time.Minute))
	e.applyBlock(t, alice, carol)
	e.applyBlock(t, dave, alice)
	e.applyBlock(t, alice, bob)
	e.wantTold(t, "started")
	e.clock.Advance(time.Minute)
	next := gathering.Schedule{StartsAt: start.Add(48 * time.Hour), EndsAt: start.Add(49 * time.Hour)}
	if _, err := e.svc.Update(t.Context(), alice, v.ID, appgathering.Patch{Schedule: &next}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	e.wantTold(t, "a new date", bob, carol)
	e.wantAnswers(t, "a new date", v.ID, map[string]gathering.Answer{frank: gathering.AnswerGoing})
	if got := e.coorganizerIDs(t, v.ID); len(got) != 0 {
		t.Errorf("co-organizers after the new date = %v, want none", got)
	}
}

// overtakesAnAnswer runs the block and its job between the check of an answer, or of a vote, and its
// writing: neither is written, for no job comes after it.
func overtakesAnAnswer(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	v := e.create(t, alice, settings("Overtaken", gathering.VisibilityPublic))
	poll := e.createPoll(t, alice, settings("Overtaken poll", gathering.VisibilityPublic), 1)
	only := e.candidateList(t, alice, poll.ID)[0].ID
	for what, write := range map[string]func() error{
		"Answer": func() error {
			_, err := e.svc.Answer(ctx, carol, v.ID, gathering.AnswerGoing)
			return err
		},
		"Vote": func() error {
			_, err := e.svc.Vote(ctx, carol, poll.ID, only, gathering.VoteYes)
			return err
		},
	} {
		e.clearBlocks()
		ran := false
		e.relations.afterRead = func() {
			ran = true
			e.applyBlock(t, alice, carol)
		}
		wantErr(t, what+" overtaken by a block", write(), appgathering.ErrNotFound)
		if !ran {
			t.Errorf("%s did not read the blocks", what)
		}
	}
	e.wantAnswers(t, "overtaken", v.ID, nil)
	e.wantAnswers(t, "overtaken, the poll", poll.ID, nil)
	e.wantTold(t, "overtaken")
}

// racesTheBlock runs an answer, a vote, and a nomination at the same time as the block and its job:
// whichever comes first, nothing of the blocked person is left.
func racesTheBlock(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	for i := range 8 {
		e.clearBlocks()
		v := e.create(t, alice, settings("Race", gathering.VisibilityPublic))
		poll := e.createPoll(t, alice, settings("Race poll", gathering.VisibilityPublic), 1)
		only := e.candidateList(t, alice, poll.ID)[0].ID
		e.drain(t)
		blocker, blocked := alice, carol
		if i%2 == 1 {
			blocker, blocked = carol, alice
		}
		ready := make(chan struct{})
		var wg sync.WaitGroup
		run := func(what string, f func() error) {
			wg.Go(func() {
				<-ready
				if err := f(); err != nil {
					t.Errorf("%s = %v", what, err)
				}
			})
		}
		// refused passes the refusal of a command that came after the block.
		refused := func(err, refusal error) error {
			if errors.Is(err, refusal) {
				return nil
			}
			return err
		}
		run("Answer", func() error {
			_, err := e.svc.Answer(ctx, carol, v.ID, gathering.AnswerGoing)
			return refused(err, appgathering.ErrNotFound)
		})
		run("Vote", func() error {
			_, err := e.svc.Vote(ctx, carol, poll.ID, only, gathering.VoteYes)
			return refused(err, appgathering.ErrNotFound)
		})
		run("AssignCoorganizer", func() error {
			_, err := e.svc.AssignCoorganizer(ctx, alice, poll.ID, carol)
			return refused(err, appgathering.ErrInvalidCoorganizer)
		})
		run("ApplyBlock", func() error {
			e.relations.block(blocker, blocked)
			return e.svc.ApplyBlock(ctx, blocker, blocked)
		})
		close(ready)
		wg.Wait()
		e.drain(t)
		what := fmt.Sprintf("race %d", i)
		e.wantAnswers(t, what, v.ID, nil)
		e.wantAnswers(t, what+", the poll", poll.ID, nil)
		if got := e.coorganizerIDs(t, poll.ID); len(got) != 0 {
			t.Errorf("%s: co-organizers = %v, want none", what, got)
		}
	}
}

func upgradesBlockedAttendances(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	v := e.create(t, alice, settings("Old", gathering.VisibilityPublic))
	e.name(t, v.ID, bob)
	other := e.create(t, dave, settings("Other", gathering.VisibilityPublic))
	poll := e.createPoll(t, alice, settings("Old poll", gathering.VisibilityPublic), 1)
	e.vote(t, dave, poll.ID, e.candidateList(t, alice, poll.ID)[0].ID, gathering.VoteYes)
	for _, who := range []string{bob, carol, dave, erin, frank} {
		e.answer(t, who, v.ID, gathering.AnswerGoing)
	}
	e.answer(t, carol, other.ID, gathering.AnswerGoing)
	// More people than a page of any size that the step may read at once.
	const crowd = 230
	left := 0
	var gone []string
	for i := range crowd {
		who := testkit.NamedID(fmt.Sprintf("gathering-crowd-%d", i))
		e.answer(t, who, v.ID, gathering.AnswerMaybe)
		if i%3 == 0 {
			gone = append(gone, who)
		} else {
			left++
		}
	}
	e.drain(t)
	// The blocks were made before the server applied them.
	for _, who := range gone {
		e.relations.block(who, alice)
	}
	e.relations.block(alice, carol)
	e.relations.block(dave, alice)
	e.relations.block(erin, bob)
	e.relations.block(frank, carol) // between attendees
	for i := range 2 {
		e.clock.Advance(time.Minute)
		if err := e.svc.UpgradeBlockedAttendances(ctx); err != nil {
			t.Fatalf("UpgradeBlockedAttendances, run %d: %v", i+1, err)
		}
		e.wantTold(t, "the upgrade")
		if got := len(e.respondents(t, v.ID, 100)); got != left+2 {
			t.Errorf("run %d: %d respondents, want %d", i+1, got, left+2)
		}
		facts, err := e.h.Gathering.AudienceFacts(ctx, nil, v.ID, []string{bob, carol, dave, erin, frank})
		if err != nil {
			t.Fatal(err)
		}
		for who, want := range map[string]gathering.Answer{bob: gathering.AnswerGoing, carol: "", dave: "", erin: "", frank: gathering.AnswerGoing} {
			if facts[who].Answer != want {
				t.Errorf("run %d: the answer of %s = %q, want %q", i+1, who, facts[who].Answer, want)
			}
		}
		e.wantAnswers(t, "the poll", poll.ID, nil)
		e.wantAnswers(t, "the event without a block", other.ID, map[string]gathering.Answer{carol: gathering.AnswerGoing})
	}

	// It removes a blocked co-organizer too, as quietly.
	e.relations.block(alice, bob)
	if err := e.svc.UpgradeBlockedAttendances(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.coorganizerIDs(t, v.ID); len(got) != 0 {
		t.Errorf("co-organizers after the upgrade = %v, want none", got)
	}
	e.wantTold(t, "the upgrade of a co-organizer")
}

func rebuildsAWithdrawal(t *testing.T, e *withdrawalEnv) {
	ctx := t.Context()
	v := e.create(t, alice, settings("Rebuild", gathering.VisibilityPublic))
	e.name(t, v.ID, bob)
	for _, who := range []string{bob, carol, dave, frank} {
		e.answer(t, who, v.ID, gathering.AnswerGoing)
	}
	if _, err := e.svc.Approve(ctx, alice, v.ID, carol); err != nil {
		t.Fatal(err)
	}
	e.applyBlock(t, alice, carol)
	e.applyBlock(t, alice, dave)
	e.applyBlock(t, alice, bob)
	e.relations.unblock(alice, dave)
	e.clock.Advance(time.Minute)
	e.answer(t, dave, v.ID, gathering.AnswerMaybe)
	read := func() (appgathering.Record, []appgathering.Attendee) {
		rec, err := e.h.Gathering.FindGathering(ctx, nil, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		as, err := e.h.Gathering.Attendees(ctx, nil, v.ID, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		return rec, as
	}
	want := map[string]gathering.Answer{dave: gathering.AnswerMaybe, frank: gathering.AnswerGoing}
	e.wantAnswers(t, "before the rebuild", v.ID, want)
	rec, as := read()
	if err := appgathering.RebuildProjections(ctx, e.h.UnitOfWork, e.h.Gathering); err != nil {
		t.Fatal(err)
	}
	e.wantAnswers(t, "after the rebuild", v.ID, want)
	if rec2, as2 := read(); !reflect.DeepEqual(rec, rec2) || !reflect.DeepEqual(as, as2) {
		t.Errorf("the rebuild changed the projections:\n %+v\n %+v\n %+v\n %+v", rec, rec2, as, as2)
	}
}
