// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_sqlite

package db

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/mycroblog/my/internal/adapter/db/sqlite"
	"github.com/mycroblog/my/internal/adapter/queue/db/internal/sqlitequeue"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
)

// NewSQLite returns the queue kept in the SQLite database d.
func NewSQLite(d *sqlite.DB, opts Options) *Queue {
	opts.check()
	return newQueue(d, sqliteStore{d}, opts)
}

// sqliteStore stores timestamps as Unix milliseconds (ADR-0003 §3).
type sqliteStore struct{ db *sqlite.DB }

var _ store = sqliteStore{}

func (s sqliteStore) queries(tx uow.Tx) (*sqlitequeue.Queries, error) {
	db, err := s.db.QueryTx(tx)
	if err != nil {
		return nil, err
	}
	return sqlitequeue.New(db), nil
}

func millis(t time.Time) int64 { return t.UnixMilli() }

func fromMillis(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// sqliteJob is a job as InsertJobs reads it from its JSON array.
type sqliteJob struct {
	ID             string `json:"id"`
	Type           string `json:"type"`
	Payload        string `json:"payload"` // hex
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	OrderingKey    string `json:"ordering_key,omitempty"`
	TraceParent    string `json:"trace_parent,omitempty"`
	RunAt          int64  `json:"run_at"`
	CreatedAt      int64  `json:"created_at"`
}

func (s sqliteStore) insertJobs(ctx context.Context, tx uow.Tx, jobs []queue.Job) error {
	q, err := s.queries(tx)
	if err != nil {
		return err
	}
	rows := make([]sqliteJob, len(jobs))
	for i, j := range jobs {
		rows[i] = sqliteJob{
			ID: j.ID, Type: j.Type, Payload: hex.EncodeToString(j.Payload), IdempotencyKey: j.IdempotencyKey,
			OrderingKey: j.OrderingKey, TraceParent: j.TraceParent, RunAt: millis(j.RunAt), CreatedAt: millis(j.CreatedAt),
		}
	}
	list, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return q.InsertJobs(ctx, string(list))
}

func (s sqliteStore) claim(ctx context.Context, tx uow.Tx, worker string, now, until time.Time) (queue.Job, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Job{}, false, err
	}
	r, err := q.ClaimJob(ctx, sqlitequeue.ClaimJobParams{
		Worker:      nullString(worker),
		LockedUntil: sql.NullInt64{Int64: millis(until), Valid: true},
		Now:         millis(now),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return queue.Job{}, false, nil
	}
	if err != nil {
		return queue.Job{}, false, err
	}
	return queue.Job{
		ID:             r.ID,
		Type:           r.Type,
		Payload:        json.RawMessage(r.Payload),
		IdempotencyKey: r.IdempotencyKey.String,
		TraceParent:    r.TraceParent.String,
		OrderingKey:    r.OrderingKey.String,
		Attempt:        int(r.Attempt),
		RunAt:          fromMillis(r.RunAt),
		LastError:      r.LastError.String,
		CreatedAt:      fromMillis(r.CreatedAt),
	}, true, nil
}

func (s sqliteStore) claimOfTypes(ctx context.Context, tx uow.Tx, types []string, worker string, now, until time.Time) (queue.Job, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Job{}, false, err
	}
	list, err := json.Marshal(types)
	if err != nil {
		return queue.Job{}, false, err
	}
	r, err := q.ClaimJobOfTypes(ctx, sqlitequeue.ClaimJobOfTypesParams{
		Worker:      nullString(worker),
		LockedUntil: sql.NullInt64{Int64: millis(until), Valid: true},
		Now:         millis(now),
		Types:       string(list),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return queue.Job{}, false, nil
	}
	if err != nil {
		return queue.Job{}, false, err
	}
	return queue.Job{
		ID:             r.ID,
		Type:           r.Type,
		Payload:        json.RawMessage(r.Payload),
		IdempotencyKey: r.IdempotencyKey.String,
		TraceParent:    r.TraceParent.String,
		OrderingKey:    r.OrderingKey.String,
		Attempt:        int(r.Attempt),
		RunAt:          fromMillis(r.RunAt),
		LastError:      r.LastError.String,
		CreatedAt:      fromMillis(r.CreatedAt),
	}, true, nil
}

func (s sqliteStore) deleteClaimed(ctx context.Context, tx uow.Tx, id, worker string, attempt int) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.DeleteClaimedJob(ctx, sqlitequeue.DeleteClaimedJobParams{ID: id, LockedBy: nullString(worker), Attempt: int64(attempt)})
}

