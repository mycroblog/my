// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	appidentity "github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/domain/identity"
)

// The trusts of the viewer's OAuth apps (ADR-0090 §20): the external issuers whose JWTs get an
// access token of the app for the viewer. Like the apps, only the first-party clients manage them.

// ProblemTypeTooManyOAuthAppTrusts is the problem of a new trust of an app with the most trusts.
const ProblemTypeTooManyOAuthAppTrusts = "/api/v1/problems/too-many-oauth-app-trusts"

func newOAuthAppTrust(t appidentity.OAuthAppTrust) OAuthAppTrust {
	out := OAuthAppTrust{
		Id: t.ID, Issuer: t.Issuer, Subjects: t.Subjects, Claims: make([]OAuthAppTrustClaim, len(t.Claims)), Scope: string(t.Scope),
		Attempts: make([]OAuthAppTrustAttempt, len(t.Attempts)), CreatedAt: t.CreatedAt.UTC(),
	}
	if t.LastIssuedAt != nil {
		at := t.LastIssuedAt.UTC()
		out.LastIssuedAt = &at
	}
	for i, c := range t.Claims {
		out.Claims[i] = OAuthAppTrustClaim{Name: c.Name, Values: c.Values}
	}
	for i, a := range t.Attempts {
		o := OAuthAppTrustAttempt{Outcome: OAuthAppTrustOutcome(a.Outcome), Subject: a.Subject, AttemptedAt: a.AttemptedAt.UTC()}
		if a.Claim != "" {
			o.Claim = &a.Claim
		}
		if a.JWTID != "" {
			o.JwtId = &a.JWTID
		}
		out.Attempts[i] = o
	}
	return out
}

// oauthAppTrustProblem returns the problem of an error of the trust use cases, or nil for an
// unexpected error: those of a trust, of the app, and of the confirmation.
func (s *Server) oauthAppTrustProblem(ctx context.Context, err error) *problem {
	l := s.Localizer(ctx)
	var p problem
	switch {
	case errors.Is(err, identity.ErrInvalidOAuthAppTrustIssuer):
		p = s.fieldProblem(ctx, "issuer", l.ServerErrorsOauthAppIssuerForm())
	case errors.Is(err, appidentity.ErrOAuthAppTrustIssuerUnusable):
		p = s.fieldProblem(ctx, "issuer", l.ServerErrorsOauthAppIssuerUnreadable())
	case errors.Is(err, identity.ErrInvalidOAuthAppTrustSubjects):
		p = s.unprocessableValue(ctx, "subjects")
	case errors.Is(err, identity.ErrOAuthAppTrustReservedClaim):
		p = s.fieldProblem(ctx, "claims", l.ServerErrorsOauthAppReservedClaim())
	case errors.Is(err, identity.ErrOAuthAppTrustRepeatedClaim):
		p = s.fieldProblem(ctx, "claims", l.ServerErrorsOauthAppRepeatedClaim())
	case errors.Is(err, identity.ErrInvalidOAuthAppTrustClaims):
		p = s.unprocessableValue(ctx, "claims")
	case errors.Is(err, appidentity.ErrTooManyOAuthAppTrusts):
		p = s.problem(ctx, http.StatusConflict, ProblemTypeTooManyOAuthAppTrusts, l.ServerErrorsOauthAppTooManyTrusts(), "")
	default:
		if app := s.oauthAppProblem(ctx, err); app != nil {
			return app
		}
		return s.passkeyProblem(ctx, err)
	}
	return &p
}

// ListOAuthAppTrusts serves GET /api/v1/oauth_apps/{id}/trusts.
func (s *Server) ListOAuthAppTrusts(ctx context.Context, req ListOAuthAppTrustsRequestObject) (ListOAuthAppTrustsResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	if s.o.OAuthApps == nil {
		return ListOAuthAppTrustsdefaultApplicationProblemPlusJSONResponse(s.notFoundResponse(ctx)), nil
	}
	trusts, err := s.o.OAuthApps.OAuthAppTrusts(ctx, v.UserID, req.Id)
	if p := s.oauthAppTrustProblem(ctx, err); p != nil {
		return ListOAuthAppTrustsdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	if err != nil {
		return nil, fmt.Errorf("clientapi: the trusts of OAuth app %s: %w", req.Id, err)
	}
	body := OAuthAppTrustList{Items: make([]OAuthAppTrust, len(trusts))}
	for i, t := range trusts {
		body.Items[i] = newOAuthAppTrust(t)
	}
	cache := cacheNoStore
	return ListOAuthAppTrusts200JSONResponse{Body: body, Headers: ListOAuthAppTrusts200ResponseHeaders{CacheControl: &cache}}, nil
}

// CreateOAuthAppTrust serves POST /api/v1/oauth_apps/{id}/trusts.
func (s *Server) CreateOAuthAppTrust(ctx context.Context, req CreateOAuthAppTrustRequestObject) (CreateOAuthAppTrustResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	if s.o.OAuthApps == nil {
		return CreateOAuthAppTrustdefaultApplicationProblemPlusJSONResponse(s.notFoundResponse(ctx)), nil
	}
	if req.Body == nil {
		return CreateOAuthAppTrustdefaultApplicationProblemPlusJSONResponse(s.invalidParameterResponse(ctx, "body")), nil
	}
	c, param, ok := confirmationOf(req.Body.Password, req.Body.Passkey, req.Body.ExternalConfirmation, "password")
	if !ok {
		return CreateOAuthAppTrustdefaultApplicationProblemPlusJSONResponse(s.unprocessableValue(ctx, param)), nil
	}
	in := appidentity.OAuthAppTrustInput{
		OAuthAppTrustSettings: identity.OAuthAppTrustSettings{Issuer: req.Body.Issuer, Subjects: req.Body.Subjects},
		Confirmation:          c,
	}
	if req.Body.Claims != nil {
		for _, c := range *req.Body.Claims {
			in.Claims = append(in.Claims, identity.OAuthAppTrustClaim{Name: c.Name, Values: c.Values})
		}
	}
	if req.Body.Scope != nil {
		in.Scope = *req.Body.Scope
	}
	t, err := s.o.OAuthApps.CreateOAuthAppTrust(ctx, v.UserID, req.Id, in)
	if p := s.oauthAppTrustProblem(ctx, err); p != nil {
		return CreateOAuthAppTrustdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	if err != nil {
		return nil, fmt.Errorf("clientapi: create a trust of OAuth app %s: %w", req.Id, err)
	}
	cache := cacheNoStore
	return CreateOAuthAppTrust201JSONResponse{Body: newOAuthAppTrust(t), Headers: CreateOAuthAppTrust201ResponseHeaders{CacheControl: &cache}}, nil
}

// DeleteOAuthAppTrust serves DELETE /api/v1/oauth_apps/{id}/trusts/{trust_id}.
func (s *Server) DeleteOAuthAppTrust(ctx context.Context, req DeleteOAuthAppTrustRequestObject) (DeleteOAuthAppTrustResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	if s.o.OAuthApps == nil {
		return DeleteOAuthAppTrustdefaultApplicationProblemPlusJSONResponse(s.notFoundResponse(ctx)), nil
	}
	err = s.o.OAuthApps.DeleteOAuthAppTrust(ctx, v.UserID, req.Id, req.TrustId)
	if p := s.oauthAppTrustProblem(ctx, err); p != nil {
		return DeleteOAuthAppTrustdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	if err != nil {
		return nil, fmt.Errorf("clientapi: delete trust %s of OAuth app %s: %w", req.TrustId, req.Id, err)
	}
	return DeleteOAuthAppTrust204Response{}, nil
}
