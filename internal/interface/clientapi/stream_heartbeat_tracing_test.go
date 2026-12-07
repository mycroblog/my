// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/pkg/testkit"
)

// tracedAuthenticator is a batchAuthenticator that records the span of the context of each batch
// check.
type tracedAuthenticator struct {
	*batchAuthenticator
	tr    *testkit.Tracer
	mu    sync.Mutex
	spans []string
}

func (a *tracedAuthenticator) ValidBearers(ctx context.Context, tokens []string) (map[string]bool, error) {
	a.mu.Lock()
	a.spans = append(a.spans, a.tr.LogIDs(ctx).SpanID)
	a.mu.Unlock()
	return a.batchAuthenticator.ValidBearers(ctx, tokens)
}

// TestStreamingHeartbeatIsARootSpan checks that each heartbeat check of the open streams is a
// root span of HeartbeatSpan, under which the tokens are checked, so that their queries have a
// parent (ADR-0055 §13, #3879).
func TestStreamingHeartbeatIsARootSpan(t *testing.T) {
	hub := stream.NewHub(stream.HubOptions{})
	tr := testkit.NewTracer()
	var auth *tracedAuthenticator
	e := newAuthEnv(t, func(o *clientapi.Options) {
		auth = &tracedAuthenticator{batchAuthenticator: &batchAuthenticator{fakeAuthenticator: o.Authenticator.(*fakeAuthenticator)}, tr: tr}
		o.Authenticator, o.Streams, o.StreamHeartbeat, o.Tracer = auth, hub, 20*time.Millisecond, tr
	})
	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	_, _, read := openStream(t.Context(), t, srv, "read")
	if line := readLine(t, read); line != ": connected" {
		t.Fatalf("first line = %q", line)
	}
	for range 2 {
		if line := readLine(t, read); line != ": heartbeat" {
			t.Fatalf("line = %q, want a heartbeat", line)
		}
	}

	// The checks first: the span of each was started before it.
	auth.mu.Lock()
	checks := append([]string(nil), auth.spans...)
	auth.mu.Unlock()
	heartbeats := map[string]testkit.RecordedSpan{}
	for _, s := range tr.Named(clientapi.HeartbeatSpan.Name) {
		heartbeats[s.SpanID] = s
		if s.ParentID != "" || s.Kind != clientapi.HeartbeatSpan.Kind {
			t.Errorf("heartbeat span = %+v, want a root of kind %v", s, clientapi.HeartbeatSpan.Kind)
		}
	}
	if len(checks) == 0 {
		t.Fatal("no heartbeat checked the tokens")
	}
	for _, id := range checks {
		if _, ok := heartbeats[id]; !ok {
			t.Errorf("a check of the tokens ran under the span %q, not under a heartbeat's: %+v", id, tr.Spans())
		}
	}
	if err := tr.Err(); err != nil {
		t.Error(err)
	}
}
