// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// voiceMarks is what a room says of the blocks and the mutes of its viewer.
type voiceMarks struct {
	// blocks and mutes are blocks_participant and mutes_participant: "true", "false", or "" when
	// omitted.
	blocks, mutes string
	// blocked is the participant whose deprecated blocked is true, "" for nobody.
	blocked string
}

func voiceMarksOf(r clientapi.VoiceRoom) voiceMarks {
	mark := func(b *bool) string {
		switch {
		case b == nil:
			return ""
		case *b:
			return "true"
		default:
			return "false"
		}
	}
	m := voiceMarks{blocks: mark(r.BlocksParticipant), mutes: mark(r.MutesParticipant)}
	for _, p := range r.Participants {
		if p.Blocked {
			m.blocked += p.Account.Id
		}
	}
	return m
}

var voiceEnvVars = map[string]string{"MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org"}

// must is do of a request that has to answer with status.
func (c *statusesClient) must(status int, user, method, path string, body, out any) {
	c.t.Helper()
	if res := c.do(user, method, path, body, out); res.StatusCode != status {
		c.t.Fatalf("%s %s as %s = %d, want %d", method, path, user, res.StatusCode, status)
	}
}

func (c *statusesClient) openRoom(host string, settings map[string]any) string {
	c.t.Helper()
	var join clientapi.VoiceRoomJoin
	c.must(http.StatusCreated, host, http.MethodPost, "/voice/rooms", settings, &join)
	return join.Room.Id
}

// TestVoiceRoomMarksThroughAPI checks that a room tells the user whether they block and whether they
// mute anyone in it, before they join and in it, within the scopes of the token, and tells the other
// side nothing; and that blocked is true for those the user blocks alone (ADR-0100 §18, ADR-0090 §4).
func TestVoiceRoomMarksThroughAPI(t *testing.T) {
	t.Parallel()
	clock := testkit.NewClock(time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC))
	c := newStatusesClientWith(t, voiceEnvVars, platform.AppOptions{Clock: clock}, "alice", "bob", "carol", "dave", "erin")
	room := c.openRoom("alice", map[string]any{"name": "Talk"})
	path := "/voice/rooms/" + room
	for _, u := range []string{"carol", "dave"} {
		c.must(http.StatusOK, u, http.MethodPost, path+"/participation", nil, nil)
	}
	want := func(what, user string, want voiceMarks) {
		t.Helper()
		var got clientapi.VoiceRoom
		c.must(http.StatusOK, user, http.MethodGet, path, nil, &got)
		if m := voiceMarksOf(got); m != want {
			t.Errorf("%s: the room as %s = %+v, want %+v", what, user, m, want)
		}
		var page clientapi.VoiceRoomPage
		c.must(http.StatusOK, user, http.MethodGet, "/voice/rooms", nil, &page)
		if len(page.Items) != 1 {
			t.Fatalf("%s: the list as %s has %d rooms, want 1", what, user, len(page.Items))
		}
		if m := voiceMarksOf(page.Items[0]); m != want {
			t.Errorf("%s: the room in the list as %s = %+v, want %+v", what, user, m, want)
		}
	}
	none := voiceMarks{blocks: "false", mutes: "false"}
	want("without a relation", "bob", none)

	c.must(http.StatusOK, "bob", http.MethodPost, "/accounts/"+c.ids["carol"]+"/block", nil, nil)
	want("bob blocks carol", "bob", voiceMarks{blocks: "true", mutes: "false", blocked: c.ids["carol"]})
	want("bob blocks carol, outside the room", "carol", none)
	if _, err := c.app.Graph.Mute(t.Context(), c.ids["bob"], c.ids["dave"], appgraph.MuteInput{Duration: 20 * time.Second}); err != nil {
		t.Fatal(err)
	}
	both := voiceMarks{blocks: "true", mutes: "true", blocked: c.ids["carol"]}
	want("bob mutes dave too", "bob", both)

	var joined clientapi.VoiceRoomJoin
	c.must(http.StatusOK, "bob", http.MethodPost, path+"/participation", nil, &joined)
	if m := voiceMarksOf(joined.Room); m != both {
		t.Errorf("the answer to the join = %+v, want %+v", m, both)
	}
	var hand clientapi.VoiceRoom
	c.must(http.StatusOK, "bob", http.MethodPost, path+"/hand", nil, &hand)
	if m := voiceMarksOf(hand); m != both {
		t.Errorf("the answer to a raised hand = %+v, want %+v", m, both)
	}
	for _, u := range []string{"carol", "dave", "alice", "erin"} {
		want("bob is in the room", u, none)
	}

	for scope, m := range map[string]voiceMarks{
		"read:voice":                        {},
		"read:voice read:blocks":            {blocks: "true", blocked: c.ids["carol"]},
		"read:voice write:blocks":           {blocks: "true", blocked: c.ids["carol"]},
		"read:voice read:mutes":             {mutes: "true"},
		"read:voice write:mutes":            {mutes: "true"},
		"read:voice read:blocks read:mutes": both,
		"read":                              both,
		"read:voice read:follows":           {},
	} {
		want("with the scope "+scope, c.appToken("bob", scope), m)
	}

	clock.Advance(20 * time.Second)
	want("the mute expired", "bob", voiceMarks{blocks: "true", mutes: "false", blocked: c.ids["carol"]})
	c.must(http.StatusOK, "bob", http.MethodDelete, "/accounts/"+c.ids["carol"]+"/block", nil, nil)
	want("bob no longer blocks", "bob", none)
}

