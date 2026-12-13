// SPDX-License-Identifier: AGPL-3.0-only

package httpclient

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/telemetry/sysmetrics"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/pkg/testkit"
)

// slowBody is how long the server of newBodyClient waits between the headers and the body.
const slowBody = 200 * time.Millisecond

// newBodyClient returns a client measured by m and traced by tr, and the URL of a server that
// sends the headers at once and a body of size bytes slowBody later, with no Content-Length.
func newBodyClient(t *testing.T, size int, limits kernel.HTTPLimits) (*Client, *testkit.Meter, *testkit.Tracer, string) {
	t.Helper()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-time.After(slowBody):
		case <-done:
			return
		}
		_, _ = io.WriteString(w, strings.Repeat("x", size))
	}))
	t.Cleanup(func() { close(done); srv.Close() })
	m, tr := testkit.NewMeter(), testkit.NewTracer()
	exempt := netip.MustParseAddrPort(srv.Listener.Addr().String())
	c := New(Options{
		AllowHTTP: true, AnyPort: true, ExemptAddrPorts: []netip.AddrPort{exempt}, Meter: m, Tracer: tr,
		Limits: map[kernel.HTTPPurpose]kernel.HTTPLimits{kernel.HTTPPurposeImage: limits},
	})
	return c, m, tr, srv.URL
}

func durations(m *testkit.Meter) []testkit.Measurement {
	return m.Measurements(sysmetrics.HTTPClientRequestDuration.Name, nil)
}

func checkOnce(t *testing.T, m *testkit.Meter, tr *testkit.Tracer) (testkit.Measurement, testkit.RecordedSpan) {
	t.Helper()
	got, spans := durations(m), tr.Named("GET")
	if len(got) != 1 || len(spans) != 1 || !spans[0].Ended {
		t.Fatalf("durations = %v, spans = %+v, want one of each, ended", got, spans)
	}
	if err := tr.Err(); err != nil {
		t.Error(err)
	}
	if err := m.Err(); err != nil {
		t.Error(err)
	}
	return got[0], spans[0]
}

// TestDurationCoversBody checks that the span and the duration of a request last until its
// body is read, not until its headers.
func TestDurationCoversBody(t *testing.T) {
	c, m, tr, url := newBodyClient(t, 1024, kernel.HTTPLimits{MaxBodyBytes: 1 << 20, Timeout: 10 * time.Second})
	resp, err := c.Do(t.Context(), &kernel.HTTPRequest{URL: url, Purpose: kernel.HTTPPurposeImage})
	if err != nil {
		t.Fatal(err)
	}
	if got := durations(m); len(got) != 0 || tr.Named("GET")[0].Ended {
		t.Errorf("the request ended at its headers: durations = %v", got)
	}
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	d, s := checkOnce(t, m, tr)
	if d.Value < slowBody.Seconds() {
		t.Errorf("duration = %vs, want at least the %v the body took", d.Value, slowBody)
	}
	if d.Labels["error.type"] != "" || d.Labels["my.http.status_class"] != "2xx" {
		t.Errorf("duration labels = %v", d.Labels)
	}
	if s.ErrorType != "" || s.Attrs["http.response.status_code"] != "200" {
		t.Errorf("span = %+v", s)
	}
}

// TestDurationEndsAtClose checks that a body closed before its end ends the request then, as
// one that succeeded.
func TestDurationEndsAtClose(t *testing.T) {
	c, m, tr, url := newBodyClient(t, 1024, kernel.HTTPLimits{MaxBodyBytes: 1 << 20, Timeout: 10 * time.Second})
	resp, err := c.Do(t.Context(), &kernel.HTTPRequest{URL: url, Purpose: kernel.HTTPPurposeImage})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	_ = resp.Body.Close()

	d, s := checkOnce(t, m, tr)
	if d.Value >= slowBody.Seconds() || d.Labels["error.type"] != "" || s.ErrorType != "" {
		t.Errorf("duration = %+v, span = %+v, want a success that did not wait for the body", d, s)
	}
}

// TestDurationEndsAtBodyError checks that a body that fails ends the request with the error's
// type, and that reading or closing it after does not end it again.
func TestDurationEndsAtBodyError(t *testing.T) {
	c, m, tr, url := newBodyClient(t, 1024, kernel.HTTPLimits{MaxBodyBytes: 100, Timeout: 10 * time.Second})
	resp, err := c.Do(t.Context(), &kernel.HTTPRequest{URL: url, Purpose: kernel.HTTPPurposeImage})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); !errors.Is(err, kernel.ErrResponseTooLarge) {
		t.Fatalf("ReadAll = %v, want ErrResponseTooLarge", err)
	}
	_, _ = resp.Body.Read(make([]byte, 1))
	_ = resp.Body.Close()

	d, s := checkOnce(t, m, tr)
	if d.Labels["error.type"] != "response_too_large" || s.ErrorType != "response_too_large" || s.Attrs["http.response.status_code"] != "200" {
		t.Errorf("duration = %+v, span = %+v, want response_too_large", d, s)
	}
}

// TestDurationEndsAtTimeout checks that a body nobody reads ends the request at its timeout.
func TestDurationEndsAtTimeout(t *testing.T) {
	c, m, tr, url := newBodyClient(t, 1024, kernel.HTTPLimits{MaxBodyBytes: 1 << 20, Timeout: 50 * time.Millisecond})
	resp, err := c.Do(t.Context(), &kernel.HTTPRequest{URL: url, Purpose: kernel.HTTPPurposeImage})
	if err != nil {
		t.Fatal(err)
	}
	if !testkit.Eventually(t, 5*time.Second, func() bool { return len(durations(m)) == 1 }) {
		t.Fatal("the request did not end at its timeout")
	}
	_ = resp.Body.Close()

	d, s := checkOnce(t, m, tr)
	if d.Labels["error.type"] != "timeout" || s.ErrorType != "timeout" {
		t.Errorf("duration = %+v, span = %+v, want timeout", d, s)
	}
}
