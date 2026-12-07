// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// statusUpdates reads the events of a stream until the status_update of last and returns the IDs
// of its status_update events in order, with the Status of the latest status_update of each ID.
// Other events are left out. A status_update that the stream should not send would come before
// the one of last: reading up to it proves that none was sent.
func statusUpdates(t *testing.T, e *timelineAPI, name string, events <-chan sseEvent, last string) ([]string, map[string]clientapi.Status) {
	t.Helper()
	var got []string
	statuses := map[string]clientapi.Status{}
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				t.Fatalf("%s ended before the status_update of %s; got %v", name, last, got)
			}
			if ev.name != "status_update" {
				continue
			}
			e.spec.ValidateSchema(t, "Status", ev.data)
			var st clientapi.Status
			if err := json.Unmarshal(ev.data, &st); err != nil {
				t.Fatal(err)
			}
			got = append(got, st.Id)
			statuses[st.Id] = st
			if st.Id == last {
				return got, statuses
			}
		case <-timeout:
			t.Fatalf("%s: no status_update of %s within 10 seconds; got %v", name, last, got)
		}
	}
}

// remoteActor stores the remote account name of remote.example and returns it.
func (e *timelineAPI) remoteActor(t *testing.T, name string) account.Account {
	t.Helper()
	ctx := t.Context()
	actor := "https://remote.example/users/" + name
	var a account.Account
	err := e.app.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		var err error
		a, err = e.app.Accounts.UpsertRemoteActor(ctx, tx, appaccount.RemoteActorInput{
			URI: actor, Domain: "remote.example", Type: "Person", PreferredUsername: name, Name: name,
			ProfileURL: "https://remote.example/@" + name, InboxURL: actor + "/inbox", FollowersURL: actor + "/followers",
			Document: []byte(`{"id":"` + actor + `"}`),
			Handle:   appaccount.HandleCheck{Outcome: account.HandleVerified, Username: name, Domain: "remote.example"},
		})
		return err
	})
	if err != nil {
		t.Fatalf("UpsertRemoteActor(%s): %v", name, err)
	}
	return a
}

// ownReaction returns whether st shows the viewer's own reaction with emoji, and the count of
// emoji's reactions (0 when st has none).
func ownReaction(st clientapi.Status, emoji string) (me bool, count int) {
	for _, r := range st.Reactions {
		if r.Name == emoji {
			return r.Me != nil && *r.Me, r.Count
		}
	}
	return false, 0
}