func (s sqliteStore) release(ctx context.Context, tx uow.Tx, id, worker string, attempt, newAttempt int, runAt time.Time, lastErr string, unordered bool) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	arg := sqlitequeue.ReleaseJobParams{
		NewAttempt: int64(newAttempt),
		RunAt:      millis(runAt),
		LastError:  nullString(lastErr),
		ID:         id,
		Worker:     nullString(worker),
		Attempt:    int64(attempt),
	}
	if unordered {
		return q.ReleaseJobUnordered(ctx, sqlitequeue.ReleaseJobUnorderedParams(arg))
	}
	return q.ReleaseJob(ctx, arg)
}

func (s sqliteStore) cancel(ctx context.Context, tx uow.Tx, id string, now time.Time) (string, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return "", false, err
	}
	key, err := q.CancelJob(ctx, sqlitequeue.CancelJobParams{ID: id, Now: millis(now)})
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return key.String, err == nil, err
}

func (s sqliteStore) insertDeadFromClaim(ctx context.Context, tx uow.Tx, id, worker string, attempt int, lastErr string, failedAt time.Time) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.InsertDeadJobFromClaim(ctx, sqlitequeue.InsertDeadJobFromClaimParams{
		LastError: lastErr,
		FailedAt:  millis(failedAt),
		ID:        id,
		Worker:    nullString(worker),
		Attempt:   int64(attempt),
	})
}

func (s sqliteStore) listDead(ctx context.Context, tx uow.Tx, jobType string, after queue.DeadJobPosition, limit int) ([]queue.DeadJob, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	var afterFailedAt int64
	if after.ID != "" {
		afterFailedAt = millis(after.FailedAt)
	}
	rows, err := q.ListDeadJobs(ctx, sqlitequeue.ListDeadJobsParams{JobType: jobType, AfterID: after.ID, AfterFailedAt: afterFailedAt, BatchLimit: int64(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]queue.DeadJob, len(rows))
	for i, r := range rows {
		out[i] = sqliteDeadJob(r)
	}
	return out, nil
}

func (s sqliteStore) getDead(ctx context.Context, tx uow.Tx, id string) (queue.DeadJob, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.DeadJob{}, false, err
	}
	r, err := q.GetDeadJob(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return queue.DeadJob{}, false, nil
	}
	if err != nil {
		return queue.DeadJob{}, false, err
	}
	return sqliteDeadJob(r), true, nil
}

func sqliteDeadJob(r sqlitequeue.DeadJob) queue.DeadJob {
	return queue.DeadJob{
		ID:             r.ID,
		Type:           r.Type,
		Payload:        json.RawMessage(r.Payload),
		IdempotencyKey: r.IdempotencyKey.String,
		OrderingKey:    r.OrderingKey.String,
		TraceParent:    r.TraceParent.String,
		Attempt:        int(r.Attempt),
		LastError:      r.LastError,
		CreatedAt:      fromMillis(r.CreatedAt),
		FailedAt:       fromMillis(r.FailedAt),
	}
}

func (s sqliteStore) requeueDead(ctx context.Context, tx uow.Tx, id string, runAt time.Time) error {
	q, err := s.queries(tx)
	if err != nil {
		return err
	}
	_, err = q.RequeueDeadJob(ctx, sqlitequeue.RequeueDeadJobParams{RunAt: millis(runAt), ID: id})
	return err
}

func (s sqliteStore) deleteDead(ctx context.Context, tx uow.Tx, id string) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.DeleteDeadJob(ctx, id)
}

func (s sqliteStore) deleteDeadBefore(ctx context.Context, tx uow.Tx, jobType string, before time.Time, limit int) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.DeleteDeadJobsBefore(ctx, sqlitequeue.DeleteDeadJobsBeforeParams{JobType: jobType, FailedBefore: millis(before), BatchLimit: int64(limit)})
}

func (s sqliteStore) backlog(ctx context.Context, tx uow.Tx, now time.Time) (queue.Backlog, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Backlog{}, err
	}
	rows, err := q.CountReadyJobs(ctx, millis(now))
	if err != nil {
		return queue.Backlog{}, err
	}
	b := newBacklog(len(rows))
	for _, r := range rows {
		b.add(r.Type, r.Ready, r.Blocked, fromMillis(r.OldestRunAt))
	}
	b.Dead, err = q.CountDeadJobs(ctx)
	return b.Backlog, err
}

