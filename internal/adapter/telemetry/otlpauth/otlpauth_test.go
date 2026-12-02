// SPDX-License-Identifier: AGPL-3.0-only

package otlpauth_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/telemetry/otlpauth"
	"github.com/mycroblog/my/pkg/testkit"
)

// secret is a token that no error may carry.
const secret = "s3cret-access-token"

// patience bounds a wait that only a bug makes long: a caller that should not wait for a fetch,
// or a goroutine that should return once the fetch is released.
const patience = 10 * time.Second

func tokenJSON(token string, expiresIn int) string {
	return fmt.Sprintf(`{"access_token":%q,"expires_in":%d,"token_type":"Bearer"}`, token, expiresIn)
}

// fakeMetadata is a MetadataClient whose answer to the n-th GetWithContext (from 1) is respond(ctx, n).
type fakeMetadata struct {
	notOnGCE bool
	respond  func(ctx context.Context, n int) (string, error)

	mu       sync.Mutex
	calls    int
	suffixes []string
}

func (f *fakeMetadata) OnGCEWithContext(context.Context) bool { return !f.notOnGCE }

func (f *fakeMetadata) GetWithContext(ctx context.Context, suffix string) (string, error) {
	f.mu.Lock()
	f.calls++
	n := f.calls
	f.suffixes = append(f.suffixes, suffix)
	f.mu.Unlock()
	return f.respond(ctx, n)
}

func (f *fakeMetadata) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// numbered answers the n-th fetch with the token tok-n, which lives for life.
func numbered(life time.Duration) func(context.Context, int) (string, error) {
	return func(_ context.Context, n int) (string, error) {
		return tokenJSON(fmt.Sprintf("tok-%d", n), int(life/time.Second)), nil
	}
}

// gate holds the fetches that wait on it until it is released, and tells when one has entered.
type gate struct {
	entered chan context.Context
	release chan struct{}
}

func newGate() *gate {
	return &gate{entered: make(chan context.Context, 16), release: make(chan struct{})}
}

func (g *gate) hold(ctx context.Context) {
	g.entered <- ctx
	<-g.release
}

func (g *gate) waitEntered(t *testing.T) context.Context {
	t.Helper()
	select {
	case ctx := <-g.entered:
		return ctx
	case <-time.After(patience):
		t.Fatal("no fetch started")
		return nil
	}
}

type result struct {
	token string
	err   error
}

func tokenAsync(g *otlpauth.GoogleToken, ctx context.Context) <-chan result {
	ch := make(chan result, 1)
	go func() {
		tok, err := g.Token(ctx)
		ch <- result{tok, err}
	}()
	return ch
}

func receive(t *testing.T, ch <-chan result) result {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(patience):
		t.Fatal("Token did not return")
		return result{}
	}
}

func newClock() *testkit.Clock { return testkit.NewClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) }

func wantToken(t *testing.T, g *otlpauth.GoogleToken, want string) {
	t.Helper()
	got, err := g.Token(t.Context())
	if err != nil || got != want {
		t.Fatalf("Token = %q, %v; want %q", got, err, want)
	}
}

// TestTokenIsCachedUntilItsRefreshPoint checks that the token is fetched from TokenPath once,
// served from the cache until less than RefreshMargin of its life remains, and fetched again past
// that point, before it expires.
func TestTokenIsCachedUntilItsRefreshPoint(t *testing.T) {
	t.Parallel()
	clock := newClock()
	md := &fakeMetadata{respond: numbered(time.Hour)}
	g := otlpauth.NewGoogleToken(md, clock.Now)

	wantToken(t, g, "tok-1")
	wantToken(t, g, "tok-1")
	clock.Advance(time.Hour - otlpauth.RefreshMargin - time.Second)
	wantToken(t, g, "tok-1")
	if n := md.Calls(); n != 1 {
		t.Fatalf("%d fetches before the refresh point, want 1", n)
	}
	clock.Advance(2 * time.Second)
	wantToken(t, g, "tok-2")
	if n := md.Calls(); n != 2 {
		t.Errorf("%d fetches past the refresh point, want 2", n)
	}
	for _, s := range md.suffixes {
		if s != otlpauth.TokenPath {
			t.Errorf("fetched %q, want %q", s, otlpauth.TokenPath)
		}
	}
}

