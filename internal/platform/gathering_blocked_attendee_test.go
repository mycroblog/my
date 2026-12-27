// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"crypto/ecdh"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/domain/gathering"
	domainnotification "github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

func (e *eventEnv) block(t *testing.T, by, on string) {
	t.Helper()
	if _, err := e.app.Graph.Block(t.Context(), e.ids[by], e.ids[on]); err != nil {
		t.Fatalf("Block(%s, %s) = %v", by, on, err)
	}
}

// answerLater answers for name a minute after what came before.
func (e *eventEnv) answerLater(t *testing.T, name string, a gathering.Answer) {
	t.Helper()
	e.clock.Advance(time.Minute)
	e.answer(t, name, a)
}

// wantBlockedAttendees checks the event_blocked_attendee notifications of each user of want: the
// people whom they tell of, by name. The users of the event that want leaves out have none.
func (e *eventEnv) wantBlockedAttendees(t *testing.T, what string, want map[string][]string) {
	t.Helper()
	for name := range e.ids {
		var got, keys []string
		for _, n := range e.notices(t, name) {
			if n.Type == domainnotification.TypeEventBlockedAttendee {
				got = append(got, n.Key)
			}
		}
		for _, about := range want[name] {
			keys = append(keys, domainnotification.EventBlockedAttendeeKey(e.event.ID, e.ids[about]))
		}
		slices.Sort(got)
		slices.Sort(keys)
		if !slices.Equal(got, keys) {
			t.Errorf("%s: %s has event_blocked_attendee %v, want those about %v (%v)", what, name, got, want[name], keys)
		}
	}
}

// TestEventBlockedAttendeeTellsTheAttendeesWhoBlock checks ADR-0161 §18 through the app: when
// someone answers going or maybe, the attendees who block them and answered before are told, once
// per person; not those who mute them, whom they block, also mutually, who declined, who did not
// answer, or who answered after them, and not the person who joined. A change between going and
// maybe tells nobody.
func TestEventBlockedAttendeeTellsTheAttendeesWhoBlock(t *testing.T) {
	t.Parallel()
	e := newEventEnv(t, "bob", "carol", "dave", "erin", "frank", "gina", "hank", "ivan", "kate", "olga")
	for _, name := range []string{"bob", "carol", "erin", "frank", "hank", "olga"} {
		e.block(t, name, "gina")
	}
	e.block(t, "gina", "hank") // both block each other
	e.block(t, "gina", "ivan") // only gina blocks
	e.block(t, "bob", "kate")
	muteNotifications(t, e.app, e.ids["dave"], e.ids["gina"])
	for name, a := range map[string]gathering.Answer{
		"bob": gathering.AnswerGoing, "carol": gathering.AnswerMaybe, "dave": gathering.AnswerGoing,
		"frank": gathering.AnswerDeclined, "hank": gathering.AnswerGoing, "ivan": gathering.AnswerGoing,
	} {
		e.answer(t, name, a) // erin does not answer
	}
	e.drain(t)
	e.wantBlockedAttendees(t, "before anyone blocked joins", nil)

	e.answerLater(t, "gina", gathering.AnswerGoing)
	e.answerLater(t, "olga", gathering.AnswerGoing) // before the job runs, and after gina joined
	e.drain(t)
	want := map[string][]string{"bob": {"gina"}, "carol": {"gina"}}
	e.wantBlockedAttendees(t, "gina goes", want)

	e.answerLater(t, "kate", gathering.AnswerMaybe)
	e.drain(t)
	want["bob"] = []string{"gina", "kate"}
	e.wantBlockedAttendees(t, "kate may go", want)

	for _, a := range []gathering.Answer{gathering.AnswerMaybe, gathering.AnswerGoing} {
		e.answerLater(t, "gina", a)
		e.drain(t)
		e.wantBlockedAttendees(t, "gina changes to "+string(a), want)
	}
}

// TestEventBlockedAttendeeReturns checks that someone who declines and joins again is no news to
// those told before, and is to a person who answered in between (ADR-0161 §18).
func TestEventBlockedAttendeeReturns(t *testing.T) {
	t.Parallel()
	e := newEventEnv(t, "bob", "carol", "gina")
	e.block(t, "bob", "gina")
	e.block(t, "carol", "gina")
	e.answer(t, "bob", gathering.AnswerGoing)
	e.answerLater(t, "gina", gathering.AnswerGoing)
	e.drain(t)
	e.answerLater(t, "carol", gathering.AnswerMaybe)
	e.drain(t)
	e.wantBlockedAttendees(t, "gina goes", map[string][]string{"bob": {"gina"}})

	e.answerLater(t, "gina", gathering.AnswerDeclined)
	e.drain(t)
	e.answerLater(t, "gina", gathering.AnswerMaybe)
	e.drain(t)
	e.wantBlockedAttendees(t, "gina returns", map[string][]string{"bob": {"gina"}, "carol": {"gina"}})
}

