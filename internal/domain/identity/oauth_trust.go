// SPDX-License-Identifier: AGPL-3.0-only

package identity

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The trusts that the owner of an OAuth client puts on external issuers (ADR-0090 §20): which
// JWTs of an issuer get an access token of the client that acts as its owner. The rules here
// judge the claims of a JWT whose signature verified.

// Limits of the trusts of a client.
const (
	// MaxOAuthAppTrusts is how many trusts one client may have at a time.
	MaxOAuthAppTrusts = 10
	// MaxOAuthAppTrustValues is the most subjects of a trust, conditions on other claims of a
	// trust, and values of one condition.
	MaxOAuthAppTrustValues = 10
	// MaxOAuthAppTrustIssuerLength is the most bytes of an issuer.
	MaxOAuthAppTrustIssuerLength = 2048
	// MaxOAuthAppTrustValueLength is the most characters of a subject and of a value of a claim.
	MaxOAuthAppTrustValueLength = 1024
	// MaxOAuthAppTrustClaimNameLength is the most characters of the name of a claim.
	MaxOAuthAppTrustClaimNameLength = 128
	// MaxOAuthAppTrustAttempts is how many attempts a trust keeps, the latest ones.
	MaxOAuthAppTrustAttempts = 20
	// MaxJWTGrantLifetime is the longest time from the iat to the exp of an accepted JWT.
	MaxJWTGrantLifetime = 24 * time.Hour
	// maxAttemptJWTIDLength is how many characters an attempt keeps of the jti.
	maxAttemptJWTIDLength = 256
)

// Errors of ValidateOAuthAppTrustSettings, one per setting. ErrOAuthAppTrustReservedClaim and
// ErrOAuthAppTrustRepeatedClaim wrap ErrInvalidOAuthAppTrustClaims.
var (
	ErrInvalidOAuthAppTrustIssuer   = errors.New("identity: invalid issuer of an OAuth app trust")
	ErrInvalidOAuthAppTrustSubjects = errors.New("identity: invalid subjects of an OAuth app trust")
	ErrInvalidOAuthAppTrustClaims   = errors.New("identity: invalid claims of an OAuth app trust")
	// ErrOAuthAppTrustReservedClaim reports a condition on a claim that the server checks itself.
	ErrOAuthAppTrustReservedClaim = fmt.Errorf("%w: a claim that the server checks itself", ErrInvalidOAuthAppTrustClaims)
	// ErrOAuthAppTrustRepeatedClaim reports two conditions on the same claim.
	ErrOAuthAppTrustRepeatedClaim = fmt.Errorf("%w: a claim named twice", ErrInvalidOAuthAppTrustClaims)
)

// reservedTrustClaims are the claims that the server checks itself, or that say nothing of who
// the JWT is about.
var reservedTrustClaims = []string{"iss", "sub", "aud", "exp", "nbf", "iat", "jti"}

// OAuthAppTrustClaim is a condition on a claim of a JWT: the claim has one of Values.
type OAuthAppTrustClaim struct {
	Name   string
	Values []string
}

// OAuthAppTrustSettings is what the owner of a client chooses for a trust, besides its scope.
type OAuthAppTrustSettings struct {
	// Issuer is the iss of the JWTs, exactly.
	Issuer string
	// Subjects are the accepted values of sub.
	Subjects []string
	// Claims are the conditions on other claims; a JWT meets all of them.
	Claims []OAuthAppTrustClaim
}

// OAuthAppTrust is an external issuer whose JWTs get an access token of a client that acts as the
// client's owner (oauth_client_trusts). It never changes: the owner deletes it and creates another.
type OAuthAppTrust struct {
	ID string
	// ClientID is the ID of the OAuthClient (not its public client_id).
	ClientID string
	OAuthAppTrustSettings
	// Scope is the most that an access token gets.
	Scope     Scope
	CreatedAt time.Time
	// LastIssuedAt is when the trust last gave an access token; nil when it never did.
	LastIssuedAt *time.Time
}

// OAuthAppTrustDeletion records that the owner deleted a trust (oauth_client_trust_deletions).
type OAuthAppTrustDeletion struct {
	TrustID   string
	DeletedAt time.Time
}

// OAuthAppTrustOutcome is what came of an attempt: issued, or the first check that the JWT failed.
type OAuthAppTrustOutcome string

// Outcomes (oauth_client_trust_attempts.outcome), in the order of the checks.
const (
	TrustOutcomeType     OAuthAppTrustOutcome = "type"
	TrustOutcomeAudience OAuthAppTrustOutcome = "audience"
	TrustOutcomeLifetime OAuthAppTrustOutcome = "lifetime"
	TrustOutcomeSubject  OAuthAppTrustOutcome = "subject"
	TrustOutcomeClaim    OAuthAppTrustOutcome = "claim"
	TrustOutcomeScope    OAuthAppTrustOutcome = "scope"
	TrustOutcomeIssued   OAuthAppTrustOutcome = "issued"
)

