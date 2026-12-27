// SPDX-License-Identifier: AGPL-3.0-only

package identitytest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	appidentity "github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/pkg/testkit"
)

// OIDCFactory returns the OIDC client under test, which sends its requests through http, tells the
// time with clock, and limits its requests with limiter.
type OIDCFactory func(http kernel.HTTPClient, clock kernel.Clock, limiter *kernel.RateLimiter) appidentity.OIDCClient

// OAuthTrustFlows verifies the JWT bearer grant and the trusts of the apps that users register
// (ADR-0090 §20) on a database adapter with the real OIDC client and a fake issuer: the tokens of a
// JWT that meets a trust and their scope, every refusal with the outcome that the owner sees, the
// apps and owners that get nothing, the revocations, the deletion of a trust, its confirmation,
// its limits, and the purge of its attempts.
func OAuthTrustFlows(t *testing.T, newHarness AccountFactory, newOIDC OIDCFactory) {
	t.Helper()
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, e *trustEnv)
	}{
		{"GivesATokenForAnHour", trustGivesAToken},
		{"MeetsConditionsOnNumbersAndBooleans", trustMeetsConditions},
		{"TakesTheOldestTrustThatCoversTheScope", trustTakesTheOldest},
		{"KeepsToTheAppsScopeNow", trustKeepsToTheAppsScope},
		{"NeedsNoClientSecret", trustNeedsNoSecret},
		{"FollowsTheRulesOfPermissionScopes", trustPermissionScopes},
		{"LeavesOutThePermissionsThatTheOwnerLost", trustLostPermission},
		{"RefusesAndRecordsTheOutcome", trustRefusals},
		{"RecordsNothingWithoutASignature", trustUnsigned},
		{"SendsNoRequestForAnotherIssuer", trustAnotherIssuer},
		{"ReportsAnIssuerThatIsAway", trustIssuerAway},
		{"RefusesAppsThatCannotBeUsed", trustUnusableApps},
		{"RefusesClientsOfOtherRegistrations", trustOtherRegistrations},
		{"DeletionRevokesItsTokens", trustDeletion},
		{"BelongsToTheOwnerOfTheApp", trustOwnership},
		{"KeepsTheLatestAttempts", trustKeepsLatestAttempts},
		{"PurgesOldAttempts", trustPurge},
		{"LimitsTheTrustsOfAnApp", trustLimit},
		{"LimitsTheTrustsOfAnAppUnderConcurrency", trustLimitConcurrently},
		{"NeedsAConfirmation", trustConfirmation},
		{"LimitsWrongConfirmations", trustConfirmationLimit},
		{"LimitsCreations", trustCreateLimit},
		{"RefusesUnusableIssuersAndSettings", trustRefusedCreations},
		{"RevokesItsTokensWithoutTheSecret", trustRevocation},
	} {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, newTrustEnv(t, newHarness, newOIDC)) })
	}
}

const trustSubject = "repo:octo/app:ref:refs/heads/main"

// trustEnv is an AccountEnv whose service trusts the JWTs of a fake issuer without sign-in
// endpoints, with the confidential app of the user alice.
type trustEnv struct {
	*AccountEnv
	idp   *FakeOIDCProvider
	oidc  appidentity.OIDCClient
	alice appidentity.Registration
	app   appidentity.RegisteredOAuthApp
}

func newTrustEnv(t *testing.T, newHarness AccountFactory, newOIDC OIDCFactory) *trustEnv {
	t.Helper()
	e := &trustEnv{AccountEnv: NewAccountEnv(t, newHarness), idp: NewFakeOIDCProvider(t)}
	e.idp.SetDiscovery("authorization_endpoint", nil)
	e.idp.SetDiscovery("token_endpoint", nil)
	e.oidc = newOIDC(e.idp, e.Clock, e.limiter)
	e.Identity = e.service(func(*appidentity.Deps) {})
	e.alice = e.Register(t, "alice")
	e.app = e.registerOwnApp(t, e.alice.User.ID, true)
	return e
}

func (e *trustEnv) service(change func(*appidentity.Deps)) *appidentity.Service {
	return e.newIdentityWith(func(d *appidentity.Deps) {
		d.OIDC = e.oidc
		change(d)
	})
}

// trustInput trusts trustSubject of the fake issuer with scope, confirmed with the password.
func trustInput(scope string, claims ...identity.OAuthAppTrustClaim) appidentity.OAuthAppTrustInput {
	return appidentity.OAuthAppTrustInput{
		OAuthAppTrustSettings: identity.OAuthAppTrustSettings{Issuer: FakeOIDCIssuer, Subjects: []string{trustSubject}, Claims: claims},
		Scope:                 scope, Confirmation: appidentity.Confirmation{Password: sessionPassword},
	}
}

// trust creates the trust of in on the env's app a second later than the last one.
func (e *trustEnv) trust(t *testing.T, in appidentity.OAuthAppTrustInput) appidentity.OAuthAppTrust {
	t.Helper()
	e.Clock.Advance(time.Second)
	got, err := e.Identity.CreateOAuthAppTrust(t.Context(), e.alice.User.ID, e.app.Client.ID, in)
	if err != nil {
		t.Fatalf("CreateOAuthAppTrust = %v", err)
	}
	return got
}

// claims returns the claims of a run in force now, with kv over them; a nil value removes a claim.
func (e *trustEnv) claims(kv ...any) map[string]any {
	now := e.Clock.Now()
	c := map[string]any{
		"iss": FakeOIDCIssuer, "sub": trustSubject, "aud": "https://" + testkit.ContractHost, "jti": "run-1",
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"repository": "octo/app", "run_number": 123, "protected": true,
	}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == nil {
			delete(c, kv[i].(string))
			continue
		}
		c[kv[i].(string)] = kv[i+1]
	}
	return c
}

func (e *trustEnv) sign(t *testing.T, kv ...any) string {
	t.Helper()
	return SignFakeJWT(t, "JWT", "ed", e.idp.keys["ed"].Signer, e.claims(kv...))
}

func (e *trustEnv) exchange(ctx context.Context, assertion, scope string) (appidentity.IssuedTokens, error) {
	return e.Identity.ExchangeJWT(ctx, appidentity.JWTExchange{
		ClientCredentials: appidentity.ClientCredentials{ClientID: e.app.Client.ClientID}, Assertion: assertion, Scope: scope,
	})
}

