// SPDX-License-Identifier: AGPL-3.0-only

package oidc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	appidentity "github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/identity"
)

// DiscoverJWTIssuer implements identity.OIDCClient.
func (c *Client) DiscoverJWTIssuer(ctx context.Context, issuer string) (appidentity.JWTIssuer, error) {
	now := c.opts.Clock.Now()
	if i, ok := c.issuers.get(issuer, now); ok {
		return i, nil
	}
	fail := func(err error) (appidentity.JWTIssuer, error) {
		return appidentity.JWTIssuer{}, fmt.Errorf("%w: %w", appidentity.ErrOIDCDiscovery, err)
	}
	doc, ttl, err := c.discoveryDocument(ctx, issuer, now, true)
	if err != nil {
		return fail(err)
	}
	if err := checkURL(doc.JWKSURI); err != nil {
		return fail(fmt.Errorf("jwks_uri: %w", err))
	}
	algs, err := doc.signingAlgs()
	if err != nil {
		return fail(err)
	}
	i := appidentity.JWTIssuer{Issuer: issuer, JWKSURI: doc.JWKSURI, SigningAlgs: algs}
	c.issuers.put(issuer, i, now, ttl)
	return i, nil
}

// VerifyJWT implements identity.OIDCClient.
func (c *Client) VerifyJWT(ctx context.Context, i appidentity.JWTIssuer, raw string) (identity.JWTGrant, error) {
	fail := func(err error) (identity.JWTGrant, error) {
		return identity.JWTGrant{}, fmt.Errorf("%w: %w", appidentity.ErrInvalidIDToken, err)
	}
	h, input, sig, payload, err := split(raw)
	if err != nil {
		return fail(err)
	}
	// alg comes from the issuer's own list, which never has none or an HMAC (ADR-0106 §1).
	if !slices.Contains(i.SigningAlgs, h.Alg) || !slices.Contains(appidentity.OIDCSigningAlgs, h.Alg) {
		return fail(fmt.Errorf("alg %q", h.Alg))
	}
	if err := c.verifySignature(ctx, i.JWKSURI, h, input, sig, c.opts.Clock.Now(), true); err != nil {
		return identity.JWTGrant{}, err
	}
	g := identity.JWTGrant{Type: h.typ()}
	if err := json.Unmarshal(payload, &g.Claims); err != nil {
		return fail(fmt.Errorf("payload: %w", err))
	}
	if iss, ok := g.Issuer(); !ok || iss != i.Issuer {
		return fail(fmt.Errorf("iss %q is not %q", iss, i.Issuer))
	}
	return g, nil
}

// typ returns the type of the token (RFC 7515 §4.1.9): "" when the header has none, and the JSON of
// a value that is not a type, which no check accepts.
func (h header) typ() string {
	var s string
	if json.Unmarshal(h.Typ, &s) == nil && s != "" {
		return s
	}
	return string(h.Typ)
}

// takeFetch counts one request to uri against identity.JWTIssuerFetchLimit, by its host. It fails
// with a *kernel.RateLimitedError over the limit; the refused request does not count, so that
// requests that keep coming do not keep the limit used up.
func (c *Client) takeFetch(ctx context.Context, uri string) error {
	if c.opts.RateLimiter == nil {
		return nil
	}
	u, err := url.Parse(uri)
	if err != nil {
		return err
	}
	host := strings.ToLower(u.Hostname())
	d, err := c.opts.RateLimiter.Check(ctx, appidentity.JWTIssuerFetchLimit, host)
	if err != nil {
		return err
	}
	if !d.Allowed {
		return &kernel.RateLimitedError{RetryAfter: d.RetryAfter}
	}
	return c.opts.RateLimiter.Record(ctx, appidentity.JWTIssuerFetchLimit, host)
}