// OAuthAppTrustAttempt is a JWT, signed by the issuer of a trust, that asked for an access token
// (oauth_client_trust_attempts).
type OAuthAppTrustAttempt struct {
	ID      string
	TrustID string
	Outcome OAuthAppTrustOutcome
	// Claim is the claim that did not meet its condition; "" unless Outcome is TrustOutcomeClaim.
	Claim string
	// Subject and JWTID are the sub and the jti of the JWT, cut; "" when it has none.
	Subject     string
	JWTID       string
	AttemptedAt time.Time
}

// ValidateOAuthAppTrustSettings checks what a user enters for a trust and drops repeated values: an
// absolute https issuer URL without a query, a fragment, or user info; 1 to MaxOAuthAppTrustValues
// subjects; and at most as many conditions, each on a claim of its own that the server does not
// check itself. Nothing is trimmed, since a JWT must have the values exactly. It fails with the
// error of the first setting that it rejects.
func ValidateOAuthAppTrustSettings(in OAuthAppTrustSettings) (OAuthAppTrustSettings, error) {
	if !validTrustIssuer(in.Issuer) {
		return OAuthAppTrustSettings{}, ErrInvalidOAuthAppTrustIssuer
	}
	out := OAuthAppTrustSettings{Issuer: in.Issuer}
	var ok bool
	if out.Subjects, ok = trustValues(in.Subjects); !ok {
		return OAuthAppTrustSettings{}, ErrInvalidOAuthAppTrustSubjects
	}
	if len(in.Claims) > MaxOAuthAppTrustValues {
		return OAuthAppTrustSettings{}, ErrInvalidOAuthAppTrustClaims
	}
	for _, c := range in.Claims {
		values, ok := trustValues(c.Values)
		switch {
		case !ok || !validTrustText(c.Name, MaxOAuthAppTrustClaimNameLength):
			return OAuthAppTrustSettings{}, ErrInvalidOAuthAppTrustClaims
		case slices.Contains(reservedTrustClaims, c.Name):
			return OAuthAppTrustSettings{}, ErrOAuthAppTrustReservedClaim
		case slices.ContainsFunc(out.Claims, func(o OAuthAppTrustClaim) bool { return o.Name == c.Name }):
			return OAuthAppTrustSettings{}, ErrOAuthAppTrustRepeatedClaim
		}
		out.Claims = append(out.Claims, OAuthAppTrustClaim{Name: c.Name, Values: values})
	}
	return out, nil
}

func validTrustIssuer(v string) bool {
	if v == "" || len(v) > MaxOAuthAppTrustIssuerLength || !utf8.ValidString(v) || strings.ContainsAny(v, "?#") ||
		strings.ContainsFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
		return false
	}
	u, err := url.Parse(v)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

