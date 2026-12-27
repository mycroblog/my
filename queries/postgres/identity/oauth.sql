-- SPDX-License-Identifier: AGPL-3.0-only

-- name: InsertOAuthClientIfAbsent :exec
INSERT INTO oauth_clients (id, client_id, client_secret_hash, name, website, scope, registration, owner_user_id, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (client_id) DO NOTHING;

-- name: GetOAuthClientByClientID :one
SELECT id, client_id, client_secret_hash, name, website, scope, registration, owner_user_id, created_at
FROM oauth_clients
WHERE client_id = $1;

-- name: GetOAuthClientByID :one
SELECT id, client_id, client_secret_hash, name, website, scope, registration, owner_user_id, created_at
FROM oauth_clients
WHERE id = $1;

-- GetOAuthClientState returns whether a client (by its id) is disabled, that is has a
-- disablement without a lift, and whether it is deleted.
-- name: GetOAuthClientState :one
SELECT
  EXISTS (
    SELECT 1 FROM oauth_client_disablements d
    WHERE d.oauth_client_id = c.id AND NOT EXISTS (SELECT 1 FROM oauth_client_disablement_lifts l WHERE l.disablement_id = d.id)
  ) AS disabled,
  EXISTS (SELECT 1 FROM oauth_client_deletions x WHERE x.oauth_client_id = c.id) AS deleted
FROM oauth_clients c
WHERE c.id = sqlc.arg(id);

-- InsertOAuthClientDisablementIfEnabled records a disablement unless the client is disabled
-- already, so that repeating it adds nothing.
-- name: InsertOAuthClientDisablementIfEnabled :execrows
INSERT INTO oauth_client_disablements (id, oauth_client_id, disabled_by_user_id, disabled_at)
SELECT sqlc.arg(id)::uuid, sqlc.arg(oauth_client_id)::uuid, sqlc.narg(disabled_by_user_id)::uuid, sqlc.arg(disabled_at)::timestamptz
WHERE NOT EXISTS (
    SELECT 1 FROM oauth_client_disablements d
    WHERE d.oauth_client_id = sqlc.arg(oauth_client_id)::uuid AND NOT EXISTS (SELECT 1 FROM oauth_client_disablement_lifts l WHERE l.disablement_id = d.id)
  );

-- LiftOAuthClientDisablements lifts every disablement of a client that has no lift yet.
-- name: LiftOAuthClientDisablements :execrows
INSERT INTO oauth_client_disablement_lifts (disablement_id, lifted_by_user_id, lifted_at)
SELECT d.id, sqlc.narg(lifted_by_user_id)::uuid, sqlc.arg(lifted_at)::timestamptz FROM oauth_client_disablements d
WHERE d.oauth_client_id = sqlc.arg(oauth_client_id)::uuid
ON CONFLICT (disablement_id) DO NOTHING;

-- name: InsertOAuthClientDeletionIfAbsent :execrows
INSERT INTO oauth_client_deletions (oauth_client_id, reason, deleted_by_user_id, deleted_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (oauth_client_id) DO NOTHING;

-- name: ListOAuthClientRedirectURIs :many
SELECT redirect_uri FROM oauth_client_redirect_uris WHERE oauth_client_id = $1 ORDER BY redirect_uri;

-- name: InsertOAuthClientRedirectURIIfAbsent :exec
INSERT INTO oauth_client_redirect_uris (oauth_client_id, redirect_uri) VALUES ($1, $2)
ON CONFLICT (oauth_client_id, redirect_uri) DO NOTHING;

-- name: DeleteOAuthClientRedirectURI :exec
DELETE FROM oauth_client_redirect_uris WHERE oauth_client_id = $1 AND redirect_uri = $2;

-- name: InsertAuthorizationCode :exec
INSERT INTO oauth_authorization_codes (code_hash, oauth_client_id, user_id, redirect_uri, scope, code_challenge, session_id, issued_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: GetAuthorizationCode :one
SELECT code_hash, oauth_client_id, user_id, redirect_uri, scope, code_challenge, session_id, issued_at, expires_at
FROM oauth_authorization_codes
WHERE code_hash = $1;

-- name: InsertAuthorizationCodeRedemptionIfAbsent :execrows
INSERT INTO oauth_authorization_code_redemptions (code_hash, token_id, redeemed_at) VALUES ($1, $2, $3)
ON CONFLICT (code_hash) DO NOTHING;

-- name: GetAuthorizationCodeRedemption :one
SELECT code_hash, token_id, redeemed_at FROM oauth_authorization_code_redemptions WHERE code_hash = $1;

-- name: InsertAccessToken :exec
INSERT INTO oauth_access_tokens (
  id, family_id, oauth_client_id, user_id, access_token_hash, refresh_token_hash, scope, rotated_from_token_id,
  issued_at, expires_at, refresh_expires_at, replay_pair
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- AccessTokenByAccessHash returns a token, whether it has a revocation, and whether its client is disabled
-- or deleted (ADR-0090 section 1).
-- The tokens of the access hashes of hashes (hex in SQLite), as GetAccessTokenByAccessHash reads one.
-- name: ListAccessTokensByAccessHashes :many
SELECT t.id, t.family_id, t.oauth_client_id, t.user_id, t.access_token_hash, t.refresh_token_hash, t.scope,
  t.rotated_from_token_id, t.issued_at, t.expires_at, t.refresh_expires_at,
  EXISTS (SELECT 1 FROM oauth_token_revocations r WHERE r.token_id = t.id) AS revoked,
  EXISTS (
    SELECT 1 FROM oauth_client_disablements d
    WHERE d.oauth_client_id = t.oauth_client_id AND NOT EXISTS (SELECT 1 FROM oauth_client_disablement_lifts l WHERE l.disablement_id = d.id)
  ) AS client_disabled,
  EXISTS (SELECT 1 FROM oauth_client_deletions x WHERE x.oauth_client_id = t.oauth_client_id) AS client_deleted
FROM oauth_access_tokens t
WHERE t.access_token_hash = ANY(sqlc.arg(hashes)::bytea[]);

-- The clients among ids that exist.
-- name: ListOAuthClientIDsAmong :many
SELECT id FROM oauth_clients WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: GetAccessTokenByAccessHash :one
SELECT t.id, t.family_id, t.oauth_client_id, t.user_id, t.access_token_hash, t.refresh_token_hash, t.scope,
  t.rotated_from_token_id, t.issued_at, t.expires_at, t.refresh_expires_at,
  EXISTS (SELECT 1 FROM oauth_token_revocations r WHERE r.token_id = t.id) AS revoked,
  EXISTS (
    SELECT 1 FROM oauth_client_disablements d
    WHERE d.oauth_client_id = t.oauth_client_id AND NOT EXISTS (SELECT 1 FROM oauth_client_disablement_lifts l WHERE l.disablement_id = d.id)
  ) AS client_disabled,
  EXISTS (SELECT 1 FROM oauth_client_deletions x WHERE x.oauth_client_id = t.oauth_client_id) AS client_deleted
FROM oauth_access_tokens t
WHERE t.access_token_hash = $1;

-- GetBearerTokenByAccessHash is GetAccessTokenByAccessHash with the public client_id and the
-- registration of the token's client, and what GetUserAccessFacts reads of the token's user, for
-- the authentication of a client API request in one statement.
-- name: GetBearerTokenByAccessHash :one
SELECT t.id, t.family_id, t.oauth_client_id, t.user_id, t.access_token_hash, t.refresh_token_hash, t.scope,
  t.rotated_from_token_id, t.issued_at, t.expires_at, t.refresh_expires_at,
  EXISTS (SELECT 1 FROM oauth_token_revocations r WHERE r.token_id = t.id) AS revoked,
  EXISTS (
    SELECT 1 FROM oauth_client_disablements d
    WHERE d.oauth_client_id = t.oauth_client_id AND NOT EXISTS (SELECT 1 FROM oauth_client_disablement_lifts l WHERE l.disablement_id = d.id)
  ) AS client_disabled,
  EXISTS (SELECT 1 FROM oauth_client_deletions x WHERE x.oauth_client_id = t.oauth_client_id) AS client_deleted,
  c.client_id AS client_public_id, c.registration AS client_registration,
  s.state AS registration_state, e.id AS email_address_id, e.address AS email_address,
  EXISTS (SELECT 1 FROM user_email_verifications v WHERE v.email_address_id = e.id) AS email_verified
FROM oauth_access_tokens t
JOIN oauth_clients c ON c.id = t.oauth_client_id
LEFT JOIN user_registration_states s ON s.user_id = t.user_id
LEFT JOIN user_primary_emails p ON p.user_id = t.user_id
LEFT JOIN user_email_addresses e ON e.id = p.email_address_id
WHERE t.access_token_hash = $1;

-- AccessTokenByRefreshHash returns a token, whether it has a revocation, and whether its client is disabled
-- or deleted (ADR-0090 section 1).
-- name: GetAccessTokenByRefreshHash :one
SELECT t.id, t.family_id, t.oauth_client_id, t.user_id, t.access_token_hash, t.refresh_token_hash, t.scope,
  t.rotated_from_token_id, t.issued_at, t.expires_at, t.refresh_expires_at,
  EXISTS (SELECT 1 FROM oauth_token_revocations r WHERE r.token_id = t.id) AS revoked,
  EXISTS (
    SELECT 1 FROM oauth_client_disablements d
    WHERE d.oauth_client_id = t.oauth_client_id AND NOT EXISTS (SELECT 1 FROM oauth_client_disablement_lifts l WHERE l.disablement_id = d.id)
  ) AS client_disabled,
  EXISTS (SELECT 1 FROM oauth_client_deletions x WHERE x.oauth_client_id = t.oauth_client_id) AS client_deleted
FROM oauth_access_tokens t
WHERE t.refresh_token_hash = $1;

-- GetTokenRotation returns the revocation of a token whose refresh token was rotated and the
-- token the rotation issued, with its replay pair and whether it has a revocation (ADR-0090 section 18).
-- name: GetTokenRotation :one
SELECT r.reason AS rotated_reason, r.revoked_at AS rotated_at,
  t.id, t.family_id, t.oauth_client_id, t.user_id, t.access_token_hash, t.refresh_token_hash, t.scope,
  t.rotated_from_token_id, t.issued_at, t.expires_at, t.refresh_expires_at, t.replay_pair,
  EXISTS (SELECT 1 FROM oauth_token_revocations v WHERE v.token_id = t.id) AS revoked
FROM oauth_access_tokens t
JOIN oauth_token_revocations r ON r.token_id = t.rotated_from_token_id
WHERE t.rotated_from_token_id = $1;

-- name: InsertTokenRevocationIfAbsent :execrows
INSERT INTO oauth_token_revocations (token_id, reason, revoked_at) VALUES ($1, $2, $3)
ON CONFLICT (token_id) DO NOTHING;

-- name: RevokeTokenFamily :exec
INSERT INTO oauth_token_revocations (token_id, reason, revoked_at)
SELECT t.id, sqlc.arg(reason)::text, sqlc.arg(revoked_at)::timestamptz FROM oauth_access_tokens t WHERE t.family_id = sqlc.arg(family_id)
ON CONFLICT (token_id) DO NOTHING;

-- LockUserTokenGrants takes a transaction-scoped advisory lock on a user's OAuth grants, so that
-- issuing a token to the user and revoking the user's tokens serialize under READ COMMITTED.
-- name: LockUserTokenGrants :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(lock_key)::text, 0));

-- name: SessionRevoked :one
SELECT EXISTS (SELECT 1 FROM session_revocations r WHERE r.session_id = sqlc.arg(session_id)::uuid) AS revoked;

-- name: RevokeSessionOfTokenFamily :exec
INSERT INTO session_revocations (session_id, reason, revoked_at)
SELECT c.session_id, sqlc.arg(reason)::text, sqlc.arg(revoked_at)::timestamptz
FROM oauth_authorization_code_redemptions r
JOIN oauth_authorization_codes c ON c.code_hash = r.code_hash
WHERE r.token_id = sqlc.arg(family_id) AND c.session_id IS NOT NULL
ON CONFLICT (session_id) DO NOTHING;

-- RevokeTokensOfUser revokes every token of a user whose access or refresh token has not expired
-- at revoked_at and that has no revocation yet.
-- name: RevokeTokensOfUser :exec
INSERT INTO oauth_token_revocations (token_id, reason, revoked_at)
SELECT t.id, sqlc.arg(reason)::text, sqlc.arg(revoked_at)::timestamptz FROM oauth_access_tokens t
WHERE t.user_id = sqlc.arg(user_id)
  AND (t.expires_at > sqlc.arg(revoked_at)::timestamptz OR t.refresh_expires_at > sqlc.arg(revoked_at)::timestamptz)
ON CONFLICT (token_id) DO NOTHING;

-- RevokeOtherTokensOfUser revokes every token of a user outside the family keep_family_id whose
-- access or refresh token has not expired at revoked_at and that has no revocation yet.
-- name: RevokeOtherTokensOfUser :exec
INSERT INTO oauth_token_revocations (token_id, reason, revoked_at)
SELECT t.id, sqlc.arg(reason)::text, sqlc.arg(revoked_at)::timestamptz FROM oauth_access_tokens t
WHERE t.user_id = sqlc.arg(user_id) AND t.family_id <> sqlc.arg(keep_family_id)
  AND (t.expires_at > sqlc.arg(revoked_at)::timestamptz OR t.refresh_expires_at > sqlc.arg(revoked_at)::timestamptz)
ON CONFLICT (token_id) DO NOTHING;

-- TokenFamilyActive reports whether a token of the family has no revocation and an access or
-- refresh token that has not expired at now: whether the grant can still be used or refreshed.
-- name: TokenFamilyActive :one
SELECT EXISTS (
  SELECT 1 FROM oauth_access_tokens t
  WHERE t.family_id = sqlc.arg(family_id)
    AND (t.expires_at > sqlc.arg(now)::timestamptz OR t.refresh_expires_at > sqlc.arg(now)::timestamptz)
    AND NOT EXISTS (SELECT 1 FROM oauth_token_revocations r WHERE r.token_id = t.id)
) AS active;

-- TokenFamilyFirstParty reports whether the client of a token family is this server's own.
-- name: TokenFamilyFirstParty :one
SELECT EXISTS (
  SELECT 1 FROM oauth_access_tokens t
  JOIN oauth_clients c ON c.id = t.oauth_client_id
  WHERE t.family_id = sqlc.arg(family_id) AND c.registration = 'first_party'
) AS first_party;

-- GetTokenFamilyScope returns the scope of the token issued last in a token family.
-- name: GetTokenFamilyScope :one
SELECT scope FROM oauth_access_tokens
WHERE family_id = sqlc.arg(family_id)
ORDER BY issued_at DESC, id DESC
LIMIT 1;

-- RevokeTokensOfClient revokes every token of a client whose access or refresh token has not
-- expired at revoked_at and that has no revocation yet.
-- name: RevokeTokensOfClient :exec
INSERT INTO oauth_token_revocations (token_id, reason, revoked_at)
SELECT t.id, sqlc.arg(reason)::text, sqlc.arg(revoked_at)::timestamptz FROM oauth_access_tokens t
WHERE t.oauth_client_id = sqlc.arg(oauth_client_id)::uuid
  AND (t.expires_at > sqlc.arg(revoked_at)::timestamptz OR t.refresh_expires_at > sqlc.arg(revoked_at)::timestamptz)
ON CONFLICT (token_id) DO NOTHING;

-- ListUnusedDynamicOAuthClients returns the IDs of the dynamically registered clients that have no
-- deletion and are unused (ADR-0090 section 1), oldest first: no authorization code was exchanged
-- and the client was registered before unredeemed_before but not before records_kept_since (the
-- exchanged codes of an older client may be purged, so that it can no longer tell), or it has no token that was issued after
-- idle_before, whose family was used after idle_before (oauth_token_family_last_used), or that is
-- still usable at now.
-- name: ListUnusedDynamicOAuthClients :many
SELECT c.id FROM oauth_clients c
WHERE c.registration = 'dynamic'
  AND NOT EXISTS (SELECT 1 FROM oauth_client_deletions x WHERE x.oauth_client_id = c.id)
  AND (
    (c.created_at < sqlc.arg(unredeemed_before)::timestamptz AND c.created_at >= sqlc.arg(records_kept_since)::timestamptz AND NOT EXISTS (
      SELECT 1 FROM oauth_authorization_codes a
      JOIN oauth_authorization_code_redemptions r ON r.code_hash = a.code_hash
      WHERE a.oauth_client_id = c.id))
    OR
    (c.created_at < sqlc.arg(idle_before)::timestamptz AND NOT EXISTS (
      SELECT 1 FROM oauth_access_tokens t
      WHERE t.oauth_client_id = c.id
        AND (t.issued_at >= sqlc.arg(idle_before)::timestamptz
          OR EXISTS (SELECT 1 FROM oauth_token_family_last_used u WHERE u.family_id = t.family_id AND u.last_used_at >= sqlc.arg(idle_before)::timestamptz)
          OR ((t.expires_at > sqlc.arg(now)::timestamptz OR t.refresh_expires_at > sqlc.arg(now)::timestamptz)
            AND NOT EXISTS (SELECT 1 FROM oauth_token_revocations v WHERE v.token_id = t.id)))))
  )
ORDER BY c.created_at, c.id
LIMIT sqlc.arg(batch_limit)::int;

-- UpsertOAuthClientMetadataDocument stores the last fetch of a client's metadata document.
-- name: UpsertOAuthClientMetadataDocument :exec
INSERT INTO oauth_client_metadata_documents (oauth_client_id, client_name, client_uri, logo_uri, scope, fetched_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (oauth_client_id) DO UPDATE SET
  client_name = excluded.client_name, client_uri = excluded.client_uri, logo_uri = excluded.logo_uri,
  scope = excluded.scope, fetched_at = excluded.fetched_at, expires_at = excluded.expires_at;

-- name: GetOAuthClientMetadataDocument :one
SELECT oauth_client_id, client_name, client_uri, logo_uri, scope, fetched_at, expires_at
FROM oauth_client_metadata_documents
WHERE oauth_client_id = $1;

-- InsertOAuthClientHostDenialIfAllowed records a denial unless the host is denied already, so
-- that repeating it adds nothing.
-- name: InsertOAuthClientHostDenialIfAllowed :execrows
INSERT INTO oauth_client_host_denials (id, host, denied_by_user_id, denied_at)
SELECT sqlc.arg(id)::uuid, sqlc.arg(host)::text, sqlc.narg(denied_by_user_id)::uuid, sqlc.arg(denied_at)::timestamptz
WHERE NOT EXISTS (
    SELECT 1 FROM oauth_client_host_denials d
    WHERE d.host = sqlc.arg(host)::text AND NOT EXISTS (SELECT 1 FROM oauth_client_host_denial_lifts l WHERE l.denial_id = d.id)
  );

-- LiftOAuthClientHostDenials lifts every denial of a host that has no lift yet.
-- name: LiftOAuthClientHostDenials :execrows
INSERT INTO oauth_client_host_denial_lifts (denial_id, lifted_by_user_id, lifted_at)
SELECT d.id, sqlc.narg(lifted_by_user_id)::uuid, sqlc.arg(lifted_at)::timestamptz FROM oauth_client_host_denials d
WHERE d.host = sqlc.arg(host)::text
ON CONFLICT (denial_id) DO NOTHING;

-- FindOAuthClientHostDenial returns the denial of a host that has no lift.
-- name: FindOAuthClientHostDenial :one
SELECT d.id, d.host, d.denied_by_user_id, d.denied_at
FROM oauth_client_host_denials d
WHERE d.host = sqlc.arg(host)::text
  AND NOT EXISTS (SELECT 1 FROM oauth_client_host_denial_lifts l WHERE l.denial_id = d.id)
ORDER BY d.id DESC
LIMIT 1;

-- OAuthClientHostDenied reports whether a host has a denial without a lift.
-- name: OAuthClientHostDenied :one
SELECT EXISTS (
  SELECT 1 FROM oauth_client_host_denials d
  WHERE d.host = sqlc.arg(host)::text AND NOT EXISTS (SELECT 1 FROM oauth_client_host_denial_lifts l WHERE l.denial_id = d.id)
) AS denied;

-- ListOAuthClients lists the clients that are not deleted, newest first, optionally of one
-- registration route, with whether each is disabled.
-- name: ListOAuthClients :many
SELECT c.id, c.client_id, c.client_secret_hash, c.name, c.website, c.scope, c.registration, c.owner_user_id, c.created_at,
  EXISTS (
    SELECT 1 FROM oauth_client_disablements d
    WHERE d.oauth_client_id = c.id AND NOT EXISTS (SELECT 1 FROM oauth_client_disablement_lifts l WHERE l.disablement_id = d.id)
  ) AS disabled
FROM oauth_clients c
WHERE NOT EXISTS (SELECT 1 FROM oauth_client_deletions x WHERE x.oauth_client_id = c.id)
  AND (sqlc.narg(registration)::text IS NULL OR c.registration = sqlc.narg(registration)::text)
  AND (sqlc.narg(before)::uuid IS NULL OR c.id < sqlc.narg(before)::uuid)
ORDER BY c.id DESC
LIMIT sqlc.arg(page_limit);

-- ListMetadataDocumentClientsOfHost lists the metadata document clients whose client_id may be
-- on a host; the caller keeps those whose host is exactly it.
-- name: ListMetadataDocumentClientsOfHost :many
SELECT id, client_id FROM oauth_clients
WHERE registration = 'metadata_document'
  AND (client_id ILIKE 'https://' || sqlc.arg(host)::text || '/%' OR client_id ILIKE 'https://' || sqlc.arg(host)::text || ':%');

-- ListOAuthClientHostDenials lists the denials of hosts that have no lift, newest first.
-- name: ListOAuthClientHostDenials :many
SELECT d.id, d.host, d.denied_by_user_id, d.denied_at
FROM oauth_client_host_denials d
WHERE NOT EXISTS (SELECT 1 FROM oauth_client_host_denial_lifts l WHERE l.denial_id = d.id)
  AND (sqlc.narg(before)::uuid IS NULL OR d.id < sqlc.narg(before)::uuid)
ORDER BY d.id DESC
LIMIT sqlc.arg(page_limit);

-- UpsertTokenFamilyLastUsed records that a token family authenticated a request at used_at.
-- name: UpsertTokenFamilyLastUsed :exec
INSERT INTO oauth_token_family_last_used (family_id, last_used_at)
VALUES ($1, $2)
ON CONFLICT (family_id) DO UPDATE SET last_used_at = excluded.last_used_at;

-- ListAuthorizedAppTokens returns the tokens of a user that still work (no revocation, an access
-- or refresh token that has not expired at now) with the client, when the token's family was
-- first issued, and when it was last used (NULL when it never was recorded).
-- name: ListAuthorizedAppTokens :many
SELECT t.family_id, t.scope AS token_scope,
  (SELECT min(f.issued_at) FROM oauth_access_tokens f WHERE f.family_id = t.family_id)::timestamptz AS authorized_at,
  u.last_used_at,
  c.id, c.client_id, c.client_secret_hash, c.name, c.website, c.scope, c.registration, c.owner_user_id, c.created_at
FROM oauth_access_tokens t
JOIN oauth_clients c ON c.id = t.oauth_client_id
LEFT JOIN oauth_token_family_last_used u ON u.family_id = t.family_id
WHERE t.user_id = sqlc.arg(user_id)
  AND (t.expires_at > sqlc.arg(now)::timestamptz OR t.refresh_expires_at > sqlc.arg(now)::timestamptz)
  AND NOT EXISTS (SELECT 1 FROM oauth_token_revocations r WHERE r.token_id = t.id)
ORDER BY t.family_id;

-- RevokeTokensOfUserAndClient revokes every token of the client that the user holds and that has
-- no revocation yet.
-- name: RevokeTokensOfUserAndClient :execrows
INSERT INTO oauth_token_revocations (token_id, reason, revoked_at)
SELECT t.id, sqlc.arg(reason)::text, sqlc.arg(revoked_at)::timestamptz FROM oauth_access_tokens t
WHERE t.user_id = sqlc.arg(user_id) AND t.oauth_client_id = sqlc.arg(oauth_client_id)::uuid
ON CONFLICT (token_id) DO NOTHING;

-- ListBrowserSessions returns the sessions of a user that are a signed-in browser at now
-- (ADR-0090): the session itself works, or a token family of the first-party client that
-- started from it does, whatever became of the session. Newest first.
-- name: ListBrowserSessions :many
SELECT s.id, s.created_at, o.ip, o.user_agent, a.last_seen_at
FROM sessions s
LEFT JOIN session_origins o ON o.session_id = s.id
LEFT JOIN session_activity a ON a.session_id = s.id
WHERE s.user_id = sqlc.arg(user_id)
  AND (
    (s.expires_at > sqlc.arg(now)::timestamptz AND NOT EXISTS (SELECT 1 FROM session_revocations v WHERE v.session_id = s.id))
    OR EXISTS (
      SELECT 1 FROM oauth_authorization_codes c
      JOIN oauth_authorization_code_redemptions r ON r.code_hash = c.code_hash
      JOIN oauth_access_tokens t ON t.family_id = r.token_id
      JOIN oauth_clients cl ON cl.id = t.oauth_client_id
      WHERE c.session_id = s.id AND cl.registration = 'first_party'
        AND (t.expires_at > sqlc.arg(now)::timestamptz OR t.refresh_expires_at > sqlc.arg(now)::timestamptz)
        AND NOT EXISTS (SELECT 1 FROM oauth_token_revocations v WHERE v.token_id = t.id)
    )
  )
ORDER BY s.created_at DESC, s.id;

-- ListBrowserSessionFamilies returns the working token families of the first-party client of a
-- user with the session each started from and when it was last used (NULL when it never was
-- recorded). A family without a session is not returned.
-- name: ListBrowserSessionFamilies :many
SELECT DISTINCT c.session_id, t.family_id, u.last_used_at
FROM oauth_access_tokens t
JOIN oauth_clients cl ON cl.id = t.oauth_client_id
JOIN oauth_authorization_code_redemptions r ON r.token_id = t.family_id
JOIN oauth_authorization_codes c ON c.code_hash = r.code_hash
LEFT JOIN oauth_token_family_last_used u ON u.family_id = t.family_id
WHERE t.user_id = sqlc.arg(user_id) AND cl.registration = 'first_party' AND c.session_id IS NOT NULL
  AND (t.expires_at > sqlc.arg(now)::timestamptz OR t.refresh_expires_at > sqlc.arg(now)::timestamptz)
  AND NOT EXISTS (SELECT 1 FROM oauth_token_revocations v WHERE v.token_id = t.id);

-- RevokeFirstPartyTokensOfSession revokes every token of the first-party client's families that
-- started from the session and have no revocation yet. Third-party apps authorized in the
-- session keep theirs.
-- name: RevokeFirstPartyTokensOfSession :exec
INSERT INTO oauth_token_revocations (token_id, reason, revoked_at)
SELECT t.id, sqlc.arg(reason)::text, sqlc.arg(revoked_at)::timestamptz
FROM oauth_authorization_codes c
JOIN oauth_authorization_code_redemptions r ON r.code_hash = c.code_hash
JOIN oauth_access_tokens t ON t.family_id = r.token_id
JOIN oauth_clients cl ON cl.id = t.oauth_client_id
WHERE c.session_id = sqlc.arg(session_id) AND cl.registration = 'first_party'
ON CONFLICT (token_id) DO NOTHING;
