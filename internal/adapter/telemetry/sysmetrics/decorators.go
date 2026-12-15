// SPDX-License-Identifier: AGPL-3.0-only

package sysmetrics

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/mycroblog/my/internal/app/blob"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/stream"
)

// KV measures and traces the operations of the key-value store s, whose adapter is named
// adapter (such as kv.valkey). A Get of a missing key is a success.
func KV(s kernel.KeyValueStore, m kernel.Meter, t kernel.Tracer, adapter string) kernel.KeyValueStore {
	if !decorates(m, t) {
		return s
	}
	return &kv{next: s, ops: newOperations(m, t, adapter)}
}

type kv struct {
	next kernel.KeyValueStore
	ops  operations
}

func keyNotFound(err error) bool { return errors.Is(err, kernel.ErrKeyNotFound) }

func (s *kv) Get(ctx context.Context, namespace, key string) ([]byte, error) {
	octx, op := s.ops.begin(ctx, "get")
	v, err := s.next.Get(octx, namespace, key)
	s.ops.done(ctx, op, err, keyNotFound)
	return v, err
}

// GetMany implements kernel.KeyValueBatch, through the batch read of the store when it has one.
func (s *kv) GetMany(ctx context.Context, namespace string, keys []string) (map[string][]byte, error) {
	octx, op := s.ops.begin(ctx, "get_many")
	var out map[string][]byte
	var err error
	if b, ok := s.next.(kernel.KeyValueBatch); ok {
		out, err = b.GetMany(octx, namespace, keys)
	} else {
		out = make(map[string][]byte, len(keys))
		for _, key := range keys {
			v, gerr := s.next.Get(octx, namespace, key)
			switch {
			case keyNotFound(gerr):
			case gerr != nil:
				err = gerr
			default:
				out[key] = v
			}
			if err != nil {
				break
			}
		}
	}
	s.ops.done(ctx, op, err, nil)
	return out, err
}

func (s *kv) Set(ctx context.Context, namespace, key string, value []byte, ttl time.Duration) error {
	octx, op := s.ops.begin(ctx, "set")
	err := s.next.Set(octx, namespace, key, value, ttl)
	s.ops.done(ctx, op, err, nil)
	return err
}

func (s *kv) Delete(ctx context.Context, namespace, key string) error {
	octx, op := s.ops.begin(ctx, "delete")
	err := s.next.Delete(octx, namespace, key)
	s.ops.done(ctx, op, err, nil)
	return err
}

func (s *kv) IncrBy(ctx context.Context, namespace, key string, n int64, ttl time.Duration) (int64, error) {
	octx, op := s.ops.begin(ctx, "incr_by")
	v, err := s.next.IncrBy(octx, namespace, key, n, ttl)
	s.ops.done(ctx, op, err, nil)
	return v, err
}

func (s *kv) CompareAndSwap(ctx context.Context, namespace, key string, old, value []byte, ttl time.Duration) (bool, error) {
	octx, op := s.ops.begin(ctx, "compare_and_swap")
	ok, err := s.next.CompareAndSwap(octx, namespace, key, old, value, ttl)
	s.ops.done(ctx, op, err, nil)
	return ok, err
}

func (s *kv) DeleteExpired(ctx context.Context, limit int) (int64, error) {
	octx, op := s.ops.begin(ctx, "delete_expired")
	v, err := s.next.DeleteExpired(octx, limit)
	s.ops.done(ctx, op, err, nil)
	return v, err
}

// Blobs measures and traces the operations of the blob store s, whose adapter is named adapter
// (such as blob.fs). A Get or Head of a missing blob is a success; a Get measures the time until the
// blob can be read, not the read. A Put that succeeds and a Get that finds the blob also
// record its size in AdapterOperationSize; a UnitLineMeter does not.
func Blobs(s blob.Store, m kernel.Meter, t kernel.Tracer, adapter string) blob.Store {
	if !decorates(m, t) {
		return s
	}
	b := &blobs{next: s, ops: newOperations(m, t, adapter)}
	if b.ops.h != nil && !b.ops.perUnit {
		b.size = m.Histogram(AdapterOperationSize)
	}
	return b
}

type blobs struct {
	next blob.Store
	ops  operations
	size kernel.Histogram // nil on a UnitLineMeter and without a Meter
}

func blobNotFound(err error) bool { return errors.Is(err, blob.ErrNotFound) }

