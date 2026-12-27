// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/domain/gathering"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
)

// noAttendeeFlags is attendeeFlags of an event that says nothing of its attendees.
const noAttendeeFlags = "blocks - mutes - unlisted -"

// attendeeFlags is what v says of the attendees whom the user blocks, mutes, and does not see
// listed: "-" for what it leaves out.
func attendeeFlags(v clientapi.EventViewer) string {
	flag := func(b *bool) string {
		if b == nil {
			return "-"
		}
		return fmt.Sprint(*b)
	}
	return fmt.Sprintf("blocks %s mutes %s unlisted %s", flag(v.BlocksAttendee), flag(v.MutesAttendee), flag(v.UnlistedAttendees))
}

// The answers of attendeeFlags to a user whose token may read the blocks and the mutes.
const (
	flagsNone        = "blocks false mutes false unlisted false"
	flagsBlocks      = "blocks true mutes false unlisted false"
	flagsMutes       = "blocks false mutes true unlisted false"
	flagsBlocksMutes = "blocks true mutes true unlisted false"
	flagsUnlisted    = "blocks false mutes false unlisted true"
)

func (e *eventBoardEnv) block(by, on string) {
	e.t.Helper()
	if _, err := e.app.Graph.Block(e.t.Context(), e.ids[by], e.ids[on]); err != nil {
		e.t.Fatalf("Block(%s, %s) = %v", by, on, err)
	}
}

// wantFlags checks attendeeFlags of the event as each user of want reads it.
func (e *eventBoardEnv) wantFlags(what, eventID string, want map[string]string) {
	e.t.Helper()
	for user, flags := range want {
		if got := attendeeFlags(e.event(user, eventID).Viewer); got != flags {
			e.t.Errorf("%s: the event as %s says %s, want %s", what, user, got, flags)
		}
	}
}

// createDatePoll creates an event of alice's with a date poll of n candidates, and returns its ID
// and those of the candidates.
func (e *eventBoardEnv) createDatePoll(n int) (string, []string) {
	e.t.Helper()
	ctx := e.t.Context()
	var cands []gathering.Schedule
	for i := range n {
		start := e.clock.Now().Add(time.Duration(i+1) * 24 * time.Hour)
		cands = append(cands, gathering.Schedule{StartsAt: start, EndsAt: start.Add(time.Hour)})
	}
	v, err := e.app.Events.Create(ctx, e.ids["alice"], appgathering.CreateInput{Settings: gathering.Settings{Title: "Picnic", TimeZone: "Asia/Tokyo"}, Candidates: cands})
	if err != nil {
		e.t.Fatalf("Create = %v", err)
	}
	cs, err := e.app.Events.Candidates(ctx, e.ids["alice"], v.ID)
	if err != nil || len(cs) != n {
		e.t.Fatalf("Candidates = %+v, %v", cs, err)
	}
	var ids []string
	for _, c := range cs {
		ids = append(ids, c.ID)
	}
	return v.ID, ids
}

func (e *eventBoardEnv) vote(user, eventID, candidateID string, v gathering.Vote) {
	e.t.Helper()
	if _, err := e.app.Events.Vote(e.t.Context(), e.ids[user], eventID, candidateID, v); err != nil {
		e.t.Fatalf("Vote(%s, %s) = %v", user, v, err)
	}
}

