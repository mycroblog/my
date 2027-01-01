-- SPDX-License-Identifier: AGPL-3.0-only
-- timeline: feeds (data-model 4.6, 6). Every query reads only the feed_* tables.

-- Projector writes ------------------------------------------------------------------------------

-- name: InsertFeedEntry :execrows
INSERT INTO feed_entries (
  id, kind, status_id, author_account_id, author_domain, original_author_account_id,
  original_author_domain, visibility, is_local, language, revision_seq, is_reply,
  in_reply_to_status_id, in_reply_to_account_id, has_media, has_link
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO NOTHING;

-- name: GetFeedEntry :one
SELECT id, kind, status_id, author_account_id, author_domain, original_author_account_id,
  original_author_domain, visibility, is_local, language, revision_seq, is_reply,
  in_reply_to_status_id, in_reply_to_account_id, has_media, has_link
FROM feed_entries WHERE id = ?;

-- UpdateFeedEntriesRevision moves the entries of a status (the post and its boosts) to a
-- newer revision, with its language and whether it has media and a link; an older or repeated
-- revision changes nothing.
-- name: UpdateFeedEntriesRevision :execrows
UPDATE feed_entries SET language = sqlc.arg(language), revision_seq = sqlc.arg(revision_seq),
  has_media = sqlc.arg(has_media), has_link = sqlc.arg(has_link)
WHERE status_id = sqlc.arg(status_id) AND revision_seq < sqlc.arg(revision_seq);

-- SetFeedReplyTargets gives the post entries of the replies status_ids (a JSON array) their parent
-- and its author, as content links them.
-- name: SetFeedReplyTargets :exec
UPDATE feed_entries SET in_reply_to_status_id = CAST(sqlc.arg(parent_status_id) AS TEXT),
  in_reply_to_account_id = CAST(sqlc.arg(parent_account_id) AS TEXT)
WHERE kind = 'post' AND status_id IN (SELECT value FROM json_each(CAST(sqlc.arg(status_ids) AS TEXT)));

-- ClearFeedReplyTargetsTo takes the reply target off the entries that reply to the deleted parents
-- parent_status_ids (a JSON array).
-- name: ClearFeedReplyTargetsTo :exec
UPDATE feed_entries SET in_reply_to_status_id = NULL, in_reply_to_account_id = NULL
WHERE in_reply_to_status_id IN (SELECT value FROM json_each(CAST(sqlc.arg(parent_status_ids) AS TEXT)));

-- name: DeleteFeedEntry :exec
DELETE FROM feed_entries WHERE id = ?;

-- name: DeleteFeedEntriesOfStatus :exec
DELETE FROM feed_entries WHERE status_id = ?;

-- name: DeleteFeedDirectRecipients :exec
DELETE FROM feed_direct_recipients WHERE entry_id = ?;

-- name: DeleteFeedTagEntries :exec
DELETE FROM feed_tag_entries WHERE entry_id = ?;

-- name: UpsertFeedFollowEdge :exec
INSERT INTO feed_follow_edges (follower_account_id, followee_account_id, show_boosts) VALUES (?, ?, ?)
ON CONFLICT (follower_account_id, followee_account_id) DO UPDATE SET show_boosts = excluded.show_boosts;

-- name: DeleteFeedFollowEdge :exec
DELETE FROM feed_follow_edges WHERE follower_account_id = ? AND followee_account_id = ?;

-- name: UpsertFeedExclusion :exec
INSERT INTO feed_exclusions (viewer_account_id, target_account_id, reason, expires_at) VALUES (?, ?, ?, ?)
ON CONFLICT (viewer_account_id, target_account_id, reason) DO UPDATE SET expires_at = excluded.expires_at;

-- name: DeleteFeedExclusion :exec
DELETE FROM feed_exclusions WHERE viewer_account_id = ? AND target_account_id = ? AND reason = ?;

-- name: InsertFeedDomainMute :exec
INSERT INTO feed_domain_mutes (viewer_account_id, domain) VALUES (?, ?)
ON CONFLICT (viewer_account_id, domain) DO NOTHING;

-- name: DeleteFeedDomainMute :exec
DELETE FROM feed_domain_mutes WHERE viewer_account_id = ? AND domain = ?;

-- name: UpsertFeedAuthorRestriction :exec
INSERT INTO feed_author_restrictions (account_id, restriction, effective_until) VALUES (?, ?, ?)
ON CONFLICT (account_id, restriction) DO UPDATE SET effective_until = excluded.effective_until;

-- name: DeleteFeedAuthorRestriction :exec
DELETE FROM feed_author_restrictions WHERE account_id = ? AND restriction = ?;

-- name: UpsertFeedDomainRestriction :exec
INSERT INTO feed_domain_restrictions (domain, restriction, effective_until) VALUES (?, ?, ?)
ON CONFLICT (domain, restriction) DO UPDATE SET effective_until = excluded.effective_until;

-- name: DeleteFeedDomainRestriction :exec
DELETE FROM feed_domain_restrictions WHERE domain = ? AND restriction = ?;

-- Rebuild ---------------------------------------------------------------------------------------

-- name: DeleteAllFeedEntries :exec
DELETE FROM feed_entries;

-- name: DeleteAllFeedDirectRecipients :exec
DELETE FROM feed_direct_recipients;

-- name: DeleteAllFeedTagEntries :exec
DELETE FROM feed_tag_entries;

-- name: DeleteAllTagUsage :exec
DELETE FROM tag_usage;

-- name: DeleteAllFeedFollowEdges :exec
DELETE FROM feed_follow_edges;

-- name: DeleteAllFeedExclusions :exec
DELETE FROM feed_exclusions;

-- name: DeleteAllFeedDomainMutes :exec
DELETE FROM feed_domain_mutes;

-- Projection contents, for verifying the projections -----------------------------------------

-- name: ListAllFeedEntries :many
SELECT id, kind, status_id, author_account_id, author_domain, original_author_account_id,
  original_author_domain, visibility, is_local, language, revision_seq, is_reply,
  in_reply_to_status_id, in_reply_to_account_id, has_media, has_link
FROM feed_entries ORDER BY id;

-- name: ListAllFeedDirectRecipients :many
SELECT entry_id, recipient_account_id FROM feed_direct_recipients ORDER BY entry_id, recipient_account_id;

-- name: ListAllFeedTagEntries :many
SELECT tag_id, entry_id, author_account_id, visibility, is_local, revised_at FROM feed_tag_entries ORDER BY tag_id, entry_id;

-- name: ListAllTagUsage :many
SELECT tag_id, statuses_count, last_used_at FROM tag_usage ORDER BY tag_id;

-- name: ListAllFeedFollowEdges :many
SELECT follower_account_id, followee_account_id, show_boosts FROM feed_follow_edges
ORDER BY follower_account_id, followee_account_id;

-- name: ListAllFeedExclusions :many
SELECT viewer_account_id, target_account_id, reason, expires_at FROM feed_exclusions
ORDER BY viewer_account_id, target_account_id, reason;

-- name: ListAllFeedDomainMutes :many
SELECT viewer_account_id, domain FROM feed_domain_mutes ORDER BY viewer_account_id, domain;

-- Timelines (data-model 6) ----------------------------------------------------------------------
-- A list argument is a JSON array of strings, read with json_each: the SQLite engine of sqlc
-- expands sqlc.slice into plain ? placeholders, which SQLite numbers after the largest ?N, so a
-- slice followed by another argument would bind the wrong values.
-- before = '' starts at the newest entry. A language filter applies when all_languages is 0,
-- as i18n.LanguageFilter says: entries in an undetermined language ('und') always pass. A restriction or mute applies while
-- its end is NULL or after now. A domain restriction also covers the subdomains of its domain.

-- The accounts among follower_ids whose home timelines follow the followee.
-- name: ListFeedFollowersAmong :many
SELECT follower_account_id FROM feed_follow_edges
WHERE followee_account_id = sqlc.arg(followee) AND follower_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(follower_ids) AS TEXT)));

