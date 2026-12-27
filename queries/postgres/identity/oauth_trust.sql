-- SPDX-License-Identifier: AGPL-3.0-only

-- The trusts that the owner of an OAuth client puts on external issuers (ADR-0090 section 20). A
-- trust without a deletion is active.

-- name: InsertOAuthClientTrust :exec
INSERT INTO oauth_client_trusts (id, oauth_client_id, issuer, scope, created_at) VALUES ($1, $2, $3, $4, $5);

-- name: InsertOAuthClientTrustSubject :exec
INSERT INTO oauth_client_trust_subjects (trust_id, position, subject) VALUES ($1, $2, $3);

-- name: InsertOAuthClientTrustClaim :exec
INSERT INTO oauth_client_trust_claims (trust_id, position, claim, value) VALUES ($1, $2, $3, $4);

-- name: CountOAuthClientTrusts :one
SELECT COUNT(*) FROM oauth_client_trusts t
WHERE t.oauth_client_id = sqlc.arg(oauth_client_id)
  AND NOT EXISTS (SELECT 1 FROM oauth_client_trust_deletions x WHERE x.trust_id = t.id);

-- ListOAuthClientTrusts returns the active trusts of a client, oldest first, with when each last
-- gave an access token (NULL when it never did).
-- name: ListOAuthClientTrusts :many
SELECT t.id, t.oauth_client_id, t.issuer, t.scope, t.created_at, l.last_issued_at FROM oauth_client_trusts t
LEFT JOIN oauth_client_trust_last_issued l ON l.trust_id = t.id
WHERE t.oauth_client_id = sqlc.arg(oauth_client_id)
  AND NOT EXISTS (SELECT 1 FROM oauth_client_trust_deletions x WHERE x.trust_id = t.id)
ORDER BY t.id;

-- name: ListOAuthClientTrustSubjects :many
SELECT s.trust_id, s.subject FROM oauth_client_trust_subjects s
JOIN oauth_client_trusts t ON t.id = s.trust_id
WHERE t.oauth_client_id = sqlc.arg(oauth_client_id)
  AND NOT EXISTS (SELECT 1 FROM oauth_client_trust_deletions x WHERE x.trust_id = t.id)
ORDER BY s.trust_id, s.position;

-- name: ListOAuthClientTrustClaims :many
SELECT c.trust_id, c.claim, c.value FROM oauth_client_trust_claims c
JOIN oauth_client_trusts t ON t.id = c.trust_id
WHERE t.oauth_client_id = sqlc.arg(oauth_client_id)
  AND NOT EXISTS (SELECT 1 FROM oauth_client_trust_deletions x WHERE x.trust_id = t.id)
ORDER BY c.trust_id, c.position;

-- ListOAuthClientTrustAttempts returns the attempts of the active trusts of a client, newest first.
-- name: ListOAuthClientTrustAttempts :many
SELECT a.id, a.trust_id, a.outcome, a.claim, a.subject, a.jwt_id, a.attempted_at FROM oauth_client_trust_attempts a
JOIN oauth_client_trusts t ON t.id = a.trust_id
WHERE t.oauth_client_id = sqlc.arg(oauth_client_id)
  AND NOT EXISTS (SELECT 1 FROM oauth_client_trust_deletions x WHERE x.trust_id = t.id)
ORDER BY a.id DESC;

-- name: OAuthClientTrustActive :one
SELECT EXISTS (
  SELECT 1 FROM oauth_client_trusts t
  WHERE t.id = sqlc.arg(id) AND NOT EXISTS (SELECT 1 FROM oauth_client_trust_deletions x WHERE x.trust_id = t.id)
) AS active;

-- name: InsertOAuthClientTrustDeletionIfAbsent :execrows
INSERT INTO oauth_client_trust_deletions (trust_id, deleted_at) VALUES ($1, $2)
ON CONFLICT (trust_id) DO NOTHING;

-- RevokeTokensOfOAuthClientTrust revokes every token that a trust gave, that has not expired at
-- revoked_at and that has no revocation yet.
-- name: RevokeTokensOfOAuthClientTrust :exec
INSERT INTO oauth_token_revocations (token_id, reason, revoked_at)
SELECT t.id, sqlc.arg(reason)::text, sqlc.arg(revoked_at)::timestamptz FROM oauth_client_trust_tokens g
JOIN oauth_access_tokens t ON t.id = g.token_id
WHERE g.trust_id = sqlc.arg(trust_id) AND t.expires_at > sqlc.arg(revoked_at)::timestamptz
ON CONFLICT (token_id) DO NOTHING;

-- name: InsertOAuthClientTrustToken :exec
INSERT INTO oauth_client_trust_tokens (token_id, trust_id) VALUES ($1, $2);

-- name: IsOAuthClientTrustToken :one
SELECT EXISTS (SELECT 1 FROM oauth_client_trust_tokens WHERE token_id = sqlc.arg(token_id)) AS given;

-- name: UpsertOAuthClientTrustLastIssued :exec
INSERT INTO oauth_client_trust_last_issued (trust_id, last_issued_at) VALUES ($1, $2)
ON CONFLICT (trust_id) DO UPDATE SET last_issued_at = excluded.last_issued_at;

-- name: InsertOAuthClientTrustAttempt :exec
INSERT INTO oauth_client_trust_attempts (id, trust_id, outcome, claim, subject, jwt_id, attempted_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- TrimOAuthClientTrustAttempts deletes the attempts of a trust but the newest @keep.
-- name: TrimOAuthClientTrustAttempts :exec
DELETE FROM oauth_client_trust_attempts WHERE id IN (
  SELECT a.id FROM oauth_client_trust_attempts a WHERE a.trust_id = sqlc.arg(trust_id)
  ORDER BY a.id DESC OFFSET @keep);