// TestShortLivedTokenIsRefreshedAtHalfItsLife checks that a token that lives less than twice
// RefreshMargin is fetched again at half its life.
func TestShortLivedTokenIsRefreshedAtHalfItsLife(t *testing.T) {
	t.Parallel()
	clock := newClock()
	md := &fakeMetadata{respond: numbered(100 * time.Second)}
	g := otlpauth.NewGoogleToken(md, clock.Now)

	wantToken(t, g, "tok-1")
	clock.Advance(49 * time.Second)
	wantToken(t, g, "tok-1")
	clock.Advance(2 * time.Second)
	wantToken(t, g, "tok-2")
	if n := md.Calls(); n != 2 {
		t.Errorf("%d fetches, want 2", n)
	}
}

// TestConcurrentCallersCauseOneFetch checks that callers with no token, at the same time, share
// one fetch.
func TestConcurrentCallersCauseOneFetch(t *testing.T) {
	t.Parallel()
	gt := newGate()
	md := &fakeMetadata{respond: func(ctx context.Context, n int) (string, error) {
		gt.hold(ctx)
		return tokenJSON(fmt.Sprintf("tok-%d", n), 3600), nil
	}}
	g := otlpauth.NewGoogleToken(md, newClock().Now)

	results := make([]<-chan result, 20)
	for i := range results {
		results[i] = tokenAsync(g, t.Context())
	}
	gt.waitEntered(t)
	close(gt.release)
	for _, ch := range results {
		if r := receive(t, ch); r.err != nil || r.token != "tok-1" {
			t.Errorf("Token = %q, %v; want tok-1", r.token, r.err)
		}
	}
	if n := md.Calls(); n != 1 {
		t.Errorf("%d fetches, want 1", n)
	}
}

// TestRefreshServesTheOldTokenMeanwhile checks that past the refresh point one caller fetches
// while the others get the old token at once, without a second fetch.
func TestRefreshServesTheOldTokenMeanwhile(t *testing.T) {
	t.Parallel()
	clock := newClock()
	gt := newGate()
	md := &fakeMetadata{respond: func(ctx context.Context, n int) (string, error) {
		if n == 2 {
			gt.hold(ctx)
		}
		return tokenJSON(fmt.Sprintf("tok-%d", n), 3600), nil
	}}
	g := otlpauth.NewGoogleToken(md, clock.Now)
	wantToken(t, g, "tok-1")
	clock.Advance(time.Hour - otlpauth.RefreshMargin + time.Second)

	fetcher := tokenAsync(g, t.Context())
	gt.waitEntered(t)
	for range 5 {
		if r := receive(t, tokenAsync(g, t.Context())); r.err != nil || r.token != "tok-1" {
			t.Errorf("Token during the refresh = %q, %v; want the old tok-1", r.token, r.err)
		}
	}
	if n := md.Calls(); n != 2 {
		t.Errorf("%d fetches during the refresh, want 2", n)
	}
	close(gt.release)
	if r := receive(t, fetcher); r.err != nil || r.token != "tok-2" {
		t.Errorf("the fetching caller's Token = %q, %v; want tok-2", r.token, r.err)
	}
	wantToken(t, g, "tok-2")
	if n := md.Calls(); n != 2 {
		t.Errorf("%d fetches, want 2", n)
	}
}

// TestCallersWithoutAUsableTokenShareTheFetchError checks that callers whose token is within 10
// seconds of its expiry get no token but the error of the fetch, and that a caller whose context
// ends while it waits for the fetch in flight returns.
func TestCallersWithoutAUsableTokenShareTheFetchError(t *testing.T) {
	t.Parallel()
	clock := newClock()
	gt := newGate()
	md := &fakeMetadata{respond: func(ctx context.Context, n int) (string, error) {
		switch n {
		case 1:
			return tokenJSON(secret, 3600), nil
		case 2:
			gt.hold(ctx)
		}
		return "", errors.New("metadata server unavailable")
	}}
	g := otlpauth.NewGoogleToken(md, clock.Now)
	wantToken(t, g, secret)
	clock.Advance(time.Hour - 5*time.Second)

	first := tokenAsync(g, t.Context())
	gt.waitEntered(t)
	second := tokenAsync(g, t.Context())
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if r := receive(t, tokenAsync(g, cancelled)); r.err == nil || r.token != "" {
		t.Errorf("Token with an ended context during the fetch = %q, %v; want an error", r.token, r.err)
	}
	close(gt.release)
	for _, ch := range []<-chan result{first, second} {
		r := receive(t, ch)
		if r.err == nil || r.token != "" {
			t.Errorf("Token = %q, %v; want the fetch's error and no token", r.token, r.err)
		}
		if r.err != nil && strings.Contains(r.err.Error(), secret) {
			t.Errorf("the error carries the token: %v", r.err)
		}
	}
}

