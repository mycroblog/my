// SPDX-License-Identifier: AGPL-3.0-only

package sysmetrics_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/kv/memory"
	"github.com/mycroblog/my/internal/adapter/queue/inline"
	"github.com/mycroblog/my/internal/adapter/telemetry/sysmetrics"
	"github.com/mycroblog/my/internal/app/blob"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/pkg/testkit"
	"github.com/mycroblog/my/pkg/testkit/blobtest"
	"github.com/mycroblog/my/pkg/testkit/kerneltest"
	"github.com/mycroblog/my/pkg/testkit/queuetest"
	"github.com/mycroblog/my/pkg/testkit/streamtest"
)

var errDown = errors.New("down")

// spy records the span of the context of each call that reaches the adapter under a decorator,
// by the name of the method.
type spy struct {
	tr   *testkit.Tracer
	mu   sync.Mutex
	seen map[string]string
}

func newSpy(tr *testkit.Tracer) *spy { return &spy{tr: tr, seen: map[string]string{}} }

func (s *spy) saw(ctx context.Context, method string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen[method] = s.tr.LogIDs(ctx).SpanID
}

// startCaller starts the span of the work that calls the adapter.
func startCaller(t *testing.T, tr *testkit.Tracer) (context.Context, string) {
	t.Helper()
	ctx, _ := tr.Start(t.Context(), kernel.SpanSpec{Name: "caller", Kind: kernel.SpanInternal}, kernel.Attrs{})
	return ctx, tr.LogIDs(ctx).SpanID
}

