// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/mycroblog/my/internal/interface/clientapi"
)

// streamPatterns are the client API's Server-Sent Events streams, which have the my.surface
// streaming (ADR-0055 §3).
var streamPatterns = []string{
	"GET " + clientapi.BasePath + "/streaming",
	"GET " + clientapi.BasePath + "/streaming/timelines/{timeline}",
	"GET " + clientapi.BasePath + "/voice/rooms/{id}/stream",
}

// plainRouter is a Router without HandleStream that records its patterns into a ServeMux.
type plainRouter struct {
	mux      *http.ServeMux
	patterns []string
}

func (r *plainRouter) Handle(pattern string, h http.Handler) {
	r.patterns = append(r.patterns, pattern)
	r.mux.Handle(pattern, h)
}

// streamRouter is a StreamRouter that records the patterns of Handle and HandleStream apart.
type streamRouter struct {
	plainRouter
	streams []string
}

func (r *streamRouter) HandleStream(pattern string, h http.Handler) {
	r.streams = append(r.streams, pattern)
	r.mux.Handle(pattern, h)
}

var _ clientapi.StreamRouter = (*streamRouter)(nil)

// TestRegisterSplitsTheStreams checks that Register gives a StreamRouter exactly the three
// streams through HandleStream and every other operation through Handle, and that the streams
// it registers so are served.
func TestRegisterSplitsTheStreams(t *testing.T) {
	s, _ := newServer(t)
	r := &streamRouter{plainRouter: plainRouter{mux: http.NewServeMux()}}
	s.Register(r)

	got := slices.Sorted(slices.Values(r.streams))
	want := slices.Sorted(slices.Values(streamPatterns))
	if !slices.Equal(got, want) {
		t.Errorf("HandleStream patterns = %q, want %q", got, want)
	}
	for _, p := range streamPatterns {
		if slices.Contains(r.patterns, p) {
			t.Errorf("Handle got the stream %q too", p)
		}
	}
	for _, p := range []string{"GET " + clientapi.BasePath + "/instance", "POST " + clientapi.BasePath + "/statuses", "GET " + clientapi.BasePath + "/admin/settings"} {
		if !slices.Contains(r.patterns, p) {
			t.Errorf("Handle did not get %q; it got %d patterns", p, len(r.patterns))
		}
	}

	// The streams registered through HandleStream answer with a problem of the client API, not
	// the plain-text 404 of a mux that has no handler (this Server has no voice, so its room
	// stream is a problem too).
	for _, path := range []string{"/streaming", "/streaming/timelines/local", "/voice/rooms/01a176ce-0000-7000-8000-000000000000/stream"} {
		rec := httptest.NewRecorder()
		r.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, clientapi.BasePath+path, nil))
		if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Errorf("GET %s through HandleStream = %d %s, want a problem", path, rec.Code, ct)
		}
	}
}

// TestRegisterGivesAPlainRouterTheStreamsThroughHandle checks that a Router without HandleStream
// still gets the three streams, through Handle.
func TestRegisterGivesAPlainRouterTheStreamsThroughHandle(t *testing.T) {
	s, _ := newServer(t)
	r := &plainRouter{mux: http.NewServeMux()}
	s.Register(r)
	for _, p := range streamPatterns {
		if n := len(slices.DeleteFunc(slices.Clone(r.patterns), func(q string) bool { return q != p })); n != 1 {
			t.Errorf("Handle got %q %d times, want once", p, n)
		}
	}
	if !slices.Contains(r.patterns, "GET "+clientapi.BasePath+"/instance") {
		t.Errorf("Handle did not get GET /instance")
	}
}
