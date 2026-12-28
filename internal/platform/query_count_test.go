// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"
	"sync/atomic"
	"time"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/pkg/testkit"
)

// The query count tests count the queries of the work they measure only: other work of the App,
// such as its periodic jobs, records queries in traces of its own while that work runs.

// measuredSpan is the root of the work whose queries queriesOf counts.
var measuredSpan = kernel.SpanSpec{Name: "my.test.measured", Kind: kernel.SpanInternal}

// queriesOf counts the queries that fn makes under ctx: those of the trace it runs in.
func queriesOf(ctx context.Context, tracer *testkit.Tracer, fn func(context.Context)) int {
	ctx, span := tracer.Start(ctx, measuredSpan, kernel.Attrs{})
	fn(ctx)
	span.End("")
	return queriesIn(tracer, map[string]bool{tracer.LogIDs(ctx).TraceID: true}, 0)
}

// heldClock tells the time of its base, except while requestQueries holds it still.
type heldClock struct {
	base kernel.Clock
	at   *atomic.Pointer[time.Time]
}

// newHeldClock returns a heldClock on base, or on a steadyClock when base is nil.
func newHeldClock(base kernel.Clock) heldClock {
	if base == nil {
		base = newSteadyClock()
	}
	return heldClock{base: base, at: &atomic.Pointer[time.Time]{}}
}

func (c heldClock) Now() time.Time {
	if at := c.at.Load(); at != nil {
		return *at
	}
	return c.base.Now()
}

// requestQueries counts the queries of the HTTP requests that fn sends: those of the traces of
// the server spans that start while it runs. fn runs twice with the clock held still, and only
// the second run counts: the first fills what the server keeps between requests (the account
// state of a bearer, the rate limit's previous window), and the clock keeps it from expiring
// however long the setup and the first run took.
func requestQueries(tracer *testkit.Tracer, clock heldClock, fn func()) int {
	now := clock.base.Now()
	clock.at.Store(&now)
	defer clock.at.Store(nil)
	fn()
	return queriesIn(tracer, serverTraces(tracer, fn), 0)
}

// rebuiltQueries is requestQueries for a request whose document the server keeps for
// DocumentCacheTTL: the second run is at the end of that time, so that it builds the document again.
func rebuiltQueries(tracer *testkit.Tracer, clock heldClock, fn func()) int {
	now := clock.base.Now()
	clock.at.Store(&now)
	defer clock.at.Store(nil)
	fn()
	later := now.Add(appfederation.DocumentCacheTTL)
	clock.at.Store(&later)
	return queriesIn(tracer, serverTraces(tracer, fn), 0)
}

// serverTraces returns the traces of the server spans that start while fn runs: those of the
// HTTP requests it sends.
func serverTraces(tracer *testkit.Tracer, fn func()) map[string]bool {
	from := len(tracer.Spans())
	fn()
	traces := map[string]bool{}
	for _, sp := range tracer.Spans()[from:] {
		if sp.Kind == kernel.SpanServer {
			traces[sp.TraceID] = true
		}
	}
	return traces
}

// streamQueries counts the queries that the streams of traces (serverTraces of the requests that
// opened them) make while fn runs: a stream handles its signals in the trace of its request.
func streamQueries(tracer *testkit.Tracer, traces map[string]bool, fn func()) int {
	from := len(tracer.Spans())
	fn()
	return queriesIn(tracer, traces, from)
}

// queriesIn counts the query spans (counted) of traces from the from-th span the tracer recorded
// on.
func queriesIn(tracer *testkit.Tracer, traces map[string]bool, from int) int {
	count := 0
	for _, sp := range tracer.Spans()[from:] {
		if _, ok := counted(sp); ok && traces[sp.TraceID] {
			count++
		}
	}
	return count
}

// counted returns the operation of sp when it is a query that the query budgets count. A
// query's span is named after its operation and carries it as an attribute; a transaction's
// span does not. The statements that begin and end a transaction (BEGIN, COMMIT, ROLLBACK) are
// not counted: the budgets count the queries of the work, not how many transactions it takes.
func counted(sp testkit.RecordedSpan) (string, bool) {
	switch op := sp.Attrs["db.operation.name"]; op {
	case "", "BEGIN", "COMMIT", "ROLLBACK":
		return "", false
	default:
		return op, true
	}
}
