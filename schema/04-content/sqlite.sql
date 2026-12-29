-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Desired-state schema for SQLite (ADR-0023): the tables of the content module
-- (internal/app/content). schema/README.md describes the layout
-- and the conventions of this directory.

-- content: statuses --------------------------------------------------------------------------

-- Resource: a status. Visibility, author, reply target, and publication time never change.
CREATE TABLE statuses (
  id TEXT NOT NULL PRIMARY KEY,
  uri TEXT NOT NULL,
  -- the HTML page of a remote status; a local status's page is derived on read (ADR-0018).
  url TEXT,
  author_account_id TEXT NOT NULL,
  is_local INTEGER NOT NULL CHECK (is_local IN (0, 1)),
  visibility TEXT NOT NULL CHECK (visibility IN ('public', 'local', 'unlisted', 'private', 'direct')),
  in_reply_to_uri TEXT,
  published_at INTEGER NOT NULL,
  -- local statuses are never federated, so only this instance has them (ADR-0017).
  CHECK (visibility <> 'local' OR is_local = 1)
) STRICT;
CREATE UNIQUE INDEX statuses_uri ON statuses (uri);
CREATE INDEX statuses_author_account_id_id ON statuses (author_account_id, id);
-- the latest live post of an author, for its post counter, without sorting all its statuses.
CREATE INDEX statuses_author_account_id_published_at ON statuses (author_account_id, published_at);
CREATE INDEX statuses_in_reply_to_uri ON statuses (in_reply_to_uri);

-- Resource: a conversation (ADR-0154 §1), with the IRI that a remote post declared or that this
-- server made (https://{host}/ap/contexts/{id}); is_local tells which. A row stays when its
-- statuses go, so that its IRI never names another conversation.
CREATE TABLE conversations (
  id TEXT NOT NULL PRIMARY KEY,
  uri TEXT NOT NULL,
  is_local INTEGER NOT NULL CHECK (is_local IN (0, 1))
) STRICT;
CREATE UNIQUE INDEX conversations_uri ON conversations (uri);

-- Current value: the conversation each status belongs to now; a merge moves the rows of the
-- merged conversation to the one it is merged into, so a row never names a merged conversation.
CREATE TABLE status_conversations (
  status_id TEXT NOT NULL PRIMARY KEY,
  conversation_id TEXT NOT NULL
) STRICT;
CREATE INDEX status_conversations_conversation_id_status_id ON status_conversations (conversation_id, status_id);

-- Event: a conversation merged into another once a reply showed both to be one thread
-- (ADR-0154 §3), with the status whose storing showed it. A conversation is merged once.
CREATE TABLE conversation_merges (
  merged_conversation_id TEXT NOT NULL PRIMARY KEY,
  into_conversation_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  merged_at INTEGER NOT NULL
) STRICT;
CREATE INDEX conversation_merges_into_conversation_id ON conversation_merges (into_conversation_id);

-- Resource (subtype): a status posted on this instance, with the client API's Idempotency-Key.
CREATE TABLE local_statuses (
  status_id TEXT NOT NULL PRIMARY KEY,
  author_account_id TEXT NOT NULL,
  oauth_client_id TEXT,
  idempotency_key TEXT
) STRICT;
CREATE UNIQUE INDEX local_statuses_author_account_id_idempotency_key ON local_statuses (author_account_id, idempotency_key);

-- Event (revision): one version of a status's content (FR-109).
CREATE TABLE status_revisions (
  id TEXT NOT NULL PRIMARY KEY,
  status_id TEXT NOT NULL,
  seq INTEGER NOT NULL CHECK (seq >= 1),
  spoiler_text TEXT NOT NULL,
  sensitive INTEGER NOT NULL CHECK (sensitive IN (0, 1)),
  language TEXT NOT NULL,
  revised_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX status_revisions_status_id_seq ON status_revisions (status_id, seq);

-- Event (child of a revision): the content per language, normalized from contentMap (NFR-I18N-5).
CREATE TABLE status_revision_bodies (
  revision_id TEXT NOT NULL,
  language TEXT NOT NULL,
  content_html TEXT NOT NULL,
  PRIMARY KEY (revision_id, language)
) STRICT;

-- Event (subtype of a revision): the source text a local author typed.
CREATE TABLE status_revision_sources (
  revision_id TEXT NOT NULL PRIMARY KEY,
  source_text TEXT NOT NULL,
  source_format TEXT NOT NULL CHECK (source_format IN ('text_plain', 'text_markdown'))
) STRICT;

-- Resource (subtype of a status): a status that is an article, a long post written in Markdown
-- (ADR-0160 §1). Every revision of an article has a status_revision_articles row.
CREATE TABLE status_articles (
  status_id TEXT NOT NULL PRIMARY KEY,
  author_account_id TEXT NOT NULL
) STRICT;
-- The articles of a profile, newest first.
CREATE INDEX status_articles_author_account_id_status_id ON status_articles (author_account_id, status_id);

-- Resource (child of a status): a status posted on the board of an event (ADR-0161 §17), a local
-- status that never leaves the event: it is not federated, and the reads of statuses leave it out
-- but the board's. gathering_id is the event (gatherings, of internal/app/gathering).
CREATE TABLE status_gathering_boards (
  status_id TEXT NOT NULL PRIMARY KEY,
  gathering_id TEXT NOT NULL
) STRICT;
-- The posts of a board, newest first.
CREATE INDEX status_gathering_boards_gathering_id_status_id ON status_gathering_boards (gathering_id, status_id);

-- Event (child of a revision): the title and summary of an article's revision. summary_origin body
-- is a summary made from the body because the author left it empty (ADR-0160 §6).
CREATE TABLE status_revision_articles (
  revision_id TEXT NOT NULL PRIMARY KEY,
  title TEXT NOT NULL,
  summary TEXT NOT NULL,
  summary_origin TEXT NOT NULL CHECK (summary_origin IN ('author', 'body'))
) STRICT;

-- Event (child of a revision): the cover image of an article's revision.
CREATE TABLE status_revision_article_covers (
  revision_id TEXT NOT NULL PRIMARY KEY,
  media_id TEXT NOT NULL,
  description TEXT NOT NULL
) STRICT;
CREATE INDEX status_revision_article_covers_media_id ON status_revision_article_covers (media_id);

-- Event (child of a revision): the images in the body of an article's revision, in order of
-- their first use.
CREATE TABLE status_revision_article_images (
  revision_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position >= 0),
  media_id TEXT NOT NULL,
  description TEXT NOT NULL,
  PRIMARY KEY (revision_id, position)
) STRICT;
CREATE INDEX status_revision_article_images_media_id ON status_revision_article_images (media_id);

-- Event (child of a revision): the attached media, with per-revision alt text (FR-105).
CREATE TABLE status_revision_attachments (
  revision_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position BETWEEN 0 AND 3),
  media_id TEXT NOT NULL,
  description TEXT,
  PRIMARY KEY (revision_id, position)
) STRICT;

