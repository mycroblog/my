// SPDX-License-Identifier: AGPL-3.0-only

package identity_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/domain/identity"
)

const (
	trustIssuer   = "https://ci.example"
	trustAudience = "https://social.example"
)

var trustNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// trustGrant returns a JWT in force at trustNow with the claims of edit, raw JSON by name, over the
// usual ones; an empty value removes the claim.
func trustGrant(typ string, edit map[string]string) identity.JWTGrant {
	claims := map[string]string{
		"iss": `"` + trustIssuer + `"`, "sub": `"repo:octo/app"`, "aud": `"` + trustAudience + `"`, "jti": `"run-1"`,
		"iat": fmt.Sprint(trustNow.Unix()), "exp": fmt.Sprint(trustNow.Add(5 * time.Minute).Unix()),
		"repository": `"octo/app"`, "run_number": `123`, "protected": `true`,
	}
	maps.Copy(claims, edit)
	g := identity.JWTGrant{Type: typ, Claims: map[string]json.RawMessage{}}
	for k, v := range claims {
		if v != "" {
			g.Claims[k] = json.RawMessage(v)
		}
	}
	return g
}

func TestValidateOAuthAppTrustSettings(t *testing.T) {
	many := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("v%d", i)
		}
		return out
	}
	claims := func(n int) []identity.OAuthAppTrustClaim {
		out := make([]identity.OAuthAppTrustClaim, n)
		for i := range out {
			out[i] = identity.OAuthAppTrustClaim{Name: fmt.Sprintf("c%d", i), Values: []string{"v"}}
		}
		return out
	}
	one := func(name string, values ...string) []identity.OAuthAppTrustClaim {
		return []identity.OAuthAppTrustClaim{{Name: name, Values: values}}
	}
	long := strings.Repeat("あ", identity.MaxOAuthAppTrustValueLength)
	for _, tc := range []struct {
		name string
		edit func(*identity.OAuthAppTrustSettings)
		want error
	}{
		{"the usual settings", func(*identity.OAuthAppTrustSettings) {}, nil},
		{"an issuer with a path and a port", func(s *identity.OAuthAppTrustSettings) { s.Issuer = "https://ci.example:8443/realms/a" }, nil},
		{"the most subjects", func(s *identity.OAuthAppTrustSettings) { s.Subjects = many(identity.MaxOAuthAppTrustValues) }, nil},
		{"the longest subject", func(s *identity.OAuthAppTrustSettings) { s.Subjects = []string{long} }, nil},
		{"the most claims", func(s *identity.OAuthAppTrustSettings) { s.Claims = claims(identity.MaxOAuthAppTrustValues) }, nil},
		{"the most values", func(s *identity.OAuthAppTrustSettings) {
			s.Claims = one("ref", many(identity.MaxOAuthAppTrustValues)...)
		}, nil},
		{"the longest name", func(s *identity.OAuthAppTrustSettings) {
			s.Claims = one(strings.Repeat("n", identity.MaxOAuthAppTrustClaimNameLength), "v")
		}, nil},

		{"no issuer", func(s *identity.OAuthAppTrustSettings) { s.Issuer = "" }, identity.ErrInvalidOAuthAppTrustIssuer},
		{"an http issuer", func(s *identity.OAuthAppTrustSettings) { s.Issuer = "http://ci.example" }, identity.ErrInvalidOAuthAppTrustIssuer},
		{"a relative issuer", func(s *identity.OAuthAppTrustSettings) { s.Issuer = "ci.example" }, identity.ErrInvalidOAuthAppTrustIssuer},
		{"an issuer without a host", func(s *identity.OAuthAppTrustSettings) { s.Issuer = "https:///a" }, identity.ErrInvalidOAuthAppTrustIssuer},
		{"an issuer with a query", func(s *identity.OAuthAppTrustSettings) { s.Issuer = "https://ci.example/?a=b" }, identity.ErrInvalidOAuthAppTrustIssuer},
		{"an issuer with an empty query", func(s *identity.OAuthAppTrustSettings) { s.Issuer = "https://ci.example/?" }, identity.ErrInvalidOAuthAppTrustIssuer},
		{"an issuer with a fragment", func(s *identity.OAuthAppTrustSettings) { s.Issuer = "https://ci.example/#a" }, identity.ErrInvalidOAuthAppTrustIssuer},
		{"an issuer with user info", func(s *identity.OAuthAppTrustSettings) { s.Issuer = "https://a:b@ci.example" }, identity.ErrInvalidOAuthAppTrustIssuer},
		{"a long issuer", func(s *identity.OAuthAppTrustSettings) {
			s.Issuer = "https://ci.example/" + strings.Repeat("a", identity.MaxOAuthAppTrustIssuerLength)
		}, identity.ErrInvalidOAuthAppTrustIssuer},

		{"no subject", func(s *identity.OAuthAppTrustSettings) { s.Subjects = nil }, identity.ErrInvalidOAuthAppTrustSubjects},
		{"an empty subject", func(s *identity.OAuthAppTrustSettings) { s.Subjects = []string{"a", ""} }, identity.ErrInvalidOAuthAppTrustSubjects},
		{"too many subjects", func(s *identity.OAuthAppTrustSettings) { s.Subjects = many(identity.MaxOAuthAppTrustValues + 1) }, identity.ErrInvalidOAuthAppTrustSubjects},
		{"a long subject", func(s *identity.OAuthAppTrustSettings) { s.Subjects = []string{long + "x"} }, identity.ErrInvalidOAuthAppTrustSubjects},
		{"a subject with a NUL", func(s *identity.OAuthAppTrustSettings) { s.Subjects = []string{"a\x00"} }, identity.ErrInvalidOAuthAppTrustSubjects},

		{"too many claims", func(s *identity.OAuthAppTrustSettings) { s.Claims = claims(identity.MaxOAuthAppTrustValues + 1) }, identity.ErrInvalidOAuthAppTrustClaims},
		{"a claim without a name", func(s *identity.OAuthAppTrustSettings) { s.Claims = one("", "v") }, identity.ErrInvalidOAuthAppTrustClaims},
		{"a claim with a long name", func(s *identity.OAuthAppTrustSettings) {
			s.Claims = one(strings.Repeat("n", identity.MaxOAuthAppTrustClaimNameLength+1), "v")
		}, identity.ErrInvalidOAuthAppTrustClaims},
		{"a claim without values", func(s *identity.OAuthAppTrustSettings) { s.Claims = one("ref") }, identity.ErrInvalidOAuthAppTrustClaims},
		{"a claim with an empty value", func(s *identity.OAuthAppTrustSettings) { s.Claims = one("ref", "") }, identity.ErrInvalidOAuthAppTrustClaims},
		{"a claim with too many values", func(s *identity.OAuthAppTrustSettings) {
			s.Claims = one("ref", many(identity.MaxOAuthAppTrustValues+1)...)
		}, identity.ErrInvalidOAuthAppTrustClaims},
		{"a claim with a long value", func(s *identity.OAuthAppTrustSettings) { s.Claims = one("ref", long+"x") }, identity.ErrInvalidOAuthAppTrustClaims},
		{"a claim named twice", func(s *identity.OAuthAppTrustSettings) { s.Claims = append(one("ref", "a"), one("ref", "b")...) }, identity.ErrOAuthAppTrustRepeatedClaim},
	} {
		in := identity.OAuthAppTrustSettings{Issuer: trustIssuer, Subjects: []string{"repo:octo/app"}, Claims: one("ref", "main")}
		tc.edit(&in)
		if _, err := identity.ValidateOAuthAppTrustSettings(in); !errors.Is(err, tc.want) {
			t.Errorf("%s: ValidateOAuthAppTrustSettings = %v, want %v", tc.name, err, tc.want)
		}
	}
	for _, name := range []string{"iss", "sub", "aud", "exp", "nbf", "iat", "jti"} {
		in := identity.OAuthAppTrustSettings{Issuer: trustIssuer, Subjects: []string{"s"}, Claims: one(name, "v")}
		_, err := identity.ValidateOAuthAppTrustSettings(in)
		if !errors.Is(err, identity.ErrOAuthAppTrustReservedClaim) || !errors.Is(err, identity.ErrInvalidOAuthAppTrustClaims) {
			t.Errorf("a condition on %s = %v, want ErrOAuthAppTrustReservedClaim", name, err)
		}
	}

	// Repeated values go, and nothing is trimmed or folded.
	got, err := identity.ValidateOAuthAppTrustSettings(identity.OAuthAppTrustSettings{
		Issuer: trustIssuer + "/", Subjects: []string{" a", "a", " a", "A"}, Claims: one("ref", "x", "x ", "x"),
	})
	if err != nil || got.Issuer != trustIssuer+"/" || !slices.Equal(got.Subjects, []string{" a", "a", "A"}) ||
		len(got.Claims) != 1 || !slices.Equal(got.Claims[0].Values, []string{"x", "x "}) {
		t.Errorf("ValidateOAuthAppTrustSettings = %+v, %v; want the values as entered without repeats", got, err)
	}
}