-- ListHomeEntries is the home timeline (FR-201) of a viewer: the posts of the viewer and of the
-- accounts the viewer follows, their boosts unless the follow hides them, and the viewer's own
-- boosts, within the read window (id >= window_floor). A reply is listed only when its parent's
-- author is known and is the viewer, the reply's own author, or an account the viewer follows.
-- name: ListHomeEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_entries e
WHERE e.author_account_id IN (
    SELECT f.followee_account_id FROM feed_follow_edges f WHERE f.follower_account_id = sqlc.arg(viewer)
    UNION ALL SELECT CAST(sqlc.arg(viewer) AS TEXT))
  AND (CAST(sqlc.arg(before) AS TEXT) = '' OR e.id < CAST(sqlc.arg(before) AS TEXT))
  AND e.id >= CAST(sqlc.arg(window_floor) AS TEXT)
  AND (e.kind = 'post' OR e.author_account_id = sqlc.arg(viewer) OR EXISTS (
    SELECT 1 FROM feed_follow_edges f
    WHERE f.follower_account_id = sqlc.arg(viewer) AND f.followee_account_id = e.author_account_id AND f.show_boosts = 1))
  AND (e.is_reply = 0 OR e.in_reply_to_account_id IN (sqlc.arg(viewer), e.author_account_id) OR EXISTS (
    SELECT 1 FROM feed_follow_edges f
    WHERE f.follower_account_id = sqlc.arg(viewer) AND f.followee_account_id = e.in_reply_to_account_id))
  AND (e.visibility <> 'direct' OR e.author_account_id = sqlc.arg(viewer) OR EXISTS (
    SELECT 1 FROM feed_direct_recipients d WHERE d.recipient_account_id = sqlc.arg(viewer) AND d.entry_id = e.id))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.arg(viewer)
      AND x.target_account_id IN (e.author_account_id, e.original_author_account_id)
      AND (x.expires_at IS NULL OR x.expires_at > CAST(sqlc.arg(now) AS INTEGER)))
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id IN (e.author_account_id, e.original_author_account_id) AND r.restriction = 'profile_view'
      AND (r.effective_until IS NULL OR r.effective_until > CAST(sqlc.arg(now) AS INTEGER)))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_restrictions dr
    WHERE dr.restriction = 'profile_view'
      AND (dr.effective_until IS NULL OR dr.effective_until > CAST(sqlc.arg(now) AS INTEGER))
      AND (dr.domain IN (e.author_domain, e.original_author_domain)
        OR substr(e.author_domain, -(length(dr.domain) + 1)) = '.' || dr.domain
        OR substr(e.original_author_domain, -(length(dr.domain) + 1)) = '.' || dr.domain))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.arg(viewer) AND e.kind = 'boost' AND e.author_account_id <> sqlc.arg(viewer)
      AND (dm.domain = e.original_author_domain OR substr(e.original_author_domain, -(length(dm.domain) + 1)) = '.' || dm.domain))
  AND (CAST(sqlc.arg(all_languages) AS INTEGER) = 1 OR e.language = 'und'
    OR EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(language_heads) AS TEXT)) h WHERE e.language || '-' GLOB h.value || '-*')
    OR (substr(e.language, 1, instr(e.language || '-', '-') - 1) IN (SELECT value FROM json_each(CAST(sqlc.arg(language_bases) AS TEXT)))
      AND substr(e.language, instr(e.language || '-', '-') + 1) || '-' NOT GLOB '[A-Z][a-z][a-z][a-z]-*'
      AND NOT EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(other_language_regions) AS TEXT)) r WHERE e.language || '-' GLOB r.value || '-*')))
