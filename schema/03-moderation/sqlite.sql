-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Desired-state schema for SQLite (ADR-0023): the tables of the moderation module
-- (their data model: the package comment of internal/domain/moderation). schema/README.md describes the layout
-- and the conventions of this directory.

-- ---------------------------------------------------------------------------------------------
-- moderation: actions on accounts and domains, the restrictions they impose, and reports
-- (project/architecture/federation.md §1). Owned by internal/app/moderation.
-- ---------------------------------------------------------------------------------------------

-- Event: a moderation action on an account. A ban never expires.
CREATE TABLE moderation_actions (
  id TEXT NOT NULL PRIMARY KEY,
  target_account_id TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN (
    'warn', 'mark_statuses_sensitive', 'delete_statuses', 'force_sensitive', 'limit',
    'restrict_posting', 'restrict_interaction', 'disable_login', 'suspend', 'ban'
  )),
  reason_category TEXT NOT NULL CHECK (reason_category IN ('spam', 'legal', 'violation', 'other')),
  public_reason TEXT,
  private_note TEXT,
  report_id TEXT,
  issuer TEXT NOT NULL CHECK (issuer IN ('moderator')),
  issued_by_user_id TEXT,
  notify_target INTEGER NOT NULL CHECK (notify_target IN (0, 1)),
  expires_at INTEGER,
  issued_at INTEGER NOT NULL,
  CHECK (kind <> 'ban' OR expires_at IS NULL),
  CHECK (expires_at IS NULL OR expires_at > issued_at)
) STRICT;
CREATE INDEX moderation_actions_target_account_id_id ON moderation_actions (target_account_id, id DESC);
CREATE INDEX moderation_actions_report_id ON moderation_actions (report_id);

-- Event: a moderation action on an account was lifted. Expiry is not a lift.
-- lifted_by_user_id is NULL for the system.
CREATE TABLE moderation_action_lifts (
  action_id TEXT NOT NULL PRIMARY KEY,
  lifted_by_user_id TEXT,
  reason TEXT,
  lifted_at INTEGER NOT NULL
) STRICT;

-- Projection: the restrictions that the actions on an account impose, one row per restriction
-- and action, until effective_until (NULL: until lifted).
CREATE TABLE account_restrictions (
  account_id TEXT NOT NULL,
  restriction TEXT NOT NULL CHECK (restriction IN (
    'login', 'post', 'interact', 'visibility_ceiling_private', 'public_discovery',
    'unsolicited_reach', 'media_sensitive', 'profile_view', 'federation', 'media_fetch',
    'report_intake'
  )),
  source_action_id TEXT NOT NULL,
  effective_until INTEGER,
  PRIMARY KEY (account_id, restriction, source_action_id)
) STRICT;
CREATE INDEX account_restrictions_source_action_id ON account_restrictions (source_action_id);
-- The removal of expired rows, which tells the end of expired suspensions (ADR-0058 §6).
CREATE INDEX account_restrictions_effective_until ON account_restrictions (effective_until);

-- Event: a moderation action on a domain and its subdomains. issued_by_user_id is NULL for the
-- CLI.
CREATE TABLE domain_moderation_actions (
  id TEXT NOT NULL PRIMARY KEY,
  domain TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('limit', 'suspend', 'reject_media', 'reject_reports', 'force_sensitive')),
  public_comment TEXT,
  private_note TEXT,
  obfuscate INTEGER NOT NULL CHECK (obfuscate IN (0, 1)),
  issued_by_user_id TEXT,
  expires_at INTEGER,
  issued_at INTEGER NOT NULL,
  CHECK (expires_at IS NULL OR expires_at > issued_at)
) STRICT;
CREATE INDEX domain_moderation_actions_domain_id ON domain_moderation_actions (domain, id DESC);

-- Event: a domain action was lifted. lifted_by_user_id is NULL for the CLI.
CREATE TABLE domain_moderation_action_lifts (
  action_id TEXT NOT NULL PRIMARY KEY,
  lifted_by_user_id TEXT,
  lifted_at INTEGER NOT NULL
) STRICT;