-- Event (child of a revision): the mentioned accounts.
CREATE TABLE status_revision_mentions (
  revision_id TEXT NOT NULL,
  account_id TEXT NOT NULL,
  PRIMARY KEY (revision_id, account_id)
) STRICT;

-- Event (child of a revision): the hashtags.
CREATE TABLE status_revision_tags (
  revision_id TEXT NOT NULL,
  tag_id TEXT NOT NULL,
  PRIMARY KEY (revision_id, tag_id)
) STRICT;

-- Event (child of a revision of a remote status): the links of its text that are one of its hashtags,
-- as they are written there, by hashtag and then in the order of the text.
CREATE TABLE status_revision_tag_links (
  revision_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position >= 0),
  tag_id TEXT NOT NULL,
  url TEXT NOT NULL,
  PRIMARY KEY (revision_id, position)
) STRICT;

-- Event (child of a revision): the custom emoji.
CREATE TABLE status_revision_emojis (
  revision_id TEXT NOT NULL,
  emoji_id TEXT NOT NULL,
  PRIMARY KEY (revision_id, emoji_id)
) STRICT;
-- The purge of unreferenced remote custom emoji looks up the references to an emoji.
CREATE INDEX status_revision_emojis_emoji_id ON status_revision_emojis (emoji_id);

-- Event: the deletion of a status. It outlives the purge as the tombstone of the URI, except a
-- deletion by retention, which is no tombstone and goes after 30 days once no boost, favourite,
-- reaction, bookmark, pin, or notification names the status.
CREATE TABLE status_deletions (
  status_id TEXT NOT NULL PRIMARY KEY,
  uri TEXT NOT NULL,
  author_account_id TEXT NOT NULL,
  origin TEXT NOT NULL CHECK (origin IN ('author', 'moderation', 'remote', 'account_deletion', 'retention', 'auto_delete', 'event_records')),
  moderation_action_id TEXT,
  deleted_at INTEGER NOT NULL
) STRICT;
CREATE INDEX status_deletions_uri ON status_deletions (uri);
-- A deletion other than by retention keeps its URI from coming back, so there is at most one.
-- A remote status deleted by retention may be fetched again and deleted again (ADR-0006).
CREATE UNIQUE INDEX status_deletions_tombstone_uri ON status_deletions (uri) WHERE origin <> 'retention';
CREATE INDEX status_deletions_retention ON status_deletions (deleted_at) WHERE origin = 'retention';

-- Current value: the purge of a deleted status's rows that content.purge_deleted_statuses still
-- has to do, due DeletedContentRetention after the deletion, or later while the moderation records
-- keep the status (ADR-0058 §8). A deletion by retention or by the erasure of an account has
-- none: those purge the rows themselves. The row goes with the status's rows.
CREATE TABLE status_content_purges (
  status_id TEXT NOT NULL PRIMARY KEY,
  due_at INTEGER NOT NULL
) STRICT;
-- The purges that are due, the earliest first.
CREATE INDEX status_content_purges_due_at_status_id ON status_content_purges (due_at, status_id);

