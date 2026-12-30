-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Desired-state schema for PostgreSQL (ADR-0023): the tables of the account module
-- (their data model: the package comment of internal/domain/account). schema/README.md describes the layout
-- and the conventions of this directory.

-- account ------------------------------------------------------------------------------------

-- Resource: a local or remote actor. domain is '' for local actors.
CREATE TABLE accounts (
  id uuid NOT NULL PRIMARY KEY,
  uri text NOT NULL,
  domain text NOT NULL,
  actor_type text NOT NULL CHECK (actor_type IN ('person', 'service', 'application', 'group', 'organization')),
  created_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX accounts_uri ON accounts (uri);
CREATE INDEX accounts_domain_id ON accounts (domain, id);
-- The only local Application actor is the instance actor.
CREATE UNIQUE INDEX accounts_instance_actor ON accounts (domain, actor_type) WHERE domain = '' AND actor_type = 'application';

-- Resource (subtype): a local account, owned by one user.
CREATE TABLE local_accounts (
  account_id uuid NOT NULL PRIMARY KEY,
  user_id uuid NOT NULL,
  username text NOT NULL,
  username_normalized text NOT NULL
);
CREATE UNIQUE INDEX local_accounts_user_id ON local_accounts (user_id);
CREATE UNIQUE INDEX local_accounts_username_normalized ON local_accounts (username_normalized);

-- Projection: @username@domain resolution (WebFinger, FR-305, FR-401).
CREATE TABLE account_handles (
  account_id uuid NOT NULL PRIMARY KEY,
  username text NOT NULL,
  username_normalized text NOT NULL,
  domain text NOT NULL
);
CREATE UNIQUE INDEX account_handles_username_normalized_domain ON account_handles (username_normalized, domain);

-- Event (revision): one version of a profile.
CREATE TABLE account_profile_revisions (
  id uuid NOT NULL PRIMARY KEY,
  account_id uuid NOT NULL,
  seq integer NOT NULL CHECK (seq >= 1),
  display_name text NOT NULL,
  note_html text NOT NULL,
  locked boolean NOT NULL,
  bot boolean NOT NULL,
  discoverable boolean NOT NULL,
  indexable boolean NOT NULL,
  ai_opt_out boolean NOT NULL,
  avatar_media_id uuid,
  header_media_id uuid,
  revised_at timestamptz NOT NULL,
  -- The owner's choice about the Atom feed (FR-213): follow indexable, or enabled / disabled.
  feed text NOT NULL DEFAULT 'follow_indexable' CHECK (feed IN ('follow_indexable', 'enabled', 'disabled')),
  -- Who may read the follows and followers lists (FR-311): everyone, approved followers, or the owner.
  follows_visibility text NOT NULL DEFAULT 'public' CHECK (follows_visibility IN ('public', 'followers', 'private'))
);
CREATE UNIQUE INDEX account_profile_revisions_account_id_seq ON account_profile_revisions (account_id, seq);

-- Event (child of a revision): the profile's metadata fields (FR-006).
CREATE TABLE account_profile_fields (
  revision_id uuid NOT NULL,
  position integer NOT NULL,
  name text NOT NULL,
  value_html text NOT NULL,
  PRIMARY KEY (revision_id, position)
);

-- Event (child of a revision): a custom emoji of the profile's display name, note, or fields
-- (ADR-0051). emoji_id is a custom_emojis row of the content module.
CREATE TABLE account_profile_revision_emojis (
  revision_id uuid NOT NULL,
  emoji_id uuid NOT NULL,
  PRIMARY KEY (revision_id, emoji_id)
);
-- The purge of unreferenced remote custom emoji looks up the references to an emoji.
CREATE INDEX account_profile_revision_emojis_emoji_id ON account_profile_revision_emojis (emoji_id);

-- Event (child of a revision): a website whose pages may credit a local account with
-- fediverse:creator (FEP-2345, ADR-0062 §5), as a host in A-labels.
CREATE TABLE account_profile_attribution_domains (
  revision_id uuid NOT NULL,
  position integer NOT NULL,
  domain text NOT NULL,
  PRIMARY KEY (revision_id, position)
);

-- Projection: the current profile revision of each account.
CREATE TABLE account_profile_heads (
  account_id uuid NOT NULL PRIMARY KEY,
  revision_id uuid NOT NULL
);

-- Resource: a public signing key of an actor.
CREATE TABLE account_keys (
  id uuid NOT NULL PRIMARY KEY,
  account_id uuid NOT NULL,
  key_id text NOT NULL,
  algorithm text NOT NULL CHECK (algorithm IN ('rsa_sha256', 'ed25519')),
  public_key_pem text NOT NULL,
  fingerprint bytea NOT NULL,
  created_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX account_keys_key_id_fingerprint ON account_keys (key_id, fingerprint);
CREATE INDEX account_keys_key_id_id ON account_keys (key_id, id DESC);
CREATE INDEX account_keys_account_id ON account_keys (account_id);

-- Resource (subtype): the sealed private key of a local actor's key (NFR-SEC-7).
CREATE TABLE local_account_private_keys (
  account_key_id uuid NOT NULL PRIMARY KEY,
  private_key_enc bytea NOT NULL
);

-- Event: a lifecycle transition of an account (self and system axis).
CREATE TABLE account_lifecycle_events (
  id uuid NOT NULL PRIMARY KEY,
  account_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN (
    'deactivated', 'reactivated', 'deletion_scheduled', 'deletion_canceled', 'deleted', 'remote_deleted'
  )),
  initiated_by text NOT NULL CHECK (initiated_by IN ('self', 'moderator', 'system', 'remote')),
  moderation_action_id uuid,
  deletion_due_at timestamptz,
  occurred_at timestamptz NOT NULL,
  CHECK ((kind = 'deletion_scheduled') = (deletion_due_at IS NOT NULL))
);

-- The last reactivation of an account (deactivation) and the rebuild of the states, in this order.
CREATE INDEX account_lifecycle_events_account_id_id ON account_lifecycle_events (account_id, id);

-- Projection: the current lifecycle state. An account without a row is active.
CREATE TABLE account_lifecycle_states (
  account_id uuid NOT NULL PRIMARY KEY,
  state text NOT NULL CHECK (state IN ('active', 'deactivated', 'deletion_scheduled', 'deleted')),
  since timestamptz NOT NULL,
  deletion_due_at timestamptz,
  CHECK ((state = 'deletion_scheduled') = (deletion_due_at IS NOT NULL))
);
CREATE INDEX account_lifecycle_states_state_deletion_due_at ON account_lifecycle_states (state, deletion_due_at);

-- Event: an account moved to another (ADR-0089, FR-414): a local account's own move (self) or a
-- Move that a remote account's server sent and that passed its checks (remote, activity_uri is
-- the Move). An account moves to one target once; the wait between the moves of one account is
-- read from its newest row.
CREATE TABLE account_moves (
  id uuid NOT NULL PRIMARY KEY,
  account_id uuid NOT NULL,
  target_account_id uuid NOT NULL,
  initiated_by text NOT NULL CHECK (initiated_by IN ('self', 'remote')),
  activity_uri text,
  occurred_at timestamptz NOT NULL,
  CHECK (account_id <> target_account_id)
);
CREATE UNIQUE INDEX account_moves_account_id_target_account_id ON account_moves (account_id, target_account_id);
CREATE INDEX account_moves_account_id_occurred_at ON account_moves (account_id, occurred_at DESC, id DESC);

