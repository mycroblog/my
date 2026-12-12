// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_postgres

package db

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mycroblog/my/internal/adapter/db/postgres"
	"github.com/mycroblog/my/internal/adapter/queue/db/internal/postgresqueue"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
)

// NewPostgres returns the queue kept in the PostgreSQL database d.
func NewPostgres(d *postgres.DB, opts Options) *Queue {
	opts.check()
	return newQueue(d, postgresStore{d}, opts)
}

type postgresStore struct{ db *postgres.DB }

var _ store = postgresStore{}

func (s postgresStore) queries(tx uow.Tx) (*postgresqueue.Queries, error) {
	pgTx, err := s.db.PgxTx(tx)
	if err != nil {
		return nil, err
	}
	return postgresqueue.New(pgTx), nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// int32Of converts attempt counts and limits, which stay far below the int32 range.
func int32Of(n int) int32 {
	switch {
	case n > math.MaxInt32:
		return math.MaxInt32
	case n < math.MinInt32:
		return math.MinInt32
	}
	return int32(n)
}

func (s postgresStore) insertJobs(ctx context.Context, tx uow.Tx, jobs []queue.Job) error {
	q, err := s.queries(tx)
	if err != nil {
		return err
	}
	var arg postgresqueue.InsertJobsParams
	for _, j := range jobs {
		arg.Ids, arg.Types, arg.Payloads = append(arg.Ids, j.ID), append(arg.Types, j.Type), append(arg.Payloads, j.Payload)
		arg.IdempotencyKeys, arg.OrderingKeys = append(arg.IdempotencyKeys, j.IdempotencyKey), append(arg.OrderingKeys, j.OrderingKey)
		arg.TraceParents = append(arg.TraceParents, j.TraceParent)
		arg.RunAts, arg.CreatedAts = append(arg.RunAts, j.RunAt), append(arg.CreatedAts, j.CreatedAt)
	}
	return q.InsertJobs(ctx, arg)
}

func (s postgresStore) claim(ctx context.Context, tx uow.Tx, worker string, now, until time.Time) (queue.Job, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Job{}, false, err
	}
	return claimPicked(ctx, q, worker, now, until, func() (string, *string, error) {
		c, err := q.PickJob(ctx, now)
		return c.ID, c.OrderingKey, err
	})
}

func (s postgresStore) claimOfTypes(ctx context.Context, tx uow.Tx, types []string, worker string, now, until time.Time) (queue.Job, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Job{}, false, err
	}
	return claimPicked(ctx, q, worker, now, until, func() (string, *string, error) {
		c, err := q.PickJobOfTypes(ctx, postgresqueue.PickJobOfTypesParams{Types: types, Now: now})
		return c.ID, c.OrderingKey, err
	})
}

// claimPicked runs the claim of the candidates that pick finds (queries/postgres/queue/queue.sql).
func claimPicked(ctx context.Context, q *postgresqueue.Queries, worker string, now, until time.Time, pick func() (id string, orderingKey *string, err error)) (queue.Job, bool, error) {
	// A candidate fails the second check only when a claim of its ordering key committed in
	// between, which the next pick sees; the bound keeps a claim short under contention.
	for range maxClaimPicks {
		id, orderingKey, err := pick()
		if errors.Is(err, pgx.ErrNoRows) {
			return queue.Job{}, false, nil
		}
		if err != nil {
			return queue.Job{}, false, err
		}
		if orderingKey != nil {
			if err := q.LockOrderingKey(ctx, orderingLockPrefix+*orderingKey); err != nil {
				return queue.Job{}, false, err
			}
		}
		r, err := q.ClaimJob(ctx, postgresqueue.ClaimJobParams{
			Worker:      &worker,
			LockedUntil: pgtype.Timestamptz{Time: until, Valid: true},
			ID:          id,
			Now:         now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return queue.Job{}, false, err
		}
		return claimedJob(r), true, nil
	}
	return queue.Job{}, false, nil
}

const (
	// maxClaimPicks bounds the candidates one claim tries.
	maxClaimPicks = 4
	// orderingLockPrefix namespaces the advisory locks of ordering keys.
	orderingLockPrefix = "queue:ordering:"
)

func claimedJob(r postgresqueue.ClaimJobRow) queue.Job {
	return queue.Job{
		ID:             r.ID,
		Type:           r.Type,
		Payload:        json.RawMessage(r.Payload),
		IdempotencyKey: deref(r.IdempotencyKey),
		OrderingKey:    deref(r.OrderingKey),
		TraceParent:    deref(r.TraceParent),
		Attempt:        int(r.Attempt),
		RunAt:          kernel.Normalize(r.RunAt),
		LastError:      deref(r.LastError),
		CreatedAt:      kernel.Normalize(r.CreatedAt),
	}
}

func (s postgresStore) deleteClaimed(ctx context.Context, tx uow.Tx, id, worker string, attempt int) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.DeleteClaimedJob(ctx, postgresqueue.DeleteClaimedJobParams{ID: id, LockedBy: &worker, Attempt: int32Of(attempt)})
}

