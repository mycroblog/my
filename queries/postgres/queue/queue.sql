-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Queries of the database job queue (internal/adapter/queue/db) for PostgreSQL.

-- InsertJobs inserts the jobs of the arrays, of one length, one row per index (the unnests of a
-- select list advance together), as an INSERT of each would: an empty idempotency, ordering, or
-- trace key is none.
-- name: InsertJobs :exec
INSERT INTO jobs (id, type, payload, idempotency_key, ordering_key, trace_parent, attempt, run_at, created_at)
SELECT unnest(sqlc.arg(ids)::uuid[]), unnest(sqlc.arg(types)::text[]), unnest(sqlc.arg(payloads)::bytea[]),
  NULLIF(unnest(sqlc.arg(idempotency_keys)::text[]), ''), NULLIF(unnest(sqlc.arg(ordering_keys)::text[]), ''),
  NULLIF(unnest(sqlc.arg(trace_parents)::text[]), ''), 0, unnest(sqlc.arg(run_ats)::timestamptz[]),
  unnest(sqlc.arg(created_ats)::timestamptz[])
ON CONFLICT (idempotency_key) DO NOTHING;

-- A claim takes three statements in one transaction, because under READ COMMITTED a claim
-- may not see the lease of a job of the same ordering key that another worker is claiming at
-- the same time:
--
--  1. PickJob finds a candidate: the due, unleased job with the earliest run_at that its
--     ordering key does not hold back (no other job of the key leased or enqueued before it, by
--     (created_at, id)). FOR UPDATE SKIP LOCKED lets concurrent workers pass over the rows that
--     others are claiming instead of waiting for them.
--  2. LockOrderingKey, for a candidate with an ordering key, serializes the claims of that key
--     until the transaction ends.
--  3. ClaimJob checks the candidate again in a snapshot taken after the lock, so it sees the
--     leases committed by earlier claims of the key, and leases it.

-- name: PickJob :one
SELECT j.id, j.ordering_key FROM jobs AS j
WHERE j.run_at <= sqlc.arg(now) AND (j.locked_until IS NULL OR j.locked_until <= sqlc.arg(now))
  AND NOT EXISTS (
    SELECT 1 FROM jobs AS k
    WHERE k.ordering_key = j.ordering_key AND k.id <> j.id
      AND (k.locked_until > sqlc.arg(now) OR k.created_at < j.created_at OR (k.created_at = j.created_at AND k.id < j.id))
  )
ORDER BY j.run_at, j.id
LIMIT 1
FOR UPDATE SKIP LOCKED;

-- PickJobOfTypes is PickJob for a worker that runs only some job types (ADR-0004 section 2): it
-- takes each type's candidate from jobs_type_run_at_id and picks the earliest of them, so that a
-- backlog of the other types costs nothing. A condition on PickJob would walk that backlog. The
-- candidates of the other types stay locked until the transaction ends; the other workers skip
-- them.
-- name: PickJobOfTypes :one
SELECT c.id, c.ordering_key
FROM unnest(sqlc.arg(types)::text[]) AS t(type)
CROSS JOIN LATERAL (
  SELECT j.id, j.ordering_key, j.run_at FROM jobs AS j
  WHERE j.type = t.type
    AND j.run_at <= sqlc.arg(now) AND (j.locked_until IS NULL OR j.locked_until <= sqlc.arg(now))
    AND NOT EXISTS (
      SELECT 1 FROM jobs AS k
      WHERE k.ordering_key = j.ordering_key AND k.id <> j.id
        AND (k.locked_until > sqlc.arg(now) OR k.created_at < j.created_at OR (k.created_at = j.created_at AND k.id < j.id))
    )
  ORDER BY j.run_at, j.id
  LIMIT 1
  FOR UPDATE SKIP LOCKED
) AS c
ORDER BY c.run_at, c.id
LIMIT 1;

-- name: LockOrderingKey :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(lock_key)::text, 0));

-- name: ClaimJob :one
UPDATE jobs AS j
SET locked_by = sqlc.arg(worker), locked_until = sqlc.arg(locked_until), attempt = j.attempt + 1
WHERE j.id = sqlc.arg(id)
  AND j.run_at <= sqlc.arg(now) AND (j.locked_until IS NULL OR j.locked_until <= sqlc.arg(now))
  AND NOT EXISTS (
    SELECT 1 FROM jobs AS k
    WHERE k.ordering_key = j.ordering_key AND k.id <> j.id
      AND (k.locked_until > sqlc.arg(now) OR k.created_at < j.created_at OR (k.created_at = j.created_at AND k.id < j.id))
  )
