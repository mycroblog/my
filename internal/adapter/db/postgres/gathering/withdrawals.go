// SPDX-License-Identifier: AGPL-3.0-only

package gathering

import (
	"context"
	"time"

	"github.com/mycroblog/my/internal/adapter/db/postgres/gatheringgen"
	appgathering "github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/app/uow"
)

// The attendances that a block with an organizer ends (appgathering.WithdrawalRepository).

// UpcomingIDs implements appgathering.WithdrawalRepository.
func (r *Repository) UpcomingIDs(ctx context.Context, tx uow.Tx, now time.Time, after string, limit int) ([]string, error) {
	q, err := r.q(tx)
	if err != nil {
		return nil, err
	}
	ids, err := q.ListUpcomingGatheringIDs(ctx, gatheringgen.ListUpcomingGatheringIDsParams{Now: toTime(now), AfterID: after, RowLimit: toInt(limit)})
	return ids, wrap(err, "list the upcoming gatherings")
}

// HostedUpcomingIDs implements appgathering.WithdrawalRepository.
func (r *Repository) HostedUpcomingIDs(ctx context.Context, tx uow.Tx, accountIDs []string, now time.Time, after string, limit int) ([]string, error) {
	q, err := r.q(tx)
	if err != nil {
		return nil, err
	}
	list, err := listOf(accountIDs)
	if err != nil {
		return nil, err
	}
	ids, err := q.ListHostedUpcomingGatheringIDs(ctx, gatheringgen.ListHostedUpcomingGatheringIDsParams{
		AccountIds: list, Now: toTime(now), AfterID: after, RowLimit: toInt(limit),
	})
	return ids, wrap(err, "list the upcoming gatherings of their hosts")
}

// Respondents implements appgathering.WithdrawalRepository.
func (r *Repository) Respondents(ctx context.Context, tx uow.Tx, gatheringID, after string, limit int) ([]string, error) {
	q, err := r.q(tx)
	if err != nil {
		return nil, err
	}
	ids, err := q.ListGatheringRespondents(ctx, gatheringgen.ListGatheringRespondentsParams{GatheringID: gatheringID, AfterID: after, RowLimit: toInt(limit)})
	return ids, wrap(err, "list gathering respondents")
}

// DeleteVotes implements appgathering.WithdrawalRepository.
func (r *Repository) DeleteVotes(ctx context.Context, tx uow.Tx, gatheringID, accountID string) (int, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return 0, err
	}
	n, err := q.DeleteGatheringVotesOf(ctx, gatheringgen.DeleteGatheringVotesOfParams{GatheringID: gatheringID, AccountID: accountID})
	return int(n), wrap(err, "delete gathering votes")
}

// Titles implements appgathering.WithdrawalRepository.
func (r *Repository) Titles(ctx context.Context, tx uow.Tx, gatheringIDs []string) ([]appgathering.Title, error) {
	if len(gatheringIDs) == 0 {
		return nil, nil
	}
	q, err := r.q(tx)
	if err != nil {
		return nil, err
	}
	list, err := listOf(gatheringIDs)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListGatheringTitles(ctx, list)
	if err != nil {
		return nil, wrap(err, "list gathering titles")
	}
	out := make([]appgathering.Title, len(rows))
	for i, row := range rows {
		out[i] = appgathering.Title{GatheringID: row.GatheringID, Title: row.Title, Since: fromTime(row.RevisedAt)}
	}
	return out, nil
}