-- Resource: a hashtag, unique by its normalized name. name_normalized compares byte by byte (the
-- default BINARY), so that the prefix search of hashtags (ADR-0092 §1) reads the range
-- name_normalized >= q AND name_normalized < q || U+10FFFF in index order.
CREATE TABLE tags (
  id TEXT NOT NULL PRIMARY KEY,
  name TEXT NOT NULL,
  name_normalized TEXT NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX tags_name_normalized ON tags (name_normalized);

-- Projection: the current revision of each status that is not deleted.
CREATE TABLE status_heads (
  status_id TEXT NOT NULL PRIMARY KEY,
  revision_id TEXT NOT NULL,
  seq INTEGER NOT NULL,
  last_revised_at INTEGER NOT NULL
) STRICT;

-- Projection: the known parent of each reply, neither of them deleted (FR-106).
CREATE TABLE status_reply_links (
  status_id TEXT NOT NULL PRIMARY KEY,
  parent_status_id TEXT NOT NULL,
  parent_author_account_id TEXT NOT NULL
) STRICT;
CREATE INDEX status_reply_links_parent_status_id_status_id ON status_reply_links (parent_status_id, status_id);

-- Projection: the accounts that the current revision of each status mentions.
CREATE TABLE status_mention_index (
  account_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  PRIMARY KEY (account_id, status_id)
) STRICT;
CREATE INDEX status_mention_index_status_id ON status_mention_index (status_id);

-- Projection: the counters of each status that is not deleted.
CREATE TABLE status_counters (
  status_id TEXT NOT NULL PRIMARY KEY,
  replies_count INTEGER NOT NULL CHECK (replies_count >= 0),
  boosts_count INTEGER NOT NULL CHECK (boosts_count >= 0),
  favourites_count INTEGER NOT NULL CHECK (favourites_count >= 0)
) STRICT;

-- Projection: the statuses of each account that are not deleted. No row means none.
CREATE TABLE account_post_counters (
  account_id TEXT NOT NULL PRIMARY KEY,
  statuses_count INTEGER NOT NULL CHECK (statuses_count > 0),
  last_status_at INTEGER NOT NULL
) STRICT;

-- ---------------------------------------------------------------------------------------------
-- content: media files (ADR-0005, ADR-0019 §8). Owned by internal/app/content.
-- ---------------------------------------------------------------------------------------------

-- Resource: a media file, uploaded by a local account or fetched from a remote server.
CREATE TABLE media_files (
  id TEXT NOT NULL PRIMARY KEY,
  owner_account_id TEXT,
  origin TEXT NOT NULL CHECK (origin IN ('upload', 'remote')),
  created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX media_files_owner_account_id_id ON media_files (owner_account_id, id);

-- Resource (subtype): an upload as received. content_type is detected from the content. The
-- blob under blob_key is private and is deleted once processing has a result.
CREATE TABLE uploaded_media (
  media_id TEXT NOT NULL PRIMARY KEY,
  blob_key TEXT NOT NULL,
  content_type TEXT NOT NULL,
  file_size INTEGER NOT NULL CHECK (file_size >= 0)
) STRICT;

-- Event: one processing of a media file for a purpose, which picks the sizes of its variants
-- (ADR-0005). The newest row of a file is its current state; a row that a newer one replaced goes
-- after media_replaced_retention.
CREATE TABLE media_processing_results (
  id TEXT NOT NULL PRIMARY KEY,
  media_id TEXT NOT NULL,
  purpose TEXT NOT NULL CHECK (purpose IN ('attachment', 'avatar', 'header', 'emoji')),
  outcome TEXT NOT NULL CHECK (outcome IN ('ready', 'failed')),
  media_type TEXT NOT NULL CHECK (media_type IN ('image', 'gifv', 'video', 'audio', 'unknown')),
  width INTEGER,
  height INTEGER,
  duration_ms INTEGER,
  blurhash TEXT,
  processed_at INTEGER NOT NULL
) STRICT;
CREATE INDEX media_processing_results_media_id_id ON media_processing_results (media_id, id DESC);

-- Event (child of a result): a processed rendition in blob storage, under the public prefix:
-- small, medium, and large still ones, and for an animation also animated ones (ADR-0005).
CREATE TABLE media_variants (
  result_id TEXT NOT NULL,
  size TEXT NOT NULL CHECK (size IN ('small', 'medium', 'large')),
  motion TEXT NOT NULL CHECK (motion IN ('still', 'animated')),
  blob_key TEXT NOT NULL,
  content_type TEXT NOT NULL,
  file_size INTEGER NOT NULL CHECK (file_size >= 0),
  width INTEGER NOT NULL,
  height INTEGER NOT NULL,
  PRIMARY KEY (result_id, size, motion)
) STRICT;

-- Current value: the focal point of a media file. No row means the center.
CREATE TABLE media_focus (
  media_id TEXT NOT NULL PRIMARY KEY,
  focus_x REAL NOT NULL CHECK (focus_x BETWEEN -1.0 AND 1.0),
  focus_y REAL NOT NULL CHECK (focus_y BETWEEN -1.0 AND 1.0)
) STRICT;

-- Current value: the description that the uploader set on an upload, which a post copies into
-- its attachment (client API #112). No row means none.
CREATE TABLE media_descriptions (
  media_id TEXT NOT NULL PRIMARY KEY,
  description TEXT NOT NULL CHECK (description <> '')
) STRICT;

-- The cleanup of unattached uploads (FR-803) looks up the references to a media file.
CREATE INDEX status_revision_attachments_media_id ON status_revision_attachments (media_id);

-- ---------------------------------------------------------------------------------------------
-- content: boosts, favourites, bookmarks, and pins (FR-107, FR-113).
-- Owned by internal/app/content.
-- ---------------------------------------------------------------------------------------------

-- Resource: a boost (Announce) of a status. visibility copies the status's and never changes;
-- a boost of a local status stays on this instance (ADR-0017).
CREATE TABLE boosts (
  id TEXT NOT NULL PRIMARY KEY,
  uri TEXT NOT NULL,
  booster_account_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  visibility TEXT NOT NULL CHECK (visibility IN ('public', 'local', 'unlisted', 'private', 'direct')),
  is_local INTEGER NOT NULL CHECK (is_local IN (0, 1)),
  boosted_at INTEGER NOT NULL,
  -- only local accounts boost local statuses, and such boosts never federate (ADR-0017).
  CHECK (visibility <> 'local' OR is_local = 1)
) STRICT;
CREATE UNIQUE INDEX boosts_uri ON boosts (uri);
CREATE INDEX boosts_status_id ON boosts (status_id);

-- Event: a boost was retracted (Undo Announce). A boost is retracted at most once.
CREATE TABLE boost_retractions (
  boost_id TEXT NOT NULL PRIMARY KEY,
  origin TEXT NOT NULL CHECK (origin IN ('booster', 'remote')),
  retracted_at INTEGER NOT NULL
) STRICT;

-- Projection: the live boost of each pair, not retracted, of a status that is not deleted.
CREATE TABLE boost_edges (
  booster_account_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  boost_id TEXT NOT NULL,
  PRIMARY KEY (booster_account_id, status_id)
) STRICT;
CREATE INDEX boost_edges_status_id ON boost_edges (status_id);

-- Current value: an account's favourite (Like) of a status.
CREATE TABLE favourites (
  account_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  uri TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  id TEXT NOT NULL,
  PRIMARY KEY (account_id, status_id)
) STRICT;
CREATE UNIQUE INDEX favourites_uri ON favourites (uri);
CREATE INDEX favourites_account_id_id ON favourites (account_id, id);
CREATE INDEX favourites_status_id_id ON favourites (status_id, id);

-- Current value: an account's emoji reaction to a status (FR-116, ADR-0051), deleted when it is taken
-- back (content.unreacted). emoji_key is the Unicode emoji, fully qualified, or the
-- custom_emojis.id of custom_emoji_id, NULL for a Unicode emoji. uri is the IRI of the Like or
-- EmojiReact.
CREATE TABLE reactions (
  id TEXT NOT NULL PRIMARY KEY,
  account_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  emoji_key TEXT NOT NULL,
  custom_emoji_id TEXT,
  uri TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  CHECK (custom_emoji_id IS NULL OR custom_emoji_id = emoji_key)
) STRICT;
CREATE UNIQUE INDEX reactions_account_id_status_id_emoji_key ON reactions (account_id, status_id, emoji_key);
CREATE UNIQUE INDEX reactions_uri ON reactions (uri);
CREATE INDEX reactions_status_id_emoji_key_id ON reactions (status_id, emoji_key, id);
CREATE INDEX reactions_status_id_id ON reactions (status_id, id);
-- The purge of unreferenced remote custom emoji looks up the reactions with an emoji.
CREATE INDEX reactions_custom_emoji_id ON reactions (custom_emoji_id);

-- Projection: the reactions to each status that is not deleted, per emoji (ADR-0051 §6). A row
-- goes when its count reaches zero.
CREATE TABLE status_reaction_counts (
  status_id TEXT NOT NULL,
  emoji_key TEXT NOT NULL,
  custom_emoji_id TEXT,
  count INTEGER NOT NULL CHECK (count > 0),
  PRIMARY KEY (status_id, emoji_key),
  CHECK (custom_emoji_id IS NULL OR custom_emoji_id = emoji_key)
) STRICT;
CREATE INDEX status_reaction_counts_status_id_count ON status_reaction_counts (status_id, count DESC, emoji_key);

-- Current value: an account's private bookmark of a status.
CREATE TABLE bookmarks (
  account_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  id TEXT NOT NULL,
  PRIMARY KEY (account_id, status_id)
) STRICT;
CREATE INDEX bookmarks_account_id_id ON bookmarks (account_id, id);
-- The retention purge keeps a bookmarked remote status (ADR-0006).
CREATE INDEX bookmarks_status_id ON bookmarks (status_id);

-- Current value: a status its author pinned to the profile (the Featured collection): a local
-- account's own pins, or a remote account's pins mirrored from its featured collection
-- (ADR-0006). Each pin holds one of the account's slots 1..5 (content.MaxPins), so the unique
-- slot index caps the pins of an account even under concurrent inserts.
CREATE TABLE status_pins (
  account_id TEXT NOT NULL,
  status_id TEXT NOT NULL,
  slot INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 5),
  created_at INTEGER NOT NULL,
  id TEXT NOT NULL,
  PRIMARY KEY (account_id, status_id)
) STRICT;
CREATE UNIQUE INDEX status_pins_account_id_slot ON status_pins (account_id, slot);
CREATE INDEX status_pins_account_id_id ON status_pins (account_id, id);
-- The purges and the automatic deletion keep a pinned status, and the erasure removes its pins.
CREATE INDEX status_pins_status_id ON status_pins (status_id);

-- Current value: a local account's automatic deletion of its own old posts (FR-118). No row
-- means the default policy, which is disabled. Each keep_* flag (0/1) is an exception that keeps
-- a post; keep_min_boosts and keep_min_favourites keep a post with at least that many, 0 for
-- none.
CREATE TABLE status_auto_delete_policies (
  account_id TEXT NOT NULL PRIMARY KEY,
  enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
  min_age_days INTEGER NOT NULL CHECK (min_age_days BETWEEN 1 AND 3650),
  keep_pinned INTEGER NOT NULL CHECK (keep_pinned IN (0, 1)),
  keep_bookmarked INTEGER NOT NULL CHECK (keep_bookmarked IN (0, 1)),
  keep_favourited INTEGER NOT NULL CHECK (keep_favourited IN (0, 1)),
  keep_media INTEGER NOT NULL CHECK (keep_media IN (0, 1)),
  keep_polls INTEGER NOT NULL CHECK (keep_polls IN (0, 1)),
  keep_min_boosts INTEGER NOT NULL CHECK (keep_min_boosts BETWEEN 0 AND 1000000),
  keep_min_favourites INTEGER NOT NULL CHECK (keep_min_favourites BETWEEN 0 AND 1000000),
  updated_at INTEGER NOT NULL,
  keep_articles INTEGER NOT NULL DEFAULT 1 CHECK (keep_articles IN (0, 1))
) STRICT;
-- The hourly job walks the enabled policies in account order.
CREATE INDEX status_auto_delete_policies_enabled ON status_auto_delete_policies (account_id) WHERE enabled = 1;

-- Current value: the visibilities whose posts an automatic deletion policy keeps.
CREATE TABLE status_auto_delete_kept_visibilities (
  account_id TEXT NOT NULL,
  visibility TEXT NOT NULL CHECK (visibility IN ('public', 'local', 'unlisted', 'private', 'direct')),
  PRIMARY KEY (account_id, visibility)
) STRICT;

-- Event: the advance notice to a local account that the server maximum of the automatic deletion
-- binds it (ADR-0151 §5), of the maximum max_age_days at the time; from enforce_from (noticed_at
-- plus the grace period) its posts go by its effective policy.
CREATE TABLE status_auto_delete_limit_notices (
  id TEXT NOT NULL PRIMARY KEY,
  account_id TEXT NOT NULL,
  max_age_days INTEGER NOT NULL CHECK (max_age_days BETWEEN 1 AND 3650),
  noticed_at INTEGER NOT NULL,
  enforce_from INTEGER NOT NULL,
  CHECK (enforce_from >= noticed_at)
) STRICT;
CREATE INDEX status_auto_delete_limit_notices_account_id_id ON status_auto_delete_limit_notices (account_id, id DESC);

-- Current value: the notice in effect (status_auto_delete_limit_notices) of each account that the
-- maximum binds now; an account that it does not bind has no row. The hourly job writes it from
-- the latest notice and the current policy, permissions, and maximum; no row records when a
-- notice stopped binding, so it cannot be rebuilt from the notices.
CREATE TABLE status_auto_delete_limits (
  account_id TEXT NOT NULL PRIMARY KEY,
  notice_id TEXT NOT NULL,
  max_age_days INTEGER NOT NULL CHECK (max_age_days BETWEEN 1 AND 3650),
  enforce_from INTEGER NOT NULL
) STRICT;

-- ---------------------------------------------------------------------------------------------
-- content: remote statuses and media (ADR-0005 §10).
-- Owned by internal/app/content.
-- ---------------------------------------------------------------------------------------------

-- Event (subtype of status_revisions): the activity that carried a remote revision (NULL for a
-- revision made from a fetch), the version of the HTML policy that sanitized its bodies, the
-- number of media attachments of the received post that were left out after the first four, and
-- the URL of the link that the post attaches (FEP-8967), NULL for none.
CREATE TABLE remote_status_revisions (
  revision_id TEXT NOT NULL PRIMARY KEY,
  activity_uri TEXT,
  html_policy_version INTEGER NOT NULL,
  omitted_attachment_count INTEGER NOT NULL DEFAULT 0 CHECK (omitted_attachment_count >= 0),
  attached_link TEXT
) STRICT;

-- Resource (subtype of media_files): a remote file as the received document declared it, and
-- what it was recorded for (purpose), which sizes the media proxy's small variant (ADR-0005).
-- The file itself is not fetched. owner_account_id copies media_files.owner_account_id.
-- poster_media_id is the remote image that a video or audio file declares as its still (icon).
-- poster_blob_key is the private blob of the small still that the server made of a video that declares none.
CREATE TABLE remote_media (
  media_id TEXT NOT NULL PRIMARY KEY,
  owner_account_id TEXT NOT NULL,
  remote_url TEXT NOT NULL,
  declared_content_type TEXT,
  declared_media_type TEXT NOT NULL CHECK (declared_media_type IN ('image', 'gifv', 'video', 'audio', 'unknown')),
  purpose TEXT NOT NULL CHECK (purpose IN ('attachment', 'avatar', 'header', 'emoji')),
  width INTEGER,
  height INTEGER,
  blurhash TEXT,
  focus_x REAL CHECK (focus_x BETWEEN -1.0 AND 1.0),
  focus_y REAL CHECK (focus_y BETWEEN -1.0 AND 1.0),
  description TEXT,
  poster_media_id TEXT,
  poster_blob_key TEXT
) STRICT;
CREATE UNIQUE INDEX remote_media_owner_account_id_remote_url ON remote_media (owner_account_id, remote_url);
CREATE INDEX remote_media_poster_media_id ON remote_media (poster_media_id) WHERE poster_media_id IS NOT NULL;

-- Current value (cache): a remote file copied into blob storage under remote/ (FR-409,
-- NFR-COST-4). The cleanup removes rows past expires_at and the least recently accessed ones.
CREATE TABLE remote_media_cache (
  url TEXT NOT NULL PRIMARY KEY,
  blob_key TEXT NOT NULL,
  content_type TEXT NOT NULL,
  file_size INTEGER NOT NULL,
  fetched_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  last_accessed_at INTEGER NOT NULL
) STRICT;
CREATE INDEX remote_media_cache_expires_at ON remote_media_cache (expires_at);
CREATE INDEX remote_media_cache_last_accessed_at ON remote_media_cache (last_accessed_at);

-- Current value (work list): a blob of the media files or of the remote media cache that is to be
-- deleted at or after delete_after, so that no blob is left that nothing refers to. A writer
-- records a key before it writes the blob, due after a grace period, and removes the row in the
-- transaction that records the blob; a deletion records the keys of the rows it deletes in the
-- same transaction, due at once. The cleanup jobs delete each due blob, then its row.
CREATE TABLE media_blob_deletions (
  blob_key TEXT NOT NULL PRIMARY KEY,
  delete_after INTEGER NOT NULL
) STRICT;
CREATE INDEX media_blob_deletions_delete_after ON media_blob_deletions (delete_after);

-- Current value (cache): the link card of a URL (ADR-0062), read from the page's head and shared
-- by every status that links the URL. url is the requested URL, normalized; card_url is where the
-- card links (the final URL, or its og:url of the same origin). A fetch upserts the row;
-- content.purge_link_cards deletes the rows that no status refers to 14 days after their fetch.
-- author_name is empty when the page names no author.
CREATE TABLE link_cards (
  url TEXT NOT NULL PRIMARY KEY,
  card_url TEXT NOT NULL,
  title TEXT NOT NULL,
  description TEXT NOT NULL,
  site_name TEXT NOT NULL,
  author_name TEXT NOT NULL,
  published_at INTEGER,
  image_media_id TEXT,
  creator_account_id TEXT,
  language TEXT,
  fetched_at INTEGER NOT NULL
) STRICT;
CREATE INDEX link_cards_fetched_at ON link_cards (fetched_at);
CREATE INDEX link_cards_image_media_id ON link_cards (image_media_id);

-- Resource (subtype of media_files): the image of link cards (ADR-0062 §3), fetched once to
-- check its format and read its size and blurhash; the file itself is not kept. Its owner is the
-- card's URL, not an account: media_files.owner_account_id is NULL. The media proxy serves it.
-- description is the og:image:alt, empty for none.
CREATE TABLE link_card_media (
  media_id TEXT NOT NULL PRIMARY KEY,
  remote_url TEXT NOT NULL,
  content_type TEXT NOT NULL,
  width INTEGER NOT NULL,
  height INTEGER NOT NULL,
  blurhash TEXT NOT NULL,
  description TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX link_card_media_remote_url ON link_card_media (remote_url);

-- Projection: the URL whose card each status shows (ADR-0062 §1), chosen from the current
-- revision of a status that is not deleted. The status shows no card while link_cards has no
-- row of the URL. my projection rebuild status_link_cards chooses again.
CREATE TABLE status_link_cards (
  status_id TEXT NOT NULL PRIMARY KEY,
  url TEXT NOT NULL
) STRICT;
CREATE INDEX status_link_cards_url ON status_link_cards (url);

-- Resource: the status that a status quotes (FR-114, ADR-0069 §1), fixed when the status is
-- created. quoted_uri may name a status that is not stored yet. form is fep_044f for
-- FEP-044f's quote, which its author approves, and legacy for the other spellings.
CREATE TABLE status_quotes (
  status_id TEXT NOT NULL PRIMARY KEY,
  quoted_uri TEXT NOT NULL,
  form TEXT NOT NULL CHECK (form IN ('fep_044f', 'legacy'))
) STRICT;
CREATE INDEX status_quotes_quoted_uri ON status_quotes (quoted_uri);

-- Current value: who may reply to, boost, and quote a status (ADR-0155 §4), one row per kind,
-- approval, and audience: what the author of a local status chose, which has rows of every kind,
-- or what a remote status declares in its interactionPolicy, which has rows of the kinds it
-- declares and is replaced by every Create and Update. actor_uri is the one actor of the account
-- audience, '' for the others.
CREATE TABLE status_interaction_policies (
  status_id TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('reply', 'announce', 'quote')),
  approval TEXT NOT NULL CHECK (approval IN ('automatic', 'manual')),
  audience TEXT NOT NULL CHECK (audience IN ('everyone', 'followers', 'mentioned', 'nobody', 'following', 'author', 'account')),
  actor_uri TEXT NOT NULL DEFAULT '',
  CHECK ((audience = 'account') = (actor_uri <> '')),
  PRIMARY KEY (status_id, kind, approval, audience, actor_uri)
) STRICT;

-- Event: the author of a quoting status took its quote away (ADR-0069 §3): an edit without it.
-- The quote is shown no more, whatever its approval (content.QuoteStateOf).
CREATE TABLE status_quote_detachments (
  status_id TEXT NOT NULL PRIMARY KEY,
  detached_at INTEGER NOT NULL
) STRICT;

-- Resource: an interaction that its target's author approves (ADR-0155 §8): a reply, a boost, or
-- a quote (kind) of the status target_uri by the account interacting_account_id, whose reply,
-- Announce, or quoting status is interacting_uri. direction says where the two are: inbound (a
-- remote interaction with a local status), outbound (a local one with a remote status), local
-- (both here), remote (both elsewhere, kept for the approval that a third server verified).
-- activity_uri is the ReplyRequest, AnnounceRequest, or QuoteRequest that asked, '' for an
-- interaction that came without one. visibility is the boost's, for a boost that is recorded only
-- once it is approved; '' for the others. target_account_id is the target's author, NULL while the
-- target is not stored.
CREATE TABLE interaction_requests (
  id TEXT NOT NULL PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('reply', 'announce', 'quote')),
  direction TEXT NOT NULL CHECK (direction IN ('inbound', 'outbound', 'local', 'remote')),
  target_uri TEXT NOT NULL,
  target_account_id TEXT,
  interacting_uri TEXT NOT NULL,
  interacting_account_id TEXT NOT NULL,
  activity_uri TEXT NOT NULL DEFAULT '',
  visibility TEXT NOT NULL DEFAULT '' CHECK (visibility IN ('', 'public', 'unlisted', 'private')),
  created_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX interaction_requests_kind_interacting_uri_target_uri ON interaction_requests (kind, interacting_uri, target_uri);
CREATE INDEX interaction_requests_target_uri ON interaction_requests (target_uri);
CREATE INDEX interaction_requests_interacting_uri ON interaction_requests (interacting_uri);
CREATE INDEX interaction_requests_interacting_account_id_kind ON interaction_requests (interacting_account_id, kind);

-- Event: the answer to an interaction request (ADR-0155 §8): approved, refused, or the approval
-- taken back; or the request withdrawn by the account that interacts, which undid its boost or
-- deleted its reply while it waited. authorization_uri is the ReplyAuthorization, AnnounceAuthorization, or
-- QuoteAuthorization that an accepted event verified or gave, or that a revoked event deleted;
-- NULL for the others and for the approval of an interaction with the author's own status.
CREATE TABLE interaction_request_events (
  id TEXT NOT NULL PRIMARY KEY,
  request_id TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('accepted', 'rejected', 'revoked', 'withdrawn')),
  authorization_uri TEXT,
  occurred_at INTEGER NOT NULL,
  CHECK (authorization_uri IS NULL OR kind IN ('accepted', 'revoked'))
) STRICT;
CREATE INDEX interaction_request_events_request_id_id ON interaction_request_events (request_id, id);

-- Projection: the current state of each interaction request, derived from its events
-- (content.InteractionStateOf). target_account_id and kind are the request's, so that the
-- pending requests of an author are paged without a join.
CREATE TABLE interaction_request_states (
  request_id TEXT NOT NULL PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('reply', 'announce', 'quote')),
  target_account_id TEXT,
  state TEXT NOT NULL CHECK (state IN ('pending', 'accepted', 'rejected', 'revoked', 'withdrawn')),
  authorization_uri TEXT,
  CHECK (authorization_uri IS NULL OR state = 'accepted')
) STRICT;
CREATE INDEX interaction_request_states_target_account_id_state_request_id ON interaction_request_states (target_account_id, state, request_id);
CREATE INDEX interaction_request_states_authorization_uri ON interaction_request_states (authorization_uri);

