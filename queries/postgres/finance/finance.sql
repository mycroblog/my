-- SPDX-License-Identifier: AGPL-3.0-only

-- The instance's costs (data-model 4.12, ADR-0067). Cost items, label and price revisions, end
-- changes, and cancellations are written once; cost_item_heads is the projection.

-- name: InsertCostItem :exec
INSERT INTO cost_items (id, schedule, interval, starts_on, created_by_user_id, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertCostItemLabelRevision :exec
INSERT INTO cost_item_label_revisions (
  id, cost_item_id, name, provider, provider_normalized, category, memo, revised_by_user_id, revised_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: InsertCostItemPriceRevision :exec
INSERT INTO cost_item_price_revisions (id, cost_item_id, effective_on, amount_minor, currency, revised_by_user_id, revised_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: InsertCostItemEndChange :exec
INSERT INTO cost_item_end_changes (id, cost_item_id, ends_on, changed_by_user_id, changed_at) VALUES ($1, $2, $3, $4, $5);

-- name: InsertCostItemCancellation :exec
INSERT INTO cost_item_cancellations (id, cost_item_id, canceled_by_user_id, canceled_at) VALUES ($1, $2, $3, $4);

-- name: UpsertCostItemHead :exec
INSERT INTO cost_item_heads (cost_item_id, label_revision_id, ends_on) VALUES ($1, $2, $3)
ON CONFLICT (cost_item_id) DO UPDATE SET label_revision_id = excluded.label_revision_id, ends_on = excluded.ends_on;

-- name: DeleteCostItemHead :exec
DELETE FROM cost_item_heads WHERE cost_item_id = $1;

-- name: GetCostItemCurrentForUpdate :one
SELECT h.cost_item_id, h.label_revision_id, h.ends_on, i.starts_on, l.name
FROM cost_item_heads h JOIN cost_items i ON i.id = h.cost_item_id
  JOIN cost_item_label_revisions l ON l.id = h.label_revision_id
WHERE h.cost_item_id = $1
FOR UPDATE OF h;

-- ListCostItems returns up to lim cost items that are not canceled, newest first, with their
-- current label and end: only the item id unless it is empty, and only those before before
-- unless it is empty.
-- name: ListCostItems :many
SELECT i.id, i.schedule, i.interval, i.starts_on, i.created_by_user_id, i.created_at, h.ends_on,
  l.name, l.provider, l.provider_normalized, l.category, l.memo, h.label_revision_id, l.revised_at AS label_revised_at
FROM cost_item_heads h
JOIN cost_items i ON i.id = h.cost_item_id
JOIN cost_item_label_revisions l ON l.id = h.label_revision_id
WHERE (sqlc.narg(id)::uuid IS NULL OR h.cost_item_id = sqlc.narg(id)::uuid)
  AND (sqlc.narg(before)::uuid IS NULL OR h.cost_item_id < sqlc.narg(before)::uuid)
ORDER BY h.cost_item_id DESC
LIMIT sqlc.arg(lim);

-- ListCostItemPriceRevisions returns the price revisions of the cost items ids in the order they
-- were recorded.
-- name: ListCostItemPriceRevisions :many
SELECT id, cost_item_id, effective_on, amount_minor, currency, revised_at FROM cost_item_price_revisions
WHERE cost_item_id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY cost_item_id, id;

-- The billing imports (ADR-0068 section 5). billing_import_runs and imported_cost_revisions are
-- written once; imported_cost_heads is the projection of the revisions.

-- name: InsertBillingImportRun :exec
INSERT INTO billing_import_runs (id, source, run_key, outcome, error_kind, requests, bytes_billed, occurred_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- SumBillingImportRuns sums the requests and the bytes billed of the attempts of a source that
-- occurred in [from, until), counting the reservation of an attempt that is not recorded yet in
-- place of its requests.
-- name: SumBillingImportRuns :one
SELECT COALESCE(SUM(requests), 0)::bigint AS requests, COALESCE(SUM(bytes_billed), 0)::bigint AS bytes_billed
FROM (
  SELECT u.requests, u.bytes_billed FROM billing_import_runs u
  WHERE u.source = sqlc.arg(source) AND u.occurred_at >= sqlc.arg(from_at) AND u.occurred_at < sqlc.arg(until_at)
  UNION ALL
  SELECT r.requests, 0 FROM billing_import_reservations r
  WHERE r.source = sqlc.arg(source) AND r.reserved_at >= sqlc.arg(from_at) AND r.reserved_at < sqlc.arg(until_at)
    AND NOT EXISTS (SELECT 1 FROM billing_import_runs u WHERE u.id = r.id)
) AS usage;

-- InsertBillingImportReservation records the requests that an attempt reserved before it calls
-- the provider.
-- name: InsertBillingImportReservation :exec
INSERT INTO billing_import_reservations (id, source, requests, reserved_at) VALUES ($1, $2, $3, $4);

-- PendingBillingImportReservation reports whether an attempt of a source reserved requests at or
-- after since and is not recorded yet: it is still running.
-- name: PendingBillingImportReservation :one
SELECT EXISTS (
  SELECT 1 FROM billing_import_reservations r
  WHERE r.source = sqlc.arg(source) AND r.reserved_at >= sqlc.arg(since)
    AND NOT EXISTS (SELECT 1 FROM billing_import_runs u WHERE u.id = r.id)
) AS pending;

-- BillingImportRunKeySucceeded reports whether an attempt of a source with the run key succeeded.
-- name: BillingImportRunKeySucceeded :one
SELECT EXISTS (
  SELECT 1 FROM billing_import_runs WHERE source = $1 AND run_key = $2 AND outcome = 'succeeded'
) AS succeeded;

-- LockBillingImportSource takes a transaction-scoped advisory lock on the imports of a source, so
-- that attempts reserve requests one at a time.
-- name: LockBillingImportSource :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(lock_key)::text, 0));

-- name: CountBillingImportRunsByKey :one
SELECT COUNT(*) FROM billing_import_runs WHERE source = $1 AND run_key = $2;

-- LastBillingImportRun returns the newest attempt of a source, only among the successes unless
-- include_failed is true.
-- name: LastBillingImportRun :one
SELECT id, source, run_key, outcome, error_kind, requests, bytes_billed, occurred_at FROM billing_import_runs
WHERE source = sqlc.arg(source) AND (sqlc.arg(include_failed)::boolean OR outcome = 'succeeded')
ORDER BY occurred_at DESC, id DESC
LIMIT 1;

-- InsertImportedCostRevision writes nothing when an attempt of the same job wrote the key.
-- name: InsertImportedCostRevision :execrows
INSERT INTO imported_cost_revisions (
  id, source, provider, billing_month, service, charge_type, category, starts_on, ends_on, amount_minor, currency, kind,
  run_id, run_key, recorded_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
ON CONFLICT (source, provider, billing_month, service, charge_type, run_key) DO NOTHING;

-- name: UpsertImportedCostHead :exec
INSERT INTO imported_cost_heads (source, provider, billing_month, service, charge_type, revision_id) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (source, provider, billing_month, service, charge_type) DO UPDATE SET revision_id = excluded.revision_id;

-- ListImportedCostHeads returns the newest revision of every key, of one source unless source is
-- empty and of the billing months months unless it is empty.
-- name: ListImportedCostHeads :many
SELECT r.id, r.source, r.provider, r.billing_month, r.service, r.charge_type, r.category, r.starts_on, r.ends_on, r.amount_minor,
  r.currency, r.kind, r.run_id, r.run_key, r.recorded_at
FROM imported_cost_heads h JOIN imported_cost_revisions r ON r.id = h.revision_id
WHERE (sqlc.arg(source)::text = '' OR h.source = sqlc.arg(source))
  AND (cardinality(sqlc.arg(months)::text[]) = 0 OR h.billing_month = ANY(sqlc.arg(months)::text[]))
ORDER BY h.source, h.provider, h.billing_month, h.service, h.charge_type;

-- LockImportedCostHeads locks the heads of a source's billing months, so that two imports of
-- the source compare and write one after the other.
-- name: LockImportedCostHeads :exec
SELECT 1 FROM imported_cost_heads
WHERE source = sqlc.arg(source) AND billing_month = ANY(sqlc.arg(months)::text[])
FOR UPDATE;

-- The income records (ADR-0067 section 8). income_movements is written once per (provider,
-- provider_movement_id); the totals read it on every request.

-- InsertIncomeMovement writes nothing when the movement is already recorded.
-- name: InsertIncomeMovement :execrows
INSERT INTO income_movements (
  id, provider, provider_movement_id, kind, parent_movement_id, subscription_id, tip_id, source, occurred_at,
  occurred_on, covers_starts_on, covers_ends_on, gross_minor, fee_minor, net_minor, currency, recorded_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
ON CONFLICT (provider, provider_movement_id) DO NOTHING;

-- name: FindIncomeMovementID :one
SELECT id, source FROM income_movements WHERE provider = $1 AND provider_movement_id = $2;

-- KnownIncomeMovements returns the provider IDs among ids that are recorded.
-- name: KnownIncomeMovements :many
SELECT provider_movement_id FROM income_movements
WHERE provider = sqlc.arg(provider) AND provider_movement_id = ANY(sqlc.arg(ids)::text[]);

-- ListIncomeMovementsInWindow returns the movements whose place in the totals can meet the
-- dates from starts_on to ends_on: those on the dates, the payments whose period meets them,
-- and the movements on or before ends_on of a payment whose period ends on or after starts_on,
-- with the period of their payment.
-- name: ListIncomeMovementsInWindow :many
SELECT m.kind, m.source, m.occurred_on, m.covers_starts_on, m.covers_ends_on, m.gross_minor, m.fee_minor, m.net_minor, m.currency,
  p.covers_starts_on AS parent_covers_starts_on, p.covers_ends_on AS parent_covers_ends_on
FROM income_movements m LEFT JOIN income_movements p ON p.id = m.parent_movement_id
WHERE (m.occurred_on >= sqlc.arg(starts_on)::date AND m.occurred_on <= sqlc.arg(ends_on)::date)
  OR (m.covers_starts_on <= sqlc.arg(ends_on)::date AND m.covers_ends_on >= sqlc.arg(starts_on)::date)
  OR (m.occurred_on <= sqlc.arg(ends_on)::date AND p.covers_ends_on >= sqlc.arg(starts_on)::date)
ORDER BY m.occurred_on, m.id;

-- ListIncomeMovements returns up to lim movements on the dates from starts_on to ends_on, of
-- kind unless it is empty, newest first, before the movement before unless it is empty.
-- name: ListIncomeMovements :many
SELECT m.id, m.provider, m.provider_movement_id, m.kind, m.subscription_id, m.tip_id, m.source, m.occurred_at, m.occurred_on, m.covers_starts_on,
  m.covers_ends_on, m.gross_minor, m.fee_minor, m.net_minor, m.currency, m.recorded_at, p.provider_movement_id AS parent_provider_movement_id
FROM income_movements m LEFT JOIN income_movements p ON p.id = m.parent_movement_id
WHERE m.occurred_on >= sqlc.arg(starts_on)::date AND m.occurred_on <= sqlc.arg(ends_on)::date
  AND (sqlc.arg(kind)::text = '' OR m.kind = sqlc.arg(kind)::text)
  AND (sqlc.narg(before)::uuid IS NULL
    OR (m.occurred_at, m.id) < (SELECT b.occurred_at, b.id FROM income_movements b WHERE b.id = sqlc.narg(before)::uuid))
ORDER BY m.occurred_at DESC, m.id DESC
LIMIT sqlc.arg(lim);

-- The data upgrade step finance.income_sources (ADR-0023 section 5): the rows recorded before
-- the column source. A movement of a subscription is of the subscriptions, and a refund, a
-- chargeback, or a reversal takes the source of its payment; each statement rewrites up to lim
-- rows, and none once every row has its source.

-- name: UpgradeIncomeSubscriptionSources :execrows
UPDATE income_movements SET source = 'subscription'
WHERE id IN (
  SELECT id FROM income_movements WHERE source = 'unknown' AND subscription_id IS NOT NULL ORDER BY id LIMIT sqlc.arg(lim)::integer
);

-- name: UpgradeIncomeChildSources :execrows
UPDATE income_movements c SET source = p.source
FROM income_movements p
WHERE p.id = c.parent_movement_id AND c.id IN (
  SELECT x.id FROM income_movements x JOIN income_movements y ON y.id = x.parent_movement_id
  WHERE x.source <> y.source ORDER BY x.id LIMIT sqlc.arg(lim)::integer
);

-- The exchange rates (ADR-0067, section 24): written once, read whole or by pair.

-- name: InsertExchangeRate :exec
INSERT INTO exchange_rates (
  id, from_currency, to_currency, rate, effective_on, source, provider_name, provider_url, recorded_by_user_id, recorded_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- InsertPluginExchangeRate records a plugin's rate unless the pair has one of its effective_on:
-- the first recorded of a day stays, whatever runs overlap (ADR-0067, section 24).
-- name: InsertPluginExchangeRate :exec
INSERT INTO exchange_rates (
  id, from_currency, to_currency, rate, effective_on, source, provider_name, provider_url, recorded_by_user_id, recorded_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (from_currency, to_currency, effective_on) WHERE source = 'plugin' DO NOTHING;

-- name: ListAllExchangeRates :many
SELECT id, from_currency, to_currency, rate, effective_on, source, provider_name, provider_url, recorded_by_user_id, recorded_at
FROM exchange_rates
ORDER BY id;

-- ListExchangeRatesOfPair returns up to lim rates of one pair, the last recorded first, before
-- the rate before (NULL for the first page).
-- name: ListExchangeRatesOfPair :many
SELECT id, from_currency, to_currency, rate, effective_on, source, provider_name, provider_url, recorded_by_user_id, recorded_at
FROM exchange_rates
WHERE from_currency = sqlc.arg(from_currency) AND to_currency = sqlc.arg(to_currency)
  AND (sqlc.narg(before)::uuid IS NULL OR id < sqlc.narg(before)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(lim);
