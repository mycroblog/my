-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Desired-state schema for SQLite (ADR-0023): the tables of the finance module
-- (their data model: the package comment of internal/app/finance). schema/README.md describes the layout
-- and the conventions of this directory.

-- ---------------------------------------------------------------------------------------------
-- finance: the instance's costs (FR-901, FR-902, ADR-0067). Owned by
-- internal/app/finance. Dates are calendar dates (the logical type date): TEXT as YYYY-MM-DD,
-- which date() gives back unchanged only for a real date.
-- ---------------------------------------------------------------------------------------------

-- Resource: a cost item, paid once on starts_on or every interval weeks, months, or years from
-- it. The schedule and the start never change. created_by_user_id is NULL for the CLI.
CREATE TABLE cost_items (
  id TEXT NOT NULL PRIMARY KEY,
  schedule TEXT NOT NULL CHECK (schedule IN ('once', 'weeks', 'months', 'years')),
  interval INTEGER NOT NULL,
  starts_on TEXT NOT NULL CHECK (date(starts_on) IS starts_on),
  created_by_user_id TEXT,
  created_at INTEGER NOT NULL,
  CHECK ((schedule = 'once' AND interval = 1) OR (schedule <> 'once' AND interval BETWEEN 1 AND 99))
) STRICT;

-- Event (revision): the name, provider, category, and memo of a cost item; the newest row is
-- current (cost_item_heads). provider_normalized groups the breakdown (NFKC, lower case). memo is
-- '' for none.
CREATE TABLE cost_item_label_revisions (
  id TEXT NOT NULL PRIMARY KEY,
  cost_item_id TEXT NOT NULL,
  name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  provider TEXT NOT NULL CHECK (length(provider) BETWEEN 1 AND 100),
  provider_normalized TEXT NOT NULL,
  category TEXT NOT NULL CHECK (category IN (
    'compute', 'database', 'storage', 'network', 'domain', 'email', 'software', 'other'
  )),
  memo TEXT NOT NULL,
  revised_by_user_id TEXT,
  revised_at INTEGER NOT NULL
) STRICT;
CREATE INDEX cost_item_label_revisions_cost_item_id_id ON cost_item_label_revisions (cost_item_id, id DESC);

-- Event (revision): the price of the payments of a cost item on or after effective_on, in the
-- minor unit of an ISO 4217 currency. Of the rows of the same effective_on, the last recorded
-- (the largest id) applies. The first row starts on the item's starts_on.
CREATE TABLE cost_item_price_revisions (
  id TEXT NOT NULL PRIMARY KEY,
  cost_item_id TEXT NOT NULL,
  effective_on TEXT NOT NULL CHECK (date(effective_on) IS effective_on),
  amount_minor INTEGER NOT NULL CHECK (amount_minor >= 0),
  currency TEXT NOT NULL CHECK (currency GLOB '[A-Z][A-Z][A-Z]'),
  revised_by_user_id TEXT,
  revised_at INTEGER NOT NULL
) STRICT;
CREATE INDEX cost_item_price_revisions_cost_item_id_id ON cost_item_price_revisions (cost_item_id, id);

-- Event: the end of a cost item changed: no payment after ends_on (included), or no end for
-- NULL. The newest row is current (cost_item_heads).
CREATE TABLE cost_item_end_changes (
  id TEXT NOT NULL PRIMARY KEY,
  cost_item_id TEXT NOT NULL,
  ends_on TEXT CHECK (ends_on IS NULL OR date(ends_on) IS ends_on),
  changed_by_user_id TEXT,
  changed_at INTEGER NOT NULL
) STRICT;
CREATE INDEX cost_item_end_changes_cost_item_id_id ON cost_item_end_changes (cost_item_id, id DESC);

