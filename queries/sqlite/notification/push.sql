-- SPDX-License-Identifier: AGPL-3.0-only

-- Web Push subscriptions (current values) and the notification types pushed to them (FR-206).

-- DeletePushSubscriptionAlertsReplacedBy deletes the alerts of the subscriptions that a new
-- subscription of the token family or the endpoint replaces.
-- name: DeletePushSubscriptionAlertsReplacedBy :exec
DELETE FROM push_subscription_alerts WHERE subscription_id IN (
  SELECT s.id FROM push_subscriptions s
  WHERE s.oauth_token_family_id = sqlc.arg(oauth_token_family_id) OR s.endpoint = sqlc.arg(endpoint));

-- name: DeletePushSubscriptionExceptionsReplacedBy :exec
DELETE FROM push_subscription_exceptions WHERE subscription_id IN (
  SELECT s.id FROM push_subscriptions s
  WHERE s.oauth_token_family_id = sqlc.arg(oauth_token_family_id) OR s.endpoint = sqlc.arg(endpoint));

-- name: DeletePushSubscriptionsReplacedBy :exec
DELETE FROM push_subscriptions
WHERE oauth_token_family_id = sqlc.arg(oauth_token_family_id) OR endpoint = sqlc.arg(endpoint);

-- name: InsertPushSubscription :exec
INSERT INTO push_subscriptions (id, account_id, oauth_token_family_id, endpoint, key_p256dh, key_auth, created_at, updated_at, notifications_read, every_type)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: InsertPushSubscriptionAlert :exec
INSERT INTO push_subscription_alerts (subscription_id, notification_type) VALUES (?, ?)
ON CONFLICT (subscription_id, notification_type) DO NOTHING;

-- name: InsertPushSubscriptionException :exec
INSERT INTO push_subscription_exceptions (subscription_id, notification_type) VALUES (?, ?)
ON CONFLICT (subscription_id, notification_type) DO NOTHING;

-- name: GetPushSubscription :one
SELECT id, account_id, oauth_token_family_id, endpoint, key_p256dh, key_auth, created_at, updated_at, notifications_read, every_type
FROM push_subscriptions WHERE id = ?;

-- name: GetPushSubscriptionOfTokenFamily :one
SELECT id, account_id, oauth_token_family_id, endpoint, key_p256dh, key_auth, created_at, updated_at, notifications_read, every_type
FROM push_subscriptions WHERE oauth_token_family_id = ?;

-- name: ListPushSubscriptionAlerts :many
SELECT notification_type FROM push_subscription_alerts WHERE subscription_id = ? ORDER BY notification_type;

-- name: ListPushSubscriptionExceptions :many
SELECT notification_type FROM push_subscription_exceptions WHERE subscription_id = ? ORDER BY notification_type;

-- ListPushSubscriptionIDsForAlert returns the subscriptions of an account that take a type of
-- notification.
-- name: ListPushSubscriptionIDsForAlert :many
SELECT s.id FROM push_subscriptions s
WHERE s.account_id = sqlc.arg(account_id) AND (
  EXISTS (SELECT 1 FROM push_subscription_alerts a WHERE a.subscription_id = s.id AND a.notification_type = sqlc.arg(notification_type))
  OR s.every_type = 1 AND NOT EXISTS (
    SELECT 1 FROM push_subscription_exceptions e WHERE e.subscription_id = s.id AND e.notification_type = sqlc.arg(notification_type)))
ORDER BY s.id;

-- The subscriptions of the accounts that take notifications of a type, as
-- ListPushSubscriptionIDsForAlert lists those of one, by account.
-- name: ListPushSubscriptionIDsForAlertOf :many
SELECT s.account_id, s.id FROM push_subscriptions s
WHERE s.account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT))) AND (
  EXISTS (SELECT 1 FROM push_subscription_alerts a WHERE a.subscription_id = s.id AND a.notification_type = sqlc.arg(notification_type))
  OR s.every_type = 1 AND NOT EXISTS (
    SELECT 1 FROM push_subscription_exceptions e WHERE e.subscription_id = s.id AND e.notification_type = sqlc.arg(notification_type)))
ORDER BY s.account_id, s.id;

-- ListPushSubscriptionsOfReads returns the subscriptions of an account that are told of its reads,
-- with the grant of each.
-- name: ListPushSubscriptionsOfReads :many
SELECT id, oauth_token_family_id FROM push_subscriptions
WHERE account_id = sqlc.arg(account_id) AND notifications_read = 1
ORDER BY id;

-- name: DeletePushSubscriptionAlerts :exec
DELETE FROM push_subscription_alerts WHERE subscription_id = ?;

-- name: DeletePushSubscriptionExceptions :exec
DELETE FROM push_subscription_exceptions WHERE subscription_id = ?;

-- name: DeletePushSubscription :execrows
DELETE FROM push_subscriptions WHERE id = ?;

-- name: ErasePushSubscriptionAlertsOf :exec
DELETE FROM push_subscription_alerts WHERE subscription_id IN (
  SELECT s.id FROM push_subscriptions s WHERE s.account_id = ?);

-- name: ErasePushSubscriptionExceptionsOf :exec
DELETE FROM push_subscription_exceptions WHERE subscription_id IN (
  SELECT s.id FROM push_subscriptions s WHERE s.account_id = ?);

-- name: ErasePushSubscriptionsOf :exec
DELETE FROM push_subscriptions WHERE account_id = ?;