// TestEventTellsOfBlockedAndMutedAttendees checks what an event says of its attendees who answered
// going or maybe, before and after the user answers (ADR-0161 §18): whether the user blocks and
// whether they mute any of them, without the people who block the user, who alone make it say that
// someone is not listed, as the list of the attendees has it.
func TestEventTellsOfBlockedAndMutedAttendees(t *testing.T) {
	t.Parallel()
	want := map[string]string{
		"neil":   flagsNone,        // no relation
		"bob":    flagsBlocks,      // blocks gina
		"rita":   flagsUnlisted,    // gina blocks rita
		"max":    flagsUnlisted,    // both block each other
		"mia":    flagsMutes,       // mutes mona for an hour
		"mick":   flagsUnlisted,    // mutes gina, who blocks mick
		"both":   flagsBlocksMutes, // blocks gina and mutes mona
		"donald": flagsNone,        // blocks and mutes dan, who declined
		"alice":  flagsMutes,       // organizes, and mutes mona
	}
	users := []string{"gina", "mona", "dan"}
	for name := range want {
		users = append(users, name)
	}
	e := newEventBoardEnv(t, platform.AppOptions{}, users...)
	ev := e.createEvent("", nil).Id
	e.wantFlags("nobody attends", ev, map[string]string{"bob": flagsNone, "rita": flagsNone, "alice": flagsNone})
	e.answer("gina", ev, gathering.AnswerGoing)
	e.answer("mona", ev, gathering.AnswerMaybe)
	e.answer("dan", ev, gathering.AnswerDeclined)
	for _, pair := range [][2]string{{"bob", "gina"}, {"gina", "rita"}, {"max", "gina"}, {"gina", "max"}, {"gina", "mick"}, {"both", "gina"}, {"donald", "dan"}} {
		e.block(pair[0], pair[1])
	}
	e.mute("mia", "mona", time.Hour)
	e.mute("mick", "gina", 0)
	e.mute("both", "mona", 0)
	e.mute("donald", "dan", 0)
	e.mute("alice", "mona", 0)
	e.wantFlags("before the answers", ev, want)
	for user, flags := range want {
		if listed, unlisted := len(e.attendees(user, ev)), flags == flagsUnlisted; (listed < 2) != unlisted {
			t.Errorf("%s lists %d of the 2 attendees, and the event says %s", user, listed, flags)
		}
	}

	for user, flags := range want {
		var got clientapi.Event
		if out := e.call(user, http.MethodPut, "/events/"+ev+"/rsvp", map[string]any{"answer": "maybe"}, &got); out != "200" {
			t.Fatalf("PUT rsvp as %s = %s", user, out)
		}
		if f := attendeeFlags(got.Viewer); f != flags {
			t.Errorf("the answer to %s's answer says %s, want %s", user, f, flags)
		}
	}
	e.wantFlags("after the answers", ev, want)

	e.at(time.Hour - time.Second)
	e.wantFlags("a second before the mute expires", ev, map[string]string{"mia": flagsMutes})
	e.at(time.Hour)
	e.wantFlags("the mute expired", ev, map[string]string{"mia": flagsNone})
}

// TestEventTellsNothingMoreOfGoneAttendees checks that an attendee who is suspended or deactivated
// counts only as someone who is not listed, for whoever blocks or mutes them as for the others
// (ADR-0161 §18), and that the account module tells the deactivated from the active.
func TestEventTellsNothingMoreOfGoneAttendees(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "bob", "mia", "sam", "sue", "dee")
	gone := map[string]func(){
		"sue": func() { e.suspend("sue") },
		"dee": func() {
			if got := e.call("dee", http.MethodPost, "/accounts/deactivation", map[string]any{"password": deactivationPassword}, nil); got != "200" {
				t.Fatalf("deactivate dee = %s", got)
			}
		},
	}
	for name, leave := range gone {
		ev := e.createEvent("", nil).Id
		e.answer(name, ev, gathering.AnswerGoing)
		e.block("bob", name)
		e.mute("mia", name, 0)
		e.drain()
		e.wantFlags(name+" is there", ev, map[string]string{"bob": flagsBlocks, "mia": flagsMutes, "sam": flagsNone})
		leave()
		e.drain()
		e.wantFlags(name+" is gone", ev, map[string]string{"bob": flagsUnlisted, "mia": flagsUnlisted, "sam": flagsUnlisted})
	}

	actor, err := e.app.Accounts.EnsureInstanceActor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	active, err := e.app.Accounts.ActiveAmong(t.Context(), []string{e.ids["alice"], e.ids["dee"], actor.ID, eventBoardMissingID})
	if err != nil || !active[e.ids["alice"]] || active[e.ids["dee"]] || active[actor.ID] || active[eventBoardMissingID] {
		t.Errorf("ActiveAmong = %v, %v; want alice alone", active, err)
	}
}

// TestEventTellsOfTheVotersOfItsDatePoll checks what an event says of those who answered its date
// poll (ADR-0161 §18): whatever they answered, before and after the user answers, but not who
// answered only a candidate that was withdrawn; and once a date is confirmed, only of those who go
// or may go.
func TestEventTellsOfTheVotersOfItsDatePoll(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "bob", "carol", "dave", "mia", "gina", "mona")
	ev, cands := e.createDatePoll(2)
	e.block("bob", "gina")
	e.block("carol", "mona")
	e.block("mona", "dave")
	e.mute("mia", "gina", 0)
	e.wantFlags("no votes", ev, map[string]string{"bob": flagsNone, "carol": flagsNone, "dave": flagsNone, "mia": flagsNone})
	e.vote("gina", ev, cands[0], gathering.VoteNo)
	e.vote("mona", ev, cands[1], gathering.VoteYes)
	want := map[string]string{"alice": flagsNone, "bob": flagsBlocks, "carol": flagsBlocks, "dave": flagsUnlisted, "mia": flagsMutes}
	e.wantFlags("the votes", ev, want)
	for _, user := range []string{"bob", "carol", "dave", "mia"} {
		e.vote(user, ev, cands[0], gathering.VoteMaybe)
	}
	e.wantFlags("the votes, after the user's", ev, want)

	if got := e.call("alice", http.MethodDelete, "/events/"+ev+"/candidates/"+cands[1], nil, nil); got != "204" && got != "200" {
		t.Fatalf("DELETE candidate = %s", got)
	}
	e.wantFlags("mona's candidate withdrawn", ev, map[string]string{"alice": flagsNone, "bob": flagsBlocks, "carol": flagsNone, "dave": flagsNone, "mia": flagsMutes})

	if got := e.call("alice", http.MethodPost, "/events/"+ev+"/candidates/"+cands[0]+"/confirm", nil, nil); got != "200" {
		t.Fatalf("POST confirm = %s", got)
	}
	e.wantFlags("confirmed without gina, who answered no", ev, map[string]string{"bob": flagsNone, "mia": flagsNone})
}