// TestVoiceStreamMarks checks on the room streams that a block, a mute, and their ends, the expiry of
// a mute included, bring the user a state with the new marks and the other side no event; and that
// the marks keep to the scopes of the token (ADR-0100 §18).
func TestVoiceStreamMarks(t *testing.T) {
	t.Parallel()
	c := newStatusesClientWith(t, voiceEnvVars, platform.AppOptions{}, "alice", "bob", "carol")
	var opened clientapi.VoiceRoomJoin
	c.must(http.StatusCreated, "alice", http.MethodPost, "/voice/rooms", map[string]any{"name": "Talk"}, &opened)
	room := opened.Room.Id
	path := "/voice/rooms/" + room
	sessions := map[string]string{}
	for _, u := range []string{"bob", "carol"} {
		var j clientapi.VoiceRoomJoin
		c.must(http.StatusOK, u, http.MethodPost, path+"/participation", nil, &j)
		sessions[u] = j.Session
	}
	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)
	open := func(token, user string) *voiceStream {
		return openVoiceStream(t, c.app, srv, c.spec, c.tokens[token], room, sessions[user])
	}
	bob, carol := open("bob", "bob"), open("carol", "carol")
	none := voiceMarks{blocks: "false", mutes: "false"}
	for name, s := range map[string]*voiceStream{"bob": bob, "carol": carol} {
		var state clientapi.VoiceRoom
		s.next("state", "VoiceRoom", &state)
		if m := voiceMarksOf(state); m != none {
			t.Errorf("the first state of %s = %+v, want %+v", name, m, none)
		}
	}
	becomes := func(what string, want voiceMarks) {
		t.Helper()
		if _, err := c.app.Runner.Drain(t.Context()); err != nil {
			t.Fatalf("Drain: %v", err)
		}
		bob.untilState(what, nil, func(s clientapi.VoiceRoom) bool { return voiceMarksOf(s) == want })
	}
	carolsPath := "/accounts/" + c.ids["carol"]

	c.must(http.StatusOK, "bob", http.MethodPost, carolsPath+"/block", nil, nil)
	becomes("bob blocks carol", voiceMarks{blocks: "true", mutes: "false", blocked: c.ids["carol"]})
	c.must(http.StatusOK, "bob", http.MethodDelete, carolsPath+"/block", nil, nil)
	becomes("bob unblocks carol", none)
	c.must(http.StatusOK, "bob", http.MethodPost, carolsPath+"/mute", nil, nil)
	muting := voiceMarks{blocks: "false", mutes: "true"}
	becomes("bob mutes carol", muting)
	c.must(http.StatusOK, "bob", http.MethodDelete, carolsPath+"/mute", nil, nil)
	becomes("bob unmutes carol", none)
	if _, err := c.app.Graph.Mute(t.Context(), c.ids["bob"], c.ids["carol"], appgraph.MuteInput{Duration: 3 * time.Second}); err != nil {
		t.Fatal(err)
	}
	becomes("bob mutes carol for a while", muting)
	if !testkit.Eventually(t, 15*time.Second, func() bool {
		n, err := c.app.Graph.DeleteExpiredMutes(t.Context())
		return err == nil && n == 1
	}) {
		t.Fatal("the mute did not expire")
	}
	becomes("the mute expired", none)

	// Up to the microphone of alice, carol's stream has nothing of all this.
	c.must(http.StatusNoContent, "alice", http.MethodPost, path+"/mic", map[string]any{"session": opened.Session, "on": false}, nil)
	for {
		ev := carol.event("the microphone of alice")
		if ev.name == "mic" {
			break
		}
		t.Errorf("carol's stream has an event of what bob did: %s %s", ev.name, ev.data)
	}

	c.must(http.StatusOK, "bob", http.MethodPost, carolsPath+"/block", nil, nil)
	c.must(http.StatusOK, "bob", http.MethodPost, carolsPath+"/mute", nil, nil)
	for scope, want := range map[string]voiceMarks{
		"read:voice":             {},
		"read:voice read:blocks": {blocks: "true", blocked: c.ids["carol"]},
		"read:voice read:mutes":  {mutes: "true"},
	} {
		var state clientapi.VoiceRoom
		open(c.appToken("bob", scope), "bob").next("state", "VoiceRoom", &state)
		if m := voiceMarksOf(state); m != want {
			t.Errorf("the state of a stream with the scope %s = %+v, want %+v", scope, m, want)
		}
	}
}

