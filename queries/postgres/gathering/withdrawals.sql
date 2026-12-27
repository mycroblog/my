-- SPDX-License-Identifier: AGPL-3.0-only

-- The attendances that a block with an organizer ends (ADR-0161 section 18).

-- ListUpcomingGatheringIDs returns at most row_limit events, in ID order after the event after_id
-- ('' for the first), that were not canceled and have not started at now, an unscheduled one
-- included.
-- name: ListUpcomingGatheringIDs :many
SELECT h.gathering_id FROM gathering_heads h
WHERE (h.state = 'unscheduled' OR (h.state = 'scheduled' AND h.starts_at > sqlc.arg(now))) AND h.gathering_id::text > sqlc.arg(after_id)::text
ORDER BY h.gathering_id::text
LIMIT sqlc.arg(row_limit);

-- ListHostedUpcomingGatheringIDs is ListUpcomingGatheringIDs of the events that one of account_ids
-- organizes or co-organizes.
-- name: ListHostedUpcomingGatheringIDs :many
SELECT h.gathering_id FROM gathering_heads h
WHERE h.gathering_id IN (
    SELECT g.id FROM gatherings g WHERE g.organizer_account_id = ANY(sqlc.arg(account_ids)::uuid[])
    UNION
    SELECT c.gathering_id FROM gathering_coorganizers c WHERE c.account_id = ANY(sqlc.arg(account_ids)::uuid[])
  )
  AND (h.state = 'unscheduled' OR (h.state = 'scheduled' AND h.starts_at > sqlc.arg(now))) AND h.gathering_id::text > sqlc.arg(after_id)::text
ORDER BY h.gathering_id::text
LIMIT sqlc.arg(row_limit);

-- ListGatheringRespondents returns the accounts after an ID (or from the first with '') that
-- answered an event, whatever the answer, or a candidate of its date poll, a withdrawn one included,
-- each once, in the order of their IDs.
-- name: ListGatheringRespondents :many
SELECT x.account_id::text AS account_id FROM (
  SELECT a.account_id AS account_id FROM gathering_attendees a WHERE a.gathering_id = sqlc.arg(gathering_id)
  UNION
  SELECT o.account_id AS account_id FROM gathering_votes o WHERE o.gathering_id = sqlc.arg(gathering_id)
) x
WHERE x.account_id::text > sqlc.arg(after_id)::text
ORDER BY x.account_id::text
LIMIT sqlc.arg(row_limit);

-- DeleteGatheringVotesOf deletes the answers of an account to the candidates of an event.
-- name: DeleteGatheringVotesOf :execrows
DELETE FROM gathering_votes WHERE gathering_id = sqlc.arg(gathering_id) AND account_id = sqlc.arg(account_id);

-- ListGatheringTitles returns the titles of gathering_ids since each was given, the oldest
-- first within an event.
-- name: ListGatheringTitles :many
SELECT gathering_id, title, revised_at FROM gathering_revisions
WHERE gathering_id = ANY(sqlc.arg(gathering_ids)::uuid[])
ORDER BY gathering_id, id;
