// SPDX-License-Identifier: AGPL-3.0-only

package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/identity"
)

// Access tokens for the JWTs of external issuers (ADR-0090 §20): the user who registered an app
// trusts an issuer (a CI service, a cloud), and a workload that presents a JWT of it which meets
// the conditions of the trust gets a short-lived access token of the app that acts as the user,
// without keeping a secret of this server.

// GrantTypeJWTBearer is the grant_type of the JWT bearer grant (RFC 7523 §2.1).
const GrantTypeJWTBearer = "urn:ietf:params:oauth:grant-type:jwt-bearer" //nolint:gosec // G101: the name of a grant type, not a credential.

// Rate limits of the trusts, per user.
var (
	// OAuthAppTrustConfirmationLimit bounds the wrong confirmations of the creation of a trust.
	OAuthAppTrustConfirmationLimit = kernel.Limit{Name: "oauth.trust.confirmation", Max: 5, Window: time.Hour}
	// OAuthAppTrustCreateLimit bounds the confirmed creations, each of which may read the
	// Discovery document of an issuer that the user chose.
	OAuthAppTrustCreateLimit = kernel.Limit{Name: "oauth.trust.create", Max: 20, Window: time.Hour}
)

var (
	// ErrTooManyOAuthAppTrusts refuses a trust of an app that has identity.MaxOAuthAppTrusts.
	ErrTooManyOAuthAppTrusts = errors.New("identity: too many trusts of the OAuth app")
	// ErrOAuthAppTrustIssuerUnusable reports an issuer whose Discovery document the server cannot
	// reach or use.
	ErrOAuthAppTrustIssuerUnusable = errors.New("identity: the issuer of the trust cannot be used")
)

// OAuthAppTrustRepository is the persistence of the trusts of the clients that users register. It is
// part of Repository. Every clientID argument is the ID of an oauth_clients row. A trust with a
// deletion is not listed or counted.
type OAuthAppTrustRepository interface {
	// InsertOAuthAppTrust inserts a trust with its subjects and conditions, whose order it keeps.
	InsertOAuthAppTrust(ctx context.Context, tx uow.Tx, t identity.OAuthAppTrust) error
	CountOAuthAppTrusts(ctx context.Context, tx uow.Tx, clientID string) (int, error)
	// ListOAuthAppTrusts returns the trusts of a client, oldest first.
	ListOAuthAppTrusts(ctx context.Context, clientID string) ([]identity.OAuthAppTrust, error)
	// ListOAuthAppTrustAttempts returns the attempts of the trusts of a client, newest first.
	ListOAuthAppTrustAttempts(ctx context.Context, clientID string) ([]identity.OAuthAppTrustAttempt, error)
	// OAuthAppTrustActive reports inside tx whether a trust exists and has no deletion.
	OAuthAppTrustActive(ctx context.Context, tx uow.Tx, trustID string) (bool, error)
	// InsertOAuthAppTrustDeletion records d and reports whether it did; false means that the trust
	// was deleted before.
	InsertOAuthAppTrustDeletion(ctx context.Context, tx uow.Tx, d identity.OAuthAppTrustDeletion) (bool, error)
	// RevokeTokensOfOAuthAppTrust revokes every token that the trust gave, that has not expired at
	// at and that has no revocation yet.
	RevokeTokensOfOAuthAppTrust(ctx context.Context, tx uow.Tx, trustID string, reason identity.TokenRevocationReason, at time.Time) error
	// InsertOAuthAppTrustToken records that the trust gave the token at at, which becomes the
	// trust's LastIssuedAt.
	InsertOAuthAppTrustToken(ctx context.Context, tx uow.Tx, trustID, tokenID string, at time.Time) error
	// IsOAuthAppTrustToken reports whether a trust, deleted or not, gave the token with the ID.
	IsOAuthAppTrustToken(ctx context.Context, tokenID string) (bool, error)
	// InsertOAuthAppTrustAttempt records a and deletes the attempts of its trust but the latest
	// identity.MaxOAuthAppTrustAttempts.
	InsertOAuthAppTrustAttempt(ctx context.Context, tx uow.Tx, a identity.OAuthAppTrustAttempt) error
}

// OAuthAppTrust is a trust as the owner of the app sees it.
type OAuthAppTrust struct {
	identity.OAuthAppTrust
	// Attempts are the latest attempts on the trust, newest first.
	Attempts []identity.OAuthAppTrustAttempt
}

// OAuthAppTrustInput is a new trust and what confirms it.
type OAuthAppTrustInput struct {
	identity.OAuthAppTrustSettings
	// Scope is the most that an access token gets; "" is the app's whole scope.
	Scope        string
	Confirmation Confirmation
}