ORDER BY e.id DESC
LIMIT sqlc.arg(page_limit);

-- ListLocalEntries is the local timeline (FR-202): the public and local posts of local accounts
-- (public only when include_local is 0, for visitors that are not logged in), except those of
-- authors kept from discovery and those the viewer ('' for none) blocks, is blocked by, or mutes,
-- from window_floor ('' for no bound) up. A reply is listed only when it replies to its own author.
-- The terms of the partial index feed_entries_local are written as it writes them, so that the
-- planner uses it.
-- name: ListLocalEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_entries e
WHERE e.is_local = 1 AND e.kind = 'post' AND e.visibility IN ('public', 'local')
  AND (e.is_reply = 0 OR e.in_reply_to_account_id = e.author_account_id)
  AND (CAST(sqlc.arg(include_local) AS INTEGER) = 1 OR e.visibility = 'public')
  AND (CAST(sqlc.arg(before) AS TEXT) = '' OR e.id < CAST(sqlc.arg(before) AS TEXT))
  AND e.id >= CAST(sqlc.arg(window_floor) AS TEXT)
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id = e.author_account_id
      AND r.restriction IN ('public_discovery', 'visibility_ceiling_private', 'profile_view')
      AND (r.effective_until IS NULL OR r.effective_until > CAST(sqlc.arg(now) AS INTEGER)))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.arg(viewer) AND x.target_account_id = e.author_account_id
      AND (x.expires_at IS NULL OR x.expires_at > CAST(sqlc.arg(now) AS INTEGER)))
  AND (CAST(sqlc.arg(all_languages) AS INTEGER) = 1 OR e.language = 'und'
    OR EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(language_heads) AS TEXT)) h WHERE e.language || '-' GLOB h.value || '-*')
    OR (substr(e.language, 1, instr(e.language || '-', '-') - 1) IN (SELECT value FROM json_each(CAST(sqlc.arg(language_bases) AS TEXT)))
      AND substr(e.language, instr(e.language || '-', '-') + 1) || '-' NOT GLOB '[A-Z][a-z][a-z][a-z]-*'
      AND NOT EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(other_language_regions) AS TEXT)) r WHERE e.language || '-' GLOB r.value || '-*')))
ORDER BY e.id DESC
LIMIT sqlc.arg(page_limit);

-- ListPublicEntries is the federated timeline (FR-202): the public posts of local and remote
-- accounts, except those of authors and domains kept from discovery and those the viewer ('' for
-- none) blocks, is blocked by, or mutes,
-- from window_floor ('' for no bound) up. A reply is listed only when it replies to its own author.
-- The terms of the partial index feed_entries_public are written as it writes them, so that the
-- planner uses it.
-- name: ListPublicEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_entries e
WHERE e.kind = 'post' AND e.visibility = 'public'
  AND (e.is_reply = 0 OR e.in_reply_to_account_id = e.author_account_id)
  AND (CAST(sqlc.arg(before) AS TEXT) = '' OR e.id < CAST(sqlc.arg(before) AS TEXT))
  AND e.id >= CAST(sqlc.arg(window_floor) AS TEXT)
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id = e.author_account_id
      AND r.restriction IN ('public_discovery', 'visibility_ceiling_private', 'profile_view')
      AND (r.effective_until IS NULL OR r.effective_until > CAST(sqlc.arg(now) AS INTEGER)))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_restrictions dr
    WHERE dr.restriction IN ('public_discovery', 'profile_view')
      AND (dr.effective_until IS NULL OR dr.effective_until > CAST(sqlc.arg(now) AS INTEGER))
      AND (dr.domain = e.author_domain OR substr(e.author_domain, -(length(dr.domain) + 1)) = '.' || dr.domain))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.arg(viewer) AND x.target_account_id = e.author_account_id
      AND (x.expires_at IS NULL OR x.expires_at > CAST(sqlc.arg(now) AS INTEGER)))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.arg(viewer)
      AND (dm.domain = e.author_domain OR substr(e.author_domain, -(length(dm.domain) + 1)) = '.' || dm.domain))
  AND (CAST(sqlc.arg(all_languages) AS INTEGER) = 1 OR e.language = 'und'
    OR EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(language_heads) AS TEXT)) h WHERE e.language || '-' GLOB h.value || '-*')
    OR (substr(e.language, 1, instr(e.language || '-', '-') - 1) IN (SELECT value FROM json_each(CAST(sqlc.arg(language_bases) AS TEXT)))
      AND substr(e.language, instr(e.language || '-', '-') + 1) || '-' NOT GLOB '[A-Z][a-z][a-z][a-z]-*'
      AND NOT EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(other_language_regions) AS TEXT)) r WHERE e.language || '-' GLOB r.value || '-*')))
ORDER BY e.id DESC
LIMIT sqlc.arg(page_limit);

