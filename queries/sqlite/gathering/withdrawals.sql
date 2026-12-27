-- SPDX-License-Identifier: AGPL-3.0-only

-- The attendances that a block with an organizer ends (ADR-0161 section 18).

-- ListUpcomingGatheringIDs returns at most row_limit events, in ID order after the event after_id
-- ('' for the first), that were not canceled and have not started at now, an unscheduled one
-- included.
-- name: ListUpcomingGatheringIDs :many
SELECT h.gathering_id FROM gathering_heads h
WHERE (h.state = 'unscheduled' OR (h.state = 'scheduled' AND h.starts_at > sqlc.arg(now))) AND h.gathering_id > CAST(sqlc.arg(after_id) AS TEXT)
ORDER BY h.gathering_id
LIMIT sqlc.arg(row_limit);

-- ListHostedUpcomingGatheringIDs is ListUpcomingGatheringIDs of the events that one of account_ids, a JSON array,
-- organizes or co-organizes.
-- name: ListHostedUpcomingGatheringIDs :many
SELECT h.gathering_id FROM gathering_heads h
WHERE h.gathering_id IN (
    SELECT g.id FROM gatherings g WHERE g.organizer_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT)))
    UNION
    SELECT c.gathering_id FROM gathering_coorganizers c WHERE c.account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT)))
  )
  AND (h.state = 'unscheduled' OR (h.state = 'scheduled' AND h.starts_at > sqlc.arg(now))) AND h.gathering_id > CAST(sqlc.arg(after_id) AS TEXT)
ORDER BY h.gathering_id
LIMIT sqlc.arg(row_limit);

-- ListGatheringRespondents returns the accounts after an ID (or from the first with '') that
-- answered an event, whatever the answer, or a candidate of its date poll, a withdrawn one included,
-- each once, in the order of their IDs.
-- name: ListGatheringRespondents :many
SELECT CAST(x.account_id AS TEXT) AS account_id FROM (
  SELECT a.account_id AS account_id FROM gathering_attendees a WHERE a.gathering_id = sqlc.arg(gathering_id)
  UNION
  SELECT o.account_id AS account_id FROM gathering_votes o WHERE o.gathering_id = sqlc.arg(gathering_id)
) x
WHERE x.account_id > CAST(sqlc.arg(after_id) AS TEXT)
ORDER BY x.account_id
LIMIT sqlc.arg(row_limit);

-- DeleteGatheringVotesOf deletes the answers of an account to the candidates of an event.
-- name: DeleteGatheringVotesOf :execrows
DELETE FROM gathering_votes WHERE gathering_id = sqlc.arg(gathering_id) AND account_id = sqlc.arg(account_id);

-- ListGatheringTitles returns the titles of gathering_ids, a JSON array, since each was given, the oldest
-- first within an event.
-- name: ListGatheringTitles :many
SELECT gathering_id, title, revised_at FROM gathering_revisions
WHERE gathering_id IN (SELECT value FROM json_each(CAST(sqlc.arg(gathering_ids) AS TEXT)))
ORDER BY gathering_id, id;
