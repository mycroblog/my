// SPDX-License-Identifier: AGPL-3.0-only

// Package sysmetrics declares the system metrics of ADR-0055 §10 on kernel.Meter and measures
// them at the boundary of the adapters: the process (RegisterProcess), the connection pools of
// the database adapters (their RegisterMetrics), the operations of the queue, key-value,
// stream, and blob adapters (the KV, Blobs, Bus, Jobs, and Source decorators), the long-lived
// connections (TrackConn), and the outbound HTTP of internal/adapter/httpclient. The Go
// runtime metrics come from the otel adapter. The same decorators start a span of AdapterSpan
// for each operation (ADR-0055 §13).
//
// Names follow the OpenTelemetry semantic conventions where they define the metric and start
// with "my." otherwise (ADR-0055 §3). Labels never carry a remote host, an account, a URL, or a
// blob key (ADR-0055 §10). The totals that the kernel and the pools keep (CPU time, connection
// waits) are observable counters, which only grow until the process restarts.
//
// The domain and application layers never see these metrics: the platform wraps the adapters
// with the decorators when it assembles them. With metrics_exporter = none, whose Meter is a
// UnitLineMeter, the decorators and RegisterPool put the adapter operations and the pools' use
// on the line that ends each unit of work instead (ADR-0055 §5); every decorator returns the
// adapter itself when the Meter records nothing and is no UnitLineMeter (kernel.NopMeter) and
// the Tracer records nothing (kernel.NopTracer).
package sysmetrics

import (
	"context"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
)

// Label keys.
const (
	LabelAdapter   = "my.adapter"
	LabelOperation = "my.operation"
	LabelOutcome   = "my.outcome"
)

// Outcomes of an adapter operation. A lookup that finds nothing (a missing key or blob) is a
// success: it is the answer, not a failure of the adapter.
const (
	OutcomeSuccess = "success"
	OutcomeError   = "error"
)

// The adapter operation metrics of ADR-0055 §10 The failures are the measurements of
// AdapterOperationDuration whose my.outcome is error.
var (
	AdapterOperationDuration = kernel.Instrument{
		Name: "my.adapter.operation.duration", Unit: "s",
		Description: "Duration of the operations of the queue, key-value, stream, and blob adapters.",
		LabelKeys:   []string{LabelAdapter, LabelOperation, LabelOutcome}, Buckets: kernel.LongDurationBuckets,
	}
	// AdapterOperationSize is the bytes of the blob that a blob put wrote or a blob get
	// opened, with the labels of AdapterOperationDuration, so that the two give the time per
	// byte of a blob store. Its bounds run from 1 KiB, by fours, to 256 MiB, above the
	// default media_max_av_bytes (100 MiB).
	AdapterOperationSize = kernel.Instrument{
		Name: "my.adapter.operation.size", Unit: "By",
		Description: "Bytes that the blob adapters' puts wrote and gets opened.",
		LabelKeys:   []string{LabelAdapter, LabelOperation, LabelOutcome},
		Buckets:     []float64{1 << 10, 4 << 10, 16 << 10, 64 << 10, 256 << 10, 1 << 20, 4 << 20, 16 << 20, 64 << 20, 256 << 20},
	}
	AdapterConnections = kernel.Instrument{
		Name: "my.adapter.connections", Unit: "{connection}",
		Description: "Long-lived connections of the adapters that are open: the Valkey client's and the stream listener's.",
		LabelKeys:   []string{LabelAdapter},
	}
	AdapterReconnects = kernel.Instrument{
		Name: "my.adapter.reconnects", Unit: "{connection}",
		Description: "Long-lived connections of the adapters opened again after one was lost or closed.",
		LabelKeys:   []string{LabelAdapter},
	}
)

// AdapterSpan is the span of one operation of the queue, key-value, stream, and blob adapters
// (ADR-0055 §13), named "<my.adapter> <my.operation>" (such as "blob.s3 put"). A failed
// operation ends it with its error.type; its attributes never carry a key, a URL, or an
// account.
var AdapterSpan = kernel.SpanSpec{
	Name: "my.adapter.operation", Kind: kernel.SpanClient, AttrKeys: []string{LabelAdapter, LabelOperation},
}

// measures reports whether the decorators measure the operations of the adapters on m: m
// records them, or it is a UnitLineMeter, which counts them on the line of each unit of work.
func measures(m kernel.Meter) bool {
	_, lines := m.(*UnitLineMeter)
	return lines || !kernel.IsNop(m)
}

// decorates reports whether the decorators wrap an adapter for m and t: m measures the
// operations or t records their spans.
func decorates(m kernel.Meter, t kernel.Tracer) bool {
	return measures(m) || !kernel.IsNopTracer(t)
}

// operations records the duration and outcome of the operations of one adapter, or, on a
// UnitLineMeter, counts them in the unit of work of their context, and traces each.
type operations struct {
	h       kernel.Histogram // nil when the Meter measures nothing
	adapter string
	perUnit bool
	tracer  kernel.Tracer // nil when the Tracer records nothing
}

func newOperations(m kernel.Meter, t kernel.Tracer, adapter string) operations {
	o := operations{adapter: adapter}
	if measures(m) {
		_, o.perUnit = m.(*UnitLineMeter)
		o.h = m.Histogram(AdapterOperationDuration)
	}
	if !kernel.IsNopTracer(t) {
		o.tracer = t
	}
	return o
}

// operation is one operation in progress.
type operation struct {
	op    string
	start time.Time
	span  kernel.Span // nil without a Tracer
}

// begin starts the operation op, with its span as the child of the span in ctx; the adapter
// runs it with the returned context.
func (o operations) begin(ctx context.Context, op string) (context.Context, operation) {
	r := operation{op: op, start: time.Now()}
	if o.tracer != nil {
		ctx, r.span = o.tracer.Start(ctx, AdapterSpan.Named(o.adapter+" "+op),
			kernel.NewAttrs(kernel.StringAttr(LabelAdapter, o.adapter), kernel.StringAttr(LabelOperation, op)))
	}
	return ctx, r
}

// done ends the operation r, which failed with err unless ok says that err is an answer rather
// than a failure.
func (o operations) done(ctx context.Context, r operation, err error, ok func(error) bool) {
	failed := err != nil && (ok == nil || !ok(err))
	r.end(failed, err)
	if o.h == nil {
		return
	}
	outcome := OutcomeSuccess
	if failed {
		outcome = OutcomeError
	}
	if o.perUnit {
		countInUnit(ctx, o.adapter, failed)
		return
	}
	o.h.Record(context.WithoutCancel(ctx), time.Since(r.start).Seconds(),
		kernel.NewLabels(LabelAdapter, o.adapter, LabelOperation, r.op, LabelOutcome, outcome))
}

// end ends the span of r alone, for an operation that is not measured.
func (r operation) end(failed bool, err error) {
	if r.span == nil {
		return
	}
	errorType := ""
	if failed {
		errorType = kernel.ErrorType(err)
	}
	r.span.End(errorType)
}
