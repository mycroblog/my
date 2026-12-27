// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/domain/gathering"
	domainnotification "github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
)

// body returns the body of a GET of path as user, which succeeds.
func (e *eventBoardEnv) body(user, path string) string {
	e.t.Helper()
	res := e.send(user, http.MethodGet, path, nil, nil, nil)
	b, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		e.t.Fatalf("GET %s as %s = %d %s, %v", path, user, res.StatusCode, b, err)
	}
	return string(b)
}

// TestEventAttendanceEndedTellsTheTitleAlone checks ADR-0161 §11 and §18 for what an
// event_attendance_ended says, in the API, by Web Push, and by email: the title that the event had
// then, and nothing of the hosts, the date, the place, or the reason, also after a new title and
// once the event is seen again; the title needs read:events; and the organizers are told nothing.
func TestEventAttendanceEndedTellsTheTitleAlone(t *testing.T) {
	t.Parallel()
	const organizer, coorganizer = "alice", "coraneedle"
	e := newEventBoardNotifyEnv(t, organizer, coorganizer, "gina", "olga")
	for user, name := range map[string]string{organizer: "Hostneedle", coorganizer: "Cohostneedle"} {
		if res := e.send(user, http.MethodPatch, "/accounts/update_credentials", map[string]any{"display_name": name}, nil, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("PATCH update_credentials = %s", e.outcome(res))
		}
	}
	ev := e.createEvent("", map[string]any{
		"title": "Titleneedle night", "description": "Descriptionneedle",
		"places": []map[string]any{{"kind": "physical", "name": "Placeneedle", "address": "1-2-3 Addressneedle"}},
	})
	if got := e.call(organizer, http.MethodPut, "/events/"+ev.Id+"/coorganizers/"+e.ids[coorganizer], nil, nil); got != "200" {
		t.Fatalf("PUT coorganizers = %s", got)
	}
	e.answer("gina", ev.Id, gathering.AnswerGoing)
	e.answer("olga", ev.Id, gathering.AnswerGoing)
	for _, name := range []string{"gina", organizer, coorganizer} {
		e.setGroup(name, clientapi.NotificationGroupEvent, "email", true)
	}
	key, auth := e.subscribePush("gina", string(clientapi.NotificationTypeEventAttendanceEnded))
	e.drain()
	mailed := len(e.mail.Sent())

	e.clock.Advance(time.Minute)
	e.block(organizer, "gina")
	e.block("olga", organizer)
	e.drain()

	leaks := func(where, text string) {
		t.Helper()
		for _, secret := range []string{
			e.ids[organizer], e.ids[coorganizer], "Hostneedle", "Cohostneedle", coorganizer, "@" + organizer, "Descriptionneedle", "Placeneedle",
			"Addressneedle", "Renamedneedle", "2026-11-01T15:00", "15:00", "withdrawn", "dedupe", "attendance_ended:", "block", "Block",
		} {
			if strings.Contains(text, secret) {
				t.Errorf("%s holds %q: %s", where, secret, text)
			}
		}
	}
	// The event is gone for gina, and the hosts see it without her.
	for _, req := range [][2]string{{http.MethodGet, ""}, {http.MethodGet, "/attendees"}, {http.MethodPut, "/rsvp"}} {
		var body any
		if req[0] == http.MethodPut {
			body = map[string]any{"answer": "going"}
		}
		if got := e.call("gina", req[0], "/events/"+ev.Id+req[1], body, nil); !strings.HasPrefix(got, "404 ") {
			t.Errorf("%s /events/{id}%s as gina = %s, want 404", req[0], req[1], got)
		}
	}
	for _, host := range []string{organizer, coorganizer} {
		if got := e.event(host, ev.Id).GoingCount; got != 0 {
			t.Errorf("going_count as %s = %d, want 0", host, got)
		}
		if got := e.attendees(host, ev.Id); len(got) != 0 {
			t.Errorf("the attendees as %s = %+v, want none", host, got)
		}
		if got := e.apiNotifications(host); len(got) != 0 {
			t.Errorf("%s has the notifications %+v, want none", host, got)
		}
		for _, path := range []string{"/events/" + ev.Id, "/events/" + ev.Id + "/attendees", "/events"} {
			if text := e.body(host, path); strings.Contains(text, "withdrawn") || strings.Contains(text, e.ids["gina"]) {
				t.Errorf("GET %s as %s tells of the withdrawal: %s", path, host, text)
			}
		}
	}
	if got := e.apiNotifications("olga"); len(got) != 0 {
		t.Errorf("olga, who blocked, has the notifications %+v, want none", got)
	}

	e.clock.Advance(time.Minute)
	if got := e.call(organizer, http.MethodPatch, "/events/"+ev.Id, map[string]any{"title": "Renamedneedle night"}, nil); got != "200" {
		t.Fatalf("PATCH title = %s", got)
	}
	e.drain()
	var id string
	check := func(what string) {
		t.Helper()
		notices := e.apiNotifications("gina")
		if len(notices) != 1 {
			t.Fatalf("%s: gina has %d notifications %+v, want 1", what, len(notices), notices)
		}
		n := notices[0]
		id = n.Id
		if n.Type != clientapi.NotificationTypeEventAttendanceEnded || n.EventId == nil || *n.EventId != ev.Id || n.Account != nil || n.Event != nil ||
			n.EventTitle == nil || *n.EventTitle != "Titleneedle night" {
			t.Errorf("%s: gina's notification = %+v, want an event_attendance_ended with the first title alone", what, n)
		}
		for _, path := range []string{"/notifications", "/notifications/" + n.Id} {
			text := e.body("gina", path)
			leaks(what+": GET "+path, text)
			if !strings.Contains(text, "Titleneedle night") || strings.Contains(text, `"event":`) {
				t.Errorf("%s: GET %s = %s, want the title and no event", what, path, text)
			}
		}
	}
	check("across the block")

	sent := e.push.sent()
	if len(sent) != 1 || sent[0].URL != "https://push.example.net/send/gina" {
		t.Fatalf("%d push messages %+v, want one to gina", len(sent), sent)
	}
	message := string(openPush(t, sent[0].Body, key, auth))
	leaks("the push message", message)
	if p := openPushMessage(t, sent[0].Body, key, auth); p.Type != domainnotification.TypeEventAttendanceEnded || p.NotificationID != id || !strings.Contains(message, "Titleneedle night") {
		t.Errorf("the push message = %s, want the notification %s with the title of the event", message, id)
	}

	e.clock.Set(eventBoardStart.Add(domainnotification.EmailDelay + 5*time.Minute))
	e.drain()
	mails := e.mail.Sent()[mailed:]
	if len(mails) != 1 || mails[0].To != "gina@example.com" {
		t.Fatalf("%d emails %+v, want one to gina", len(mails), mails)
	}
	mail := fmt.Sprint(mails[0].Subject, "\n", mails[0].Text, "\n", mails[0].HTML)
	leaks("the email", strings.ReplaceAll(mail, "display: block", "")) // of its styles
	if !strings.Contains(mail, "Titleneedle night") || !strings.Contains(mails[0].Text, "/notifications/"+id) {
		t.Errorf("the email = %s, want the title and the link to the notification %s", mail, id)
	}

	for scope, want := range map[string]string{"read:notifications": "", "read:notifications read:events": "Titleneedle night"} {
		got := ""
		if notices := e.apiNotifications(e.appToken("gina", scope)); len(notices) != 1 {
			t.Errorf("with %s gina has %d notifications, want 1", scope, len(notices))
		} else if notices[0].EventTitle != nil {
			got = *notices[0].EventTitle
		}
		if got != want {
			t.Errorf("event_title with %s = %q, want %q", scope, got, want)
		}
	}

	// Once the block is lifted she sees the event without an answer, and the notification as before.
	if _, err := e.app.Graph.Unblock(t.Context(), e.ids[organizer], e.ids["gina"]); err != nil {
		t.Fatal(err)
	}
	e.drain()
	if v := e.event("gina", ev.Id).Viewer; v.Answer != nil || v.Approved {
		t.Errorf("the event as gina after the block = %+v, want no answer", v)
	}
	check("after the block")
}

// TestEventAnswerOfAWithdrawalIsRefused checks that nobody answers an event with what the server
// records of a withdrawal (ADR-0161 §18).
func TestEventAnswerOfAWithdrawalIsRefused(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "gina")
	ev := e.createEvent("", nil).Id
	e.answer("gina", ev, gathering.AnswerGoing)
	if got := e.call("gina", http.MethodPut, "/events/"+ev+"/rsvp", map[string]any{"answer": "withdrawn"}, nil); !strings.HasPrefix(got, "4") {
		t.Errorf("PUT rsvp withdrawn = %s, want it refused", got)
	}
	if v := e.event("gina", ev).Viewer; v.Answer == nil || *v.Answer != clientapi.EventAnswer(gathering.AnswerGoing) {
		t.Errorf("the answer after the refusal = %v, want going", v.Answer)
	}
}