-- ListTagEntries is the timeline of a hashtag (FR-203): the public and local posts with the tag
-- (public only when include_local is 0), with the exclusions of ListLocalEntries and of the
-- author's domain. local_only keeps the posts of local authors, and exclude_replies leaves out
-- the posts that reply to a status (the Atom feed of a hashtag, FR-213).
-- name: ListTagEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_tag_entries t
JOIN feed_entries e ON e.id = t.entry_id
WHERE t.tag_id = sqlc.arg(tag_id) AND t.visibility IN ('public', 'local')
  AND (CAST(sqlc.arg(include_local) AS INTEGER) = 1 OR t.visibility = 'public')
  AND (CAST(sqlc.arg(local_only) AS INTEGER) = 0 OR t.is_local = 1)
  AND (CAST(sqlc.arg(exclude_replies) AS INTEGER) = 0 OR e.is_reply = 0)
  AND (CAST(sqlc.arg(before) AS TEXT) = '' OR t.entry_id < CAST(sqlc.arg(before) AS TEXT))
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id = t.author_account_id
      AND r.restriction IN ('public_discovery', 'visibility_ceiling_private', 'profile_view')
      AND (r.effective_until IS NULL OR r.effective_until > CAST(sqlc.arg(now) AS INTEGER)))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_restrictions dr
    WHERE dr.restriction IN ('public_discovery', 'profile_view')
      AND (dr.effective_until IS NULL OR dr.effective_until > CAST(sqlc.arg(now) AS INTEGER))
      AND (dr.domain = e.author_domain OR substr(e.author_domain, -(length(dr.domain) + 1)) = '.' || dr.domain))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.arg(viewer) AND x.target_account_id = t.author_account_id
      AND (x.expires_at IS NULL OR x.expires_at > CAST(sqlc.arg(now) AS INTEGER)))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.arg(viewer)
      AND (dm.domain = e.author_domain OR substr(e.author_domain, -(length(dm.domain) + 1)) = '.' || dm.domain))
  AND (CAST(sqlc.arg(all_languages) AS INTEGER) = 1 OR e.language = 'und'
    OR EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(language_heads) AS TEXT)) h WHERE e.language || '-' GLOB h.value || '-*')
    OR (substr(e.language, 1, instr(e.language || '-', '-') - 1) IN (SELECT value FROM json_each(CAST(sqlc.arg(language_bases) AS TEXT)))
      AND substr(e.language, instr(e.language || '-', '-') + 1) || '-' NOT GLOB '[A-Z][a-z][a-z][a-z]-*'
      AND NOT EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(other_language_regions) AS TEXT)) r WHERE e.language || '-' GLOB r.value || '-*')))
ORDER BY t.entry_id DESC
LIMIT sqlc.arg(page_limit);

-- ListProfileEntries is the profile timeline (FR-204) of an author: the author's posts and
-- boosts of each visibility whose include_* flag is 1, and, when include_direct is 1, the
-- direct posts addressed to the viewer (all of them when the viewer is the author). Boosts of
-- statuses whose author the viewer excludes, or whose author or domain is hidden from
-- profiles, are left out. exclude_replies leaves out the posts that reply to a status, and
-- exclude_boosts the boosts; only_media keeps the entries with media, and only_links those with a
-- link (a boost has those of the status it boosts).
-- name: ListProfileEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_entries e
WHERE e.author_account_id = sqlc.arg(author)
  AND (CAST(sqlc.arg(before) AS TEXT) = '' OR e.id < CAST(sqlc.arg(before) AS TEXT))
  AND ((e.visibility = 'public' AND CAST(sqlc.arg(include_public) AS INTEGER) = 1)
    OR (e.visibility = 'local' AND CAST(sqlc.arg(include_local) AS INTEGER) = 1)
    OR (e.visibility = 'unlisted' AND CAST(sqlc.arg(include_unlisted) AS INTEGER) = 1)
    OR (e.visibility = 'private' AND CAST(sqlc.arg(include_private) AS INTEGER) = 1)
    OR (CAST(sqlc.arg(include_direct) AS INTEGER) = 1
    AND e.visibility = 'direct' AND (e.author_account_id = sqlc.arg(viewer) OR EXISTS (
      SELECT 1 FROM feed_direct_recipients d WHERE d.recipient_account_id = sqlc.arg(viewer) AND d.entry_id = e.id))))
  AND (e.original_author_account_id = e.author_account_id OR (
    NOT EXISTS (
      SELECT 1 FROM feed_exclusions x
      WHERE x.viewer_account_id = sqlc.arg(viewer) AND x.target_account_id = e.original_author_account_id
        AND (x.expires_at IS NULL OR x.expires_at > CAST(sqlc.arg(now) AS INTEGER)))
    AND NOT EXISTS (
      SELECT 1 FROM feed_author_restrictions r
      WHERE r.account_id = e.original_author_account_id AND r.restriction = 'profile_view'
        AND (r.effective_until IS NULL OR r.effective_until > CAST(sqlc.arg(now) AS INTEGER)))
    AND NOT EXISTS (
      SELECT 1 FROM feed_domain_restrictions dr
      WHERE dr.restriction = 'profile_view'
        AND (dr.effective_until IS NULL OR dr.effective_until > CAST(sqlc.arg(now) AS INTEGER))
        AND (dr.domain = e.original_author_domain
          OR substr(e.original_author_domain, -(length(dr.domain) + 1)) = '.' || dr.domain))))
  AND (e.original_author_account_id = e.author_account_id OR NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.arg(viewer)
      AND (dm.domain = e.original_author_domain OR substr(e.original_author_domain, -(length(dm.domain) + 1)) = '.' || dm.domain)))
  AND (CAST(sqlc.arg(all_languages) AS INTEGER) = 1 OR e.language = 'und'
    OR EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(language_heads) AS TEXT)) h WHERE e.language || '-' GLOB h.value || '-*')
    OR (substr(e.language, 1, instr(e.language || '-', '-') - 1) IN (SELECT value FROM json_each(CAST(sqlc.arg(language_bases) AS TEXT)))
      AND substr(e.language, instr(e.language || '-', '-') + 1) || '-' NOT GLOB '[A-Z][a-z][a-z][a-z]-*'
      AND NOT EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(other_language_regions) AS TEXT)) r WHERE e.language || '-' GLOB r.value || '-*')))
  AND (CAST(sqlc.arg(exclude_replies) AS INTEGER) = 0 OR e.is_reply = 0)
  AND (CAST(sqlc.arg(exclude_boosts) AS INTEGER) = 0 OR e.kind = 'post')
  AND (CAST(sqlc.arg(only_media) AS INTEGER) = 0 OR e.has_media = 1)
  AND (CAST(sqlc.arg(only_links) AS INTEGER) = 0 OR e.has_link = 1)
