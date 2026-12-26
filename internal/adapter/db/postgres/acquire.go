// SPDX-License-Identifier: AGPL-3.0-only

package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mycroblog/my/internal/app/kernel"
)

// connections runs statements and transactions on connections of the pool, bounding only the wait
// for a connection: pgx has no such bound, and the context it takes would also end the statement.
// The statement and the transaction run under the caller's context, however long they take.
type connections struct {
	pool *pgxpool.Pool
	// wait is the bound, set once before the pool is used; 0 means none.
	wait time.Duration
	// timeouts counts the acquisitions that the bound ended: pgx counts those with the ones whose
	// caller gave up (CanceledAcquireCount), which are not the database's doing.
	timeouts atomic.Int64
	// shared holds a slot for each connection that the work of kernel.WithSharedConnections has.
	shared chan struct{}
	// tracer puts the queries of a transaction under the span of its attempt (BeginTx).
	tracer *tracerRef
}

// newConnections returns the connections of pool, half of which, and at least one, the work of
// kernel.WithSharedConnections may have at once.
func newConnections(pool *pgxpool.Pool, tracer *tracerRef) *connections {
	return &connections{pool: pool, tracer: tracer, shared: make(chan struct{}, max(1, pool.Config().MaxConns/2))}
}

type poolConn = pgxpool.Conn

// pooledConn is a connection of the pool and, for shared work, its slot.
type pooledConn struct {
	*poolConn
	slot <-chan struct{}
}

// Release gives the connection back, and then the slot.
func (c *pooledConn) Release() {
	c.poolConn.Release()
	if c.slot != nil {
		<-c.slot
	}
}

// acquire returns a connection of the pool. It fails with an error wrapping kernel.ErrDatabaseBusy
// when none became free within the bound, and notes that on ctx. Shared work waits for a slot
// first, within the same bound, and that wait takes no place in the pool's queue.
func (c *connections) acquire(ctx context.Context) (*pooledConn, error) {
	waiting := ctx
	if c.wait > 0 {
		var cancel context.CancelFunc
		waiting, cancel = context.WithTimeoutCause(ctx, c.wait, kernel.ErrDatabaseBusy)
		defer cancel()
	}
	conn, err := c.take(waiting)
	if err == nil {
		return conn, nil
	}
	// The caller's own deadline or cancellation is not a busy database.
	if ctx.Err() == nil && errors.Is(context.Cause(waiting), kernel.ErrDatabaseBusy) {
		c.timeouts.Add(1)
		kernel.NoteDatabaseBusy(ctx)
		return nil, fmt.Errorf("postgres: waited %s: %w", c.wait, kernel.ErrDatabaseBusy)
	}
	return nil, err
}

// take returns a connection of the pool, with a slot of shared for shared work.
func (c *connections) take(ctx context.Context) (*pooledConn, error) {
	var slot chan struct{}
	if kernel.SharesConnections(ctx) {
		slot = c.shared
		select {
		case slot <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	conn, err := c.pool.Acquire(ctx)
	if err != nil {
		if slot != nil {
			<-slot
		}
		return nil, err
	}
	return &pooledConn{poolConn: conn, slot: slot}, nil
}

// attempts bounds how often a statement starts again on another connection: once per connection of
// the pool, and once more on a new one, as pgxpool bounds its own acquire.
func (c *connections) attempts() int { return int(c.pool.Config().MaxConns) + 1 }

// again reports whether a statement that failed with err runs again on another connection: the
// connection failed before anything reached PostgreSQL (pgconn.SafeToRetry), as one that
// PostgreSQL closed when it restarted does, and ctx has not ended. The failed connection is
// closed, and the pool drops it when it is released.
func again(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() == nil && pgconn.SafeToRetry(err)
}

// Exec runs a statement on a connection of the pool, again on another one when the first failed
// before sending it (again).
func (c *connections) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	for n := 1; ; n++ {
		conn, err := c.acquire(ctx)
		if err != nil {
			return pgconn.CommandTag{}, err
		}
		tag, err := conn.Exec(ctx, sql, args...)
		conn.Release()
		if n < c.attempts() && again(ctx, err) {
			continue
		}
		return tag, err
	}
}

// Query runs a query on a connection of the pool, which the rows give back once they end. A query
// whose connection failed before sending it runs again on another one, also when the failure
// shows only at the first row (again).
func (c *connections) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	for n := 1; ; n++ {
		conn, err := c.acquire(ctx)
		if err != nil {
			return nil, err
		}
		rows, err := conn.Query(ctx, sql, args...)
		if err != nil {
			conn.Release()
			if n < c.attempts() && again(ctx, err) {
				continue
			}
			return nil, err
		}
		r := &releasedRows{Rows: rows, conn: conn}
		// pgx reports a failed write of a prepared statement only when the rows are read: read the
		// first row here, while nothing has reached the caller.
		if r.Rows.Next() {
			r.first = true
			return r, nil
		}
		if n < c.attempts() && again(ctx, rows.Err()) {
			r.Close()
			continue
		}
		return r, nil
	}
}

