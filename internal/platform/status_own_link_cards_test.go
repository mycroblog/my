// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// createEvent creates an event of user, with the fields of extra.
func (c *ownLinkClient) createEvent(user string, extra map[string]any) clientapi.Event {
	c.t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	body := map[string]any{
		"title": "Board game night", "time_zone": "Asia/Tokyo",
		"starts_at": now.Add(3 * time.Hour).Format(time.RFC3339), "ends_at": now.Add(5 * time.Hour).Format(time.RFC3339),
	}
	for k, v := range extra {
		body[k] = v
	}
	var ev clientapi.Event
	if res := c.do(user, http.MethodPost, "/events", body, &ev); res.StatusCode != http.StatusCreated {
		c.t.Fatalf("POST /events as %s = %d", user, res.StatusCode)
	}
	return ev
}

func eventPage(id string) string { return ownLinks + "/events/" + id }

// TestStatusEventCard checks the card of a linked event (ADR-0062 §21, ADR-0161 §9): what the event
// says to the users who see it, without its place, and nothing to a visitor or to anyone else;
// canceled at the next read; without the profile of an organizer who is no longer available.
func TestStatusEventCard(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob", "follower", "blocked", "blocker", "muter")
	c.follow("follower", "alice")
	c.block("alice", "blocked")
	c.block("blocker", "alice")
	c.mute("muter", "alice")
	ev := c.createEvent("alice", map[string]any{
		"place_disclosure": "viewers",
		"places": []map[string]any{
			{"kind": "physical", "name": "Hidden Cafe", "address": "1-2-3 Secret Street"},
			{"kind": "url", "name": "Hidden Stream", "url": "https://meet.example/hidden"},
		},
	})
	post := c.say("bob", "come to "+eventPage(ev.Id)+" tonight")
	card := "event:" + ev.Id
	c.check("a public event", post, map[string]string{
		"": "", "alice": card, "bob": card, "follower": card, "blocked": "", "blocker": "", "muter": card,
	})
	got := c.read("bob", post).Event
	if got == nil || got.Title != "Board game night" || !got.StartsAt.Equal(ev.StartsAt) || !got.EndsAt.Equal(ev.EndsAt) ||
		got.TimeZone != "Asia/Tokyo" || got.State != clientapi.EventStateScheduled || got.Organizer.Id != c.ids["alice"] || got.Organizer.Username != "alice" {
		t.Errorf("event = %+v", got)
	}
	for _, reader := range []string{"alice", "bob"} {
		body := strings.ToLower(c.raw(reader, post))
		for _, secret := range []string{"hidden", "secret street", `"places"`} {
			if strings.Contains(body, secret) {
				t.Errorf("the answer for %s holds %q of the place", reader, secret)
			}
		}
	}

	followers := c.createEvent("alice", map[string]any{"visibility": "followers", "title": "Private party"})
	closed := c.say("bob", eventPage(followers.Id))
	c.check("an event for followers", closed, map[string]string{"": "", "alice": "event:" + followers.Id, "follower": "event:" + followers.Id, "bob": "", "muter": ""})
	if strings.Contains(c.raw("bob", closed), "Private party") {
		t.Error("the answer for bob holds the title of an event he does not see")
	}

	if res := c.do("alice", http.MethodPost, "/events/"+ev.Id+"/cancel", map[string]any{}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("cancel = %d", res.StatusCode)
	}
	if got := c.read("bob", post).Event; got == nil || got.State != clientapi.EventStateCanceled {
		t.Errorf("the canceled event = %+v", got)
	}

	c.suspend("alice")
	got = c.read("bob", post).Event
	if got == nil || got.Organizer.Id != c.ids["alice"] || got.Organizer.Unavailable == nil || !*got.Organizer.Unavailable || got.Organizer.Username != "" {
		t.Errorf("the event of a suspended organizer = %+v", got)
	}
}