ORDER BY e.id DESC
LIMIT sqlc.arg(page_limit);

-- ListProfileTagEntries is ListProfileEntries narrowed to the author's posts with the hashtag
-- tag_id (the posts of a profile tagged with it): no boosts, which carry no hashtags of their own.
-- only_media and only_links narrow it as they narrow ListProfileEntries.
-- name: ListProfileTagEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_tag_entries t
JOIN feed_entries e ON e.id = t.entry_id
WHERE t.author_account_id = sqlc.arg(author) AND t.tag_id = sqlc.arg(tag_id)
  AND (CAST(sqlc.arg(before) AS TEXT) = '' OR t.entry_id < CAST(sqlc.arg(before) AS TEXT))
  AND ((t.visibility = 'public' AND CAST(sqlc.arg(include_public) AS INTEGER) = 1)
    OR (t.visibility = 'local' AND CAST(sqlc.arg(include_local) AS INTEGER) = 1)
    OR (t.visibility = 'unlisted' AND CAST(sqlc.arg(include_unlisted) AS INTEGER) = 1)
    OR (t.visibility = 'private' AND CAST(sqlc.arg(include_private) AS INTEGER) = 1)
    OR (CAST(sqlc.arg(include_direct) AS INTEGER) = 1
    AND t.visibility = 'direct' AND (t.author_account_id = sqlc.arg(viewer) OR EXISTS (
      SELECT 1 FROM feed_direct_recipients d WHERE d.recipient_account_id = sqlc.arg(viewer) AND d.entry_id = t.entry_id))))
  AND (CAST(sqlc.arg(all_languages) AS INTEGER) = 1 OR e.language = 'und'
    OR EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(language_heads) AS TEXT)) h WHERE e.language || '-' GLOB h.value || '-*')
    OR (substr(e.language, 1, instr(e.language || '-', '-') - 1) IN (SELECT value FROM json_each(CAST(sqlc.arg(language_bases) AS TEXT)))
      AND substr(e.language, instr(e.language || '-', '-') + 1) || '-' NOT GLOB '[A-Z][a-z][a-z][a-z]-*'
      AND NOT EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(other_language_regions) AS TEXT)) r WHERE e.language || '-' GLOB r.value || '-*')))
  AND (CAST(sqlc.arg(exclude_replies) AS INTEGER) = 0 OR e.is_reply = 0)
  AND (CAST(sqlc.arg(only_media) AS INTEGER) = 0 OR e.has_media = 1)
  AND (CAST(sqlc.arg(only_links) AS INTEGER) = 0 OR e.has_link = 1)
ORDER BY t.entry_id DESC
LIMIT sqlc.arg(page_limit);

-- Relation facts of a page, for re-applying CanView ---------------------------------------------

-- name: ListFeedFollowedAmong :many
SELECT followee_account_id FROM feed_follow_edges
WHERE follower_account_id = sqlc.arg(viewer) AND followee_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT)));

-- name: ListFeedExclusionsAmong :many
SELECT target_account_id, reason FROM feed_exclusions
WHERE viewer_account_id = sqlc.arg(viewer) AND (expires_at IS NULL OR expires_at > CAST(sqlc.arg(now) AS INTEGER))
  AND target_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT)));

-- name: ListFeedDomainMutesAmong :many
SELECT domain FROM feed_domain_mutes
WHERE viewer_account_id = sqlc.arg(viewer) AND domain IN (SELECT value FROM json_each(CAST(sqlc.arg(domains) AS TEXT)));

-- name: ListFeedAuthorRestrictionsAmong :many
SELECT account_id, restriction FROM feed_author_restrictions
WHERE (effective_until IS NULL OR effective_until > CAST(sqlc.arg(now) AS INTEGER))
  AND account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT)));

-- name: ListFeedDomainRestrictionsAmong :many
SELECT domain, restriction FROM feed_domain_restrictions
WHERE (effective_until IS NULL OR effective_until > CAST(sqlc.arg(now) AS INTEGER))
  AND domain IN (SELECT value FROM json_each(CAST(sqlc.arg(domains) AS TEXT)));

-- name: ListFeedDirectEntriesAmong :many
SELECT entry_id FROM feed_direct_recipients
WHERE recipient_account_id = sqlc.arg(viewer) AND entry_id IN (SELECT value FROM json_each(CAST(sqlc.arg(entry_ids) AS TEXT)));

-- tag_usage (ADR-0092 section 1): the posts of visibility public, local, and unlisted count; the
-- statements run after feed_tag_entries has changed, and last_used_at is read back from it.

-- ListCountedFeedTagIDs returns the tags of an entry that tag_usage counts.
-- name: ListCountedFeedTagIDs :many
SELECT tag_id FROM feed_tag_entries WHERE entry_id = ? AND visibility IN ('public', 'local', 'unlisted') ORDER BY tag_id;

-- ListTagUsageOf returns the usage of the tags among ids that have a row.
-- name: ListTagUsageOf :many
SELECT tag_id, statuses_count, last_used_at FROM tag_usage WHERE tag_id IN (sqlc.slice(ids)) ORDER BY tag_id;

