-- SPDX-License-Identifier: AGPL-3.0-only

-- name: InsertFollow :exec
INSERT INTO follows (id, uri, follower_account_id, followee_account_id, requested_at) VALUES (?, ?, ?, ?, ?);

-- name: InsertFollowAcceptance :exec
INSERT INTO follow_acceptances (follow_id, accepted_by, activity_uri, accepted_at) VALUES (?, ?, ?, ?);

-- name: InsertFollowRejection :exec
INSERT INTO follow_rejections (follow_id, rejected_by, activity_uri, rejected_at) VALUES (?, ?, ?, ?);

-- name: InsertFollowTermination :exec
INSERT INTO follow_terminations (follow_id, reason, terminated_at) VALUES (?, ?, ?);

-- name: UpsertFollowPreferences :exec
INSERT INTO follow_preferences (follow_id, show_boosts) VALUES (?, ?)
ON CONFLICT (follow_id) DO UPDATE SET show_boosts = excluded.show_boosts;

-- name: GetFollow :one
SELECT id, uri, follower_account_id, followee_account_id, requested_at FROM follows WHERE id = ?;

-- name: GetFollowByURI :one
SELECT id, uri, follower_account_id, followee_account_id, requested_at FROM follows WHERE uri = ?;

-- name: GetFollowPreferences :one
SELECT follow_id, show_boosts FROM follow_preferences WHERE follow_id = ?;

-- name: GetFollowEdge :one
SELECT follower_account_id, followee_account_id, follow_id, state, since
FROM follow_edges WHERE follower_account_id = ? AND followee_account_id = ?;

-- InsertFollowEdge inserts nothing when the pair already has an edge.
-- name: InsertFollowEdge :execrows
INSERT INTO follow_edges (follower_account_id, followee_account_id, follow_id, state, since) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (follower_account_id, followee_account_id) DO NOTHING;

-- UpdateFollowEdge and DeleteFollowEdge change the edge only in the state that the command read,
-- so that a projector learns from the rows affected that a concurrent transaction changed it.
-- name: UpdateFollowEdge :execrows
UPDATE follow_edges SET state = sqlc.arg(state), since = sqlc.arg(since)
WHERE follower_account_id = sqlc.arg(follower_account_id) AND followee_account_id = sqlc.arg(followee_account_id)
  AND follow_id = sqlc.arg(follow_id) AND state = sqlc.arg(from_state);

-- name: DeleteFollowEdge :execrows
DELETE FROM follow_edges WHERE follower_account_id = ? AND followee_account_id = ? AND follow_id = ? AND state = ?;

-- name: DeleteAllFollowEdges :exec
DELETE FROM follow_edges;

-- AddToFollowCounters adds to an existing row; a new row goes through AddFollowCounters, whose
-- values must satisfy the CHECK constraints before ON CONFLICT applies.
-- name: AddToFollowCounters :execrows
UPDATE follow_counters SET followers_count = followers_count + ?2, following_count = following_count + ?3
WHERE account_id = ?1;

-- name: AddFollowCounters :exec
INSERT INTO follow_counters (account_id, followers_count, following_count) VALUES (?, ?, ?)
ON CONFLICT (account_id) DO UPDATE SET
  followers_count = follow_counters.followers_count + excluded.followers_count,
  following_count = follow_counters.following_count + excluded.following_count;

-- name: DeleteZeroFollowCounters :exec
DELETE FROM follow_counters WHERE account_id = ? AND followers_count = 0 AND following_count = 0;

-- name: UpsertFollowCounters :exec
INSERT INTO follow_counters (account_id, followers_count, following_count) VALUES (?, ?, ?)
ON CONFLICT (account_id) DO UPDATE SET
  followers_count = excluded.followers_count,
  following_count = excluded.following_count;

-- name: DeleteAllFollowCounters :exec
DELETE FROM follow_counters;

-- name: ListFollowHistories :many
SELECT
  f.id, f.uri, f.follower_account_id, f.followee_account_id, f.requested_at,
  a.accepted_by, a.activity_uri AS acceptance_activity_uri, a.accepted_at,
  r.rejected_by, r.activity_uri AS rejection_activity_uri, r.rejected_at,
  t.reason AS termination_reason, t.terminated_at