-- Event: a cost item was canceled, which removes it from every period, past ones included.
-- There is no undo.
CREATE TABLE cost_item_cancellations (
  id TEXT NOT NULL PRIMARY KEY,
  cost_item_id TEXT NOT NULL,
  canceled_by_user_id TEXT,
  canceled_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX cost_item_cancellations_cost_item_id ON cost_item_cancellations (cost_item_id);

-- Projection of the label revisions, end changes, and cancellations: the current label and end
-- of each cost item. A row means the item is not canceled; ends_on is NULL for no end.
CREATE TABLE cost_item_heads (
  cost_item_id TEXT NOT NULL PRIMARY KEY,
  label_revision_id TEXT NOT NULL,
  ends_on TEXT CHECK (ends_on IS NULL OR date(ends_on) IS ends_on)
) STRICT;

-- Event: one attempt of a billing import (ADR-0068 §5), succeeded or failed with error_kind
-- ('none' for a success). run_key is the idempotency key of its job, which every retry shares.
-- requests counts the billed API requests the attempt made: the caps of §4 sum them by UTC day
-- and UTC month of occurred_at.
CREATE TABLE billing_import_runs (
  id TEXT NOT NULL PRIMARY KEY,
  source TEXT NOT NULL CHECK (source IN ('aws', 'gcp', 'cloudflare', 'plugin')),
  run_key TEXT NOT NULL,
  outcome TEXT NOT NULL CHECK (outcome IN ('succeeded', 'failed')),
  error_kind TEXT NOT NULL CHECK (error_kind IN (
    'none', 'permission', 'not_enabled', 'not_found', 'throttled', 'request_cap', 'bytes_cap',
    'invalid_response', 'unavailable'
  )),
  requests INTEGER NOT NULL CHECK (requests >= 0),
  bytes_billed INTEGER NOT NULL CHECK (bytes_billed >= 0),
  occurred_at INTEGER NOT NULL,
  CHECK ((outcome = 'succeeded') = (error_kind = 'none'))
) STRICT;
CREATE INDEX billing_import_runs_source_occurred_at ON billing_import_runs (source, occurred_at);
CREATE INDEX billing_import_runs_run_key ON billing_import_runs (run_key);

-- Event: the billed requests that an attempt of a billing import reserved before it called the
-- provider (ADR-0068 §4), at most what the caps left. id is the attempt's billing_import_runs.id:
-- until the attempt is recorded, its reservation counts toward the caps in place of its
-- requests, so that attempts running at the same time cannot together exceed the caps.
CREATE TABLE billing_import_reservations (
  id TEXT NOT NULL PRIMARY KEY,
  source TEXT NOT NULL CHECK (source IN ('aws', 'gcp', 'cloudflare', 'plugin')),
  requests INTEGER NOT NULL CHECK (requests >= 0),
  reserved_at INTEGER NOT NULL
) STRICT;
CREATE INDEX billing_import_reservations_source_reserved_at ON billing_import_reservations (source, reserved_at);

-- Event (revision): the amount of a provider's charges of one billing month (YYYY-MM in the
-- provider's time zone), service, and charge type, spread over [starts_on, ends_on], recorded
-- when the value or its kind changed. provider is the name that the source gave the provider of the
-- charges, '' for the source's own name (a plugin that aggregates several providers names them). The newest row of a key is current (imported_cost_heads).
-- The attempts of one job write a key once (the unique run_key).
CREATE TABLE imported_cost_revisions (
  id TEXT NOT NULL PRIMARY KEY,
  source TEXT NOT NULL CHECK (source IN ('aws', 'gcp', 'cloudflare', 'plugin')),
  billing_month TEXT NOT NULL CHECK (billing_month GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]'),
  service TEXT NOT NULL CHECK (length(service) BETWEEN 1 AND 200),
  charge_type TEXT NOT NULL CHECK (charge_type IN (
    'usage', 'credit', 'refund', 'tax', 'support', 'fee', 'adjustment', 'other'
  )),
  category TEXT NOT NULL CHECK (category IN (
    'compute', 'database', 'storage', 'network', 'domain', 'email', 'software', 'other'
  )),
  starts_on TEXT NOT NULL CHECK (date(starts_on) IS starts_on),
  ends_on TEXT NOT NULL CHECK (date(ends_on) IS ends_on),
  amount_minor INTEGER NOT NULL,
  currency TEXT NOT NULL CHECK (currency GLOB '[A-Z][A-Z][A-Z]'),
  kind TEXT NOT NULL CHECK (kind IN ('estimate', 'final', 'correction')),
  run_id TEXT NOT NULL,
  run_key TEXT NOT NULL,
  recorded_at INTEGER NOT NULL,
  provider TEXT NOT NULL DEFAULT '' CHECK (length(provider) <= 100),
  CHECK (starts_on <= ends_on)
) STRICT;
CREATE UNIQUE INDEX imported_cost_revisions_key_run_key ON imported_cost_revisions (source, provider, billing_month, service, charge_type, run_key);

-- Projection of imported_cost_revisions: the newest revision of each key, updated in the
-- transaction that adds the revision.
CREATE TABLE imported_cost_heads (
  source TEXT NOT NULL CHECK (source IN ('aws', 'gcp', 'cloudflare', 'plugin')),
  billing_month TEXT NOT NULL,
  service TEXT NOT NULL,
  charge_type TEXT NOT NULL CHECK (charge_type IN (
    'usage', 'credit', 'refund', 'tax', 'support', 'fee', 'adjustment', 'other'
  )),
  revision_id TEXT NOT NULL,
  provider TEXT NOT NULL DEFAULT '' CHECK (length(provider) <= 100),
  PRIMARY KEY (source, provider, billing_month, service, charge_type)
) STRICT;

-- Event: a money movement on the payment provider's account (ADR-0067 §12, §18): a payment, a
-- refund, a chargeback, its reversal, or a fee that belongs to no payment, recorded once per
-- (provider, provider_movement_id) when its amounts are final, with its gross, fee, and net in the minor
-- unit of its currency. occurred_on is occurred_at as a date in the provider's reporting time
-- zone; covers_* is the billing period of a payment. parent_movement_id is the payment of a
-- refund, a chargeback, or a reversal. subscription_id refers to the subscription without a
-- foreign key (NULL for a fee), and tip_id to the tip (ADR-0162) of a one_time movement while
-- its record is kept; no row holds a user. source tells a movement of our subscriptions
-- (subscription) and of our tips (one_time, ADR-0162) from one of neither (unknown: a payment
-- taken outside my, a fee of no subscription); a refund, a chargeback, or a reversal has the
-- source of its payment. The rows recorded before the column default to unknown, and the data
-- upgrade step finance.income_sources gives them their source.
CREATE TABLE income_movements (
  id TEXT NOT NULL PRIMARY KEY,
  provider TEXT NOT NULL CHECK (provider IN ('stripe', 'payjp', 'fake')),
  provider_movement_id TEXT NOT NULL CHECK (length(provider_movement_id) BETWEEN 1 AND 255),
  kind TEXT NOT NULL CHECK (kind IN ('payment', 'refund', 'chargeback', 'chargeback_reversal', 'fee')),
  parent_movement_id TEXT,
  subscription_id TEXT,
  tip_id TEXT,
  source TEXT NOT NULL DEFAULT 'unknown' CHECK (source IN ('subscription', 'one_time', 'unknown')),
  occurred_at INTEGER NOT NULL,
  occurred_on TEXT NOT NULL CHECK (date(occurred_on) IS occurred_on),
  covers_starts_on TEXT CHECK (date(covers_starts_on) IS covers_starts_on),
  covers_ends_on TEXT CHECK (date(covers_ends_on) IS covers_ends_on),
  gross_minor INTEGER NOT NULL,
  fee_minor INTEGER NOT NULL,
  net_minor INTEGER NOT NULL,
  currency TEXT NOT NULL CHECK (currency GLOB '[A-Z][A-Z][A-Z]'),
  recorded_at INTEGER NOT NULL,
  CHECK (net_minor = gross_minor - fee_minor),
  CHECK ((covers_starts_on IS NULL) = (covers_ends_on IS NULL)),
  CHECK (covers_starts_on IS NULL OR (kind = 'payment' AND covers_starts_on <= covers_ends_on)),
  CHECK (parent_movement_id IS NULL OR kind IN ('refund', 'chargeback', 'chargeback_reversal')),
  CHECK (tip_id IS NULL OR source = 'one_time')
) STRICT;
CREATE UNIQUE INDEX income_movements_provider_movement_id ON income_movements (provider, provider_movement_id);
CREATE INDEX income_movements_occurred_on ON income_movements (occurred_on);

-- Event: an exchange rate (ADR-0067 §24): one unit of from_currency is worth rate units of
-- to_currency on and after effective_on, until a rate of the two currencies (in either direction)
-- of a later date; of the rows of one effective_on, the last recorded applies, and a pair has one
-- plugin rate per effective_on, the first recorded (exchange_rates_plugin_day). rate is a decimal
-- above zero in its canonical form (no leading or trailing zeros). A native rate was entered by
-- recorded_by_user_id (NULL for the CLI) and names no provider; a plugin's rate names the provider
-- it came from and its https URL ('' for none).
CREATE TABLE exchange_rates (
  id TEXT NOT NULL PRIMARY KEY,
  from_currency TEXT NOT NULL CHECK (from_currency GLOB '[A-Z][A-Z][A-Z]'),
  to_currency TEXT NOT NULL CHECK (to_currency GLOB '[A-Z][A-Z][A-Z]'),
  rate TEXT NOT NULL CHECK (length(rate) BETWEEN 1 AND 25 AND rate NOT GLOB '*[^0-9.]*' AND rate <> '0'),
  effective_on TEXT NOT NULL CHECK (date(effective_on) IS effective_on),
  source TEXT NOT NULL CHECK (source IN ('native', 'plugin')),
  provider_name TEXT NOT NULL CHECK (length(provider_name) <= 100),
  provider_url TEXT NOT NULL CHECK (length(provider_url) <= 2048),
  recorded_by_user_id TEXT,
  recorded_at INTEGER NOT NULL,
  CHECK (from_currency <> to_currency),
  CHECK ((source = 'native') = (provider_name = '')),
  CHECK (source = 'plugin' OR provider_url = '')
) STRICT;
CREATE INDEX exchange_rates_pair_id ON exchange_rates (from_currency, to_currency, id DESC);
CREATE UNIQUE INDEX exchange_rates_plugin_day ON exchange_rates (from_currency, to_currency, effective_on) WHERE source = 'plugin';