func (s postgresStore) release(ctx context.Context, tx uow.Tx, id, worker string, attempt, newAttempt int, runAt time.Time, lastErr string, unordered bool) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	arg := postgresqueue.ReleaseJobParams{
		NewAttempt: int32Of(newAttempt),
		RunAt:      runAt,
		LastError:  optional(lastErr),
		ID:         id,
		Worker:     &worker,
		Attempt:    int32Of(attempt),
	}
	if unordered {
		return q.ReleaseJobUnordered(ctx, postgresqueue.ReleaseJobUnorderedParams(arg))
	}
	return q.ReleaseJob(ctx, arg)
}

func (s postgresStore) cancel(ctx context.Context, tx uow.Tx, id string, now time.Time) (string, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return "", false, err
	}
	key, err := q.CancelJob(ctx, postgresqueue.CancelJobParams{ID: id, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return deref(key), err == nil, err
}

func (s postgresStore) insertDeadFromClaim(ctx context.Context, tx uow.Tx, id, worker string, attempt int, lastErr string, failedAt time.Time) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.InsertDeadJobFromClaim(ctx, postgresqueue.InsertDeadJobFromClaimParams{
		LastError: lastErr,
		FailedAt:  failedAt,
		ID:        id,
		Worker:    &worker,
		Attempt:   int32Of(attempt),
	})
}

func (s postgresStore) listDead(ctx context.Context, tx uow.Tx, jobType string, after queue.DeadJobPosition, limit int) ([]queue.DeadJob, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListDeadJobs(ctx, postgresqueue.ListDeadJobsParams{JobType: jobType, AfterID: toNullString(after.ID), AfterFailedAt: after.FailedAt, BatchLimit: int32Of(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]queue.DeadJob, len(rows))
	for i, r := range rows {
		out[i] = postgresDeadJob(r)
	}
	return out, nil
}

func (s postgresStore) getDead(ctx context.Context, tx uow.Tx, id string) (queue.DeadJob, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.DeadJob{}, false, err
	}
	r, err := q.GetDeadJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return queue.DeadJob{}, false, nil
	}
	if err != nil {
		return queue.DeadJob{}, false, err
	}
	return postgresDeadJob(r), true, nil
}

func postgresDeadJob(r postgresqueue.DeadJob) queue.DeadJob {
	return queue.DeadJob{
		ID:             r.ID,
		Type:           r.Type,
		Payload:        json.RawMessage(r.Payload),
		IdempotencyKey: deref(r.IdempotencyKey),
		OrderingKey:    deref(r.OrderingKey),
		TraceParent:    deref(r.TraceParent),
		Attempt:        int(r.Attempt),
		LastError:      r.LastError,
		CreatedAt:      kernel.Normalize(r.CreatedAt),
		FailedAt:       kernel.Normalize(r.FailedAt),
	}
}

func (s postgresStore) requeueDead(ctx context.Context, tx uow.Tx, id string, runAt time.Time) error {
	q, err := s.queries(tx)
	if err != nil {
		return err
	}
	_, err = q.RequeueDeadJob(ctx, postgresqueue.RequeueDeadJobParams{RunAt: runAt, ID: id})
	return err
}

func (s postgresStore) deleteDead(ctx context.Context, tx uow.Tx, id string) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.DeleteDeadJob(ctx, id)
}

func (s postgresStore) deleteDeadBefore(ctx context.Context, tx uow.Tx, jobType string, before time.Time, limit int) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.DeleteDeadJobsBefore(ctx, postgresqueue.DeleteDeadJobsBeforeParams{JobType: jobType, FailedBefore: before, BatchLimit: int32Of(limit)})
}

func (s postgresStore) backlog(ctx context.Context, tx uow.Tx, now time.Time) (queue.Backlog, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Backlog{}, err
	}
	rows, err := q.CountReadyJobs(ctx, now)
	if err != nil {
		return queue.Backlog{}, err
	}
	b := newBacklog(len(rows))
	for _, r := range rows {
		b.add(r.Type, r.Ready, r.Blocked, kernel.Normalize(r.OldestRunAt))
	}
	b.Dead, err = q.CountDeadJobs(ctx)
	return b.Backlog, err
}

