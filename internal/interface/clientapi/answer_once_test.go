// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"syscall"
	"testing"

	"github.com/mycroblog/my/internal/interface/clientapi"
)

// goneWriter is the response of a client that left: the status is taken and no body can be sent.
type goneWriter struct {
	header   http.Header
	statuses []int
	writes   int
}

func (w *goneWriter) Header() http.Header    { return w.header }
func (w *goneWriter) WriteHeader(status int) { w.statuses = append(w.statuses, status) }
func (w *goneWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, syscall.EPIPE
}

// TestAnswerOnceToClientThatLeft checks that an answer whose body cannot be sent is not followed
// by a second one.
func TestAnswerOnceToClientThatLeft(t *testing.T) {
	_, h := newServer(t)
	w := &goneWriter{header: http.Header{}}
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, clientapi.BasePath+"/custom_emojis", nil))
	if !slices.Equal(w.statuses, []int{http.StatusOK}) {
		t.Errorf("statuses = %v, want 200 once", w.statuses)
	}
	if w.writes != 1 {
		t.Errorf("%d writes, want the one that failed", w.writes)
	}
	if ct := w.header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want that of the answer", ct)
	}
}