func (s sqliteStore) listPending(ctx context.Context, tx uow.Tx, now time.Time, f queue.JobFilter, after queue.JobPosition, limit int) ([]queue.PendingJob, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	var afterRunAt int64
	if after.ID != "" {
		afterRunAt = millis(after.RunAt)
	}
	rows, err := q.ListPendingJobs(ctx, sqlitequeue.ListPendingJobsParams{
		JobType: f.Type, State: string(f.State), Now: millis(now), AfterID: after.ID, AfterRunAt: afterRunAt, BatchLimit: int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]queue.PendingJob, len(rows))
	for i, r := range rows {
		out[i] = sqlitePendingJob(now, r)
	}
	return out, nil
}

func (s sqliteStore) getPending(ctx context.Context, tx uow.Tx, now time.Time, id string) (queue.PendingJob, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.PendingJob{}, false, err
	}
	r, err := q.GetPendingJob(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return queue.PendingJob{}, false, nil
	}
	if err != nil {
		return queue.PendingJob{}, false, err
	}
	return sqlitePendingJob(now, sqlitequeue.ListPendingJobsRow(r)), true, nil
}

func sqlitePendingJob(now time.Time, r sqlitequeue.ListPendingJobsRow) queue.PendingJob {
	var lockedUntil time.Time
	if r.LockedUntil.Valid {
		lockedUntil = fromMillis(r.LockedUntil.Int64)
	}
	return pendingJob(now, queue.PendingJob{
		ID:             r.ID,
		Type:           r.Type,
		Payload:        json.RawMessage(r.Payload),
		IdempotencyKey: r.IdempotencyKey.String,
		OrderingKey:    r.OrderingKey.String,
		Attempt:        int(r.Attempt),
		RunAt:          fromMillis(r.RunAt),
		LastError:      r.LastError.String,
		Worker:         r.LockedBy.String,
		LockedUntil:    lockedUntil,
		CreatedAt:      fromMillis(r.CreatedAt),
	})
}

func (s sqliteStore) summarize(ctx context.Context, tx uow.Tx, now time.Time) (queue.JobSummary, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.JobSummary{}, err
	}
	pending, err := q.CountJobsByState(ctx, millis(now))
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

func (s sqliteStore) insertAttempt(ctx context.Context, tx uow.Tx, a queue.Attempt) error {
	q, err := s.queries(tx)
	if err != nil {
		return err
	}
	return q.InsertJobAttempt(ctx, sqlitequeue.InsertJobAttemptParams{
		JobID: a.JobID, Attempt: int64(a.Attempt), JobType: a.JobType, Outcome: a.Outcome, Error: a.Error, Worker: a.Worker,
		StartedAt: millis(a.StartedAt), FinishedAt: millis(a.FinishedAt),
	})
}

func (s sqliteStore) listAttempts(ctx context.Context, tx uow.Tx, jobID string, after queue.AttemptPosition, limit int) ([]queue.Attempt, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	var afterFinishedAt int64
	if after.Attempt != 0 {
		afterFinishedAt = millis(after.FinishedAt)
	}
	rows, err := q.ListJobAttempts(ctx, sqlitequeue.ListJobAttemptsParams{
		JobID: jobID, AfterAttempt: int64(after.Attempt), AfterFinishedAt: afterFinishedAt, BatchLimit: int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]queue.Attempt, len(rows))
	for i, r := range rows {
		out[i] = queue.Attempt{
			JobID: r.JobID, JobType: r.JobType, Attempt: int(r.Attempt), Outcome: r.Outcome, Error: r.Error, Worker: r.Worker,
			StartedAt: fromMillis(r.StartedAt), FinishedAt: fromMillis(r.FinishedAt),
		}
	}
	return out, nil
}

func (s sqliteStore) deleteAttemptsBefore(ctx context.Context, tx uow.Tx, before time.Time, limit int) (int64, error) {
	q, err := s.queries(tx)
	if err != nil {
		return 0, err
	}
	return q.DeleteJobAttemptsBefore(ctx, sqlitequeue.DeleteJobAttemptsBeforeParams{FinishedBefore: millis(before), BatchLimit: int64(limit)})
}

func (s sqliteStore) jobLease(ctx context.Context, tx uow.Tx, id string) (lease, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return lease{}, false, err
	}
	r, err := q.GetJobLease(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return lease{}, false, nil
	}
	if err != nil {
		return lease{}, false, err
	}
	l := lease{jobType: r.Type, orderingKey: r.OrderingKey.String, runAt: fromMillis(r.RunAt)}
	if r.LockedUntil.Valid {
		l.lockedUntil = fromMillis(r.LockedUntil.Int64)
	}
	return l, true, nil
}

