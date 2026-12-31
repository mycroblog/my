// SPDX-License-Identifier: AGPL-3.0-only

package timeline

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	postgrescontent "github.com/mycroblog/my/internal/adapter/db/postgres/content"
	postgresgraph "github.com/mycroblog/my/internal/adapter/db/postgres/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/pkg/testkit/timelinetest"
)

func TestTimelineContract(t *testing.T) {
	timelinetest.TimelineContract(t, func(t *testing.T, opts uow.Options) timelinetest.TimelineHarness {
		db := newTestDB(t, opts)
		return timelinetest.TimelineHarness{
			UnitOfWork: db, Statuses: postgrescontent.NewStatusRepository(db), Interactions: postgrescontent.NewInteractionRepository(db),
			Graph: postgresgraph.NewRepository(db), Timeline: NewRepository(db),
		}
	})
}

// TestHomePageIsPlannedPerCall checks that a page of the home timeline leaves no prepared statement
// on its connection, for which PostgreSQL would turn to a generic plan that reads every entry of
// the followed accounts, and that the read of one entry keeps its own.
func TestHomePageIsPlannedPerCall(t *testing.T) {
	db := newTestDB(t, uow.Options{})
	ctx := t.Context()
	const viewer = "01900000-0000-7000-8000-000000000001"
	err := db.Tx(ctx, func(tx uow.Tx) error {
		in, err := db.In(tx)
		if err != nil {
			return err
		}
		conn, err := db.PgxTx(tx)
		if err != nil {
			return err
		}
		for _, c := range []struct {
			oneEntry bool
			want     int
		}{{false, 0}, {true, 1}} {
			q := apptimeline.HomeQuery{Window: apptimeline.Window{ViewerAccountID: viewer, Now: time.Now(), Limit: 20, OneEntry: c.oneEntry}, Floor: viewer}
			for range 2 {
				if _, err := NewRepository(in).ListHome(ctx, q); err != nil {
					return err
				}
			}
			var got int
			if err := conn.QueryRow(ctx, "SELECT count(*) FROM pg_prepared_statements WHERE statement LIKE $1", "%name: ListHomeEntries %").Scan(&got); err != nil {
				return err
			}
			if got != c.want {
				t.Errorf("prepared statements of ListHomeEntries with OneEntry %t = %d, want %d", c.oneEntry, got, c.want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestOneEntryReadsAreBounded checks that the read of one entry, however old, scans no index from
// that entry up: home keeps a prepared statement whose generic plan bounds the ID on both sides,
// and the local and federated timelines are planned for the entry.
func TestOneEntryReadsAreBounded(t *testing.T) {
	db := newTestDB(t, uow.Options{})
	ctx := t.Context()
	const id = "01900000-0000-7000-8000-000000000001"
	err := db.Tx(ctx, func(tx uow.Tx) error {
		in, err := db.In(tx)
		if err != nil {
			return err
		}
		conn, err := db.PgxTx(tx)
		if err != nil {
			return err
		}
		w := apptimeline.Window{ViewerAccountID: id, Before: kernel.UUIDAfter(id), Now: time.Now(), Limit: 20, OneEntry: true}
		repo := NewRepository(in)
		if _, err := repo.ListHome(ctx, apptimeline.HomeQuery{Window: w, Floor: id}); err != nil {
			return err
		}
		if _, err := repo.ListLocal(ctx, apptimeline.LocalQuery{Window: w, Floor: id}); err != nil {
			return err
		}
		if _, err := repo.ListPublic(ctx, apptimeline.PublicQuery{Window: w, Floor: id}); err != nil {
			return err
		}
		var planned int
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM pg_prepared_statements WHERE statement LIKE '-- name: ListLocalEntries %' OR statement LIKE '-- name: ListPublicEntries %'").Scan(&planned); err != nil {
			return err
		}
		if planned != 0 {
			t.Errorf("%d prepared statements of the local and federated timelines, want none", planned)
		}

		var name string
		if err := conn.QueryRow(ctx, "SELECT name FROM pg_prepared_statements WHERE statement LIKE '-- name: ListHomeEntries %'").Scan(&name); err != nil {
			return err
		}
		// Few rows make every scan cheap: keep the planner to the indexes.
		if _, err := conn.Exec(ctx, "SET LOCAL plan_cache_mode = force_generic_plan; SET LOCAL enable_seqscan = off", pgx.QueryExecModeSimpleProtocol); err != nil {
			return err
		}
		rows, err := conn.Query(ctx, fmt.Sprintf("EXPLAIN EXECUTE %s('%s', '%s', '%s', now(), true, '{}', '{}', '{}', 20)", pgx.Identifier{name}.Sanitize(), id, w.Before, id), pgx.QueryExecModeSimpleProtocol)
		if err != nil {
			return err
		}
		plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(plan, func(l string) bool {
			return strings.Contains(l, "Index Cond:") && strings.Contains(l, "id < COALESCE(") && strings.Contains(l, "id >= COALESCE(")
		}) {
			t.Errorf("no index scan of the generic plan bounds the ID on both sides:\n%s", strings.Join(plan, "\n"))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