func (s postgresStore) listPending(ctx context.Context, tx uow.Tx, now time.Time, f queue.JobFilter, after queue.JobPosition, limit int) ([]queue.PendingJob, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListPendingJobs(ctx, postgresqueue.ListPendingJobsParams{
		JobType: f.Type, State: string(f.State), Now: now, AfterID: toNullString(after.ID), AfterRunAt: after.RunAt, BatchLimit: int32Of(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]queue.PendingJob, len(rows))
	for i, r := range rows {
		out[i] = postgresPendingJob(now, r)
	}
	return out, nil
}

func (s postgresStore) getPending(ctx context.Context, tx uow.Tx, now time.Time, id string) (queue.PendingJob, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.PendingJob{}, false, err
	}
	r, err := q.GetPendingJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return queue.PendingJob{}, false, nil
	}
	if err != nil {
		return queue.PendingJob{}, false, err
	}
	return postgresPendingJob(now, postgresqueue.ListPendingJobsRow(r)), true, nil
}

func postgresPendingJob(now time.Time, r postgresqueue.ListPendingJobsRow) queue.PendingJob {
	var lockedUntil time.Time
	if r.LockedUntil.Valid {
		lockedUntil = kernel.Normalize(r.LockedUntil.Time)
	}
	return pendingJob(now, queue.PendingJob{
		ID:             r.ID,
		Type:           r.Type,
		Payload:        json.RawMessage(r.Payload),
		IdempotencyKey: deref(r.IdempotencyKey),
		OrderingKey:    deref(r.OrderingKey),
		Attempt:        int(r.Attempt),
		RunAt:          kernel.Normalize(r.RunAt),
		LastError:      deref(r.LastError),
		Worker:         deref(r.LockedBy),
		LockedUntil:    lockedUntil,
		CreatedAt:      kernel.Normalize(r.CreatedAt),
	})
}

func (s postgresStore) summarize(ctx context.Context, tx uow.Tx, now time.Time) (queue.JobSummary, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.JobSummary{}, err
	}
	pending, err := q.CountJobsByState(ctx, now)
	if err != nil {
		return queue.JobSummary{}, err
	}
	dead, err := q.CountDeadJobsByType(ctx)
	if err != nil {
		return queue.JobSummary{}, err
	}
	b, err := s.backlog(ctx, tx, now)
	if err != nil {
		return queue.JobSummary{}, err
	}
	counts := make([]queue.JobCount, 0, len(pending)+len(dead))
	for _, r := range pending {
		counts = append(counts, queue.JobCount{State: queue.JobState(r.State), Type: r.Type, Count: r.Jobs})
	}
	for _, r := range dead {
		counts = append(counts, queue.JobCount{State: queue.JobStateDead, Type: r.Type, Count: r.Jobs})
	}
	return queue.JobSummary{Counts: sortCounts(counts), OldestReadyAt: b.OldestReadyAt, OldestReadyByType: b.OldestReadyByType}, nil
}

func (s postgresStore) insertAttempt(ctx context.Context, tx uow.Tx, a queue.Attempt) error {
	q, err := s.queries(tx)
	if err != nil {
		return err
	}
	return q.InsertJobAttempt(ctx, postgresqueue.InsertJobAttemptParams{
		JobID: a.JobID, Attempt: int32Of(a.Attempt), JobType: a.JobType, Outcome: a.Outcome, Error: a.Error, Worker: a.Worker,
		StartedAt: a.StartedAt, FinishedAt: a.FinishedAt,
	})
}

func (s postgresStore) listAttempts(ctx context.Context, tx uow.Tx, jobID string, after queue.AttemptPosition, limit int) ([]queue.Attempt, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListJobAttempts(ctx, postgresqueue.ListJobAttemptsParams{
		JobID: jobID, AfterAttempt: int32Of(after.Attempt), AfterFinishedAt: after.FinishedAt, BatchLimit: int32Of(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]queue.Attempt, len(rows))
	for i, r := range rows {
		out[i] = queue.Attempt{
			JobID: r.JobID, JobType: r.JobType, Attempt: int(r.Attempt), Outcome: r.Outcome, Error: r.Error, Worker: r.Worker,
			StartedAt: kernel.Normalize(r.StartedAt), FinishedAt: kernel.Normalize(r.FinishedAt),
		}
	}
	return out, nil
}

func (s postgresStore) deleteAttemptsBefore(ctx context.Context, tx uow.Tx, before time.Time, limit int) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.DeleteJobAttemptsBefore(ctx, postgresqueue.DeleteJobAttemptsBeforeParams{FinishedBefore: before, BatchLimit: int32Of(limit)})
}