func (e *trustEnv) wantToken(t *testing.T, assertion, scope string, want identity.Scope) appidentity.IssuedTokens {
	t.Helper()
	got, err := e.exchange(t.Context(), assertion, scope)
	if err != nil || got.Token.Scope != want {
		t.Fatalf("ExchangeJWT(scope %q) = scope %q, %v; want %q", scope, got.Token.Scope, err, want)
	}
	return got
}

func (e *trustEnv) trusts(t *testing.T) []appidentity.OAuthAppTrust {
	t.Helper()
	got, err := e.Identity.OAuthAppTrusts(t.Context(), e.alice.User.ID, e.app.Client.ID)
	if err != nil {
		t.Fatalf("OAuthAppTrusts = %v", err)
	}
	return got
}

// fetches counts the requests for the documents of the fake issuer.
func (e *trustEnv) fetches() int {
	return e.idp.Fetches(FakeOIDCIssuer+"/.well-known/openid-configuration") + e.idp.Fetches(FakeOIDCIssuer+"/jwks")
}

func trustGivesAToken(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	created := e.trust(t, trustInput("read"))
	if created.ID == "" || created.Issuer != FakeOIDCIssuer || created.Scope != "read" || created.LastIssuedAt != nil || len(created.Attempts) != 0 || !created.CreatedAt.Equal(e.Clock.Now()) {
		t.Errorf("CreateOAuthAppTrust = %+v, want the trust without attempts", created)
	}
	e.Clock.Advance(time.Minute)
	jwt := e.sign(t)
	got := e.wantToken(t, jwt, "", "read")
	if got.RefreshToken != "" || got.Token.RefreshTokenHash != nil || !got.Token.RefreshExpiresAt.IsZero() ||
		got.Token.ExpiresAt.Sub(got.Token.IssuedAt) != time.Hour || got.Token.UserID != e.alice.User.ID || got.Token.ClientID != e.app.Client.ID {
		t.Errorf("ExchangeJWT = %+v, want an access token of alice for an hour alone", got.Token)
	}
	if b, err := e.Identity.AuthenticateBearer(ctx, got.AccessToken); err != nil || b.UserID != e.alice.User.ID || b.FirstParty || b.Scope != "read" {
		t.Errorf("AuthenticateBearer = %+v, %v; want alice through a third-party app", b, err)
	}
	list := e.trusts(t)
	if len(list) != 1 || list[0].LastIssuedAt == nil || !list[0].LastIssuedAt.Equal(e.Clock.Now()) || len(list[0].Attempts) != 1 {
		t.Fatalf("OAuthAppTrusts = %+v, want one attempt and the time of the token", list)
	}
	if a := list[0].Attempts[0]; a.Outcome != identity.TrustOutcomeIssued || a.Subject != trustSubject || a.JWTID != "run-1" || a.Claim != "" || !a.AttemptedAt.Equal(e.Clock.Now()) {
		t.Errorf("attempt = %+v, want the issued token of run-1", a)
	}

	// The same JWT works again, for another token of its own.
	again := e.wantToken(t, jwt, "read:statuses", "read:statuses")
	if again.AccessToken == got.AccessToken || again.Token.FamilyID == got.Token.FamilyID {
		t.Errorf("the second token = %+v, want another family", again.Token)
	}

	// Nothing refreshes it, and it ends after an hour.
	_, err := e.Identity.RefreshAccessToken(ctx, appidentity.RefreshRequest{
		ClientCredentials: appidentity.ClientCredentials{ClientID: e.app.Client.ClientID, ClientSecret: e.app.ClientSecret}, RefreshToken: got.AccessToken,
	})
	wantOAuthError(t, err, appidentity.OAuthInvalidGrant, "refreshing with the access token")
	e.Clock.Advance(time.Hour - time.Second)
	e.WantAccess(t, got.AccessToken, true, "a token before its hour ends")
	e.Clock.Advance(2 * time.Second)
	e.WantAccess(t, got.AccessToken, false, "a token after its hour")
	_, err = e.exchange(ctx, jwt, "")
	wantOAuthError(t, err, appidentity.OAuthInvalidGrant, "the JWT after it expired")

	// Several accepted types, one audience in a list, and a text of a claim that PostgreSQL cannot store.
	for _, typ := range []string{"", "authorization-grant+jwt"} {
		e.wantToken(t, SignFakeJWT(t, typ, "ed", e.idp.keys["ed"].Signer, e.claims("aud", []string{"https://" + testkit.ContractHost})), "", "read")
	}
	e.wantToken(t, SignFakeIDToken(t, "RS256", "rsa", e.idp.keys["rsa"].Signer, e.claims("jti", nil)), "", "read")
	if _, err := e.exchange(ctx, e.sign(t, "jti", "run\x00"), ""); err != nil {
		t.Errorf("ExchangeJWT with a NUL in jti = %v, want a token", err)
	}
	if _, err := e.exchange(ctx, e.sign(t, "sub", "a\x00b"), ""); err != nil {
		wantOAuthError(t, err, appidentity.OAuthInvalidGrant, "a NUL in sub")
	} else {
		t.Error("ExchangeJWT with a NUL in sub gave a token")
	}
}

func trustMeetsConditions(t *testing.T, e *trustEnv) {
	e.trust(t, trustInput("read",
		identity.OAuthAppTrustClaim{Name: "repository", Values: []string{"octo/other", "octo/app"}},
		identity.OAuthAppTrustClaim{Name: "run_number", Values: []string{"123"}},
		identity.OAuthAppTrustClaim{Name: "protected", Values: []string{"true"}},
	))
	e.wantToken(t, e.sign(t), "", "read")
	for _, tc := range []struct {
		claim string
		v     any
	}{
		{"repository", nil}, {"repository", "octo/App"}, {"repository", []string{"octo/app"}},
		{"run_number", 1234}, {"run_number", nil}, {"run_number", map[string]any{"v": 123}},
		{"protected", false}, {"protected", []bool{true}},
	} {
		e.Clock.Advance(time.Second)
		_, err := e.exchange(t.Context(), e.sign(t, tc.claim, tc.v), "")
		wantOAuthError(t, err, appidentity.OAuthInvalidGrant, fmt.Sprintf("%s = %v", tc.claim, tc.v))
		if a := e.trusts(t)[0].Attempts[0]; a.Outcome != identity.TrustOutcomeClaim || a.Claim != tc.claim {
			t.Errorf("%s = %v: attempt = %+v, want the outcome claim of %s", tc.claim, tc.v, a, tc.claim)
		}
	}
}