// TestFailedRefreshKeepsTheOldTokenAndWaits checks that a failed refresh with a still-usable old
// token returns the old token, and that the next fetch comes no sooner than 10 seconds later.
func TestFailedRefreshKeepsTheOldTokenAndWaits(t *testing.T) {
	t.Parallel()
	clock := newClock()
	var down atomic.Bool
	md := &fakeMetadata{respond: func(_ context.Context, n int) (string, error) {
		if down.Load() {
			return "", errors.New("metadata server unavailable")
		}
		return tokenJSON(fmt.Sprintf("tok-%d", n), 3600), nil
	}}
	g := otlpauth.NewGoogleToken(md, clock.Now)
	wantToken(t, g, "tok-1")

	down.Store(true)
	clock.Advance(time.Hour - otlpauth.RefreshMargin + time.Second)
	wantToken(t, g, "tok-1")
	if n := md.Calls(); n != 2 {
		t.Fatalf("%d fetches past the refresh point, want 2", n)
	}
	clock.Advance(9 * time.Second)
	wantToken(t, g, "tok-1")
	if n := md.Calls(); n != 2 {
		t.Errorf("%d fetches 9s after a failed one, want no new one", n)
	}
	clock.Advance(2 * time.Second)
	wantToken(t, g, "tok-1")
	if n := md.Calls(); n != 3 {
		t.Errorf("%d fetches 11s after a failed one, want 3", n)
	}
	down.Store(false)
	clock.Advance(11 * time.Second)
	wantToken(t, g, "tok-4")
}

// TestFetchIsNotCancelledByTheCaller checks that the fetch runs under a deadline of its own, at
// most 10 seconds away, that the end of the caller's context does not cancel, and that its token
// is kept.
func TestFetchIsNotCancelledByTheCaller(t *testing.T) {
	t.Parallel()
	gt := newGate()
	md := &fakeMetadata{respond: func(ctx context.Context, n int) (string, error) {
		gt.hold(ctx)
		return tokenJSON(fmt.Sprintf("tok-%d", n), 3600), nil
	}}
	g := otlpauth.NewGoogleToken(md, newClock().Now)

	ctx, cancel := context.WithCancel(t.Context())
	caller := tokenAsync(g, ctx)
	fetchCtx := gt.waitEntered(t)
	cancel()
	if err := fetchCtx.Err(); err != nil {
		t.Errorf("the fetch's context ended with the caller's: %v", err)
	}
	if deadline, ok := fetchCtx.Deadline(); !ok || time.Until(deadline) > 10*time.Second {
		t.Errorf("the fetch's deadline = %v, %v; want one at most 10s away", deadline, ok)
	}
	close(gt.release)
	receive(t, caller)
	wantToken(t, g, "tok-1")
	if n := md.Calls(); n != 1 {
		t.Errorf("%d fetches, want 1", n)
	}
}

