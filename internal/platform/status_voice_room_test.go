// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestStatusVoiceRoomThroughAPI reads the statuses that link to voice chat rooms through the
// client API (ADR-0100 §17): the start post of an open room carries the room as a local user who
// sees it reads it (its host, three of its speakers other than the host, and its headcount), and
// so do a status that shares the room's link mid-text and a status that quotes one; signed out, a
// token without read:voice, a reader who does not see the room, a link to another server's room
// path, and a link to a page that is no room carry none; an ended room carries its name and its
// state alone; and a page of statuses linking to two rooms carries each its own.
func TestStatusVoiceRoomThroughAPI(t *testing.T) {
	t.Parallel()
	c := newStatusesClientWith(t, map[string]string{"MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org"},
		platform.AppOptions{}, "alice", "bob", "carol", "dave", "erin", "frank", "gina")
	read := func(user, id string) clientapi.Status {
		t.Helper()
		var s clientapi.Status
		if res := c.do(user, http.MethodGet, "/statuses/"+id, nil, &s); res.StatusCode != http.StatusOK {
			t.Fatalf("GET /statuses/%s as %q = %d", id, user, res.StatusCode)
		}
		return s
	}
	// open opens a room of host with a start post and returns the room and the start post.
	open := func(host string, settings map[string]any) (string, clientapi.Status) {
		t.Helper()
		settings["post"] = map[string]any{"text": "Come and talk"}
		var join clientapi.VoiceRoomJoin
		if res := c.do(host, http.MethodPost, "/voice/rooms", settings, &join); res.StatusCode != http.StatusCreated {
			t.Fatalf("open a room as %s = %d", host, res.StatusCode)
		}
		var page clientapi.AccountStatusPage
		if res := c.do(host, http.MethodGet, "/accounts/"+c.ids[host]+"/statuses", nil, &page); res.StatusCode != http.StatusOK || len(page.Items) == 0 {
			t.Fatalf("the start post of %s: %d, %d statuses", host, res.StatusCode, len(page.Items))
		}
		return join.Room.Id, page.Items[0]
	}
	accountIDs := func(as *[]clientapi.Account) []string {
		if as == nil {
			return nil
		}
		out := make([]string, len(*as))
		for i, a := range *as {
			out[i] = a.Id
		}
		return out
	}

	room, start := open("alice", map[string]any{"name": "Talk", "speakers": "everyone"})
	path := "/voice/rooms/" + room
	for _, u := range []string{"bob", "carol", "dave", "erin"} {
		if res := c.do(u, http.MethodPost, path+"/participation", nil, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("join as %s = %d", u, res.StatusCode)
		}
		if res := c.do(u, http.MethodPost, path+"/speaker", nil, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("speak as %s = %d", u, res.StatusCode)
		}
	}

	// A local reader who sees the room, outside it, and the host.
	for _, reader := range []string{"gina", "alice"} {
		v := read(reader, start.Id).VoiceRoom
		if v == nil {
			t.Fatalf("voice_room of the start post as %s = nil", reader)
		}
		if v.Id != room || v.State != "open" || v.Name != "Talk" || v.Host == nil || v.Host.Id != c.ids["alice"] ||
			v.ParticipantsCount == nil || *v.ParticipantsCount != 5 {
			t.Errorf("voice_room as %s = %+v", reader, v)
		}
		speakers := accountIDs(v.Speakers)
		if len(speakers) != 3 {
			t.Errorf("speakers as %s = %v, want 3 of bob, carol, dave, erin", reader, speakers)
		}
		for _, id := range speakers {
			if id == c.ids["alice"] {
				t.Errorf("speakers as %s hold the host", reader)
			}
		}
	}

	// A token without read:voice reads no room.
	statusesOnly := c.appToken("gina", "read:statuses")
	if v := read(statusesOnly, start.Id).VoiceRoom; v != nil {
		t.Errorf("voice_room without read:voice = %+v", v)
	}

	// A status that shares the link mid-text carries the room; links to another server's room
	// path and to a page of this server that is no room carry none.
	shared := c.post("gina", map[string]any{"text": "Join us at https://EXAMPLE.test:443/voice/" + room + "?from=feed now", "visibility": "public"})
	if v := read("gina", shared.Id).VoiceRoom; v == nil || v.Id != room {
		t.Errorf("voice_room of a shared link = %+v", v)
	}
	// Signed out, the public status that shares the link reads no room (the start post is for the
	// local users alone).
	if v := read("", shared.Id).VoiceRoom; v != nil {
		t.Errorf("voice_room signed out = %+v", v)
	}
	elsewhere := c.post("gina", map[string]any{"text": "https://other.example/voice/" + room, "visibility": "public"})
	if v := read("gina", elsewhere.Id).VoiceRoom; v != nil {
		t.Errorf("voice_room of another server's link = %+v", v)
	}
	profile := c.post("gina", map[string]any{"text": "https://example.test/@alice", "visibility": "public"})
	if v := read("gina", profile.Id).VoiceRoom; v != nil {
		t.Errorf("voice_room of a profile link = %+v", v)
	}

	// A quote of the start post carries the room on the quoted status.
	quoting := c.post("gina", map[string]any{"text": "Look", "visibility": "public", "quoted_status_id": start.Id})
	if q := read("gina", quoting.Id).Quote; q == nil || q.QuotedStatus == nil || q.QuotedStatus.VoiceRoom == nil ||
		q.QuotedStatus.VoiceRoom.Id != room {
		t.Errorf("quote of the start post = %+v", q)
	}

	// A room for the host's followers: a public status sharing its link carries it for a follower
	// and not for anyone else, whose status keeps the link in its text.
	if res := c.do("gina", http.MethodPost, "/accounts/"+c.ids["frank"]+"/follow", nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("gina follows frank = %d", res.StatusCode)
	}
	closed, _ := open("frank", map[string]any{"name": "Followers", "visibility": "followers"})
	both := c.post("gina", map[string]any{"text": "https://example.test/voice/" + closed, "visibility": "public"})
	if v := read("gina", both.Id).VoiceRoom; v == nil || v.Id != closed {
		t.Errorf("voice_room of the followers' room as a follower = %+v", v)
	}
	if s := read("carol", both.Id); s.VoiceRoom != nil {
		t.Errorf("voice_room of the followers' room as a non-follower = %+v", s.VoiceRoom)
	}

	// A page of statuses linking to the two rooms carries each its own.
	var page clientapi.AccountStatusPage
	if res := c.do("gina", http.MethodGet, "/accounts/"+c.ids["gina"]+"/statuses", nil, &page); res.StatusCode != http.StatusOK {
		t.Fatalf("GET gina's statuses = %d", res.StatusCode)
	}
	want := map[string]string{shared.Id: room, both.Id: closed, elsewhere.Id: "", profile.Id: ""}
	for _, s := range page.Items {
		w, ok := want[s.Id]
		if !ok {
			continue
		}
		got := ""
		if s.VoiceRoom != nil {
			got = s.VoiceRoom.Id
		}
		if got != w {
			t.Errorf("voice_room of %s in the page = %q, want %q", s.Id, got, w)
		}
		delete(want, s.Id)
	}
	if len(want) != 0 {
		t.Errorf("statuses missing from the page: %v", want)
	}

	// An ended room carries its name and its state alone.
	if res := c.do("alice", http.MethodDelete, path, nil, nil); res.StatusCode/100 != 2 {
		t.Fatalf("end the room = %d", res.StatusCode)
	}
	v := read("gina", start.Id).VoiceRoom
	if v == nil || v.Id != room || v.State != "ended" || v.Name != "Talk" || v.Host != nil || v.Speakers != nil ||
		v.ParticipantsCount != nil {
		t.Errorf("voice_room of an ended room = %+v", v)
	}
}