func trustTakesTheOldest(t *testing.T, e *trustEnv) {
	narrow := e.trust(t, trustInput("read:statuses"))
	wide := e.trust(t, trustInput("read"))
	widest := e.trust(t, trustInput("read write:statuses"))
	counts := func(want ...int) {
		t.Helper()
		list := e.trusts(t)
		if len(list) != 3 || list[0].ID != narrow.ID || list[1].ID != wide.ID || list[2].ID != widest.ID {
			t.Fatalf("OAuthAppTrusts = %+v, want the three, oldest first", list)
		}
		for i, tr := range list {
			if len(tr.Attempts) != want[i] {
				t.Errorf("trust %d has %d attempts, want %d", i, len(tr.Attempts), want[i])
			}
			if (tr.LastIssuedAt != nil) != (want[i] > 0) {
				t.Errorf("trust %d: LastIssuedAt = %v with %d tokens", i, tr.LastIssuedAt, want[i])
			}
		}
	}
	e.wantToken(t, e.sign(t), "", "read:statuses")
	counts(1, 0, 0)
	e.wantToken(t, e.sign(t), "read:accounts", "read:accounts")
	counts(1, 1, 0)
	e.wantToken(t, e.sign(t), "read write:statuses", "read write:statuses")
	counts(1, 1, 1)

	// A failure goes to the trust that the JWT got furthest with.
	other := trustInput("read", identity.OAuthAppTrustClaim{Name: "ref", Values: []string{"main"}})
	other.Subjects = []string{"someone"}
	fourth := e.trust(t, other)
	_, err := e.exchange(t.Context(), e.sign(t, "sub", "someone"), "")
	wantOAuthError(t, err, appidentity.OAuthInvalidGrant, "a JWT without the claim of the fourth trust")
	list := e.trusts(t)
	if last := list[3]; last.ID != fourth.ID || len(last.Attempts) != 1 || last.Attempts[0].Outcome != identity.TrustOutcomeClaim || last.Attempts[0].Claim != "ref" || len(list[0].Attempts) != 1 {
		t.Errorf("OAuthAppTrusts = %+v, want the attempt on the trust whose claim failed alone", list)
	}
}

func trustKeepsToTheAppsScope(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	e.trust(t, trustInput("")) // the app's whole scope
	if got := e.trusts(t)[0].Scope; got != "read write:statuses" {
		t.Errorf("the scope of a trust without one = %q, want the app's", got)
	}
	_, err := e.exchange(ctx, e.sign(t), "read write")
	wantOAuthError(t, err, appidentity.OAuthInvalidScope, "a scope beyond the trust")
	if a := e.trusts(t)[0].Attempts; len(a) != 1 || a[0].Outcome != identity.TrustOutcomeScope {
		t.Errorf("attempts = %+v, want the outcome scope", a)
	}
	_, err = e.exchange(ctx, e.sign(t), "read everything")
	wantOAuthError(t, err, appidentity.OAuthInvalidScope, "an unknown scope")

	scope := "read"
	if _, err := e.Identity.UpdateOAuthApp(ctx, e.alice.User.ID, e.app.Client.ID, appidentity.OAuthAppChanges{Scope: &scope}); err != nil {
		t.Fatal(err)
	}
	e.wantToken(t, e.sign(t), "", "read")
	_, err = e.exchange(ctx, e.sign(t), "write:statuses")
	wantOAuthError(t, err, appidentity.OAuthInvalidScope, "a scope that the app lost")

	// Nothing of the trust is left within the app.
	scope = "push"
	if _, err := e.Identity.UpdateOAuthApp(ctx, e.alice.User.ID, e.app.Client.ID, appidentity.OAuthAppChanges{Scope: &scope}); err != nil {
		t.Fatal(err)
	}
	if got, err := e.exchange(ctx, e.sign(t), ""); err == nil {
		t.Errorf("ExchangeJWT with no scope in common = a token of %q, want a refusal", got.Token.Scope)
	}

	// A new trust stays within the app too.
	_, err = e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, trustInput("read"))
	wantOAuthError(t, err, appidentity.OAuthInvalidScope, "a trust beyond the app's scope")
}

func trustNeedsNoSecret(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	e.trust(t, trustInput("read"))
	jwt := e.sign(t)
	e.wantToken(t, jwt, "", "read") // without the secret
	creds := appidentity.ClientCredentials{ClientID: e.app.Client.ClientID, ClientSecret: e.app.ClientSecret}
	if _, err := e.Identity.ExchangeJWT(ctx, appidentity.JWTExchange{ClientCredentials: creds, Assertion: jwt}); err != nil {
		t.Errorf("ExchangeJWT with the secret = %v", err)
	}
	creds.ClientSecret = "wrong"
	_, err := e.Identity.ExchangeJWT(ctx, appidentity.JWTExchange{ClientCredentials: creds, Assertion: jwt})
	wantOAuthError(t, err, appidentity.OAuthInvalidClient, "a wrong secret")
	_, err = e.Identity.ExchangeJWT(ctx, appidentity.JWTExchange{Assertion: jwt})
	wantOAuthError(t, err, appidentity.OAuthInvalidRequest, "no client_id")
	_, err = e.exchange(ctx, "", "")
	wantOAuthError(t, err, appidentity.OAuthInvalidRequest, "no assertion")
	_, err = e.Identity.ExchangeJWT(ctx, appidentity.JWTExchange{ClientCredentials: appidentity.ClientCredentials{ClientID: "unknown"}, Assertion: jwt})
	wantOAuthError(t, err, appidentity.OAuthInvalidClient, "an unknown client")
	if n := len(e.trusts(t)[0].Attempts); n != 2 {
		t.Errorf("attempts = %d, want those of the two tokens", n)
	}
}