// OAuthAppTrusts returns the trusts of the app with the ID that the user registered, oldest first;
// ErrNotFound as OAuthApp.
func (s *Service) OAuthAppTrusts(ctx context.Context, userID, id string) ([]OAuthAppTrust, error) {
	c, err := s.ownedClient(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	trusts, err := s.d.Repository.ListOAuthAppTrusts(ctx, c.ID)
	if err != nil || len(trusts) == 0 {
		return nil, err
	}
	attempts, err := s.d.Repository.ListOAuthAppTrustAttempts(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	of := make(map[string][]identity.OAuthAppTrustAttempt, len(trusts))
	for _, a := range attempts {
		of[a.TrustID] = append(of[a.TrustID], a)
	}
	out := make([]OAuthAppTrust, len(trusts))
	for i, t := range trusts {
		out[i] = OAuthAppTrust{OAuthAppTrust: t, Attempts: of[t.ID]}
	}
	return out, nil
}

// CreateOAuthAppTrust trusts the JWTs of an issuer for the app with the ID that the user registered,
// once the user confirmed it. Its scope follows the rules of IssueOAuthAppTokens. It fails with
// ErrNotFound as OAuthApp, ErrOAuthAppDisabled, an error of identity.ValidateOAuthAppTrustSettings,
// an *OAuthError invalid_scope as IssueOAuthAppTokens, ErrTooManyOAuthAppTrusts, the errors of a
// confirmation (Service.confirm), a *kernel.RateLimitedError also over OAuthAppTrustCreateLimit or
// JWTIssuerFetchLimit, and ErrOAuthAppTrustIssuerUnusable when the server cannot reach or use the
// issuer's Discovery document, which it reads after the confirmation.
func (s *Service) CreateOAuthAppTrust(ctx context.Context, userID, id string, in OAuthAppTrustInput) (OAuthAppTrust, error) {
	if s.d.OIDC == nil || s.d.RateLimiter == nil {
		return OAuthAppTrust{}, errors.New("identity: CreateOAuthAppTrust needs an OIDCClient and a RateLimiter")
	}
	app, err := s.OAuthApp(ctx, userID, id)
	if err != nil {
		return OAuthAppTrust{}, err
	}
	if app.Disabled {
		return OAuthAppTrust{}, ErrOAuthAppDisabled
	}
	settings, err := identity.ValidateOAuthAppTrustSettings(in.OAuthAppTrustSettings)
	if err != nil {
		return OAuthAppTrust{}, err
	}
	scope, err := s.selfIssuedScope(ctx, userID, app.Client, in.Scope)
	if err != nil {
		return OAuthAppTrust{}, err
	}
	// The checks that need nothing of the user come first: a passkey confirms only once.
	existing, err := s.d.Repository.ListOAuthAppTrusts(ctx, app.Client.ID)
	if err != nil {
		return OAuthAppTrust{}, err
	}
	if len(existing) >= identity.MaxOAuthAppTrusts {
		return OAuthAppTrust{}, ErrTooManyOAuthAppTrusts
	}
	if err := s.confirm(ctx, OperationOAuthAppTrust, userID, in.Confirmation); err != nil {
		return OAuthAppTrust{}, err
	}
	d, err := s.d.RateLimiter.Take(ctx, OAuthAppTrustCreateLimit, userID)
	if err != nil {
		return OAuthAppTrust{}, err
	}
	if !d.Allowed {
		return OAuthAppTrust{}, &kernel.RateLimitedError{RetryAfter: d.RetryAfter}
	}
	if _, err := s.d.OIDC.DiscoverJWTIssuer(ctx, settings.Issuer); err != nil {
		if limited := (*kernel.RateLimitedError)(nil); errors.As(err, &limited) {
			return OAuthAppTrust{}, err
		}
		return OAuthAppTrust{}, fmt.Errorf("%w: %w", ErrOAuthAppTrustIssuerUnusable, err)
	}
	t := identity.OAuthAppTrust{
		ID: s.d.IDs.NewID(), ClientID: app.Client.ID, OAuthAppTrustSettings: settings, Scope: scope, CreatedAt: s.d.Clock.Now(),
	}
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		// The lock keeps concurrent creations from exceeding the limit.
		if err := s.d.Repository.LockTokenGrants(ctx, tx, userID); err != nil {
			return err
		}
		n, err := s.d.Repository.CountOAuthAppTrusts(ctx, tx, app.Client.ID)
		if err != nil {
			return err
		}
		if n >= identity.MaxOAuthAppTrusts {
			return ErrTooManyOAuthAppTrusts
		}
		return s.d.Repository.InsertOAuthAppTrust(ctx, tx, t)
	})
	if err != nil {
		return OAuthAppTrust{}, err
	}
	return OAuthAppTrust{OAuthAppTrust: t}, nil
}

