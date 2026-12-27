// SPDX-License-Identifier: AGPL-3.0-only

package graph

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mycroblog/my/internal/adapter/db/sqlite"
	"github.com/mycroblog/my/internal/adapter/db/sqlite/graphgen"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/graph"
)

// RelationsAmong implements graph.Repository: one query per relation over ids.
func (r *Repository) RelationsAmong(ctx context.Context, accountID string, ids []string, now time.Time) (appgraph.RelationsAmong, error) {
	var out appgraph.RelationsAmong
	if len(ids) == 0 {
		return out, nil
	}
	q := r.db.reader()
	var err error
	if out.Blocked, err = q.ListBlockedAmong(ctx, graphgen.ListBlockedAmongParams{Viewer: accountID, Ids: ids}); err != nil {
		return out, sqlite.Wrap(err, "list blocked accounts among candidates")
	}
	if out.BlockedBy, err = q.ListBlockersAmong(ctx, graphgen.ListBlockersAmongParams{Viewer: accountID, Ids: ids}); err != nil {
		return out, sqlite.Wrap(err, "list blocking accounts among candidates")
	}
	if out.Muted, err = q.ListMutedAmong(ctx, graphgen.ListMutedAmongParams{Viewer: accountID, Ids: ids, Now: sqlite.ToMillis(now)}); err != nil {
		return out, sqlite.Wrap(err, "list muted accounts among candidates")
	}
	if out.Following, err = q.ListFollowedAmong(ctx, graphgen.ListFollowedAmongParams{Viewer: accountID, Ids: ids}); err != nil {
		return out, sqlite.Wrap(err, "list followed accounts among candidates")
	}
	rows, err := q.ListFollowCountersAmong(ctx, ids)
	if err != nil {
		return out, sqlite.Wrap(err, "list follow counters among candidates")
	}
	out.Counters = make([]graph.Counters, len(rows))
	for i, row := range rows {
		out.Counters[i] = graph.Counters(row)
	}
	return out, nil
}

// q returns the queries in tx, or on the reader when tx is nil.
func (r *Repository) q(tx uow.Tx) (*graphgen.Queries, error) {
	if tx == nil {
		return r.db.reader(), nil
	}
	return r.db.queries(tx)
}

// BlocksBetween implements graph.Repository.
func (r *Repository) BlocksBetween(ctx context.Context, tx uow.Tx, blockers, blocked []string) ([]graph.BlockEdge, error) {
	q, err := r.q(tx)
	if err != nil {
		return nil, err
	}
	from, err := json.Marshal(blockers)
	if err != nil {
		return nil, err
	}
	on, err := json.Marshal(blocked)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListBlocksBetween(ctx, graphgen.ListBlocksBetweenParams{Blockers: string(from), Blocked: string(on)})
	if err != nil {
		return nil, sqlite.Wrap(err, "list blocks between accounts")
	}
	out := make([]graph.BlockEdge, len(rows))
	for i, row := range rows {
		out[i] = graph.BlockEdge(row)
	}
	return out, nil
}
