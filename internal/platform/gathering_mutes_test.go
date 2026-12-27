// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/domain/gathering"
	domainnotification "github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
)

// muteNotifications mutes target by account with its notifications hidden.
func muteNotifications(t *testing.T, app *platform.App, account, target string) {
	t.Helper()
	if _, err := app.Graph.Mute(t.Context(), account, target, appgraph.MuteInput{HideNotifications: true}); err != nil {
		t.Fatalf("Mute = %v", err)
	}
}

// move gives the event a new date and returns its confirmation and the notification of the change.
func (e *eventEnv) move(t *testing.T, startsIn time.Duration) (string, eventNotice) {
	t.Helper()
	s := gathering.Schedule{StartsAt: e.start.Add(startsIn), EndsAt: e.start.Add(startsIn + time.Hour)}
	v, err := e.app.Events.Update(t.Context(), e.ids["alice"], e.event.ID, appgathering.Patch{Schedule: &s})
	if err != nil {
		t.Fatalf("Update = %v", err)
	}
	e.drain(t)
	return v.Confirmation.ID, eventNotice{domainnotification.TypeEventChanged, domainnotification.EventChangedKey(v.Confirmation.ID)}
}

// TestEventNoticesPassTheMuteOfThoseWhoAnswered checks ADR-0161 §18 through the app for users who
// mute the organizer with its notifications hidden: whoever answered the date poll, whatever the
// answer, gets event_schedule_confirmed, those who then go or may go get event_changed,
// event_reminder, and event_started, and a user who is only invited gets none of them.
func TestEventNoticesPassTheMuteOfThoseWhoAnswered(t *testing.T) {
	t.Parallel()
	e := newEventEnv(t, "bob", "carol", "dave", "erin", "frank")
	ctx := t.Context()
	poll, err := e.app.Events.Create(ctx, e.ids["alice"], appgathering.CreateInput{
		Settings: gathering.Settings{Title: "Picnic", TimeZone: "Asia/Tokyo"},
		Candidates: []gathering.Schedule{
			{StartsAt: e.start.Add(3 * time.Hour), EndsAt: e.start.Add(4 * time.Hour)},
			{StartsAt: e.start.Add(27 * time.Hour), EndsAt: e.start.Add(28 * time.Hour)},
		},
	})
	if err != nil {
		t.Fatalf("Create = %v", err)
	}
	e.event = poll
	cands, err := e.app.Events.Candidates(ctx, e.ids["bob"], poll.ID)
	if err != nil || len(cands) != 2 {
		t.Fatalf("Candidates = %+v, %v", cands, err)
	}
	for name, vote := range map[string]gathering.Vote{"bob": gathering.VoteYes, "carol": gathering.VoteMaybe, "dave": gathering.VoteNo} {
		if _, err := e.app.Events.Vote(ctx, e.ids[name], poll.ID, cands[0].ID, vote); err != nil {
			t.Fatalf("Vote(%s) = %v", name, err)
		}
	}
	// frank, who mutes nobody, shows what an invitee gets without a mute.
	for _, name := range []string{"bob", "carol", "dave", "erin"} {
		muteNotifications(t, e.app, e.ids[name], e.ids["alice"])
	}
	for _, name := range []string{"erin", "frank"} {
		if _, err := e.app.Events.Invite(ctx, e.ids["alice"], poll.ID, e.ids[name]); err != nil {
			t.Fatalf("Invite(%s) = %v", name, err)
		}
	}
	v, err := e.app.Events.Confirm(ctx, e.ids["alice"], poll.ID, cands[0].ID)
	if err != nil {
		t.Fatalf("Confirm = %v", err)
	}
	e.drain(t)
	confirmed := eventNotice{domainnotification.TypeEventScheduleConfirmed, domainnotification.EventScheduleConfirmedKey(v.Confirmation.ID)}

	// bob goes and carol may go, as the confirmation carried their votes over.
	conf, changed := e.move(t, 5*time.Hour)
	e.at(t, 4*time.Hour+time.Minute)
	e.at(t, 5*time.Hour+time.Minute)
	reminder := eventNotice{domainnotification.TypeEventReminder, domainnotification.EventReminderKey(conf, 60)}
	started := eventNotice{domainnotification.TypeEventStarted, domainnotification.EventStartedKey(conf)}
	wantNotices(t, "bob", e.notices(t, "bob"), confirmed, changed, reminder, started)
	wantNotices(t, "carol", e.notices(t, "carol"), confirmed, changed, reminder, started)
	wantNotices(t, "dave", e.notices(t, "dave"), confirmed)
	wantNotices(t, "erin", e.notices(t, "erin"))
	if got := e.notices(t, "frank"); len(got) != 3 || got[0].Type != domainnotification.TypeEventInvited || got[1] != confirmed || got[2] != changed {
		t.Errorf("frank: notifications = %+v, want the invitation, %+v, and %+v", got, confirmed, changed)
	}
}

