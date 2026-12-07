// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_otel

package platform_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/telemetry/otel/otlptest"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// tracedConfig returns the environment of a server that records every span and sends them to a
// new otlptest.Collector, which it returns.
func tracedConfig(t *testing.T, env map[string]string) (map[string]string, *otlptest.Collector) {
	t.Helper()
	c := &otlptest.Collector{}
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", srv.URL+"/v1/traces")
	// The batches of the spans outside a request or a job leave soon, so that the test sees them.
	t.Setenv("OTEL_BSP_SCHEDULE_DELAY", "10")
	full := map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_TRACES_EXPORTER": "otlp", "MY_TRACES_SAMPLE_RATIO": "1",
	}
	for k, v := range env {
		full[k] = v
	}
	return full, c
}

// isDBOrAdapterSpan reports whether s is a span of a database query or transaction, or of an
// operation of the queue, key-value, stream, or blob adapters.
func isDBOrAdapterSpan(s otlptest.Span) bool {
	return s.Attrs["db.system.name"] != "" || s.Attrs["my.adapter"] != ""
}

// stopAndCollect stops s, closes its App, which sends the spans it still holds, and returns the
// spans that started at begin or later.
func stopAndCollect(t *testing.T, s *server, c *otlptest.Collector, begin time.Time) []otlptest.Span {
	t.Helper()
	s.stop()
	select {
	case err := <-s.done:
		s.done <- err // for the cleanup of start
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return")
	}
	if err := s.app.Close(); err != nil {
		t.Fatal(err)
	}
	var spans []otlptest.Span
	for _, sp := range c.Spans() {
		if sp.StartUnixNano >= uint64(begin.UnixNano()) {
			spans = append(spans, sp)
		}
	}
	return spans
}

// backgroundSpans serves an App with every span recorded and lets its background loops run (the
// runner's polls, the scheduler's ticks), collects the snapshot gauges, and checks the
// readiness; it returns the spans that started once the App was built, and finds the root of a
// span's trace among them.
func backgroundSpans(t *testing.T) (spans []otlptest.Span, rootOf func(otlptest.Span) otlptest.Span) {
	t.Helper()
	env, c := tracedConfig(t, map[string]string{"MY_QUEUE": "db"})
	var begin time.Time
	s := start(t, loadConfig(t, env), platform.ServeOptions{}, func(*platform.App) { begin = time.Now() })

	if _, err := s.app.MetricsSnapshot.Current(t.Context()); err != nil {
		t.Fatalf("Current: %v", err)
	}
	if resp, _ := s.do(t, http.MethodGet, platform.PathReadiness, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("GET %s = %d", platform.PathReadiness, resp.StatusCode)
	}
	// The loops run on their own: wait for a poll and a tick of the scheduler to leave.
	testkit.Eventually(t, 10*time.Second, func() bool {
		var poll, tick bool
		for _, sp := range c.Spans() {
			poll = poll || sp.Name == "my.queue.poll"
			tick = tick || sp.Name == "my.queue.schedule"
		}
		return poll && tick
	})
	spans = stopAndCollect(t, s, c, begin)

	byID := map[string]otlptest.Span{}
	for _, sp := range spans {
		byID[sp.SpanID] = sp
	}
	return spans, func(sp otlptest.Span) otlptest.Span {
		for sp.ParentSpanID != "" {
			p, ok := byID[sp.ParentSpanID]
			if !ok {
				break
			}
			sp = p
		}
		return sp
	}
}

// TestBackgroundWorkHasRootSpans checks that a poll of the runner, a tick of the scheduler, a
// collection of the snapshot gauges, and a readiness check are each a root span named after the
// work, with their queries under it (ADR-0055 §13, #3879).
func TestBackgroundWorkHasRootSpans(t *testing.T) {
	spans, rootOf := backgroundSpans(t)
	for _, work := range []string{"my.queue.poll", "my.queue.schedule", "my.metrics.collect", "my.readiness"} {
		var roots, queries int
		for _, sp := range spans {
			switch {
			case sp.Name == work && sp.ParentSpanID == "":
				roots++
			case sp.Name == work:
				t.Errorf("the span %s has a parent %s", work, sp.ParentSpanID)
			case sp.Attrs["db.system.name"] != "" && rootOf(sp).Name == work:
				queries++
			}
		}
		if roots == 0 || queries == 0 {
			t.Errorf("%s: %d root spans with %d query spans under them, want some of each", work, roots, queries)
		}
	}
	// A poll claims through the queue adapter, under the poll.
	var claims int
	for _, sp := range spans {
		if sp.Name == "queue.db claim" {
			claims++
			if rootOf(sp).Name != "my.queue.poll" {
				t.Errorf("the claim %s is not under a poll", sp.SpanID)
			}
		}
	}
	if claims == 0 {
		t.Error("no span of the queue adapter's claim")
	}
}

// TestNoDatabaseSpanWithoutAParentInTheBackground checks that, once the App is built, the work
// that the process does on its own records no database or adapter span without a parent
// (ADR-0055 §13, #3879).
func TestNoDatabaseSpanWithoutAParentInTheBackground(t *testing.T) {
	spans, _ := backgroundSpans(t)
	orphans := map[string]int{}
	for _, sp := range spans {
		if sp.ParentSpanID == "" && isDBOrAdapterSpan(sp) {
			orphans[sp.Name]++
		}
	}
	if len(orphans) > 0 {
		t.Errorf("database and adapter spans without a parent, by name: %v", orphans)
	}
}
