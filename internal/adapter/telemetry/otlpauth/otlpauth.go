// SPDX-License-Identifier: AGPL-3.0-only

// Package otlpauth authenticates the OTLP exports to their receiver (otlp_auth, ADR-0055 §21).
// With otlp_auth = google every OTLP/HTTP exporter (metrics, traces, logs, and the error reports)
// sends through one *http.Client whose transport adds the access token of the service account of
// the process, taken from Google Cloud's metadata server and fetched again before it expires.
//
// It imports no OpenTelemetry package, so that both internal/adapter/telemetry/otel and
// internal/adapter/errorreport/otlp hand its client to their exporters (WithHTTPClient). The
// token never appears in an error or a log line.
package otlpauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/compute/metadata"
)

// TokenPath is the path of the service account's access token under the metadata server's
// /computeMetadata/v1/.
const TokenPath = "instance/service-accounts/default/token"

// RefreshMargin is how long before a token expires that the next request fetches a new one: the
// margin of Google's own auth libraries, under the shortest time that the metadata server keeps a
// token cached (4 minutes). A token that lives less than twice the margin is fetched again at
// half its life instead.
const RefreshMargin = 225 * time.Second

// expirySkew is how long before its expiry that a token is no longer sent, to cover the time
// the request takes to reach the receiver.
const expirySkew = 10 * time.Second

// retryAfter is how long after a failed refresh, while the old token is still usable, that the
// next request tries again: an outage of the metadata server does not make every request wait
// on it.
const retryAfter = 10 * time.Second

// fetchTimeout bounds a fetch of the token from the metadata server.
const fetchTimeout = 10 * time.Second

// ExportTimeout bounds an export request of a client of NewGoogleClient, the default timeout of
// the OTLP exporters, which they apply only to the client they build themselves.
const ExportTimeout = 10 * time.Second

// MetadataClient is the part of *metadata.Client that GoogleToken and NewGoogleClient use.
type MetadataClient interface {
	OnGCEWithContext(ctx context.Context) bool
	GetWithContext(ctx context.Context, suffix string) (string, error)
}

var _ MetadataClient = (*metadata.Client)(nil)

// GoogleToken caches the access token of the service account from the metadata server. Token
// returns the cached token while more than RefreshMargin of its life remains. After that, one
// caller fetches a new token while the others keep the old one until it expires, and wait for
// the fetch only once it has; concurrent callers never fetch more than one token at a time. It
// is safe for concurrent use.
type GoogleToken struct {
	md  MetadataClient
	now func() time.Time

	mu        sync.Mutex
	token     string
	refreshAt time.Time // the first moment a new token is fetched
	expiresAt time.Time // the last moment the token is sent
	retryAt   time.Time // after a failed refresh, the first moment to try again
	inflight  *fetch
}

// fetch is a fetch of the token in progress; err is set before done is closed.
type fetch struct {
	done chan struct{}
	err  error
}

// NewGoogleToken returns a GoogleToken that fetches from md. now is the clock, time.Now when
// nil.
func NewGoogleToken(md MetadataClient, now func() time.Time) *GoogleToken {
	if now == nil {
		now = time.Now
	}
	return &GoogleToken{md: md, now: now}
}