// TestEventMuteAppliesAgainAfterDeclining checks ADR-0161 §18 through the app: a user who went, then
// declined, and is then invited is only invited, so the mute of the organizer hides the notifications
// from then on, and those of before stay; one who still may go gets them all.
func TestEventMuteAppliesAgainAfterDeclining(t *testing.T) {
	t.Parallel()
	e := newEventEnv(t, "bob", "carol", "dave")
	ctx := t.Context()
	e.answer(t, "bob", gathering.AnswerGoing)
	e.answer(t, "carol", gathering.AnswerMaybe)
	e.answer(t, "dave", gathering.AnswerGoing)
	muteNotifications(t, e.app, e.ids["bob"], e.ids["alice"])
	muteNotifications(t, e.app, e.ids["carol"], e.ids["alice"])
	_, first := e.move(t, 6*time.Hour)

	// dave declines and is invited as bob is, without a mute.
	for _, name := range []string{"bob", "dave"} {
		e.answer(t, name, gathering.AnswerDeclined)
		if _, err := e.app.Events.Invite(ctx, e.ids["alice"], e.event.ID, e.ids[name]); err != nil {
			t.Fatalf("Invite(%s) = %v", name, err)
		}
	}
	e.drain(t)
	_, second := e.move(t, 7*time.Hour)
	if _, err := e.app.Events.Cancel(ctx, e.ids["alice"], e.event.ID, ""); err != nil {
		t.Fatalf("Cancel = %v", err)
	}
	e.drain(t)

	canceled := eventNotice{domainnotification.TypeEventCanceled, domainnotification.EventCanceledKey(e.event.ID)}
	wantNotices(t, "bob", e.notices(t, "bob"), first)
	wantNotices(t, "carol", e.notices(t, "carol"), first, second, canceled)
	if got := e.notices(t, "dave"); len(got) != 4 || got[0] != first || got[1].Type != domainnotification.TypeEventInvited || got[2] != second || got[3] != canceled {
		t.Errorf("dave: notifications = %+v, want %+v, the invitation, %+v, and %+v", got, first, second, canceled)
	}
}

// eventNoticeTypes returns the types of the notifications of the events of user, sorted.
func (e *eventBoardEnv) eventNoticeTypes(user string) []domainnotification.Type {
	e.t.Helper()
	page, err := e.app.Notifications.List(e.t.Context(), e.ids[user], appnotification.Query{Limit: 50})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []domainnotification.Type
	for _, n := range page {
		if n.Type.Event() {
			out = append(out, n.Type)
		}
	}
	slices.Sort(out)
	return out
}