// sized records the size of the blob that the operation op wrote or opened.
func (s *blobs) sized(ctx context.Context, op string, info blob.Info) {
	if s.size == nil {
		return
	}
	s.size.Record(context.WithoutCancel(ctx), float64(info.Size),
		kernel.NewLabels(LabelAdapter, s.ops.adapter, LabelOperation, op, LabelOutcome, OutcomeSuccess))
}

func (s *blobs) Put(ctx context.Context, key string, r io.Reader, opts blob.PutOptions) (blob.Info, error) {
	octx, op := s.ops.begin(ctx, "put")
	info, err := s.next.Put(octx, key, r, opts)
	s.ops.done(ctx, op, err, nil)
	if err == nil {
		s.sized(ctx, "put", info)
	}
	return info, err
}

func (s *blobs) Get(ctx context.Context, key string) (io.ReadCloser, blob.Info, error) {
	octx, op := s.ops.begin(ctx, "get")
	rc, info, err := s.next.Get(octx, key)
	s.ops.done(ctx, op, err, blobNotFound)
	if err == nil {
		s.sized(ctx, "get", info)
	}
	return rc, info, err
}

func (s *blobs) Head(ctx context.Context, key string) (blob.Info, error) {
	octx, op := s.ops.begin(ctx, "head")
	info, err := s.next.Head(octx, key)
	s.ops.done(ctx, op, err, blobNotFound)
	return info, err
}

func (s *blobs) Delete(ctx context.Context, key string) error {
	octx, op := s.ops.begin(ctx, "delete")
	err := s.next.Delete(octx, key)
	s.ops.done(ctx, op, err, nil)
	return err
}

// DeleteMany is one operation, delete_many, whatever the number of its keys; it fails when a key does.
func (s *blobs) DeleteMany(ctx context.Context, keys []string) error {
	octx, op := s.ops.begin(ctx, "delete_many")
	err := s.next.DeleteMany(octx, keys)
	s.ops.done(ctx, op, err, nil)
	return err
}

func (s *blobs) PublicURL(key string) string { return s.next.PublicURL(key) }

// Jobs measures and traces the enqueues of the job queue q, whose adapter is named adapter
// (such as queue.db).
func Jobs(q queue.JobQueue, m kernel.Meter, t kernel.Tracer, adapter string) queue.JobQueue {
	if !decorates(m, t) {
		return q
	}
	return &jobs{next: q, ops: newOperations(m, t, adapter)}
}

type jobs struct {
	next queue.JobQueue
	ops  operations
}

func (q *jobs) Enqueue(ctx context.Context, js ...queue.NewJob) error {
	js = q.traced(ctx, js)
	octx, op := q.ops.begin(ctx, "enqueue")
	err := q.next.Enqueue(octx, js...)
	q.ops.done(ctx, op, err, nil)
	return err
}

// traced returns js with the TraceParent of those that have none set to the span of ctx, so that
// a job links to the span that enqueued it rather than to the span of the enqueue (ADR-0055 §14).
// It copies js before it changes them.
func (q *jobs) traced(ctx context.Context, js []queue.NewJob) []queue.NewJob {
	if q.ops.tracer == nil {
		return js
	}
	tp := q.ops.tracer.Inject(ctx)
	if tp == "" {
		return js
	}
	out := slices.Clone(js)
	for i := range out {
		if out[i].TraceParent == "" {
			out[i].TraceParent = tp
		}
	}
	return out
}

// Source measures and traces the operations of the pull queue s, whose adapter is named adapter
// (such as queue.db). A lease lost to another worker is a success: the queue answered. A claim
// that finds no due job is traced but not measured, so that an idle worker's polls record no
// metric (an exporter that writes each measurement, emf, would write a line per poll).
func Source(s queue.Source, m kernel.Meter, t kernel.Tracer, adapter string) queue.Source {
	if !decorates(m, t) {
		return s
	}
	return &source{next: s, ops: newOperations(m, t, adapter)}
}

type source struct {
	next queue.Source
	ops  operations
}

func leaseLost(err error) bool { return errors.Is(err, queue.ErrLeaseLost) }

func (s *source) Claim(ctx context.Context, worker string, now time.Time, lease time.Duration) (queue.Job, bool, error) {
	octx, op := s.ops.begin(ctx, "claim")
	j, ok, err := s.next.Claim(octx, worker, now, lease)
	if ok || err != nil {
		s.ops.done(ctx, op, err, nil)
	} else {
		op.end(false, nil)
	}
	return j, ok, err
}