// QueryRow runs a query for one row on a connection of the pool, given back by Scan, as Query does.
func (c *connections) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	rows, err := c.Query(ctx, sql, args...)
	if err != nil {
		return failedRow{err: err}
	}
	return rowOf{rows: rows}
}

// BeginTx starts a transaction on a connection of the pool, given back when it ends, on another
// connection when the first failed before sending BEGIN (again). The span in ctx, the span of the
// transaction's attempt, is the parent of the spans of BEGIN, of every query of the transaction,
// and of its COMMIT or ROLLBACK, whatever context they run on.
func (c *connections) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	for n := 1; ; n++ {
		conn, err := c.acquire(ctx)
		if err != nil {
			return nil, err
		}
		c.tracer.hold(ctx, conn.Conn())
		tx, err := conn.BeginTx(ctx, opts)
		if err != nil {
			c.tracer.release(conn.Conn())
			conn.Release()
			if n < c.attempts() && again(ctx, err) {
				continue
			}
			return nil, err
		}
		return &releasedTx{Tx: tx, conn: conn, tracer: c.tracer}, nil
	}
}

// releasedRows gives its connection back once the rows end, as the rows of the pool do. Query has
// already read the first row when first is set.
type releasedRows struct {
	pgx.Rows
	conn  *pooledConn
	once  sync.Once
	first bool
}

func (r *releasedRows) release() { r.once.Do(r.conn.Release) }

// Close implements pgx.Rows.
func (r *releasedRows) Close() {
	r.Rows.Close()
	r.release()
}

// Next implements pgx.Rows.
func (r *releasedRows) Next() bool {
	if r.first {
		r.first = false
		return true
	}
	if r.Rows.Next() {
		return true
	}
	r.Close()
	return false
}

// rowOf is the first row of rows, as pgx's QueryRow gives it: Scan fails with pgx.ErrNoRows when
// there is none, and closes the rows.
type rowOf struct{ rows pgx.Rows }

// Scan implements pgx.Row.
func (r rowOf) Scan(dest ...any) error {
	defer r.rows.Close()
	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			return err
		}
		return pgx.ErrNoRows
	}
	if err := r.rows.Scan(dest...); err != nil {
		return err
	}
	r.rows.Close()
	return r.rows.Err()
}

// failedRow is the row of a query that got no connection or failed to start.
type failedRow struct{ err error }

// Scan implements pgx.Row.
func (r failedRow) Scan(...any) error { return r.err }

// releasedTx gives its connection back once the transaction ends. A commit that failed may still
// be rolled back, which finds the transaction closed and releases nothing twice.
type releasedTx struct {
	pgx.Tx
	conn   *pooledConn
	tracer *tracerRef
	once   sync.Once
}

func (t *releasedTx) release() {
	t.once.Do(func() {
		t.tracer.release(t.conn.Conn())
		t.conn.Release()
	})
}

// Commit implements pgx.Tx.
func (t *releasedTx) Commit(ctx context.Context) error {
	defer t.release()
	return t.Tx.Commit(ctx)
}

// Rollback implements pgx.Tx.
func (t *releasedTx) Rollback(ctx context.Context) error {
	defer t.release()
	return t.Tx.Rollback(ctx)
}