// TestStatusVoiceRoomQueries checks that a page reads the rooms its statuses link to together
// (ADR-0100 §17): a page of statuses linking to six rooms makes as many database round trips as
// one linking to two.
func TestStatusVoiceRoomQueries(t *testing.T) {
	t.Parallel()
	count := func(rooms int) int {
		t.Helper()
		tracer := testkit.NewTracer()
		users := []string{"reader"}
		for i := range rooms {
			users = append(users, fmt.Sprintf("host%d", i))
		}
		c := newStatusesClientWith(t, map[string]string{"MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org"},
			platform.AppOptions{Tracer: tracer}, users...)
		for _, host := range users[1:] {
			var join clientapi.VoiceRoomJoin
			if res := c.do(host, http.MethodPost, "/voice/rooms", map[string]any{"name": "Talk"}, &join); res.StatusCode != http.StatusCreated {
				t.Fatalf("open a room as %s = %d", host, res.StatusCode)
			}
			c.post("reader", map[string]any{"text": "https://example.test/voice/" + join.Room.Id, "visibility": "public"})
		}
		queries := func() int {
			n := 0
			for _, sp := range tracer.Spans() {
				if _, ok := counted(sp); ok {
					n++
				}
			}
			return n
		}
		before := queries()
		var page clientapi.AccountStatusPage
		if res := c.do("reader", http.MethodGet, "/accounts/"+c.ids["reader"]+"/statuses", nil, &page); res.StatusCode != http.StatusOK {
			t.Fatalf("GET statuses = %d", res.StatusCode)
		}
		n := queries() - before
		if len(page.Items) != rooms {
			t.Fatalf("the page has %d statuses, want %d", len(page.Items), rooms)
		}
		for _, s := range page.Items {
			if s.VoiceRoom == nil {
				t.Fatalf("a status of the page with %d rooms carries no room", rooms)
			}
		}
		return n
	}
	small, large := count(2), count(6)
	t.Logf("%d queries for 2 rooms, %d for 6", small, large)
	if large > small {
		t.Errorf("%d queries for 6 rooms, more than the %d for 2", large, small)
	}
}