// TestEventBlockedAttendeeFollowsTheBlock checks which block counts (ADR-0161 §18): one in force
// both when the person joins and when the job runs, with none back by then; and that a recipient who
// declines before the job runs is not told.
func TestEventBlockedAttendeeFollowsTheBlock(t *testing.T) {
	t.Parallel()
	e := newEventEnv(t, "bob", "carol", "dave", "erin", "frank", "gina")
	for _, name := range []string{"bob", "carol", "dave", "frank"} {
		e.block(t, name, "gina")
	}
	for _, name := range []string{"bob", "carol", "dave", "erin", "frank"} {
		e.answer(t, name, gathering.AnswerGoing)
	}
	e.answerLater(t, "gina", gathering.AnswerGoing)
	// Before the job runs.
	e.clock.Advance(time.Minute)
	e.block(t, "erin", "gina")
	e.block(t, "gina", "dave")
	if _, err := e.app.Graph.Unblock(t.Context(), e.ids["carol"], e.ids["gina"]); err != nil {
		t.Fatalf("Unblock = %v", err)
	}
	e.answer(t, "frank", gathering.AnswerDeclined)
	e.drain(t)
	e.wantBlockedAttendees(t, "after the job", map[string][]string{"bob": {"gina"}})
}

// TestEventBlockedAttendeeOfAnEventThatIsOver checks that a job that runs after the start of the
// event, or once it is canceled, tells nobody (ADR-0161 §18).
func TestEventBlockedAttendeeOfAnEventThatIsOver(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(t *testing.T, e *eventEnv){
		"started": func(_ *testing.T, e *eventEnv) { e.clock.Set(e.start.Add(3*time.Hour + time.Minute)) },
		"canceled": func(t *testing.T, e *eventEnv) {
			if _, err := e.app.Events.Cancel(t.Context(), e.ids["alice"], e.event.ID, ""); err != nil {
				t.Fatalf("Cancel = %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEventEnv(t, "bob", "gina")
			e.block(t, "bob", "gina")
			e.answer(t, "bob", gathering.AnswerGoing)
			e.drain(t)
			e.answerLater(t, "gina", gathering.AnswerGoing)
			end(t, e)
			e.drain(t)
			e.wantBlockedAttendees(t, name, nil)
		})
	}
}

// TestEventBlockedAttendeeByAConfirmedDate checks ADR-0161 §18 for the answers that a confirmed date
// carries over: those who then go or may go are told of the people they block who do too, whoever
// voted first, and those who answered no neither are told nor told of.
func TestEventBlockedAttendeeByAConfirmedDate(t *testing.T) {
	t.Parallel()
	e := newEventEnv(t, "bob", "carol", "dave", "gina")
	ctx := t.Context()
	poll, err := e.app.Events.Create(ctx, e.ids["alice"], appgathering.CreateInput{
		Settings:   gathering.Settings{Title: "Picnic", TimeZone: "Asia/Tokyo"},
		Candidates: []gathering.Schedule{{StartsAt: e.start.Add(3 * time.Hour), EndsAt: e.start.Add(4 * time.Hour)}},
	})
	if err != nil {
		t.Fatalf("Create = %v", err)
	}
	e.event = poll
	cands, err := e.app.Events.Candidates(ctx, e.ids["alice"], poll.ID)
	if err != nil || len(cands) != 1 {
		t.Fatalf("Candidates = %+v, %v", cands, err)
	}
	for _, pair := range [][2]string{{"bob", "gina"}, {"carol", "gina"}, {"gina", "carol"}, {"dave", "bob"}, {"bob", "carol"}} {
		e.block(t, pair[0], pair[1])
	}
	for _, v := range []struct {
		name string
		vote gathering.Vote
	}{{"bob", gathering.VoteYes}, {"gina", gathering.VoteMaybe}, {"carol", gathering.VoteNo}, {"dave", gathering.VoteMaybe}} {
		e.clock.Advance(time.Minute)
		if _, err := e.app.Events.Vote(ctx, e.ids[v.name], poll.ID, cands[0].ID, v.vote); err != nil {
			t.Fatalf("Vote(%s) = %v", v.name, err)
		}
	}
	e.drain(t)
	e.wantBlockedAttendees(t, "the date poll", nil)

	if _, err := e.app.Events.Confirm(ctx, e.ids["alice"], poll.ID, cands[0].ID); err != nil {
		t.Fatalf("Confirm = %v", err)
	}
	e.drain(t)
	want := map[string][]string{"bob": {"gina"}, "dave": {"bob"}}
	e.wantBlockedAttendees(t, "confirmed", want)
	e.answerLater(t, "gina", gathering.AnswerGoing)
	e.drain(t)
	e.wantBlockedAttendees(t, "gina changes the answer carried over", want)
}

// TestEventBlockedAttendeeNamesNobody checks that an event_blocked_attendee, in the API, by Web
// Push, and by email, carries the event and nothing of the person who joined, and that the Events
// row turned off stops it (ADR-0161 §18).
func TestEventBlockedAttendeeNamesNobody(t *testing.T) {
	t.Parallel()
	const joiner = "blockedneedle"
	e := newEventBoardNotifyEnv(t, "alice", "gina", "olga", joiner)
	if res := e.send(joiner, http.MethodPatch, "/accounts/update_credentials", map[string]any{"display_name": "Displayneedle"}, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("PATCH update_credentials = %s", e.outcome(res))
	}
	ev := e.createEvent("", nil)
	keys := map[string]*ecdh.PrivateKey{}
	var auth []byte
	for _, name := range []string{"gina", "olga", joiner} {
		e.answer(name, ev.Id, gathering.AnswerDeclined)
		e.setGroup(name, clientapi.NotificationGroupEvent, "email", true)
		keys[name], auth = e.subscribePush(name, string(clientapi.NotificationTypeEventBlockedAttendee))
	}
	e.setGroup("olga", clientapi.NotificationGroupEvent, "in_app", false)
	e.setGroup("olga", clientapi.NotificationGroupEvent, "email", false)
	for _, name := range []string{"gina", "olga"} {
		if _, err := e.app.Graph.Block(t.Context(), e.ids[name], e.ids[joiner]); err != nil {
			t.Fatal(err)
		}
		e.answer(name, ev.Id, gathering.AnswerGoing)
	}
	e.drain()
	mailed := len(e.mail.Sent())
	e.clock.Advance(time.Minute)
	e.answer(joiner, ev.Id, gathering.AnswerGoing)
	e.drain()

	leaks := func(where, text string) {
		t.Helper()
		for _, secret := range []string{e.ids[joiner], joiner, "Displayneedle"} {
			if strings.Contains(text, secret) {
				t.Errorf("%s holds %q of the person who joined: %s", where, secret, text)
			}
		}
	}
	for _, name := range []string{"olga", joiner} {
		if got := e.apiNotifications(name); len(got) != 0 {
			t.Errorf("%s has the notifications %+v, want none", name, got)
		}
	}
	notices := e.apiNotifications("gina")
	if len(notices) != 1 {
		t.Fatalf("gina has %d notifications %+v, want 1", len(notices), notices)
	}
	n := notices[0]
	if n.Type != clientapi.NotificationTypeEventBlockedAttendee || n.Account != nil || n.EventId == nil || *n.EventId != ev.Id || n.Event == nil || n.Event.Id != ev.Id {
		t.Errorf("gina's notification = %+v, want an event_blocked_attendee of %s without an account", n, ev.Id)
	}
	if n.Event != nil {
		if got := attendeeFlags(n.Event.Viewer); got != noAttendeeFlags {
			t.Errorf("the event of the notification says %s of the attendees, want nothing", got)
		}
	}
	for _, path := range []string{"/notifications", "/notifications/" + n.Id} {
		res := e.send("gina", http.MethodGet, path, nil, nil, nil)
		body, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d, %v", path, res.StatusCode, err)
		}
		leaks("GET "+path, string(body))
	}

	sent := e.push.sent()
	if len(sent) != 1 || sent[0].URL != "https://push.example.net/send/gina" {
		t.Fatalf("%d push messages %+v, want one to gina", len(sent), sent)
	}
	leaks("the push message", string(openPush(t, sent[0].Body, keys["gina"], auth)))
	if p := openPushMessage(t, sent[0].Body, keys["gina"], auth); p.Type != domainnotification.TypeEventBlockedAttendee || p.NotificationID != n.Id || p.Title == "" {
		t.Errorf("the push message = %+v, want the notification %s with a title", p, n.Id)
	}

	e.clock.Set(eventBoardStart.Add(domainnotification.EmailDelay + 5*time.Minute))
	e.drain()
	mails := e.mail.Sent()[mailed:]
	if len(mails) != 1 || mails[0].To != "gina@example.com" {
		t.Fatalf("%d emails %+v, want one to gina", len(mails), mails)
	}
	m := mails[0]
	if m.Subject == "" || !strings.Contains(m.Text, "/notifications/"+n.Id) {
		t.Errorf("the email: subject %q, text %q, want a subject and the link to the notification %s", m.Subject, m.Text, n.Id)
	}
	leaks("the email", fmt.Sprint(m.Subject, m.Text, m.HTML))
}