RETURNING j.id, j.type, j.payload, j.idempotency_key, j.ordering_key, j.trace_parent, j.attempt, j.run_at, j.last_error, j.created_at;

-- A claim by ID (a wake-up signal, ADR-0004 section 2) reads the job's lease with GetJobLease, then
-- runs LockOrderingKey and ClaimJob as a claim does, and reads the lease again when ClaimJob
-- leases nothing, to tell why.

-- name: GetJobLease :one
SELECT type, ordering_key, run_at, locked_until FROM jobs WHERE id = $1;

-- ListDueJobs is PickJob without the row locks, bounded by @batch_limit, for the sweep of lost
-- wake-up signals: the jobs due at @due_before that a claim at @now could take.
-- name: ListDueJobs :many
SELECT j.id, j.type, j.run_at FROM jobs AS j
WHERE j.run_at <= sqlc.arg(due_before) AND (j.locked_until IS NULL OR j.locked_until <= sqlc.arg(now))
  AND NOT EXISTS (
    SELECT 1 FROM jobs AS k
    WHERE k.ordering_key = j.ordering_key AND k.id <> j.id
      AND (k.locked_until > sqlc.arg(now) OR k.created_at < j.created_at OR (k.created_at = j.created_at AND k.id < j.id))
  )
ORDER BY j.run_at, j.id
LIMIT sqlc.arg(batch_limit);

-- ListDueJobsOfType is ListDueJobs for one job type, from jobs_type_run_at_id, for the sweep of a
-- route (ADR-0004 section 4).
-- name: ListDueJobsOfType :many
SELECT j.id, j.type, j.run_at FROM jobs AS j
WHERE j.type = sqlc.arg(job_type)
  AND j.run_at <= sqlc.arg(due_before) AND (j.locked_until IS NULL OR j.locked_until <= sqlc.arg(now))
  AND NOT EXISTS (
    SELECT 1 FROM jobs AS k
    WHERE k.ordering_key = j.ordering_key AND k.id <> j.id
      AND (k.locked_until > sqlc.arg(now) OR k.created_at < j.created_at OR (k.created_at = j.created_at AND k.id < j.id))
  )
ORDER BY j.run_at, j.id
LIMIT sqlc.arg(batch_limit);

-- ListDueJobsExceptTypes is ListDueJobs for every type but the routed ones, for the sweep of the
-- default queue.
-- name: ListDueJobsExceptTypes :many
SELECT j.id, j.type, j.run_at FROM jobs AS j
WHERE j.type <> ALL(sqlc.arg(types)::text[])
  AND j.run_at <= sqlc.arg(due_before) AND (j.locked_until IS NULL OR j.locked_until <= sqlc.arg(now))
  AND NOT EXISTS (
    SELECT 1 FROM jobs AS k
    WHERE k.ordering_key = j.ordering_key AND k.id <> j.id
      AND (k.locked_until > sqlc.arg(now) OR k.created_at < j.created_at OR (k.created_at = j.created_at AND k.id < j.id))
  )
ORDER BY j.run_at, j.id
LIMIT sqlc.arg(batch_limit);

-- name: GetDeadJobType :one
SELECT type FROM dead_jobs WHERE id = sqlc.arg(id);

-- name: NextJobOfKey :one
SELECT id, type, run_at FROM jobs WHERE ordering_key = $1 ORDER BY created_at, id LIMIT 1;

-- name: DeleteClaimedJob :execrows
DELETE FROM jobs WHERE id = $1 AND locked_by = $2 AND attempt = $3;

-- name: ReleaseJob :execrows
UPDATE jobs
SET locked_by = NULL, locked_until = NULL,
  attempt = sqlc.arg(new_attempt), run_at = sqlc.arg(run_at), last_error = sqlc.arg(last_error)
WHERE id = sqlc.arg(id) AND locked_by = sqlc.arg(worker) AND attempt = sqlc.arg(attempt);

