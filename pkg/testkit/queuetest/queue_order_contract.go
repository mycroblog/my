// SPDX-License-Identifier: AGPL-3.0-only

package queuetest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/queue"
)

// queueLeavesTheKeyOnAnUnorderedRetry checks queue.Result.Unordered: the retried job no longer
// holds back the later jobs of its key, and it still backs off and becomes a dead job after the
// policy's attempts.
func queueLeavesTheKeyOnAnUnorderedRetry(t *testing.T, newHarness QueueFactory) {
	f := newQueueFixture(t, newHarness)
	var runs []queue.Job
	f.reg.Register("testkit.third_party", func(ctx context.Context, j queue.Job) queue.Result {
		if got := queue.RunningJobID(ctx); got != j.ID {
			t.Errorf("RunningJobID = %q, want %q", got, j.ID)
		}
		runs = append(runs, j)
		return queue.Retry(0, errors.New("a third server does not answer")).Unordered()
	})
	f.enqueue(queue.NewJob{Type: "testkit.third_party", OrderingKey: "k"}, keyedProbe("k2", "k"), keyedProbe("k3", "k"))

	// The first run leaves the key: the later jobs of the key run at once, in order.
	f.drain()
	got := []string{}
	for _, j := range f.rec.snapshot() {
		got = append(got, payloadOf(t, j))
	}
	if !slices.Equal(got, []string{"k2", "k3"}) {
		t.Fatalf("ran %v after the unordered retry, want [k2 k3]", got)
	}
	if len(runs) != 1 || runs[0].OrderingKey != "k" {
		t.Fatalf("runs = %+v, want one run with the key", runs)
	}

	// The retries keep the attempt count and the backoff, without the key.
	for attempt := 2; attempt <= contractPolicy.MaxAttempts; attempt++ {
		backoff := contractPolicy.Backoff(attempt-1, FixedRandom(0.5))
		f.clock.Advance(backoff - time.Millisecond)
		f.drain()
		if len(runs) != attempt-1 {
			t.Fatalf("run %d came before its backoff of %v", attempt, backoff)
		}
		f.clock.Advance(time.Millisecond)
		f.drain()
		if len(runs) != attempt || runs[attempt-1].Attempt != attempt || runs[attempt-1].OrderingKey != "" {
			t.Fatalf("run %d = %+v, want attempt %d without a key", attempt, runs[len(runs)-1], attempt)
		}
	}
	if d := f.dead(); len(d) != 1 || d[0].Attempt != contractPolicy.MaxAttempts || d[0].OrderingKey != "" {
		t.Fatalf("dead jobs = %+v, want the job after %d attempts, without its key", d, contractPolicy.MaxAttempts)
	}

	// On a job without a key, and on a Done, Unordered changes nothing.
	if queue.Done().Unordered().IsUnordered() || !queue.Retry(0, nil).Unordered().IsUnordered() {
		t.Fatal("Unordered applies to a Retry only")
	}
	f.enqueue(queue.NewJob{Type: "testkit.third_party"})
	f.drain()
	if n := len(runs); n != contractPolicy.MaxAttempts+1 || runs[n-1].OrderingKey != "" {
		t.Fatalf("runs = %d, want the job without a key run once", n)
	}
}

// queueCancelsPendingJobs checks queue.JobCanceler: a canceled job no longer holds back its key,
// a running job is refused, and an unknown one is not found.
func queueCancelsPendingJobs(t *testing.T, newHarness QueueFactory) {
	f := newQueueFixture(t, newHarness)
	c := f.h.Canceler
	if c == nil {
		t.Skip("the adapter cancels no jobs")
	}
	ctx := t.Context()
	f.reg.Register("testkit.flaky", func(context.Context, queue.Job) queue.Result {
		return queue.Retry(0, errors.New("remote is down"))
	})
	f.enqueue(queue.NewJob{Type: "testkit.flaky", OrderingKey: "k"}, keyedProbe("k2", "k"))
	f.drain()
	f.wantRuns(0) // k2 waits behind the retrying job

	jobs := f.inspect(queue.JobStateRetrying)
	if len(jobs) != 1 {
		t.Fatalf("retrying jobs = %+v, want the flaky job", jobs)
	}
	if err := c.CancelJob(ctx, f.clock.Now(), jobs[0].ID); err != nil {
		t.Fatalf("CancelJob: %v", err)
	}
	f.drain()
	if runs := f.wantRuns(1); payloadOf(t, runs[0]) != "k2" {
		t.Fatalf("ran %s after the cancel, want k2", runs[0].Payload)
	}
	if err := c.CancelJob(ctx, f.clock.Now(), jobs[0].ID); !errors.Is(err, queue.ErrJobNotFound) {
		t.Fatalf("CancelJob of a canceled job = %v, want ErrJobNotFound", err)
	}
	if err := c.CancelJob(ctx, f.clock.Now(), unknownJobID); !errors.Is(err, queue.ErrJobNotFound) {
		t.Fatalf("CancelJob of an unknown ID = %v, want ErrJobNotFound", err)
	}
	if d := f.dead(); len(d) != 0 {
		t.Fatalf("dead jobs = %+v, want none: a canceled job is gone", d)
	}

	// A job that a worker runs is refused until its lease ends.
	f.enqueue(keyedProbe("leased", "l"))
	j := f.wantClaim("w1", "leased")
	if err := c.CancelJob(ctx, f.clock.Now(), j.ID); !errors.Is(err, queue.ErrJobRunning) {
		t.Fatalf("CancelJob of a running job = %v, want ErrJobRunning", err)
	}
	f.clock.Advance(contractLease)
	if err := c.CancelJob(ctx, f.clock.Now(), j.ID); err != nil {
		t.Fatalf("CancelJob after the lease: %v", err)
	}
	if err := f.h.Source.Complete(ctx, "w1", j); !errors.Is(err, queue.ErrLeaseLost) {
		t.Fatalf("Complete of a canceled job = %v, want ErrLeaseLost", err)
	}
}

// queueSummarizesOnlyReadyJobs checks that JobSummary.OldestReadyAt leaves out the jobs that their
// ordering key holds back.
func queueSummarizesOnlyReadyJobs(t *testing.T, newHarness QueueFactory) {
	f := newQueueFixture(t, newHarness)
	if f.h.Inspector == nil {
		t.Skip("the adapter lists no jobs")
	}
	f.reg.Register("testkit.flaky", func(context.Context, queue.Job) queue.Result {
		return queue.Retry(time.Hour, errors.New("remote is down"))
	})
	f.enqueue(queue.NewJob{Type: "testkit.flaky", OrderingKey: "k"}, keyedProbe("k2", "k"))
	f.drain()
	f.clock.Advance(30 * time.Minute)
	s, err := f.h.Inspector.SummarizeJobs(t.Context(), f.clock.Now())
	if err != nil {
		t.Fatalf("SummarizeJobs: %v", err)
	}
	if !s.OldestReadyAt.IsZero() || len(s.OldestReadyByType) != 0 {
		t.Fatalf("summary = %+v, want no ready job: k2 waits behind its key", s)
	}
}

// inspect lists the jobs in state.
func (f *queueFixture) inspect(state queue.JobState) []queue.PendingJob {
	f.t.Helper()
	if f.h.Inspector == nil {
		f.t.Fatal("the harness has no Inspector")
	}
	jobs, err := f.h.Inspector.ListJobs(f.t.Context(), f.clock.Now(), queue.JobFilter{State: state}, queue.JobPosition{}, 100)
	if err != nil {
		f.t.Fatalf("ListJobs: %v", err)
	}
	return jobs
}
