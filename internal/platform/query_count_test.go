// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/pkg/testkit"
)

// The query count tests count the queries of the work they measure only: other work of the App,
// such as its periodic jobs, records queries in traces of its own while that work runs.

// measuredSpan is the root of the work whose queries queriesOf counts.
var measuredSpan = kernel.SpanSpec{Name: "my.test.measured", Kind: kernel.SpanInternal}

// queriesOf counts the queries that fn makes under ctx: those of the trace it runs in.
func queriesOf(tracer *testkit.Tracer, ctx context.Context, fn func(context.Context)) int {
	ctx, span := tracer.Start(ctx, measuredSpan, kernel.Attrs{})
	fn(ctx)
	span.End("")
	return queriesIn(tracer, map[string]bool{tracer.LogIDs(ctx).TraceID: true})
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
	from := len(tracer.Spans())
	fn()
	traces := map[string]bool{}
	for _, sp := range tracer.Spans()[from:] {
		if sp.Kind == kernel.SpanServer {
			traces[sp.TraceID] = true
		}
	}
	return queriesIn(tracer, traces)
}

// queriesIn counts the query spans of traces. A query's span is named after its operation
// (SELECT, BEGIN, ...) and carries it as an attribute; a transaction's span does not.
func queriesIn(tracer *testkit.Tracer, traces map[string]bool) int {
	count := 0
	for _, sp := range tracer.Spans() {
		if traces[sp.TraceID] && sp.Attrs["db.operation.name"] != "" {
			count++
		}
	}
	return count
}