// DeleteOAuthAppTrust deletes a trust of the app with the ID that the user registered and revokes
// every token it gave; ErrNotFound for an unknown or deleted trust, and as OAuthApp.
func (s *Service) DeleteOAuthAppTrust(ctx context.Context, userID, id, trustID string) error {
	c, err := s.ownedClient(ctx, userID, id)
	if err != nil {
		return err
	}
	trusts, err := s.d.Repository.ListOAuthAppTrusts(ctx, c.ID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(trusts, func(t identity.OAuthAppTrust) bool { return t.ID == trustID }) {
		return ErrNotFound
	}
	now := s.d.Clock.Now()
	return s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		// Under the lock, the revocation sees every token of the trust, and an exchange that comes
		// later sees the deletion.
		if err := s.d.Repository.LockTokenGrants(ctx, tx, userID); err != nil {
			return err
		}
		ok, err := s.d.Repository.InsertOAuthAppTrustDeletion(ctx, tx, identity.OAuthAppTrustDeletion{TrustID: trustID, DeletedAt: now})
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		return s.d.Repository.RevokeTokensOfOAuthAppTrust(ctx, tx, trustID, identity.TokenRevokedUser, now)
	})
}

// JWTExchange is a token request of the JWT bearer grant (RFC 7523 §2.1).
type JWTExchange struct {
	// ClientCredentials names the app; a confidential app needs no secret, but a secret that is
	// sent must be right.
	ClientCredentials
	// Assertion is the JWT.
	Assertion string
	// Scope narrows the token's scope; "" asks for all that the trust gives.
	Scope string
}

// ExchangeJWT exchanges a JWT of an external issuer for an access token, without a refresh token,
// that acts as the user who registered the app. The JWT must meet a trust of the app; when several
// give the requested scope, the oldest does. The token gets no more than the app's scope now, and no
// permission scope whose permission the user's roles lack now.
//
// It fails with an *OAuthError: invalid_request without a client_id or an assertion, invalid_client
// for an app that is unknown, disabled, deleted, or whose owner cannot use the server, or for a wrong
// secret, invalid_scope for a scope beyond what the trust gives, temporarily_unavailable when the
// documents of the issuer cannot be read now (wrapping a *kernel.RateLimitedError over
// JWTIssuerFetchLimit), and the same invalid_grant for everything else. No request goes out unless a
// trust of the app names the JWT's iss.
//
// An attempt with a JWT that the issuer signed is recorded on one trust: the one that gave the token,
// or the one that got furthest, the oldest of those that tie.
func (s *Service) ExchangeJWT(ctx context.Context, in JWTExchange) (IssuedTokens, error) {
	if in.ClientID == "" || in.Assertion == "" {
		return IssuedTokens{}, oauthError(OAuthInvalidRequest, "client_id and assertion are required")
	}
	client, err := s.identifyClient(ctx, in.ClientCredentials)
	if err != nil {
		return IssuedTokens{}, err
	}
	requested, err := identity.ParseScope(in.Scope)
	if err != nil {
		return IssuedTokens{}, oauthError(OAuthInvalidScope, "unknown scope")
	}
	if client.Registration != identity.ClientRegisteredByUser || s.d.OIDC == nil {
		return IssuedTokens{}, errInvalidGrant
	}
	unverified, ok := identity.ParseUnverifiedJWT(in.Assertion)
	if !ok {
		return IssuedTokens{}, errInvalidGrant
	}
	iss, ok := unverified.Issuer()
	if !ok {
		return IssuedTokens{}, errInvalidGrant
	}
	trusts, err := s.d.Repository.ListOAuthAppTrusts(ctx, client.ID)
	if err != nil {
		return IssuedTokens{}, err
	}
	trusts = slices.DeleteFunc(trusts, func(t identity.OAuthAppTrust) bool { return t.Issuer != iss })
	if len(trusts) == 0 {
		return IssuedTokens{}, errInvalidGrant
	}
	jwt, err := s.verifyJWT(ctx, iss, in.Assertion)
	if err != nil {
		return IssuedTokens{}, err
	}
	// As for a token that the owner issues to themselves, a permission scope needs the permission on
	// the owner's roles now (ADR-0090 §17, §20).
	available, err := s.withoutLostPermissions(ctx, client.OwnerUserID, client.Scope)
	if err != nil {
		return IssuedTokens{}, err
	}
	now := s.d.Clock.Now()
	trust, match := trusts[0], identity.OAuthAppTrustMatch{Outcome: jwt.Check(s.d.BaseURL, now, OIDCClockSkew)}
	if match.Outcome == "" {
		for _, t := range trusts {
			if m := t.Match(jwt, requested, available); m.Further(match) {
				trust, match = t, m
			}
		}
	}
	attempt := jwt.Attempt(s.d.IDs.NewID(), trust.ID, match.Outcome, match.Claim, now)
	issued := match.Outcome == identity.TrustOutcomeIssued
	out := s.newAccessToken(client, client.OwnerUserID, match.Scope, now)
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := s.d.Repository.LockTokenGrants(ctx, tx, client.OwnerUserID); err != nil {
			return err
		}
		active, err := s.d.Repository.OAuthAppTrustActive(ctx, tx, trust.ID)
		if err != nil {
			return err
		}
		if !active { // deleted since it was read
			return errInvalidGrant
		}
		if err := s.d.Repository.InsertOAuthAppTrustAttempt(ctx, tx, attempt); err != nil || !issued {
			return err
		}
		if err := s.d.Repository.InsertAccessToken(ctx, tx, out.Token); err != nil {
			return err
		}
		return s.d.Repository.InsertOAuthAppTrustToken(ctx, tx, trust.ID, out.Token.ID, now)
	})
	switch {
	case err != nil:
		return IssuedTokens{}, err
	case issued:
		return out, nil
	case match.Outcome == identity.TrustOutcomeScope:
		return IssuedTokens{}, oauthError(OAuthInvalidScope, "the scope exceeds what the trust gives")
	}
	return IssuedTokens{}, errInvalidGrant
}