// TestSignalCarriesTheVoiceRoomToEveryStream checks that a change of a status that links to a room
// carries the room on the stream of each reader, not only on that of the one whose stream reads the
// status first: each reads such a status as its own token allows.
func TestSignalCarriesTheVoiceRoomToEveryStream(t *testing.T) {
	t.Parallel()
	c := newStatusesClientWith(t, map[string]string{"MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org"},
		platform.AppOptions{}, "alice", "bob", "carol", "dave")
	var join clientapi.VoiceRoomJoin
	if res := c.do("alice", http.MethodPost, "/voice/rooms", map[string]any{
		"name": "Talk", "speakers": "everyone", "post": map[string]any{"text": "Come and talk"},
	}, &join); res.StatusCode != http.StatusCreated {
		t.Fatalf("open a room = %d", res.StatusCode)
	}
	var page clientapi.AccountStatusPage
	if res := c.do("alice", http.MethodGet, "/accounts/"+c.ids["alice"]+"/statuses", nil, &page); res.StatusCode != http.StatusOK || len(page.Items) == 0 {
		t.Fatalf("the start post: %d, %d statuses", res.StatusCode, len(page.Items))
	}
	start := page.Items[0].Id

	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	e := &timelineAPI{app: c.app, h: c.h, spec: c.spec}
	streams := map[string]<-chan sseEvent{}
	for _, name := range []string{"bob", "carol", "dave"} {
		streams[name] = openTimelineStream(ctx, t, e, srv, timelineUser{accountID: c.ids[name], token: c.tokens[name]}, "/streaming")
	}
	if !testkit.Eventually(t, 5*time.Second, func() bool { return c.app.Streams.Len() >= len(streams) }) {
		t.Fatal("the streams did not subscribe")
	}
	c.app.Streams.Publish(stream.Event{
		Kind: stream.KindStatusChanged, EntryID: start, AuthorAccountID: c.ids["alice"], Visibility: string(page.Items[0].Visibility),
	})
	for name, events := range streams {
		_, got := statusUpdates(t, e, name, events, start)
		if v := got[start].VoiceRoom; v == nil || v.Id != join.Room.Id {
			t.Errorf("voice_room on the stream of %s = %+v, want %s", name, v, join.Room.Id)
		}
	}
}