// ClaimJob is measured as the operation claim, whatever its outcome: it answers a signal, not a
// poll.
func (s *source) ClaimJob(ctx context.Context, id, worker string, now time.Time, lease time.Duration) (queue.ClaimResult, error) {
	octx, op := s.ops.begin(ctx, "claim")
	r, err := s.next.ClaimJob(octx, id, worker, now, lease)
	s.ops.done(ctx, op, err, nil)
	return r, err
}

func (s *source) Complete(ctx context.Context, worker string, j queue.Job) error {
	octx, op := s.ops.begin(ctx, "complete")
	err := s.next.Complete(octx, worker, j)
	s.ops.done(ctx, op, err, leaseLost)
	return err
}

func (s *source) Release(ctx context.Context, worker string, j queue.Job, attempt int, runAt time.Time, lastErr string) error {
	octx, op := s.ops.begin(ctx, "release")
	err := s.next.Release(octx, worker, j, attempt, runAt, lastErr)
	s.ops.done(ctx, op, err, leaseLost)
	return err
}

func (s *source) ReleaseUnordered(ctx context.Context, worker string, j queue.Job, attempt int, runAt time.Time, lastErr string) error {
	octx, op := s.ops.begin(ctx, "release")
	err := s.next.ReleaseUnordered(octx, worker, j, attempt, runAt, lastErr)
	s.ops.done(ctx, op, err, leaseLost)
	return err
}

func (s *source) Bury(ctx context.Context, worker string, j queue.Job, lastErr string, failedAt time.Time) error {
	octx, op := s.ops.begin(ctx, "bury")
	err := s.next.Bury(octx, worker, j, lastErr, failedAt)
	s.ops.done(ctx, op, err, leaseLost)
	return err
}

// Bus measures and traces the sends and listens of the stream bus b, whose adapter is named adapter (such
// as stream.postgres), and counts its listener as a long-lived connection: open from Listen
// until it breaks or closes, and a reconnect when Listen follows an earlier listener.
// Sweeping is not measured; take the Sweeper from b before wrapping it. reporter receives a
// panic of the goroutine that waits for the listener's end (kernel.Go).
func Bus(b stream.Bus, m kernel.Meter, t kernel.Tracer, adapter string, reporter kernel.ErrorReporter) stream.Bus {
	if !decorates(m, t) {
		return b
	}
	return &bus{
		next: b, ops: newOperations(m, t, adapter),
		conns: m.UpDownCounter(AdapterConnections), reconnects: m.Counter(AdapterReconnects),
		labels: kernel.NewLabels(LabelAdapter, adapter), reporter: reporter,
	}
}

type bus struct {
	next       stream.Bus
	ops        operations
	conns      kernel.UpDownCounter
	reconnects kernel.Counter
	labels     kernel.Labels
	reporter   kernel.ErrorReporter

	mu       sync.Mutex
	listened bool
}

func (b *bus) Send(ctx context.Context, payload []byte) error {
	octx, op := b.ops.begin(ctx, "send")
	err := b.next.Send(octx, payload)
	b.ops.done(ctx, op, err, nil)
	return err
}

func (b *bus) Listen(ctx context.Context, receive func(payload []byte)) (stream.Listener, error) {
	octx, op := b.ops.begin(ctx, "listen")
	l, err := b.next.Listen(octx, receive)
	b.ops.done(ctx, op, err, nil)
	if err != nil || b.ops.h == nil {
		return l, err
	}
	b.mu.Lock()
	again := b.listened
	b.listened = true
	b.mu.Unlock()
	ctx = context.WithoutCancel(ctx)
	if again {
		b.reconnects.Add(ctx, 1, b.labels)
	}
	b.conns.Add(ctx, 1, b.labels)
	tl := &listener{Listener: l, closed: make(chan struct{})}
	kernel.Go(ctx, "stream.metrics.listener", b.reporter, func(ctx context.Context) {
		select {
		case <-l.Broken():
		case <-tl.closed:
		}
		b.conns.Add(ctx, -1, b.labels)
	})
	return tl, nil
}

// listener ends the count of its connection when it closes.
type listener struct {
	stream.Listener
	once   sync.Once
	closed chan struct{}
}

func (l *listener) Close(ctx context.Context) error {
	l.once.Do(func() { close(l.closed) })
	return l.Listener.Close(ctx)
}