-- Resource: this server's approval of an interaction with a local status (GoToSocial's
-- ReplyAuthorization and AnnounceAuthorization, FEP-044f's QuoteAuthorization; ADR-0155 §8).
-- interacting_uri is the reply, Announce, or quoting status, local or remote; its IRI is
-- /ap/{kind}_authorizations/{id}. An interaction has one per target status.
CREATE TABLE interaction_authorizations (
  id TEXT NOT NULL PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('reply', 'announce', 'quote')),
  interacting_uri TEXT NOT NULL,
  interacting_account_id TEXT NOT NULL,
  target_status_id TEXT NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX interaction_authorizations_kind_interacting_uri_target_status_id ON interaction_authorizations (kind, interacting_uri, target_status_id);
CREATE INDEX interaction_authorizations_target_status_id_id ON interaction_authorizations (target_status_id, id);

-- Event: the target's author revoked an approval (only of quotes, ADR-0155 §8); its IRI answers
-- 410 from then on.
CREATE TABLE interaction_authorization_revocations (
  authorization_id TEXT NOT NULL PRIMARY KEY,
  revoked_at INTEGER NOT NULL
) STRICT;

-- ---------------------------------------------------------------------------------------------
-- content: custom emoji and polls of statuses. Owned by internal/app/content.
-- ---------------------------------------------------------------------------------------------