// claimID leases the job id with ClaimJobByID; BEGIN IMMEDIATE serializes it with the other
// claims, so the ordering key needs no lock of its own.
func (s sqliteStore) claimID(ctx context.Context, tx uow.Tx, id, _, worker string, now, until time.Time) (queue.Job, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Job{}, false, err
	}
	r, err := q.ClaimJobByID(ctx, sqlitequeue.ClaimJobByIDParams{
		Worker:      nullString(worker),
		LockedUntil: sql.NullInt64{Int64: millis(until), Valid: true},
		ID:          id,
		Now:         millis(now),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return queue.Job{}, false, nil
	}
	if err != nil {
		return queue.Job{}, false, err
	}
	return queue.Job{
		ID:             r.ID,
		Type:           r.Type,
		Payload:        json.RawMessage(r.Payload),
		IdempotencyKey: r.IdempotencyKey.String,
		TraceParent:    r.TraceParent.String,
		OrderingKey:    r.OrderingKey.String,
		Attempt:        int(r.Attempt),
		RunAt:          fromMillis(r.RunAt),
		LastError:      r.LastError.String,
		CreatedAt:      fromMillis(r.CreatedAt),
	}, true, nil
}

func (s sqliteStore) dueJobs(ctx context.Context, tx uow.Tx, now, dueBefore time.Time, limit int) ([]queue.Wake, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListDueJobs(ctx, sqlitequeue.ListDueJobsParams{
		DueBefore: millis(dueBefore), Now: sql.NullInt64{Int64: millis(now), Valid: true}, BatchLimit: int64(limit),
	})
	return wakesOfRows(rows, err, func(r sqlitequeue.ListDueJobsRow) queue.Wake {
		return queue.Wake{JobID: r.ID, Type: r.Type, At: fromMillis(r.RunAt)}
	})
}

func (s sqliteStore) dueJobsOfType(ctx context.Context, tx uow.Tx, jobType string, now, dueBefore time.Time, limit int) ([]queue.Wake, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListDueJobsOfType(ctx, sqlitequeue.ListDueJobsOfTypeParams{
		JobType: jobType, DueBefore: millis(dueBefore), Now: sql.NullInt64{Int64: millis(now), Valid: true}, BatchLimit: int64(limit),
	})
	return wakesOfRows(rows, err, func(r sqlitequeue.ListDueJobsOfTypeRow) queue.Wake {
		return queue.Wake{JobID: r.ID, Type: r.Type, At: fromMillis(r.RunAt)}
	})
}

func (s sqliteStore) dueJobsExceptTypes(ctx context.Context, tx uow.Tx, types []string, now, dueBefore time.Time, limit int) ([]queue.Wake, error) {
	q, err := s.queries(tx)
	if err != nil {
		return nil, err
	}
	list, err := json.Marshal(types)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListDueJobsExceptTypes(ctx, sqlitequeue.ListDueJobsExceptTypesParams{
		Types: string(list), DueBefore: millis(dueBefore), Now: sql.NullInt64{Int64: millis(now), Valid: true}, BatchLimit: int64(limit),
	})
	return wakesOfRows(rows, err, func(r sqlitequeue.ListDueJobsExceptTypesRow) queue.Wake {
		return queue.Wake{JobID: r.ID, Type: r.Type, At: fromMillis(r.RunAt)}
	})
}

// deadJobType returns the type of the dead job id, or "" when there is no such job.
func (s sqliteStore) deadJobType(ctx context.Context, tx uow.Tx, id string) (string, error) {
	q, err := s.queries(tx)
	if err != nil {
		return "", err
	}
	t, err := q.GetDeadJobType(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return t, err
}

func (s sqliteStore) nextOfKey(ctx context.Context, tx uow.Tx, orderingKey string) (queue.Wake, bool, error) {
	q, err := s.queries(tx)
	if err != nil {
		return queue.Wake{}, false, err
	}
	r, err := q.NextJobOfKey(ctx, nullString(orderingKey))
	if errors.Is(err, sql.ErrNoRows) {
		return queue.Wake{}, false, nil
	}
	if err != nil {
		return queue.Wake{}, false, err
	}
	return queue.Wake{JobID: r.ID, Type: r.Type, At: fromMillis(r.RunAt)}, true, nil
}
