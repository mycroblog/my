// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/adapter/search/fake"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestRateLimitSettings checks that each rate_limit_* setting reaches the limit it names (ADR-0019 §5):
// with a value of its own for each, that many operations pass and the next one is a 429.
func TestRateLimitSettings(t *testing.T) {
	t.Parallel()
	e := newStatusesClientWith(t, map[string]string{
		"MY_VOICE": "p2p", "MY_VOICE_STUN_URLS": "stun:stun.example.org",
		"MY_RATE_LIMIT_ANONYMOUS_REQUESTS": "7",
		"MY_RATE_LIMIT_ACCOUNT_REQUESTS":   "500",
		"MY_RATE_LIMIT_POSTS":              "1",
		"MY_RATE_LIMIT_MEDIA_UPLOADS":      "2",
		"MY_RATE_LIMIT_POST_SEARCHES":      "3",
		"MY_RATE_LIMIT_REMOTE_LOOKUPS":     "4",
		"MY_RATE_LIMIT_REPORTS":            "5",
		"MY_RATE_LIMIT_EVENT_CREATIONS":    "6",
		"MY_RATE_LIMIT_EVENT_INVITATIONS":  "2",
		"MY_RATE_LIMIT_VOICE_INVITATIONS":  "3",
	}, platform.AppOptions{SearchIndex: fake.New(), Clock: testkit.NewClock(eventBoardStart)}, "alice", "u1", "u2", "u3", "u4")
	guests := []string{"u1", "u2", "u3", "u4"}

	// passes sends the operation until it is refused, and checks that want passed.
	passes := func(name string, want int, send func(i int) *http.Response) {
		t.Helper()
		for i := range want {
			if res := send(i); res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
				t.Errorf("%s %d of %d = %d", name, i+1, want, res.StatusCode)
				return
			}
		}
		if res := send(want); res.StatusCode != http.StatusTooManyRequests || res.Header.Get("Retry-After") == "" {
			t.Errorf("%s past the limit of %d = %d, Retry-After %q; want a 429", name, want, res.StatusCode, res.Header.Get("Retry-After"))
		}
	}
	post := func(path string, body map[string]any) *http.Response {
		return e.do("alice", http.MethodPost, path, body, nil)
	}

	passes("posts", 1, func(int) *http.Response {
		return post("/statuses", map[string]any{"text": "hi", "visibility": "public"})
	})
	passes("media uploads", 2, func(int) *http.Response { return uploadText(t, e) })
	passes("searches", 3, func(int) *http.Response { return e.do("alice", http.MethodGet, "/statuses/search?q=cats", nil, nil) })
	passes("remote lookups", 4, func(int) *http.Response {
		return e.do("alice", http.MethodGet, "/accounts/lookup?resolve=true&acct=bob%40remote.invalid", nil, nil)
	})
	passes("reports", 5, func(int) *http.Response {
		return post("/reports", map[string]any{"account_id": e.ids["u1"], "category": "spam"})
	})

	var ev clientapi.Event
	passes("events", 6, func(int) *http.Response {
		return e.do("alice", http.MethodPost, "/events", map[string]any{
			"title": "Games", "time_zone": "Asia/Tokyo", "starts_at": "2026-11-02T12:00:00Z", "ends_at": "2026-11-02T14:00:00Z",
		}, &ev)
	})
	passes("event invitations", 2, func(i int) *http.Response {
		return post("/events/"+ev.Id+"/invitations", map[string]any{"account_id": e.ids[guests[i]]})
	})

	var room clientapi.VoiceRoomJoin
	if res := e.do("alice", http.MethodPost, "/voice/rooms", map[string]any{"name": "Talk", "visibility": "invited"}, &room); res.StatusCode != http.StatusCreated {
		t.Fatalf("POST /voice/rooms = %d", res.StatusCode)
	}
	passes("voice invitations", 3, func(i int) *http.Response {
		return post("/voice/rooms/"+room.Room.Id+"/invitations", map[string]any{"account_id": e.ids[guests[i]]})
	})

	if got := e.do("alice", http.MethodGet, "/preferences", nil, nil).Header.Get("RateLimit-Policy"); !strings.Contains(got, "q=500;w=300") {
		t.Errorf("RateLimit-Policy of an account = %q, want q=500;w=300", got)
	}
	passes("anonymous requests", 7, func(int) *http.Response { return e.do("", http.MethodGet, "/instance", nil, nil) })
}

// uploadText uploads a file that is no media as alice: an upload counts whether or not it is accepted.
func uploadText(t *testing.T, e *statusesClient) *http.Response {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	hdr := textproto.MIMEHeader{}
	hdr.Set("Content-Disposition", `form-data; name="file"; filename="a.jpg"`)
	hdr.Set("Content-Type", "image/jpeg")
	part, err := w.CreatePart(hdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("no image"))
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, clientapi.BasePath+"/media", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+e.tokens["alice"])
	return e.spec.Serve(t, e.h, req)
}
