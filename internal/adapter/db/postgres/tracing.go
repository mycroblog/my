// SPDX-License-Identifier: AGPL-3.0-only

package postgres

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/jackc/pgx/v5"

	"github.com/mycroblog/my/internal/adapter/telemetry/dbtrace"
	"github.com/mycroblog/my/internal/app/kernel"
)

// tracerRef holds the Tracer of a DB, which SetTracer sets after the pool's QueryTracer exists,
// and the span of the transaction that each connection of the pool runs, if any.
type tracerRef struct {
	t atomic.Pointer[kernel.Tracer]
	// txs maps a *pgx.Conn in a transaction to the context of the span of the transaction's
	// attempt, from BEGIN until the connection goes back to the pool, so that the spans of its
	// queries and of its COMMIT or ROLLBACK go under that span whatever context they run on.
	txs sync.Map
}

// hold puts the queries of conn under the span of sctx until release; it does nothing when
// the Tracer records nothing.
func (r *tracerRef) hold(sctx context.Context, conn *pgx.Conn) {
	if r == nil || kernel.IsNopTracer(r.get()) {
		return
	}
	r.txs.Store(conn, sctx)
}

// release ends what hold began, before conn goes back to the pool.
func (r *tracerRef) release(conn *pgx.Conn) {
	if r != nil {
		r.txs.Delete(conn)
	}
}

// txSpan returns the context of the span of the transaction that conn runs, or nil.
func (r *tracerRef) txSpan(conn *pgx.Conn) context.Context {
	if v, ok := r.txs.Load(conn); ok {
		return v.(context.Context)
	}
	return nil
}

func (r *tracerRef) set(t kernel.Tracer) {
	t = kernel.TracerOrNop(t)
	r.t.Store(&t)
}

func (r *tracerRef) get() kernel.Tracer {
	if r == nil {
		return kernel.NopTracer{}
	}
	if t := r.t.Load(); t != nil {
		return *t
	}
	return kernel.NopTracer{}
}

// queryTracer is the pgx QueryTracer of the pool: a span of every query, named after the sqlc
// query (dbtrace.QuerySpan).
type queryTracer struct{ ref *tracerRef }

var _ pgx.QueryTracer = queryTracer{}

type querySpanKey struct{}

// TraceQueryStart starts the span of a query, under the span of the transaction's attempt when
// conn runs one (tracerRef.hold).
func (q queryTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	t := q.ref.get()
	if kernel.IsNopTracer(t) {
		return ctx
	}
	ctx, s := dbtrace.StartQuery(dbtrace.Under(ctx, q.ref.txSpan(conn)), t, dbtrace.SystemPostgreSQL, data.SQL)
	return context.WithValue(ctx, querySpanKey{}, s)
}

func (queryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if s, ok := ctx.Value(querySpanKey{}).(kernel.Span); ok {
		err := data.Err
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
		dbtrace.End(s, err)
	}
}