// TestEventInvitationsAndBoardPostsStayMuted checks ADR-0161 §18 through the app: an attendee who
// mutes the organizer gets neither the organizer's event_invited nor its event_board_posted, and
// still gets event_canceled.
func TestEventInvitationsAndBoardPostsStayMuted(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "gina", "mona", "max")
	ev := e.createEvent("readers", nil)
	attendees := map[string]gathering.Answer{"gina": gathering.AnswerGoing, "mona": gathering.AnswerMaybe, "max": gathering.AnswerGoing}
	for name, a := range attendees {
		e.answer(name, ev.Id, a)
	}
	// gina mutes nobody.
	muteNotifications(t, e.app, e.ids["mona"], e.ids["alice"])
	muteNotifications(t, e.app, e.ids["max"], e.ids["alice"])
	for name := range attendees {
		if _, err := e.app.Events.Invite(t.Context(), e.ids["alice"], ev.Id, e.ids[name]); err != nil {
			t.Fatalf("Invite(%s) = %v", name, err)
		}
	}
	e.mustPostOnBoard("alice", ev.Id, map[string]any{"text": "bring snacks"})
	e.drain()
	if _, err := e.app.Events.Cancel(t.Context(), e.ids["alice"], ev.Id, ""); err != nil {
		t.Fatalf("Cancel = %v", err)
	}
	e.drain()

	canceled := []domainnotification.Type{domainnotification.TypeEventCanceled}
	for user, want := range map[string][]domainnotification.Type{
		"gina": {domainnotification.TypeEventBoardPosted, domainnotification.TypeEventCanceled, domainnotification.TypeEventInvited},
		"mona": canceled,
		"max":  canceled,
	} {
		if got := e.eventNoticeTypes(user); !slices.Equal(got, want) {
			t.Errorf("%s: notifications of the event = %v, want %v", user, got, want)
		}
	}
}

// TestEventPushAndEmailPassTheMute checks ADR-0161 §18 through the app: the Web Push message and
// the email of a cancellation reach an attendee who muted the organizer before it, and one who
// mutes it while their jobs wait; a user who is only invited and mutes it then gets neither.
func TestEventPushAndEmailPassTheMute(t *testing.T) {
	t.Parallel()
	recipients := []string{"gina", "mona", "ivy", "max"}
	e := newEventBoardNotifyEnv(t, append([]string{"alice"}, recipients...)...)
	ctx := t.Context()
	ev := e.createEvent("readers", nil)
	e.answer("gina", ev.Id, gathering.AnswerGoing)
	e.answer("mona", ev.Id, gathering.AnswerMaybe)
	for _, name := range []string{"ivy", "max"} {
		if _, err := e.app.Events.Invite(ctx, e.ids["alice"], ev.Id, e.ids[name]); err != nil {
			t.Fatalf("Invite(%s) = %v", name, err)
		}
	}
	e.drain()
	for _, name := range recipients {
		e.setGroup(name, clientapi.NotificationGroupEvent, "email", true)
		e.subscribePush(name, string(clientapi.NotificationTypeEventCanceled))
	}
	muteNotifications(t, e.app, e.ids["gina"], e.ids["alice"])
	mailed := len(e.mail.Sent())

	if _, err := e.app.Events.Cancel(ctx, e.ids["alice"], ev.Id, ""); err != nil {
		t.Fatalf("Cancel = %v", err)
	}
	// Run the jobs until the messages of the cancellation wait in the queue.
	waiting := func() int {
		n := 0
		for _, j := range e.pendingJobs() {
			if j.Type == appnotification.JobPush {
				n++
			}
		}
		return n
	}
	for waiting() == 0 {
		if ran, err := e.app.Runner.RunOnce(ctx); err != nil || !ran {
			t.Fatalf("RunOnce = %v, %v with no push message in the queue", ran, err)
		}
	}
	if n := waiting(); n != len(recipients) || len(e.push.sent()) != 0 {
		t.Fatalf("%d push messages wait and %d were sent, want one waiting for each of %v", n, len(e.push.sent()), recipients)
	}
	// max mutes nobody.
	muteNotifications(t, e.app, e.ids["mona"], e.ids["alice"])
	muteNotifications(t, e.app, e.ids["ivy"], e.ids["alice"])
	e.drain()
	e.clock.Set(eventBoardStart.Add(domainnotification.EmailDelay + 5*time.Minute))
	e.drain()

	want := []string{"gina", "max", "mona"}
	var pushed, emailed []string
	for _, r := range e.push.sent() {
		if r.Method == http.MethodPost {
			pushed = append(pushed, strings.TrimPrefix(r.URL, "https://push.example.net/send/"))
		}
	}
	for _, m := range e.mail.Sent()[mailed:] {
		emailed = append(emailed, strings.TrimSuffix(m.To, "@example.com"))
	}
	slices.Sort(pushed)
	slices.Sort(emailed)
	if !slices.Equal(pushed, want) {
		t.Errorf("push messages to %v, want %v", pushed, want)
	}
	if !slices.Equal(emailed, want) {
		t.Errorf("emails to %v, want %v", emailed, want)
	}
}