// withoutLostPermissions returns scope without the permission scopes whose permission the roles of the
// user lack.
func (s *Service) withoutLostPermissions(ctx context.Context, userID string, scope identity.Scope) (identity.Scope, error) {
	if !scope.HasSelfIssuedOnly() {
		return scope, nil
	}
	perms, err := s.Permissions(ctx, userID)
	if err != nil {
		return "", err
	}
	held := slices.DeleteFunc(scope.Tokens(), func(t string) bool {
		p, ok := identity.ScopePermission(t)
		return ok && !slices.Contains(perms, p)
	})
	return identity.Scope(strings.Join(held, " ")), nil
}

// identifyClient returns the client of creds as authenticateClient, except that a confidential client
// may leave its secret out.
func (s *Service) identifyClient(ctx context.Context, creds ClientCredentials) (identity.OAuthClient, error) {
	if creds.ClientSecret != "" {
		return s.authenticateClient(ctx, creds)
	}
	client, _, err := s.client(ctx, creds.ClientID)
	if errors.Is(err, ErrNotFound) {
		return identity.OAuthClient{}, errInvalidClient
	}
	return client, err
}

// authenticateRevocation returns the client of a revocation request as authenticateClient, except that
// a confidential client may leave its secret out for an access token that one of its trusts gave: the
// automation that got the token has no secret, and holding the token is enough to end it. Any other
// token without the secret gets the same invalid_client, so that the answer does not tell whether it
// exists.
func (s *Service) authenticateRevocation(ctx context.Context, in RevokeRequest) (identity.OAuthClient, error) {
	client, err := s.identifyClient(ctx, in.ClientCredentials)
	if err != nil || client.Public() || in.ClientSecret != "" {
		return client, err
	}
	tok, _, err := s.d.Repository.FindAccessTokenByAccessHash(ctx, HashToken(in.Token))
	if errors.Is(err, ErrNotFound) || (err == nil && tok.ClientID != client.ID) {
		return identity.OAuthClient{}, errInvalidClient
	}
	if err != nil {
		return identity.OAuthClient{}, err
	}
	given, err := s.d.Repository.IsOAuthAppTrustToken(ctx, tok.ID)
	if err != nil {
		return identity.OAuthClient{}, err
	}
	if !given {
		return identity.OAuthClient{}, errInvalidClient
	}
	return client, nil
}

// verifyJWT verifies that the issuer iss, which a trust names, signed raw.
func (s *Service) verifyJWT(ctx context.Context, iss, raw string) (identity.JWTGrant, error) {
	issuer, err := s.d.OIDC.DiscoverJWTIssuer(ctx, iss)
	if err == nil {
		var g identity.JWTGrant
		if g, err = s.d.OIDC.VerifyJWT(ctx, issuer, raw); err == nil {
			return g, nil
		}
	}
	if errors.Is(err, ErrInvalidIDToken) {
		return identity.JWTGrant{}, errInvalidGrant
	}
	s.logger().WarnContext(ctx, "identity: the documents of a trusted issuer cannot be read", slog.String("issuer", iss), slog.Any("error", err))
	return identity.JWTGrant{}, fmt.Errorf("%w: %w", oauthError(OAuthTemporarilyUnavailable, "the documents of the issuer cannot be read now"), err)
}
