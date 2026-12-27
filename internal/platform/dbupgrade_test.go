// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/dbupgrade"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/interface/clientapi/apitest"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

func TestReadinessRequiresTheDataUpgradeSteps(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{"MY_DATABASE_URL": newDatabase(t, true)})
	s := startApp(t, cfg, platform.AppOptions{DataUpgrades: &platform.DataUpgrades{
		Steps: []dbupgrade.Step{{Key: "test.backfill", Description: "test step", Projections: []string{"account"}}},
	}}, platform.ServeOptions{}, nil)

	if resp, _ := s.do(t, http.MethodGet, platform.PathReadiness, nil); resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("readiness before my db upgrade = %d, want 503", resp.StatusCode)
	}
	if logs := s.logs.String(); !strings.Contains(logs, "not ready") || !strings.Contains(logs, "missing test.backfill") {
		t.Errorf("logs = %q, want the missing step", logs)
	}
	if _, err := s.app.DataUpgrades.Upgrade(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if resp, body := s.do(t, http.MethodGet, platform.PathReadiness, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("readiness after my db upgrade = %d %q, want 200", resp.StatusCode, body)
	}
}

// TestDataUpgradesRebuildTheFeeds checks that the binary registers the steps that give the
// existing timeline entries what a rebuild of the feeds derives, their reply targets (ADR-0013
// §31) and whether they have media and a link, so that readiness requires them and `my db
// upgrade` runs them.
func TestDataUpgradesRebuildTheFeeds(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{"MY_DATABASE_URL": newDatabase(t, true)})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	steps := app.DataUpgrades.Steps()
	for _, key := range []string{"timeline.feed_reply_targets", "timeline.feed_media_links"} {
		i := slices.IndexFunc(steps, func(s dbupgrade.Step) bool { return s.Key == key })
		if i < 0 {
			t.Errorf("steps = %+v, want %s", steps, key)
			continue
		}
		if s := steps[i]; s.Run != nil || !slices.Equal(s.Projections, []string{"feeds"}) || s.Description == "" {
			t.Errorf("%s = %+v, want a described rebuild of feeds with nothing to rewrite", key, s)
		}
	}
	if _, err := app.DataUpgrades.Upgrade(t.Context(), nil); err != nil {
		t.Fatalf("Upgrade: %v", err)
	}
	if err := app.DataUpgrades.Ready(t.Context()); err != nil {
		t.Errorf("Ready after the upgrade = %v", err)
	}
}

// TestDataUpgradeGivesTheHandsTheirTime checks, on both dialects, that `my db upgrade` tells when
// the hands that were up before it were raised (#4287), and gives those that are down no time.
func TestDataUpgradeGivesTheHandsTheirTime(t *testing.T) {
	t.Parallel()
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			t.Parallel()
			dbURL := newDatabase(t, true)
			if dialect == "postgres" {
				dbURL = newPostgresDatabase(t)
			}
			cfg := loadConfig(t, map[string]string{
				"MY_DATABASE": dialect, "MY_DATABASE_URL": dbURL, "MY_WEB_ORIGIN": webOrigin,
				"MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org",
			})
			clock := testkit.NewClock(time.Now().UTC().Truncate(time.Second))
			app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler), Clock: clock})
			if err != nil {
				t.Fatalf("NewApp: %v", err)
			}
			t.Cleanup(func() { _ = app.Close() })
			steps := app.DataUpgrades.Steps()
			i := slices.IndexFunc(steps, func(s dbupgrade.Step) bool { return s.Key == "voice.hand_raise_times" })
			if i < 0 {
				t.Fatalf("steps = %+v, want voice.hand_raise_times", steps)
			}
			if s := steps[i]; s.Run != nil || !slices.Equal(s.Projections, []string{"voice"}) || s.Description == "" {
				t.Errorf("%s = %+v, want a described rebuild of voice with nothing to rewrite", s.Key, s)
			}

			e := &accountsEnv{t: t, app: app, h: app.Handler(), spec: apitest.Load(t)}
			alice, bob, carol := e.user("alice"), e.user("bob"), e.user("carol")
			var opened clientapi.VoiceRoomJoin
			e.want(e.do(http.MethodPost, "/voice/rooms", alice.token, map[string]any{"name": "Talk"}, &opened), http.StatusCreated, "open")
			room := "/voice/rooms/" + opened.Room.Id
			for _, u := range []testUser{bob, carol} {
				e.want(e.do(http.MethodPost, room+"/participation", u.token, nil, nil), http.StatusOK, "join")
			}
			raised := map[string]time.Time{}
			for _, u := range []testUser{carol, bob} {
				raised[u.id] = clock.Advance(time.Second)
				e.want(e.do(http.MethodPost, room+"/hand", u.token, nil, nil), http.StatusOK, "raise a hand")
			}

			// The rows as the release before the column left them.
			exec, count := rawSQL(t, dialect, dbURL)
			exec("UPDATE voice_room_participants SET hand_raised_at = NULL")
			if n := count("SELECT COUNT(*) FROM voice_room_participants WHERE hand_raised_at IS NULL"); n != 3 {
				t.Fatalf("participants without a time before the upgrade = %d, want 3", n)
			}
			var before clientapi.VoiceRoom
			e.want(e.do(http.MethodGet, room, alice.token, nil, &before), http.StatusOK, "get before the upgrade")
			for _, p := range before.Participants {
				if p.HandRaised != (p.Account.Id != alice.id) || p.HandRaisedAt != nil {
					t.Errorf("before the upgrade, the hand of %s = %v at %v, want no time", p.Account.Username, p.HandRaised, p.HandRaisedAt)
				}
			}

			clock.Advance(time.Second)
			if _, err := app.DataUpgrades.Upgrade(t.Context(), nil); err != nil {
				t.Fatalf("Upgrade: %v", err)
			}
			var after json.RawMessage
			e.want(e.do(http.MethodGet, room, alice.token, nil, &after), http.StatusOK, "get after the upgrade")
			wantHandTimes(t, "after the upgrade", after, raised)
		})
	}
}

func TestNewAppRefusesAStepOfAnUnknownProjection(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{"MY_DATABASE_URL": newDatabase(t, true)})
	_, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{DataUpgrades: &platform.DataUpgrades{
		Steps: []dbupgrade.Step{{Key: "test.backfill", Projections: []string{"no_such_projection"}}},
	}})
	if err == nil || !strings.Contains(err.Error(), "data upgrade step test.backfill") {
		t.Errorf("NewApp = %v, want the unknown projection refused", err)
	}
}