// TestStatusOwnLinkOrder checks that the first link to a page of this server that has a card decides,
// whether or not the reader sees what it names, and that a status carries one card at most.
func TestStatusOwnLinkOrder(t *testing.T) {
	t.Parallel()
	c := &ownLinkClient{newStatusesClientWith(t, map[string]string{"MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org"},
		platform.AppOptions{}, "alice", "bob", "carol")}
	var join clientapi.VoiceRoomJoin
	if res := c.do("alice", http.MethodPost, "/voice/rooms", map[string]any{"name": "Talk"}, &join); res.StatusCode != http.StatusCreated {
		t.Fatalf("open a room = %d", res.StatusCode)
	}
	open, invited := c.createEvent("alice", nil), c.createEvent("alice", map[string]any{"visibility": "invited"})
	target := c.say("alice", "hello")
	hidden := c.post("alice", map[string]any{"text": "for followers", "visibility": "private"}).Id
	pages := map[string]string{
		"room": ownLinks + "/voice/" + join.Room.Id, "event": eventPage(open.Id), "status": statusPage("alice", target), "account": ownLinks + "/@alice",
	}
	cards := map[string]string{"room": "room:" + join.Room.Id, "event": "event:" + open.Id, "status": "status:" + target, "account": "account:" + c.ids["alice"]}
	for first, page := range pages {
		for second, other := range pages {
			if first == second {
				continue
			}
			post := c.say("bob", "https://other.example/x "+page+" and "+other)
			c.check(first+" before "+second, post, map[string]string{"carol": cards[first]})
		}
	}
	for what, page := range map[string]string{
		"an event the reader does not see": eventPage(invited.Id),
		"a post the reader does not see":   statusPage("alice", hidden),
		"an event that is missing":         eventPage(eventBoardMissingID),
		"a post that is missing":           statusPage("alice", eventBoardMissingID),
		"a profile that is missing":        ownLinks + "/@nobody",
	} {
		c.check(what+" first", c.say("bob", page+" "+pages["account"]), map[string]string{"carol": "", "": ""})
	}
	// A visitor does not see an event: it decides all the same.
	c.check("an event before a profile", c.say("bob", pages["event"]+" "+pages["account"]), map[string]string{"": "", "carol": cards["event"]})
}

// TestStatusOwnLinkForms checks which links name a page of this server that has a card.
func TestStatusOwnLinkForms(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob", "carol")
	target := c.say("alice", "hello")
	alice, bob := "account:"+c.ids["alice"], "account:"+c.ids["bob"]
	for link, want := range map[string]string{
		ownLinks + "/@alice":                               alice,
		"https://EXAMPLE.test:443/@alice?from=feed#top":    alice,
		statusPage("alice", target) + "?from=feed":         "status:" + target,
		"https://other.example/@alice":                     "",
		"https://other.example/@alice/status/" + target:    "",
		"https://other.example/events/" + target:           "",
		"https://example.test.other.example/@alice":        "",
		"https://other.example/?u=https://example.test/@a": "",
	} {
		c.check(link, c.say("carol", "see "+link), map[string]string{"carol": want, "": want})
	}
	// What is no such link is passed over: the next one decides.
	for _, link := range []string{
		ownLinks + "/@alice/followers", ownLinks + "/@alice.atom", ownLinks + "/ap/accounts/" + c.ids["alice"], ownLinks + "/ap/statuses/" + target,
		ownLinks + "/tags/cats", ownLinks + "/", "@alice", "#cats",
	} {
		c.check(link, c.say("carol", "see "+link), map[string]string{"carol": "", "": ""})
		c.check(link+" before a profile", c.say("carol", "see "+link+" "+ownLinks+"/@bob"), map[string]string{"carol": bob, "": bob})
	}
}