// TestEventAnswersTellOfTheAttendees checks that every answer about one event says of its attendees
// what the event says, and that the lists of events say none of it (ADR-0161 §18).
func TestEventAnswersTellOfTheAttendees(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "gina", "cora")
	e.mute("alice", "gina", 0)
	created := e.createEvent("", nil)
	if got := attendeeFlags(created.Viewer); got != flagsNone {
		t.Errorf("POST /events says %s, want %s", got, flagsNone)
	}
	poll, cands := e.createDatePoll(1)
	e.vote("gina", poll, cands[0], gathering.VoteYes)
	e.answer("gina", created.Id, gathering.AnswerGoing)

	base := "/events/" + created.Id
	for _, q := range []string{"", "?organizer_id=" + e.ids["alice"]} {
		var page struct {
			Items []struct {
				Viewer map[string]json.RawMessage `json:"viewer"`
			} `json:"items"`
		}
		if got := e.outcome(e.send("alice", http.MethodGet, "/events"+q, nil, nil, &page)); got != "200" || len(page.Items) != 2 {
			t.Fatalf("GET /events%s = %s with %d events, want 2", q, got, len(page.Items))
		}
		for _, item := range page.Items {
			for _, field := range []string{"blocks_attendee", "mutes_attendee", "unlisted_attendees"} {
				if v, ok := item.Viewer[field]; ok || len(item.Viewer) == 0 {
					t.Errorf("GET /events%s says %s %s, want it left out", q, field, v)
				}
			}
		}
	}

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, base, nil},
		{http.MethodPatch, base, map[string]any{"title": "Chess night"}},
		{http.MethodPut, base + "/rsvp", map[string]any{"answer": "going"}},
		{http.MethodPut, base + "/coorganizers/" + e.ids["cora"], nil},
		{http.MethodDelete, base + "/coorganizers/" + e.ids["cora"], nil},
		{http.MethodPost, "/events/" + poll + "/candidates/" + cands[0] + "/confirm", nil},
		{http.MethodPost, base + "/cancel", nil},
	} {
		var ev clientapi.Event
		if got := e.call("alice", tc.method, tc.path, tc.body, &ev); got != "200" {
			t.Errorf("%s %s = %s", tc.method, tc.path, got)
		} else if got := attendeeFlags(ev.Viewer); got != flagsMutes {
			t.Errorf("%s %s says %s, want %s", tc.method, tc.path, got, flagsMutes)
		}
	}
}

// TestEventAttendeeFlagsNeedTheirScopes checks that a token learns of the blocks with read:blocks
// or write:blocks alone and of the mutes with read:mutes or write:mutes alone, and with neither
// that someone is not listed (ADR-0090 §4, ADR-0161 §18), in the answers to reads and writes.
func TestEventAttendeeFlagsNeedTheirScopes(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "bob", "gina", "mona", "rex")
	ev := e.createEvent("", nil).Id
	for _, name := range []string{"gina", "mona", "rex"} {
		e.answer(name, ev, gathering.AnswerGoing)
	}
	e.block("bob", "gina")
	e.block("rex", "bob")
	e.mute("bob", "mona", 0)
	for _, tc := range []struct{ scope, want string }{
		{"", "blocks - mutes - unlisted true"},
		{" read:blocks", "blocks true mutes - unlisted true"},
		{" write:blocks", "blocks true mutes - unlisted true"},
		{" read:mutes", "blocks - mutes true unlisted true"},
		{" write:mutes", "blocks - mutes true unlisted true"},
		{" read:blocks read:mutes", "blocks true mutes true unlisted true"},
	} {
		token := e.appToken("bob", "read:events write:events"+tc.scope)
		if got := attendeeFlags(e.event(token, ev).Viewer); got != tc.want {
			t.Errorf("GET the event with%s = %s, want %s", tc.scope, got, tc.want)
		}
		var answered clientapi.Event
		if got := e.call(token, http.MethodPut, "/events/"+ev+"/rsvp", map[string]any{"answer": "maybe"}, &answered); got != "200" {
			t.Fatalf("PUT rsvp with%s = %s", tc.scope, got)
		}
		if got := attendeeFlags(answered.Viewer); got != tc.want {
			t.Errorf("PUT rsvp with%s = %s, want %s", tc.scope, got, tc.want)
		}
	}
}
