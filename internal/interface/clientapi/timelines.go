// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/domain/timeline"
)

// Timelines reads the timelines (apptimeline.Service, FR-201 to FR-204).
type Timelines interface {
	Home(ctx context.Context, viewer appcontent.Viewer, q apptimeline.Query) (apptimeline.Page, error)
	Local(ctx context.Context, viewer appcontent.Viewer, q apptimeline.Query) (apptimeline.Page, error)
	Public(ctx context.Context, viewer appcontent.Viewer, q apptimeline.Query) (apptimeline.Page, error)
	Hashtag(ctx context.Context, viewer appcontent.Viewer, tagID string, q apptimeline.Query) (apptimeline.Page, error)
	Profile(ctx context.Context, viewer appcontent.Viewer, authorAccountID string, f apptimeline.ProfileFilter, q apptimeline.Query) (apptimeline.Page, error)
}

// TimelineReader reads the statuses that timelines list. *appcontent.Reader implements it.
type TimelineReader interface {
	// Views returns the statuses of ids that the viewer may see, in order.
	Views(ctx context.Context, viewer appcontent.Viewer, ids []string) ([]appcontent.StatusView, error)
	// Boosts returns the boosts of ids, in order, leaving out missing ones.
	Boosts(ctx context.Context, ids []string) ([]content.Boost, error)
	// Tag returns a hashtag by name, failing with appcontent.ErrNotFound when no status used it.
	Tag(ctx context.Context, name string) (content.Tag, error)
	// Pinned returns the statuses that accountID pins and the viewer may see, newest pin first.
	Pinned(ctx context.Context, viewer appcontent.Viewer, accountID string) ([]appcontent.StatusView, error)
	// Articles returns a page of the articles of accountID that the viewer may see, newest first.
	Articles(ctx context.Context, viewer appcontent.Viewer, accountID, before string, limit int) (appcontent.ArticlePage, error)
}

// timelineViewer returns the viewer of the request in ctx for the content module, and the
// authenticated Viewer, nil for a visitor.
func timelineViewer(ctx context.Context) (appcontent.Viewer, *Viewer) {
	v, ok := ViewerFrom(ctx)
	if !ok {
		return contentViewer(ctx), nil
	}
	return contentViewer(ctx), &v
}

// statusItem is one item of a page of statuses: a post (BoostID "") or a boost of StatusID.
// FollowedTags are the names of the followed hashtags that brought a post to home.
type statusItem struct {
	StatusID     string
	BoostID      string
	FollowedTags []string
}

// statuses presents items in order as viewer sees them in the filter context c (noFilter for
// none). An item whose status, boost, or booster is gone or hidden (since the page was read) is
// left out, and so is one that a hide filter of the viewer matches in c (ADR-0157 §7); the page
// keeps its cursor, so it may hold fewer items than its limit.
func (s *Server) statuses(ctx context.Context, viewer appcontent.Viewer, c timeline.FilterContext, items []statusItem) ([]Status, error) {
	f, err := s.statusFilter(ctx, viewer, c)
	if err != nil {
		return nil, err
	}
	views, err := s.o.TimelineReader.Views(ctx, viewer, statusIDsOf(items))
	if err != nil {
		return nil, err
	}
	b, err := s.readBoosts(ctx, items)
	if err != nil {
		return nil, err
	}
	parts, err := s.statusParts(ctx, f, views, b.found...)
	if err != nil {
		return nil, err
	}
	return s.rows(presentedItems{views: views, filter: f, boosts: b, parts: parts}, items), nil
}

func statusIDsOf(items []statusItem) []string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.StatusID
	}
	return ids
}

// itemBoosts are the boosts of the items of a page, by ID, and their boosters.
type itemBoosts struct {
	byID map[string]content.Boost
	// boosters are by account ID, without those that no longer exist; found are the same.
	boosters map[string]appaccount.Actor
	found    []appaccount.Actor
}

