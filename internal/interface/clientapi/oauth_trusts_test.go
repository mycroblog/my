// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	appidentity "github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/pkg/testkit"
)

// fakeOAuthTrusts is fakeOAuthApps with the trusts of one app of one user. err, when set, fails
// every creation.
type fakeOAuthTrusts struct {
	*fakeOAuthApps
	appID  string
	trusts []appidentity.OAuthAppTrust
	inputs []appidentity.OAuthAppTrustInput
	err    error
	owner  string // the first user to list
}

func (f *fakeOAuthTrusts) check(userID, id string) error {
	if f.owner == "" {
		f.owner = userID
	}
	if userID != f.owner || id != f.appID {
		return appidentity.ErrNotFound
	}
	return nil
}

func (f *fakeOAuthTrusts) OAuthAppTrusts(_ context.Context, userID, id string) ([]appidentity.OAuthAppTrust, error) {
	if err := f.check(userID, id); err != nil {
		return nil, err
	}
	return f.trusts, nil
}

func (f *fakeOAuthTrusts) CreateOAuthAppTrust(_ context.Context, userID, id string, in appidentity.OAuthAppTrustInput) (appidentity.OAuthAppTrust, error) {
	f.inputs = append(f.inputs, in)
	if err := f.check(userID, id); err != nil {
		return appidentity.OAuthAppTrust{}, err
	}
	if f.err != nil {
		return appidentity.OAuthAppTrust{}, f.err
	}
	settings, err := identity.ValidateOAuthAppTrustSettings(in.OAuthAppTrustSettings)
	if err != nil {
		return appidentity.OAuthAppTrust{}, err
	}
	trust := appidentity.OAuthAppTrust{OAuthAppTrust: identity.OAuthAppTrust{
		ID: testkit.NamedID(fmt.Sprint("trust", len(f.trusts))), ClientID: id, OAuthAppTrustSettings: settings, Scope: "read", CreatedAt: oauthAppCreatedAt,
	}}
	f.trusts = append(f.trusts, trust)
	return trust, nil
}

func (f *fakeOAuthTrusts) DeleteOAuthAppTrust(_ context.Context, userID, id, trustID string) error {
	if err := f.check(userID, id); err != nil {
		return err
	}
	for i, trust := range f.trusts {
		if trust.ID == trustID {
			f.trusts = append(f.trusts[:i], f.trusts[i+1:]...)
			return nil
		}
	}
	return appidentity.ErrNotFound
}

func newOAuthTrustEnv(t *testing.T) (*authEnv, *fakeOAuthTrusts, string) {
	t.Helper()
	f := &fakeOAuthTrusts{fakeOAuthApps: &fakeOAuthApps{}, appID: testkit.NamedID("app")}
	return newAuthEnv(t, func(o *clientapi.Options) { o.OAuthApps = f; o.RateLimiter = nil }), f, "/oauth_apps/" + f.appID + "/trusts"
}

const trustBody = `{"issuer":"https://idp.example","subjects":["repo:octo/app"],"claims":[{"name":"ref","values":["main"]}],"scope":"read","password":"pw"}`