// TestStatusLinkedAccountCard checks the card of a linked profile (ADR-0062 §21): a local account and
// one of another server, for users and visitors; none for a reader who mutes it or is separated from
// it by a block; and none for a mention, in a local text or in the HTML of another server.
func TestStatusLinkedAccountCard(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob", "blocked", "blocker", "muter")
	c.block("alice", "blocked")
	c.block("blocker", "alice")
	c.mute("muter", "alice")
	card := "account:" + c.ids["alice"]
	want := map[string]string{"": card, "alice": card, "bob": card, "blocked": "", "blocker": "", "muter": ""}
	post := c.say("bob", "follow "+ownLinks+"/@alice")
	c.check("a local profile", post, want)
	if a := c.read("bob", post).LinkedAccount; a == nil || a.Username != "alice" || a.Acct != "alice" {
		t.Errorf("linked_account = %+v", a)
	}

	rin := c.remote("rin", "remote.example")
	remote := "account:" + c.ids[rin]
	c.check("a remote profile", c.say("bob", ownLinks+"/@"+rin), map[string]string{"": remote, "bob": remote})

	c.check("a mention", c.say("bob", "hello @alice"), map[string]string{"": "", "bob": ""})
	c.check("a remote mention", c.receive(rin, "mention",
		`<p><span class="h-card"><a href="https://example.test/@alice" class="u-url mention">@<span>alice</span></a></span> hello</p>`),
		map[string]string{"": "", "bob": ""})
	c.check("a link in a remote post", c.receive(rin, "link", `<p>see <a href="https://example.test/@alice">my friend</a></p>`), want)
}

// TestStatusOwnLinkNeedsNoAttachments checks that a status with media, a poll, or a quote has no card
// of an event, a post, or a profile.
func TestStatusOwnLinkNeedsNoAttachments(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob")
	target := c.say("alice", "hello")
	for what, page := range map[string]string{
		"event": eventPage(c.createEvent("alice", nil).Id), "status": statusPage("alice", target), "account": ownLinks + "/@alice",
	} {
		for part, extra := range map[string]map[string]any{
			"media": {"media": []map[string]any{{"id": c.image("bob", 64, 48)}}},
			"poll":  {"poll": map[string]any{"options": []string{"yes", "no"}, "expires_in": 3600}},
			"quote": {"quoted_status_id": target},
		} {
			body := map[string]any{"text": page, "visibility": "public"}
			for k, v := range extra {
				body[k] = v
			}
			c.check(what+" with "+part, c.post("bob", body).Id, map[string]string{"bob": "", "": ""})
		}
	}
}

// TestStatusOwnLinkScopes checks that a token gets the cards that its scopes allow: an event with
// read:events, a post with read:statuses, a profile with read:accounts.
func TestStatusOwnLinkScopes(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob")
	target, ev := c.say("alice", "hello"), c.createEvent("alice", nil)
	event, status, profile := c.say("alice", eventPage(ev.Id)), c.say("alice", statusPage("alice", target)), c.say("alice", ownLinks+"/@alice")
	for scope, sees := range map[string][3]bool{
		"read:statuses":                           {false, true, false},
		"read:statuses read:events":               {true, true, false},
		"read:statuses read:accounts":             {false, true, true},
		"read:statuses read:events read:accounts": {true, true, true},
		"read": {true, true, true},
	} {
		token := c.appToken("bob", scope)
		for i, tc := range []struct{ id, card string }{{event, "event:" + ev.Id}, {status, "status:" + target}, {profile, "account:" + c.ids["alice"]}} {
			want := ""
			if sees[i] {
				want = tc.card
			}
			c.check("scope "+scope, tc.id, map[string]string{token: want})
		}
	}
}

// TestStatusOwnLinkOfQuotesAndBoosts checks that a quoted status and a boosted one carry their cards,
// and the boost itself none.
func TestStatusOwnLinkOfQuotesAndBoosts(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob", "carol")
	ev, target := c.createEvent("alice", nil), c.say("alice", "hello")
	for page, card := range map[string]string{
		eventPage(ev.Id): "event:" + ev.Id, statusPage("alice", target): "status:" + target, ownLinks + "/@alice": "account:" + c.ids["alice"],
	} {
		post := c.say("bob", page)
		quoting := c.read("carol", c.post("carol", map[string]any{"text": "look", "visibility": "public", "quoted_status_id": post}).Id)
		if q := quoting.Quote; q == nil || q.QuotedStatus == nil || ownCards(*q.QuotedStatus) != card || ownCards(quoting) != "" {
			t.Errorf("the quote of a status with %s = %+v, the quoting status has %q", card, q, ownCards(quoting))
		}
		boost, err := c.app.Interactions.Boost(t.Context(), c.ids["carol"], post)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, st := range c.statusPage("carol", "/accounts/"+c.ids["carol"]+"/statuses").Items {
			if st.Id != boost.ID {
				continue
			}
			found = true
			if st.Boost == nil || ownCards(*st.Boost) != card || ownCards(st) != "" {
				t.Errorf("the boost of a status with %s carries %q itself, boost %+v", card, ownCards(st), st.Boost)
			}
		}
		if !found {
			t.Fatalf("the boost of the status with %s is not listed", card)
		}
	}
}