func TestJWTGrantCheck(t *testing.T) {
	const skew = time.Minute
	at := func(d time.Duration) string { return fmt.Sprint(trustNow.Add(d).Unix()) }
	for _, tc := range []struct {
		name string
		typ  string
		edit map[string]string
		want identity.OAuthAppTrustOutcome
	}{
		{"typ JWT", "JWT", nil, ""},
		{"typ jwt", "jwt", nil, ""},
		{"no typ", "", nil, ""},
		{"typ authorization-grant+jwt", "authorization-grant+jwt", nil, ""},
		{"the audience as the only one of a list", "JWT", map[string]string{"aud": `["` + trustAudience + `"]`}, ""},
		{"a lifetime of 24 hours", "JWT", map[string]string{"iat": at(-time.Hour), "exp": at(23 * time.Hour)}, ""},
		{"expired within the leeway", "JWT", map[string]string{"iat": at(-time.Hour), "exp": at(-30 * time.Second)}, ""},
		{"issued within the leeway", "JWT", map[string]string{"iat": at(30 * time.Second)}, ""},
		{"an nbf in the past", "JWT", map[string]string{"nbf": at(-time.Second)}, ""},
		{"times with a fraction", "JWT", map[string]string{"iat": at(-time.Second) + ".5", "exp": at(time.Minute) + ".5"}, ""},

		{"an access token", "at+jwt", nil, identity.TrustOutcomeType},
		{"a logout token", "logout+jwt", nil, identity.TrustOutcomeType},

		{"no aud", "JWT", map[string]string{"aud": ""}, identity.TrustOutcomeAudience},
		{"another aud", "JWT", map[string]string{"aud": `"https://other.example"`}, identity.TrustOutcomeAudience},
		{"an aud with a slash", "JWT", map[string]string{"aud": `"` + trustAudience + `/"`}, identity.TrustOutcomeAudience},
		{"several audiences", "JWT", map[string]string{"aud": `["` + trustAudience + `","https://other.example"]`}, identity.TrustOutcomeAudience},
		{"an empty list of audiences", "JWT", map[string]string{"aud": `[]`}, identity.TrustOutcomeAudience},
		{"an aud that is a number", "JWT", map[string]string{"aud": `1`}, identity.TrustOutcomeAudience},

		{"no exp", "JWT", map[string]string{"exp": ""}, identity.TrustOutcomeLifetime},
		{"no iat", "JWT", map[string]string{"iat": ""}, identity.TrustOutcomeLifetime},
		{"a null exp", "JWT", map[string]string{"exp": "null"}, identity.TrustOutcomeLifetime},
		{"an exp that is a string", "JWT", map[string]string{"exp": `"` + at(time.Minute) + `"`}, identity.TrustOutcomeLifetime},
		{"expired", "JWT", map[string]string{"iat": at(-time.Hour), "exp": at(-skew - time.Second)}, identity.TrustOutcomeLifetime},
		{"issued in the future", "JWT", map[string]string{"iat": at(skew + time.Second)}, identity.TrustOutcomeLifetime},
		{"not valid yet", "JWT", map[string]string{"nbf": at(skew + time.Second)}, identity.TrustOutcomeLifetime},
		{"an nbf that is a string", "JWT", map[string]string{"nbf": `"soon"`}, identity.TrustOutcomeLifetime},
		{"over 24 hours", "JWT", map[string]string{"iat": at(-time.Hour), "exp": at(23*time.Hour + time.Second)}, identity.TrustOutcomeLifetime},
		{"an exp that overflows", "JWT", map[string]string{"exp": "1e300"}, identity.TrustOutcomeLifetime},
		{"an iat long ago that overflows", "JWT", map[string]string{"iat": "-9223372036854775808"}, identity.TrustOutcomeLifetime},

		{"the first failed check, type", "x", map[string]string{"aud": "", "exp": ""}, identity.TrustOutcomeType},
		{"the first failed check, audience", "", map[string]string{"aud": "", "exp": ""}, identity.TrustOutcomeAudience},
	} {
		if got := trustGrant(tc.typ, tc.edit).Check(trustAudience, trustNow, skew); got != tc.want {
			t.Errorf("%s: Check = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestOAuthAppTrustMatch(t *testing.T) {
	trust := identity.OAuthAppTrust{
		OAuthAppTrustSettings: identity.OAuthAppTrustSettings{
			Issuer: trustIssuer, Subjects: []string{"repo:octo/other", "repo:octo/app"},
			Claims: []identity.OAuthAppTrustClaim{
				{Name: "repository", Values: []string{"octo/other", "octo/app"}},
				{Name: "run_number", Values: []string{"123"}},
				{Name: "protected", Values: []string{"true"}},
			},
		},
		Scope: "read:statuses write:statuses",
	}
	for _, tc := range []struct {
		name              string
		edit              map[string]string
		requested, client identity.Scope
		want              identity.OAuthAppTrustMatch
	}{
		{"every condition", nil, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeIssued, Scope: "read:statuses write:statuses"}},
		{"a narrower request", nil, "read:statuses", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeIssued, Scope: "read:statuses"}},
		{"a client narrowed later", nil, "", "read", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeIssued, Scope: "read:statuses"}},
		{"a number given as a string", map[string]string{"run_number": `"123"`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeIssued, Scope: "read:statuses write:statuses"}},

		{"sub in another case", map[string]string{"sub": `"repo:Octo/app"`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeSubject}},
		{"sub with more after it", map[string]string{"sub": `"repo:octo/app2"`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeSubject}},
		{"a prefix of sub", map[string]string{"sub": `"repo:octo/"`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeSubject}},
		{"sub with a space", map[string]string{"sub": `"repo:octo/app "`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeSubject}},
		{"no sub", map[string]string{"sub": ""}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeSubject}},
		{"a sub that is a list", map[string]string{"sub": `["repo:octo/app"]`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeSubject}},

		{"no claim", map[string]string{"repository": ""}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeClaim, Claim: "repository"}},
		{"another value", map[string]string{"repository": `"octo/apps"`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeClaim, Claim: "repository"}},
		{"a claim that is a list", map[string]string{"repository": `["octo/app"]`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeClaim, Claim: "repository"}},
		{"a claim that is an object", map[string]string{"repository": `{"octo/app":"octo/app"}`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeClaim, Claim: "repository"}},
		{"a null claim", map[string]string{"protected": `null`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeClaim, Claim: "protected"}},
		{"another number", map[string]string{"run_number": `1234`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeClaim, Claim: "run_number"}},
		{"another boolean", map[string]string{"protected": `false`}, "", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeClaim, Claim: "protected"}},

		{"a request beyond the trust", nil, "read", "read write", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeScope}},
		{"a request beyond the client now", nil, "write:statuses", "read", identity.OAuthAppTrustMatch{Outcome: identity.TrustOutcomeScope}},
	} {
		if got := trust.Match(trustGrant("JWT", tc.edit), tc.requested, tc.client); got != tc.want {
			t.Errorf("%s: Match = %+v, want %+v", tc.name, got, tc.want)
		}
	}

	// A number larger than a float64 holds exactly is compared as it is written.
	big := identity.OAuthAppTrust{Scope: "read", OAuthAppTrustSettings: identity.OAuthAppTrustSettings{
		Subjects: []string{"repo:octo/app"}, Claims: []identity.OAuthAppTrustClaim{{Name: "run_id", Values: []string{"9007199254740993"}}},
	}}
	for raw, want := range map[string]identity.OAuthAppTrustOutcome{
		"9007199254740993": identity.TrustOutcomeIssued, "9007199254740992": identity.TrustOutcomeClaim,
	} {
		if got := big.Match(trustGrant("JWT", map[string]string{"run_id": raw}), "", "read"); got.Outcome != want {
			t.Errorf("run_id %s: Match = %+v, want %s", raw, got, want)
		}
	}
}