// TestTokenRefusesBadResponses checks the responses of the metadata server that are not a usable
// Bearer token, and that the error of none of them carries the token.
func TestTokenRefusesBadResponses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, body string }{
		{"not JSON", secret},
		{"truncated JSON", `{"access_token":"` + secret + `","expires_in":`},
		{"an empty access_token", `{"access_token":"","expires_in":3600,"token_type":"Bearer"}`},
		{"no expires_in", `{"access_token":"` + secret + `","token_type":"Bearer"}`},
		{"expires_in 10", `{"access_token":"` + secret + `","expires_in":10,"token_type":"Bearer"}`},
		{"a negative expires_in", `{"access_token":"` + secret + `","expires_in":-5,"token_type":"Bearer"}`},
		{"another token_type", `{"access_token":"` + secret + `","expires_in":3600,"token_type":"MAC"}`},
		{"no token_type", `{"access_token":"` + secret + `","expires_in":3600}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			md := &fakeMetadata{respond: func(context.Context, int) (string, error) { return tc.body, nil }}
			tok, err := otlpauth.NewGoogleToken(md, newClock().Now).Token(t.Context())
			if err == nil || tok != "" {
				t.Fatalf("Token = %q, %v; want an error", tok, err)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("the error carries the token: %v", err)
			}
		})
	}
	t.Run("expires_in 11 is usable", func(t *testing.T) {
		t.Parallel()
		md := &fakeMetadata{respond: func(context.Context, int) (string, error) { return tokenJSON(secret, 11), nil }}
		wantToken(t, otlpauth.NewGoogleToken(md, newClock().Now), secret)
	})
}

// headerRecorder is an OTLP receiver that keeps the Authorization header of each request.
type headerRecorder struct {
	mu   sync.Mutex
	auth []string
	keep []string
}

func (h *headerRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	h.auth = append(h.auth, r.Header.Get("Authorization"))
	h.keep = append(h.keep, r.Header.Get("X-Keep"))
	h.mu.Unlock()
	_, _ = io.Copy(io.Discard, r.Body)
}

func (h *headerRecorder) requests() (auth, keep []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.auth...), append([]string(nil), h.keep...)
}

type tokenFunc func(context.Context) (string, error)

func (f tokenFunc) Token(ctx context.Context) (string, error) { return f(ctx) }

// countingTransport counts the requests that reach it.
type countingTransport struct {
	n    atomic.Int32
	base http.RoundTripper
}

func (c *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return c.base.RoundTrip(r)
}

// closeRecorder is a request body that tells whether it was closed.
type closeRecorder struct {
	io.Reader
	closed atomic.Bool
}

func (c *closeRecorder) Close() error { c.closed.Store(true); return nil }

func post(t *testing.T, c *http.Client, url string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader("export"))
	req.Header.Set("X-Keep", "kept")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if req.Header.Get("Authorization") != "" {
		t.Error("the transport changed the caller's request")
	}
}

// TestTransportAddsTheBearerToken checks that the transport sends the request with the source's
// token, through Base or http.DefaultTransport, and leaves the caller's request as it is.
func TestTransportAddsTheBearerToken(t *testing.T) {
	t.Parallel()
	rec := &headerRecorder{}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	source := tokenFunc(func(context.Context) (string, error) { return "tok", nil })

	post(t, &http.Client{Transport: &otlpauth.Transport{Source: source}}, srv.URL)
	base := &countingTransport{base: http.DefaultTransport}
	post(t, &http.Client{Transport: &otlpauth.Transport{Source: source, Base: base}}, srv.URL)
	if base.n.Load() != 1 {
		t.Errorf("Base carried %d requests, want 1", base.n.Load())
	}
	auth, keep := rec.requests()
	if len(auth) != 2 {
		t.Fatalf("the receiver got %d requests, want 2", len(auth))
	}
	for i := range auth {
		if auth[i] != "Bearer tok" || keep[i] != "kept" {
			t.Errorf("request %d has Authorization %q and X-Keep %q, want Bearer tok and kept", i, auth[i], keep[i])
		}
	}
}

// TestTransportWithoutATokenSendsNothing checks that with no token the transport returns the
// source's error, closes the request body, and sends nothing.
func TestTransportWithoutATokenSendsNothing(t *testing.T) {
	t.Parallel()
	rec := &headerRecorder{}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	errNoToken := errors.New("no token")
	base := &countingTransport{base: http.DefaultTransport}
	tr := &otlpauth.Transport{Source: tokenFunc(func(context.Context) (string, error) { return "", errNoToken }), Base: base}

	body := &closeRecorder{Reader: strings.NewReader("export")}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL, body)
	resp, err := tr.RoundTrip(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, errNoToken) || resp != nil {
		t.Errorf("RoundTrip = %v, %v; want the source's error and no response", resp, err)
	}
	if !body.closed.Load() {
		t.Error("the request body was not closed")
	}
	if auth, _ := rec.requests(); len(auth) != 0 || base.n.Load() != 0 {
		t.Errorf("sent %d requests (%d through Base), want none", len(auth), base.n.Load())
	}
}

// TestNewGoogleClientOutsideGoogleCloud checks that the client is refused when the metadata
// server is not there, before any fetch.
func TestNewGoogleClientOutsideGoogleCloud(t *testing.T) {
	t.Parallel()
	md := &fakeMetadata{notOnGCE: true, respond: numbered(time.Hour)}
	c, err := otlpauth.NewGoogleClient(t.Context(), otlpauth.GoogleOptions{Metadata: md})
	if err == nil || c != nil || !strings.Contains(err.Error(), "otlp_auth google") {
		t.Fatalf("NewGoogleClient = %v, %v; want an error naming otlp_auth google", c, err)
	}
	if n := md.Calls(); n != 0 {
		t.Errorf("%d fetches, want none", n)
	}
}

// TestNewGoogleClientFailsWithoutAFirstToken checks that the client is refused when its first
// fetch fails, with an error that does not carry the token.
func TestNewGoogleClientFailsWithoutAFirstToken(t *testing.T) {
	t.Parallel()
	for name, respond := range map[string]func(context.Context, int) (string, error){
		"the fetch fails":  func(context.Context, int) (string, error) { return "", errors.New("unavailable") },
		"a bad expires_in": func(context.Context, int) (string, error) { return tokenJSON(secret, 5), nil },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			md := &fakeMetadata{respond: respond}
			c, err := otlpauth.NewGoogleClient(t.Context(), otlpauth.GoogleOptions{Metadata: md})
			if err == nil || c != nil {
				t.Fatalf("NewGoogleClient = %v, %v; want an error", c, err)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("the error carries the token: %v", err)
			}
			if n := md.Calls(); n != 1 {
				t.Errorf("%d fetches, want 1", n)
			}
		})
	}
}

// TestNewGoogleClientRefreshesTheToken checks that the client's requests carry the first token,
// fetched by NewGoogleClient, through Base, and the next token once past the refresh point of the
// injected clock.
func TestNewGoogleClientRefreshesTheToken(t *testing.T) {
	t.Parallel()
	rec := &headerRecorder{}
	srv := httptest.NewServer(rec)
	defer srv.Close()
	clock := newClock()
	md := &fakeMetadata{respond: numbered(time.Hour)}
	base := &countingTransport{base: http.DefaultTransport}
	c, err := otlpauth.NewGoogleClient(t.Context(), otlpauth.GoogleOptions{Metadata: md, Now: clock.Now, Base: base})
	if err != nil {
		t.Fatal(err)
	}
	if n := md.Calls(); n != 1 {
		t.Errorf("%d fetches by NewGoogleClient, want 1", n)
	}
	if c.Timeout != otlpauth.ExportTimeout {
		t.Errorf("Timeout = %v, want %v", c.Timeout, otlpauth.ExportTimeout)
	}
	post(t, c, srv.URL)
	post(t, c, srv.URL)
	clock.Advance(time.Hour - otlpauth.RefreshMargin + time.Second)
	post(t, c, srv.URL)
	auth, _ := rec.requests()
	if want := []string{"Bearer tok-1", "Bearer tok-1", "Bearer tok-2"}; strings.Join(auth, ",") != strings.Join(want, ",") {
		t.Errorf("Authorization = %q, want %q", auth, want)
	}
	if base.n.Load() != 3 {
		t.Errorf("Base carried %d requests, want 3", base.n.Load())
	}
}

// TestNewGoogleClientFromGCEMetadataHost checks the default metadata client: it asks the server
// that GCE_METADATA_HOST names for the token at TokenPath, as the metadata server's client.
func TestNewGoogleClientFromGCEMetadataHost(t *testing.T) {
	var mu sync.Mutex
	var paths, flavors []string
	md := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		flavors = append(flavors, r.Header.Get("Metadata-Flavor"))
		mu.Unlock()
		w.Header().Set("Metadata-Flavor", "Google")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, tokenJSON("from-metadata-host", 3600))
	}))
	defer md.Close()
	t.Setenv("GCE_METADATA_HOST", md.Listener.Addr().(*net.TCPAddr).String())
	rec := &headerRecorder{}
	srv := httptest.NewServer(rec)
	defer srv.Close()

	c, err := otlpauth.NewGoogleClient(t.Context(), otlpauth.GoogleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	post(t, c, srv.URL)
	if auth, _ := rec.requests(); len(auth) != 1 || auth[0] != "Bearer from-metadata-host" {
		t.Errorf("Authorization = %q, want Bearer from-metadata-host", auth)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(paths) != 1 || paths[0] != "/computeMetadata/v1/"+otlpauth.TokenPath || flavors[0] != "Google" {
		t.Errorf("the metadata server got %q with Metadata-Flavor %q, want one request for %s", paths, flavors, otlpauth.TokenPath)
	}
}