func TestOAuthAppTrusts(t *testing.T) {
	e, f, path := newOAuthTrustEnv(t)
	res := e.send(t, http.MethodGet, path, "read-accounts", "")
	if body, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != `{"items":[]}` {
		t.Errorf("list without trusts = %d %s, want an empty list", res.StatusCode, body)
	}
	res = e.sendJSON(t, http.MethodPost, path, "write", trustBody)
	created := decodeJSON[clientapi.OAuthAppTrust](t, res)
	if res.StatusCode != http.StatusCreated || res.Header.Get("Cache-Control") != "no-store" || created.Issuer != "https://idp.example" ||
		created.Scope != "read" || created.LastIssuedAt != nil || len(created.Attempts) != 0 || len(created.Claims) != 1 {
		t.Fatalf("create = %d %+v, want the trust", res.StatusCode, created)
	}
	want := appidentity.OAuthAppTrustInput{
		OAuthAppTrustSettings: identity.OAuthAppTrustSettings{
			Issuer: "https://idp.example", Subjects: []string{"repo:octo/app"}, Claims: []identity.OAuthAppTrustClaim{{Name: "ref", Values: []string{"main"}}},
		},
		Scope: "read", Confirmation: appidentity.Confirmation{Password: "pw"},
	}
	if !reflect.DeepEqual(f.inputs, []appidentity.OAuthAppTrustInput{want}) {
		t.Errorf("inputs = %+v, want %+v", f.inputs, want)
	}
	res = e.sendJSON(t, http.MethodPost, path, "write", `{"issuer":"https://idp.example","subjects":["a"],"external_confirmation":"ext"}`)
	if in := f.inputs[1]; res.StatusCode != http.StatusCreated || in.Confirmation.External != "ext" || in.Scope != "" || len(in.Claims) != 0 {
		t.Errorf("create with an external confirmation = %d, input %+v", res.StatusCode, in)
	}

	// The attempts carry what the owner needs to find the cause.
	at := oauthAppCreatedAt.Add(time.Hour)
	f.trusts[0].LastIssuedAt = &at
	f.trusts[0].Attempts = []identity.OAuthAppTrustAttempt{
		{ID: "a", Outcome: identity.TrustOutcomeClaim, Claim: "ref", Subject: "repo:octo/app", JWTID: "run-1", AttemptedAt: at},
		{ID: "b", Outcome: identity.TrustOutcomeSubject, AttemptedAt: at},
	}
	res = e.send(t, http.MethodGet, path, "read-accounts", "")
	list := decodeJSON[clientapi.OAuthAppTrustList](t, res)
	if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != "no-store" || len(list.Items) != 2 || len(list.Items[0].Attempts) != 2 ||
		list.Items[0].LastIssuedAt == nil || !list.Items[0].LastIssuedAt.Equal(at) {
		t.Fatalf("list = %d %+v, want both trusts with the attempts", res.StatusCode, list)
	}
	a, b := list.Items[0].Attempts[0], list.Items[0].Attempts[1]
	if a.Outcome != "claim" || a.Claim == nil || *a.Claim != "ref" || a.JwtId == nil || *a.JwtId != "run-1" || a.Subject != "repo:octo/app" || !a.AttemptedAt.Equal(at) {
		t.Errorf("attempt = %+v, want the failed claim ref of run-1", a)
	}
	if b.Outcome != "subject" || b.Claim != nil || b.JwtId != nil || b.Subject != "" {
		t.Errorf("attempt = %+v, want one without a claim or a jti", b)
	}

	// Others' apps and trusts are not found.
	one := path + "/" + created.Id
	elsewhere := "/oauth_apps/" + testkit.NamedID("other") + "/trusts"
	for _, tc := range []struct{ method, path, token, body string }{
		{http.MethodGet, path, "bob", ""},
		{http.MethodGet, elsewhere, "read-accounts", ""},
		{http.MethodPost, elsewhere, "write", trustBody},
		{http.MethodDelete, elsewhere + "/" + created.Id, "write", ""},
		{http.MethodDelete, path + "/" + testkit.NamedID("other"), "write", ""},
	} {
		if res := e.sendJSON(t, tc.method, tc.path, tc.token, tc.body); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s as %s = %d, want 404", tc.method, tc.path, tc.token, res.StatusCode)
		}
	}
	if res := e.send(t, http.MethodDelete, one, "write", ""); res.StatusCode != http.StatusNoContent || len(f.trusts) != 1 {
		t.Errorf("delete = %d, want 204", res.StatusCode)
	}
	if res := e.send(t, http.MethodDelete, one, "write", ""); res.StatusCode != http.StatusNotFound {
		t.Errorf("delete again = %d, want 404", res.StatusCode)
	}
}

// The trusts are first-party only, and changing them needs write:accounts.
func TestOAuthAppTrustsNeedTheFirstPartyClient(t *testing.T) {
	e, f, path := newOAuthTrustEnv(t)
	for _, op := range []struct{ method, path, body string }{
		{http.MethodGet, path, ""}, {http.MethodPost, path, trustBody}, {http.MethodDelete, path + "/" + testkit.NamedID("trust"), ""},
	} {
		res := e.sendJSON(t, op.method, op.path, "third-party", op.body)
		if p := decodeProblem(t, res); res.StatusCode != http.StatusForbidden || p.Type != clientapi.ProblemTypeFirstPartyOnly {
			t.Errorf("%s with a third-party token = %d %+v, want 403 %s", op.method, res.StatusCode, p, clientapi.ProblemTypeFirstPartyOnly)
		}
		if res := e.sendJSON(t, op.method, op.path, "", op.body); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without a token = %d, want 401", op.method, res.StatusCode)
		}
		if op.method != http.MethodGet {
			if res := e.sendJSON(t, op.method, op.path, "read-accounts", op.body); res.StatusCode != http.StatusForbidden {
				t.Errorf("%s with read:accounts = %d, want 403", op.method, res.StatusCode)
			}
		}
	}
	if len(f.inputs) != 0 {
		t.Errorf("refused creations reached the service: %+v", f.inputs)
	}
}