-- ReleaseJobUnordered is ReleaseJob that also takes the job out of its ordering key, so that the
-- later jobs of the key no longer wait for it.
-- name: ReleaseJobUnordered :execrows
UPDATE jobs
SET locked_by = NULL, locked_until = NULL, ordering_key = NULL,
  attempt = sqlc.arg(new_attempt), run_at = sqlc.arg(run_at), last_error = sqlc.arg(last_error)
WHERE id = sqlc.arg(id) AND locked_by = sqlc.arg(worker) AND attempt = sqlc.arg(attempt);

-- CancelJob deletes the job @id unless a worker holds its lease at @now, and returns its ordering
-- key.
-- name: CancelJob :one
DELETE FROM jobs WHERE id = sqlc.arg(id) AND (locked_until IS NULL OR locked_until <= sqlc.arg(now)::timestamptz)
RETURNING ordering_key;

-- name: InsertDeadJobFromClaim :execrows
INSERT INTO dead_jobs (id, type, payload, idempotency_key, ordering_key, trace_parent, attempt, last_error, created_at, failed_at)
SELECT j.id, j.type, j.payload, j.idempotency_key, j.ordering_key, j.trace_parent, j.attempt, sqlc.arg(last_error), j.created_at, sqlc.arg(failed_at)
FROM jobs AS j
WHERE j.id = sqlc.arg(id) AND j.locked_by = sqlc.arg(worker) AND j.attempt = sqlc.arg(attempt);

-- ListDeadJobs returns the dead jobs of the type @job_type (every type when empty), most
-- recently failed first, after the position (@after_failed_at, @after_id); a NULL @after_id
-- starts at the first.
-- name: ListDeadJobs :many
SELECT id, type, payload, idempotency_key, ordering_key, trace_parent, attempt, last_error, created_at, failed_at
FROM dead_jobs
WHERE (sqlc.arg(job_type)::text = '' OR type = sqlc.arg(job_type)::text)
  AND (sqlc.narg(after_id)::uuid IS NULL
    OR failed_at < sqlc.arg(after_failed_at)::timestamptz
    OR (failed_at = sqlc.arg(after_failed_at)::timestamptz AND id < sqlc.narg(after_id)::uuid))
ORDER BY failed_at DESC, id DESC
LIMIT sqlc.arg(batch_limit);

-- name: GetDeadJob :one
SELECT id, type, payload, idempotency_key, ordering_key, trace_parent, attempt, last_error, created_at, failed_at
FROM dead_jobs
WHERE id = $1;

-- name: RequeueDeadJob :execrows
INSERT INTO jobs (id, type, payload, idempotency_key, ordering_key, trace_parent, attempt, run_at, created_at)
SELECT d.id, d.type, d.payload, d.idempotency_key, d.ordering_key, d.trace_parent, 0, sqlc.arg(run_at), d.created_at
FROM dead_jobs AS d
WHERE d.id = sqlc.arg(id)
ON CONFLICT (idempotency_key) DO NOTHING;

-- name: DeleteDeadJob :execrows
DELETE FROM dead_jobs WHERE id = $1;

-- DeleteDeadJobsBefore removes at most @batch_limit dead jobs of the type @job_type (every type when
-- empty) that failed before @failed_before, the oldest first.
-- name: DeleteDeadJobsBefore :execrows
DELETE FROM dead_jobs
WHERE id IN (
  SELECT d.id FROM dead_jobs AS d WHERE d.failed_at < sqlc.arg(failed_before)::timestamptz
    AND (sqlc.arg(job_type)::text = '' OR d.type = sqlc.arg(job_type)::text)
  ORDER BY d.failed_at, d.id LIMIT sqlc.arg(batch_limit)
);

-- CountReadyJobs counts, by type, the due, unleased jobs that a claim at @now could take (ready),
-- with the earliest run_at among them (@now when none is ready), and those that their ordering key
-- holds back as PickJob does (blocked), for the queue gauges of the metrics snapshot (ADR-0055
-- section 4).
-- name: CountReadyJobs :many
SELECT d.type, COUNT(*) FILTER (WHERE NOT d.held) AS ready, COUNT(*) FILTER (WHERE d.held) AS blocked,
  CAST(COALESCE(MIN(d.run_at) FILTER (WHERE NOT d.held), sqlc.arg(now)) AS timestamptz) AS oldest_run_at
