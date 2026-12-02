// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_otel

package platform

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mycroblog/my/internal/adapter/telemetry/otel/otlptest"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/platform/config"
	"github.com/mycroblog/my/pkg/testkit/sqlitetest"
)

const metadataToken = "metadata-token-of-the-service-account" //nolint:gosec // G101: a made-up token of the test

// fakeMetadataServer stands in for Google Cloud's metadata server through GCE_METADATA_HOST,
// answers every request with body, and counts the requests.
func fakeMetadataServer(t *testing.T, body string) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.Header().Set("Metadata-Flavor", "Google")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("GCE_METADATA_HOST", srv.Listener.Addr().(*net.TCPAddr).String())
	return &n
}

// otlpReceiver takes the traces, logs and metrics of the OTLP exporters on one server, and keeps
// the Authorization header of each request by path.
type otlpReceiver struct {
	spans *otlptest.Collector
	logs  *otlptest.LogCollector

	mu   sync.Mutex
	auth map[string][]string
}

func newOTLPReceiver(t *testing.T) *otlpReceiver {
	t.Helper()
	r := &otlpReceiver{spans: &otlptest.Collector{}, logs: &otlptest.LogCollector{}, auth: map[string][]string{}}
	mux := http.NewServeMux()
	mux.Handle("/v1/traces", r.spans)
	mux.Handle("/v1/logs", r.logs)
	mux.HandleFunc("/v1/metrics", func(_ http.ResponseWriter, req *http.Request) { _, _ = io.Copy(io.Discard, req.Body) })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.auth[req.URL.Path] = append(r.auth[req.URL.Path], req.Header.Get("Authorization"))
		r.mu.Unlock()
		mux.ServeHTTP(w, req)
	}))
	t.Cleanup(srv.Close)
	for _, signal := range []string{"TRACES", "LOGS", "METRICS"} {
		t.Setenv("OTEL_EXPORTER_OTLP_"+signal+"_ENDPOINT", srv.URL+"/v1/"+strings.ToLower(signal))
	}
	return r
}

func (r *otlpReceiver) authorizations() map[string][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string][]string, len(r.auth))
	for k, v := range r.auth {
		out[k] = append([]string(nil), v...)
	}
	return out
}

// allOTLPExporters turns on every OTLP exporter: traces, metrics, logs and error reports.
var allOTLPExporters = map[string]string{
	"MY_TRACES_EXPORTER": "otlp", "MY_TRACES_SAMPLE_RATIO": "1", "MY_TRACES_FLUSH": "unit",
	"MY_METRICS_EXPORTER": "otlp", "MY_LOGS_EXPORTER": config.LogsOTLP, "MY_ERRORS_EXPORTER": "otlp",
}

func withEnv(base map[string]string, kv ...string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i]] = kv[i+1]
	}
	return out
}

// newOTLPAuthApp is newTracedApp that returns the error of NewApp.
func newOTLPAuthApp(t *testing.T, env map[string]string) (*App, *bytes.Buffer, error) {
	t.Helper()
	kek := make([]byte, 32)
	_, _ = rand.Read(kek)
	full := withEnv(env, "MY_HOST", "example.test", "MY_KEK", base64.StdEncoding.EncodeToString(kek),
		"MY_BLOB_FS_DIR", t.TempDir(), "MY_DATABASE_URL", sqlitetest.NewFile(t))
	cfg, _, err := config.Load(config.Source{LookupEnv: func(k string) (string, bool) { v, ok := full[k]; return v, ok }})
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	a, err := NewApp(t.Context(), cfg, AppOptions{Logger: NewLogger(&logs, slog.LevelInfo)})
	if err == nil {
		t.Cleanup(func() { _ = a.Close() })
	}
	return a, &logs, err
}

// exportEverySignal makes the App export a span, a log record, an error report and the metrics,
// and closes it so that they are all sent.
func exportEverySignal(t *testing.T, env map[string]string) *bytes.Buffer {
	t.Helper()
	a, logs := newTracedApp(t, env, func(context.Context, queue.Job) queue.Result { return queue.Done() })
	post(t, a.Handler(), "192.0.2.10:4000")
	if n, err := a.Runner.Drain(t.Context()); err != nil || n != 1 {
		t.Fatalf("Drain = %d, %v", n, err)
	}
	a.ErrorReporter.Report(t.Context(), kernel.NewErrorEvent(errors.New("boom"), "job.type"))
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	return logs
}