// TestStreamsSendTheChangesOfReactionsAndCounts opens user and timeline streams on the real
// database and checks that a reaction, an unreaction, a favourite, an unfavourite, a boost, and an
// unboost of a status, of a local user and received from another server, each send one
// status_update of the status to the streams of the viewers who may see it, with the status as
// each viewer sees it (its counts, and favourited, boosted, and reactions[].me of the viewer); and
// nothing to a viewer whom a block keeps from it, to a non-follower for a private status, or to a
// token without read:direct for a direct one. The timeline streams receive those of the statuses
// their timeline lists.
func TestStreamsSendTheChangesOfReactionsAndCounts(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	e := newTimelineAPI(t)
	alice, bob, carol, dave, erin := e.user(t, "alice"), e.user(t, "bob"), e.user(t, "carol"), e.user(t, "dave"), e.user(t, "erin")
	erinNarrow := erin
	erinNarrow.token = issueTokens(t, e.app, erin.userID, "read:statuses read:notifications").AccessToken
	zoe := e.remoteActor(t, "zoe")
	e.follow(t, alice, bob)
	if _, err := e.app.Graph.Block(ctx, bob.accountID, dave.accountID); err != nil {
		t.Fatalf("Block: %v", err)
	}
	const emoji = "🎉"
	const (
		likeURI     = "https://remote.example/users/zoe/likes/1"
		reactURI    = "https://remote.example/users/zoe/reacts/1"
		announceURI = "https://remote.example/users/zoe/announces/1"
	)

	// One public status of bob per change, so that no change is held behind another of its status.
	kinds := []string{"favourite", "unfavourite", "react", "unreact", "boost", "unboost",
		"remote favourite", "remote unfavourite", "remote react", "remote unreact", "remote boost", "remote unboost"}
	public := map[string]string{}
	var publicIDs []string
	for _, k := range kinds {
		public[k] = e.post(t, bob, k, domcontent.VisibilityPublic, "en")
		publicIDs = append(publicIDs, public[k])
	}
	private := e.post(t, bob, "for my followers", domcontent.VisibilityPrivate, "en")
	direct := e.post(t, bob, "secret @erin", domcontent.VisibilityDirect, "en")
	last := e.post(t, carol, "the last", domcontent.VisibilityPublic, "en")

	// What the changes take back, done before the streams open.
	if _, err := e.app.Interactions.Favourite(ctx, alice.accountID, public["unfavourite"]); err != nil {
		t.Fatalf("Favourite: %v", err)
	}
	if _, err := e.app.Interactions.React(ctx, alice.accountID, public["unreact"], emoji); err != nil {
		t.Fatalf("React: %v", err)
	}
	e.boost(t, alice, public["unboost"])
	if _, err := e.app.Interactions.RecordRemoteFavourite(ctx, appcontent.RemoteFavouriteInput{
		URI: likeURI, AccountID: zoe.ID, StatusID: public["remote unfavourite"],
	}); err != nil {
		t.Fatalf("RecordRemoteFavourite: %v", err)
	}
	if _, err := e.app.Interactions.RecordRemoteReaction(ctx, appcontent.RemoteReactionInput{
		URI: reactURI, AccountID: zoe.ID, StatusID: public["remote unreact"], Emoji: appcontent.RemoteReactionEmoji{Unicode: emoji},
	}); err != nil {
		t.Fatalf("RecordRemoteReaction: %v", err)
	}
	if _, err := e.app.Interactions.RecordRemoteBoost(ctx, appcontent.RemoteBoostInput{
		URI: announceURI, BoosterAccountID: zoe.ID, StatusID: public["remote unboost"], Visibility: domcontent.VisibilityPublic,
	}); err != nil {
		t.Fatalf("RecordRemoteBoost: %v", err)
	}

	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	streamCtx, disconnect := context.WithCancel(ctx)
	defer disconnect()
	viewers := map[string]timelineUser{
		"alice": alice, "bob": bob, "carol": carol, "dave": dave, "erin": erin, "erin without read:direct": erinNarrow,
	}
	streams := map[string]<-chan sseEvent{}
	for name, viewer := range viewers {
		streams[name] = openTimelineStream(streamCtx, t, e, srv, viewer, "/streaming")
	}
	timelines := map[string]<-chan sseEvent{
		"carol's local timeline":     openTimelineStream(streamCtx, t, e, srv, carol, "/streaming/timelines/local"),
		"carol's federated timeline": openTimelineStream(streamCtx, t, e, srv, carol, "/streaming/timelines/federated"),
	}
	e.subscribe(t, len(streams)+len(timelines))

	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	_, err := e.app.Interactions.Favourite(ctx, alice.accountID, public["favourite"])
	must("Favourite", err)
	must("Unfavourite", e.app.Interactions.Unfavourite(ctx, alice.accountID, public["unfavourite"]))
	_, err = e.app.Interactions.React(ctx, alice.accountID, public["react"], emoji)
	must("React", err)
	must("Unreact", e.app.Interactions.Unreact(ctx, alice.accountID, public["unreact"]))
	e.boost(t, alice, public["boost"])
	must("Unboost", e.app.Interactions.Unboost(ctx, alice.accountID, public["unboost"]))
	_, err = e.app.Interactions.RecordRemoteFavourite(ctx, appcontent.RemoteFavouriteInput{
		URI: likeURI + "0", AccountID: zoe.ID, StatusID: public["remote favourite"],
	})
	must("RecordRemoteFavourite", err)
	must("RemoveRemoteFavourite", e.app.Interactions.RemoveRemoteFavourite(ctx, likeURI, zoe.ID, public["remote unfavourite"]))
	_, err = e.app.Interactions.RecordRemoteReaction(ctx, appcontent.RemoteReactionInput{
		URI: reactURI + "0", AccountID: zoe.ID, StatusID: public["remote react"], Emoji: appcontent.RemoteReactionEmoji{Unicode: emoji},
	})
	must("RecordRemoteReaction", err)
	must("RemoveRemoteReaction", e.app.Interactions.RemoveRemoteReaction(ctx, appcontent.RemoteReactionUndo{
		URI: reactURI, AccountID: zoe.ID, StatusID: public["remote unreact"], Emoji: appcontent.RemoteReactionEmoji{Unicode: emoji},
	}))
	_, err = e.app.Interactions.RecordRemoteBoost(ctx, appcontent.RemoteBoostInput{
		URI: announceURI + "0", BoosterAccountID: zoe.ID, StatusID: public["remote boost"], Visibility: domcontent.VisibilityPublic,
	})
	must("RecordRemoteBoost", err)
	must("RetractRemoteBoost", e.app.Interactions.RetractRemoteBoost(ctx, announceURI, zoe.ID))
	_, err = e.app.Interactions.Favourite(ctx, alice.accountID, private)
	must("Favourite(private)", err)
	_, err = e.app.Interactions.Favourite(ctx, erin.accountID, direct)
	must("Favourite(direct)", err)
	_, err = e.app.Interactions.Favourite(ctx, bob.accountID, last)
	must("Favourite(last)", err)

	with := func(ids ...string) []string { return append(slices.Clone(publicIDs), ids...) }
	for name, want := range map[string][]string{
		"alice":                      with(private, last),
		"bob":                        with(private, direct, last),
		"carol":                      with(last),
		"dave":                       {last},
		"erin":                       with(direct, last),
		"erin without read:direct":   with(last),
		"carol's local timeline":     with(last),
		"carol's federated timeline": with(last),
	} {
		events, ok := streams[name]
		if !ok {
			events = timelines[name]
		}
		got, statuses := statusUpdates(t, e, name, events, last)
		if !slices.Equal(got, want) {
			t.Errorf("%s stream sent status_update of %v, want of %v", name, got, want)
		}
		checkChangedStatuses(t, name, name == "alice", public, statuses, emoji)
	}
}