FROM follows f
LEFT JOIN follow_acceptances a ON a.follow_id = f.id
LEFT JOIN follow_rejections r ON r.follow_id = f.id
LEFT JOIN follow_terminations t ON t.follow_id = f.id
ORDER BY f.id;

-- name: ListFollowEdges :many
SELECT follower_account_id, followee_account_id, follow_id, state, since
FROM follow_edges ORDER BY follower_account_id, followee_account_id;

-- ListFollowEdgesOf returns the edges into and out of an account, pending and active, ordered
-- by follower and followee.
-- name: ListFollowEdgesOf :many
SELECT follower_account_id, followee_account_id, follow_id, state, since
FROM follow_edges WHERE follower_account_id = sqlc.arg(account_id) OR followee_account_id = sqlc.arg(account_id)
ORDER BY follower_account_id, followee_account_id;

-- name: ListFollowCounters :many
SELECT account_id, followers_count, following_count FROM follow_counters ORDER BY account_id;

-- name: GetFollowCounters :one
SELECT account_id, followers_count, following_count FROM follow_counters WHERE account_id = ?;

-- CountFollowersInState counts the edges into an account in one state.
-- name: CountFollowersInState :one
SELECT count(*) FROM follow_edges
WHERE followee_account_id = sqlc.arg(account_id) AND state = sqlc.arg(state);

-- ListFolloweesAmong returns the accounts among account_ids (a JSON array) with an edge into them
-- in one state, each once: those of a batch with an active follower (FolloweesAmong).
-- name: ListFolloweesAmong :many
SELECT DISTINCT followee_account_id FROM follow_edges
WHERE followee_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT))) AND state = sqlc.arg(state)
ORDER BY followee_account_id;

-- ListFollowersPage pages the edges into an account in one state, newest follow first; an empty
-- before starts at the newest.
-- name: ListFollowersPage :many
SELECT follower_account_id, followee_account_id, follow_id, state, since
FROM follow_edges
WHERE followee_account_id = sqlc.arg(account_id) AND state = sqlc.arg(state)
  AND (CAST(sqlc.arg(before) AS TEXT) = '' OR follow_id < CAST(sqlc.arg(before) AS TEXT))
ORDER BY follow_id DESC
LIMIT sqlc.arg(page_limit);

-- ListFolloweeIDs returns the accounts that an account follows in one state, in ID order.
-- name: ListFolloweeIDs :many
SELECT followee_account_id FROM follow_edges
WHERE follower_account_id = sqlc.arg(account_id) AND state = sqlc.arg(state)
ORDER BY followee_account_id;

-- ListFollowingPage pages the edges out of an account in one state, newest follow first; an
-- empty before starts at the newest.
-- name: ListFollowingPage :many
SELECT follower_account_id, followee_account_id, follow_id, state, since
FROM follow_edges
WHERE follower_account_id = sqlc.arg(account_id) AND state = sqlc.arg(state)
  AND (CAST(sqlc.arg(before) AS TEXT) = '' OR follow_id < CAST(sqlc.arg(before) AS TEXT))
ORDER BY follow_id DESC
LIMIT sqlc.arg(page_limit);

-- InsertFollowResend inserts nothing when the URI is already recorded.
-- name: InsertFollowResend :execrows
INSERT INTO follow_resends (uri, follow_id, received_at) VALUES (?, ?, ?)
ON CONFLICT (uri) DO NOTHING;

-- name: GetFollowByResendURI :one
SELECT f.id, f.uri, f.follower_account_id, f.followee_account_id, f.requested_at
FROM follow_resends r JOIN follows f ON f.id = r.follow_id WHERE r.uri = ?;

-- The statements that end many follows at once (Repository.EndFollows), each as the statement of
-- one follow above does for every follow it names. The lists are JSON arrays; WHERE true keeps
-- ON CONFLICT from reading as a join constraint.

-- name: ListFollowsByIDs :many
SELECT id, uri, follower_account_id, followee_account_id, requested_at FROM follows
WHERE id IN (SELECT value FROM json_each(CAST(sqlc.arg(ids) AS TEXT))) ORDER BY id;

-- name: InsertFollowTerminations :exec
INSERT INTO follow_terminations (follow_id, reason, terminated_at)
SELECT value, CAST(sqlc.arg(reason) AS TEXT), CAST(sqlc.arg(terminated_at) AS INTEGER) FROM json_each(CAST(sqlc.arg(follow_ids) AS TEXT)) WHERE true;