// TestVoiceReactionsAcrossANewBlock checks that a block between two participants hides the reactions
// of each from the other as soon as it is there, also right after their streams sent a state, and
// that neither side misses the reactions of the others (ADR-0100 §10).
func TestVoiceReactionsAcrossANewBlock(t *testing.T) {
	t.Parallel()
	c := newStatusesClientWith(t, voiceEnvVars, platform.AppOptions{}, "alice", "bob", "carol")
	room := c.openRoom("alice", map[string]any{"name": "Talk"})
	path := "/voice/rooms/" + room
	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)
	streams := map[string]*voiceStream{}
	for _, u := range []string{"bob", "carol"} {
		var j clientapi.VoiceRoomJoin
		c.must(http.StatusOK, u, http.MethodPost, path+"/participation", nil, &j)
		streams[u] = openVoiceStream(t, c.app, srv, c.spec, c.tokens[u], room, j.Session)
		var state clientapi.VoiceRoom
		streams[u].next("state", "VoiceRoom", &state)
	}
	c.must(http.StatusOK, "bob", http.MethodPost, "/accounts/"+c.ids["carol"]+"/block", nil, nil)
	if _, err := c.app.Runner.Drain(t.Context()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	for _, u := range []string{"carol", "bob", "alice"} {
		c.must(http.StatusNoContent, u, http.MethodPost, path+"/reactions", map[string]any{"emoji": "👏"}, nil)
	}
	// Each stream has the reaction of alice, sent last, and not that of the other side before it.
	for to, from := range map[string]string{"bob": "carol", "carol": "bob"} {
		for last := false; !last; {
			var r clientapi.VoiceStreamReaction
			streams[to].next("reaction", "VoiceStreamReaction", &r)
			if r.Participant == c.ids[from] {
				t.Errorf("the reaction of %s reached %s across the block", from, to)
			}
			last = r.Participant == c.ids["alice"]
		}
	}
}

// event returns the next event of s, whatever its name.
func (s *voiceStream) event(what string) sseEvent {
	s.t.Helper()
	select {
	case ev, ok := <-s.events:
		if !ok {
			s.t.Fatalf("the stream ended before %s", what)
		}
		return ev
	case <-time.After(10 * time.Second):
		s.t.Fatalf("no event within 10 seconds: %s", what)
		return sseEvent{}
	}
}

// TestVoiceStreamTellsNoBlock checks that the streams of those whom a block takes out of a room, with
// the host on either side and with the new host, say only that they can no longer be in it
// (ADR-0100 §18).
func TestVoiceStreamTellsNoBlock(t *testing.T) {
	t.Parallel()
	c := newStatusesClientWith(t, voiceEnvVars, platform.AppOptions{}, "alice", "bob", "carol", "dave", "erin")
	room := c.openRoom("alice", map[string]any{"name": "Talk"})
	path := "/voice/rooms/" + room
	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)
	streams := map[string]*voiceStream{}
	for _, u := range []string{"bob", "carol", "dave", "erin"} {
		var j clientapi.VoiceRoomJoin
		c.must(http.StatusOK, u, http.MethodPost, path+"/participation", nil, &j)
		streams[u] = openVoiceStream(t, c.app, srv, c.spec, c.tokens[u], room, j.Session)
	}
	out := func(what, user string) {
		t.Helper()
		if _, err := c.app.Runner.Drain(t.Context()); err != nil {
			t.Fatalf("Drain: %v", err)
		}
		var end clientapi.VoiceStreamEnd
		streams[user].next("removed", "VoiceStreamEnd", &end)
		if end.Reason != "unavailable" {
			t.Errorf("%s: removed = %q, want unavailable", what, end.Reason)
		}
	}
	c.must(http.StatusOK, "alice", http.MethodPost, "/accounts/"+c.ids["bob"]+"/block", nil, nil)
	out("blocked by the host", "bob")
	c.must(http.StatusOK, "carol", http.MethodPost, "/accounts/"+c.ids["alice"]+"/block", nil, nil)
	out("blocking the host", "carol")
	c.must(http.StatusOK, "erin", http.MethodPost, "/accounts/"+c.ids["dave"]+"/block", nil, nil)
	var after clientapi.VoiceRoom
	c.must(http.StatusOK, "alice", http.MethodPost, path+"/host", map[string]any{"account_id": c.ids["dave"]}, &after)
	if after.Host.Id != c.ids["dave"] || after.ParticipantsCount != 2 || roleOf(after, c.ids["erin"]) != "" {
		t.Errorf("the room handed over = host %s with %d participants, want dave with alice and dave", after.Host.Id, after.ParticipantsCount)
	}
	out("blocking the new host", "erin")
}

