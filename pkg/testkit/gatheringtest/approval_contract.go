// SPDX-License-Identifier: AGPL-3.0-only

package gatheringtest

import (
	"errors"
	"slices"
	"testing"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/domain/gathering"
)

// approval returns the settings of title with the attendees approved by a.
func approval(title string, a gathering.AttendeeApproval) gathering.Settings {
	s := settings(title, gathering.VisibilityPublic)
	s.AttendeeApproval = a
	return s
}

// approved reports whether accountID is approved for the event id: as an attendee listed to the
// organizer alice, or, when not listed (one who declined), as the attendee the repository records.
func (e *env) approved(t *testing.T, id, accountID string) bool {
	t.Helper()
	if a, ok := e.attendee(t, alice, id, accountID); ok {
		return a.Approved
	}
	a, err := e.h.Gathering.FindAttendee(t.Context(), nil, id, accountID)
	if errors.Is(err, appgathering.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("FindAttendee(%s): %v", accountID, err)
	}
	return a.Approved
}

func (e *env) wantApproved(t *testing.T, what, id string, want map[string]bool) {
	t.Helper()
	for who, w := range want {
		if got := e.approved(t, id, who); got != w {
			t.Errorf("%s: approved(%s) = %v, want %v", what, who, got, w)
		}
	}
}

func (e *env) setApproval(t *testing.T, by, id string, a gathering.AttendeeApproval) appgathering.View {
	t.Helper()
	v, err := e.svc.Update(t.Context(), by, id, appgathering.Patch{AttendeeApproval: &a})
	if err != nil {
		t.Fatalf("Update(attendee_approval %s) by %s: %v", a, by, err)
	}
	return v
}

// approvalSetting checks the setting attendee_approval (ADR-0161 §6): manual when not given,
// read back as given, changed by the organizer and a co-organizer, and refused when unknown.
func approvalSetting(t *testing.T, e *env) {
	ctx := t.Context()
	plain := e.create(t, alice, settings("Default", gathering.VisibilityPublic))
	if got := plain.Revision.Settings.AttendeeApproval; got != gathering.AttendeeApprovalManual {
		t.Errorf("attendee_approval of a new event = %q, want manual", got)
	}
	auto := e.create(t, alice, approval("Automatic", gathering.AttendeeApprovalAutomatic))
	got, err := e.svc.Get(ctx, bob, auto.ID)
	if err != nil || got.Revision.Settings.AttendeeApproval != gathering.AttendeeApprovalAutomatic {
		t.Errorf("Get of an automatic event = %q, %v", got.Revision.Settings.AttendeeApproval, err)
	}

	if _, err := e.svc.AssignCoorganizer(ctx, alice, plain.ID, carol); err != nil {
		t.Fatal(err)
	}
	if v := e.setApproval(t, carol, plain.ID, gathering.AttendeeApprovalAutomatic); v.Revision.Settings.AttendeeApproval != gathering.AttendeeApprovalAutomatic {
		t.Errorf("turned on by a co-organizer = %q", v.Revision.Settings.AttendeeApproval)
	}
	if v := e.setApproval(t, alice, plain.ID, gathering.AttendeeApprovalManual); v.Revision.Settings.AttendeeApproval != gathering.AttendeeApprovalManual {
		t.Errorf("turned off by the organizer = %q", v.Revision.Settings.AttendeeApproval)
	}
	// A patch without the setting keeps it.
	title := "Renamed"
	if v, err := e.svc.Update(ctx, alice, auto.ID, appgathering.Patch{Title: &title}); err != nil ||
		v.Revision.Settings.AttendeeApproval != gathering.AttendeeApprovalAutomatic {
		t.Errorf("a patch of the title = %q, %v; want automatic kept", v.Revision.Settings.AttendeeApproval, err)
	}
	on := gathering.AttendeeApprovalAutomatic
	if _, err := e.svc.Update(ctx, bob, plain.ID, appgathering.Patch{AttendeeApproval: &on}); !errors.Is(err, appgathering.ErrNotOrganizer) {
		t.Errorf("turned on by a viewer = %v, want ErrNotOrganizer", err)
	}

	bad := gathering.AttendeeApproval("auto")
	_, err = e.svc.Create(ctx, alice, appgathering.CreateInput{Settings: approval("Bad", bad), Schedule: e.schedule()})
	wantSettingsError(t, "Create with an unknown attendee_approval", err, gathering.FieldAttendeeApproval)
	_, err = e.svc.Update(ctx, alice, plain.ID, appgathering.Patch{AttendeeApproval: &bad})
	wantSettingsError(t, "Update to an unknown attendee_approval", err, gathering.FieldAttendeeApproval)
}