func (s postgresStore) jobLease(ctx context.Context, tx uow.Tx, id string) (lease, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return lease{}, false, err
	}
	r, err := q.GetJobLease(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return lease{}, false, nil
	}
	if err != nil {
		return lease{}, false, err
	}
	l := lease{jobType: r.Type, orderingKey: deref(r.OrderingKey), runAt: kernel.Normalize(r.RunAt)}
	if r.LockedUntil.Valid {
		l.lockedUntil = kernel.Normalize(r.LockedUntil.Time)
	}
	return l, true, nil
}

// claimID runs the last two statements of a claim, LockOrderingKey and ClaimJob, for the job id.
func (s postgresStore) claimID(ctx context.Context, tx uow.Tx, id, orderingKey, worker string, now, until time.Time) (queue.Job, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Job{}, false, err
	}
	if orderingKey != "" {
		if err := q.LockOrderingKey(ctx, orderingLockPrefix+orderingKey); err != nil {
			return queue.Job{}, false, err
		}
	}
	r, err := q.ClaimJob(ctx, postgresqueue.ClaimJobParams{
		Worker:      &worker,
		LockedUntil: pgtype.Timestamptz{Time: until, Valid: true},
		ID:          id,
		Now:         now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return queue.Job{}, false, nil
	}
	if err != nil {
		return queue.Job{}, false, err
	}
	return claimedJob(r), true, nil
}

func (s postgresStore) dueJobs(ctx context.Context, tx uow.Tx, now, dueBefore time.Time, limit int) ([]queue.Wake, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListDueJobs(ctx, postgresqueue.ListDueJobsParams{
		DueBefore: dueBefore, Now: pgtype.Timestamptz{Time: now, Valid: true}, BatchLimit: int32Of(limit),
	})
	return wakesOfRows(rows, err, func(r postgresqueue.ListDueJobsRow) queue.Wake {
		return queue.Wake{JobID: r.ID, Type: r.Type, At: kernel.Normalize(r.RunAt)}
	})
}

func (s postgresStore) dueJobsOfType(ctx context.Context, tx uow.Tx, jobType string, now, dueBefore time.Time, limit int) ([]queue.Wake, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListDueJobsOfType(ctx, postgresqueue.ListDueJobsOfTypeParams{
		JobType: jobType, DueBefore: dueBefore, Now: pgtype.Timestamptz{Time: now, Valid: true}, BatchLimit: int32Of(limit),
	})
	return wakesOfRows(rows, err, func(r postgresqueue.ListDueJobsOfTypeRow) queue.Wake {
		return queue.Wake{JobID: r.ID, Type: r.Type, At: kernel.Normalize(r.RunAt)}
	})
}

func (s postgresStore) dueJobsExceptTypes(ctx context.Context, tx uow.Tx, types []string, now, dueBefore time.Time, limit int) ([]queue.Wake, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListDueJobsExceptTypes(ctx, postgresqueue.ListDueJobsExceptTypesParams{
		Types: types, DueBefore: dueBefore, Now: pgtype.Timestamptz{Time: now, Valid: true}, BatchLimit: int32Of(limit),
	})
	return wakesOfRows(rows, err, func(r postgresqueue.ListDueJobsExceptTypesRow) queue.Wake {
		return queue.Wake{JobID: r.ID, Type: r.Type, At: kernel.Normalize(r.RunAt)}
	})
}

// deadJobType returns the type of the dead job id, or "" when there is no such job.
func (s postgresStore) deadJobType(ctx context.Context, tx uow.Tx, id string) (string, error) {
	q, err := s.queries(tx)
	if err != nil {
		return "", err
	}
	t, err := q.GetDeadJobType(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return t, err
}

func (s postgresStore) nextOfKey(ctx context.Context, tx uow.Tx, orderingKey string) (queue.Wake, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Wake{}, false, err
	}
	r, err := q.NextJobOfKey(ctx, &orderingKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return queue.Wake{}, false, nil
	}
	if err != nil {
		return queue.Wake{}, false, err
	}
	return queue.Wake{JobID: r.ID, Type: r.Type, At: kernel.Normalize(r.RunAt)}, true, nil
}
