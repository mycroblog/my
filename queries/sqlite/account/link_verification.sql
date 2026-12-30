-- SPDX-License-Identifier: AGPL-3.0-only

-- What the checks of the links of local profiles found (current value).

-- name: ListAccountLinkVerifications :many
SELECT account_id, url, verified_at, checked_at FROM account_link_verifications
WHERE account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT))) ORDER BY account_id, url;

-- name: UpsertAccountLinkVerification :exec
INSERT INTO account_link_verifications (account_id, url, verified_at, checked_at) VALUES (?, ?, ?, ?)
ON CONFLICT (account_id, url) DO UPDATE SET verified_at = excluded.verified_at, checked_at = excluded.checked_at;

-- DeleteAccountLinkVerificationsExcept deletes those of the links that the profile no longer has.
-- name: DeleteAccountLinkVerificationsExcept :exec
DELETE FROM account_link_verifications WHERE account_id = sqlc.arg(account_id)
  AND url NOT IN (SELECT value FROM json_each(CAST(sqlc.arg(urls) AS TEXT)));
