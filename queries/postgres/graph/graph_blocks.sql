-- SPDX-License-Identifier: AGPL-3.0-only

-- LockAccountPair takes a transaction-scoped advisory lock on a pair of accounts, so that
-- follows and blocks of one pair serialize under READ COMMITTED.
-- name: LockAccountPair :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(pair_key)::text, 0));

-- name: InsertBlock :exec
INSERT INTO blocks (id, uri, blocker_account_id, blocked_account_id, created_at) VALUES ($1, $2, $3, $4, $5);

-- name: InsertBlockRetraction :exec
INSERT INTO block_retractions (block_id, retracted_at) VALUES ($1, $2);

-- name: GetBlock :one
SELECT id, uri, blocker_account_id, blocked_account_id, created_at FROM blocks WHERE id = $1;

-- GetBlockByURI returns the block with an activity URI and its retraction, if any.
-- name: GetBlockByURI :one
SELECT b.id, b.uri, b.blocker_account_id, b.blocked_account_id, b.created_at, r.retracted_at
FROM blocks b
LEFT JOIN block_retractions r ON r.block_id = b.id
WHERE b.uri = $1;

-- name: GetBlockEdge :one
SELECT blocker_account_id, blocked_account_id, block_id
FROM block_edges WHERE blocker_account_id = $1 AND blocked_account_id = $2;

-- InsertBlockEdge inserts nothing when the pair already has an edge.
-- name: InsertBlockEdge :execrows
INSERT INTO block_edges (blocker_account_id, blocked_account_id, block_id) VALUES ($1, $2, $3)
ON CONFLICT (blocker_account_id, blocked_account_id) DO NOTHING;

-- name: DeleteBlockEdge :exec
DELETE FROM block_edges WHERE blocker_account_id = $1 AND blocked_account_id = $2 AND block_id = $3;

-- name: DeleteAllBlockEdges :exec
DELETE FROM block_edges;

-- name: ListBlockHistories :many
SELECT b.id, b.uri, b.blocker_account_id, b.blocked_account_id, b.created_at, r.retracted_at
FROM blocks b
LEFT JOIN block_retractions r ON r.block_id = b.id
ORDER BY b.id;

-- name: ListBlockEdges :many
SELECT blocker_account_id, blocked_account_id, block_id
FROM block_edges ORDER BY blocker_account_id, blocked_account_id;

-- ListBlockingPage pages the edges out of a blocker, newest block first; an empty before starts
-- at the newest.
-- name: ListBlockingPage :many
SELECT blocker_account_id, blocked_account_id, block_id
FROM block_edges
WHERE blocker_account_id = sqlc.arg(account_id)
  AND (sqlc.narg(before)::uuid IS NULL OR block_id < sqlc.narg(before)::uuid)
ORDER BY block_id DESC
LIMIT sqlc.arg(page_limit);

-- ListBlockersPage pages the edges into a blocked account in block order; an empty after starts
-- at the first.
-- name: ListBlockersPage :many
SELECT blocker_account_id, blocked_account_id, block_id
FROM block_edges
WHERE blocked_account_id = sqlc.arg(account_id)
  AND (sqlc.narg(after)::uuid IS NULL OR block_id > sqlc.narg(after)::uuid)
ORDER BY block_id
LIMIT sqlc.arg(page_limit);