// readBoosts reads the boosts of items and their boosters together.
func (s *Server) readBoosts(ctx context.Context, items []statusItem) (itemBoosts, error) {
	var ids []string
	for _, it := range items {
		if it.BoostID != "" {
			ids = append(ids, it.BoostID)
		}
	}
	if len(ids) == 0 {
		return itemBoosts{}, nil
	}
	bs, err := s.o.TimelineReader.Boosts(ctx, ids)
	if err != nil {
		return itemBoosts{}, err
	}
	out := itemBoosts{byID: make(map[string]content.Boost, len(bs))}
	var boosters []string
	for _, b := range bs {
		out.byID[b.ID] = b
		if !slices.Contains(boosters, b.BoosterAccountID) {
			boosters = append(boosters, b.BoosterAccountID)
		}
	}
	if out.boosters, err = s.o.Accounts.FindByIDs(ctx, boosters); err != nil {
		return itemBoosts{}, err
	}
	for _, id := range boosters {
		if a, ok := out.boosters[id]; ok {
			out.found = append(out.found, a)
		}
	}
	return out, nil
}

// presentedItems are what the rows of a page are made of for one viewer.
type presentedItems struct {
	// views are the statuses of the items that the viewer may see, as the viewer sees them.
	views  []appcontent.StatusView
	filter *apptimeline.StatusFilter
	boosts itemBoosts
	parts  accountParts
}

// rows presents items in order from what was read of them, leaving out those that statuses does.
func (s *Server) rows(p presentedItems, items []statusItem) []Status {
	viewByID := make(map[string]appcontent.StatusView, len(p.views))
	byID := make(map[string]Status, len(p.views))
	for _, v := range p.views {
		viewByID[v.Status.ID] = v
		byID[v.Status.ID] = s.newStatus(v, p.parts)
	}
	out := make([]Status, 0, len(items))
	for _, it := range items {
		st, ok := byID[it.StatusID]
		if !ok {
			continue
		}
		if it.BoostID == "" {
			if len(it.FollowedTags) > 0 {
				st.FollowedTags = &it.FollowedTags
			}
			if applyJudgement(&st, p.filter.Judge(viewByID[it.StatusID], ""), false) {
				out = append(out, st)
			}
			continue
		}
		b, ok := p.boosts.byID[it.BoostID]
		if !ok {
			continue
		}
		booster, ok := p.boosts.boosters[b.BoosterAccountID]
		if !ok {
			continue
		}
		boosted := st
		row := Status{
			Id: b.ID, Uri: b.URI, CreatedAt: b.BoostedAt, Account: s.newAccount(booster, p.parts),
			Visibility: st.Visibility, Language: st.Language, Boost: &boosted,
			MediaAttachments: []MediaAttachment{}, Mentions: []StatusMention{}, Tags: []StatusTag{}, Emojis: []CustomEmoji{},
			Reactions: []StatusReaction{}, Filtered: []FilterResult{},
		}
		// A boost is judged by the boosted status, and its row carries the marks (ADR-0157 §3).
		if applyJudgement(&row, p.filter.Judge(viewByID[it.StatusID], b.BoosterAccountID), false) {
			out = append(out, row)
		}
	}
	return out
}

// timelineQuery is the query of a page; languages applies the viewer's timeline languages
// (FR-208).
func (s *Server) timelineQuery(ctx context.Context, v *Viewer, cursor *Cursor, limit *Limit, languages bool) (apptimeline.Query, error) {
	var q apptimeline.Query
	if cursor != nil {
		q.Before = *cursor
	}
	if limit != nil {
		q.Limit = *limit
	}
	if languages && v != nil && s.o.TimelineLanguages != nil {
		langs, err := s.o.TimelineLanguages(ctx, v.UserID)
		if err != nil {
			return q, fmt.Errorf("clientapi: the timeline languages of %s: %w", v.UserID, err)
		}
		q.Languages = langs
	}
	return q, nil
}

// statusPage presents a page of a timeline. An anonymous page is the same for every visitor,
// so shared caches may keep it briefly (ADR-0016); a viewer's page is not stored.
func (s *Server) statusPage(ctx context.Context, v *Viewer, c timeline.FilterContext, items []statusItem, next string) (StatusPageJSONResponse, error) {
	cache := cachePublic
	if v != nil {
		cache = cacheNoStore
	}
	statuses, err := s.statuses(ctx, contentViewer(ctx), c, items)
	if err != nil {
		return StatusPageJSONResponse{}, err
	}
	body := StatusPage{Items: statuses}
	if next != "" {
		body.NextCursor = &next
	}
	return StatusPageJSONResponse{Body: body, Headers: StatusPageResponseHeaders{CacheControl: &cache}}, nil
}