// approvesAutomatically checks the answers under attendee_approval automatic (ADR-0161 §6): going
// and maybe are approved at once and declined is not; declining ends the approval and going again
// brings it back; a revocation by the organizers wins over every later answer until an approval
// by hand; the organizers are approved anyway; and under manual nothing is approved by itself.
func approvesAutomatically(t *testing.T, e *env) {
	ctx := t.Context()
	v := e.create(t, alice, approval("Automatic", gathering.AttendeeApprovalAutomatic))
	if got := e.answer(t, bob, v.ID, gathering.AnswerGoing); !got.Viewer.Approved || len(got.Places) != 3 {
		t.Errorf("going: viewer %+v and %d places, want approved with every place", got.Viewer, len(got.Places))
	}
	e.answer(t, carol, v.ID, gathering.AnswerMaybe)
	e.answer(t, dave, v.ID, gathering.AnswerDeclined)
	e.wantApproved(t, "answered", v.ID, map[string]bool{bob: true, carol: true, dave: false})

	// Declining ends the approval; going again approves again.
	e.answer(t, carol, v.ID, gathering.AnswerDeclined)
	e.wantApproved(t, "declined", v.ID, map[string]bool{carol: false})
	if got := e.answer(t, carol, v.ID, gathering.AnswerGoing); !got.Viewer.Approved {
		t.Errorf("going after declining: viewer %+v, want approved", got.Viewer)
	}
	e.answer(t, dave, v.ID, gathering.AnswerMaybe)
	e.wantApproved(t, "maybe after declining", v.ID, map[string]bool{dave: true})

	// A revocation wins over the later answers, declining in between too.
	if a, err := e.svc.RevokeApproval(ctx, alice, v.ID, bob); err != nil || a.Approved {
		t.Fatalf("RevokeApproval = %+v, %v", a, err)
	}
	for _, ans := range []gathering.Answer{gathering.AnswerMaybe, gathering.AnswerGoing, gathering.AnswerDeclined, gathering.AnswerGoing} {
		if got := e.answer(t, bob, v.ID, ans); got.Viewer.Approved {
			t.Errorf("a revoked attendee answering %s is approved", ans)
		}
	}
	e.wantApproved(t, "revoked", v.ID, map[string]bool{bob: false})
	if ids, err := e.h.Gathering.ApprovableAttendees(ctx, nil, v.ID, bob); err != nil || len(ids) != 0 {
		t.Errorf("ApprovableAttendees(revoked) = %v, %v; want none", ids, err)
	}
	// An approval by hand undoes it: the next answers are approved again.
	if a, err := e.svc.Approve(ctx, alice, v.ID, bob); err != nil || !a.Approved {
		t.Fatalf("Approve = %+v, %v", a, err)
	}
	e.answer(t, bob, v.ID, gathering.AnswerDeclined)
	if got := e.answer(t, bob, v.ID, gathering.AnswerGoing); !got.Viewer.Approved {
		t.Errorf("going after an approval by hand: viewer %+v, want approved", got.Viewer)
	}

	// The organizers are approved anyway.
	if _, err := e.svc.AssignCoorganizer(ctx, alice, v.ID, erin); err != nil {
		t.Fatal(err)
	}
	e.answer(t, alice, v.ID, gathering.AnswerGoing)
	e.answer(t, erin, v.ID, gathering.AnswerMaybe)
	for _, id := range []string{alice, erin} {
		if a, ok := e.attendee(t, bob, v.ID, id); !ok || !a.Organizes || !a.Approved {
			t.Errorf("the organizing attendee %s is listed as %+v (listed %v)", id, a, ok)
		}
	}

	// Under manual, an answer waits for the organizers.
	m := e.create(t, alice, approval("Manual", gathering.AttendeeApprovalManual))
	if got := e.answer(t, frank, m.ID, gathering.AnswerGoing); got.Viewer.Approved || len(got.Places) != 1 {
		t.Errorf("going under manual: viewer %+v and %d places, want waiting", got.Viewer, len(got.Places))
	}
	e.wantApproved(t, "manual", m.ID, map[string]bool{frank: false})
}