// Token returns a usable access token, fetching a new one when the cached one is within
// RefreshMargin of its expiry. It fails when there is no usable token and the fetch fails, or
// when ctx ends while it waits for another caller's fetch.
func (g *GoogleToken) Token(ctx context.Context) (string, error) {
	for {
		g.mu.Lock()
		now := g.now()
		usable := g.token != "" && now.Before(g.expiresAt)
		if usable && (now.Before(g.refreshAt) || now.Before(g.retryAt)) {
			tok := g.token
			g.mu.Unlock()
			return tok, nil
		}
		if f := g.inflight; f != nil {
			tok := g.token
			g.mu.Unlock()
			if usable {
				return tok, nil
			}
			select {
			case <-f.done:
				if f.err != nil {
					return "", f.err
				}
				continue
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		f := &fetch{done: make(chan struct{})}
		g.inflight = f
		g.mu.Unlock()

		tok, lifetime, err := g.fetch(ctx)

		g.mu.Lock()
		at := g.now()
		if err == nil {
			wait := max(lifetime-RefreshMargin, lifetime/2)
			g.token, g.refreshAt, g.expiresAt, g.retryAt = tok, at.Add(wait), at.Add(lifetime-expirySkew), time.Time{}
		} else {
			g.retryAt = at.Add(retryAfter)
		}
		f.err = err
		g.inflight = nil
		close(f.done)
		usable = g.token != "" && at.Before(g.expiresAt)
		tok = g.token
		g.mu.Unlock()
		if err != nil && !usable {
			return "", err
		}
		return tok, nil
	}
}

// tokenResponse is the body of the metadata server's token.
type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

// fetch reads a new token and how long it lives. The fetch outlives the caller's cancellation,
// since other callers may wait for it, and is bounded by fetchTimeout. Its errors never carry
// the body of a successful response, which holds the token.
func (g *GoogleToken) fetch(ctx context.Context) (string, time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fetchTimeout)
	defer cancel()
	body, err := g.md.GetWithContext(ctx, TokenPath)
	if err != nil {
		return "", 0, fmt.Errorf("otlp_auth google: the access token from the metadata server: %w", err)
	}
	var r tokenResponse
	if json.Unmarshal([]byte(body), &r) != nil {
		return "", 0, errors.New("otlp_auth google: the metadata server's access token is not JSON")
	}
	if strings.TrimSpace(r.AccessToken) == "" || r.ExpiresIn <= 0 {
		return "", 0, errors.New("otlp_auth google: the metadata server returned no access token or no expiry")
	}
	if r.TokenType != "" && !strings.EqualFold(r.TokenType, "Bearer") {
		return "", 0, fmt.Errorf("otlp_auth google: the metadata server's token is of type %q, not Bearer", r.TokenType)
	}
	lifetime := time.Duration(r.ExpiresIn) * time.Second
	if lifetime <= expirySkew {
		return "", 0, fmt.Errorf("otlp_auth google: the metadata server's access token expires in %s", lifetime)
	}
	return strings.TrimSpace(r.AccessToken), lifetime, nil
}

// TokenSource gives the token of each request.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Transport is an http.RoundTripper that adds `Authorization: Bearer <token>` from Source to
// every request, through Base (http.DefaultTransport when nil).
type Transport struct {
	Source TokenSource
	Base   http.RoundTripper
}

// RoundTrip implements http.RoundTripper. It leaves req as it is, and fails without sending when
// there is no token.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	tok, err := t.Source.Token(req.Context())
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+tok)
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(r)
}

// GoogleOptions configure NewGoogleClient.
type GoogleOptions struct {
	// Metadata is the metadata server's client; the default is metadata.NewClient(nil), which
	// honours GCE_METADATA_HOST.
	Metadata MetadataClient
	// Now is the clock of the token's expiry; the default is time.Now.
	Now func() time.Time
	// Base is the transport under the token; the default is a clone of http.DefaultTransport.
	Base http.RoundTripper
}

// NewGoogleClient returns the HTTP client of the OTLP exporters with otlp_auth = google, whose
// requests carry the service account's access token, bounded by ExportTimeout. It fetches the
// first token at once, and fails when the process is not on Google Cloud (no metadata server)
// or that fetch fails, so that the server does not start without the credentials it was told to
// send.
func NewGoogleClient(ctx context.Context, opts GoogleOptions) (*http.Client, error) {
	md := opts.Metadata
	if md == nil {
		md = metadata.NewClient(nil)
	}
	if !md.OnGCEWithContext(ctx) {
		return nil, errors.New("otlp_auth google: no metadata server of Google Cloud answers, so the server has no access token to send; run it on Google Cloud or set otlp_auth = none")
	}
	src := NewGoogleToken(md, opts.Now)
	if _, err := src.Token(ctx); err != nil {
		return nil, err
	}
	base := opts.Base
	if base == nil {
		base = http.DefaultTransport.(*http.Transport).Clone()
	}
	return &http.Client{Transport: &Transport{Source: src, Base: base}, Timeout: ExportTimeout}, nil
}