FROM (
  SELECT j.type, j.run_at, EXISTS (
      SELECT 1 FROM jobs AS k
      WHERE k.ordering_key = j.ordering_key AND k.id <> j.id
        AND (k.locked_until > sqlc.arg(now) OR k.created_at < j.created_at OR (k.created_at = j.created_at AND k.id < j.id))
    ) AS held
  FROM jobs AS j
  WHERE j.run_at <= sqlc.arg(now) AND (j.locked_until IS NULL OR j.locked_until <= sqlc.arg(now))
) AS d
GROUP BY d.type
ORDER BY d.type;

-- name: CountDeadJobs :one
SELECT COUNT(*) FROM dead_jobs;

-- ListPendingJobs returns the jobs of the type @job_type (every type when empty) in the state
-- @state at @now (every state when empty; the states of ADR-0004 section 3: running while the
-- lease holds, otherwise queued before the first run and retrying after it), the earliest run_at
-- first, after the position (@after_run_at, @after_id); a NULL @after_id starts at the first.
-- name: ListPendingJobs :many
SELECT id, type, payload, idempotency_key, ordering_key, attempt, run_at, locked_by, locked_until, last_error, created_at
FROM jobs
WHERE (sqlc.arg(job_type)::text = '' OR type = sqlc.arg(job_type)::text)
  AND (sqlc.arg(state)::text = ''
    OR (sqlc.arg(state)::text = 'running' AND locked_until > sqlc.arg(now)::timestamptz)
    OR (sqlc.arg(state)::text = 'queued' AND (locked_until IS NULL OR locked_until <= sqlc.arg(now)::timestamptz) AND attempt = 0)
    OR (sqlc.arg(state)::text = 'retrying' AND (locked_until IS NULL OR locked_until <= sqlc.arg(now)::timestamptz) AND attempt > 0))
  AND (sqlc.narg(after_id)::uuid IS NULL
    OR run_at > sqlc.arg(after_run_at)::timestamptz
    OR (run_at = sqlc.arg(after_run_at)::timestamptz AND id > sqlc.narg(after_id)::uuid))
ORDER BY run_at, id
LIMIT sqlc.arg(batch_limit);

-- name: GetPendingJob :one
SELECT id, type, payload, idempotency_key, ordering_key, attempt, run_at, locked_by, locked_until, last_error, created_at
FROM jobs
WHERE id = $1;

-- CountJobsByState counts the jobs by type and by their state at @now, as ListPendingJobs
-- derives it.
-- name: CountJobsByState :many
SELECT type,
  CAST(CASE WHEN locked_until > sqlc.arg(now)::timestamptz THEN 'running' WHEN attempt = 0 THEN 'queued' ELSE 'retrying' END AS text) AS state,
  COUNT(*) AS jobs
FROM jobs
GROUP BY 1, 2
ORDER BY 1, 2;

-- name: CountDeadJobsByType :many
SELECT type, COUNT(*) AS jobs FROM dead_jobs GROUP BY type ORDER BY type;

-- name: InsertJobAttempt :exec
INSERT INTO job_attempts (job_id, attempt, job_type, outcome, error, worker, started_at, finished_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (job_id, attempt, finished_at) DO NOTHING;

-- ListJobAttempts returns the records of the job @job_id, the most recently finished first,
-- after the position (@after_finished_at, @after_attempt); an @after_attempt of 0 starts at the
-- first.
-- name: ListJobAttempts :many
SELECT job_id, attempt, job_type, outcome, error, worker, started_at, finished_at
FROM job_attempts
WHERE job_id = sqlc.arg(job_id)
  AND (sqlc.arg(after_attempt)::integer = 0
    OR finished_at < sqlc.arg(after_finished_at)::timestamptz
    OR (finished_at = sqlc.arg(after_finished_at)::timestamptz AND attempt < sqlc.arg(after_attempt)::integer))
ORDER BY finished_at DESC, attempt DESC
LIMIT sqlc.arg(batch_limit);

-- DeleteJobAttemptsBefore removes at most @batch_limit records that finished before
-- @finished_before, the oldest first.
-- name: DeleteJobAttemptsBefore :execrows
DELETE FROM job_attempts
WHERE (job_id, attempt, finished_at) IN (
  SELECT a.job_id, a.attempt, a.finished_at FROM job_attempts AS a
  WHERE a.finished_at < sqlc.arg(finished_before)::timestamptz
  ORDER BY a.finished_at LIMIT sqlc.arg(batch_limit)
);
