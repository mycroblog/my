// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/identity"
	domain "github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit/identitytest"
)

const trustJobSubject = "repo:octo/app:ref:refs/heads/main"

// trustClient is a statusesClient of alice and bob whose App reaches a fake issuer, with a
// confidential app of alice.
type trustClient struct {
	*statusesClient
	idp      *fakeOIDC
	app      clientapi.OAuthAppCreated
	audience string
}

func newTrustClient(t *testing.T, env map[string]string) *trustClient {
	t.Helper()
	idp := newFakeOIDC(t)
	c := &trustClient{idp: idp, statusesClient: newStatusesClientWith(t, env, platform.AppOptions{HTTPClient: idp}, "alice", "bob")}
	c.app = c.newApp("read write:statuses")
	w := c.serve(httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	var meta struct {
		Issuer     string   `json:"issuer"`
		GrantTypes []string `json:"grant_types_supported"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &meta); err != nil || meta.Issuer == "" || !strings.Contains(strings.Join(meta.GrantTypes, " "), identity.GrantTypeJWTBearer) {
		t.Fatalf("metadata = %d %s, want the issuer and the JWT bearer grant", w.Code, w.Body.String())
	}
	c.audience = meta.Issuer
	return c
}

func (c *trustClient) serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	return w
}

func (c *trustClient) newApp(scope string) clientapi.OAuthAppCreated {
	c.t.Helper()
	var out clientapi.OAuthAppCreated
	res := c.do("alice", http.MethodPost, "/oauth_apps", map[string]any{
		"name": "CI", "redirect_uris": []string{"https://ci.example/cb"}, "scope": scope, "client_type": "confidential",
	}, &out)
	if res.StatusCode != http.StatusCreated {
		c.t.Fatalf("POST /oauth_apps = %d", res.StatusCode)
	}
	return out
}

func (c *trustClient) trust(app clientapi.OAuthAppCreated, scope string) clientapi.OAuthAppTrust {
	c.t.Helper()
	var out clientapi.OAuthAppTrust
	res := c.do("alice", http.MethodPost, "/oauth_apps/"+app.App.Id+"/trusts", map[string]any{
		"issuer": identitytest.FakeOIDCIssuer, "subjects": []string{trustJobSubject}, "scope": scope, "password": externalTestPassword,
	}, &out)
	if res.StatusCode != http.StatusCreated {
		c.t.Fatalf("POST trusts = %d", res.StatusCode)
	}
	return out
}

// jwt signs the JWT of a job, with kv over its claims; a nil value removes one.
func (c *trustClient) jwt(kv ...any) string {
	c.t.Helper()
	now := time.Now()
	claims := map[string]any{
		"iss": identitytest.FakeOIDCIssuer, "sub": trustJobSubject, "aud": c.audience, "jti": "run-1",
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	}
	for i := 0; i+1 < len(kv); i += 2 {
		if claims[kv[i].(string)] = kv[i+1]; kv[i+1] == nil {
			delete(claims, kv[i].(string))
		}
	}
	return identitytest.SignFakeIDToken(c.t, "ES256", "test", c.idp.signer, claims)
}

// form posts a form as a job does, without the headers of a browser.
func (c *trustClient) form(path string, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.serve(r)
}

func (c *trustClient) exchange(app clientapi.OAuthAppCreated, assertion, scope string) *httptest.ResponseRecorder {
	form := url.Values{"grant_type": {identity.GrantTypeJWTBearer}, "client_id": {app.App.ClientId}, "assertion": {assertion}}
	if scope != "" {
		form.Set("scope", scope)
	}
	return c.form("/oauth/token", form)
}

// token exchanges a JWT for an access token, checking the whole answer.
func (c *trustClient) token(app clientapi.OAuthAppCreated, assertion, scope, want string) string {
	c.t.Helper()
	w := c.exchange(app, assertion, scope)
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK {
		c.t.Fatalf("POST /oauth/token = %d %s, want a token", w.Code, w.Body.String())
	}
	token, _ := body["access_token"].(string)
	if _, refresh := body["refresh_token"]; token == "" || refresh || body["expires_in"] != float64(3600) || body["scope"] != want || w.Header().Get("Cache-Control") != "no-store" || len(w.Result().Cookies()) != 0 {
		c.t.Errorf("POST /oauth/token = %v, want an access token of %q for an hour alone", body, want)
	}
	return token
}

// works reports whether a token still authenticates.
func (c *trustClient) works(token string) bool {
	c.t.Helper()
	c.tokens["job"] = token
	res := c.do("job", http.MethodGet, "/timelines/home", nil, nil)
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusUnauthorized {
		c.t.Fatalf("GET /timelines/home = %d, want 200 or 401", res.StatusCode)
	}
	return res.StatusCode == http.StatusOK
}

// TestOAuthTrustEndToEnd lets a job without a secret post through the API with the JWT of its
// runner (ADR-0090 §20): alice creates the trust, the job exchanges its JWT, posts, and revokes the
// token, and alice sees which run got it; the deletion of the trust ends the tokens left.
func TestOAuthTrustEndToEnd(t *testing.T) {
	t.Parallel()
	for name, env := range map[string]func(*testing.T) map[string]string{
		"sqlite": func(*testing.T) map[string]string { return nil },
		"postgres": func(t *testing.T) map[string]string {
			return map[string]string{"MY_DATABASE": "postgres", "MY_DATABASE_URL": newPostgresDatabase(t)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newTrustClient(t, env(t))
			trust := c.trust(c.app, "read write:statuses")
			trusts := "/oauth_apps/" + c.app.App.Id + "/trusts"

			token := c.token(c.app, c.jwt(), "", "read write:statuses")
			c.tokens["job"] = token
			if s := c.post("job", map[string]any{"text": "v1.2.3 is out", "visibility": "public"}); s.Account.Id != c.ids["alice"] {
				t.Errorf("the job's status is by %s, want alice", s.Account.Id)
			}
			// The job's token does not reach the trusts.
			if res := c.do("job", http.MethodGet, trusts, nil, nil); res.StatusCode != http.StatusForbidden {
				t.Errorf("GET trusts with the job's token = %d, want 403", res.StatusCode)
			}
			narrow := c.token(c.app, c.jwt("jti", "run-2"), "read", "read")
			c.tokens["job"] = narrow
			if res := c.do("job", http.MethodPost, "/statuses", map[string]any{"text": "no", "visibility": "public"}, nil); res.StatusCode != http.StatusForbidden {
				t.Errorf("POST /statuses with a token of read = %d, want 403", res.StatusCode)
			}

			if w := c.form("/oauth/revoke", url.Values{"client_id": {c.app.App.ClientId}, "token": {token}}); w.Code != http.StatusOK {
				t.Errorf("POST /oauth/revoke = %d %s, want 200", w.Code, w.Body.String())
			}
			if c.works(token) || !c.works(narrow) {
				t.Error("after the revocation of one token, want it alone to stop")
			}

			var list clientapi.OAuthAppTrustList
			if res := c.do("alice", http.MethodGet, trusts, nil, &list); res.StatusCode != http.StatusOK || len(list.Items) != 1 {
				t.Fatalf("GET trusts = %d %+v", res.StatusCode, list)
			}
			got := list.Items[0]
			if got.Id != trust.Id || got.LastIssuedAt == nil || len(got.Attempts) != 2 || got.Attempts[1].JwtId == nil || *got.Attempts[1].JwtId != "run-1" ||
				got.Attempts[1].Outcome != "issued" || got.Attempts[1].Subject != trustJobSubject {
				t.Errorf("trust = %+v, want the tokens of run-2 and run-1", got)
			}

			// Nobody else sees or deletes it.
			if res := c.do("bob", http.MethodDelete, trusts+"/"+trust.Id, nil, nil); res.StatusCode != http.StatusNotFound {
				t.Errorf("DELETE by bob = %d, want 404", res.StatusCode)
			}
			if res := c.do("alice", http.MethodDelete, trusts+"/"+trust.Id, nil, nil); res.StatusCode != http.StatusNoContent {
				t.Errorf("DELETE = %d, want 204", res.StatusCode)
			}
			if c.works(narrow) {
				t.Error("a token of the deleted trust still works")
			}
		})
	}
}

// TestOAuthTrustRefusalsLookTheSame checks that the answer of the token endpoint does not say
// which condition a JWT failed, and that the owner sees it.
func TestOAuthTrustRefusalsLookTheSame(t *testing.T) {
	t.Parallel()
	c := newTrustClient(t, nil)
	c.trust(c.app, "read")
	now := time.Now()
	stranger := identitytest.NewFakeOIDCSigner(t, "ES256")
	good := map[string]any{"iss": identitytest.FakeOIDCIssuer, "sub": trustJobSubject, "aud": c.audience, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix()}
	want := ""
	for _, tc := range []struct{ name, jwt string }{
		{"garbage", "garbage"},
		{"another issuer", c.jwt("iss", "https://evil.example")},
		{"a bad signature", identitytest.SignFakeIDToken(t, "ES256", "test", stranger, good)},
		{"alg none", identitytest.SignFakeIDToken(t, "none", "", nil, good)},
		{"another audience", c.jwt("aud", "https://other.example")},
		{"no exp", c.jwt("exp", nil)},
		{"expired", c.jwt("iat", now.Add(-time.Hour).Unix(), "exp", now.Add(-10*time.Minute).Unix())},
		{"over 24 hours", c.jwt("exp", now.Add(25*time.Hour).Unix())},
		{"another sub", c.jwt("sub", trustJobSubject+"2")},
	} {
		w := c.exchange(c.app, tc.jwt, "")
		if want == "" {
			want = w.Body.String()
		}
		if w.Code != http.StatusBadRequest || w.Body.String() != want || !strings.Contains(want, `"invalid_grant"`) {
			t.Errorf("%s: POST /oauth/token = %d %q, want 400 %q", tc.name, w.Code, w.Body.String(), want)
		}
	}
	if n := c.idp.Fetches("https://evil.example/.well-known/openid-configuration"); n != 0 {
		t.Errorf("requests to an issuer that no trust names = %d, want none", n)
	}
	var list clientapi.OAuthAppTrustList
	c.do("alice", http.MethodGet, "/oauth_apps/"+c.app.App.Id+"/trusts", nil, &list)
	var outcomes []string
	for _, a := range list.Items[0].Attempts {
		outcomes = append(outcomes, string(a.Outcome))
	}
	if got := strings.Join(outcomes, " "); got != "subject lifetime lifetime lifetime audience" {
		t.Errorf("outcomes = %q, want those of the signed JWTs, newest first", got)
	}
}

// TestOAuthTrustRevocationWithoutTheSecret checks that a confidential app without its secret
// revokes the tokens of its trusts, and learns nothing about any other token.
func TestOAuthTrustRevocationWithoutTheSecret(t *testing.T) {
	t.Parallel()
	c := newTrustClient(t, nil)
	trust := c.trust(c.app, "read")
	other := c.newApp("read")
	c.trust(other, "read")
	jwt := c.jwt()
	first, second, foreign := c.token(c.app, jwt, "", "read"), c.token(c.app, jwt, "", "read"), c.token(other, jwt, "", "read")
	var own clientapi.OAuthAppToken
	if res := c.do("alice", http.MethodPost, "/oauth_apps/"+c.app.App.Id+"/tokens", map[string]any{"scope": "read"}, &own); res.StatusCode != http.StatusCreated {
		t.Fatalf("POST tokens = %d", res.StatusCode)
	}
	revoke := func(token, secret string) *httptest.ResponseRecorder {
		form := url.Values{"client_id": {c.app.App.ClientId}, "token": {token}}
		if secret != "" {
			form.Set("client_secret", secret)
		}
		return c.form("/oauth/revoke", form)
	}
	want := ""
	refused := func(what string, w *httptest.ResponseRecorder) {
		t.Helper()
		if want == "" {
			want = w.Body.String()
		}
		if w.Code != http.StatusUnauthorized || w.Body.String() != want || !strings.Contains(want, `"invalid_client"`) {
			t.Errorf("revoking %s = %d %q, want 401 %q", what, w.Code, w.Body.String(), want)
		}
	}
	refused("a token that the owner issued", revoke(own.AccessToken, ""))
	refused("a refresh token", revoke(own.RefreshToken, ""))
	refused("a token of another app's trust", revoke(foreign, ""))
	refused("an unknown token", revoke("my_at_unknown", ""))
	refused("no token", revoke("", ""))
	refused("a token of a trust with a wrong secret", revoke(first, "wrong"))
	if !c.works(own.AccessToken) || !c.works(foreign) || !c.works(first) {
		t.Error("a refused revocation ended a token")
	}

	for range 2 {
		if w := revoke(first, ""); w.Code != http.StatusOK {
			t.Errorf("revoking a token of a trust = %d %s, want 200", w.Code, w.Body.String())
		}
	}
	if c.works(first) || !c.works(second) {
		t.Error("after the revocation of one token of the trust, want it alone to stop")
	}
	if res := c.do("alice", http.MethodDelete, "/oauth_apps/"+c.app.App.Id+"/trusts/"+trust.Id, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE trust = %d", res.StatusCode)
	}
	if w := revoke(second, ""); w.Code != http.StatusOK {
		t.Errorf("revoking a token of a deleted trust = %d %s, want 200", w.Code, w.Body.String())
	}

	if err := c.statusesClient.app.Identity.DisableOAuthClient(t.Context(), c.app.App.Id, ""); err != nil {
		t.Fatal(err)
	}
	refused("as a disabled app", revoke(second, ""))
}

// TestOAuthTrustPermissionScope checks that the token of a trust with a permission scope reaches
// the operations of that permission alone, and only while the owner's roles have it (ADR-0090 §17).
func TestOAuthTrustPermissionScope(t *testing.T) {
	t.Parallel()
	c := newTrustClient(t, nil)
	app := c.newApp("read admin:manage_invites")
	c.trust(app, "admin:manage_invites")
	c.tokens["job"] = c.token(app, c.jwt(), "", "admin:manage_invites")
	if res := c.do("job", http.MethodGet, "/admin/invites", nil, nil); res.StatusCode != http.StatusOK {
		t.Errorf("GET /admin/invites = %d, want 200", res.StatusCode)
	}
	if res := c.do("job", http.MethodGet, "/admin/audit_log", nil, nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("GET /admin/audit_log = %d, want 403", res.StatusCode)
	}
	if _, err := c.statusesClient.app.Identity.RevokeRole(t.Context(), identity.RoleChangeInput{UserID: c.userIDs["alice"], RoleKey: domain.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	if res := c.do("job", http.MethodGet, "/admin/invites", nil, nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("GET /admin/invites after alice lost the role = %d, want 403", res.StatusCode)
	}
}

// TestOAuthTrustExternalConfirmation creates a trust after signing in again at a linked provider
// (ADR-0106 §3.7): the confirmation is for this operation, and works once.
func TestOAuthTrustExternalConfirmation(t *testing.T) {
	t.Parallel()
	e := newExternalEnv(t)
	ctx := t.Context()
	svc := e.s.app.Identity
	carol := e.user("carol", "carol@example.com")
	id := e.provider("IdP", false)
	e.link(id, "subject-carol", carol)
	browser := e.signedIn("carol@example.com")
	app, err := svc.RegisterOAuthApp(ctx, carol, identity.OAuthAppInput{Name: "CI", RedirectURIs: []string{"https://ci.example/cb"}, Scope: "read"})
	if err != nil {
		t.Fatal(err)
	}
	confirm := func(op identity.ConfirmedOperation) string {
		t.Helper()
		start, err := svc.BeginExternalConfirmation(ctx, carol, id, op, "/settings/apps")
		if err != nil {
			t.Fatal(err)
		}
		_, out := e.runIntent(browser, start, id, map[string]any{"sub": "subject-carol", "auth_time": time.Now().Unix()})
		token := out.Get("external_confirmation")
		if token == "" {
			t.Fatalf("confirmation outcome = %v", out)
		}
		return token
	}
	create := func(token string) error {
		_, err := svc.CreateOAuthAppTrust(ctx, carol, app.Client.ID, identity.OAuthAppTrustInput{
			OAuthAppTrustSettings: domain.OAuthAppTrustSettings{Issuer: identitytest.FakeOIDCIssuer, Subjects: []string{trustJobSubject}},
			Scope:                 "read", Confirmation: identity.Confirmation{External: token},
		})
		return err
	}
	for name, token := range map[string]string{"an unknown token": "unknown", "the token of a password change": confirm(identity.OperationPasswordChange)} {
		if err := create(token); !errors.Is(err, identity.ErrExternalConfirmationExpired) {
			t.Errorf("CreateOAuthAppTrust with %s = %v, want ErrExternalConfirmationExpired", name, err)
		}
	}
	token := confirm(identity.OperationOAuthAppTrust)
	if err := create(token); err != nil {
		t.Errorf("CreateOAuthAppTrust with a confirmation = %v", err)
	}
	if err := create(token); !errors.Is(err, identity.ErrExternalConfirmationExpired) {
		t.Errorf("CreateOAuthAppTrust with a used confirmation = %v, want ErrExternalConfirmationExpired", err)
	}
}