-- Lists (data-model 4.6, ADR-0013) -----------------------------------------------------------------

-- name: InsertList :exec
INSERT INTO lists (id, owner_account_id, created_at) VALUES (?, ?, ?);

-- name: UpsertListName :exec
INSERT INTO list_names (list_id, name) VALUES (?, ?)
ON CONFLICT (list_id) DO UPDATE SET name = excluded.name;

-- name: GetList :one
SELECT l.id, l.owner_account_id, l.created_at, n.name,
  (SELECT count(*) FROM list_members m WHERE m.list_id = l.id) AS members_count
FROM lists l JOIN list_names n ON n.list_id = l.id
WHERE l.id = ?;

-- name: ListListsOfOwner :many
SELECT l.id, l.owner_account_id, l.created_at, n.name,
  (SELECT count(*) FROM list_members m WHERE m.list_id = l.id) AS members_count
FROM lists l JOIN list_names n ON n.list_id = l.id
WHERE l.owner_account_id = ?
ORDER BY l.id;

-- name: CountListsOfOwner :one
SELECT count(*) FROM lists WHERE owner_account_id = ?;

-- name: DeleteListMembersOfList :exec
DELETE FROM list_members WHERE list_id = ?;

-- name: DeleteListName :exec
DELETE FROM list_names WHERE list_id = ?;

-- name: DeleteList :exec
DELETE FROM lists WHERE id = ?;

-- name: InsertListMember :execrows
INSERT INTO list_members (list_id, member_account_id, owner_account_id, added_at) VALUES (?, ?, ?, ?)
ON CONFLICT (list_id, member_account_id) DO NOTHING;

-- name: DeleteListMember :exec
DELETE FROM list_members WHERE list_id = ? AND member_account_id = ?;

-- name: CountListMembers :one
SELECT count(*) FROM list_members WHERE list_id = ?;

-- ListListMembers returns the members of a list after the member ID after (an empty one starts
-- at the first), in the order of their IDs.
-- name: ListListMembers :many
SELECT member_account_id FROM list_members
WHERE list_id = sqlc.arg(list_id) AND member_account_id > CAST(sqlc.arg(after) AS TEXT)
ORDER BY member_account_id
LIMIT sqlc.arg(page_limit);

-- name: FeedFollowEdgeExists :one
SELECT EXISTS (SELECT 1 FROM feed_follow_edges WHERE follower_account_id = ? AND followee_account_id = ?);

-- name: ListListIDsWithMember :many
SELECT list_id FROM list_members WHERE owner_account_id = ? AND member_account_id = ? ORDER BY list_id;

-- DeleteListMembersOfFollow takes the followee of an ended follow out of every list of the
-- follower.
-- name: DeleteListMembersOfFollow :exec
DELETE FROM list_members WHERE owner_account_id = ? AND member_account_id = ?;

-- DeleteListMembersWithoutFollow takes out of the lists every member whose owner no longer
-- actively follows it, but the owner, after a rebuild of feed_follow_edges.
-- name: DeleteListMembersWithoutFollow :exec
DELETE FROM list_members WHERE member_account_id <> owner_account_id AND NOT EXISTS (
  SELECT 1 FROM feed_follow_edges f
  WHERE f.follower_account_id = list_members.owner_account_id AND f.followee_account_id = list_members.member_account_id);

-- name: ListAllListMembers :many
SELECT list_id, member_account_id, owner_account_id, added_at FROM list_members ORDER BY list_id, member_account_id;

-- ListListEntries is the timeline of a list: ListHomeEntries with the authors (posters and
-- boosters) limited to the members of the list, the viewer only when they are one, and the replies
-- limited as ListHomeEntries limits them.
-- name: ListListEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_entries e
WHERE e.author_account_id IN (
    SELECT m.member_account_id FROM list_members m
    JOIN feed_follow_edges f ON f.follower_account_id = m.owner_account_id AND f.followee_account_id = m.member_account_id
    WHERE m.list_id = sqlc.arg(list_id) AND m.owner_account_id = sqlc.arg(viewer)
    UNION ALL SELECT m.member_account_id FROM list_members m
    WHERE m.list_id = sqlc.arg(list_id) AND m.owner_account_id = sqlc.arg(viewer) AND m.member_account_id = sqlc.arg(viewer))
  AND (CAST(sqlc.arg(before) AS TEXT) = '' OR e.id < CAST(sqlc.arg(before) AS TEXT))
  AND e.id >= CAST(sqlc.arg(window_floor) AS TEXT)
  AND (e.kind = 'post' OR e.author_account_id = sqlc.arg(viewer) OR EXISTS (
    SELECT 1 FROM feed_follow_edges f
    WHERE f.follower_account_id = sqlc.arg(viewer) AND f.followee_account_id = e.author_account_id AND f.show_boosts = 1))
  AND (e.is_reply = 0 OR e.in_reply_to_account_id IN (sqlc.arg(viewer), e.author_account_id) OR EXISTS (
    SELECT 1 FROM feed_follow_edges f
    WHERE f.follower_account_id = sqlc.arg(viewer) AND f.followee_account_id = e.in_reply_to_account_id))
  AND (e.visibility <> 'direct' OR e.author_account_id = sqlc.arg(viewer) OR EXISTS (
    SELECT 1 FROM feed_direct_recipients d WHERE d.recipient_account_id = sqlc.arg(viewer) AND d.entry_id = e.id))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.arg(viewer)
      AND x.target_account_id IN (e.author_account_id, e.original_author_account_id)
      AND (x.expires_at IS NULL OR x.expires_at > CAST(sqlc.arg(now) AS INTEGER)))
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id IN (e.author_account_id, e.original_author_account_id) AND r.restriction = 'profile_view'
      AND (r.effective_until IS NULL OR r.effective_until > CAST(sqlc.arg(now) AS INTEGER)))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_restrictions dr
    WHERE dr.restriction = 'profile_view'
      AND (dr.effective_until IS NULL OR dr.effective_until > CAST(sqlc.arg(now) AS INTEGER))
      AND (dr.domain IN (e.author_domain, e.original_author_domain)
        OR substr(e.author_domain, -(length(dr.domain) + 1)) = '.' || dr.domain
        OR substr(e.original_author_domain, -(length(dr.domain) + 1)) = '.' || dr.domain))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.arg(viewer) AND e.kind = 'boost' AND e.author_account_id <> sqlc.arg(viewer)
      AND (dm.domain = e.original_author_domain OR substr(e.original_author_domain, -(length(dm.domain) + 1)) = '.' || dm.domain))
  AND (CAST(sqlc.arg(all_languages) AS INTEGER) = 1 OR e.language = 'und'
    OR EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(language_heads) AS TEXT)) h WHERE e.language || '-' GLOB h.value || '-*')
    OR (substr(e.language, 1, instr(e.language || '-', '-') - 1) IN (SELECT value FROM json_each(CAST(sqlc.arg(language_bases) AS TEXT)))
      AND substr(e.language, instr(e.language || '-', '-') + 1) || '-' NOT GLOB '[A-Z][a-z][a-z][a-z]-*'
      AND NOT EXISTS (SELECT 1 FROM json_each(CAST(sqlc.arg(other_language_regions) AS TEXT)) r WHERE e.language || '-' GLOB r.value || '-*')))