-- Resource: a custom emoji, unique by its shortcode on a domain ('' for this instance). uri is
-- the id of a remote emoji's Emoji object. created_by_user_id is the user who made a local emoji
-- (ADR-0070 §7): the requester of an approved request, or the administrator who registered or
-- copied it; NULL for one made with the CLI and for a remote one. It never changes.
CREATE TABLE custom_emojis (
  id TEXT NOT NULL PRIMARY KEY,
  shortcode TEXT NOT NULL,
  domain TEXT NOT NULL,
  uri TEXT,
  created_by_user_id TEXT,
  created_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX custom_emojis_shortcode_domain ON custom_emojis (shortcode, domain);
CREATE INDEX custom_emojis_domain_shortcode ON custom_emojis (domain, shortcode);
CREATE UNIQUE INDEX custom_emojis_uri ON custom_emojis (uri);
-- The creators' own emoji (/custom_emojis/mine).
CREATE INDEX custom_emojis_created_by_user_id_id ON custom_emojis (created_by_user_id, id);

-- Event (revision): the image of a custom emoji. The newest row is the current image.
CREATE TABLE custom_emoji_images (
  id TEXT NOT NULL PRIMARY KEY,
  emoji_id TEXT NOT NULL,
  media_id TEXT NOT NULL,
  revised_at INTEGER NOT NULL
) STRICT;
CREATE INDEX custom_emoji_images_emoji_id_id ON custom_emoji_images (emoji_id, id DESC);
-- The remote media cache looks up whether a media file is a custom emoji image (avatars policy).
CREATE INDEX custom_emoji_images_media_id ON custom_emoji_images (media_id);

-- Current value: the settings of a custom emoji (ADR-0051 §1). No row means enabled, shown in the
-- picker, and without a category. A remote emoji uses enabled only.
CREATE TABLE custom_emoji_settings (
  emoji_id TEXT NOT NULL PRIMARY KEY,
  enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
  visible_in_picker INTEGER NOT NULL CHECK (visible_in_picker IN (0, 1)),
  category TEXT CHECK (category IS NULL OR length(category) BETWEEN 1 AND 64)
) STRICT;

-- Current value: the other names of a local custom emoji that the picker finds it by (ADR-0051
-- §1), of the characters of a shortcode.
CREATE TABLE custom_emoji_aliases (
  emoji_id TEXT NOT NULL,
  alias TEXT NOT NULL,
  PRIMARY KEY (emoji_id, alias)
) STRICT;

-- Resource: a request of a holder of create_custom_emojis (ADR-0070 §2, §3): to create a local
-- custom emoji (kind create, emoji_id NULL) or to replace the image of one the requester made
-- (kind image, emoji_id the emoji, shortcode a copy of its own). media_id is an upload of the
-- requester's local account. Kept after it ends, for the requester's history and the audit log;
-- requester_user_id is NULL once the requester's account has been erased.
CREATE TABLE custom_emoji_requests (
  id TEXT NOT NULL PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('create', 'image')),
  requester_user_id TEXT,
  emoji_id TEXT,
  shortcode TEXT NOT NULL,
  media_id TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  CHECK ((kind = 'create') = (emoji_id IS NULL))
) STRICT;
CREATE INDEX custom_emoji_requests_requester_user_id_id ON custom_emoji_requests (requester_user_id, id);
-- The media cleanup keeps the upload of a pending request.
CREATE INDEX custom_emoji_requests_media_id ON custom_emoji_requests (media_id);