-- Event: a local account canceled its move (ADR-0089). A move is canceled at most once.
CREATE TABLE account_move_cancellations (
  move_id uuid NOT NULL PRIMARY KEY,
  canceled_at timestamptz NOT NULL
);

-- Projection of account_moves and account_move_cancellations: the move in force of an account,
-- its newest move unless that is canceled. An account without a row has not moved. It is an
-- axis of its own, apart from account_lifecycle_states (ADR-0020 rule 2).
CREATE TABLE account_move_states (
  account_id uuid NOT NULL PRIMARY KEY,
  move_id uuid NOT NULL,
  target_account_id uuid NOT NULL,
  since timestamptz NOT NULL
);

-- Current value: the aliases of a local account (ADR-0089, FR-009), the actor ids of the accounts
-- it moves from, which its actor names in alsoKnownAs. At most 5 per account. Only local
-- accounts have rows; the alsoKnownAs of remote actors is fetched when a move is checked and not
-- stored.
CREATE TABLE account_aliases (
  account_id uuid NOT NULL,
  alias_uri text NOT NULL,
  added_at timestamptz NOT NULL,
  PRIMARY KEY (account_id, alias_uri)
);

-- Current value: what the last check of a link of a local profile's fields found (FR-006), apart
-- from the versions of the profile. url is the link as the current profile has it. verified_at is
-- since when its page links back to the profile with rel="me", NULL when it does not. Only local
-- accounts have rows.
CREATE TABLE account_link_verifications (
  account_id uuid NOT NULL,
  url text NOT NULL,
  verified_at timestamptz,
  checked_at timestamptz NOT NULL,
  PRIMARY KEY (account_id, url)
);