// checkChangedStatuses checks the statuses of the status_update events of a stream against the
// changes of TestStreamsSendTheChangesOfReactionsAndCounts, as the viewer sees them: isAlice is
// whether the viewer is the one who made the local changes.
func checkChangedStatuses(t *testing.T, name string, isAlice bool, public map[string]string, statuses map[string]clientapi.Status, emoji string) {
	t.Helper()
	for kind, id := range public {
		st, ok := statuses[id]
		if !ok {
			continue
		}
		me, reactions := ownReaction(st, emoji)
		favourited := st.Favourited != nil && *st.Favourited
		boosted := st.Boosted != nil && *st.Boosted
		var bad bool
		switch kind {
		case "favourite":
			bad = st.FavouritesCount != 1 || favourited != isAlice
		case "unfavourite":
			bad = st.FavouritesCount != 0 || favourited
		case "react":
			bad = reactions != 1 || me != isAlice
		case "unreact":
			bad = reactions != 0 || me
		case "boost":
			bad = st.BoostsCount != 1 || boosted != isAlice
		case "unboost":
			bad = st.BoostsCount != 0 || boosted
		case "remote favourite":
			bad = st.FavouritesCount != 1 || favourited
		case "remote unfavourite":
			bad = st.FavouritesCount != 0 || favourited
		case "remote react":
			bad = reactions != 1 || me
		case "remote unreact":
			bad = reactions != 0 || me
		case "remote boost":
			bad = st.BoostsCount != 1 || boosted
		case "remote unboost":
			bad = st.BoostsCount != 0 || boosted
		}
		if bad {
			t.Errorf("%s: status_update after the %s = favourites %d (favourited %v), boosts %d (boosted %v), %s %d (me %v); not as %s sees it",
				name, kind, st.FavouritesCount, favourited, st.BoostsCount, boosted, emoji, reactions, me, name)
		}
	}
}

// TestStreamsSendTheLastOfABurstOfChanges checks that a burst of changes of one status, which the
// streams coalesce, ends with a status_update of the status as it is after the last change.
func TestStreamsSendTheLastOfABurstOfChanges(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	e := newTimelineAPI(t)
	alice, bob := e.user(t, "alice"), e.user(t, "bob")
	status := e.post(t, bob, "popular", domcontent.VisibilityPublic, "en")

	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	streamCtx, disconnect := context.WithCancel(ctx)
	defer disconnect()
	events := openTimelineStream(streamCtx, t, e, srv, alice, "/streaming")
	e.subscribe(t, 1)

	for range 2 {
		if _, err := e.app.Interactions.Favourite(ctx, alice.accountID, status); err != nil {
			t.Fatalf("Favourite: %v", err)
		}
		if err := e.app.Interactions.Unfavourite(ctx, alice.accountID, status); err != nil {
			t.Fatalf("Unfavourite: %v", err)
		}
	}
	if _, err := e.app.Interactions.React(ctx, alice.accountID, status, "👍"); err != nil {
		t.Fatalf("React: %v", err)
	}

	var seen []string
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				t.Fatalf("the stream ended; status_update events %v", seen)
			}
			if ev.name != "status_update" {
				continue
			}
			var st clientapi.Status
			if err := json.Unmarshal(ev.data, &st); err != nil {
				t.Fatal(err)
			}
			me, n := ownReaction(st, "👍")
			seen = append(seen, st.Id)
			if st.Id == status && me && n == 1 && st.FavouritesCount == 0 {
				return
			}
		case <-timeout:
			t.Fatalf("no status_update of the status after its last change within 10 seconds; status_update events %v", seen)
		}
	}
}