-- Projection: the restrictions that the actions on a domain impose on it and its subdomains,
-- until effective_until (NULL: until lifted).
CREATE TABLE domain_restrictions (
  domain TEXT NOT NULL,
  restriction TEXT NOT NULL CHECK (restriction IN (
    'public_discovery', 'unsolicited_reach', 'profile_view', 'federation', 'media_fetch',
    'report_intake', 'media_sensitive'
  )),
  source_action_id TEXT NOT NULL,
  effective_until INTEGER,
  PRIMARY KEY (domain, restriction, source_action_id)
) STRICT;
CREATE INDEX domain_restrictions_source_action_id ON domain_restrictions (source_action_id);

-- Resource: a report of an account. uri is the id of a received Flag (or the URI synthesized
-- for a Flag without one), NULL for a local report.
CREATE TABLE reports (
  id TEXT NOT NULL PRIMARY KEY,
  uri TEXT,
  reporter_account_id TEXT NOT NULL,
  target_account_id TEXT NOT NULL,
  category TEXT NOT NULL CHECK (category IN ('spam', 'legal', 'violation', 'other')),
  comment TEXT NOT NULL,
  forwarded INTEGER NOT NULL CHECK (forwarded IN (0, 1)),
  filed_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX reports_uri ON reports (uri);
CREATE INDEX reports_target_account_id_id ON reports (target_account_id, id);
-- A reporter lists their own reports.
CREATE INDEX reports_reporter_account_id_id ON reports (reporter_account_id, id);

-- Resource (child of a report): the statuses a report points at.
CREATE TABLE report_statuses (
  report_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  PRIMARY KEY (report_id, status_id)
) STRICT;

-- Resource (child of a report): the instance rules a local report of the violation category
-- cites. A rule keeps its ID across revisions (instance_rules).
CREATE TABLE report_rule_citations (
  report_id TEXT NOT NULL,
  rule_id TEXT NOT NULL,
  PRIMARY KEY (report_id, rule_id)
) STRICT;

-- Resource (child of a report): the voice chat room a report points at, with the revision of its
-- settings at the time of the report (ADR-0100 §11). The room's tables are the voice module's.
CREATE TABLE report_voice_rooms (
  report_id TEXT NOT NULL PRIMARY KEY,
  room_id TEXT NOT NULL,
  revision_id TEXT NOT NULL
) STRICT;
CREATE INDEX report_voice_rooms_room_id ON report_voice_rooms (room_id);

-- Resource (child of a report): the event that a local report points at, with the revision of its
-- settings that the reporter saw (ADR-0161 §14). The event and its revisions are the gathering
-- module's; the report targets the event's organizer.
CREATE TABLE report_gatherings (
  report_id TEXT NOT NULL PRIMARY KEY,
  gathering_id TEXT NOT NULL,
  revision_id TEXT NOT NULL
) STRICT;
CREATE INDEX report_gatherings_gathering_id ON report_gatherings (gathering_id);

-- Resource (child of a report): the decision of a hook that filed the report (ADR-0147 §7). The
-- unique decision keeps a job that runs again from filing a second report. hook and reason_code
-- are immutable facts copied from the decision, so a report still says it was automated and why
-- after the decision's retention removed it. reason_code is '' for none.
CREATE TABLE report_hook_origins (
  report_id TEXT NOT NULL PRIMARY KEY,
  hook_decision_id TEXT NOT NULL,
  hook TEXT NOT NULL CHECK (hook IN ('inbound.status', 'inbound.follow', 'signup.check', 'media.check', 'local.status', 'inbound.actor', 'local.profile')),
  reason_code TEXT NOT NULL CHECK (reason_code IN ('', 'spam', 'harassment', 'sexual', 'violence', 'illegal', 'malware', 'other'))
) STRICT;
CREATE UNIQUE INDEX report_hook_origins_hook_decision_id ON report_hook_origins (hook_decision_id);

-- Projection: whether a report is open, how it was resolved, and who handles it. outcome is
-- that of the latest resolution, set exactly when the report is resolved.
CREATE TABLE report_states (
  report_id TEXT NOT NULL PRIMARY KEY,
  state TEXT NOT NULL CHECK (state IN ('open', 'resolved')),
  outcome TEXT CHECK (outcome IN ('actioned', 'dismissed')),
  assignee_user_id TEXT,
  since INTEGER NOT NULL,
  CHECK ((state = 'resolved') = (outcome IS NOT NULL))
) STRICT;
CREATE INDEX report_states_state_report_id ON report_states (state, report_id);
-- The moderators list the reports assigned to one of them.
CREATE INDEX report_states_assignee_user_id_report_id ON report_states (assignee_user_id, report_id);

-- Event: a moderator took a report, or gave it up (assignee_user_id NULL).
-- assigned_by_user_id is NULL for the CLI.
CREATE TABLE report_assignments (
  id TEXT NOT NULL PRIMARY KEY,
  report_id TEXT NOT NULL,
  assignee_user_id TEXT,
  assigned_by_user_id TEXT,
  assigned_at INTEGER NOT NULL
) STRICT;
CREATE INDEX report_assignments_report_id_id ON report_assignments (report_id, id DESC);

-- Event: a moderator resolved a report. resolved_by_user_id is NULL for the CLI.
CREATE TABLE report_resolutions (
  id TEXT NOT NULL PRIMARY KEY,
  report_id TEXT NOT NULL,
  outcome TEXT NOT NULL CHECK (outcome IN ('actioned', 'dismissed')),
  resolved_by_user_id TEXT,
  resolved_at INTEGER NOT NULL
) STRICT;
CREATE INDEX report_resolutions_report_id_id ON report_resolutions (report_id, id DESC);

-- Event: a moderator forwarded a report after it was filed, as a Flag of the instance actor to the
-- target's server (FR-709, ADR-0058 §6). A report is forwarded at most once: reports.forwarded is
-- the reporter's choice when it was filed, and a report forwarded then has no row here.
-- comment is the text that the moderator wrote for the target's server, '' for none; it is the
-- Flag's content, which never carries the reporter's comment.
-- forwarded_by_user_id is NULL for the CLI.
CREATE TABLE report_forwards (
  id TEXT NOT NULL PRIMARY KEY,
  report_id TEXT NOT NULL,
  comment TEXT NOT NULL DEFAULT '',
  forwarded_by_user_id TEXT,
  forwarded_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX report_forwards_report_id ON report_forwards (report_id);

-- moderation and content: actions on statuses (#364) ------------------------------------------

-- Event child: a status that an action on statuses (delete_statuses, mark_statuses_sensitive)
-- acts on. The status is the target account's.
CREATE TABLE moderation_action_statuses (
  action_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  PRIMARY KEY (action_id, status_id)
) STRICT;

-- moderation: notes on reports and their reopenings (#333) -------------------------------------

-- Event: a moderator reopened a resolved report. reopened_by_user_id is NULL for the CLI.
CREATE TABLE report_reopenings (
  id TEXT NOT NULL PRIMARY KEY,
  report_id TEXT NOT NULL,
  reopened_by_user_id TEXT,
  reopened_at INTEGER NOT NULL
) STRICT;
CREATE INDEX report_reopenings_report_id_id ON report_reopenings (report_id, id DESC);

-- Event: a moderator's internal note on a report, shown to the moderators only.
-- author_user_id is NULL for the CLI.
CREATE TABLE report_notes (
  id TEXT NOT NULL PRIMARY KEY,
  report_id TEXT NOT NULL,
  author_user_id TEXT,
  body TEXT NOT NULL,
  written_at INTEGER NOT NULL
) STRICT;
CREATE INDEX report_notes_report_id_id ON report_notes (report_id, id);

-- moderation: the audit log (ADR-0058). Owned by internal/app/moderation.
-- ---------------------------------------------------------------------------------------------

-- Event: one administrative operation, appended in the transaction of the operation by the
-- moderation module's projector. Never updated; only the retention cleanup deletes rows
-- (ADR-0058). target_label copies the target's display name, so that the entry stays readable
-- after the target is erased. source_event_id is the row of the source event, which holds the
-- reasons and notes. actor_user_id is set exactly for a user actor (the CLI acts as no user).
CREATE TABLE audit_log_entries (
  id TEXT NOT NULL PRIMARY KEY,
  actor_kind TEXT NOT NULL CHECK (actor_kind IN ('user', 'cli', 'system', 'remote')),
  actor_user_id TEXT,
  action TEXT NOT NULL CHECK (action IN (
    'account_action_issued', 'account_action_lifted', 'domain_action_issued',
    'domain_action_lifted', 'report_assigned', 'report_unassigned', 'report_resolved',
    'report_reopened', 'report_note_added', 'report_forwarded',
    'registration_approved', 'registration_rejected', 'setting_changed', 'text_changed',
    'rule_added', 'rule_revised', 'rule_moved', 'rule_retired', 'role_granted', 'role_revoked',
    'role_created', 'role_updated', 'role_deleted', 'appeal_upheld',
    'appeal_overturned', 'account_deletion_canceled',
    'revealed_private_data', 'signup_block_added', 'signup_block_lifted', 'two_factor_disabled', 'hook_decision_applied', 'hook_decision_overridden', 'hook_appeal_upheld',
    'password_reset_link_issued',
    'email_suppression_lifted', 'account_moved',
    'custom_emoji_created', 'custom_emoji_image_replaced', 'custom_emoji_copied', 'custom_emoji_updated',
    'custom_emoji_enabled', 'custom_emoji_disabled', 'custom_emoji_deleted',
    'webhook_created', 'webhook_updated', 'webhook_deleted', 'webhook_enabled', 'webhook_disabled',
    'webhook_secret_rotated', 'announcement_created', 'announcement_updated',
    'announcement_published', 'announcement_withdrawn', 'announcement_deleted',
    'invite_created', 'invite_revoked',
    'relay_added', 'relay_followed', 'relay_unfollowed', 'relay_removed', 'relay_accepted', 'relay_rejected',
    'status_refetch_queued', 'account_statuses_refetch_queued', 'domain_statuses_refetch_queued',
    'billing_import_queued',
    'cost_item_created', 'cost_item_relabeled', 'cost_item_price_revised', 'cost_item_end_changed', 'cost_item_deleted',
    'supporter_program_enabled', 'supporter_program_disabled', 'supporter_tips_enabled', 'supporter_tips_revised',
    'supporter_tips_disabled', 'supporter_plan_created', 'supporter_plan_revised',
    'supporter_plan_retired', 'supporter_subscription_ended',
    'custom_emoji_request_submitted', 'custom_emoji_request_withdrawn', 'custom_emoji_request_approved',
    'custom_emoji_request_rejected', 'payment_reconcile_queued',
    'oauth_client_disabled', 'oauth_client_enabled', 'oauth_client_host_denied', 'oauth_client_host_allowed',
    'service_closure_announced', 'service_closure_withdrawn', 'service_closure_closed', 'service_closure_delivery_completed',
    'voice_room_ended', 'login_provider_created', 'login_provider_updated', 'login_provider_deleted',
    'login_provider_enabled', 'login_provider_disabled', 'login_provider_secret_rotated',
    'link_card_domain_fetch_stopped', 'link_card_domain_images_stopped', 'link_card_domain_robots_ignored',
    'link_card_domain_rule_removed', 'link_card_refetch_queued',
    'instance_marked_available', 'delivery_revealed', 'account_deliveries_viewed',
    'domain_allow_added', 'domain_allow_removed',
    'domain_list_subscription_created', 'domain_list_subscription_updated', 'domain_list_subscription_deleted',
    'domain_list_draft_accepted', 'domain_list_draft_rejected', 'domain_list_fetch_queued',
    'event_canceled', 'exchange_rate_added'
  )),
  target_kind TEXT NOT NULL CHECK (target_kind IN (
    'account', 'status', 'domain', 'report', 'appeal', 'user', 'role', 'setting', 'rule',
    'signup_block', 'custom_emoji', 'webhook', 'announcement', 'invite', 'relay', 'billing_source',
    'cost_item', 'supporter_program', 'supporter_plan', 'supporter_subscription', 'custom_emoji_request',
    'payment_provider', 'oauth_client', 'oauth_client_host', 'instance', 'voice_room', 'login_provider',
    'link_card_domain', 'link_card', 'hook_decision',
    'domain_allow', 'domain_list_subscription', 'event', 'exchange_rate'
  )),
  target_id TEXT NOT NULL,
  target_label TEXT NOT NULL,
  source_event_id TEXT,
  occurred_at INTEGER NOT NULL,
  CHECK ((actor_kind = 'user') = (actor_user_id IS NOT NULL))
) STRICT;
CREATE INDEX audit_log_entries_target_kind_target_id_id ON audit_log_entries (target_kind, target_id, id DESC);
CREATE INDEX audit_log_entries_actor_user_id_id ON audit_log_entries (actor_user_id, id DESC);

-- ---------------------------------------------------------------------------------------------
-- moderation: the follows that suspensions cut (FR-717, ADR-0058). Owned by
-- internal/app/moderation.
-- ---------------------------------------------------------------------------------------------

-- Event: the active follows that one local account lost when a domain (domain_action_id) or a
-- remote account (action_id) was suspended, or when the allowlist cut a domain off
-- (allowlist_cutoff_id, ADR-0159 §3); exactly one of the three is set. One row per account and
-- action, so that processing the same action again records and notifies nothing more.
CREATE TABLE relationship_severances (
  id TEXT NOT NULL PRIMARY KEY,
  domain_action_id TEXT,
  action_id TEXT,
  account_id TEXT NOT NULL,
  followers_lost INTEGER NOT NULL CHECK (followers_lost >= 0),
  following_lost INTEGER NOT NULL CHECK (following_lost >= 0),
  allowlist_cutoff_id TEXT,
  occurred_at INTEGER NOT NULL,
  CHECK ((domain_action_id IS NOT NULL) + (action_id IS NOT NULL) + (allowlist_cutoff_id IS NOT NULL) = 1)
) STRICT;
CREATE INDEX relationship_severances_account_id_id ON relationship_severances (account_id, id DESC);
CREATE UNIQUE INDEX relationship_severances_domain_action_id_account_id ON relationship_severances (domain_action_id, account_id);
CREATE UNIQUE INDEX relationship_severances_action_id_account_id ON relationship_severances (action_id, account_id);
CREATE UNIQUE INDEX relationship_severances_allowlist_cutoff_id_account_id ON relationship_severances (allowlist_cutoff_id, account_id);

-- ---------------------------------------------------------------------------------------------
-- moderation: appeals of actions on local accounts (#337, FR-707, ADR-0058).
-- Owned by internal/app/moderation.
-- ---------------------------------------------------------------------------------------------

-- Resource: a local account's appeal of an action on it, at most one per action, within the
-- appeal window (instance setting appeal_window_days) from the action.
CREATE TABLE moderation_appeals (
  id TEXT NOT NULL PRIMARY KEY,
  action_id TEXT NOT NULL,
  account_id TEXT NOT NULL,
  body TEXT NOT NULL,
  submitted_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX moderation_appeals_action_id ON moderation_appeals (action_id);

-- Event: a moderator's decision on an appeal, at most one. An overturned appeal records the
-- lift of its action in the same transaction. decided_by_user_id is NULL for the CLI.
CREATE TABLE moderation_appeal_decisions (
  appeal_id TEXT NOT NULL PRIMARY KEY,
  decision TEXT NOT NULL CHECK (decision IN ('upheld', 'overturned')),
  public_reason TEXT,
  decided_by_user_id TEXT,
  decided_at INTEGER NOT NULL
) STRICT;

-- Projection: where each appeal stands, for the queue of pending appeals.
CREATE TABLE appeal_states (
  appeal_id TEXT NOT NULL PRIMARY KEY,
  state TEXT NOT NULL CHECK (state IN ('pending', 'upheld', 'overturned')),
  since INTEGER NOT NULL
) STRICT;
CREATE INDEX appeal_states_state_appeal_id ON appeal_states (state, appeal_id);

-- moderation: the sign-up block list (FR-719). Owned by internal/app/moderation.
-- ---------------------------------------------------------------------------------------------

-- Event: a block on sign-ups from the registration page. value is an IDNA A-label domain
-- (email_domain, which covers its subdomains), the hex SHA-256 of a canonical email address
-- (email_hash), or a masked CIDR prefix (ip_range). moderation_action_id is the ban the block
-- was made from; created_by_user_id is NULL for the CLI. A block is in effect until it expires
-- or is lifted.
CREATE TABLE signup_blocks (
  id TEXT NOT NULL PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('email_domain', 'email_hash', 'ip_range')),
  value TEXT NOT NULL,
  severity TEXT NOT NULL CHECK (severity IN ('reject', 'require_approval')),
  comment TEXT,
  moderation_action_id TEXT,
  created_by_user_id TEXT,
  expires_at INTEGER,
  created_at INTEGER NOT NULL,
  CHECK (expires_at IS NULL OR expires_at > created_at)
) STRICT;
CREATE INDEX signup_blocks_kind_value ON signup_blocks (kind, value);

-- Event: a sign-up block was lifted. Expiry is not a lift. lifted_by_user_id is NULL for the
-- CLI.
CREATE TABLE signup_block_lifts (
  block_id TEXT NOT NULL PRIMARY KEY,
  lifted_by_user_id TEXT,
  lifted_at INTEGER NOT NULL
) STRICT;

-- ---------------------------------------------------------------------------------------------
-- moderation: retention of the moderation records and the holds that stop it (#349,
-- ADR-0058). Owned by internal/app/moderation.
-- ---------------------------------------------------------------------------------------------

-- Event: an operator's hold on the erasure of an account's records (a court order to preserve
-- them, a disclosure request in progress). created_by_user_id is NULL for the CLI.
CREATE TABLE retention_holds (
  id TEXT NOT NULL PRIMARY KEY,
  account_id TEXT NOT NULL,
  reason TEXT NOT NULL,
  created_by_user_id TEXT,
  created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX retention_holds_account_id ON retention_holds (account_id);

-- Event: a hold was released, at most once. released_by_user_id is NULL for the CLI.
CREATE TABLE retention_hold_releases (
  hold_id TEXT NOT NULL PRIMARY KEY,
  released_by_user_id TEXT,
  released_at INTEGER NOT NULL
) STRICT;

-- The purge of remote statuses keeps the statuses that a report or an action points at.
CREATE INDEX report_statuses_status_id ON report_statuses (status_id);
CREATE INDEX moderation_action_statuses_status_id ON moderation_action_statuses (status_id);

-- ---------------------------------------------------------------------------------------------
-- moderation: the allowlist of federation (#2580, ADR-0159 §1-§3). Owned by
-- internal/app/moderation.
-- ---------------------------------------------------------------------------------------------

-- Resource: a domain allowed to federate while the instance setting federation_scope is
-- allowlist; the allow covers its subdomains. Removing it deletes the row (the audit log keeps
-- the addition and the removal). created_by_user_id is NULL for the CLI.
CREATE TABLE domain_allows (
  domain TEXT NOT NULL PRIMARY KEY,
  comment TEXT CHECK (comment IS NULL OR length(comment) <= 5000),
  created_by_user_id TEXT,
  created_at INTEGER NOT NULL
) STRICT;

-- Event: the allowlist cut the domains off that it does not allow: the switch of
-- federation_scope to allowlist (scope_switched), or the removal of the allow of domain while it
-- is allowlist (allow_removed). Its relationship_severances record the follows it ended.
-- issued_by_user_id is NULL for the CLI.
CREATE TABLE allowlist_cutoffs (
  id TEXT NOT NULL PRIMARY KEY,
  cause TEXT NOT NULL CHECK (cause IN ('scope_switched', 'allow_removed')),
  domain TEXT,
  issued_by_user_id TEXT,
  occurred_at INTEGER NOT NULL,
  CHECK ((cause = 'allow_removed') = (domain IS NOT NULL))
) STRICT;


-- ---------------------------------------------------------------------------------------------
-- moderation: subscriptions to domain block lists that others publish
-- (ADR-0159 §4, §5). Owned by internal/app/moderation.
-- ---------------------------------------------------------------------------------------------

-- Resource: a subscription to a domain block list at url, an https URL fetched through the
-- SSRF-guarded client every day. created_by_user_id is NULL for the CLI.
CREATE TABLE domain_list_subscriptions (
  id TEXT NOT NULL PRIMARY KEY,
  url TEXT NOT NULL,
  format TEXT NOT NULL CHECK (format IN ('mastodon_csv', 'mastodon_json', 'plain_text')),
  created_by_user_id TEXT,
  created_at INTEGER NOT NULL
) STRICT;

-- Event: a version of the settings of a subscription; the newest is in effect, and the first
-- is written with the subscription. revised_by_user_id is NULL for the CLI.
CREATE TABLE domain_list_subscription_revisions (
  id TEXT NOT NULL PRIMARY KEY,
  subscription_id TEXT NOT NULL,
  title TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('draft', 'automatic')),
  suspend_as TEXT NOT NULL CHECK (suspend_as IN ('suspend', 'limit', 'ignore')),
  silence_as TEXT NOT NULL CHECK (silence_as IN ('limit', 'ignore')),
  apply_reject_media INTEGER NOT NULL,
  apply_reject_reports INTEGER NOT NULL,
  public_comment_from_list INTEGER NOT NULL,
  revised_by_user_id TEXT,
  revised_at INTEGER NOT NULL
) STRICT;
CREATE INDEX domain_list_subscription_revisions_subscription_id_id ON domain_list_subscription_revisions (subscription_id, id DESC);

-- Event: a subscription was deleted, at most once; lift_actions tells whether the actions it
-- issued were lifted with it. deleted_by_user_id is NULL for the CLI.
CREATE TABLE domain_list_subscription_deletions (
  subscription_id TEXT NOT NULL PRIMARY KEY,
  lift_actions INTEGER NOT NULL,
  deleted_by_user_id TEXT,
  deleted_at INTEGER NOT NULL
) STRICT;

-- Current value: what the next fetch of a subscription sends. etag and last_modified are the
-- validators of the last list read, digest its hex SHA-256 (NULL before the first). The last
-- fetch and the failed fetches since the last one that did not fail derive from
-- domain_list_fetches.
CREATE TABLE domain_list_subscription_heads (
  subscription_id TEXT NOT NULL PRIMARY KEY,
  etag TEXT,
  last_modified TEXT,
  digest TEXT
) STRICT;

-- Event: one fetch of a subscribed list. error_code is set exactly for a failed fetch;
-- http_status is NULL when no answer came. entry_count is the entries the subscription holds
-- after the fetch. moderation.purge_records deletes the fetches older than 30 days but the last
-- one of each subscription that did not fail and the failed ones after it.
CREATE TABLE domain_list_fetches (
  id TEXT NOT NULL PRIMARY KEY,
  subscription_id TEXT NOT NULL,
  outcome TEXT NOT NULL CHECK (outcome IN ('applied', 'not_modified', 'failed')),
  http_status INTEGER,
  error_code TEXT CHECK (error_code IN (
    'http_status', 'network', 'forbidden_destination', 'too_large', 'too_many_entries', 'malformed'
  )),
  entry_count INTEGER NOT NULL,
  fetched_at INTEGER NOT NULL,
  CHECK ((outcome = 'failed') = (error_code IS NOT NULL))
) STRICT;
CREATE INDEX domain_list_fetches_subscription_id_id ON domain_list_fetches (subscription_id, id DESC);

-- Current value: a cache of the subscribed list, its domains as the last fetch that read it
-- listed them, one row per domain (canonical), with the severity as listed (one this server does
-- not know too). since_fetch_id is the fetch from which the domain is listed with this content
-- without a break. A fetch that reads the list rewrites the rows of the subscription; no fetch
-- keeps the list it read, so nothing rebuilds them but the next fetch.
CREATE TABLE domain_list_entries (
  subscription_id TEXT NOT NULL,
  domain TEXT NOT NULL,
  severity TEXT NOT NULL,
  reject_media INTEGER NOT NULL,
  reject_reports INTEGER NOT NULL,
  public_comment TEXT,
  obfuscate INTEGER NOT NULL,
  since_fetch_id TEXT NOT NULL,
  PRIMARY KEY (subscription_id, domain)
) STRICT;

-- Event: a subscription issued a domain action, in a fetch of the automatic mode or as a draft
-- that a moderator accepted (fetch_id is then the subscription's last fetch, NULL for none). A
-- subscription lifts and replaces only the actions it has a row of.
CREATE TABLE subscription_domain_actions (
  action_id TEXT NOT NULL PRIMARY KEY,
  subscription_id TEXT NOT NULL,
  fetch_id TEXT
) STRICT;
CREATE INDEX subscription_domain_actions_subscription_id ON subscription_domain_actions (subscription_id);

-- Event: a draft of a subscription that a moderator rejected, or an action of the subscription
-- that a person lifted. A rejected issue names the fetch since which its entry lists the
-- domain alike (entry_since_fetch_id) and stays rejected until the entry changes; a rejected
-- lift names the action (action_id) and stays rejected while it is in effect.
-- rejected_by_user_id is NULL for the CLI.
CREATE TABLE domain_list_draft_rejections (
  id TEXT NOT NULL PRIMARY KEY,
  subscription_id TEXT NOT NULL,
  change_kind TEXT NOT NULL CHECK (change_kind IN ('issue', 'lift')),
  domain TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('limit', 'suspend', 'reject_media', 'reject_reports', 'force_sensitive')),
  entry_since_fetch_id TEXT,
  action_id TEXT,
  rejected_by_user_id TEXT,
  rejected_at INTEGER NOT NULL,
  CHECK ((change_kind = 'issue') = (entry_since_fetch_id IS NOT NULL)),
  CHECK ((change_kind = 'lift') = (action_id IS NOT NULL))
) STRICT;
CREATE INDEX domain_list_draft_rejections_subscription_id_id ON domain_list_draft_rejections (subscription_id, id);