func TestOAuthAppTrustProblems(t *testing.T) {
	e, f, path := newOAuthTrustEnv(t)
	for _, tc := range []struct {
		name, field string
		change      map[string]any
	}{
		{"an http issuer", "issuer", map[string]any{"issuer": "http://idp.example"}},
		{"an issuer with a query", "issuer", map[string]any{"issuer": "https://idp.example/?a"}},
		{"no subject", "subjects", map[string]any{"subjects": []string{}}},
		{"an empty subject", "subjects", map[string]any{"subjects": []string{""}}},
		{"a claim without values", "claims", map[string]any{"claims": []map[string]any{{"name": "ref", "values": []string{}}}}},
		{"a reserved claim", "claims", map[string]any{"claims": []map[string]any{{"name": "aud", "values": []string{"a"}}}}},
		{"a repeated claim", "claims", map[string]any{"claims": []map[string]any{{"name": "a", "values": []string{"a"}}, {"name": "a", "values": []string{"b"}}}}},
	} {
		// The spec refuses some of these too, so the request skips the check of the spec (sendJSON).
		body := map[string]any{"issuer": "https://idp.example", "subjects": []string{"a"}, "password": "pw", "x": "invalid-on-purpose"}
		for k, v := range tc.change {
			body[k] = v
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		res := e.sendJSON(t, http.MethodPost, path, "write", string(raw))
		if p := decodeProblem(t, res); res.StatusCode != http.StatusUnprocessableEntity || p.Field == nil || *p.Field != tc.field || p.Detail == nil || *p.Detail == "" {
			t.Errorf("create with %s = %d %+v, want a 422 naming %s", tc.name, res.StatusCode, p, tc.field)
		}
	}
	for _, tc := range []struct {
		err        error
		status     int
		typ, field string
	}{
		{appidentity.ErrTooManyOAuthAppTrusts, http.StatusConflict, clientapi.ProblemTypeTooManyOAuthAppTrusts, ""},
		{appidentity.ErrOAuthAppDisabled, http.StatusConflict, clientapi.ProblemTypeOAuthAppDisabled, ""},
		{appidentity.ErrOAuthAppTrustIssuerUnusable, http.StatusUnprocessableEntity, "", "issuer"},
		{&appidentity.OAuthError{Code: appidentity.OAuthInvalidScope}, http.StatusUnprocessableEntity, "", "scope"},
		{appidentity.ErrWrongPassword, http.StatusUnprocessableEntity, clientapi.ProblemTypeWrongPassword, ""},
		{appidentity.ErrInvalidPasskey, http.StatusUnprocessableEntity, "/api/v1/problems/invalid-passkey", ""},
		{appidentity.ErrPasskeyConfirmationExpired, http.StatusUnprocessableEntity, "/api/v1/problems/passkey-confirmation-expired", ""},
		{appidentity.ErrExternalConfirmationExpired, http.StatusUnprocessableEntity, clientapi.ProblemTypeExternalConfirmationExpired, ""},
		{&kernel.RateLimitedError{RetryAfter: time.Minute}, http.StatusTooManyRequests, "", ""},
	} {
		f.err = tc.err
		res := e.sendJSON(t, http.MethodPost, path, "write", trustBody)
		p := decodeProblem(t, res)
		if res.StatusCode != tc.status || tc.typ != "" && p.Type != tc.typ || tc.field != "" && (p.Field == nil || *p.Field != tc.field) {
			t.Errorf("create with %v = %d %+v, want %d %s %s", tc.err, res.StatusCode, p, tc.status, tc.typ, tc.field)
		}
		if tc.status == http.StatusTooManyRequests && res.Header.Get("Retry-After") != "60" {
			t.Errorf("Retry-After = %q, want 60", res.Header.Get("Retry-After"))
		}
	}
}
