// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"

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

// requestQueries counts the queries of the HTTP requests that fn sends: those of the traces of
// the server spans that start while it runs.
func requestQueries(tracer *testkit.Tracer, fn func()) int {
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