-- Event: the end of a custom emoji request, at most one per request; a request without one is
-- pending. decided_by_user_id is NULL for the CLI and for lapsed (a request to replace the image
-- of an emoji that was deleted, or a pending request of an erased account); reason is the optional
-- reason of a rejection; emoji_id is the emoji that an approval made or changed.
CREATE TABLE custom_emoji_request_outcomes (
  id TEXT NOT NULL PRIMARY KEY,
  request_id TEXT NOT NULL,
  outcome TEXT NOT NULL CHECK (outcome IN ('approved', 'rejected', 'withdrawn', 'lapsed')),
  decided_by_user_id TEXT,
  reason TEXT CHECK (reason IS NULL OR length(reason) BETWEEN 1 AND 500),
  emoji_id TEXT,
  decided_at INTEGER NOT NULL,
  CHECK (reason IS NULL OR outcome = 'rejected'),
  CHECK ((outcome = 'approved') = (emoji_id IS NOT NULL))
) STRICT;
CREATE UNIQUE INDEX custom_emoji_request_outcomes_request_id ON custom_emoji_request_outcomes (request_id);

-- Projection: the pending custom emoji requests, written with the request and deleted with its
-- outcome in the same transaction; rebuilt from custom_emoji_requests without an outcome.
-- reserved_shortcode is the shortcode that a request to create reserves, which no other request
-- and no new local emoji may take; emoji_id is the emoji of a request to replace an image, at
-- most one pending per emoji.
CREATE TABLE custom_emoji_pending_requests (
  request_id TEXT NOT NULL PRIMARY KEY,
  requester_user_id TEXT NOT NULL,
  reserved_shortcode TEXT,
  emoji_id TEXT,
  CHECK ((reserved_shortcode IS NULL) <> (emoji_id IS NULL))
) STRICT;
CREATE UNIQUE INDEX custom_emoji_pending_requests_reserved_shortcode ON custom_emoji_pending_requests (reserved_shortcode);
CREATE UNIQUE INDEX custom_emoji_pending_requests_emoji_id ON custom_emoji_pending_requests (emoji_id);
CREATE INDEX custom_emoji_pending_requests_requester_user_id ON custom_emoji_pending_requests (requester_user_id);