-- Projection: the words that the search of accounts matches by their start (ADR-0092 §1,
-- FR-119, FR-306, FR-307), from the handles, the profile heads, the lifecycle states, and the
-- suspensions of the moderation module. A username row is the normalized username, and for a
-- remote account also username@domain; a display_name row is the display name under NFKC and
-- lowercase without its :shortcode:s, whole and word by word; an infix row is a suffix of a
-- discoverable local account's username or whole display name that starts after its first
-- character. A local account that is not discoverable has only an exact_username row, its
-- username, which the search matches only whole. Accounts that are not active, suspended, without a
-- handle, or Application actors have no rows. term is byte-ordered (COLLATE "C"), so that the
-- range term >= q AND term < q || U+10FFFF reads the index in order.
CREATE TABLE account_search_terms (
  account_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('username', 'display_name', 'infix', 'exact_username')),
  term text COLLATE "C" NOT NULL,
  is_local boolean NOT NULL,
  PRIMARY KEY (account_id, kind, term)
);
-- The search reads the range of a prefix in index order, at most 100 rows.
CREATE INDEX account_search_terms_term_account_id ON account_search_terms (term, account_id);

-- The cleanup of unattached uploads (content, FR-803) looks up the references to a media file.
CREATE INDEX account_profile_revisions_avatar_media_id ON account_profile_revisions (avatar_media_id);
CREATE INDEX account_profile_revisions_header_media_id ON account_profile_revisions (header_media_id);

-- ---------------------------------------------------------------------------------------------
-- account: what the owner of a local profile typed. Owned by
-- internal/app/account; the client API returns it for editing the profile.
-- ---------------------------------------------------------------------------------------------

-- Event (subtype of account_profile_revisions): the profile text of a local revision as typed,
-- from which note_html is rendered.
CREATE TABLE account_profile_revision_sources (
  revision_id uuid NOT NULL PRIMARY KEY,
  note_source text NOT NULL
);

-- Event (subtype of account_profile_fields): the value of a local field as typed, from which
-- value_html is rendered.
CREATE TABLE account_profile_field_sources (
  revision_id uuid NOT NULL,
  position integer NOT NULL,
  value_source text NOT NULL,
  PRIMARY KEY (revision_id, position)
);

-- ---------------------------------------------------------------------------------------------
-- account: remote actors and key rotation (project/architecture/federation.md).
-- Owned by internal/app/account.
-- ---------------------------------------------------------------------------------------------

-- Resource (subtype): an actor of another server.
CREATE TABLE remote_accounts (
  account_id uuid NOT NULL PRIMARY KEY,
  first_seen_at timestamptz NOT NULL
);

