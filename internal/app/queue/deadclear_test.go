// SPDX-License-Identifier: AGPL-3.0-only

package queue_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/queue"
)

// manyDeadJobs holds dead jobs, the oldest failure first, and records the limits of the deletes;
// failAt, when set, is the number of the delete that fails with err.
type manyDeadJobs struct {
	fakeDeadJobs
	jobs   []queue.DeadJob
	limits []int
	failAt int
}

func (f *manyDeadJobs) add(n int, jobType string, failedAt time.Time) {
	for range n {
		f.jobs = append(f.jobs, queue.DeadJob{ID: fmt.Sprintf("%08d", len(f.jobs)), Type: jobType, FailedAt: failedAt})
	}
}

func (f *manyDeadJobs) ListDeadJobs(_ context.Context, jobType string, after queue.DeadJobPosition, limit int) ([]queue.DeadJob, error) {
	var out []queue.DeadJob
	first := after == queue.DeadJobPosition{}
	for i := len(f.jobs) - 1; i >= 0 && len(out) < limit; i-- {
		d := f.jobs[i]
		c := d.FailedAt.Compare(after.FailedAt)
		if (jobType == "" || d.Type == jobType) && (first || c < 0 || (c == 0 && d.ID < after.ID)) {
			out = append(out, d)
		}
	}
	return out, nil
}

func (f *manyDeadJobs) DeleteDeadJobsBefore(_ context.Context, jobType string, t time.Time, limit int) (int64, error) {
	f.limits = append(f.limits, limit)
	if len(f.limits) == f.failAt {
		return 0, f.err
	}
	n := 0
	var kept []queue.DeadJob
	for _, d := range f.jobs {
		if n < limit && d.FailedAt.Before(t) && (jobType == "" || d.Type == jobType) {
			n++
			continue
		}
		kept = append(kept, d)
	}
	f.jobs = kept
	return int64(n), nil
}

// One call deletes at most DeadJobClearLimit jobs, in batches of at most DeadJobPurgeBatch, and
// says whether jobs of its type that failed before its time are left.
func TestClearDeadJobsIsBounded(t *testing.T) {
	now := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		matches int
		want    []int64 // what each call deletes; every call but the last leaves more
	}{
		{"none", 0, []int64{0}},
		{"less than a batch", 3, []int64{3}},
		{"the limit", queue.DeadJobClearLimit, []int64{queue.DeadJobClearLimit}},
		{"more than the limit", queue.DeadJobClearLimit + 5, []int64{queue.DeadJobClearLimit, 5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &manyDeadJobs{}
			f.add(2, "other", now.Add(-2*time.Minute))
			f.add(tc.matches, "deliver", now.Add(-time.Minute))
			f.add(2, "deliver", now) // failed at the time of the clear
			for i, want := range tc.want {
				n, more, err := queue.ClearDeadJobs(t.Context(), f, "deliver", now)
				if wantMore := i < len(tc.want)-1; err != nil || n != want || more != wantMore {
					t.Fatalf("call %d = %d, %v, %v; want %d, %v", i+1, n, more, err, want, wantMore)
				}
			}
			if len(f.jobs) != 4 {
				t.Errorf("%d jobs left, want the 2 of another type and the 2 that failed later", len(f.jobs))
			}
			for _, l := range f.limits {
				if l > queue.DeadJobPurgeBatch {
					t.Fatalf("a batch of %d jobs, want at most %d in one transaction", l, queue.DeadJobPurgeBatch)
				}
			}
		})
	}
}

// The batches before an error stay deleted and are counted.
func TestClearDeadJobsReportsWhatItDeletedBeforeAnError(t *testing.T) {
	now := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	f := &manyDeadJobs{fakeDeadJobs: fakeDeadJobs{err: errors.New("db down")}, failAt: 2}
	f.add(queue.DeadJobPurgeBatch+1, "deliver", now.Add(-time.Minute))
	n, _, err := queue.ClearDeadJobs(t.Context(), f, "", now)
	if !errors.Is(err, f.err) || n != queue.DeadJobPurgeBatch || len(f.jobs) != 1 {
		t.Errorf("ClearDeadJobs = %d, %v with %d left; want %d, %v, 1", n, err, len(f.jobs), queue.DeadJobPurgeBatch, f.err)
	}
}
