// SPDX-License-Identifier: AGPL-3.0-only

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mycroblog/my/internal/app/uow"
)

// breakConnection closes the socket of the pool's only connection under pgx, as PostgreSQL does
// when it restarts, after running query on it so that pgx has prepared it there.
func breakConnection(t *testing.T, db *DB, query string) {
	t.Helper()
	conn, err := db.pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if query != "" {
		var n int
		if err := conn.QueryRow(t.Context(), query).Scan(&n); err != nil {
			t.Fatal(err)
		}
	}
	if err := conn.Conn().PgConn().Conn().Close(); err != nil {
		t.Fatal(err)
	}
	conn.Release()
}

func TestStatementsRunAgainOnAnotherConnectionAfterAClosedOne(t *testing.T) {
	const query = "SELECT 1"
	for name, run := range map[string]func(context.Context, *DB) error{
		"Exec": func(ctx context.Context, db *DB) error {
			_, err := db.Exec(ctx, query)
			return err
		},
		"Query": func(ctx context.Context, db *DB) error {
			rows, err := db.conns.Query(ctx, query)
			if err != nil {
				return err
			}
			n := 0
			for rows.Next() {
				n++
			}
			if n != 1 {
				t.Errorf("Query read %d rows, want 1", n)
			}
			return rows.Err()
		},
		"QueryRow": func(ctx context.Context, db *DB) error {
			var n int
			return db.conns.QueryRow(ctx, query).Scan(&n)
		},
		"Tx": func(ctx context.Context, db *DB) error {
			return db.Tx(ctx, func(uow.Tx) error { return nil })
		},
		"Read": func(ctx context.Context, db *DB) error {
			return db.Read(ctx, func(uow.Tx) error { return nil })
		},
	} {
		for _, prepared := range []bool{false, true} {
			label := name
			if prepared {
				label += "/prepared"
			}
			t.Run(label, func(t *testing.T) {
				db := newBoundedDB(t, 0)
				warm := ""
				if prepared {
					warm = query
				}
				breakConnection(t, db, warm)
				if err := run(t.Context(), db); err != nil {
					t.Fatalf("%s after the connection closed: %v, want it to run on a new one", name, err)
				}
			})
		}
	}
}

func TestQueryRowWithoutARowStillFailsWithErrNoRows(t *testing.T) {
	db := newBoundedDB(t, 0)
	var n int
	if err := db.conns.QueryRow(t.Context(), "SELECT 1 WHERE false").Scan(&n); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("QueryRow of no row = %v, want pgx.ErrNoRows", err)
	}
}