-- Event: one fetch of a remote actor's document whose content differed from the previous one.
-- document_digest is the SHA-256 of the document. The collections are NULL when the document
-- does not declare them; featured_tags_url is its featuredTags (ADR-0006 §17).
CREATE TABLE remote_account_snapshots (
  id uuid NOT NULL PRIMARY KEY,
  account_id uuid NOT NULL,
  preferred_username text NOT NULL,
  profile_url text,
  inbox_url text NOT NULL,
  shared_inbox_url text,
  outbox_url text,
  followers_url text,
  following_url text,
  featured_url text,
  followers_total bigint,
  following_total bigint,
  statuses_total bigint,
  document_digest bytea NOT NULL,
  fetched_at timestamptz NOT NULL,
  featured_tags_url text
);
CREATE INDEX remote_account_snapshots_account_id_id ON remote_account_snapshots (account_id, id DESC);

-- Projection: the newest snapshot of each remote actor, with the endpoints delivery reads and
-- the fetch state of the periodic refresh.
CREATE TABLE remote_account_heads (
  account_id uuid NOT NULL PRIMARY KEY,
  snapshot_id uuid NOT NULL,
  inbox_url text NOT NULL,
  shared_inbox_url text,
  last_fetched_at timestamptz NOT NULL,
  consecutive_fetch_failures integer NOT NULL CHECK (consecutive_fetch_failures >= 0)
);
CREATE INDEX remote_account_heads_last_fetched_at ON remote_account_heads (last_fetched_at);
CREATE INDEX remote_account_heads_shared_inbox_url ON remote_account_heads (shared_inbox_url);

-- Event: a WebFinger check of acct:{username}@{domain}. verified means that its self link points
-- at the actor's uri; mismatch means that it answered otherwise, and the account has no handle
-- until a later check verifies one.
CREATE TABLE remote_account_handle_verifications (
  id uuid NOT NULL PRIMARY KEY,
  account_id uuid NOT NULL,
  username text NOT NULL,
  domain text NOT NULL,
  outcome text NOT NULL CHECK (outcome IN ('verified', 'mismatch')),
  checked_at timestamptz NOT NULL
);
CREATE INDEX remote_account_handle_verifications_account_id_id ON remote_account_handle_verifications (account_id, id DESC);

-- Event (subtype of account_profile_revisions): the snapshot a remote revision came from, the
-- version of the HTML policy that sanitized its note_html and value_html (ADR-0019 §2), and
-- profile_digest, the SHA-256 of the profile received as the hook inbound.actor sees it (display
-- name, note, fields, and the URLs of the avatar and the header, sanitized). The hook reviews a
-- received profile only when its digest differs from that of the current revision (ADR-0147 §2,
-- §6); a revision that a drop of the hook kept the profile of keeps the digest of the one before.
-- The empty default marks a revision stored before the digest existed: it matches no received
-- profile, so the hook reviews that actor's profile once, at its next fetch.
CREATE TABLE remote_profile_revisions (
  revision_id uuid NOT NULL PRIMARY KEY,
  snapshot_id uuid NOT NULL,
  html_policy_version integer NOT NULL,
  profile_digest bytea NOT NULL DEFAULT ''::bytea
);

-- Event: a key was replaced or withdrawn. Verification uses the newest key of a key_id without
-- a revocation.
CREATE TABLE account_key_revocations (
  account_key_id uuid NOT NULL PRIMARY KEY,
  revoked_at timestamptz NOT NULL
);

-- ---------------------------------------------------------------------------------------------
-- account: the erasure of deleted local accounts' data (#397). Owned by
-- internal/app/account; the indexes serve the erasure's statements in the other modules.
-- ---------------------------------------------------------------------------------------------

-- Event: the erasure job removed the data of a deleted local account. An
-- account is erased at most once; one whose statuses the moderation records still keep has no
-- row until they are erased too.
CREATE TABLE account_erasures (
  account_id uuid NOT NULL PRIMARY KEY,
  erased_at timestamptz NOT NULL
);
