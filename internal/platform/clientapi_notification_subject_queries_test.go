// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"fmt"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/interface/clientapi/apitest"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// notificationSubjectQueries counts the database round trips of one page of notifications of a user
// whom rooms hosts invited to a voice room each and events organizers to an event each.
func notificationSubjectQueries(t *testing.T, rooms, events int) int {
	t.Helper()
	tracer, clock := testkit.NewTracer(), newHeldClock(nil)
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org", "MY_VOICE_MAX_OPEN_ROOMS": "20",
	})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler), Tracer: tracer, Clock: clock})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	e := &fanOutEnv{accountsEnv: &accountsEnv{t: t, app: app, h: app.Handler(), spec: apitest.Load(t)}, app: app}
	reader := e.user("reader")
	invite := map[string]any{"account_id": reader.id}
	for i := range rooms {
		host := e.user(fmt.Sprintf("host%d", i))
		var join clientapi.VoiceRoomJoin
		e.want(e.do(http.MethodPost, "/voice/rooms", host.token, map[string]any{"name": "room", "visibility": "invited"}, &join), http.StatusCreated, "open")
		e.want(e.do(http.MethodPost, "/voice/rooms/"+join.Room.Id+"/invitations", host.token, invite, nil), http.StatusCreated, "invite to the room")
	}
	for i := range events {
		organizer := e.user(fmt.Sprintf("organizer%d", i))
		at := clock.Now().Add(3 * time.Hour)
		var ev clientapi.Event
		e.want(e.do(http.MethodPost, "/events", organizer.token, map[string]any{
			"title": "event", "time_zone": "Asia/Tokyo", "visibility": "invited",
			"starts_at": at.Format(time.RFC3339), "ends_at": at.Add(time.Hour).Format(time.RFC3339),
		}, &ev), http.StatusCreated, "create the event")
		e.want(e.do(http.MethodPost, "/events/"+ev.Id+"/invitations", organizer.token, invite, nil), http.StatusCreated, "invite to the event")
	}
	e.drain()
	var page clientapi.NotificationPage
	queries := requestQueries(tracer, clock, func() {
		e.want(e.do(http.MethodGet, "/notifications?limit=40", reader.token, nil, &page), http.StatusOK, "notifications")
	})
	gotRooms, gotEvents := 0, 0
	for _, n := range page.Items {
		if n.VoiceRoom != nil {
			gotRooms++
		}
		if n.Event != nil {
			gotEvents++
		}
	}
	if gotRooms != rooms || gotEvents != events {
		t.Fatalf("the page shows %d rooms and %d events, want %d and %d", gotRooms, gotEvents, rooms, events)
	}
	return queries
}

// TestNotificationSubjectQueries checks that a page of notifications makes a number of round trips that
// grows neither with its voice rooms nor with its events.
func TestNotificationSubjectQueries(t *testing.T) {
	t.Parallel()
	base, moreRooms, moreEvents := notificationSubjectQueries(t, 2, 2), notificationSubjectQueries(t, 8, 2), notificationSubjectQueries(t, 2, 8)
	t.Logf("%d queries for 2 rooms and 2 events, %d for 8 rooms, %d for 8 events", base, moreRooms, moreEvents)
	if moreRooms > base {
		t.Errorf("%d queries for 8 rooms, more than the %d for 2", moreRooms, base)
	}
	if moreEvents > base {
		t.Errorf("%d queries for 8 events, more than the %d for 2", moreEvents, base)
	}
}
