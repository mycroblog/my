// SPDX-License-Identifier: AGPL-3.0-only

package oidc_test

import (
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/httpclient"
	"github.com/mycroblog/my/internal/adapter/oidc"
	appidentity "github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/pkg/testkit"
	"github.com/mycroblog/my/pkg/testkit/identitytest"
)

func TestContract(t *testing.T) {
	identitytest.OIDCClientContract(t, func(_ *testing.T, h kernel.HTTPClient, clock kernel.Clock) appidentity.OIDCClient {
		return oidc.New(oidc.Options{HTTP: h, Clock: clock})
	})
}

// TestJWTIssuerFetchLimit checks that the requests for the documents of trusted issuers stop at
// JWTIssuerFetchLimit until its window passes, and that those of login providers do not count.
func TestJWTIssuerFetchLimit(t *testing.T) {
	clock := testkit.NewClock(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	idp := identitytest.NewFakeOIDCProvider(t)
	idp.SetCacheControl("no-store")
	c := oidc.New(oidc.Options{HTTP: idp, Clock: clock, RateLimiter: kernel.NewRateLimiter(testkit.NewKeyValueStore(clock), clock)})
	const url = identitytest.FakeOIDCIssuer + "/.well-known/openid-configuration"
	limit := int(appidentity.JWTIssuerFetchLimit.Max)
	for range limit + 1 {
		if _, err := c.Discover(t.Context(), identitytest.FakeOIDCIssuer); err != nil {
			t.Fatalf("Discover = %v", err)
		}
	}
	before := idp.Fetches(url)
	for i := range limit {
		if _, err := c.DiscoverJWTIssuer(t.Context(), identitytest.FakeOIDCIssuer); err != nil {
			t.Fatalf("DiscoverJWTIssuer %d = %v", i, err)
		}
	}
	var limited *kernel.RateLimitedError
	if _, err := c.DiscoverJWTIssuer(t.Context(), identitytest.FakeOIDCIssuer); !errors.As(err, &limited) || limited.RetryAfter <= 0 {
		t.Errorf("DiscoverJWTIssuer over the limit = %v, want a *kernel.RateLimitedError with a wait", err)
	}
	if n := idp.Fetches(url) - before; n != limit {
		t.Errorf("fetches = %d, want %d", n, limit)
	}
	clock.Advance(2 * appidentity.JWTIssuerFetchLimit.Window)
	if _, err := c.DiscoverJWTIssuer(t.Context(), identitytest.FakeOIDCIssuer); err != nil {
		t.Errorf("DiscoverJWTIssuer after the window = %v", err)
	}
}

// TestPrivateNetworkIssuer checks that the SSRF-guarded client refuses an issuer on a private
// network unless login_provider_allowed_destinations lists it (ADR-0106 §5).
func TestPrivateNetworkIssuer(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"issuer":"` + srv.URL + `","authorization_endpoint":"` + srv.URL + `/authorize",` +
			`"token_endpoint":"` + srv.URL + `/token","jwks_uri":"` + srv.URL + `/jwks",` +
			`"id_token_signing_alg_values_supported":["RS256"]}`))
	}))
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	clock := testkit.NewClock(time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC))

	guarded := oidc.New(oidc.Options{HTTP: httpclient.New(httpclient.Options{RootCAs: pool}), Clock: clock})
	if _, err := guarded.Discover(t.Context(), srv.URL); !errors.Is(err, kernel.ErrForbiddenDestination) {
		t.Errorf("Discover(unlisted private issuer) = %v, want ErrForbiddenDestination", err)
	}
	webhookOnly := oidc.New(oidc.Options{HTTP: httpclient.New(httpclient.Options{
		RootCAs: pool, Webhook: httpclient.Destinations{Prefixes: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}},
	}), Clock: clock})
	if _, err := webhookOnly.Discover(t.Context(), srv.URL); !errors.Is(err, kernel.ErrForbiddenDestination) {
		t.Errorf("Discover(issuer listed for webhooks only) = %v, want ErrForbiddenDestination", err)
	}
	allowed := oidc.New(oidc.Options{HTTP: httpclient.New(httpclient.Options{
		RootCAs: pool, LoginProvider: httpclient.Destinations{Prefixes: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}},
	}), Clock: clock})
	p, err := allowed.Discover(t.Context(), srv.URL)
	if err != nil {
		t.Fatalf("Discover(listed private issuer) = %v", err)
	}
	if p.Issuer != srv.URL || p.JWKSURI != srv.URL+"/jwks" {
		t.Errorf("Discover = %+v", p)
	}
}
