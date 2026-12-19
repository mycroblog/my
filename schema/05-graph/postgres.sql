-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Desired-state schema for PostgreSQL (ADR-0023): the tables of the graph module
-- (internal/app/graph). schema/README.md describes the layout
-- and the conventions of this directory.

-- graph: follows ------------------------------------------------------------------------------

-- Resource: one follow relationship. Following again after a rejection or termination inserts a
-- new row, so earlier relationships stay on record.
CREATE TABLE follows (
  id uuid NOT NULL PRIMARY KEY,
  uri text NOT NULL,
  follower_account_id uuid NOT NULL,
  followee_account_id uuid NOT NULL,
  requested_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX follows_uri ON follows (uri);

-- Event: a follow became active.
CREATE TABLE follow_acceptances (
  follow_id uuid NOT NULL PRIMARY KEY,
  accepted_by text NOT NULL CHECK (accepted_by IN ('auto', 'followee', 'remote')),
  activity_uri text,
  accepted_at timestamptz NOT NULL
);

-- Event: a pending follow was declined.
CREATE TABLE follow_rejections (
  follow_id uuid NOT NULL PRIMARY KEY,
  rejected_by text NOT NULL CHECK (rejected_by IN ('followee', 'remote', 'system')),
  activity_uri text,
  rejected_at timestamptz NOT NULL
);

-- Event: a pending or active follow ended.
CREATE TABLE follow_terminations (
  follow_id uuid NOT NULL PRIMARY KEY,
  reason text NOT NULL CHECK (reason IN ('unfollowed', 'removed_by_followee', 'blocked', 'account_deleted', 'moderation', 'moved')),
  terminated_at timestamptz NOT NULL
);

-- Projection: the live follow of each pair (neither rejected nor terminated).
CREATE TABLE follow_edges (
  follower_account_id uuid NOT NULL,
  followee_account_id uuid NOT NULL,
  follow_id uuid NOT NULL,
  state text NOT NULL CHECK (state IN ('pending', 'active')),
  since timestamptz NOT NULL,
  PRIMARY KEY (follower_account_id, followee_account_id)
);
CREATE INDEX follow_edges_followee_state_follow_id ON follow_edges (followee_account_id, state, follow_id);
CREATE INDEX follow_edges_follower_state_follow_id ON follow_edges (follower_account_id, state, follow_id);

-- Current value: the follower's settings of a follow.
CREATE TABLE follow_preferences (
  follow_id uuid NOT NULL PRIMARY KEY,
  show_boosts boolean NOT NULL
);

-- Projection: the numbers of active follows into and out of an account. No row means zero.
CREATE TABLE follow_counters (
  account_id uuid NOT NULL PRIMARY KEY,
  followers_count bigint NOT NULL CHECK (followers_count >= 0),
  following_count bigint NOT NULL CHECK (following_count >= 0)
);

-- graph: blocks and mutes -------------------------------------------------------------------

-- Resource: one block. Blocking again after a retraction inserts a new row. uri is NULL only for
-- a received Block without an id.
CREATE TABLE blocks (
  id uuid NOT NULL PRIMARY KEY,
  uri text,
  blocker_account_id uuid NOT NULL,
  blocked_account_id uuid NOT NULL,
  created_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX blocks_uri ON blocks (uri);

-- Event: a block was lifted.
CREATE TABLE block_retractions (
  block_id uuid NOT NULL PRIMARY KEY,
  retracted_at timestamptz NOT NULL
);
-- The newest retraction tells whether the blocks changed since they were last summed up (FEP-070c).
CREATE INDEX block_retractions_retracted_at ON block_retractions (retracted_at, block_id);

-- Projection: the block in force of each pair (without a retraction).
CREATE TABLE block_edges (
  blocker_account_id uuid NOT NULL,
  blocked_account_id uuid NOT NULL,
  block_id uuid NOT NULL,
  PRIMARY KEY (blocker_account_id, blocked_account_id)
);
CREATE INDEX block_edges_blocked_account_id ON block_edges (blocked_account_id);
CREATE INDEX block_edges_blocker_block_id ON block_edges (blocker_account_id, block_id);

-- Current value: an account's mute of another. A mute whose expires_at has passed no longer
-- applies; readers filter it out, and the hourly cleanup deletes it.
CREATE TABLE mutes (
  account_id uuid NOT NULL,
  target_account_id uuid NOT NULL,
  hide_notifications boolean NOT NULL,
  expires_at timestamptz,
  created_at timestamptz NOT NULL,
  PRIMARY KEY (account_id, target_account_id),
  CHECK (expires_at IS NULL OR expires_at > created_at)
);
CREATE INDEX mutes_account_created_at_target ON mutes (account_id, created_at, target_account_id);
-- The periodic cleanup deletes the expired mutes (FR-803).
CREATE INDEX mutes_expires_at ON mutes (expires_at);

-- Current value: an account's mute of a remote domain and of its subdomains (FR-304): their
-- posts and notifications are hidden from the account. It keeps no history and federates
-- nothing.
CREATE TABLE account_domain_mutes (
  account_id uuid NOT NULL,
  domain text NOT NULL,
  created_at timestamptz NOT NULL,
  PRIMARY KEY (account_id, domain)
);

-- Current value: an account's private note on another account (FR-310), read only by the account
-- that wrote it. Writing another note replaces it and an empty note deletes the row; it keeps no
-- history and federates nothing.
CREATE TABLE account_notes (
  account_id uuid NOT NULL,
  target_account_id uuid NOT NULL,
  note text NOT NULL CHECK (note <> '' AND char_length(note) <= 2000),
  updated_at timestamptz NOT NULL,
  PRIMARY KEY (account_id, target_account_id)
);
-- The erasure of a deleted account deletes the notes on it.
CREATE INDEX account_notes_target_account_id ON account_notes (target_account_id);

-- graph and federation: re-sent Follows and early Undo Follows ----------------------------------

-- Event: a Follow received again, under another URI, for a follow that is already active. The
-- follow keeps its row; its Accept is sent again for the new URI.
CREATE TABLE follow_resends (
  uri text NOT NULL PRIMARY KEY,
  follow_id uuid NOT NULL,
  received_at timestamptz NOT NULL
);

-- The erasure of deleted local accounts' data (account, #397) looks up
-- the rows of an account.
CREATE INDEX follows_follower_account_id ON follows (follower_account_id);
CREATE INDEX follows_followee_account_id ON follows (followee_account_id);
CREATE INDEX blocks_blocker_account_id ON blocks (blocker_account_id);
CREATE INDEX blocks_blocked_account_id ON blocks (blocked_account_id);

CREATE INDEX mutes_target_account_id ON mutes (target_account_id);