// inviter gives alice a role with PermManageInvites alone, makes the env's app one whose scope has
// that permission and another, and returns the role's change.
func (e *trustEnv) inviter(t *testing.T) appidentity.RoleChangeInput {
	t.Helper()
	ctx := t.Context()
	role := appidentity.RoleChangeInput{UserID: e.alice.User.ID, RoleKey: "inviter"}
	if _, err := e.Identity.CreateRole(ctx, appidentity.CreateRoleInput{Key: "inviter", Position: 10, Permissions: []identity.Permission{identity.PermManageInvites}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Identity.GrantRole(ctx, role); err != nil {
		t.Fatal(err)
	}
	in := ownAppInput(false)
	in.Scope = "read admin:manage_invites admin:manage_finance"
	app, err := e.Identity.RegisterOAuthApp(ctx, e.alice.User.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	e.app = app
	return role
}

// trustPermissionScopes checks that a trust takes a permission scope only while the roles of the
// owner have the permission (ADR-0090 §17).
func trustPermissionScopes(t *testing.T, e *trustEnv) {
	e.inviter(t)
	for _, scope := range []string{"admin:manage_finance", "read admin:manage_finance", "", "admin", "admin:read"} {
		_, err := e.Identity.CreateOAuthAppTrust(t.Context(), e.alice.User.ID, e.app.Client.ID, trustInput(scope))
		wantOAuthError(t, err, appidentity.OAuthInvalidScope, fmt.Sprintf("a trust with the scope %q", scope))
	}
	e.trust(t, trustInput("read admin:manage_invites"))
	e.wantToken(t, e.sign(t), "", "admin:manage_invites read")
	e.wantToken(t, e.sign(t), "admin:manage_invites", "admin:manage_invites")
}

// trustLostPermission checks that a trust gives no permission that the owner has lost since, as
// the owner could not issue such a token any more (ADR-0090 §17, §20).
func trustLostPermission(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	role := e.inviter(t)
	e.trust(t, trustInput("read admin:manage_invites"))
	if _, err := e.Identity.RevokeRole(ctx, role); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"", "admin:manage_invites"} {
		if got, err := e.exchange(ctx, e.sign(t), scope); err == nil && got.Token.Scope.Has("admin:manage_invites") {
			t.Errorf("ExchangeJWT(scope %q) after the owner lost the role = %q, want no permission scope", scope, got.Token.Scope)
		}
	}
	e.wantToken(t, e.sign(t), "read", "read")
}

func trustRefusals(t *testing.T, e *trustEnv) {
	created := e.trust(t, trustInput("read", identity.OAuthAppTrustClaim{Name: "repository", Values: []string{"octo/app"}}))
	in := func(d time.Duration) int64 { return e.Clock.Now().Add(d).Unix() }
	ed := e.idp.keys["ed"].Signer
	var first *appidentity.OAuthError
	for _, tc := range []struct {
		name  string
		jwt   func() string
		want  identity.OAuthAppTrustOutcome
		claim string
	}{
		{"typ at+jwt", func() string { return SignFakeJWT(t, "at+jwt", "ed", ed, e.claims()) }, identity.TrustOutcomeType, ""},
		{"aud of another server", func() string { return e.sign(t, "aud", "https://other.example") }, identity.TrustOutcomeAudience, ""},
		{"several audiences", func() string {
			return e.sign(t, "aud", []string{"https://" + testkit.ContractHost, "https://other.example"})
		}, identity.TrustOutcomeAudience, ""},
		{"no aud", func() string { return e.sign(t, "aud", nil) }, identity.TrustOutcomeAudience, ""},
		{"no exp", func() string { return e.sign(t, "exp", nil) }, identity.TrustOutcomeLifetime, ""},
		{"no iat", func() string { return e.sign(t, "iat", nil) }, identity.TrustOutcomeLifetime, ""},
		{"expired", func() string {
			return e.sign(t, "iat", in(-time.Hour), "exp", in(-appidentity.OIDCClockSkew-time.Second))
		}, identity.TrustOutcomeLifetime, ""},
		{"issued in the future", func() string { return e.sign(t, "iat", in(appidentity.OIDCClockSkew+time.Second)) }, identity.TrustOutcomeLifetime, ""},
		{"not valid yet", func() string { return e.sign(t, "nbf", in(appidentity.OIDCClockSkew+time.Second)) }, identity.TrustOutcomeLifetime, ""},
		{"over 24 hours", func() string { return e.sign(t, "exp", in(24*time.Hour+time.Second)) }, identity.TrustOutcomeLifetime, ""},
		{"sub in another case", func() string { return e.sign(t, "sub", strings.ToUpper(trustSubject)) }, identity.TrustOutcomeSubject, ""},
		{"sub with more after it", func() string { return e.sign(t, "sub", trustSubject+"2") }, identity.TrustOutcomeSubject, ""},
		{"a prefix of sub", func() string { return e.sign(t, "sub", trustSubject[:len(trustSubject)-1]) }, identity.TrustOutcomeSubject, ""},
		{"no sub", func() string { return e.sign(t, "sub", nil) }, identity.TrustOutcomeSubject, ""},
		{"no claim", func() string { return e.sign(t, "repository", nil) }, identity.TrustOutcomeClaim, "repository"},
		{"a claim of another type", func() string { return e.sign(t, "repository", []string{"octo/app"}) }, identity.TrustOutcomeClaim, "repository"},
	} {
		e.Clock.Advance(time.Second)
		_, err := e.exchange(t.Context(), tc.jwt(), "")
		var oe *appidentity.OAuthError
		if !errors.As(err, &oe) || oe.Code != appidentity.OAuthInvalidGrant {
			t.Errorf("%s: ExchangeJWT = %v, want invalid_grant", tc.name, err)
			continue
		}
		if first == nil {
			first = oe
		}
		if *oe != *first {
			t.Errorf("%s: the error is %+v, want %+v as for every other JWT", tc.name, *oe, *first)
		}
		a := e.trusts(t)[0].Attempts[0]
		if a.Outcome != tc.want || a.Claim != tc.claim || !a.AttemptedAt.Equal(e.Clock.Now()) {
			t.Errorf("%s: attempt = %+v, want %s %q now", tc.name, a, tc.want, tc.claim)
		}
	}
	if got := e.trusts(t)[0]; got.ID != created.ID || got.LastIssuedAt != nil {
		t.Errorf("trust after the refusals = %+v, want no token given", got.OAuthAppTrust)
	}
}

func trustUnsigned(t *testing.T, e *trustEnv) {
	e.trust(t, trustInput("read"))
	good := e.claims()
	stranger := NewFakeOIDCSigner(t, "EdDSA")
	tampered := []byte(e.sign(t))
	tampered[len(tampered)-5] ^= 1
	for name, jwt := range map[string]string{
		"another key":            SignFakeJWT(t, "JWT", "ed", stranger, good),
		"an unknown key":         SignFakeJWT(t, "JWT", "stranger", stranger, good),
		"a tampered signature":   string(tampered),
		"alg none":               SignFakeIDToken(t, "none", "", nil, good),
		"HMAC with the secret":   signFakeHMACToken(t, e.app.ClientSecret, good),
		"not a JWT":              "not a JWT",
		"a JWT without a issuer": e.sign(t, "iss", nil),
	} {
		_, err := e.exchange(t.Context(), jwt, "")
		wantOAuthError(t, err, appidentity.OAuthInvalidGrant, name)
		if a := e.trusts(t)[0].Attempts; len(a) != 0 {
			t.Fatalf("%s: attempts = %+v, want none", name, a)
		}
	}
}

func trustAnotherIssuer(t *testing.T, e *trustEnv) {
	other := e.registerOwnApp(t, e.alice.User.ID, false)
	e.trust(t, trustInput("read"))
	e.Clock.Advance(2 * time.Hour) // past the reuse of the document that the creation read
	before := e.fetches()
	for _, iss := range []string{"https://evil.example", FakeOIDCIssuer + "/", FakeOIDCIssuer + "/other", "HTTPS://idp.example", ""} {
		_, err := e.exchange(t.Context(), e.sign(t, "iss", iss), "")
		wantOAuthError(t, err, appidentity.OAuthInvalidGrant, "the iss "+iss)
		if n := e.idp.Fetches(iss+"/.well-known/openid-configuration") + e.fetches() - before; iss != "" && n != 0 {
			t.Errorf("the iss %q made %d requests, want none", iss, n)
		}
	}
	// The issuer of a trust of another app is another issuer.
	_, err := e.Identity.ExchangeJWT(t.Context(), appidentity.JWTExchange{
		ClientCredentials: appidentity.ClientCredentials{ClientID: other.Client.ClientID}, Assertion: e.sign(t),
	})
	wantOAuthError(t, err, appidentity.OAuthInvalidGrant, "an app without a trust")
	if n := e.fetches() - before; n != 0 {
		t.Errorf("an app without a trust made %d requests, want none", n)
	}
	if a := e.trusts(t)[0].Attempts; len(a) != 0 {
		t.Errorf("attempts = %+v, want none", a)
	}
}

func trustIssuerAway(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	e.trust(t, trustInput("read"))
	// Every exchange now reads both documents, until the limit of the host.
	e.idp.SetCacheControl("no-store")
	e.Clock.Advance(2 * time.Hour)
	var err error
	for range appidentity.JWTIssuerFetchLimit.Max + 1 {
		if _, err = e.exchange(ctx, e.sign(t), ""); err != nil {
			break
		}
	}
	wantOAuthError(t, err, appidentity.OAuthTemporarilyUnavailable, "an exchange over the limit of the issuer's host")
	var limited *kernel.RateLimitedError
	if !errors.As(err, &limited) || limited.RetryAfter <= 0 {
		t.Errorf("an exchange over the limit = %v, want a *kernel.RateLimitedError with a wait", err)
	}
	if _, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, trustInput("read")); !errors.As(err, &limited) {
		t.Errorf("CreateOAuthAppTrust over the limit = %v, want a *kernel.RateLimitedError", err)
	}
	e.Clock.Advance(2 * appidentity.JWTIssuerFetchLimit.Window)
	e.wantToken(t, e.sign(t), "", "read")

	attempts := len(e.trusts(t)[0].Attempts)
	e.idp.Refuse()
	_, err = e.exchange(ctx, e.sign(t), "")
	wantOAuthError(t, err, appidentity.OAuthTemporarilyUnavailable, "an issuer that cannot be reached")
	if n := len(e.trusts(t)[0].Attempts); n != attempts {
		t.Errorf("attempts = %d after a JWT that nobody verified, want %d", n, attempts)
	}
}

func trustUnusableApps(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	e.trust(t, trustInput("read"))
	token := e.wantToken(t, e.sign(t), "", "read")

	restricted := e.service(func(d *appidentity.Deps) { d.Logins = loginPolicy{e.alice.AccountID: true} })
	_, err := restricted.ExchangeJWT(ctx, appidentity.JWTExchange{
		ClientCredentials: appidentity.ClientCredentials{ClientID: e.app.Client.ClientID}, Assertion: e.sign(t),
	})
	wantOAuthError(t, err, appidentity.OAuthInvalidClient, "an app of a suspended owner")

	id := e.app.Client.ID
	if err := e.Identity.DisableOAuthClient(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	e.WantAccess(t, token.AccessToken, false, "a token of a disabled app")
	_, err = e.exchange(ctx, e.sign(t), "")
	wantOAuthError(t, err, appidentity.OAuthInvalidClient, "a disabled app")
	if _, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, id, trustInput("read")); !errors.Is(err, appidentity.ErrOAuthAppDisabled) {
		t.Errorf("CreateOAuthAppTrust(disabled app) = %v, want ErrOAuthAppDisabled", err)
	}
	if list := e.trusts(t); len(list) != 1 {
		t.Errorf("trusts of a disabled app = %+v, want the one it has", list)
	}
	if err := e.Identity.EnableOAuthClient(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	e.wantToken(t, e.sign(t), "", "read")

	if err := e.Identity.DeleteOwnOAuthApp(ctx, e.alice.User.ID, id); err != nil {
		t.Fatal(err)
	}
	_, err = e.exchange(ctx, e.sign(t), "")
	wantOAuthError(t, err, appidentity.OAuthInvalidClient, "a deleted app")
	if _, err := e.Identity.OAuthAppTrusts(ctx, e.alice.User.ID, id); !errors.Is(err, appidentity.ErrNotFound) {
		t.Errorf("OAuthAppTrusts(deleted app) = %v, want ErrNotFound", err)
	}
	if _, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, id, trustInput("read")); !errors.Is(err, appidentity.ErrNotFound) {
		t.Errorf("CreateOAuthAppTrust(deleted app) = %v, want ErrNotFound", err)
	}
}

func trustOtherRegistrations(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	e.Identity = e.service(func(d *appidentity.Deps) {
		d.DynamicClientRegistration = func(context.Context) (bool, error) { return true, nil }
	})
	if err := e.Identity.EnsureWebClient(ctx); err != nil {
		t.Fatal(err)
	}
	e.trust(t, trustInput("read"))
	dynamic := e.registerDynamic(t, e.Identity)
	before := e.fetches()
	for name, clientID := range map[string]string{
		"a dynamic client": dynamic.Client.ClientID, "the web client": appidentity.DefaultWebClientID, "a metadata document": "https://app.example/client.json",
	} {
		_, err := e.Identity.ExchangeJWT(ctx, appidentity.JWTExchange{ClientCredentials: appidentity.ClientCredentials{ClientID: clientID}, Assertion: e.sign(t)})
		var oe *appidentity.OAuthError
		if !errors.As(err, &oe) || oe.Code != appidentity.OAuthInvalidClient && oe.Code != appidentity.OAuthInvalidGrant {
			t.Errorf("ExchangeJWT of %s = %v, want invalid_client or invalid_grant", name, err)
		}
		if stored, _, err := e.H.Identity.FindOAuthClient(ctx, clientID); err == nil {
			if _, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, stored.ID, trustInput("read")); !errors.Is(err, appidentity.ErrNotFound) {
				t.Errorf("CreateOAuthAppTrust of %s = %v, want ErrNotFound", name, err)
			}
		}
	}
	if n := e.fetches() - before; n != 0 {
		t.Errorf("clients without trusts made %d requests, want none", n)
	}
}

