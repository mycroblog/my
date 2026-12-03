// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestStreamsHaveTheStreamingSurface opens the client API's three Server-Sent Events streams
// through App.Handler and checks that each is measured and logged with my.surface = streaming
// (ADR-0055 §3): http.server.active_requests counts it while it is open, and
// http.server.request.duration and the access log line carry streaming when it ends. The other
// client API operations keep client_api, and the admin operations keep admin.
func TestStreamsHaveTheStreamingSurface(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org",
	})
	m := testkit.NewMeter()
	logs := &syncBuffer{}
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Meter: m, Logger: platform.NewLogger(logs, slog.LevelDebug)})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	reg, err := app.Identity.CreateAdmin(t.Context(), identity.CreateAdminInput{
		Username: "alice", Email: "alice@example.com", Password: "correct horse battery staple",
	})
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	token := issueTokens(t, app, reg.User.ID, "").AccessToken
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)

	request := func(ctx context.Context, method, path string, body any) *http.Response {
		t.Helper()
		var r io.Reader
		if body != nil {
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r = bytes.NewReader(data)
		}
		req, err := http.NewRequestWithContext(ctx, method, srv.URL+clientapi.BasePath+path, r)
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return res
	}
	done := func(method, path string, body any, want int, out any) {
		t.Helper()
		res := request(t.Context(), method, path, body)
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode != want {
			t.Fatalf("%s %s = %d, want %d", method, path, res.StatusCode, want)
		}
		if out != nil {
			if err := json.NewDecoder(res.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
	}

	var room clientapi.VoiceRoomJoin
	done(http.MethodPost, "/voice/rooms", map[string]any{"name": "Talk"}, http.StatusCreated, &room)
	done(http.MethodGet, "/instance", nil, http.StatusOK, nil)
	done(http.MethodGet, "/admin/settings", nil, http.StatusOK, nil)

	streaming := map[string]string{"my.surface": "streaming"}
	for _, tt := range []struct{ route, path string }{
		{"/api/v1/streaming", "/streaming"},
		{"/api/v1/streaming/timelines/{timeline}", "/streaming/timelines/local"},
		{"/api/v1/voice/rooms/{id}/stream", "/voice/rooms/" + room.Room.Id + "/stream?session=" + url.QueryEscape(room.Session)},
	} {
		labels := map[string]string{"http.route": tt.route, "http.request.method": "GET", "my.surface": "streaming"}
		ctx, disconnect := context.WithCancel(t.Context())
		res := request(ctx, http.MethodGet, tt.path, nil)
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
			disconnect()
			_ = res.Body.Close()
			t.Fatalf("GET %s = %d %s, want a stream", tt.path, res.StatusCode, res.Header.Get("Content-Type"))
		}
		// While the stream is open, it is one active request of the streaming surface.
		if !testkit.Eventually(t, 10*time.Second, func() bool { return m.Sum("http.server.active_requests", streaming) == 1 }) {
			t.Errorf("%s: http.server.active_requests of streaming = %v while it is open, want 1", tt.route, m.Sum("http.server.active_requests", streaming))
		}
		disconnect()
		_ = res.Body.Close()
		// When it ends, one duration of the streaming surface.
		if !testkit.Eventually(t, 10*time.Second, func() bool { return len(m.Measurements("http.server.request.duration", labels)) == 1 }) {
			t.Errorf("%s: http.server.request.duration with %v = %v, want 1 value; all: %v", tt.route, labels,
				m.Measurements("http.server.request.duration", labels), m.Measurements("http.server.request.duration", map[string]string{"http.route": tt.route}))
		}
		if got := m.Sum("http.server.active_requests", streaming); got != 0 {
			t.Errorf("%s: http.server.active_requests of streaming = %v after it ended, want 0", tt.route, got)
		}
		if got := m.Measurements("http.server.request.duration", map[string]string{"http.route": tt.route, "my.surface": "client_api"}); len(got) != 0 {
			t.Errorf("%s: measured as client_api: %v", tt.route, got)
		}
	}

	for _, tt := range []struct{ method, route, surface string }{
		{http.MethodPost, "/api/v1/voice/rooms", "client_api"},
		{http.MethodGet, "/api/v1/instance", "client_api"},
		{http.MethodGet, "/api/v1/admin/settings", "admin"},
	} {
		if got := m.Measurements("http.server.request.duration", map[string]string{"http.route": tt.route, "http.request.method": tt.method}); len(got) != 1 || got[0].Labels["my.surface"] != tt.surface {
			t.Errorf("http.server.request.duration of %s %s = %v, want one value of %s", tt.method, tt.route, got, tt.surface)
		}
	}
	if err := m.Err(); err != nil {
		t.Fatal(err)
	}

	// The access log lines carry the same surfaces.
	want := map[string]string{
		"/api/v1/streaming":                      "streaming",
		"/api/v1/streaming/timelines/{timeline}": "streaming",
		"/api/v1/voice/rooms/{id}/stream":        "streaming",
		"/api/v1/instance":                       "client_api",
		"/api/v1/admin/settings":                 "admin",
	}
	lines := map[string][]any{}
	if !testkit.Eventually(t, 10*time.Second, func() bool {
		clear(lines)
		for line := range strings.Lines(logs.String()) {
			var l map[string]any
			if err := json.Unmarshal([]byte(line), &l); err != nil {
				continue
			}
			if route, ok := l["http.route"].(string); ok && l["msg"] == "http request" {
				lines[route] = append(lines[route], l["my.surface"])
			}
		}
		for route := range want {
			if len(lines[route]) == 0 {
				return false
			}
		}
		return true
	}) {
		t.Errorf("access log lines by route = %v, want one of each of %v:\n%s", lines, want, logs.String())
	}
	for route, surface := range want {
		if got := lines[route]; len(got) != 1 || got[0] != surface {
			t.Errorf("my.surface of the access log lines of %s = %v, want [%s]", route, got, surface)
		}
	}
}