func TestOAuthAppTrustMatchFurther(t *testing.T) {
	order := []identity.OAuthAppTrustOutcome{
		identity.TrustOutcomeSubject, identity.TrustOutcomeClaim, identity.TrustOutcomeScope, identity.TrustOutcomeIssued,
	}
	for i, a := range order {
		for j, b := range order {
			if got := (identity.OAuthAppTrustMatch{Outcome: a}).Further(identity.OAuthAppTrustMatch{Outcome: b}); got != (i > j) {
				t.Errorf("%s.Further(%s) = %v, want %v", a, b, got, i > j)
			}
		}
	}
}

func TestJWTGrantAttempt(t *testing.T) {
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	got := trustGrant("JWT", nil).Attempt("a1", "t1", identity.TrustOutcomeClaim, "ref", trustNow)
	want := identity.OAuthAppTrustAttempt{ID: "a1", TrustID: "t1", Outcome: identity.TrustOutcomeClaim, Claim: "ref", Subject: "repo:octo/app", JWTID: "run-1", AttemptedAt: trustNow}
	if got != want {
		t.Errorf("Attempt = %+v, want %+v", got, want)
	}
	// They are cut by characters, not bytes.
	long := trustGrant("JWT", map[string]string{"sub": quote(strings.Repeat("あ", 1025)), "jti": quote(strings.Repeat("い", 257))})
	if got := long.Attempt("a", "t", identity.TrustOutcomeSubject, "", trustNow); got.Subject != strings.Repeat("あ", 1024) || got.JWTID != strings.Repeat("い", 256) {
		t.Errorf("Attempt = %d and %d bytes, want 1024 and 256 characters", len(got.Subject), len(got.JWTID))
	}
	none := trustGrant("JWT", map[string]string{"sub": "", "jti": "7"})
	if got := none.Attempt("a", "t", identity.TrustOutcomeSubject, "", trustNow); got.Subject != "" {
		t.Errorf("Attempt without a sub = %+v, want an empty subject", got)
	}
}