-- Event (child of a revision): the poll of a status revision (FR-112). closes_at is NULL for a
-- poll without an end; hide_totals hides the counts of a local poll until it ends.
CREATE TABLE polls (
  id TEXT NOT NULL PRIMARY KEY,
  revision_id TEXT NOT NULL,
  multiple INTEGER NOT NULL CHECK (multiple IN (0, 1)),
  hide_totals INTEGER NOT NULL CHECK (hide_totals IN (0, 1)),
  closes_at INTEGER
) STRICT;
CREATE UNIQUE INDEX polls_revision_id ON polls (revision_id);

-- Event: a remote status taken in only because a relay sent it (ADR-0006), kept for
-- relay_status_retention_days instead of remote_status_retention_days. relay_id is the relay it came from,
-- kept as an ID after the relay is deleted. Purged with the status.
CREATE TABLE relayed_statuses (
  status_id TEXT NOT NULL PRIMARY KEY,
  relay_id TEXT NOT NULL,
  received_at INTEGER NOT NULL
) STRICT;

-- Event (child of a poll): one choice of a poll.
CREATE TABLE poll_options (
  poll_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position >= 0),
  title TEXT NOT NULL,
  PRIMARY KEY (poll_id, position)
) STRICT;

-- Event: one choice an account voted for in a poll (FR-112): a vote with several choices is one
-- row per choice. uri is the id of the Note that carries the choice to a remote poll's server,
-- or that a remote voter sent; votes are never taken back.
CREATE TABLE poll_votes (
  id TEXT NOT NULL PRIMARY KEY,
  poll_id TEXT NOT NULL,
  account_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position >= 0),
  uri TEXT,
  voted_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX poll_votes_poll_id_account_id_position ON poll_votes (poll_id, account_id, position);
CREATE UNIQUE INDEX poll_votes_uri ON poll_votes (uri);
CREATE INDEX poll_votes_account_id ON poll_votes (account_id);

-- Event: the counts of a poll: of a remote poll as its server reported them (in a Create or an
-- Update), of a local poll as its votes counted when it was posted and after each vote.
CREATE TABLE poll_tally_observations (
  id TEXT NOT NULL PRIMARY KEY,
  poll_id TEXT NOT NULL,
  voters_count INTEGER CHECK (voters_count >= 0),
  observed_at INTEGER NOT NULL
) STRICT;
CREATE INDEX poll_tally_observations_poll_id_id ON poll_tally_observations (poll_id, id DESC);

-- Event (child of an observation): the votes of one choice.
CREATE TABLE poll_tally_observation_counts (
  observation_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position >= 0),
  votes INTEGER NOT NULL CHECK (votes >= 0),
  PRIMARY KEY (observation_id, position)
) STRICT;

-- Projection: the votes of each choice of a poll, from its newest observation.
-- voters_count is NULL when the server did not report it.
CREATE TABLE poll_tallies (
  poll_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position >= 0),
  votes INTEGER NOT NULL CHECK (votes >= 0),
  voters_count INTEGER CHECK (voters_count >= 0),
  PRIMARY KEY (poll_id, position)
) STRICT;