func trustDeletion(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	alice, id := e.alice.User.ID, e.app.Client.ID
	first := e.trust(t, trustInput("read"))
	token := e.wantToken(t, e.sign(t), "", "read")
	second := e.trust(t, trustInput("read write:statuses"))
	kept := e.wantToken(t, e.sign(t), "write:statuses", "write:statuses")
	own, err := e.Identity.IssueOAuthAppTokens(ctx, alice, id, "read")
	if err != nil {
		t.Fatal(err)
	}
	// Attempts of other JWTs push the one of the token out of the list.
	for range identity.MaxOAuthAppTrustAttempts + 5 {
		_, _ = e.exchange(ctx, e.sign(t, "sub", "someone"), "")
	}
	for _, a := range e.trusts(t)[0].Attempts {
		if a.Outcome == identity.TrustOutcomeIssued {
			t.Fatalf("attempt %+v is still listed, want it trimmed", a)
		}
	}
	e.WantAccess(t, token.AccessToken, true, "a token before the deletion of its trust")

	if err := e.Identity.DeleteOAuthAppTrust(ctx, alice, id, first.ID); err != nil {
		t.Fatalf("DeleteOAuthAppTrust = %v", err)
	}
	e.WantAccess(t, token.AccessToken, false, "a token of a deleted trust")
	e.WantAccess(t, kept.AccessToken, true, "a token of another trust")
	e.WantAccess(t, own.AccessToken, true, "a token that the owner issued")
	if list := e.trusts(t); len(list) != 1 || list[0].ID != second.ID {
		t.Errorf("OAuthAppTrusts = %+v, want the second alone", list)
	}
	if err := e.Identity.DeleteOAuthAppTrust(ctx, alice, id, first.ID); !errors.Is(err, appidentity.ErrNotFound) {
		t.Errorf("DeleteOAuthAppTrust again = %v, want ErrNotFound", err)
	}
	if err := e.Identity.DeleteOAuthAppTrust(ctx, alice, id, second.ID); err != nil {
		t.Fatal(err)
	}
	before := e.fetches()
	e.Clock.Advance(2 * time.Hour)
	_, err = e.exchange(ctx, e.sign(t), "")
	wantOAuthError(t, err, appidentity.OAuthInvalidGrant, "a JWT after the deletion of every trust")
	if n := e.fetches() - before; n != 0 {
		t.Errorf("a deleted trust made %d requests, want none", n)
	}
}

