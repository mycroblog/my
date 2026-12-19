// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/domain/identity"
)

// The link card of one URL: the admin operations on /admin/link_cards (manage_domains, as the
// refetch of remote posts).

// LinkCards reads the link card of a URL and queues its refetch. *appcontent.LinkCards implements it.
type LinkCards interface {
	LinkCardOf(ctx context.Context, url string) (appcontent.LinkCardRecord, error)
	Refetch(ctx context.Context, url, byUserID string) (appcontent.LinkCardRecord, error)
}

// requireLinkCards checks the manage_domains permission and that the use cases are configured; it
// returns the problem to answer otherwise.
func (s *Server) requireLinkCards(ctx context.Context) (*problem, error) {
	if p, err := s.requirePermission(ctx, identity.PermManageDomains); err != nil || p != nil {
		return p, err
	}
	if s.o.LinkCards == nil {
		p := s.notFoundResponse(ctx)
		return &p, nil
	}
	return nil, nil
}

// GetLinkCard serves GET /api/v1/admin/link_cards.
func (s *Server) GetLinkCard(ctx context.Context, req GetLinkCardRequestObject) (GetLinkCardResponseObject, error) {
	if p, err := s.requireLinkCards(ctx); err != nil {
		return nil, err
	} else if p != nil {
		return GetLinkCarddefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	rec, err := s.o.LinkCards.LinkCardOf(ctx, req.Params.Url)
	if errors.Is(err, appcontent.ErrNotFound) {
		return GetLinkCarddefaultApplicationProblemPlusJSONResponse(s.notFoundResponse(ctx)), nil
	}
	if err != nil {
		return nil, fmt.Errorf("clientapi: read a link card: %w", err)
	}
	body, err := s.newAdminLinkCard(ctx, rec)
	if err != nil {
		return nil, err
	}
	cache := cacheNoStore
	return GetLinkCard200JSONResponse{Body: body, Headers: GetLinkCard200ResponseHeaders{CacheControl: &cache}}, nil
}

// RefetchLinkCard serves POST /api/v1/admin/link_cards/refetch.
func (s *Server) RefetchLinkCard(ctx context.Context, req RefetchLinkCardRequestObject) (RefetchLinkCardResponseObject, error) {
	if p, err := s.requireLinkCards(ctx); err != nil {
		return nil, err
	} else if p != nil {
		return RefetchLinkCarddefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return RefetchLinkCarddefaultApplicationProblemPlusJSONResponse(s.invalidParameterResponse(ctx, "url")), nil
	}
	rec, err := s.o.LinkCards.Refetch(ctx, req.Body.Url, v.UserID)
	switch {
	case errors.Is(err, appcontent.ErrNotFound):
		return RefetchLinkCarddefaultApplicationProblemPlusJSONResponse(s.notFoundResponse(ctx)), nil
	case errors.Is(err, appcontent.ErrLinkCardsDisabled):
		l := s.Localizer(ctx)
		return RefetchLinkCarddefaultApplicationProblemPlusJSONResponse(
			s.problem(ctx, http.StatusUnprocessableEntity, ProblemTypeBlank, l.ServerErrorsUnprocessable(), l.ServerErrorsRefetchLinkCardsOff())), nil
	case err != nil:
		return nil, fmt.Errorf("clientapi: refetch a link card: %w", err)
	}
	body, err := s.newAdminLinkCard(ctx, rec)
	if err != nil {
		return nil, err
	}
	cache := cacheNoStore
	return RefetchLinkCard202JSONResponse{Body: body, Headers: RefetchLinkCard202ResponseHeaders{CacheControl: &cache}}, nil
}

// newAdminLinkCard presents the link card of a URL with its last refetch.
func (s *Server) newAdminLinkCard(ctx context.Context, rec appcontent.LinkCardRecord) (AdminLinkCard, error) {
	out := AdminLinkCard{Url: rec.URL}
	if rec.Card != nil {
		var authors []appaccount.Actor
		if rec.Card.Author != nil {
			authors = append(authors, *rec.Card.Author)
		}
		parts, err := s.accountParts(ctx, authors...)
		if err != nil {
			return AdminLinkCard{}, err
		}
		fetched := rec.Card.Card.FetchedAt.UTC()
		out.Card, out.FetchedAt = s.newLinkCard(*rec.Card, parts), &fetched
	}
	if r := rec.Refetch; r != nil {
		out.Refetch = &LinkCardRefetch{
			State: LinkCardRefetchState(r.State), RequestedAt: r.RequestedAt, FinishedAt: r.FinishedAt, RetryAt: r.RetryAt,
		}
		if r.Failure != "" {
			f := LinkCardRefetchFailure(r.Failure)
			out.Refetch.Failure = &f
		}
		if r.HTTPStatus != 0 {
			status := int32(r.HTTPStatus) //nolint:gosec // a status of three digits
			out.Refetch.HttpStatus = &status
		}
	}
	return out, nil
}