// turnsApprovalOnAndOff checks that turning attendee_approval to automatic approves the current
// attendees who answer going or maybe, but those whose approval was revoked last and those who
// declined, and that turning it back to manual keeps every approval (ADR-0161 §6).
func turnsApprovalOnAndOff(t *testing.T, e *env) {
	ctx := t.Context()
	v := e.create(t, alice, settings("Switch", gathering.VisibilityPublic))
	if _, err := e.svc.AssignCoorganizer(ctx, alice, v.ID, carol); err != nil {
		t.Fatal(err)
	}
	// bob goes and dave answers maybe, both waiting; erin declined; frank was approved and revoked.
	e.answer(t, bob, v.ID, gathering.AnswerGoing)
	e.answer(t, dave, v.ID, gathering.AnswerMaybe)
	e.answer(t, erin, v.ID, gathering.AnswerDeclined)
	e.answer(t, frank, v.ID, gathering.AnswerGoing)
	if _, err := e.svc.Approve(ctx, alice, v.ID, frank); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RevokeApproval(ctx, carol, v.ID, frank); err != nil {
		t.Fatal(err)
	}
	e.wantApproved(t, "under manual", v.ID, map[string]bool{bob: false, dave: false, erin: false, frank: false})

	ids, err := e.h.Gathering.ApprovableAttendees(ctx, nil, v.ID, "")
	if want := []string{bob, dave}; err != nil || !slices.Equal(ids, want) {
		t.Errorf("ApprovableAttendees = %v, %v; want %v in the order of their answers", ids, err, want)
	}
	for who, want := range map[string][]string{bob: {bob}, frank: nil, erin: nil, alice: nil} {
		if ids, err := e.h.Gathering.ApprovableAttendees(ctx, nil, v.ID, who); err != nil || !slices.Equal(ids, want) {
			t.Errorf("ApprovableAttendees(%s) = %v, %v; want %v", who, ids, err, want)
		}
	}

	// Turning it on, here by a co-organizer, approves the waiting attendees at once.
	e.setApproval(t, carol, v.ID, gathering.AttendeeApprovalAutomatic)
	e.wantApproved(t, "turned on", v.ID, map[string]bool{bob: true, dave: true, erin: false, frank: false})
	if got, err := e.svc.Get(ctx, dave, v.ID); err != nil || !got.Viewer.Approved || len(got.Places) != 3 {
		t.Errorf("the event as an attendee approved by turning it on: %+v, %d places, %v", got.Viewer, len(got.Places), err)
	}
	if ids, err := e.h.Gathering.ApprovableAttendees(ctx, nil, v.ID, ""); err != nil || len(ids) != 0 {
		t.Errorf("ApprovableAttendees after turning it on = %v, %v; want none", ids, err)
	}

	// Turning it off keeps every approval, and the answers wait again.
	e.setApproval(t, alice, v.ID, gathering.AttendeeApprovalManual)
	e.wantApproved(t, "turned off", v.ID, map[string]bool{bob: true, dave: true, frank: false})
	if got := e.answer(t, erin, v.ID, gathering.AnswerGoing); got.Viewer.Approved {
		t.Errorf("going after turning it off: viewer %+v, want waiting", got.Viewer)
	}
	// Turning it on again leaves frank revoked.
	e.setApproval(t, alice, v.ID, gathering.AttendeeApprovalAutomatic)
	e.wantApproved(t, "turned on again", v.ID, map[string]bool{bob: true, dave: true, erin: true, frank: false})
}

// carriesApprovedAnswers checks that the answers a confirmed date poll carries into the RSVP (yes
// as going, maybe as maybe) are approved under attendee_approval automatic, and wait under manual
// (ADR-0161 §6, §7).
func carriesApprovedAnswers(t *testing.T, e *dueEnv) {
	ctx := t.Context()
	for _, tc := range []struct {
		approval gathering.AttendeeApproval
		want     bool
	}{
		{gathering.AttendeeApprovalAutomatic, true},
		{gathering.AttendeeApprovalManual, false},
	} {
		v := e.createPoll(t, alice, approval(string(tc.approval), tc.approval), 1)
		only := e.candidateList(t, alice, v.ID)[0].ID
		e.vote(t, bob, v.ID, only, gathering.VoteYes)
		e.vote(t, carol, v.ID, only, gathering.VoteMaybe)
		e.vote(t, dave, v.ID, only, gathering.VoteNo)
		if _, err := e.svc.Confirm(ctx, alice, v.ID, only); err != nil {
			t.Fatalf("%s: Confirm: %v", tc.approval, err)
		}
		e.wantApproved(t, string(tc.approval)+" carried", v.ID, map[string]bool{bob: tc.want, carol: tc.want, dave: false})
		if got, err := e.svc.Get(ctx, bob, v.ID); err != nil || got.Viewer.Approved != tc.want {
			t.Errorf("%s: the event as a carried yes: viewer %+v, %v; want approved %v", tc.approval, got.Viewer, err, tc.want)
		}
	}
}