// trustValues returns v without repeated values, or false when it is empty, too long, or has a
// value that validTrustText rejects.
func trustValues(v []string) ([]string, bool) {
	if len(v) == 0 || len(v) > MaxOAuthAppTrustValues {
		return nil, false
	}
	var out []string
	for _, s := range v {
		if !validTrustText(s, MaxOAuthAppTrustValueLength) {
			return nil, false
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out, true
}

func validTrustText(s string, limit int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && !strings.ContainsRune(s, 0)
}

// JWTGrant is a JWT whose signature verified, presented for an access token.
type JWTGrant struct {
	// Type is the typ of its header; "" when it has none.
	Type string
	// Claims are its claims as they came.
	Claims map[string]json.RawMessage
}

// Check checks what no trust decides: that typ is authorization-grant+jwt or JWT when present
// (RFC 7515 §4.1.9 compares it without case), that aud is audience alone, and that the JWT has an
// iat and an exp at most MaxJWTGrantLifetime apart and is in force at now, with skew of leeway. It
// returns the first check that failed, or "".
func (g JWTGrant) Check(audience string, now time.Time, skew time.Duration) OAuthAppTrustOutcome {
	switch {
	case g.Type != "" && !strings.EqualFold(g.Type, "authorization-grant+jwt") && !strings.EqualFold(g.Type, "JWT"):
		return TrustOutcomeType
	case !g.onlyAudience(audience):
		return TrustOutcomeAudience
	case !g.inForce(now, skew):
		return TrustOutcomeLifetime
	}
	return ""
}

func (g JWTGrant) onlyAudience(audience string) bool {
	if audience == "" {
		return false
	}
	raw := g.Claims["aud"]
	if one, ok := jsonString(raw); ok {
		return one == audience
	}
	// A null among the members decodes as "", which is no audience.
	var many []string
	if json.Unmarshal(raw, &many) != nil || len(many) == 0 {
		return false
	}
	return !slices.ContainsFunc(many, func(a string) bool { return a != audience })
}

func (g JWTGrant) inForce(now time.Time, skew time.Duration) bool {
	exp, ok := numericDate(g.Claims["exp"])
	if !ok || !now.Before(exp.Add(skew)) {
		return false
	}
	iat, ok := numericDate(g.Claims["iat"])
	if !ok || iat.After(now.Add(skew)) || !exp.After(iat) || exp.Sub(iat) > MaxJWTGrantLifetime {
		return false
	}
	raw, has := g.Claims["nbf"]
	if !has {
		return true
	}
	nbf, ok := numericDate(raw)
	return ok && !nbf.After(now.Add(skew))
}

// ParseUnverifiedJWT returns the claims of a compact JWS (RFC 7515 §7.1) without verifying it; false
// when it is malformed. They only tell which trusts to verify it for.
func ParseUnverifiedJWT(raw string) (JWTGrant, bool) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return JWTGrant{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return JWTGrant{}, false
	}
	var g JWTGrant
	if json.Unmarshal(payload, &g.Claims) != nil {
		return JWTGrant{}, false
	}
	return g, true
}

// Issuer returns the iss of the JWT; false when it has none.
func (g JWTGrant) Issuer() (string, bool) { return jsonString(g.Claims["iss"]) }

// Subject returns the sub of the JWT; "" when it has none.
func (g JWTGrant) Subject() string {
	s, _ := jsonString(g.Claims["sub"])
	return s
}

// Attempt returns the attempt that the JWT made on the trust with the ID at at.
func (g JWTGrant) Attempt(id, trustID string, outcome OAuthAppTrustOutcome, claim string, at time.Time) OAuthAppTrustAttempt {
	jti, _ := jsonString(g.Claims["jti"])
	return OAuthAppTrustAttempt{
		ID: id, TrustID: trustID, Outcome: outcome, Claim: claim,
		Subject: cutText(g.Subject(), MaxOAuthAppTrustValueLength), JWTID: cutText(jti, maxAttemptJWTIDLength), AttemptedAt: at,
	}
}

// OAuthAppTrustMatch is how far a JWT got with a trust.
type OAuthAppTrustMatch struct {
	// Outcome is the first check that the JWT failed, or TrustOutcomeIssued when it met them all.
	Outcome OAuthAppTrustOutcome
	// Claim is the claim of TrustOutcomeClaim.
	Claim string
	// Scope is what the access token gets, for TrustOutcomeIssued.
	Scope Scope
}

// Further reports whether m got to a later check than o.
func (m OAuthAppTrustMatch) Further(o OAuthAppTrustMatch) bool {
	order := []OAuthAppTrustOutcome{TrustOutcomeSubject, TrustOutcomeClaim, TrustOutcomeScope, TrustOutcomeIssued}
	return slices.Index(order, m.Outcome) > slices.Index(order, o.Outcome)
}

// Match checks a JWT that passed JWTGrant.Check, of the trust's issuer, against the trust: its sub,
// each condition on another claim, and then that the trust gives the requested scope ("" for all it
// gives) within clientScope, the scope of the client now.
func (t OAuthAppTrust) Match(g JWTGrant, requested, clientScope Scope) OAuthAppTrustMatch {
	if sub := g.Subject(); sub == "" || !slices.Contains(t.Subjects, sub) {
		return OAuthAppTrustMatch{Outcome: TrustOutcomeSubject}
	}
	for _, c := range t.Claims {
		if v, ok := claimText(g.Claims[c.Name]); !ok || !slices.Contains(c.Values, v) {
			return OAuthAppTrustMatch{Outcome: TrustOutcomeClaim, Claim: c.Name}
		}
	}
	scope := t.Scope.Intersect(clientScope)
	if requested != "" {
		// A broad scope grants the first-party-only scopes below it only to a first-party client.
		if !requested.Within(scope) || requested.HasFirstPartyOnly() {
			scope = ""
		} else {
			scope = requested
		}
	}
	if scope == "" {
		return OAuthAppTrustMatch{Outcome: TrustOutcomeScope}
	}
	return OAuthAppTrustMatch{Outcome: TrustOutcomeIssued, Scope: scope}
}

// jsonString returns the JSON string raw; false for another value.
func jsonString(raw json.RawMessage) (string, bool) {
	var s *string
	if json.Unmarshal(raw, &s) != nil || s == nil {
		return "", false
	}
	return *s, true
}

// claimText returns a string claim, or a number or a boolean as the JWT writes it; false for a
// claim that is absent or of another type.
func claimText(raw json.RawMessage) (string, bool) {
	if s, ok := jsonString(raw); ok {
		return s, true
	}
	b := bytes.TrimSpace(raw)
	if len(b) == 0 {
		return "", false
	}
	switch b[0] {
	case '{', '[', 'n':
		return "", false
	}
	return string(b), true
}

// maxNumericDate is the last second of the year 9999.
const maxNumericDate = 253402300799

// numericDate reads a NumericDate claim (RFC 7519 §2).
func numericDate(raw json.RawMessage) (time.Time, bool) {
	var f *float64
	if json.Unmarshal(raw, &f) != nil || f == nil || *f <= 0 || *f > maxNumericDate {
		return time.Time{}, false
	}
	sec, frac := math.Modf(*f)
	return time.Unix(int64(sec), int64(frac*1e9)).UTC(), true
}

// cutText returns the first limit characters of s, with the NUL that PostgreSQL's text refuses
// replaced.
func cutText(s string, limit int) string {
	s = strings.ReplaceAll(s, "\x00", "\uFFFD")
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}
	return s
}