-- moderation and content: actions on statuses (#364) ------------------------------------------

-- Projection (content): a status shown as sensitive because of a mark_statuses_sensitive action or
-- a mark_sensitive decision of a hook, until that source ends (ADR-0147 §8). source_kind names what
-- source_id points to: 'action' a moderation_actions row, 'hook_decision' a hook_decisions row. Each
-- row has exactly one source by construction; a status marked by both has two rows.
CREATE TABLE status_sensitivity_overrides (
  status_id TEXT NOT NULL,
  source_kind TEXT NOT NULL CHECK (source_kind IN ('action', 'hook_decision')),
  source_id TEXT NOT NULL,
  PRIMARY KEY (status_id, source_kind, source_id)
) STRICT;
CREATE INDEX status_sensitivity_overrides_source_kind_source_id ON status_sensitivity_overrides (source_kind, source_id);

-- The erasure of deleted local accounts' data (account, #397) looks up
-- the rows of an account.
CREATE INDEX boosts_booster_account_id ON boosts (booster_account_id);

-- ---------------------------------------------------------------------------------------------
-- content: the local posts that NodeInfo reports (#518). Owned by
-- internal/app/content.
-- ---------------------------------------------------------------------------------------------

-- Projection: the posts of each local account as Mastodon counts them for NodeInfo's
-- usage.localPosts: the statuses that are not deleted and not direct, and the boosts that are not
-- retracted, of statuses that are not deleted. No row means none.
CREATE TABLE local_post_counters (
  account_id TEXT NOT NULL PRIMARY KEY,
  posts_count INTEGER NOT NULL CHECK (posts_count > 0)
) STRICT;

-- ---------------------------------------------------------------------------------------------
-- content: drafts and scheduled posts (ADR-0156). Owned by internal/app/content.
-- ---------------------------------------------------------------------------------------------

-- Resource: a draft of a local post, which only its author reads and writes. Publishing it, and
-- deleting it, delete every row of the draft.
CREATE TABLE drafts (
  id TEXT NOT NULL PRIMARY KEY,
  account_id TEXT NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX drafts_account_id_id ON drafts (account_id, id);

-- Current value: the content of a draft, replaced by every save. language is NULL for the
-- author's default post language; in_reply_to_status_id and quoted_status_id are NULL for none.
-- updated_at is the source of the API's ETag.
CREATE TABLE draft_contents (
  draft_id TEXT NOT NULL PRIMARY KEY,
  source_text TEXT NOT NULL,
  spoiler_text TEXT NOT NULL,
  sensitive INTEGER NOT NULL CHECK (sensitive IN (0, 1)),
  language TEXT,
  visibility TEXT NOT NULL CHECK (visibility IN ('public', 'local', 'unlisted', 'private', 'direct')),
  in_reply_to_status_id TEXT,
  quoted_status_id TEXT,
  updated_at INTEGER NOT NULL
) STRICT;

-- Current value: who may reply to, boost, and quote the post of a draft, as a local author
-- chooses it (status_interaction_policies of the status it becomes): the audience admitted at
-- once (automatic) and the wider one admitted after approval (manual). A kind without rows takes
-- the author's default when the draft is published.
CREATE TABLE draft_interaction_policies (
  draft_id TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('reply', 'announce', 'quote')),
  approval TEXT NOT NULL CHECK (approval IN ('automatic', 'manual')),
  audience TEXT NOT NULL CHECK (audience IN ('everyone', 'followers', 'mentioned', 'nobody')),
  PRIMARY KEY (draft_id, kind, approval)
) STRICT;

-- Current value: the media files a draft attaches, with their alt text. The cleanup of
-- unattached uploads counts them as attached.
CREATE TABLE draft_attachments (
  draft_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position BETWEEN 0 AND 3),
  media_id TEXT NOT NULL,
  description TEXT,
  PRIMARY KEY (draft_id, position)
) STRICT;
CREATE INDEX draft_attachments_media_id ON draft_attachments (media_id);

-- Current value: the poll of a draft; its end is set when the draft is published.
CREATE TABLE draft_polls (
  draft_id TEXT NOT NULL PRIMARY KEY,
  multiple INTEGER NOT NULL CHECK (multiple IN (0, 1)),
  hide_totals INTEGER NOT NULL CHECK (hide_totals IN (0, 1)),
  duration_seconds INTEGER NOT NULL CHECK (duration_seconds BETWEEN 300 AND 2592000)
) STRICT;

-- Current value: one choice of the poll of a draft.
CREATE TABLE draft_poll_options (
  draft_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position BETWEEN 0 AND 3),
  title TEXT NOT NULL,
  PRIMARY KEY (draft_id, position)
) STRICT;

-- Current value: what makes a draft the draft of an article (ADR-0160 §2): its title and summary,
-- which may be empty while the author writes, and its cover with the cover's alt text, both NULL
-- for none. The Markdown body is draft_contents.source_text.
CREATE TABLE draft_articles (
  draft_id TEXT NOT NULL PRIMARY KEY,
  title TEXT NOT NULL,
  summary TEXT NOT NULL,
  cover_media_id TEXT,
  cover_description TEXT,
  CONSTRAINT draft_articles_cover_check CHECK ((cover_media_id IS NULL) = (cover_description IS NULL))
) STRICT;
CREATE INDEX draft_articles_cover_media_id ON draft_articles (cover_media_id);

-- Current value: a hashtag that the editor gives the article of a draft.
CREATE TABLE draft_article_tags (
  draft_id TEXT NOT NULL,
  position INTEGER NOT NULL CHECK (position BETWEEN 0 AND 9),
  name TEXT NOT NULL,
  PRIMARY KEY (draft_id, position)
) STRICT;

-- Current value: an upload of the author that the body of an article's draft names
-- (![alt](media:ID)), written again from the body by every save. The cleanup of unattached
-- uploads counts them as attached.
CREATE TABLE draft_article_images (
  draft_id TEXT NOT NULL,
  media_id TEXT NOT NULL,
  PRIMARY KEY (draft_id, media_id)
) STRICT;
CREATE INDEX draft_article_images_media_id ON draft_article_images (media_id);

-- Resource: one schedule of a draft, to publish it at publish_at. A new time is a new schedule
-- after the outcome canceled of the one before.
CREATE TABLE draft_schedules (
  id TEXT NOT NULL PRIMARY KEY,
  draft_id TEXT NOT NULL,
  publish_at INTEGER NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX draft_schedules_draft_id_id ON draft_schedules (draft_id, id);

-- Event: the end of a schedule, at most one. failure_reason says why a failed schedule did not
-- publish, for the author's screens and notification.
CREATE TABLE draft_schedule_outcomes (
  schedule_id TEXT NOT NULL PRIMARY KEY,
  outcome TEXT NOT NULL CHECK (outcome IN ('published', 'failed', 'canceled')),
  failure_reason TEXT CHECK (failure_reason IN ('restricted', 'reply_unavailable', 'quote_unavailable', 'media_unavailable', 'invalid', 'rejected')),
  occurred_at INTEGER NOT NULL,
  CONSTRAINT draft_schedule_outcomes_failed_check CHECK ((outcome = 'failed') = (failure_reason IS NOT NULL))
) STRICT;

-- Projection: the schedule in effect of each scheduled draft, written with the schedule and
-- deleted with its outcome in the same transaction; rebuilt from the draft_schedules without an
-- outcome. It keeps one schedule per draft and counts the limits of scheduled posts.
CREATE TABLE scheduled_drafts (
  draft_id TEXT NOT NULL PRIMARY KEY,
  schedule_id TEXT NOT NULL,
  account_id TEXT NOT NULL,
  publish_at INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX scheduled_drafts_schedule_id ON scheduled_drafts (schedule_id);
CREATE INDEX scheduled_drafts_account_id_publish_at ON scheduled_drafts (account_id, publish_at);