// TestStreamsSendTheFetchedLinkCards checks that the fetch of a status's link card, recorded by
// that fetch or found already fetched for another status, sends status_update of the status with
// its card to the streams of the viewers who may see it, and that a fetch that finds no card sends
// nothing.
func TestStreamsSendTheFetchedLinkCards(t *testing.T) {
	t.Parallel()
	png := testkit.FixturePNG(64, 48, false)
	web := &pageWeb{hits: map[string]int{}, pages: map[string]webPage{
		"https://news.example/a":     {http.StatusOK, "text/html; charset=utf-8", cardPage("Big news", "/a.png")},
		"https://news.example/a.png": {http.StatusOK, "image/png", png},
		"https://news.example/b":     {http.StatusOK, "text/html; charset=utf-8", cardPage("Small news", "")},
		"https://untitled.example/":  {http.StatusOK, "text/html", []byte("<html><head></head><body>x</body></html>")},
	}}
	c := newStatusesClientWith(t, nil, platform.AppOptions{HTTPClient: web}, "alice", "bob", "carol")
	ctx := t.Context()
	e := &timelineAPI{app: c.app, h: c.h, spec: c.spec}
	user := func(name string) timelineUser {
		return timelineUser{userID: c.userIDs[name], accountID: c.ids[name], token: c.tokens[name]}
	}
	alice, bob, carol := user("alice"), user("bob"), user("carol")
	e.follow(t, bob, alice)
	public := e.post(t, alice, "read https://news.example/a", domcontent.VisibilityPublic, "en")
	again := e.post(t, alice, "again https://news.example/a", domcontent.VisibilityPublic, "en")
	private := e.post(t, alice, "for my followers https://news.example/b", domcontent.VisibilityPrivate, "en")
	untitled := e.post(t, alice, "no card https://untitled.example/", domcontent.VisibilityPublic, "en")
	last := e.post(t, alice, "the last", domcontent.VisibilityPublic, "en")

	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	streamCtx, disconnect := context.WithCancel(ctx)
	defer disconnect()
	streams := map[string]<-chan sseEvent{
		"alice":                  openTimelineStream(streamCtx, t, e, srv, alice, "/streaming"),
		"bob":                    openTimelineStream(streamCtx, t, e, srv, bob, "/streaming"),
		"carol":                  openTimelineStream(streamCtx, t, e, srv, carol, "/streaming"),
		"carol's local timeline": openTimelineStream(streamCtx, t, e, srv, carol, "/streaming/timelines/local"),
	}
	e.subscribe(t, len(streams))

	fetchLinkCard(t, c.app, untitled)
	fetchLinkCard(t, c.app, public)
	fetchLinkCard(t, c.app, again)
	fetchLinkCard(t, c.app, private)
	if _, err := e.app.Interactions.Favourite(ctx, bob.accountID, last); err != nil {
		t.Fatalf("Favourite: %v", err)
	}

	for name, want := range map[string][]string{
		"alice":                  {public, again, private, last},
		"bob":                    {public, again, private, last},
		"carol":                  {public, again, last},
		"carol's local timeline": {public, again, last},
	} {
		got, statuses := statusUpdates(t, e, name, streams[name], last)
		if !slices.Equal(got, want) {
			t.Errorf("%s stream sent status_update of %v, want of %v", name, got, want)
		}
		for id, title := range map[string]string{public: "Big news", again: "Big news", private: "Small news"} {
			if st, ok := statuses[id]; ok && (st.Card == nil || st.Card.Title != title) {
				t.Errorf("%s: status_update of %s has card %+v, want %q", name, id, st.Card, title)
			}
		}
	}
}