// entryItems returns the items of the entries of a timeline page.
func entryItems(entries []apptimeline.Entry) []statusItem {
	items := make([]statusItem, 0, len(entries))
	for _, e := range entries {
		it := statusItem{StatusID: e.StatusID, FollowedTags: e.FollowedTags}
		if e.Kind == timeline.KindBoost {
			it.BoostID = e.ID
		}
		items = append(items, it)
	}
	return items
}

// listAccountArticles serves GET /api/v1/accounts/{id}/statuses?articles=true: the account's
// articles, newest first (ADR-0160 §11).
func (s *Server) listAccountArticles(ctx context.Context, cv appcontent.Viewer, v *Viewer, accountID string, params ListAccountStatusesParams) (ListAccountStatusesResponseObject, error) {
	limit, _ := pageLimit(params.Limit)
	page, err := s.o.TimelineReader.Articles(ctx, cv, accountID, deref(params.Cursor), limit)
	if err != nil {
		return nil, err
	}
	items, err := s.filteredStatuses(ctx, cv, timeline.FilterContextAccount, page.Statuses)
	if err != nil {
		return nil, err
	}
	cache := cachePublic
	if v != nil {
		cache = cacheNoStore
	}
	body := AccountStatusPage{Items: items}
	if page.Next != "" {
		body.NextCursor = &page.Next
	}
	return ListAccountStatuses200JSONResponse{AccountStatusPageJSONResponse{
		Body: body, Headers: AccountStatusPageResponseHeaders{CacheControl: &cache},
	}}, nil
}