ORDER BY e.id DESC
LIMIT sqlc.arg(page_limit);

-- DeleteFeedFollowEdges and DeleteListMembersOfFollows are DeleteFeedFollowEdge and
-- DeleteListMembersOfFollow of many pairs, a JSON array of {"a": follower, "b": followee}.
-- name: DeleteFeedFollowEdges :exec
DELETE FROM feed_follow_edges WHERE (follower_account_id, followee_account_id) IN (
  SELECT value ->> '$.a', value ->> '$.b' FROM json_each(CAST(sqlc.arg(pairs) AS TEXT)));

-- name: DeleteListMembersOfFollows :exec
DELETE FROM list_members WHERE (owner_account_id, member_account_id) IN (
  SELECT value ->> '$.a', value ->> '$.b' FROM json_each(CAST(sqlc.arg(pairs) AS TEXT)));

-- The rows of an entry's direct recipients and tag entries, and the tag usage that they change,
-- written with one statement each; the lists are JSON arrays, and WHERE true keeps ON CONFLICT
-- from reading as a join constraint. Tag usage: AddManyTagUsage adds n posts to the usage of each
-- tag; DeleteManyDrainedTagUsage deletes the usage of each tag that n posts fewer would leave at
-- zero; AdjustManyTagUsage adds n (zero or negative) posts to each tag that has a row, and reads
-- its last_used_at again.

-- name: InsertFeedDirectRecipients :exec
INSERT INTO feed_direct_recipients (entry_id, recipient_account_id)
SELECT CAST(sqlc.arg(entry_id) AS TEXT), value FROM json_each(CAST(sqlc.arg(recipient_account_ids) AS TEXT)) WHERE true
ON CONFLICT DO NOTHING;

-- name: InsertFeedTagEntries :exec
INSERT INTO feed_tag_entries (tag_id, entry_id, author_account_id, visibility, is_local, revised_at)
SELECT value, CAST(sqlc.arg(entry_id) AS TEXT), CAST(sqlc.arg(author_account_id) AS TEXT), CAST(sqlc.arg(visibility) AS TEXT),
  CAST(sqlc.arg(is_local) AS INTEGER), CAST(sqlc.arg(revised_at) AS INTEGER)
FROM json_each(CAST(sqlc.arg(tag_ids) AS TEXT)) WHERE true
ON CONFLICT DO NOTHING;

-- name: AddManyTagUsage :exec
INSERT INTO tag_usage (tag_id, statuses_count, last_used_at)
SELECT value ->> '$.tag_id', value ->> '$.n',
  (SELECT max(f.revised_at) FROM feed_tag_entries f WHERE f.tag_id = value ->> '$.tag_id' AND f.visibility IN ('public', 'local', 'unlisted'))
FROM json_each(CAST(sqlc.arg(usage) AS TEXT)) WHERE true
ON CONFLICT (tag_id) DO UPDATE SET statuses_count = tag_usage.statuses_count + excluded.statuses_count, last_used_at = excluded.last_used_at;

-- name: DeleteManyDrainedTagUsage :exec
DELETE FROM tag_usage WHERE EXISTS (
  SELECT 1 FROM json_each(CAST(sqlc.arg(usage) AS TEXT))
  WHERE value ->> '$.tag_id' = tag_usage.tag_id AND tag_usage.statuses_count <= CAST(value ->> '$.n' AS INTEGER));

-- name: AdjustManyTagUsage :exec
UPDATE tag_usage SET
  statuses_count = statuses_count + (SELECT CAST(value ->> '$.n' AS INTEGER) FROM json_each(CAST(sqlc.arg(usage) AS TEXT)) WHERE value ->> '$.tag_id' = tag_usage.tag_id),
  last_used_at = (SELECT max(f.revised_at) FROM feed_tag_entries f WHERE f.tag_id = tag_usage.tag_id AND f.visibility IN ('public', 'local', 'unlisted'))
WHERE tag_id IN (SELECT value ->> '$.tag_id' FROM json_each(CAST(sqlc.arg(usage) AS TEXT)));

