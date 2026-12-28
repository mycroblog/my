// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/domain/gathering"
	domainnotification "github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestEventBlockedAttendeeNeedsAScopeOfBlocks checks that a token with neither read:blocks nor
// write:blocks does not learn from event_blocked_attendee that its user blocks someone (ADR-0161
// §18): the list and its pages, the notification by its ID, the commands on it, the unread count,
// the stream, and Web Push leave it out, and a token with one of the scopes gets it.
func TestEventBlockedAttendeeNeedsAScopeOfBlocks(t *testing.T) {
	t.Parallel()
	const blocked, followed = clientapi.NotificationTypeEventBlockedAttendee, clientapi.NotificationTypeFollow
	e := newEventBoardNotifyEnv(t, "alice", "bob", "carol", "gina", "joan")
	ctx := t.Context()
	ev := e.createEvent("", nil)
	if _, err := e.app.Graph.Block(ctx, e.ids["gina"], e.ids["joan"]); err != nil {
		t.Fatal(err)
	}
	e.answer("gina", ev.Id, gathering.AnswerGoing)
	scopes := map[string]string{
		"narrow": "read:notifications write:notifications read:statuses push",
		"reads":  "read:notifications read:statuses push read:blocks",
		"writes": "read:notifications read:statuses push write:blocks",
		// Those that subscribe to every type.
		"every-narrow": "read:notifications read:statuses push",
		"every-reads":  "read:notifications read:statuses push read:blocks",
	}
	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	streamCtx, disconnect := context.WithCancel(ctx)
	defer disconnect()
	streams := map[string]<-chan sseEvent{}
	alerts := []domainnotification.Type{domainnotification.TypeEventBlockedAttendee, domainnotification.TypeFollow}
	for name, scope := range scopes {
		issued := issueTokens(t, e.app, e.userIDs["gina"], scope)
		e.tokens[name] = issued.AccessToken
		streams[name] = openTimelineStream(streamCtx, t, &timelineAPI{spec: e.spec}, srv, timelineUser{token: issued.AccessToken}, "/streaming")
		every := strings.HasPrefix(name, "every-")
		if every {
			e.subscribePushExcept(name, string(clientapi.NotificationTypeMention))
		} else {
			e.subscribePush(name, string(blocked), string(followed))
		}
		var sub clientapi.PushSubscription
		e.send(name, http.MethodGet, "/push/subscription", nil, nil, &sub)
		if got := slices.Contains(sub.Alerts, blocked); got == strings.HasSuffix(name, "narrow") || !slices.Contains(sub.Alerts, followed) {
			t.Errorf("%s: the subscription has the alerts %v", name, sub.Alerts)
		}
		if every {
			continue
		}
		// The type stays out also when the subscription asks for it, as one made before the grant
		// was narrowed.
		prev, err := e.app.Push.Subscription(ctx, issued.Token.FamilyID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.app.Push.Subscribe(ctx, appnotification.SubscribeInput{
			AccountID: prev.AccountID, TokenFamilyID: prev.TokenFamilyID, Endpoint: prev.Endpoint, KeyP256DH: prev.KeyP256DH, KeyAuth: prev.KeyAuth, Alerts: alerts,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if !testkit.Eventually(t, 5*time.Second, func() bool { return e.app.Streams.Len() >= len(scopes) }) {
		t.Fatal("the streams did not subscribe")
	}

	follow := func(by string) {
		if res := e.send(by, http.MethodPost, "/accounts/"+e.ids["gina"]+"/follow", nil, nil, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("follow by %s = %s", by, e.outcome(res))
		}
	}
	for _, step := range []func(){
		func() { follow("bob") },
		func() { e.answer("joan", ev.Id, gathering.AnswerGoing) },
		func() { follow("carol") },
	} {
		e.clock.Advance(time.Minute)
		step()
		e.drain()
	}

	every, without := []clientapi.NotificationType{followed, blocked, followed}, []clientapi.NotificationType{followed, followed}
	var id string
	for name, want := range map[string][]clientapi.NotificationType{
		"reads": every, "writes": every, "narrow": without, "every-reads": every, "every-narrow": without,
	} {
		var got []clientapi.NotificationType
		for path := "/notifications?limit=1"; path != ""; {
			var page clientapi.NotificationPage
			if res := e.send(name, http.MethodGet, path, nil, nil, &page); res.StatusCode != http.StatusOK {
				t.Fatalf("%s: GET %s = %s", name, path, e.outcome(res))
			}
			if len(page.Items) != 1 {
				t.Errorf("%s: a page of %d notifications, want it full", name, len(page.Items))
			}
			for _, n := range page.Items {
				got = append(got, n.Type)
				if n.Type == blocked {
					id = n.Id
				}
			}
			if path = ""; page.NextCursor != nil {
				path = "/notifications?limit=1&cursor=" + *page.NextCursor
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the list = %v, want %v", name, got, want)
		}
		var marker clientapi.NotificationMarker
		if e.send(name, http.MethodGet, "/notifications/marker", nil, nil, &marker); marker.UnreadCount != int64(len(want)) {
			t.Errorf("%s: the unread count = %d, want %d", name, marker.UnreadCount, len(want))
		}
		var streamed []clientapi.NotificationType
		for len(streamed) < len(want) {
			select {
			case ev, ok := <-streams[name]:
				if !ok {
					t.Fatalf("%s: the stream ended after %v", name, streamed)
				}
				if ev.name != "notification" {
					continue
				}
				var n clientapi.Notification
				if err := json.Unmarshal(ev.data, &n); err != nil {
					t.Fatal(err)
				}
				streamed = append(streamed, n.Type)
			case <-time.After(5 * time.Second):
				t.Fatalf("%s: the stream sent %v, want %v", name, streamed, want)
			}
		}
		if !slices.Equal(streamed, want) {
			t.Errorf("%s: the stream = %v, want %v", name, streamed, want)
		}
		pushed := 0
		for _, r := range e.push.sent() {
			if r.URL == "https://push.example.net/send/"+name {
				pushed++
			}
		}
		if pushed != len(want) {
			t.Errorf("%s: %d push messages, want %d", name, pushed, len(want))
		}
	}
	if id == "" {
		t.Fatal("no event_blocked_attendee")
	}

	for name, want := range map[string]int{"reads": http.StatusOK, "writes": http.StatusOK, "narrow": http.StatusNotFound} {
		if res := e.send(name, http.MethodGet, "/notifications/"+id, nil, nil, nil); res.StatusCode != want {
			t.Errorf("%s: GET of the notification = %d, want %d", name, res.StatusCode, want)
		}
	}
	for _, action := range []string{"read", "dismiss"} {
		if res := e.send("narrow", http.MethodPost, "/notifications/"+id+"/"+action, nil, nil, nil); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s of the notification = %d, want 404", action, res.StatusCode)
		}
		if res := e.send("narrow", http.MethodPost, "/notifications/"+action, map[string]any{"ids": []string{id}}, nil, nil); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s of a list with the notification = %d, want 404", action, res.StatusCode)
		}
	}
}