func trustOwnership(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	bob := e.Register(t, "bob").User.ID
	bobs := e.registerOwnApp(t, bob, false)
	other := e.registerOwnApp(t, e.alice.User.ID, false)
	created := e.trust(t, trustInput("read"))
	if _, err := e.Identity.OAuthAppTrusts(ctx, bob, e.app.Client.ID); !errors.Is(err, appidentity.ErrNotFound) {
		t.Errorf("OAuthAppTrusts(another user) = %v, want ErrNotFound", err)
	}
	if _, err := e.Identity.CreateOAuthAppTrust(ctx, bob, e.app.Client.ID, trustInput("read")); !errors.Is(err, appidentity.ErrNotFound) {
		t.Errorf("CreateOAuthAppTrust(another user) = %v, want ErrNotFound", err)
	}
	for _, tc := range []struct{ name, userID, appID, trustID string }{
		{"another user", bob, e.app.Client.ID, created.ID},
		{"another user's trust under an own app", bob, bobs.Client.ID, created.ID},
		{"a trust of another app", e.alice.User.ID, other.Client.ID, created.ID},
		{"an unknown trust", e.alice.User.ID, e.app.Client.ID, testkit.NamedID("unknown")},
		{"an unknown app", e.alice.User.ID, testkit.NamedID("unknown"), created.ID},
	} {
		if err := e.Identity.DeleteOAuthAppTrust(ctx, tc.userID, tc.appID, tc.trustID); !errors.Is(err, appidentity.ErrNotFound) {
			t.Errorf("DeleteOAuthAppTrust(%s) = %v, want ErrNotFound", tc.name, err)
		}
	}
	if list := e.trusts(t); len(list) != 1 {
		t.Errorf("OAuthAppTrusts = %+v, want the trust kept", list)
	}
	if list, err := e.Identity.OAuthAppTrusts(ctx, bob, bobs.Client.ID); err != nil || len(list) != 0 {
		t.Errorf("OAuthAppTrusts(an app without trusts) = %+v, %v; want none", list, err)
	}
}

func trustKeepsLatestAttempts(t *testing.T, e *trustEnv) {
	e.trust(t, trustInput("read"))
	const extra = 5
	for i := range identity.MaxOAuthAppTrustAttempts + extra {
		e.Clock.Advance(time.Second)
		e.wantToken(t, e.sign(t, "jti", fmt.Sprintf("run-%d", i)), "", "read")
	}
	got := e.trusts(t)[0].Attempts
	if len(got) != identity.MaxOAuthAppTrustAttempts {
		t.Fatalf("attempts = %d, want %d", len(got), identity.MaxOAuthAppTrustAttempts)
	}
	for i, a := range got {
		if want := fmt.Sprintf("run-%d", identity.MaxOAuthAppTrustAttempts+extra-1-i); a.JWTID != want {
			t.Errorf("attempt %d = %s, want %s: the latest, newest first", i, a.JWTID, want)
		}
	}
}