func TestParseUnverifiedJWT(t *testing.T) {
	b64 := base64.RawURLEncoding.EncodeToString
	raw := b64([]byte(`{"alg":"RS256"}`)) + "." + b64([]byte(`{"iss":"https://ci.example"}`)) + ".c2ln"
	g, ok := identity.ParseUnverifiedJWT(raw)
	if iss, has := g.Issuer(); !ok || !has || iss != trustIssuer {
		t.Errorf("ParseUnverifiedJWT = %+v, %v; want the iss %s", g, ok, trustIssuer)
	}
	for _, bad := range []string{
		"", "a", "a.b", "a.b.c", raw + ".d.e", "." + b64([]byte(`{}`)) + ".",
		b64([]byte(`{"alg":"RS256"}`)) + "." + b64([]byte(`[]`)) + ".c2ln",
		b64([]byte(`{"alg":"RS256"}`)) + "." + b64([]byte(`null`)) + ".c2ln",
	} {
		if g, ok := identity.ParseUnverifiedJWT(bad); ok {
			if iss, has := g.Issuer(); has {
				t.Errorf("ParseUnverifiedJWT(%q) has the iss %q", bad, iss)
			}
		}
	}
	for _, claims := range []map[string]string{{"iss": ""}, {"iss": "1"}, {"iss": `["` + trustIssuer + `"]`}} {
		if iss, has := trustGrant("JWT", claims).Issuer(); has {
			t.Errorf("Issuer of %v = %q, want none", claims, iss)
		}
	}
}

func TestScopeIntersect(t *testing.T) {
	for _, tc := range []struct{ a, b, want identity.Scope }{
		{"read", "read", "read"},
		{"read", "read:statuses", "read:statuses"},
		{"read:statuses", "read", "read:statuses"},
		{"read write:statuses", "write", "write:statuses"},
		{"read write", "read:statuses write:statuses", "read:statuses write:statuses"},
		{"read", "write", ""},
		{"", "read", ""},
		{"admin:manage_invites read", "read", "read"},
		{"admin:manage_invites read", "admin:manage_invites", "admin:manage_invites"},
	} {
		if got := tc.a.Intersect(tc.b); got != tc.want {
			t.Errorf("%q ∩ %q = %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
}
