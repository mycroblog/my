// SPDX-License-Identifier: AGPL-3.0-only

package oauth_test

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"testing"
	"time"

	appidentity "github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/interface/oauth"
)

func jwtForm(kv ...string) url.Values {
	form := url.Values{"grant_type": {appidentity.GrantTypeJWTBearer}, "client_id": {"app"}, "assertion": {"a.b.c"}}
	for i := 0; i+1 < len(kv); i += 2 {
		form.Set(kv[i], kv[i+1])
	}
	return form
}

// The JWT bearer grant passes the JWT on and answers with an access token alone (RFC 7523 §2.1).
func TestJWTBearerGrant(t *testing.T) {
	id := &fakeIdentity{}
	h := newServer(t, id)
	w := post(h, oauth.PathToken, jwtForm("scope", "read write"), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("token = %d %s", w.Code, w.Body.String())
	}
	body := decode(t, w)
	want := map[string]any{"access_token": "my_at_new", "token_type": "Bearer", "expires_in": float64(3600), "scope": "read write"}
	if !maps.Equal(body, want) || refreshCookie(w) != nil {
		t.Errorf("token = %v (cookie %v), want %v and no refresh token", body, refreshCookie(w), want)
	}
	if len(id.jwts) != 1 || id.jwts[0].ClientID != "app" || id.jwts[0].ClientSecret != "" || id.jwts[0].Assertion != "a.b.c" || id.jwts[0].Scope != "read write" {
		t.Errorf("exchanges = %+v, want the request", id.jwts)
	}

	// A runner sends no Fetch metadata; the secret, when given, is passed on.
	if w := post(h, oauth.PathToken, jwtForm("client_secret", "s"), map[string]string{"Sec-Fetch-Site": ""}); w.Code != http.StatusOK || id.jwts[1].ClientSecret != "s" {
		t.Errorf("token with a secret = %d, exchange %+v", w.Code, id.jwts[1])
	}

	repeated := jwtForm()
	repeated["assertion"] = []string{"a.b.c", "d.e.f"}
	wantError(t, post(h, oauth.PathToken, repeated, nil), http.StatusBadRequest, appidentity.OAuthInvalidRequest, "a repeated assertion")
	if len(id.jwts) != 2 {
		t.Error("a repeated assertion reached the service")
	}
}

func TestJWTBearerGrantErrors(t *testing.T) {
	for _, tc := range []struct {
		err        error
		status     int
		code       string
		retryAfter bool
	}{
		{&appidentity.OAuthError{Code: appidentity.OAuthInvalidGrant}, http.StatusBadRequest, appidentity.OAuthInvalidGrant, false},
		{&appidentity.OAuthError{Code: appidentity.OAuthInvalidRequest}, http.StatusBadRequest, appidentity.OAuthInvalidRequest, false},
		{&appidentity.OAuthError{Code: appidentity.OAuthInvalidScope}, http.StatusBadRequest, appidentity.OAuthInvalidScope, false},
		{&appidentity.OAuthError{Code: appidentity.OAuthInvalidClient}, http.StatusUnauthorized, appidentity.OAuthInvalidClient, false},
		{&appidentity.OAuthError{Code: appidentity.OAuthTemporarilyUnavailable}, http.StatusServiceUnavailable, appidentity.OAuthTemporarilyUnavailable, false},
		{
			errors.Join(&appidentity.OAuthError{Code: appidentity.OAuthTemporarilyUnavailable}, &kernel.RateLimitedError{RetryAfter: 90 * time.Second}),
			http.StatusServiceUnavailable, appidentity.OAuthTemporarilyUnavailable, true,
		},
	} {
		w := post(newServer(t, &fakeIdentity{jwtErr: tc.err}), oauth.PathToken, jwtForm(), nil)
		what := fmt.Sprintf("the error %v", tc.err)
		wantError(t, w, tc.status, tc.code, what)
		if got := w.Header().Get("Retry-After"); (got != "") != tc.retryAfter || tc.retryAfter && got != "90" {
			t.Errorf("%s: Retry-After = %q, want one: %v", what, got, tc.retryAfter)
		}
	}
}