func trustPurge(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	purger := appidentity.NewAuthRecordPurger(appidentity.AuthRecordPurgeDeps{UnitOfWork: e.H.UnitOfWork, Repository: e.H.Identity, Clock: e.Clock})
	run := func() {
		t.Helper()
		if _, err := purger.Run(ctx); err != nil {
			t.Fatalf("Run = %v", err)
		}
	}
	wantAttempts := func(when string, want ...string) {
		t.Helper()
		var got []string
		for _, a := range e.trusts(t)[0].Attempts {
			got = append(got, a.JWTID)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("attempts %s = %v, want %v", when, got, want)
		}
	}
	e.trust(t, trustInput("read"))
	issuedAt := e.Clock.Now()
	e.wantToken(t, e.sign(t, "jti", "first"), "", "read")
	e.Clock.Advance(24 * time.Hour)
	_, _ = e.exchange(ctx, e.sign(t, "jti", "second", "sub", "someone"), "")

	e.Clock.Advance(appidentity.OAuthAppTrustAttemptRetention - 24*time.Hour - time.Second)
	run()
	wantAttempts("before 14 days", "second", "first")
	e.Clock.Advance(2 * time.Second)
	run()
	wantAttempts("14 days after the first", "second")
	// The token's own records go later; the time of the last token stays.
	e.Clock.Advance(2 * appidentity.AuthRecordRetention)
	run()
	wantAttempts("long after both")
	if got := e.trusts(t)[0].LastIssuedAt; got == nil || !got.Equal(issuedAt) {
		t.Errorf("LastIssuedAt after the purge = %v, want %v", got, issuedAt)
	}
	e.wantToken(t, e.sign(t), "", "read")
}

func trustLimit(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	first := e.trust(t, trustInput("read"))
	for range identity.MaxOAuthAppTrusts - 1 {
		e.trust(t, trustInput("read"))
	}
	if _, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, trustInput("read")); !errors.Is(err, appidentity.ErrTooManyOAuthAppTrusts) {
		t.Errorf("CreateOAuthAppTrust(11th) = %v, want ErrTooManyOAuthAppTrusts", err)
	}
	other := e.registerOwnApp(t, e.alice.User.ID, false)
	if _, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, other.Client.ID, trustInput("read")); err != nil {
		t.Errorf("CreateOAuthAppTrust(another app) = %v", err)
	}
	if err := e.Identity.DeleteOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, first.ID); err != nil {
		t.Fatal(err)
	}
	e.trust(t, trustInput("read"))
}

func trustLimitConcurrently(t *testing.T, e *trustEnv) {
	for range identity.MaxOAuthAppTrusts - 1 {
		e.trust(t, trustInput("read"))
	}
	const racers = 6
	errs := make([]error, racers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range racers {
		wg.Go(func() {
			<-start
			_, errs[i] = e.Identity.CreateOAuthAppTrust(t.Context(), e.alice.User.ID, e.app.Client.ID, trustInput("read"))
		})
	}
	close(start)
	wg.Wait()
	created := 0
	for _, err := range errs {
		if err == nil {
			created++
		} else if !errors.Is(err, appidentity.ErrTooManyOAuthAppTrusts) {
			t.Errorf("a concurrent CreateOAuthAppTrust = %v, want ErrTooManyOAuthAppTrusts", err)
		}
	}
	if n := len(e.trusts(t)); created != 1 || n != identity.MaxOAuthAppTrusts {
		t.Errorf("%d concurrent creations succeeded and the app has %d trusts, want 1 and %d", created, n, identity.MaxOAuthAppTrusts)
	}
}

func trustConfirmation(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	alice := e.alice.User.ID
	create := func(c appidentity.Confirmation) error {
		in := trustInput("read")
		in.Confirmation = c
		_, err := e.Identity.CreateOAuthAppTrust(ctx, alice, e.app.Client.ID, in)
		return err
	}
	key, _ := e.registerPasskeyWith(t, alice, "phone", appidentity.Confirmation{Password: sessionPassword})
	expired := e.confirmWithPasskey(t, alice, key)
	e.Clock.Advance(appidentity.PasskeyCeremonyTTL)
	for _, tc := range []struct {
		name string
		c    appidentity.Confirmation
		want error
	}{
		{"a wrong password", appidentity.Confirmation{Password: "wrong"}, appidentity.ErrWrongPassword},
		{"an unknown passkey", e.confirmWithPasskey(t, alice, NewFakePasskey(alice)), appidentity.ErrInvalidPasskey},
		{"an expired passkey confirmation", expired, appidentity.ErrPasskeyConfirmationExpired},
	} {
		if err := create(tc.c); !errors.Is(err, tc.want) {
			t.Errorf("CreateOAuthAppTrust with %s = %v, want %v", tc.name, err, tc.want)
		}
	}
	if err := create(appidentity.Confirmation{}); err == nil {
		t.Error("CreateOAuthAppTrust without a confirmation = nil, want an error")
	}
	if n := e.fetches(); n != 0 {
		t.Errorf("unconfirmed creations made %d requests, want none", n)
	}
	if list := e.trusts(t); len(list) != 0 {
		t.Errorf("OAuthAppTrusts after unconfirmed creations = %+v, want none", list)
	}
	e.Clock.Advance(2 * appidentity.OAuthAppTrustConfirmationLimit.Window)
	c := e.confirmWithPasskey(t, alice, key)
	if err := create(c); err != nil {
		t.Errorf("CreateOAuthAppTrust with a passkey = %v", err)
	}
	if err := create(c); !errors.Is(err, appidentity.ErrPasskeyConfirmationExpired) {
		t.Errorf("CreateOAuthAppTrust with a used passkey confirmation = %v, want ErrPasskeyConfirmationExpired", err)
	}
	if err := create(appidentity.Confirmation{Password: sessionPassword}); err != nil {
		t.Errorf("CreateOAuthAppTrust with the password = %v", err)
	}
}

func trustConfirmationLimit(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	wrong := trustInput("read")
	wrong.Confirmation.Password = "wrong"
	for i := range appidentity.OAuthAppTrustConfirmationLimit.Max {
		if _, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, wrong); !errors.Is(err, appidentity.ErrWrongPassword) {
			t.Fatalf("wrong confirmation %d = %v, want ErrWrongPassword", i, err)
		}
	}
	var limited *kernel.RateLimitedError
	if _, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, trustInput("read")); !errors.As(err, &limited) {
		t.Errorf("the right password after %d wrong ones = %v, want a *kernel.RateLimitedError", appidentity.OAuthAppTrustConfirmationLimit.Max, err)
	}
	bob := e.Register(t, "bob").User.ID
	if _, err := e.Identity.CreateOAuthAppTrust(ctx, bob, e.registerOwnApp(t, bob, false).Client.ID, trustInput("read")); err != nil {
		t.Errorf("CreateOAuthAppTrust of another user = %v", err)
	}
	e.Clock.Advance(2 * appidentity.OAuthAppTrustConfirmationLimit.Window)
	e.trust(t, trustInput("read"))
}