// TestStatusOwnLinkOnAPort checks the links of a server whose Origin is plain HTTP on a port, as in
// development: the port is part of its host. An Origin on another host than Host is
// TestFirstPageLinkOnTheOrigin's, in internal/interface/clientapi.
func TestStatusOwnLinkOnAPort(t *testing.T) {
	t.Parallel()
	c := &ownLinkClient{newStatusesClientWith(t, map[string]string{"MY_HOST": "localhost:5173"}, platform.AppOptions{}, "alice")}
	if got := c.app.Config.ServerOrigin(); got != webOrigin {
		t.Fatalf("ServerOrigin = %s, want %s", got, webOrigin)
	}
	target, ev := c.say("alice", "hello"), c.createEvent("alice", nil)
	for path, card := range map[string]string{
		"/@alice": "account:" + c.ids["alice"], "/@alice/status/" + target: "status:" + target, "/events/" + ev.Id: "event:" + ev.Id,
	} {
		for origin, want := range map[string]string{webOrigin: card, "https://localhost:5173": card, "https://localhost": "", "http://localhost:9999": "", "https://other.example": ""} {
			c.check(origin+path, c.say("alice", origin+path), map[string]string{"alice": want})
		}
	}
}

// TestStatusOwnLinksOnTheStreams checks that a change of a status that links to a page of this server
// reaches each stream with the card that its reader sees, whoever's stream reads the status first.
func TestStatusOwnLinksOnTheStreams(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob", "carol", "follower", "blocked", "muter")
	c.follow("follower", "alice")
	c.block("alice", "blocked")
	c.mute("muter", "alice")
	ev := c.createEvent("alice", map[string]any{"visibility": "followers"})
	private := c.post("alice", map[string]any{"text": "for followers", "visibility": "private"}).Id
	event, status, profile := "event:"+ev.Id, "status:"+private, "account:"+c.ids["alice"]
	posts := []struct {
		id   string
		want map[string]string
	}{
		{c.say("bob", eventPage(ev.Id)), map[string]string{"carol": "", "follower": event, "blocked": "", "muter": ""}},
		{c.say("bob", statusPage("alice", private)), map[string]string{"carol": "", "follower": status, "blocked": "", "muter": ""}},
		{c.say("bob", ownLinks+"/@alice"), map[string]string{"carol": profile, "follower": profile, "blocked": "", "muter": ""}},
	}

	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	e := &timelineAPI{app: c.app, h: c.h, spec: c.spec}
	streams := map[string]<-chan sseEvent{}
	for _, name := range []string{"carol", "follower", "blocked", "muter"} {
		streams[name] = openTimelineStream(ctx, t, e, srv, timelineUser{accountID: c.ids[name], token: c.tokens[name]}, "/streaming/timelines/local")
	}
	e.subscribe(t, len(streams))
	for _, p := range posts {
		c.app.Streams.Publish(stream.Event{Kind: stream.KindStatusChanged, EntryID: p.id, AuthorAccountID: c.ids["bob"], Visibility: "public"})
	}
	for name, events := range streams {
		_, got := statusUpdates(t, e, name, events, posts[len(posts)-1].id)
		for _, p := range posts {
			st, ok := got[p.id]
			if !ok {
				t.Errorf("the stream of %s has no status_update of %s", name, p.id)
			} else if cards := ownCards(st); cards != p.want[name] {
				t.Errorf("the cards on the stream of %s = %q, want %q", name, cards, p.want[name])
			}
		}
	}

	// A new post arrives with the card of each reader too.
	added := c.say("bob", "again "+ownLinks+"/@alice")
	for name, want := range posts[2].want {
		select {
		case got, ok := <-streams[name]:
			var st clientapi.Status
			if !ok || got.name != "update" || json.Unmarshal(got.data, &st) != nil || st.Id != added || ownCards(st) != want {
				t.Errorf("the stream of %s sent %s %s with %q, want the update of %s with %q", name, got.name, st.Id, ownCards(st), added, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no update on the stream of %s", name)
		}
	}
}

// TestStatusOwnLinkQueries checks that a page reads what its statuses link to together: a page of 12
// statuses that link to events, posts, and local and remote profiles, each of its own account, makes
// as many queries as one of 4, for a user and a visitor.
func TestStatusOwnLinkQueries(t *testing.T) {
	t.Parallel()
	count := func(groups int) map[string]int {
		t.Helper()
		tracer, clock := testkit.NewTracer(), newHeldClock(nil)
		users := []string{"reader", "poster"}
		for i := range groups {
			users = append(users, fmt.Sprintf("host%d", i))
		}
		c := &ownLinkClient{newStatusesClientWith(t, nil, platform.AppOptions{Tracer: tracer, Clock: clock}, users...)}
		want := map[string]string{}
		for i, host := range users[2:] {
			ev, target := c.createEvent(host, nil), c.say(host, "hello from "+host)
			remote := c.remote("rin", fmt.Sprintf("remote%d.example", i))
			distant := c.receive(remote, "1", "<p>hello</p>")
			want[c.say("poster", eventPage(ev.Id))] = "event:" + ev.Id
			want[c.say("poster", statusPage(host, target))] = "status:" + target
			want[c.say("poster", statusPage(remote, distant))] = "status:" + distant
			want[c.say("poster", ownLinks+"/@"+host)] = "account:" + c.ids[host]
		}
		out := map[string]int{}
		for _, reader := range []string{"reader", ""} {
			var page clientapi.StatusPage
			out[reader] = requestQueries(tracer, clock, func() { page = c.statusPage(reader, "/accounts/"+c.ids["poster"]+"/statuses") })
			if len(page.Items) != len(want) {
				t.Fatalf("the page has %d statuses, want %d", len(page.Items), len(want))
			}
			for _, st := range page.Items {
				w := want[st.Id]
				if reader == "" && strings.HasPrefix(w, "event:") {
					w = ""
				}
				if got := ownCards(st); got != w {
					t.Errorf("the page for %q: the cards of %s = %q, want %q", reader, st.Id, got, w)
				}
			}
		}
		return out
	}
	small, large := count(1), count(3)
	for _, reader := range []string{"reader", ""} {
		t.Logf("%q: %d queries for 4 statuses, %d for 12", reader, small[reader], large[reader])
		if large[reader] > small[reader] {
			t.Errorf("%q: %d queries for 12 statuses, more than the %d for 4", reader, large[reader], small[reader])
		}
	}
}

// TestStatusOwnLinksAreNeverRequested checks that the cards of own links come from the server's own
// data: neither the fetch of the link cards nor a read sends a request to the server's host.
func TestStatusOwnLinksAreNeverRequested(t *testing.T) {
	t.Parallel()
	web := &pageWeb{hits: map[string]int{}, pages: map[string]webPage{
		"https://news.example/a": {http.StatusOK, "text/html", cardPage("Big news", "")},
	}}
	c := &ownLinkClient{newStatusesClientWith(t, nil, platform.AppOptions{HTTPClient: web}, "alice", "bob")}
	target, ev := c.say("alice", "hello"), c.createEvent("alice", nil)
	for page, card := range map[string]string{
		eventPage(ev.Id): "event:" + ev.Id, statusPage("alice", target): "status:" + target, ownLinks + "/@alice": "account:" + c.ids["alice"],
	} {
		for _, text := range []string{page, page + " https://news.example/a"} {
			post := c.say("bob", text)
			fetchLinkCard(t, c.app, post)
			c.check(text, post, map[string]string{"bob": card})
		}
	}
	web.mu.Lock()
	defer web.mu.Unlock()
	for u := range web.hits {
		if parsed, err := url.Parse(u); err != nil || parsed.Hostname() == "example.test" {
			t.Errorf("requested %s", u)
		}
	}
}