// checkAdapterSpans checks that each method of want reached the adapter under a span of its own,
// a client span of AdapterSpan named "<adapter> <operation>" under the caller's span, ended with
// the error.type of want; that no other span of the adapter was recorded; and that tr saw no
// misuse, such as an attribute that the spec does not declare.
func checkAdapterSpans(t *testing.T, tr *testkit.Tracer, s *spy, adapter, caller string, want map[string]string) {
	t.Helper()
	byID := map[string]testkit.RecordedSpan{}
	for _, sp := range tr.Spans() {
		if sp.Name == "caller" {
			continue
		}
		byID[sp.SpanID] = sp
		op := sp.Attrs[sysmetrics.LabelOperation]
		if sp.Kind != kernel.SpanClient || sp.Attrs[sysmetrics.LabelAdapter] != adapter || op == "" || sp.Name != adapter+" "+op ||
			len(sp.Attrs) != 2 || sp.ParentID != caller || !sp.Ended {
			t.Errorf("span %+v, want an ended client span %q under the caller %s with my.adapter and my.operation alone", sp, adapter+" <operation>", caller)
		}
	}
	if len(byID) != len(want) {
		t.Errorf("%d spans of the adapter, want %d (one per call): %+v", len(byID), len(want), tr.Spans())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for method, errorType := range want {
		id, ok := s.seen[method]
		if !ok {
			t.Errorf("%s did not reach the adapter", method)
			continue
		}
		sp, ok := byID[id]
		if !ok {
			t.Errorf("%s ran under the span %q, which is no span of the adapter", method, id)
			continue
		}
		if sp.ErrorType != errorType {
			t.Errorf("%s: the span %s ended with %q, want %q", method, sp.Name, sp.ErrorType, errorType)
		}
	}
	if err := tr.Err(); err != nil {
		t.Error(err)
	}
}

// spyKV is a KeyValueStore that records the span of each call and fails Delete.
type spyKV struct {
	kernel.KeyValueStore
	s *spy
}

func (k spyKV) Get(ctx context.Context, ns, key string) ([]byte, error) {
	k.s.saw(ctx, "Get")
	return k.KeyValueStore.Get(ctx, ns, key)
}

func (k spyKV) Set(ctx context.Context, ns, key string, v []byte, ttl time.Duration) error {
	k.s.saw(ctx, "Set")
	return k.KeyValueStore.Set(ctx, ns, key, v, ttl)
}

func (k spyKV) Delete(ctx context.Context, _, _ string) error {
	k.s.saw(ctx, "Delete")
	return errDown
}

func (k spyKV) IncrBy(ctx context.Context, ns, key string, n int64, ttl time.Duration) (int64, error) {
	k.s.saw(ctx, "IncrBy")
	return k.KeyValueStore.IncrBy(ctx, ns, key, n, ttl)
}

func (k spyKV) CompareAndSwap(ctx context.Context, ns, key string, old, v []byte, ttl time.Duration) (bool, error) {
	k.s.saw(ctx, "CompareAndSwap")
	return k.KeyValueStore.CompareAndSwap(ctx, ns, key, old, v, ttl)
}

func (k spyKV) DeleteExpired(ctx context.Context, limit int) (int64, error) {
	k.s.saw(ctx, "DeleteExpired")
	return k.KeyValueStore.DeleteExpired(ctx, limit)
}

// TestKVTraces checks that every operation of the key-value store is a span under its caller's,
// with the store running under it; a missing key is no failure, an error is (ADR-0055 §13).
func TestKVTraces(t *testing.T) {
	tr := testkit.NewTracer()
	s := newSpy(tr)
	kv := sysmetrics.KV(spyKV{memory.New(testkit.NewClock(time.Now())), s}, kernel.NopMeter{}, tr, "kv.test")
	ctx, caller := startCaller(t, tr)
	if _, err := kv.Get(ctx, "ns", "missing"); !errors.Is(err, kernel.ErrKeyNotFound) {
		t.Fatalf("Get = %v", err)
	}
	if err := kv.Set(ctx, "ns", "k", []byte("v"), time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := kv.Delete(ctx, "ns", "k"); !errors.Is(err, errDown) {
		t.Fatalf("Delete = %v", err)
	}
	if _, err := kv.IncrBy(ctx, "ns", "n", 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := kv.CompareAndSwap(ctx, "ns", "k", []byte("v"), []byte("w"), time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := kv.DeleteExpired(ctx, 10); err != nil {
		t.Fatal(err)
	}
	checkAdapterSpans(t, tr, s, "kv.test", caller, map[string]string{
		"Get": "", "Set": "", "Delete": "_OTHER", "IncrBy": "", "CompareAndSwap": "", "DeleteExpired": "",
	})
	if got := tr.Named("kv.test get"); len(got) != 1 {
		t.Errorf("spans named %q = %d, want 1", "kv.test get", len(got))
	}
}

// spyBlobs is a blob.Store that records the span of each call, fails Delete, and fails the first
// key of DeleteMany.
type spyBlobs struct {
	blob.Store
	s *spy
}

func (b spyBlobs) Put(ctx context.Context, key string, r io.Reader, o blob.PutOptions) (blob.Info, error) {
	b.s.saw(ctx, "Put")
	return b.Store.Put(ctx, key, r, o)
}

func (b spyBlobs) Get(ctx context.Context, key string) (io.ReadCloser, blob.Info, error) {
	b.s.saw(ctx, "Get")
	return b.Store.Get(ctx, key)
}

func (b spyBlobs) Head(ctx context.Context, key string) (blob.Info, error) {
	b.s.saw(ctx, "Head")
	return b.Store.Head(ctx, key)
}

func (b spyBlobs) Delete(ctx context.Context, _ string) error {
	b.s.saw(ctx, "Delete")
	return errDown
}

func (b spyBlobs) DeleteMany(ctx context.Context, keys []string) error {
	b.s.saw(ctx, "DeleteMany")
	return blob.NewDeleteError(map[string]error{keys[0]: errDown})
}

// TestBlobsTraces checks that every operation of the blob store is a span under its caller's,
// with the store running under it, and no key in its attributes; a missing blob is no failure,
// an error is (ADR-0055 §13).
func TestBlobsTraces(t *testing.T) {
	tr := testkit.NewTracer()
	s := newSpy(tr)
	store := sysmetrics.Blobs(spyBlobs{testkit.NewMemoryBlobStore(testkit.NewClock(time.Now())), s}, kernel.NopMeter{}, tr, "blob.test")
	ctx, caller := startCaller(t, tr)
	const key = "media/secret-key.png"
	if _, err := store.Put(ctx, key, bytes.NewReader([]byte("x")), blob.PutOptions{ContentType: "image/png"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Get(ctx, "media/missing.png"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("Get = %v", err)
	}
	if _, err := store.Head(ctx, key); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, key); !errors.Is(err, errDown) {
		t.Fatalf("Delete = %v", err)
	}
	err := store.DeleteMany(ctx, []string{key, "media/missing.png"})
	if de, ok := errors.AsType[*blob.DeleteError](err); !ok || len(de.Failed) != 1 || !errors.Is(de.Failed[key], errDown) {
		t.Fatalf("DeleteMany = %v, want the adapter's DeleteError", err)
	}
	checkAdapterSpans(t, tr, s, "blob.test", caller, map[string]string{"Put": "", "Get": "", "Head": "", "Delete": "_OTHER", "DeleteMany": "_OTHER"})
	if got := tr.Named("blob.test delete_many"); len(got) != 1 {
		t.Errorf("spans named %q = %d, want 1", "blob.test delete_many", len(got))
	}
	for _, sp := range tr.Spans() {
		for k, v := range sp.Attrs {
			if strings.Contains(v, "secret") || strings.Contains(v, "missing") {
				t.Errorf("span %s attribute %s = %q holds the key", sp.Name, k, v)
			}
		}
	}
}

// spyJobs is a JobQueue that records the span of its Enqueue and the jobs it gets.
type spyJobs struct {
	s    *spy
	jobs []queue.NewJob
}

func (q *spyJobs) Enqueue(ctx context.Context, jobs ...queue.NewJob) error {
	q.s.saw(ctx, "Enqueue")
	q.jobs = append(q.jobs, jobs...)
	return nil
}

// TestJobsTraces checks that an Enqueue is a span under its caller's, with the queue running
// under it, and that the jobs it enqueues link to the caller's span, not to the Enqueue's: a
// TraceParent that the caller set stays (ADR-0055 §13, §14).
func TestJobsTraces(t *testing.T) {
	tr := testkit.NewTracer()
	s := newSpy(tr)
	inner := &spyJobs{s: s}
	q := sysmetrics.Jobs(inner, kernel.NopMeter{}, tr, "queue.test")
	ctx, caller := startCaller(t, tr)
	const kept = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	if err := q.Enqueue(ctx, queue.NewJob{Type: "a"}, queue.NewJob{Type: "b", TraceParent: kept}); err != nil {
		t.Fatal(err)
	}
	checkAdapterSpans(t, tr, s, "queue.test", caller, map[string]string{"Enqueue": ""})
	if len(inner.jobs) != 2 {
		t.Fatalf("jobs = %+v", inner.jobs)
	}
	if p, ok := kernel.ParseTraceParent(inner.jobs[0].TraceParent); !ok || p.SpanID != caller {
		t.Errorf("TraceParent = %q, want the caller's span %s", inner.jobs[0].TraceParent, caller)
	}
	if inner.jobs[1].TraceParent != kept {
		t.Errorf("TraceParent = %q, want the caller's %q kept", inner.jobs[1].TraceParent, kept)
	}
}

// spySource is a Source that records the span of each call: Claim finds a job or, with idle,
// none; Complete has lost its lease, and Bury fails.
type spySource struct {
	s    *spy
	idle bool
}

func (q *spySource) Claim(ctx context.Context, _ string, _ time.Time, _ time.Duration) (queue.Job, bool, error) {
	q.s.saw(ctx, "Claim")
	if q.idle {
		return queue.Job{}, false, nil
	}
	return queue.Job{ID: "j", Type: "t", Attempt: 1}, true, nil
}

func (q *spySource) Complete(ctx context.Context, _ string, _ queue.Job) error {
	q.s.saw(ctx, "Complete")
	return queue.ErrLeaseLost
}

func (q *spySource) Release(ctx context.Context, _ string, _ queue.Job, _ int, _ time.Time, _ string) error {
	q.s.saw(ctx, "Release")
	return nil
}

func (q *spySource) ReleaseUnordered(ctx context.Context, _ string, _ queue.Job, _ int, _ time.Time, _ string) error {
	q.s.saw(ctx, "ReleaseUnordered")
	return nil
}

func (q *spySource) Bury(ctx context.Context, _ string, _ queue.Job, _ string, _ time.Time) error {
	q.s.saw(ctx, "Bury")
	return errDown
}

func (q *spySource) ClaimJob(ctx context.Context, _, _ string, _ time.Time, _ time.Duration) (queue.ClaimResult, error) {
	q.s.saw(ctx, "ClaimJob")
	return queue.ClaimResult{Outcome: queue.ClaimUnavailable}, nil
}

// TestSourceTraces checks that every operation of a queue's source is a span under its caller's,
// with the source running under it; a lost lease is no failure, an error is (ADR-0055 §13).
func TestSourceTraces(t *testing.T) {
	tr := testkit.NewTracer()
	s := newSpy(tr)
	src := sysmetrics.Source(&spySource{s: s}, kernel.NopMeter{}, tr, "queue.test")
	ctx, caller := startCaller(t, tr)
	now := time.Now()
	j, ok, err := src.Claim(ctx, "w", now, time.Minute)
	if !ok || err != nil {
		t.Fatalf("Claim = %v, %v", ok, err)
	}
	if err := src.Complete(ctx, "w", j); !errors.Is(err, queue.ErrLeaseLost) {
		t.Fatalf("Complete = %v", err)
	}
	if err := src.Release(ctx, "w", j, 1, now, ""); err != nil {
		t.Fatal(err)
	}
	if err := src.ReleaseUnordered(ctx, "w", j, 1, now, ""); err != nil {
		t.Fatal(err)
	}
	if err := src.Bury(ctx, "w", j, "", now); !errors.Is(err, errDown) {
		t.Fatalf("Bury = %v", err)
	}
	if _, err := src.ClaimJob(ctx, "j", "w", now, time.Minute); err != nil {
		t.Fatal(err)
	}
	checkAdapterSpans(t, tr, s, "queue.test", caller, map[string]string{
		"Claim": "", "Complete": "", "Release": "", "ReleaseUnordered": "", "Bury": "_OTHER", "ClaimJob": "",
	})
}

// TestAnIdleClaimIsTracedNotMeasured checks that a claim that finds no job is a span, which
// gives its queries a parent, but no measurement of the operation.
func TestAnIdleClaimIsTracedNotMeasured(t *testing.T) {
	tr := testkit.NewTracer()
	m := testkit.NewMeter()
	s := newSpy(tr)
	src := sysmetrics.Source(&spySource{s: s, idle: true}, m, tr, "queue.test")
	ctx, caller := startCaller(t, tr)
	if _, ok, err := src.Claim(ctx, "w", time.Now(), time.Minute); ok || err != nil {
		t.Fatalf("Claim = %v, %v", ok, err)
	}
	checkAdapterSpans(t, tr, s, "queue.test", caller, map[string]string{"Claim": ""})
	if got := m.Measurements(sysmetrics.AdapterOperationDuration.Name, nil); len(got) != 0 {
		t.Errorf("an idle claim is measured: %v", got)
	}
	checkMeter(t, m)
}

// spyBus is a stream.Bus that records the span of each call and fails Send.
type spyBus struct {
	stream.Bus
	s *spy
}

func (b spyBus) Send(ctx context.Context, _ []byte) error {
	b.s.saw(ctx, "Send")
	return errDown
}

func (b spyBus) Listen(ctx context.Context, receive func([]byte)) (stream.Listener, error) {
	b.s.saw(ctx, "Listen")
	return b.Bus.Listen(ctx, receive)
}

// TestBusTraces checks that a send and a listen of the stream bus are spans under their caller's,
// with the bus running under them; an error is a failure (ADR-0055 §13).
func TestBusTraces(t *testing.T) {
	tr := testkit.NewTracer()
	s := newSpy(tr)
	b := sysmetrics.Bus(spyBus{stream.NewMemoryBroker().Bus(), s}, kernel.NopMeter{}, tr, "stream.test", nil)
	ctx, caller := startCaller(t, tr)
	l, err := b.Listen(ctx, func([]byte) {})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Send(ctx, []byte("x")); !errors.Is(err, errDown) {
		t.Fatalf("Send = %v", err)
	}
	if err := l.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkAdapterSpans(t, tr, s, "stream.test", caller, map[string]string{"Listen": "", "Send": "_OTHER"})
}

// TestDecoratorsWrapForATracerAlone checks that each decorator returns the adapter itself only
// when the Meter measures nothing and the Tracer records nothing.
func TestDecoratorsWrapForATracerAlone(t *testing.T) {
	clock := testkit.NewClock(time.Now())
	kv := memory.New(clock)
	blobs := testkit.NewMemoryBlobStore(clock)
	q := inline.New(inline.Options{Clock: clock, IDs: testkit.NewIDGenerator(clock)})
	bus := stream.NewMemoryBroker().Bus()
	nop, tr := kernel.NopMeter{}, testkit.NewTracer()
	for _, tc := range []struct {
		name         string
		same, traced bool
	}{
		{"KV", sysmetrics.KV(kv, nop, kernel.NopTracer{}, "kv.test") == kernel.KeyValueStore(kv), sysmetrics.KV(kv, nop, tr, "kv.test") == kernel.KeyValueStore(kv)},
		{"Blobs", sysmetrics.Blobs(blobs, nop, kernel.NopTracer{}, "blob.test") == blob.Store(blobs), sysmetrics.Blobs(blobs, nop, tr, "blob.test") == blob.Store(blobs)},
		{"Jobs", sysmetrics.Jobs(q, nop, kernel.NopTracer{}, "queue.test") == queue.JobQueue(q), sysmetrics.Jobs(q, nop, tr, "queue.test") == queue.JobQueue(q)},
		{"Source", sysmetrics.Source(q, nop, kernel.NopTracer{}, "queue.test") == queue.Source(q), sysmetrics.Source(q, nop, tr, "queue.test") == queue.Source(q)},
		{"Bus", sysmetrics.Bus(bus, nop, kernel.NopTracer{}, "stream.test", nil) == bus, sysmetrics.Bus(bus, nop, tr, "stream.test", nil) == bus},
	} {
		if !tc.same {
			t.Errorf("%s wraps the adapter with NopMeter and NopTracer", tc.name)
		}
		if tc.traced {
			t.Errorf("%s returns the adapter itself with a Tracer that records", tc.name)
		}
	}
}

// The decorators keep the contracts of their ports with a Tracer that records, whose spans carry
// the declared attributes alone, each ended once.

func recordingTracer(t *testing.T) *testkit.Tracer {
	t.Helper()
	tr := testkit.NewTracer()
	t.Cleanup(func() {
		if err := tr.Err(); err != nil {
			t.Error(err)
		}
	})
	return tr
}

func TestKVContractTraced(t *testing.T) {
	kerneltest.KeyValueStoreContract(t, func(t *testing.T, clock *testkit.Clock) kernel.KeyValueStore {
		return sysmetrics.KV(memory.New(clock), kernel.NopMeter{}, recordingTracer(t), "kv.memory")
	})
}

func TestBlobsContractTraced(t *testing.T) {
	blobtest.BlobStoreContract(t, func(t *testing.T) blob.Store {
		store := testkit.NewMemoryBlobStore(testkit.NewClock(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)))
		return sysmetrics.Blobs(store, kernel.NopMeter{}, recordingTracer(t), "blob.memory")
	})
}

func TestJobsAndSourceContractTraced(t *testing.T) {
	queuetest.QueueContract(t, func(t *testing.T, clock *testkit.Clock) queuetest.QueueHarness {
		q := inline.New(inline.Options{Clock: clock, IDs: testkit.NewIDGenerator(clock)})
		tr := recordingTracer(t)
		return queuetest.QueueHarness{
			Queue:    sysmetrics.Jobs(q, kernel.NopMeter{}, tr, "queue.inline"),
			Source:   sysmetrics.Source(q, kernel.NopMeter{}, tr, "queue.inline"),
			DeadJobs: q,
		}
	})
}

func TestBusContractTraced(t *testing.T) {
	streamtest.StreamBusContract(t, func(t *testing.T) streamtest.StreamBus {
		broker := stream.NewMemoryBroker()
		tr := recordingTracer(t)
		return streamtest.StreamBus{
			NewBus: func(*testing.T) stream.Bus {
				return sysmetrics.Bus(broker.Bus(), kernel.NopMeter{}, tr, "stream.memory", nil)
			},
			Unreachable: func(*testing.T) stream.Bus {
				unreachable := stream.NewMemoryBroker()
				unreachable.SetUnreachable(true)
				return sysmetrics.Bus(unreachable.Bus(), kernel.NopMeter{}, tr, "stream.memory", nil)
			},
			Break:     func(*testing.T) { broker.Break() },
			Resources: func(*testing.T) int { return broker.Listeners() },
		}
	})
}