func trustCreateLimit(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	at := e.Clock.Now()
	for range appidentity.OAuthAppTrustCreateLimit.Max {
		got, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, trustInput("read"))
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Identity.DeleteOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, got.ID); err != nil {
			t.Fatal(err)
		}
	}
	if !e.Clock.Now().Equal(at) {
		t.Fatal("the clock moved")
	}
	var limited *kernel.RateLimitedError
	if _, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, trustInput("read")); !errors.As(err, &limited) || limited.RetryAfter <= 0 {
		t.Errorf("CreateOAuthAppTrust(21st in an hour) = %v, want a *kernel.RateLimitedError with a wait", err)
	}
	e.Clock.Advance(2 * appidentity.OAuthAppTrustCreateLimit.Window)
	e.trust(t, trustInput("read"))
}

func trustRefusedCreations(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	create := func(edit func(*appidentity.OAuthAppTrustInput)) error {
		in := trustInput("read")
		edit(&in)
		_, err := e.Identity.CreateOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, in)
		return err
	}
	for _, tc := range []struct {
		name string
		edit func(*appidentity.OAuthAppTrustInput)
		want error
	}{
		{"an http issuer", func(in *appidentity.OAuthAppTrustInput) { in.Issuer = "http://idp.example" }, identity.ErrInvalidOAuthAppTrustIssuer},
		{"no subject", func(in *appidentity.OAuthAppTrustInput) { in.Subjects = nil }, identity.ErrInvalidOAuthAppTrustSubjects},
		{"a reserved claim", func(in *appidentity.OAuthAppTrustInput) {
			in.Claims = []identity.OAuthAppTrustClaim{{Name: "aud", Values: []string{"x"}}}
		}, identity.ErrOAuthAppTrustReservedClaim},
		{"an issuer without a document", func(in *appidentity.OAuthAppTrustInput) { in.Issuer = FakeOIDCIssuer + "/other" }, appidentity.ErrOAuthAppTrustIssuerUnusable},
	} {
		if err := create(tc.edit); !errors.Is(err, tc.want) {
			t.Errorf("CreateOAuthAppTrust with %s = %v, want %v", tc.name, err, tc.want)
		}
	}
	e.idp.SetDiscovery("issuer", "https://evil.example")
	if err := create(func(*appidentity.OAuthAppTrustInput) {}); !errors.Is(err, appidentity.ErrOAuthAppTrustIssuerUnusable) {
		t.Errorf("CreateOAuthAppTrust with a document of another issuer = %v, want ErrOAuthAppTrustIssuerUnusable", err)
	}
	e.idp.SetDiscovery("issuer", FakeOIDCIssuer)
	e.idp.Refuse()
	if err := create(func(*appidentity.OAuthAppTrustInput) {}); !errors.Is(err, appidentity.ErrOAuthAppTrustIssuerUnusable) {
		t.Errorf("CreateOAuthAppTrust with an issuer that cannot be reached = %v, want ErrOAuthAppTrustIssuerUnusable", err)
	}
	if list := e.trusts(t); len(list) != 0 {
		t.Errorf("OAuthAppTrusts after refused creations = %+v, want none", list)
	}
}

// trustRevocation checks that a confidential app revokes the tokens of its trusts without its
// secret, and nothing else (RFC 7009 §2.1).
func trustRevocation(t *testing.T, e *trustEnv) {
	ctx := t.Context()
	created := e.trust(t, trustInput("read"))
	jwt := e.sign(t)
	id := appidentity.ClientCredentials{ClientID: e.app.Client.ClientID}
	revoke := func(c appidentity.ClientCredentials, token string) error {
		return e.Identity.RevokeToken(ctx, appidentity.RevokeRequest{ClientCredentials: c, Token: token})
	}
	token, sibling := e.wantToken(t, jwt, "", "read"), e.wantToken(t, jwt, "", "read")
	wrong := id
	wrong.ClientSecret = "wrong"
	wantOAuthError(t, revoke(wrong, token.AccessToken), appidentity.OAuthInvalidClient, "revoking with a wrong secret")
	e.WantAccess(t, token.AccessToken, true, "a token after a refused revocation")
	for range 2 {
		if err := revoke(id, token.AccessToken); err != nil {
			t.Errorf("RevokeToken without the secret = %v", err)
		}
	}
	e.WantAccess(t, token.AccessToken, false, "a revoked token")
	e.WantAccess(t, sibling.AccessToken, true, "another token of the trust")

	own, err := e.Identity.IssueOAuthAppTokens(ctx, e.alice.User.ID, e.app.Client.ID, "read")
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := *e // another confidential app with a trust of its own
	elsewhere.app = e.registerOwnApp(t, e.alice.User.ID, true)
	elsewhere.trust(t, trustInput("read"))
	foreign := elsewhere.wantToken(t, jwt, "", "read")
	var first *appidentity.OAuthError
	for name, raw := range map[string]string{
		"a token that the owner issued": own.AccessToken, "a refresh token": own.RefreshToken,
		"a token of another app's trust": foreign.AccessToken, "an unknown token": "my_at_unknown", "no token": "",
	} {
		err := revoke(id, raw)
		wantOAuthError(t, err, appidentity.OAuthInvalidClient, "revoking "+name)
		var oe *appidentity.OAuthError
		if errors.As(err, &oe) {
			if first == nil {
				first = oe
			}
			if *oe != *first {
				t.Errorf("revoking %s = %+v, want %+v as for every other token", name, *oe, *first)
			}
		}
	}
	e.WantAccess(t, own.AccessToken, true, "a token that the owner issued")
	e.WantAccess(t, foreign.AccessToken, true, "a token of another app's trust")

	if err := e.Identity.DeleteOAuthAppTrust(ctx, e.alice.User.ID, e.app.Client.ID, created.ID); err != nil {
		t.Fatal(err)
	}
	if err := revoke(id, sibling.AccessToken); err != nil {
		t.Errorf("RevokeToken after the deletion of the trust = %v", err)
	}
	if err := e.Identity.DisableOAuthClient(ctx, e.app.Client.ID, ""); err != nil {
		t.Fatal(err)
	}
	wantOAuthError(t, revoke(id, sibling.AccessToken), appidentity.OAuthInvalidClient, "revoking as a disabled app")
}
