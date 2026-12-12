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

// fullBatches is the dead jobs of an adapter whose deletes report a full batch and delete nothing,
// so that a clear reaches its limit without that many jobs.
type fullBatches struct{ queue.DeadJobs }

func (fullBatches) DeleteDeadJobsBefore(_ context.Context, _ string, _ time.Time, limit int) (int64, error) {
	return int64(limit), nil
}

// queueClearsDeadJobs checks the deletes of the admin API (ADR-0004 §8): a clear removes the dead
// jobs of the type it names, or of every type, that failed before its time, and neither a clear
// nor the delete of one job touches a job that is queued, running or waiting to be retried.
func queueClearsDeadJobs(t *testing.T, newHarness QueueFactory) {
	f := newQueueFixture(t, newHarness)
	ctx := t.Context()
	other := func(payload string) queue.NewJob {
		return queue.NewJob{Type: contractOtherType, Payload: []byte(payload)}
	}
	bury := func(j queue.Job) {
		t.Helper()
		if err := f.h.Source.Bury(ctx, "w1", j, "bug", f.clock.Now()); err != nil {
			t.Fatalf("Bury(%s): %v", j.Payload, err)
		}
	}
	wantDead := func(want ...string) {
		t.Helper()
		var got []string
		for _, d := range f.dead() {
			got = append(got, payloadOf(t, queue.Job{Payload: d.Payload}))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("dead jobs = %v, want %v", got, want)
		}
	}

	f.enqueue(probe(`{"N":"a"}`), other(`{"N":"b"}`), other(`{"N":"late"}`),
		other(`{"N":"retrying"}`), other(`{"N":"running"}`), other(`{"N":"queued"}`))
	a, b, late := f.wantClaim("w1", "a"), f.wantClaim("w1", "b"), f.wantClaim("w1", "late")
	retrying, running := f.wantClaim("w1", "retrying"), f.wantClaim("w1", "running")
	bury(a)
	f.clock.Advance(time.Second)
	bury(b)
	if err := f.h.Source.Release(ctx, "w1", retrying, retrying.Attempt, f.clock.Now().Add(time.Minute), "boom"); err != nil {
		t.Fatalf("Release: %v", err)
	}
	f.clock.Advance(time.Second)
	cutoff := f.clock.Now()
	bury(late) // fails at the cutoff, so not before it
	wantDead("a", "b", "late")
	// A clear that reaches its limit says whether jobs that failed before its time are left.
	wantMoreAtLimit := func(want bool) {
		t.Helper()
		n, more, err := queue.ClearDeadJobs(ctx, fullBatches{f.h.DeadJobs}, "", cutoff)
		if err != nil || n != queue.DeadJobClearLimit || more != want {
			t.Errorf("ClearDeadJobs at its limit = %d, %v, %v; want %d, %v", n, more, err, queue.DeadJobClearLimit, want)
		}
	}
	wantMoreAtLimit(true)

	for _, j := range []queue.Job{retrying, running} {
		if err := f.h.DeadJobs.DeleteDeadJob(ctx, j.ID); !errors.Is(err, queue.ErrDeadJobNotFound) {
			t.Errorf("DeleteDeadJob(%s) = %v, want ErrDeadJobNotFound", j.Payload, err)
		}
	}

	// The limit counts the jobs of the type: the older a of another type neither goes nor counts.
	if n, err := f.h.DeadJobs.DeleteDeadJobsBefore(ctx, contractOtherType, cutoff, 1); err != nil || n != 1 {
		t.Fatalf("DeleteDeadJobsBefore(%s) = %d, %v; want 1", contractOtherType, n, err)
	}
	wantDead("a", "late")
	for _, tc := range []struct {
		jobType string
		deleted int64
		left    []string
	}{
		{contractOtherType, 0, []string{"a", "late"}},
		{"testkit.absent", 0, []string{"a", "late"}},
		{"", 1, []string{"late"}},
	} {
		n, more, err := queue.ClearDeadJobs(ctx, f.h.DeadJobs, tc.jobType, cutoff)
		if err != nil || n != tc.deleted || more {
			t.Fatalf("ClearDeadJobs(%q) = %d, %v, %v; want %d and no more", tc.jobType, n, more, err, tc.deleted)
		}
		wantDead(tc.left...)
	}
	wantMoreAtLimit(false) // late is dead, but failed too late to be cleared

	// The pending jobs go on as if nothing was cleared.
	f.complete("w1", running)
	f.complete("w1", f.wantClaim("w1", "queued"))
	f.wantClaim("w1", "")
	f.clock.Advance(time.Minute)
	if again := f.wantClaim("w1", "retrying"); again.ID != retrying.ID || again.Attempt != retrying.Attempt+1 {
		t.Errorf("retried job = %+v, want %s with Attempt %d", again, retrying.ID, retrying.Attempt+1)
	}
}