// checkEverySignalArrived checks that the receiver got spans, log records, an error report, and
// metrics, each carrying the Authorization header want.
func checkEverySignalArrived(t *testing.T, r *otlpReceiver, want string) {
	t.Helper()
	if len(r.spans.Spans()) == 0 {
		t.Error("the receiver got no span")
	}
	var lines, reports int
	for _, l := range r.logs.Logs() {
		if l.EventName == "exception" {
			reports++
		} else {
			lines++
		}
	}
	if lines == 0 || reports == 0 {
		t.Errorf("the receiver got %d log records and %d error reports, want some of each", lines, reports)
	}
	auth := r.authorizations()
	for _, path := range []string{"/v1/traces", "/v1/logs", "/v1/metrics"} {
		if len(auth[path]) == 0 {
			t.Errorf("the receiver got no request on %s", path)
		}
		for _, got := range auth[path] {
			if got != want {
				t.Errorf("a request on %s has Authorization %q, want %q", path, got, want)
			}
		}
	}
}

// TestOTLPAuthGoogleOnEverySignal checks ADR-0055 §21 with otlp_auth = google: the spans, log
// records, error reports and metrics reach the receiver with the token of the metadata server as
// a Bearer, from one fetch shared by every exporter, and the token is in no log line.
func TestOTLPAuthGoogleOnEverySignal(t *testing.T) {
	metadata := fakeMetadataServer(t, fmt.Sprintf(`{"access_token":%q,"expires_in":3600,"token_type":"Bearer"}`, metadataToken))
	r := newOTLPReceiver(t)
	logs := exportEverySignal(t, withEnv(allOTLPExporters, "MY_OTLP_AUTH", config.OTLPAuthGoogle))

	checkEverySignalArrived(t, r, "Bearer "+metadataToken)
	if n := metadata.Load(); n != 1 {
		t.Errorf("the metadata server got %d requests, want 1", n)
	}
	if strings.Contains(logs.String(), metadataToken) {
		t.Errorf("a log line carries the token:\n%s", logs)
	}
}

// TestOTLPAuthNoneSendsNoCredentials checks that with otlp_auth = none (the default) every
// signal reaches the receiver without an Authorization header, and the metadata server is never
// contacted.
func TestOTLPAuthNoneSendsNoCredentials(t *testing.T) {
	metadata := fakeMetadataServer(t, `{"access_token":"unused","expires_in":3600,"token_type":"Bearer"}`)
	r := newOTLPReceiver(t)
	exportEverySignal(t, allOTLPExporters)

	checkEverySignalArrived(t, r, "")
	if n := metadata.Load(); n != 0 {
		t.Errorf("the metadata server got %d requests, want none", n)
	}
}

// TestOTLPAuthGoogleWithoutOTLPExporters checks that otlp_auth = google with no OTLP exporter
// starts without contacting the metadata server.
func TestOTLPAuthGoogleWithoutOTLPExporters(t *testing.T) {
	metadata := fakeMetadataServer(t, `{"access_token":"unused","expires_in":3600,"token_type":"Bearer"}`)
	if _, _, err := newOTLPAuthApp(t, map[string]string{"MY_OTLP_AUTH": config.OTLPAuthGoogle}); err != nil {
		t.Fatal(err)
	}
	if n := metadata.Load(); n != 0 {
		t.Errorf("the metadata server got %d requests, want none", n)
	}
}

// TestOTLPAuthGoogleFailsTheStart checks that with otlp_auth = google and an OTLP exporter the
// server does not start without a token from the metadata server, and that neither the error nor
// the log carries the token of a refused response.
func TestOTLPAuthGoogleFailsTheStart(t *testing.T) {
	newOTLPReceiver(t)
	for _, exporter := range []string{"MY_TRACES_EXPORTER", "MY_METRICS_EXPORTER", "MY_LOGS_EXPORTER", "MY_ERRORS_EXPORTER"} {
		env := map[string]string{"MY_OTLP_AUTH": config.OTLPAuthGoogle, exporter: "otlp"}
		t.Run("no metadata server, "+exporter, func(t *testing.T) {
			down := httptest.NewServer(http.NotFoundHandler())
			host := down.Listener.Addr().String()
			down.Close()
			t.Setenv("GCE_METADATA_HOST", host)
			if a, _, err := newOTLPAuthApp(t, env); err == nil {
				t.Errorf("NewApp = %v, want an error", a)
			}
		})
		t.Run("a refused token, "+exporter, func(t *testing.T) {
			metadata := fakeMetadataServer(t, fmt.Sprintf(`{"access_token":%q,"expires_in":3600,"token_type":"MAC"}`, metadataToken))
			a, logs, err := newOTLPAuthApp(t, env)
			if err == nil {
				t.Fatalf("NewApp = %v, want an error", a)
			}
			if strings.Contains(err.Error(), metadataToken) || strings.Contains(logs.String(), metadataToken) {
				t.Errorf("the error or the log carries the token: %v\n%s", err, logs)
			}
			if metadata.Load() == 0 {
				t.Error("the metadata server got no request")
			}
		})
	}
}
