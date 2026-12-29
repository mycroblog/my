// SPDX-License-Identifier: AGPL-3.0-only

package timeline

import (
	"testing"
	"time"

	postgrescontent "github.com/mycroblog/my/internal/adapter/db/postgres/content"
	postgresgraph "github.com/mycroblog/my/internal/adapter/db/postgres/graph"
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
// the followed accounts, and that the read of an entry just added keeps its own.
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
			justAdded bool
			want      int
		}{{false, 0}, {true, 1}} {
			q := apptimeline.HomeQuery{Window: apptimeline.Window{ViewerAccountID: viewer, Now: time.Now(), Limit: 20}, Floor: viewer, JustAdded: c.justAdded}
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
				t.Errorf("prepared statements of ListHomeEntries with JustAdded %t = %d, want %d", c.justAdded, got, c.want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
