-- SPDX-License-Identifier: AGPL-3.0-only

-- The events of the local users (ADR-0161 section 13).

-- name: InsertGathering :exec
INSERT INTO gatherings (id, organizer_account_id, created_at) VALUES ($1, $2, $3);

-- name: InsertGatheringRevision :exec
INSERT INTO gathering_revisions (id, gathering_id, title, description, visibility, time_zone, place_disclosure, capacity, board_writers, attendee_approval, revised_by_account_id, revised_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: InsertGatheringRevisionPlace :exec
INSERT INTO gathering_revision_places (revision_id, position, kind, name, address, url, speakers) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: InsertGatheringScheduleConfirmation :exec
INSERT INTO gathering_schedule_confirmations (id, gathering_id, starts_at, ends_at, confirmed_by_account_id, confirmed_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertGatheringInvitation :execrows
INSERT INTO gathering_invitations (id, gathering_id, invitee_account_id, invited_by_account_id, invited_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (gathering_id, invitee_account_id) DO NOTHING;

-- name: InsertGatheringInvitationRevocation :execrows
INSERT INTO gathering_invitation_revocations (invitation_id, revoked_by_account_id, revoked_at) VALUES ($1, $2, $3)
ON CONFLICT (invitation_id) DO NOTHING;

-- name: InsertGatheringRSVP :exec
INSERT INTO gathering_rsvps (id, gathering_id, account_id, answer, answered_at) VALUES ($1, $2, $3, $4, $5);

-- name: InsertGatheringRSVPApproval :exec
INSERT INTO gathering_rsvp_approvals (id, gathering_id, account_id, change, changed_by_account_id, changed_at) VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertGatheringCoorganizerChange :exec
INSERT INTO gathering_coorganizer_changes (id, gathering_id, account_id, change, changed_at) VALUES ($1, $2, $3, $4, $5);

-- name: InsertGatheringCancellation :execrows
INSERT INTO gathering_cancellations (gathering_id, reason, canceled_by_account_id, note, canceled_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (gathering_id) DO NOTHING;

-- GetGathering returns an event with its head, its current revision and date ('' and the zero
-- time, or the creation on PostgreSQL, for an unscheduled event), its cancellation (NULL columns
-- for none), and how many revisions it has.
-- name: GetGathering :one
SELECT g.id, g.organizer_account_id, g.created_at,
  h.revision_id, COALESCE(h.confirmation_id::text, '')::text AS confirmation_id, h.state, h.starts_at, h.ends_at, h.going_count,
  v.title, v.description, v.visibility, v.time_zone, v.place_disclosure, v.capacity, v.board_writers, v.attendee_approval, v.revised_by_account_id, v.revised_at,
  COALESCE(c.confirmed_by_account_id::text, '')::text AS confirmed_by_account_id, COALESCE(c.confirmed_at, g.created_at)::timestamptz AS confirmed_at,
  x.reason AS cancel_reason, x.canceled_by_account_id, x.note AS cancel_note, x.canceled_at,
  (SELECT COUNT(*) FROM gathering_revisions n WHERE n.gathering_id = g.id) AS revision_count
FROM gatherings g
JOIN gathering_heads h ON h.gathering_id = g.id
JOIN gathering_revisions v ON v.id = h.revision_id
LEFT JOIN gathering_schedule_confirmations c ON c.id = h.confirmation_id
LEFT JOIN gathering_cancellations x ON x.gathering_id = g.id
WHERE g.id = $1;

-- ListGatheringsByIDs returns the events of gathering_ids as GetGathering returns one.
-- name: ListGatheringsByIDs :many
SELECT g.id, g.organizer_account_id, g.created_at,
  h.revision_id, COALESCE(h.confirmation_id::text, '')::text AS confirmation_id, h.state, h.starts_at, h.ends_at, h.going_count,
  v.title, v.description, v.visibility, v.time_zone, v.place_disclosure, v.capacity, v.board_writers, v.attendee_approval, v.revised_by_account_id, v.revised_at,
  COALESCE(c.confirmed_by_account_id::text, '')::text AS confirmed_by_account_id, COALESCE(c.confirmed_at, g.created_at)::timestamptz AS confirmed_at,
  x.reason AS cancel_reason, x.canceled_by_account_id, x.note AS cancel_note, x.canceled_at,
  (SELECT COUNT(*) FROM gathering_revisions n WHERE n.gathering_id = g.id) AS revision_count
FROM gatherings g
JOIN gathering_heads h ON h.gathering_id = g.id
JOIN gathering_revisions v ON v.id = h.revision_id
LEFT JOIN gathering_schedule_confirmations c ON c.id = h.confirmation_id
LEFT JOIN gathering_cancellations x ON x.gathering_id = g.id
WHERE g.id = ANY(sqlc.arg(gathering_ids)::uuid[])
ORDER BY g.id;

-- ListUpcomingGatherings returns at most row_limit events that are scheduled or unscheduled and
-- have not ended at now (an unscheduled event by the span of its candidates), by the nearest start first and then by ID, after the position (after_starts_at, after_id)
-- unless after_id is ''; the columns are those of GetGathering.
-- name: ListUpcomingGatherings :many
SELECT g.id, g.organizer_account_id, g.created_at,
  h.revision_id, COALESCE(h.confirmation_id::text, '')::text AS confirmation_id, h.state, h.starts_at, h.ends_at, h.going_count,
  v.title, v.description, v.visibility, v.time_zone, v.place_disclosure, v.capacity, v.board_writers, v.attendee_approval, v.revised_by_account_id, v.revised_at,
  COALESCE(c.confirmed_by_account_id::text, '')::text AS confirmed_by_account_id, COALESCE(c.confirmed_at, g.created_at)::timestamptz AS confirmed_at,
  x.reason AS cancel_reason, x.canceled_by_account_id, x.note AS cancel_note, x.canceled_at,
  (SELECT COUNT(*) FROM gathering_revisions n WHERE n.gathering_id = g.id) AS revision_count
FROM gathering_heads h
JOIN gatherings g ON g.id = h.gathering_id
JOIN gathering_revisions v ON v.id = h.revision_id
LEFT JOIN gathering_schedule_confirmations c ON c.id = h.confirmation_id
LEFT JOIN gathering_cancellations x ON x.gathering_id = g.id
WHERE h.state IN ('unscheduled', 'scheduled') AND h.ends_at > sqlc.arg(now)::timestamptz
  AND (sqlc.arg(after_id)::text = '' OR h.starts_at > sqlc.arg(after_starts_at)::timestamptz
    OR (h.starts_at = sqlc.arg(after_starts_at)::timestamptz AND h.gathering_id::text > sqlc.arg(after_id)::text))
ORDER BY h.starts_at, h.gathering_id
LIMIT sqlc.arg(row_limit);

-- ListEndedGatherings returns at most row_limit events that are scheduled and have ended at now, the
-- latest start first and then by ID, before the position (before_starts_at, before_id) unless
-- before_id is '', and only those that organizer_id organizes unless it is ''; the columns are those
-- of GetGathering.
-- name: ListEndedGatherings :many
SELECT g.id, g.organizer_account_id, g.created_at,
  h.revision_id, COALESCE(h.confirmation_id::text, '')::text AS confirmation_id, h.state, h.starts_at, h.ends_at, h.going_count,
  v.title, v.description, v.visibility, v.time_zone, v.place_disclosure, v.capacity, v.board_writers, v.attendee_approval, v.revised_by_account_id, v.revised_at,
  COALESCE(c.confirmed_by_account_id::text, '')::text AS confirmed_by_account_id, COALESCE(c.confirmed_at, g.created_at)::timestamptz AS confirmed_at,
  x.reason AS cancel_reason, x.canceled_by_account_id, x.note AS cancel_note, x.canceled_at,
  (SELECT COUNT(*) FROM gathering_revisions n WHERE n.gathering_id = g.id) AS revision_count
FROM gathering_heads h
JOIN gatherings g ON g.id = h.gathering_id
JOIN gathering_revisions v ON v.id = h.revision_id
LEFT JOIN gathering_schedule_confirmations c ON c.id = h.confirmation_id
LEFT JOIN gathering_cancellations x ON x.gathering_id = g.id
WHERE h.state = 'scheduled' AND h.ends_at <= sqlc.arg(now)::timestamptz
  AND (sqlc.arg(organizer_id)::text = '' OR h.organizer_account_id::text = sqlc.arg(organizer_id)::text)
  AND (sqlc.arg(before_id)::text = '' OR h.starts_at < sqlc.arg(before_starts_at)::timestamptz
    OR (h.starts_at = sqlc.arg(before_starts_at)::timestamptz AND h.gathering_id::text < sqlc.arg(before_id)::text))
ORDER BY h.starts_at DESC, h.gathering_id DESC
LIMIT sqlc.arg(row_limit);

-- ListGatheringRevisionPlaces returns the places of revision_ids.
-- name: ListGatheringRevisionPlaces :many
SELECT revision_id, position, kind, name, address, url, speakers FROM gathering_revision_places
WHERE revision_id = ANY(sqlc.arg(revision_ids)::uuid[])
ORDER BY revision_id, position;

-- ListGatheringCoorganizers returns the co-organizers of gathering_ids, in the order
-- of their nominations.
-- name: ListGatheringCoorganizers :many
SELECT gathering_id, account_id, change_id FROM gathering_coorganizers
WHERE gathering_id = ANY(sqlc.arg(gathering_ids)::uuid[])
ORDER BY gathering_id, change_id;

-- name: GetGatheringAttendee :one
SELECT gathering_id, account_id, rsvp_id, answer, approved FROM gathering_attendees WHERE gathering_id = $1 AND account_id = $2;

-- ListGatheringAttendees returns the attendees of an event who answer going or maybe, in the order
-- of their answers, after the answer of an ID (or from the first with '').
-- name: ListGatheringAttendees :many
SELECT gathering_id, account_id, rsvp_id, answer, approved FROM gathering_attendees
WHERE gathering_id = sqlc.arg(gathering_id) AND answer IN ('going', 'maybe') AND rsvp_id::text > sqlc.arg(after_id)::text
ORDER BY rsvp_id
LIMIT sqlc.arg(row_limit);

-- ListApprovableGatheringAttendees returns the accounts of the attendees of an event who answer
-- going or maybe, are not approved, and whose newest approval change is not a revocation, in the
-- order of their answers; only account_id unless it is empty.
-- name: ListApprovableGatheringAttendees :many
SELECT t.account_id FROM gathering_attendees t
WHERE t.gathering_id = sqlc.arg(gathering_id) AND t.answer IN ('going', 'maybe') AND NOT t.approved
  AND (sqlc.arg(account_id)::text = '' OR t.account_id::text = sqlc.arg(account_id)::text)
  AND NOT EXISTS (
    SELECT 1 FROM gathering_rsvp_approvals a
    WHERE a.id = (
      SELECT a2.id FROM gathering_rsvp_approvals a2 WHERE a2.gathering_id = t.gathering_id AND a2.account_id = t.account_id ORDER BY a2.id DESC LIMIT 1
    ) AND a.change = 'revoked'
  )
ORDER BY t.rsvp_id;

-- GetGatheringInvitation returns the invitation of an account to an event and whether it was
-- revoked.
-- name: GetGatheringInvitation :one
SELECT i.id, i.gathering_id, i.invitee_account_id, i.invited_by_account_id, i.invited_at,
  EXISTS (SELECT 1 FROM gathering_invitation_revocations x WHERE x.invitation_id = i.id) AS revoked
FROM gathering_invitations i
WHERE i.gathering_id = $1 AND i.invitee_account_id = $2;

-- ListGatheringInvitations returns the invitations of an event that were not revoked, after the
-- invitation of an ID (or from the first with ''), in the order they were made.
-- name: ListGatheringInvitations :many
SELECT i.id, i.gathering_id, i.invitee_account_id, i.invited_by_account_id, i.invited_at
FROM gathering_invitations i
WHERE i.gathering_id = sqlc.arg(gathering_id) AND i.id::text > sqlc.arg(after_id)::text
  AND NOT EXISTS (SELECT 1 FROM gathering_invitation_revocations x WHERE x.invitation_id = i.id)
ORDER BY i.id
LIMIT sqlc.arg(row_limit);

-- ListGatheringViewerFacts returns, for each event of gathering_ids, whether the account has an
-- invitation that was not revoked, its answer ('' for none), whether its answer is approved, and
-- whether it voted in the event's date poll.
-- name: ListGatheringViewerFacts :many
SELECT v.gathering_id::uuid AS gathering_id,
  EXISTS (SELECT 1 FROM gathering_invitations i WHERE i.gathering_id = v.gathering_id AND i.invitee_account_id = sqlc.arg(account_id)::uuid
    AND NOT EXISTS (SELECT 1 FROM gathering_invitation_revocations x WHERE x.invitation_id = i.id)) AS invited,
  COALESCE((SELECT a.answer FROM gathering_attendees a WHERE a.gathering_id = v.gathering_id AND a.account_id = sqlc.arg(account_id)::uuid), '')::text AS answer,
  COALESCE((SELECT a.approved FROM gathering_attendees a WHERE a.gathering_id = v.gathering_id AND a.account_id = sqlc.arg(account_id)::uuid), false)::boolean AS approved,
  EXISTS (SELECT 1 FROM gathering_votes o WHERE o.gathering_id = v.gathering_id AND o.account_id = sqlc.arg(account_id)::uuid) AS voted
FROM (SELECT unnest(sqlc.arg(gathering_ids)::uuid[]) AS gathering_id) v;

-- ListGatheringRevisionsToErase returns at most row_limit revisions that an account wrote and whose
-- title, description, or places the erasure has not removed yet.
-- name: ListGatheringRevisionsToErase :many
SELECT v.id FROM gathering_revisions v
WHERE v.revised_by_account_id = sqlc.arg(account_id)
  AND (v.title <> '' OR v.description <> '' OR EXISTS (SELECT 1 FROM gathering_revision_places p WHERE p.revision_id = v.id))
ORDER BY v.id
LIMIT sqlc.arg(row_limit);

-- name: EraseGatheringRevision :exec
UPDATE gathering_revisions SET title = '', description = '' WHERE id = $1;

-- name: DeleteGatheringRevisionPlaces :exec
DELETE FROM gathering_revision_places WHERE revision_id = $1;

-- Projections ---------------------------------------------------------------------------------
-- The rules of gathering_heads, gathering_attendees, and gathering_coorganizers. The refreshes of
-- one event or one account and the rebuild state the same rules. gathering_heads counts the
-- attendees, so the attendees are derived first.

-- name: DeleteGatheringHead :exec
DELETE FROM gathering_heads WHERE gathering_id = $1;

-- InsertGatheringHead derives the head of an event: its newest revision and confirmation,
-- canceled when it has a cancellation, unscheduled without a confirmation (its times then span
-- the candidates that were not withdrawn), and its attendees who answer going.
-- name: InsertGatheringHead :exec
INSERT INTO gathering_heads (gathering_id, organizer_account_id, revision_id, confirmation_id, state, starts_at, ends_at, going_count)
SELECT g.id, g.organizer_account_id,
  (SELECT v.id FROM gathering_revisions v WHERE v.gathering_id = g.id ORDER BY v.id DESC LIMIT 1),
  c.id,
  CASE WHEN EXISTS (SELECT 1 FROM gathering_cancellations x WHERE x.gathering_id = g.id) THEN 'canceled'
    WHEN c.id IS NULL THEN 'unscheduled' ELSE 'scheduled' END,
  COALESCE(c.starts_at, (SELECT MIN(k.starts_at) FROM gathering_candidates k WHERE k.gathering_id = g.id AND NOT EXISTS (SELECT 1 FROM gathering_candidate_withdrawals w WHERE w.candidate_id = k.id))),
  COALESCE(c.ends_at, (SELECT MAX(k.ends_at) FROM gathering_candidates k WHERE k.gathering_id = g.id AND NOT EXISTS (SELECT 1 FROM gathering_candidate_withdrawals w WHERE w.candidate_id = k.id))),
  (SELECT COUNT(*) FROM gathering_attendees a WHERE a.gathering_id = g.id AND a.answer = 'going')
FROM gatherings g
LEFT JOIN gathering_schedule_confirmations c ON c.id = (
  SELECT c2.id FROM gathering_schedule_confirmations c2 WHERE c2.gathering_id = g.id ORDER BY c2.id DESC LIMIT 1
)
WHERE g.id = $1;

-- name: DeleteAllGatheringHeads :exec
DELETE FROM gathering_heads;

-- name: RebuildGatheringHeads :exec
INSERT INTO gathering_heads (gathering_id, organizer_account_id, revision_id, confirmation_id, state, starts_at, ends_at, going_count)
SELECT g.id, g.organizer_account_id,
  (SELECT v.id FROM gathering_revisions v WHERE v.gathering_id = g.id ORDER BY v.id DESC LIMIT 1),
  c.id,
  CASE WHEN EXISTS (SELECT 1 FROM gathering_cancellations x WHERE x.gathering_id = g.id) THEN 'canceled'
    WHEN c.id IS NULL THEN 'unscheduled' ELSE 'scheduled' END,
  COALESCE(c.starts_at, (SELECT MIN(k.starts_at) FROM gathering_candidates k WHERE k.gathering_id = g.id AND NOT EXISTS (SELECT 1 FROM gathering_candidate_withdrawals w WHERE w.candidate_id = k.id))),
  COALESCE(c.ends_at, (SELECT MAX(k.ends_at) FROM gathering_candidates k WHERE k.gathering_id = g.id AND NOT EXISTS (SELECT 1 FROM gathering_candidate_withdrawals w WHERE w.candidate_id = k.id))),
  (SELECT COUNT(*) FROM gathering_attendees a WHERE a.gathering_id = g.id AND a.answer = 'going')
FROM gatherings g
LEFT JOIN gathering_schedule_confirmations c ON c.id = (
  SELECT c2.id FROM gathering_schedule_confirmations c2 WHERE c2.gathering_id = g.id ORDER BY c2.id DESC LIMIT 1
);

-- name: DeleteGatheringAttendee :exec
DELETE FROM gathering_attendees WHERE gathering_id = $1 AND account_id = $2;

-- InsertGatheringAttendee derives the attendee row of an account of an event from its newest
-- answer: approved when the answer is not declined and the newest approval change of the account
-- is an approval that no answer of declined and no withdrawal followed. An account whose newest answer
-- was withdrawn has no row.
-- name: InsertGatheringAttendee :exec
INSERT INTO gathering_attendees (gathering_id, account_id, rsvp_id, answer, approved)
SELECT r.gathering_id, r.account_id, r.id, r.answer,
  (r.answer <> 'declined' AND EXISTS (
    SELECT 1 FROM gathering_rsvp_approvals a
    WHERE a.id = (
      SELECT a2.id FROM gathering_rsvp_approvals a2 WHERE a2.gathering_id = r.gathering_id AND a2.account_id = r.account_id ORDER BY a2.id DESC LIMIT 1
    ) AND a.change = 'approved'
      AND NOT EXISTS (
        SELECT 1 FROM gathering_rsvps d WHERE d.gathering_id = r.gathering_id AND d.account_id = r.account_id AND d.answer IN ('declined', 'withdrawn') AND d.id > a.id
      )
  ))
FROM gathering_rsvps r
WHERE r.gathering_id = sqlc.arg(gathering_id) AND r.account_id = sqlc.arg(account_id)
  AND r.id = (SELECT r2.id FROM gathering_rsvps r2 WHERE r2.gathering_id = r.gathering_id AND r2.account_id = r.account_id ORDER BY r2.id DESC LIMIT 1)
  AND r.answer <> 'withdrawn';

-- name: DeleteAllGatheringAttendees :exec
DELETE FROM gathering_attendees;

-- name: RebuildGatheringAttendees :exec
INSERT INTO gathering_attendees (gathering_id, account_id, rsvp_id, answer, approved)
SELECT r.gathering_id, r.account_id, r.id, r.answer,
  (r.answer <> 'declined' AND EXISTS (
    SELECT 1 FROM gathering_rsvp_approvals a
    WHERE a.id = (
      SELECT a2.id FROM gathering_rsvp_approvals a2 WHERE a2.gathering_id = r.gathering_id AND a2.account_id = r.account_id ORDER BY a2.id DESC LIMIT 1
    ) AND a.change = 'approved'
      AND NOT EXISTS (
        SELECT 1 FROM gathering_rsvps d WHERE d.gathering_id = r.gathering_id AND d.account_id = r.account_id AND d.answer IN ('declined', 'withdrawn') AND d.id > a.id
      )
  ))
FROM gathering_rsvps r
WHERE r.id = (SELECT r2.id FROM gathering_rsvps r2 WHERE r2.gathering_id = r.gathering_id AND r2.account_id = r.account_id ORDER BY r2.id DESC LIMIT 1)
  AND r.answer <> 'withdrawn';

-- name: DeleteGatheringCoorganizers :exec
DELETE FROM gathering_coorganizers WHERE gathering_id = $1;

-- InsertGatheringCoorganizers derives the co-organizers of an event: the accounts whose newest
-- co-organizer change is an assignment, with that change.
-- name: InsertGatheringCoorganizers :exec
INSERT INTO gathering_coorganizers (gathering_id, account_id, change_id)
SELECT c.gathering_id, c.account_id, c.id FROM gathering_coorganizer_changes c
WHERE c.gathering_id = $1 AND c.change = 'assigned'
  AND c.id = (
    SELECT c2.id FROM gathering_coorganizer_changes c2 WHERE c2.gathering_id = c.gathering_id AND c2.account_id = c.account_id ORDER BY c2.id DESC LIMIT 1
  );

-- name: DeleteAllGatheringCoorganizers :exec
DELETE FROM gathering_coorganizers;

-- name: RebuildGatheringCoorganizers :exec
INSERT INTO gathering_coorganizers (gathering_id, account_id, change_id)
SELECT c.gathering_id, c.account_id, c.id FROM gathering_coorganizer_changes c
WHERE c.change = 'assigned'
  AND c.id = (
    SELECT c2.id FROM gathering_coorganizer_changes c2 WHERE c2.gathering_id = c.gathering_id AND c2.account_id = c.account_id ORDER BY c2.id DESC LIMIT 1
  );

-- LockGathering takes a transaction-scoped advisory lock on a key of the gathering module (an
-- event), so that the commands of one event serialize under READ COMMITTED.
-- name: LockGathering :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(lock_key)::text, 0));
