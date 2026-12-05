// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"

	"github.com/mycroblog/my/internal/adapter/db/postgres"
	"github.com/mycroblog/my/internal/adapter/db/postgres/contentgen"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/domain/content"
)

// FindAccountInteractions implements content.InteractionRepository: one query per kind, read
// together (postgres.DB.ReadTogether), mapped as the reads of one status map their rows.
func (r *InteractionRepository) FindAccountInteractions(ctx context.Context, accountID string, statusIDs []string) (appcontent.AccountInteractions, error) {
	out := appcontent.AccountInteractions{
		Favourites: map[string]content.Favourite{}, BoostEdges: map[string]content.BoostEdge{}, Bookmarks: map[string]content.Bookmark{},
		Pins: map[string]content.Pin{}, Reactions: map[string][]content.Reaction{},
	}
	if len(statusIDs) == 0 {
		return out, nil
	}
	q := r.db.reader()
	err := r.db.ReadTogether(ctx, "content.account_interactions",
		func(ctx context.Context) error {
			favourites, err := q.ListFavouritesOn(ctx, contentgen.ListFavouritesOnParams{AccountID: accountID, StatusIds: statusIDs})
			if err != nil {
				return postgres.Wrap(err, "list favourites of "+accountID)
			}
			for _, row := range favourites {
				out.Favourites[row.StatusID] = favouriteFrom(row)
			}
			return nil
		},
		func(ctx context.Context) error {
			edges, err := q.ListBoostEdgesOn(ctx, contentgen.ListBoostEdgesOnParams{AccountID: accountID, StatusIds: statusIDs})
			if err != nil {
				return postgres.Wrap(err, "list boost edges of "+accountID)
			}
			for _, row := range edges {
				out.BoostEdges[row.StatusID] = content.BoostEdge(row)
			}
			return nil
		},
		func(ctx context.Context) error {
			bookmarks, err := q.ListBookmarksOn(ctx, contentgen.ListBookmarksOnParams{AccountID: accountID, StatusIds: statusIDs})
			if err != nil {
				return postgres.Wrap(err, "list bookmarks of "+accountID)
			}
			for _, row := range bookmarks {
				out.Bookmarks[row.StatusID] = bookmarkFrom(row)
			}
			return nil
		},
		func(ctx context.Context) error {
			pins, err := q.ListStatusPinsOn(ctx, contentgen.ListStatusPinsOnParams{AccountID: accountID, StatusIds: statusIDs})
			if err != nil {
				return postgres.Wrap(err, "list pins of "+accountID)
			}
			for _, row := range pins {
				out.Pins[row.StatusID] = pinFrom(row)
			}
			return nil
		},
		func(ctx context.Context) error {
			reactions, err := q.ListAccountReactionsOn(ctx, contentgen.ListAccountReactionsOnParams{AccountID: accountID, StatusIds: statusIDs})
			if err != nil {
				return postgres.Wrap(err, "list reactions of an account")
			}
			for _, row := range reactions {
				out.Reactions[row.StatusID] = append(out.Reactions[row.StatusID], reactionFrom(row))
			}
			return nil
		},
	)
	return out, err
}

// ListReactionCountsOf implements content.InteractionRepository.
func (r *InteractionRepository) ListReactionCountsOf(ctx context.Context, statusIDs []string, limit int) (map[string][]content.ReactionCount, error) {
	out := map[string][]content.ReactionCount{}
	if len(statusIDs) == 0 || limit <= 0 {
		return out, nil
	}
	rows, err := r.db.reader().ListReactionCountsOf(ctx, contentgen.ListReactionCountsOfParams{StatusIds: statusIDs, PageLimit: int64(limit)})
	if err != nil {
		return nil, postgres.Wrap(err, "list reaction counts")
	}
	for _, c := range reactionCountsFrom(rows) {
		out[c.StatusID] = append(out[c.StatusID], c)
	}
	return out, nil
}

// FindBoosts implements content.InteractionRepository.
func (r *InteractionRepository) FindBoosts(ctx context.Context, ids []string) (map[string]content.Boost, error) {
	out := map[string]content.Boost{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.reader().ListBoostsByIDs(ctx, ids)
	if err != nil {
		return nil, postgres.Wrap(err, "list boosts")
	}
	for _, row := range rows {
		out[row.ID] = boostFrom(row)
	}
	return out, nil
}