// TestVoiceRoomsOfAMutedHostThroughAPI checks that GET /voice/rooms, also by hashtag and page by
// page, leaves out the rooms of a host whom the user mutes, but for the one the user is in or is
// invited to, until the mute expires, while the room, the profile of the host, and a post with its
// link show it (ADR-0100 §17, §18).
func TestVoiceRoomsOfAMutedHostThroughAPI(t *testing.T) {
	t.Parallel()
	clock := testkit.NewClock(time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC))
	c := newStatusesClientWith(t, voiceEnvVars, platform.AppOptions{Clock: clock}, "alice", "bob", "carol", "dave", "sam")
	rooms := map[string]string{}
	for _, host := range []string{"alice", "bob", "carol", "dave"} {
		rooms[host] = c.openRoom(host, map[string]any{"name": host, "hashtags": []string{"go"}})
	}
	want := func(what string, hosts ...string) {
		t.Helper()
		slices.Sort(hosts)
		for _, query := range []string{"?limit=40", "?limit=1", "?limit=2", "?tag=go&limit=1", "?tag=GO&limit=40"} {
			var got []string
			for cursor := ""; ; {
				var page clientapi.VoiceRoomPage
				c.must(http.StatusOK, "sam", http.MethodGet, "/voice/rooms"+query+cursor, nil, &page)
				for _, r := range page.Items {
					got = append(got, r.Name)
				}
				if page.NextCursor == nil {
					break
				}
				if len(page.Items) == 0 || len(got) > len(rooms) {
					t.Fatalf("%s: GET /voice/rooms%s does not end: %v", what, query, got)
				}
				cursor = "&cursor=" + *page.NextCursor
			}
			slices.Sort(got)
			if !slices.Equal(got, hosts) {
				t.Errorf("%s: GET /voice/rooms%s = the rooms of %v, want %v", what, query, got, hosts)
			}
		}
	}
	want("before", "alice", "bob", "carol", "dave")
	for host, d := range map[string]time.Duration{"alice": 20 * time.Second, "bob": 0, "carol": 0} {
		if _, err := c.app.Graph.Mute(t.Context(), c.ids["sam"], c.ids[host], appgraph.MuteInput{Duration: d}); err != nil {
			t.Fatal(err)
		}
	}
	want("muted", "dave")
	bobs, carols := "/voice/rooms/"+rooms["bob"], "/voice/rooms/"+rooms["carol"]
	c.must(http.StatusCreated, "bob", http.MethodPost, bobs+"/invitations", map[string]any{"account_id": c.ids["sam"]}, nil)
	want("invited to one", "bob", "dave")
	c.must(http.StatusNoContent, "bob", http.MethodDelete, bobs+"/invitations/"+c.ids["sam"], nil, nil)
	want("the invitation revoked", "dave")
	c.must(http.StatusOK, "sam", http.MethodPost, carols+"/participation", nil, nil)
	want("in one", "carol", "dave")

	c.must(http.StatusOK, "sam", http.MethodGet, "/voice/rooms/"+rooms["alice"], nil, nil)
	var profile clientapi.Account
	c.must(http.StatusOK, "sam", http.MethodGet, "/accounts/"+c.ids["alice"], nil, &profile)
	if profile.VoiceRoom == nil || profile.VoiceRoom.Id != rooms["alice"] {
		t.Errorf("the room on the profile of a muted host = %+v, want %s", profile.VoiceRoom, rooms["alice"])
	}
	for _, author := range []string{"dave", "alice"} {
		post := c.post(author, map[string]any{"text": "https://example.test/voice/" + rooms["alice"], "visibility": "public"})
		var read clientapi.Status
		c.must(http.StatusOK, "sam", http.MethodGet, "/statuses/"+post.Id, nil, &read)
		if read.VoiceRoom == nil || read.VoiceRoom.Id != rooms["alice"] || read.VoiceRoom.State != "open" {
			t.Errorf("the card of the room of a muted host in a post of %s = %+v, want it open", author, read.VoiceRoom)
		}
	}

	clock.Advance(20 * time.Second)
	want("one mute expired", "alice", "carol", "dave")
	c.must(http.StatusOK, "sam", http.MethodDelete, "/accounts/"+c.ids["bob"]+"/mute", nil, nil)
	want("one mute lifted", "alice", "bob", "carol", "dave")
}