-- UpsertFeedFollowEdges is UpsertFeedFollowEdge of many edges, a JSON array; WHERE true keeps
-- ON CONFLICT from reading as a join constraint.
-- name: UpsertFeedFollowEdges :exec
INSERT INTO feed_follow_edges (follower_account_id, followee_account_id, show_boosts)
SELECT value ->> '$.follower_account_id', value ->> '$.followee_account_id', value ->> '$.show_boosts'
FROM json_each(CAST(sqlc.arg(edges) AS TEXT)) WHERE true
ON CONFLICT (follower_account_id, followee_account_id) DO UPDATE SET show_boosts = excluded.show_boosts;

-- The rows of the entries of many deleted statuses, each statement as the one of one entry above
-- does for every entry it names. The lists are JSON arrays.

-- name: DeleteFeedDirectRecipientsOf :exec
DELETE FROM feed_direct_recipients WHERE entry_id IN (SELECT value FROM json_each(CAST(sqlc.arg(entry_ids) AS TEXT)));

-- name: ListCountedFeedTagIDsOf :many
SELECT tag_id FROM feed_tag_entries WHERE entry_id IN (SELECT value FROM json_each(CAST(sqlc.arg(entry_ids) AS TEXT))) AND visibility IN ('public', 'local', 'unlisted') ORDER BY tag_id;

-- name: DeleteFeedTagEntriesOf :exec
DELETE FROM feed_tag_entries WHERE entry_id IN (SELECT value FROM json_each(CAST(sqlc.arg(entry_ids) AS TEXT)));

-- name: DeleteFeedEntriesOfStatuses :exec
DELETE FROM feed_entries WHERE status_id IN (SELECT value FROM json_each(CAST(sqlc.arg(status_ids) AS TEXT)));

-- The facts of many viewers, each as the query of one viewer above reads it, for deciding one new
-- entry for many streams at once.

-- name: ListFeedFollowedAmongOf :many
SELECT follower_account_id, followee_account_id FROM feed_follow_edges
WHERE follower_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(viewers) AS TEXT))) AND followee_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT)));

-- name: ListFeedExclusionsAmongOf :many
SELECT viewer_account_id, target_account_id, reason FROM feed_exclusions
WHERE viewer_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(viewers) AS TEXT))) AND (expires_at IS NULL OR expires_at > CAST(sqlc.arg(now) AS INTEGER))
  AND target_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(account_ids) AS TEXT)));

-- name: ListFeedDomainMutesAmongOf :many
SELECT viewer_account_id, domain FROM feed_domain_mutes
WHERE viewer_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(viewers) AS TEXT))) AND domain IN (SELECT value FROM json_each(CAST(sqlc.arg(domains) AS TEXT)));

-- name: ListFeedDirectEntriesAmongOf :many
SELECT recipient_account_id, entry_id FROM feed_direct_recipients
WHERE recipient_account_id IN (SELECT value FROM json_each(CAST(sqlc.arg(viewers) AS TEXT))) AND entry_id IN (SELECT value FROM json_each(CAST(sqlc.arg(entry_ids) AS TEXT)));

-- UpsertFeedExclusions is UpsertFeedExclusion of many exclusions, a JSON array.
-- name: UpsertFeedExclusions :exec
INSERT INTO feed_exclusions (viewer_account_id, target_account_id, reason, expires_at)
SELECT value ->> '$.viewer', value ->> '$.target', value ->> '$.reason', value ->> '$.expires_at'
FROM json_each(CAST(sqlc.arg(exclusions) AS TEXT)) WHERE true
ON CONFLICT (viewer_account_id, target_account_id, reason) DO UPDATE SET expires_at = excluded.expires_at;

-- The rows that a rebuild derived (InsertReplayed), many entries in one statement each,
-- JSON arrays; WHERE true keeps ON CONFLICT from reading as a join constraint.

-- name: InsertManyFeedEntries :exec
INSERT INTO feed_entries (
  id, kind, status_id, author_account_id, author_domain, original_author_account_id,
  original_author_domain, visibility, is_local, language, revision_seq, is_reply,
  in_reply_to_status_id, in_reply_to_account_id, has_media, has_link
)
SELECT value ->> '$.id', value ->> '$.kind', value ->> '$.status_id', value ->> '$.author_account_id', value ->> '$.author_domain',
  value ->> '$.original_author_account_id', value ->> '$.original_author_domain', value ->> '$.visibility',
  value ->> '$.is_local', value ->> '$.language', value ->> '$.revision_seq', value ->> '$.is_reply',
  value ->> '$.in_reply_to_status_id', value ->> '$.in_reply_to_account_id', value ->> '$.has_media', value ->> '$.has_link'
FROM json_each(CAST(sqlc.arg(entries) AS TEXT)) WHERE true
ON CONFLICT (id) DO NOTHING;

-- name: InsertManyFeedDirectRecipients :exec
INSERT INTO feed_direct_recipients (entry_id, recipient_account_id)
SELECT value ->> '$.entry_id', value ->> '$.recipient_account_id'
FROM json_each(CAST(sqlc.arg(recipients) AS TEXT)) WHERE true
ON CONFLICT (recipient_account_id, entry_id) DO NOTHING;

-- name: InsertManyFeedTagEntries :exec
INSERT INTO feed_tag_entries (tag_id, entry_id, author_account_id, visibility, is_local, revised_at)
SELECT value ->> '$.tag_id', value ->> '$.entry_id', value ->> '$.author_account_id', value ->> '$.visibility',
  value ->> '$.is_local', value ->> '$.revised_at'
FROM json_each(CAST(sqlc.arg(tags) AS TEXT)) WHERE true
ON CONFLICT (tag_id, entry_id) DO NOTHING;