// GetHomeTimeline serves GET /api/v1/timelines/home.
func (s *Server) GetHomeTimeline(ctx context.Context, req GetHomeTimelineRequestObject) (GetHomeTimelineResponseObject, error) {
	cv, v := timelineViewer(ctx)
	if v == nil {
		return nil, errNoViewer
	}
	if p := s.plainPageProblem(ctx, req.Params.Cursor, req.Params.Limit); p != nil {
		return GetHomeTimelinedefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	q, err := s.timelineQuery(ctx, v, req.Params.Cursor, req.Params.Limit, true)
	if err != nil {
		return nil, err
	}
	p, err := s.o.Timelines.Home(ctx, cv, q)
	if err != nil {
		return nil, err
	}
	res, err := s.statusPage(ctx, v, timeline.FilterContextHome, entryItems(p.Entries), p.Next)
	return GetHomeTimeline200JSONResponse{res}, err
}

// GetLocalTimeline serves GET /api/v1/timelines/local. Visitors who are not logged in see only
// public posts; local posts need a logged-in viewer (ADR-0017). It is a 404 while the instance
// setting local_timeline_visibility is off, and a 401 for anonymous requests while it is signed_in
// (FR-202).
func (s *Server) GetLocalTimeline(ctx context.Context, req GetLocalTimelineRequestObject) (GetLocalTimelineResponseObject, error) {
	denied, err := s.timelineDenied(ctx, instance.Settings.LocalTimelineVisibility)
	if err != nil {
		return nil, err
	} else if denied != nil {
		return GetLocalTimelinedefaultApplicationProblemPlusJSONResponse(*denied), nil
	}
	cv, v := timelineViewer(ctx)
	if p := s.plainPageProblem(ctx, req.Params.Cursor, req.Params.Limit); p != nil {
		return GetLocalTimelinedefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	q, err := s.timelineQuery(ctx, v, req.Params.Cursor, req.Params.Limit, true)
	if err != nil {
		return nil, err
	}
	p, err := s.o.Timelines.Local(ctx, cv, q)
	if err != nil {
		return nil, err
	}
	res, err := s.statusPage(ctx, v, timeline.FilterContextPublic, entryItems(p.Entries), p.Next)
	return GetLocalTimeline200JSONResponse{res}, err
}

// timelineDenied returns the problem that refuses a timeline to the request under the instance
// setting access (FR-202): the 404 single-user-mode on a one-person server (ADR-0152 §4), a 404
// while it is off, and a 401 for an anonymous request while it is signed_in. It returns nil when
// the request may read the timeline.
func (s *Server) timelineDenied(ctx context.Context, access func(instance.Settings) instance.Audience) (*problem, error) {
	var settings instance.Settings
	if s.o.Instance != nil {
		var err error
		if settings, err = s.o.Instance.Settings(ctx); err != nil {
			return nil, fmt.Errorf("clientapi: instance settings: %w", err)
		}
	}
	if p := s.timelineSingleUserProblem(ctx, settings); p != nil {
		return p, nil
	}
	_, loggedIn := ViewerFrom(ctx)
	switch access(settings) {
	case instance.AudienceEveryone:
		return nil, nil
	case instance.AudienceSignedIn:
		if loggedIn {
			return nil, nil
		}
		body, headers := s.NewProblem(ctx, http.StatusUnauthorized, ProblemTypeUnauthenticated, s.Localizer(ctx).ServerErrorsUnauthenticated(), "")
		challenge := "Bearer"
		headers.WWWAuthenticate = &challenge
		return &problem{Body: body, Headers: headers, StatusCode: http.StatusUnauthorized}, nil
	default:
		p := s.notFoundResponse(ctx)
		return &p, nil
	}
}

// GetFederatedTimeline serves GET /api/v1/timelines/federated: the public posts of local and remote
// accounts. It is a 404 while the instance setting federated_timeline_visibility is off, and a 401
// for anonymous requests while it is signed_in (FR-202).
func (s *Server) GetFederatedTimeline(ctx context.Context, req GetFederatedTimelineRequestObject) (GetFederatedTimelineResponseObject, error) {
	denied, err := s.timelineDenied(ctx, instance.Settings.FederatedTimelineVisibility)
	if err != nil {
		return nil, err
	} else if denied != nil {
		return GetFederatedTimelinedefaultApplicationProblemPlusJSONResponse(*denied), nil
	}
	cv, v := timelineViewer(ctx)
	if p := s.plainPageProblem(ctx, req.Params.Cursor, req.Params.Limit); p != nil {
		return GetFederatedTimelinedefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	q, err := s.timelineQuery(ctx, v, req.Params.Cursor, req.Params.Limit, true)
	if err != nil {
		return nil, err
	}
	p, err := s.o.Timelines.Public(ctx, cv, q)
	if err != nil {
		return nil, err
	}
	res, err := s.statusPage(ctx, v, timeline.FilterContextPublic, entryItems(p.Entries), p.Next)
	return GetFederatedTimeline200JSONResponse{res}, err
}

// GetHashtagTimeline serves GET /api/v1/timelines/tag/{hashtag}. A hashtag that no status used
// has an empty timeline.
func (s *Server) GetHashtagTimeline(ctx context.Context, req GetHashtagTimelineRequestObject) (GetHashtagTimelineResponseObject, error) {
	cv, v := timelineViewer(ctx)
	if p := s.plainPageProblem(ctx, req.Params.Cursor, req.Params.Limit); p != nil {
		return GetHashtagTimelinedefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	q, err := s.timelineQuery(ctx, v, req.Params.Cursor, req.Params.Limit, true)
	if err != nil {
		return nil, err
	}
	var p apptimeline.Page
	tag, err := s.o.TimelineReader.Tag(ctx, req.Hashtag)
	switch {
	case err == nil:
		if p, err = s.o.Timelines.Hashtag(ctx, cv, tag.ID, q); err != nil {
			return nil, err
		}
	case !errors.Is(err, appcontent.ErrNotFound):
		return nil, err
	}
	res, err := s.statusPage(ctx, v, timeline.FilterContextPublic, entryItems(p.Entries), p.Next)
	return GetHashtagTimeline200JSONResponse{res}, err
}

// ListAccountStatuses serves GET /api/v1/accounts/{id}/statuses: the account's profile
// timeline, its pinned statuses in one page, its articles, or its posts with a hashtag
// (tagged), in that precedence; only_media and only_links narrow the profile timeline and the
// posts with a hashtag. An account that getAccount answers with a 404
// (unknown, not active, hidden by moderation, the instance actor, or blocking the viewer) is a
// 404 here too. The viewer's
// timeline languages do not apply: a profile shows the account in every language. The first
// page of a logged-in viewer may start fetching the recent posts of a remote account
// (Options.Outboxes, ADR-0006).
func (s *Server) ListAccountStatuses(ctx context.Context, req ListAccountStatusesRequestObject) (ListAccountStatusesResponseObject, error) {
	cv, v := timelineViewer(ctx)
	if p := s.plainPageProblem(ctx, req.Params.Cursor, req.Params.Limit); p != nil {
		return ListAccountStatusesdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	account, ok, err := s.visibleAccount(ctx, v, req.Id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return ListAccountStatusesdefaultApplicationProblemPlusJSONResponse(s.notFoundResponse(ctx)), nil
	}
	params := req.Params
	if params.Pinned != nil && *params.Pinned {
		cache := cachePublic
		if v != nil {
			cache = cacheNoStore
		}
		body := StatusPage{Items: []Status{}}
		// Every pinned status fits in the first page, so a cursor asks for an empty one.
		if params.Cursor == nil {
			views, err := s.o.TimelineReader.Pinned(ctx, cv, req.Id)
			if err != nil {
				return nil, err
			}
			if body.Items, err = s.filteredStatuses(ctx, cv, timeline.FilterContextAccount, views); err != nil {
				return nil, err
			}
		}
		return ListAccountStatuses200JSONResponse{AccountStatusPageJSONResponse{
			Body: AccountStatusPage{Items: body.Items}, Headers: AccountStatusPageResponseHeaders{CacheControl: &cache},
		}}, nil
	}
	if params.Articles != nil && *params.Articles {
		return s.listAccountArticles(ctx, cv, v, req.Id, params)
	}
	q, err := s.timelineQuery(ctx, v, params.Cursor, params.Limit, false)
	if err != nil {
		return nil, err
	}
	f := apptimeline.ProfileFilter{
		ExcludeReplies: params.ExcludeReplies != nil && *params.ExcludeReplies,
		ExcludeBoosts:  params.ExcludeBoosts != nil && *params.ExcludeBoosts,
		OnlyMedia:      params.OnlyMedia != nil && *params.OnlyMedia,
		OnlyLinks:      params.OnlyLinks != nil && *params.OnlyLinks,
	}
	var p apptimeline.Page
	tagged := params.Tagged != nil
	if tagged {
		// The posts of the account with the hashtag (feed_tag_entries); a hashtag that no status
		// used lists nothing.
		tag, err := s.o.TimelineReader.Tag(ctx, strings.TrimPrefix(*params.Tagged, "#"))
		switch {
		case err == nil:
			f.TagID = tag.ID
		case errors.Is(err, appcontent.ErrNotFound):
		default:
			return nil, err
		}
	}
	if !tagged || f.TagID != "" {
		if p, err = s.o.Timelines.Profile(ctx, cv, req.Id, f, q); err != nil {
			return nil, err
		}
	}
	res, err := s.statusPage(ctx, v, timeline.FilterContextAccount, entryItems(p.Entries), p.Next)
	if err != nil {
		return nil, err
	}
	out := AccountStatusPage{Items: res.Body.Items, NextCursor: res.Body.NextCursor}
	if params.Cursor == nil && !tagged && v != nil && s.o.Outboxes != nil && !account.Account.IsLocal() {
		// The page shows what is stored now; the fetched posts show when it is read again.
		started, err := s.o.Outboxes.FetchOutbox(ctx, v.AccountID, req.Id)
		if err != nil {
			s.o.Logger.WarnContext(ctx, "fetch remote outbox", slog.String("account_id", req.Id), slog.Any("error", err))
		}
		if started {
			out.RemoteFetchStarted = &started
		}
	}
	return ListAccountStatuses200JSONResponse{AccountStatusPageJSONResponse{
		Body: out, Headers: AccountStatusPageResponseHeaders{CacheControl: res.Headers.CacheControl},
	}}, nil
}
