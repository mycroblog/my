// SPDX-License-Identifier: AGPL-3.0-only

package queue

import (
	"context"
	"fmt"
	"time"
)

// DeadJobClearLimit is the most dead jobs that one ClearDeadJobs call deletes.
const DeadJobClearLimit = DeadJobPurgeBatch * deadJobPurgeMaxBatches

// beforeEveryID sorts below every job ID, so that the position {t, beforeEveryID} of
// DeadJobs.ListDeadJobs is followed by exactly the jobs that failed before t.
const beforeEveryID = "00000000-0000-0000-0000-000000000000"

// ClearDeadJobs deletes the dead jobs of the type jobType (every type when empty) that failed
// before t, the oldest first, in batches of DeadJobPurgeBatch (one short transaction each), up to
// DeadJobClearLimit jobs. It returns how many it deleted and whether such jobs are left, for the
// caller to call it again with the same t. The jobs of the batches before an error stay deleted.
func ClearDeadJobs(ctx context.Context, d DeadJobs, jobType string, t time.Time) (deleted int64, more bool, err error) {
	deleted, err = purgeBatches(DeadJobPurgeBatch, func(limit int) (int64, error) {
		return d.DeleteDeadJobsBefore(ctx, jobType, t, limit)
	})
	if err != nil {
		return deleted, false, fmt.Errorf("queue: clear dead jobs: %w", err)
	}
	// A short batch does not prove that none is left: on PostgreSQL a concurrent delete of the
	// same jobs makes one.
	left, err := d.ListDeadJobs(ctx, jobType, DeadJobPosition{FailedAt: t, ID: beforeEveryID}, 1)
	if err != nil {
		return deleted, false, fmt.Errorf("queue: look for dead jobs left to clear: %w", err)
	}
	return deleted, len(left) > 0, nil
}
