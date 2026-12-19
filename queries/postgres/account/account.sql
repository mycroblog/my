-- SPDX-License-Identifier: AGPL-3.0-only

-- name: InsertAccount :exec
INSERT INTO accounts (id, uri, domain, actor_type, created_at) VALUES ($1, $2, $3, $4, $5);

-- name: InsertLocalAccount :exec
INSERT INTO local_accounts (account_id, user_id, username, username_normalized) VALUES ($1, $2, $3, $4);

-- name: InsertProfileRevision :exec
INSERT INTO account_profile_revisions (
  id, account_id, seq, display_name, note_html, locked, bot, discoverable, indexable, ai_opt_out,
  avatar_media_id, header_media_id, revised_at, feed, follows_visibility
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: InsertProfileField :exec
INSERT INTO account_profile_fields (revision_id, position, name, value_html) VALUES ($1, $2, $3, $4);

-- name: InsertProfileRevisionEmoji :exec
INSERT INTO account_profile_revision_emojis (revision_id, emoji_id) VALUES ($1, $2);

-- name: InsertProfileAttributionDomain :exec
INSERT INTO account_profile_attribution_domains (revision_id, position, domain) VALUES ($1, $2, $3);

-- name: InsertAccountKey :exec
INSERT INTO account_keys (id, account_id, key_id, algorithm, public_key_pem, fingerprint, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: InsertLocalAccountPrivateKey :exec
INSERT INTO local_account_private_keys (account_key_id, private_key_enc) VALUES ($1, $2);

-- name: InsertLifecycleEvent :exec
INSERT INTO account_lifecycle_events (
  id, account_id, kind, initiated_by, moderation_action_id, deletion_due_at, occurred_at
) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: UpsertAccountHandle :exec
INSERT INTO account_handles (account_id, username, username_normalized, domain) VALUES ($1, $2, $3, $4)
ON CONFLICT (account_id) DO UPDATE SET
  username = excluded.username,
  username_normalized = excluded.username_normalized,
  domain = excluded.domain;

-- name: DeleteAllAccountHandles :exec
DELETE FROM account_handles;

-- name: GetProfileHead :one
SELECT h.account_id, h.revision_id, r.seq
FROM account_profile_heads h JOIN account_profile_revisions r ON r.id = h.revision_id
WHERE h.account_id = $1;

-- name: UpsertProfileHead :exec
INSERT INTO account_profile_heads (account_id, revision_id) VALUES ($1, $2)
ON CONFLICT (account_id) DO UPDATE SET revision_id = excluded.revision_id;

-- name: DeleteAllProfileHeads :exec
DELETE FROM account_profile_heads;

-- name: GetLifecycleState :one
SELECT account_id, state, since, deletion_due_at FROM account_lifecycle_states WHERE account_id = $1;

-- GetLifecycleStateForUpdate is GetLifecycleState that locks the row until the transaction ends.
-- name: GetLifecycleStateForUpdate :one
SELECT account_id, state, since, deletion_due_at FROM account_lifecycle_states WHERE account_id = $1
FOR UPDATE;

-- name: UpsertLifecycleState :exec
INSERT INTO account_lifecycle_states (account_id, state, since, deletion_due_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (account_id) DO UPDATE SET
  state = excluded.state,
  since = excluded.since,
  deletion_due_at = excluded.deletion_due_at;

-- name: DeleteAllLifecycleStates :exec
DELETE FROM account_lifecycle_states;

-- name: ListLocalAccounts :many
SELECT account_id, user_id, username, username_normalized FROM local_accounts ORDER BY account_id;

-- name: ListProfileRevisionSeqs :many
SELECT account_id, id, seq FROM account_profile_revisions ORDER BY account_id, seq;

-- name: ListLifecycleEvents :many
SELECT id, account_id, kind, initiated_by, moderation_action_id, deletion_due_at, occurred_at
FROM account_lifecycle_events ORDER BY account_id, id;

-- name: ListAccountHandles :many
SELECT account_id, username, username_normalized, domain FROM account_handles ORDER BY account_id;

-- name: ListProfileHeads :many
SELECT h.account_id, h.revision_id, r.seq
FROM account_profile_heads h JOIN account_profile_revisions r ON r.id = h.revision_id
ORDER BY h.account_id;

-- name: ListLifecycleStates :many
SELECT account_id, state, since, deletion_due_at FROM account_lifecycle_states ORDER BY account_id;

-- name: GetAccount :one
SELECT id, uri, domain, actor_type, created_at FROM accounts WHERE id = $1;

-- name: GetInstanceActor :one
SELECT id, uri, domain, actor_type, created_at FROM accounts
WHERE domain = '' AND actor_type = 'application';

-- name: GetAccountByURI :one
SELECT id, uri, domain, actor_type, created_at FROM accounts WHERE uri = $1;

-- AnyAccountOnDomain reports whether one of the accounts ids is on domain.
-- name: AnyAccountOnDomain :one
SELECT EXISTS (SELECT 1 FROM accounts WHERE domain = sqlc.arg(domain) AND id = ANY(sqlc.arg(ids)::uuid[])) AS found;

-- ListAccountsOnDomain returns, in ID order, the accounts among ids that are on domain or one
-- of its subdomains.
-- name: ListAccountsOnDomain :many
SELECT id FROM accounts
WHERE id = ANY(sqlc.arg(ids)::uuid[])
  AND (domain = sqlc.arg(domain)
    OR (length(domain) > length(sqlc.arg(domain)) AND substr(domain, length(domain) - length(sqlc.arg(domain))) = '.' || sqlc.arg(domain)))
ORDER BY id;

-- ListExistingAccountIDs returns, in ID order, the accounts among ids that exist.
-- name: ListExistingAccountIDs :many
SELECT id FROM accounts WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id;

-- ListAccountIDsOnDomainAfter pages the accounts on domain or one of its subdomains in ID order
-- after the ID after ("" for the first page).
-- name: ListAccountIDsOnDomainAfter :many
SELECT id FROM accounts
WHERE id > COALESCE(sqlc.narg(after)::uuid, '00000000-0000-0000-0000-000000000000')
  AND (domain = sqlc.arg(domain)
    OR (length(domain) > length(sqlc.arg(domain)) AND substr(domain, length(domain) - length(sqlc.arg(domain))) = '.' || sqlc.arg(domain)))
ORDER BY id
LIMIT sqlc.arg(page_limit);

-- ListLocalAccountIDsAfter pages the local accounts in ID order after the ID after ("" for the
-- first page).
-- name: ListLocalAccountIDsAfter :many
SELECT account_id FROM local_accounts WHERE account_id > COALESCE(sqlc.narg(after)::uuid, '00000000-0000-0000-0000-000000000000') ORDER BY account_id LIMIT sqlc.arg(page_limit);

-- name: GetLocalAccount :one
SELECT account_id, user_id, username, username_normalized FROM local_accounts WHERE account_id = $1;

-- name: GetLocalAccountByUserID :one
SELECT account_id, user_id, username, username_normalized FROM local_accounts WHERE user_id = $1;

-- GetLifecycleStateOfUser is GetLocalAccountByUserID with GetLifecycleState of its account: the
-- state's columns are NULL when the account has no lifecycle state.
-- name: GetLifecycleStateOfUser :one
SELECT la.account_id, s.state, s.since, s.deletion_due_at
FROM local_accounts la
LEFT JOIN account_lifecycle_states s ON s.account_id = la.account_id
WHERE la.user_id = $1;

-- name: GetAccountHandleByName :one
SELECT account_id, username, username_normalized, domain FROM account_handles
WHERE username_normalized = $1 AND domain = $2;

-- name: GetAccountHandle :one
SELECT account_id, username, username_normalized, domain FROM account_handles WHERE account_id = $1;

-- GetCurrentProfile reads the revision that an account's profile head points at with its parts in
-- one query, as ListActorsByIDs reads the profile of each account: its note source is NULL
-- without one, and its fields (with the source of each value), custom emoji, and
-- attribution domains are JSON arrays.
-- name: GetCurrentProfile :one
SELECT r.id, r.account_id, r.seq, r.display_name, r.note_html, r.locked, r.bot, r.discoverable, r.indexable, r.ai_opt_out,
  r.avatar_media_id, r.header_media_id, r.revised_at, r.feed, r.follows_visibility, rs.note_source,
  COALESCE((
    SELECT json_agg(json_build_object('position', f.position, 'name', f.name, 'value_html', f.value_html, 'value_source', fs.value_source) ORDER BY f.position)
    FROM account_profile_fields f
    LEFT JOIN account_profile_field_sources fs ON fs.revision_id = f.revision_id AND fs.position = f.position
    WHERE f.revision_id = r.id
  ), '[]'::json)::text AS fields,
  COALESCE((
    SELECT json_agg(e.emoji_id ORDER BY e.emoji_id) FROM account_profile_revision_emojis e WHERE e.revision_id = r.id
  ), '[]'::json)::text AS emoji_ids,
  COALESCE((
    SELECT json_agg(d.domain ORDER BY d.position) FROM account_profile_attribution_domains d WHERE d.revision_id = r.id
  ), '[]'::json)::text AS attribution_domains
FROM account_profile_heads ph
JOIN account_profile_revisions r ON r.id = ph.revision_id
LEFT JOIN account_profile_revision_sources rs ON rs.revision_id = r.id
WHERE ph.account_id = $1;

-- name: ListAccountKeys :many
SELECT id, account_id, key_id, algorithm, public_key_pem, fingerprint, created_at FROM account_keys
WHERE account_id = $1 ORDER BY id;

-- The keys of an account, as ListAccountKeys reads them, with their sealed private keys (NULL
-- for a key without one), as GetLocalAccountPrivateKey reads each.
-- name: ListAccountKeysWithPrivate :many
SELECT k.id, k.account_id, k.key_id, k.algorithm, k.public_key_pem, k.fingerprint, k.created_at, p.private_key_enc
FROM account_keys k LEFT JOIN local_account_private_keys p ON p.account_key_id = k.id
WHERE k.account_id = $1 ORDER BY k.id;

-- name: GetLocalAccountPrivateKey :one
SELECT private_key_enc FROM local_account_private_keys WHERE account_key_id = $1;

-- name: CountLocalAccounts :one
SELECT COUNT(*) FROM local_accounts la
LEFT JOIN account_lifecycle_states s ON s.account_id = la.account_id
WHERE s.state IS NULL OR s.state <> 'deleted';

-- Whether any profile revision uses a media file as its avatar or header; the content module's
-- cleanup keeps such files.
-- name: IsMediaReferencedByProfiles :one
SELECT EXISTS (
  SELECT 1 FROM account_profile_revisions
  WHERE avatar_media_id = sqlc.arg(media_id) OR header_media_id = sqlc.arg(media_id)
);

-- name: IsEmojiReferencedByProfiles :one
SELECT EXISTS (SELECT 1 FROM account_profile_revision_emojis WHERE emoji_id = sqlc.arg(emoji_id));

-- name: InsertProfileRevisionSource :exec
INSERT INTO account_profile_revision_sources (revision_id, note_source) VALUES ($1, $2);

-- name: InsertProfileFieldSource :exec
INSERT INTO account_profile_field_sources (revision_id, position, value_source) VALUES ($1, $2, $3);
