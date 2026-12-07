// SPDX-License-Identifier: AGPL-3.0-only

package queuetest

import (
	"maps"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/pkg/testkit"
)

// QueueBacklogContract verifies a queue adapter whose harness Queue is a queue.BacklogReader:
// Backlog counts the due jobs that no worker holds by type, with the earliest due time, and the
// dead jobs, and counts a held job as ready again once its lease expires; a due job that its
// ordering key holds back is blocked, not ready, and leaves the earliest due time alone.
func QueueBacklogContract(t *testing.T, newHarness QueueFactory) {
	t.Helper()
	clock := testkit.NewClock(contractStart)
	h := newHarness(t, clock)
	reader, ok := h.Queue.(queue.BacklogReader)
	if !ok {
		t.Fatalf("%T is not a queue.BacklogReader", h.Queue)
	}
	ctx := t.Context()

	b, err := reader.Backlog(ctx, clock.Now())
	if err != nil {
		t.Fatalf("Backlog: %v", err)
	}
	if len(b.Ready) != 0 || !b.OldestReadyAt.IsZero() || b.Dead != 0 {
		t.Fatalf("empty queue: Backlog = %+v", b)
	}

	if err := h.Queue.Enqueue(ctx,
		queue.NewJob{Type: "test.a"}, queue.NewJob{Type: "test.a"}, queue.NewJob{Type: "test.b"},
		queue.NewJob{Type: "test.c", RunAt: contractStart.Add(time.Hour)},
	); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	clock.Advance(10 * time.Second)

	// One job dies, and a worker holds another.
	dead, ok, err := h.Source.Claim(ctx, "w1", clock.Now(), time.Minute)
	if err != nil || !ok {
		t.Fatalf("Claim = %v, %v", ok, err)
	}
	if err := h.Source.Bury(ctx, "w1", dead, "boom", clock.Now()); err != nil {
		t.Fatalf("Bury: %v", err)
	}
	held, ok, err := h.Source.Claim(ctx, "w2", clock.Now(), time.Minute)
	if err != nil || !ok {
		t.Fatalf("Claim = %v, %v", ok, err)
	}

	want := map[string]int64{"test.a": 2, "test.b": 1}
	want[dead.Type]--
	want[held.Type]--
	maps.DeleteFunc(want, func(_ string, n int64) bool { return n == 0 })
	b, err = reader.Backlog(ctx, clock.Now())
	if err != nil {
		t.Fatalf("Backlog: %v", err)
	}
	if !maps.Equal(b.Ready, want) || !b.OldestReadyAt.Equal(contractStart) || b.Dead != 1 {
		t.Fatalf("Backlog = %+v, want Ready %v, OldestReadyAt %v, Dead 1", b, want, contractStart)
	}
	if len(b.OldestReadyByType) != len(want) {
		t.Fatalf("OldestReadyByType = %v, want the types of %v", b.OldestReadyByType, want)
	}
	for jobType := range want {
		if !b.OldestReadyByType[jobType].Equal(contractStart) {
			t.Errorf("OldestReadyByType[%s] = %v, want %v", jobType, b.OldestReadyByType[jobType], contractStart)
		}
	}

	// Once the lease expires, the held job is ready again.
	clock.Advance(2 * time.Minute)
	want[held.Type]++
	b, err = reader.Backlog(ctx, clock.Now())
	if err != nil {
		t.Fatalf("Backlog: %v", err)
	}
	if !maps.Equal(b.Ready, want) {
		t.Fatalf("after the lease: Ready = %v, want %v", b.Ready, want)
	}
	if len(b.Blocked) != 0 {
		t.Fatalf("Blocked = %v, want none without ordering keys", b.Blocked)
	}

	// A job of a key that a worker runs, and the jobs behind it, block their key: only the first
	// job of each key counts as ready, with its due time.
	backlogBlocksBehindTheKey(t, newHarness)
}

func backlogBlocksBehindTheKey(t *testing.T, newHarness QueueFactory) {
	clock := testkit.NewClock(contractStart)
	h := newHarness(t, clock)
	reader := h.Queue.(queue.BacklogReader)
	ctx := t.Context()
	first := queue.NewJob{Type: "test.first", OrderingKey: "k"}
	first.RunAt = contractStart
	if err := h.Queue.Enqueue(ctx, first); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	clock.Advance(time.Minute)
	if err := h.Queue.Enqueue(ctx,
		queue.NewJob{Type: "test.later", OrderingKey: "k"}, queue.NewJob{Type: "test.later", OrderingKey: "k"},
		queue.NewJob{Type: "test.later", OrderingKey: "other"},
	); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	clock.Advance(time.Hour)
	backlog := func() queue.Backlog {
		t.Helper()
		b, err := reader.Backlog(ctx, clock.Now())
		if err != nil {
			t.Fatalf("Backlog: %v", err)
		}
		return b
	}
	b := backlog()
	if want := map[string]int64{"test.first": 1, "test.later": 1}; !maps.Equal(b.Ready, want) {
		t.Fatalf("Ready = %v, want %v", b.Ready, want)
	}
	if want := map[string]int64{"test.later": 2}; !maps.Equal(b.Blocked, want) {
		t.Fatalf("Blocked = %v, want %v", b.Blocked, want)
	}
	if !b.OldestReadyAt.Equal(contractStart) || !b.OldestReadyByType["test.later"].Equal(contractStart.Add(time.Minute)) {
		t.Fatalf("Backlog = %+v, want the oldest ready job at %v", b, contractStart)
	}

	// The first job runs and backs off: the jobs behind it are blocked, and none of key k is
	// ready, so the oldest ready job is the one of the other key.
	j, ok, err := h.Source.Claim(ctx, "w1", clock.Now(), time.Minute)
	if err != nil || !ok || j.Type != "test.first" {
		t.Fatalf("Claim = %+v, %v, %v, want the first job", j, ok, err)
	}
	b = backlog()
	if want := map[string]int64{"test.later": 1}; !maps.Equal(b.Ready, want) {
		t.Fatalf("while the first job runs: Ready = %v, want %v", b.Ready, want)
	}
	if want := map[string]int64{"test.later": 2}; !maps.Equal(b.Blocked, want) {
		t.Fatalf("while the first job runs: Blocked = %v, want %v", b.Blocked, want)
	}
	if err := h.Source.Release(ctx, "w1", j, j.Attempt, clock.Now().Add(time.Hour), "a third server does not answer"); err != nil {
		t.Fatalf("Release: %v", err)
	}
	clock.Advance(30 * time.Minute)
	b = backlog()
	if want := map[string]int64{"test.later": 1}; !maps.Equal(b.Ready, want) || !b.OldestReadyAt.Equal(contractStart.Add(time.Minute)) {
		t.Fatalf("behind a retrying job: Backlog = %+v, want Ready %v from %v", b, want, contractStart.Add(time.Minute))
	}
	if want := map[string]int64{"test.later": 2}; !maps.Equal(b.Blocked, want) {
		t.Fatalf("behind a retrying job: Blocked = %v, want %v", b.Blocked, want)
	}
}