-- name: UpsertMute :exec
INSERT INTO mutes (account_id, target_account_id, hide_notifications, expires_at, created_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (account_id, target_account_id) DO UPDATE SET
  hide_notifications = excluded.hide_notifications,
  expires_at = excluded.expires_at,
  created_at = excluded.created_at;

-- DeleteMute deletes the mute and reports, by the rows it deleted, whether there was one.
-- name: DeleteMute :execrows
DELETE FROM mutes WHERE account_id = $1 AND target_account_id = $2;

-- DeleteExpiredMutes deletes at most batch_limit mutes that have expired at now, the earliest
-- expired first, and returns them. The outer condition is checked again on each row it locks,
-- so that a mute renewed meanwhile stays.
-- name: DeleteExpiredMutes :many
DELETE FROM mutes
WHERE expires_at <= sqlc.arg(now)::timestamptz
  AND (account_id, target_account_id) IN (
    SELECT account_id, target_account_id FROM mutes
    WHERE expires_at <= sqlc.arg(now)::timestamptz
    ORDER BY expires_at
    LIMIT sqlc.arg(batch_limit)::integer
  )
RETURNING account_id, target_account_id, hide_notifications, expires_at, created_at;

-- GetActiveMute returns the mute unless it has expired at now.
-- name: GetActiveMute :one
SELECT account_id, target_account_id, hide_notifications, expires_at, created_at
FROM mutes
WHERE account_id = sqlc.arg(account_id) AND target_account_id = sqlc.arg(target_account_id)
  AND (expires_at IS NULL OR expires_at > sqlc.arg(now)::timestamptz);

-- ListActiveMutesPage pages the mutes of an account that have not expired at now, newest first
-- by (created_at, target_account_id); an empty before_target_account_id starts at the newest.
-- name: ListActiveMutesPage :many
SELECT account_id, target_account_id, hide_notifications, expires_at, created_at
FROM mutes
WHERE account_id = sqlc.arg(account_id)
  AND (expires_at IS NULL OR expires_at > sqlc.arg(now)::timestamptz)
  AND (sqlc.narg(before_target_account_id)::uuid IS NULL
    OR created_at < sqlc.arg(before_created_at)::timestamptz
    OR (created_at = sqlc.arg(before_created_at)::timestamptz AND target_account_id < sqlc.narg(before_target_account_id)::uuid))
ORDER BY created_at DESC, target_account_id DESC
LIMIT sqlc.arg(page_limit);

-- ListActiveMutersPage pages the mutes of a target that have not expired at now, by the
-- muting account; an empty after starts at the first.
-- name: ListActiveMutersPage :many
SELECT account_id, target_account_id, hide_notifications, expires_at, created_at
FROM mutes
WHERE target_account_id = sqlc.arg(target_account_id)
  AND (expires_at IS NULL OR expires_at > sqlc.arg(now)::timestamptz)
  AND (sqlc.narg(after)::uuid IS NULL OR account_id > sqlc.narg(after)::uuid)
ORDER BY account_id
LIMIT sqlc.arg(page_limit);

-- ListAllMutes returns every mute, expired ones included, ordered by account and target, as the
-- source of other modules' projections.
-- name: ListAllMutes :many
SELECT account_id, target_account_id, hide_notifications, expires_at, created_at
FROM mutes ORDER BY account_id, target_account_id;

-- Domain mutes (current value, FR-304).

-- InsertDomainMute inserts nothing when the account already mutes the domain.
-- name: InsertDomainMute :execrows
INSERT INTO account_domain_mutes (account_id, domain, created_at) VALUES ($1, $2, $3)
ON CONFLICT (account_id, domain) DO NOTHING;

-- DeleteDomainMute deletes the domain mute and reports, by the rows it deleted, whether there
-- was one.
-- name: DeleteDomainMute :execrows
DELETE FROM account_domain_mutes WHERE account_id = $1 AND domain = $2;

-- name: CountDomainMutes :one
SELECT COUNT(*) FROM account_domain_mutes WHERE account_id = $1;

-- MutesAnyDomain reports whether the account mutes one of the domains.
-- name: MutesAnyDomain :one
SELECT EXISTS (
  SELECT 1 FROM account_domain_mutes
  WHERE account_id = sqlc.arg(account_id) AND domain = ANY(sqlc.arg(domains)::text[])
);

-- ListMutedDomainsAmong returns those of domains that the account mutes, as MutesAnyDomain
-- tells whether there is one.
-- name: ListMutedDomainsAmong :many
SELECT domain FROM account_domain_mutes
WHERE account_id = sqlc.arg(account_id) AND domain = ANY(sqlc.arg(domains)::text[]);

-- ListDomainMutesPage pages the domain mutes of an account in the order of their domains; an
-- empty before_domain starts at the first.
-- name: ListDomainMutesPage :many
SELECT account_id, domain, created_at FROM account_domain_mutes
WHERE account_id = sqlc.arg(account_id) AND (sqlc.arg(before_domain)::text = '' OR domain > sqlc.arg(before_domain)::text)
ORDER BY domain
LIMIT sqlc.arg(page_limit);

-- ListAllDomainMutes returns every domain mute, ordered by account and domain, as the source of
-- other modules' projections.
-- name: ListAllDomainMutes :many
SELECT account_id, domain, created_at FROM account_domain_mutes ORDER BY account_id, domain;

-- LockAccountPairs is LockAccountPair of many pairs, in the order of their keys.
-- name: LockAccountPairs :exec
SELECT pg_advisory_xact_lock(hashtextextended(k, 0)) FROM unnest(sqlc.arg(pair_keys)::text[]) AS k ORDER BY k;

-- DomainMutersAmong returns the accounts among account_ids that mute any of domains, as
-- MutesAnyDomain checks one.
-- name: DomainMutersAmong :many
SELECT DISTINCT account_id FROM account_domain_mutes
WHERE account_id = ANY(sqlc.arg(account_ids)::uuid[]) AND domain = ANY(sqlc.arg(domains)::text[])
ORDER BY account_id;

-- The blocks and mutes of a page of a migration (the unnests of a select list advance together),
-- each as the statement of one above does for every row it names.

-- name: InsertBlocks :exec
INSERT INTO blocks (id, uri, blocker_account_id, blocked_account_id, created_at)
SELECT unnest(sqlc.arg(ids)::uuid[]), unnest(sqlc.arg(uris)::text[]), unnest(sqlc.arg(blocker_account_ids)::uuid[]),
  unnest(sqlc.arg(blocked_account_ids)::uuid[]), sqlc.arg(created_at)::timestamptz;

-- name: InsertBlockEdges :execrows
INSERT INTO block_edges (blocker_account_id, blocked_account_id, block_id)
SELECT unnest(sqlc.arg(blocker_account_ids)::uuid[]), unnest(sqlc.arg(blocked_account_ids)::uuid[]), unnest(sqlc.arg(block_ids)::uuid[])
ON CONFLICT (blocker_account_id, blocked_account_id) DO NOTHING;

-- name: UpsertMutes :exec
INSERT INTO mutes (account_id, target_account_id, hide_notifications, expires_at, created_at)
SELECT unnest(sqlc.arg(account_ids)::uuid[]), sqlc.arg(target_account_id)::uuid, unnest(sqlc.arg(hide_notifications)::boolean[]),
  NULLIF(unnest(sqlc.arg(expires_ats)::text[]), '')::timestamptz, sqlc.arg(created_at)::timestamptz
ON CONFLICT (account_id, target_account_id) DO UPDATE SET
  hide_notifications = excluded.hide_notifications,
  expires_at = excluded.expires_at,
  created_at = excluded.created_at;

-- ListBlockHistoriesPage is a page of ListBlockHistories; an empty after starts at the first.
-- name: ListBlockHistoriesPage :many
SELECT b.id, b.uri, b.blocker_account_id, b.blocked_account_id, b.created_at, r.retracted_at
FROM blocks b
LEFT JOIN block_retractions r ON r.block_id = b.id
WHERE (sqlc.narg(after)::uuid IS NULL OR b.id > sqlc.narg(after)::uuid)
ORDER BY b.id
LIMIT sqlc.arg(page_limit);

-- GetBlocksVersion returns the 16 blocks recorded last and the 16 retracted last, '' for none: more
-- than one, since transactions that run at once may commit out of the order of their times.
-- name: GetBlocksVersion :one
SELECT COALESCE((SELECT string_agg(b.id::text, ',' ORDER BY b.id DESC) FROM (SELECT id FROM blocks ORDER BY id DESC LIMIT 16) b), '')::text AS newest_blocks,
  COALESCE((SELECT string_agg(r.block_id::text, ',' ORDER BY r.retracted_at DESC, r.block_id DESC) FROM (SELECT block_id, retracted_at FROM block_retractions ORDER BY retracted_at DESC, block_id DESC LIMIT 16) r), '')::text AS newest_retractions;

-- ListBlocksBetween returns the blocks in force of an account of blockers on an account of blocked.
-- name: ListBlocksBetween :many
SELECT blocker_account_id, blocked_account_id, block_id FROM block_edges
WHERE blocker_account_id = ANY(sqlc.arg(blockers)::uuid[]) AND blocked_account_id = ANY(sqlc.arg(blocked)::uuid[])
ORDER BY blocked_account_id, blocker_account_id;