-- name: DeleteFollowEdgesOfFollows :execrows
DELETE FROM follow_edges WHERE (follow_id, state) IN (
  SELECT value ->> '$.follow_id', value ->> '$.state' FROM json_each(CAST(sqlc.arg(edges) AS TEXT)));

-- AddToManyFollowCounters is AddToFollowCounters of many accounts, a JSON array; it returns those
-- that had a row, and AddFollowCounters creates the others. An upsert would check the counts of
-- the row it proposes, below zero, before it adds them.
-- name: AddToManyFollowCounters :many
UPDATE follow_counters SET
  followers_count = followers_count + (SELECT CAST(value ->> '$.followers' AS INTEGER) FROM json_each(CAST(sqlc.arg(deltas) AS TEXT)) WHERE value ->> '$.account_id' = follow_counters.account_id),
  following_count = following_count + (SELECT CAST(value ->> '$.following' AS INTEGER) FROM json_each(CAST(sqlc.arg(deltas) AS TEXT)) WHERE value ->> '$.account_id' = follow_counters.account_id)
WHERE account_id IN (SELECT value ->> '$.account_id' FROM json_each(CAST(sqlc.arg(deltas) AS TEXT)))
RETURNING account_id;

-- name: DeleteZeroFollowCountersOf :exec
DELETE FROM follow_counters WHERE account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT))) AND followers_count = 0 AND following_count = 0;

-- ListFollowEdgesOfAccounts is ListFollowEdgesOf of many accounts, each edge once.
-- name: ListFollowEdgesOfAccounts :many
SELECT follower_account_id, followee_account_id, follow_id, state, since
FROM follow_edges
WHERE follower_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT)))
   OR followee_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT)))
ORDER BY follower_account_id, followee_account_id;

-- ListFollowEdgesBetween returns the edges between the accounts of each pair, a JSON array of
-- {"a": ..., "b": ...}, in either direction.
-- name: ListFollowEdgesBetween :many
SELECT follower_account_id, followee_account_id, follow_id, state, since
FROM follow_edges
WHERE (follower_account_id, followee_account_id) IN (SELECT value ->> '$.a', value ->> '$.b' FROM json_each(CAST(sqlc.arg(pairs) AS TEXT)))
   OR (followee_account_id, follower_account_id) IN (SELECT value ->> '$.a', value ->> '$.b' FROM json_each(CAST(sqlc.arg(pairs) AS TEXT)))
ORDER BY follower_account_id, followee_account_id;

-- The statements that start many follows at once (the migration of a moved account's followers),
-- each as the statement of one follow above does for every follow it names. The lists are JSON
-- arrays; WHERE true keeps ON CONFLICT from reading as a join constraint.

-- name: InsertFollows :exec
INSERT INTO follows (id, uri, follower_account_id, followee_account_id, requested_at)
SELECT value ->> '$.id', value ->> '$.uri', value ->> '$.follower_account_id', value ->> '$.followee_account_id', value ->> '$.requested_at'
FROM json_each(CAST(sqlc.arg(follows) AS TEXT));

-- name: UpsertManyFollowPreferences :exec
INSERT INTO follow_preferences (follow_id, show_boosts)
SELECT value ->> '$.follow_id', value ->> '$.show_boosts' FROM json_each(CAST(sqlc.arg(preferences) AS TEXT)) WHERE true
ON CONFLICT (follow_id) DO UPDATE SET show_boosts = excluded.show_boosts;

-- name: InsertAutoFollowAcceptances :exec
INSERT INTO follow_acceptances (follow_id, accepted_by, activity_uri, accepted_at)
SELECT value, CAST(sqlc.arg(accepted_by) AS TEXT), NULL, CAST(sqlc.arg(accepted_at) AS INTEGER) FROM json_each(CAST(sqlc.arg(follow_ids) AS TEXT));

-- name: InsertFollowEdges :execrows
INSERT INTO follow_edges (follower_account_id, followee_account_id, follow_id, state, since)
SELECT value ->> '$.follower_account_id', value ->> '$.followee_account_id', value ->> '$.follow_id', value ->> '$.state', value ->> '$.since'
FROM json_each(CAST(sqlc.arg(edges) AS TEXT)) WHERE true
ON CONFLICT (follower_account_id, followee_account_id) DO NOTHING;
