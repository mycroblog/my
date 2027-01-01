-- SPDX-License-Identifier: AGPL-3.0-only
-- timeline: feeds (data-model 4.6, 6). Every query reads only the feed_* tables.

-- Projector writes ------------------------------------------------------------------------------

-- name: InsertFeedEntry :execrows
INSERT INTO feed_entries (
  id, kind, status_id, author_account_id, author_domain, original_author_account_id,
  original_author_domain, visibility, is_local, language, revision_seq, is_reply,
  in_reply_to_status_id, in_reply_to_account_id, has_media, has_link
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
ON CONFLICT (id) DO NOTHING;

-- name: GetFeedEntry :one
SELECT id, kind, status_id, author_account_id, author_domain, original_author_account_id,
  original_author_domain, visibility, is_local, language, revision_seq, is_reply,
  in_reply_to_status_id, in_reply_to_account_id, has_media, has_link
FROM feed_entries WHERE id = $1;

-- UpdateFeedEntriesRevision moves the entries of a status (the post and its boosts) to a
-- newer revision, with its language and whether it has media and a link; an older or repeated
-- revision changes nothing.
-- name: UpdateFeedEntriesRevision :execrows
UPDATE feed_entries SET language = sqlc.arg(language), revision_seq = sqlc.arg(revision_seq),
  has_media = sqlc.arg(has_media), has_link = sqlc.arg(has_link)
WHERE status_id = sqlc.arg(status_id) AND revision_seq < sqlc.arg(revision_seq);

-- SetFeedReplyTargets gives the post entries of the replies status_ids their parent and its
-- author, as content links them.
-- name: SetFeedReplyTargets :exec
UPDATE feed_entries SET in_reply_to_status_id = sqlc.arg(parent_status_id)::uuid,
  in_reply_to_account_id = sqlc.arg(parent_account_id)::uuid
WHERE kind = 'post' AND status_id = ANY(sqlc.arg(status_ids)::uuid[]);

-- ClearFeedReplyTargetsTo takes the reply target off the entries that reply to the deleted parents
-- parent_status_ids.
-- name: ClearFeedReplyTargetsTo :exec
UPDATE feed_entries SET in_reply_to_status_id = NULL, in_reply_to_account_id = NULL
WHERE in_reply_to_status_id = ANY(sqlc.arg(parent_status_ids)::uuid[]);

-- name: DeleteFeedEntry :exec
DELETE FROM feed_entries WHERE id = $1;

-- name: DeleteFeedEntriesOfStatus :exec
DELETE FROM feed_entries WHERE status_id = $1;

-- name: DeleteFeedDirectRecipients :exec
DELETE FROM feed_direct_recipients WHERE entry_id = $1;

-- name: DeleteFeedTagEntries :exec
DELETE FROM feed_tag_entries WHERE entry_id = $1;

-- name: UpsertFeedFollowEdge :exec
INSERT INTO feed_follow_edges (follower_account_id, followee_account_id, show_boosts) VALUES ($1, $2, $3)
ON CONFLICT (follower_account_id, followee_account_id) DO UPDATE SET show_boosts = excluded.show_boosts;

-- name: DeleteFeedFollowEdge :exec
DELETE FROM feed_follow_edges WHERE follower_account_id = $1 AND followee_account_id = $2;

-- name: UpsertFeedExclusion :exec
INSERT INTO feed_exclusions (viewer_account_id, target_account_id, reason, expires_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (viewer_account_id, target_account_id, reason) DO UPDATE SET expires_at = excluded.expires_at;

-- name: DeleteFeedExclusion :exec
DELETE FROM feed_exclusions WHERE viewer_account_id = $1 AND target_account_id = $2 AND reason = $3;

-- name: InsertFeedDomainMute :exec
INSERT INTO feed_domain_mutes (viewer_account_id, domain) VALUES ($1, $2)
ON CONFLICT (viewer_account_id, domain) DO NOTHING;

-- name: DeleteFeedDomainMute :exec
DELETE FROM feed_domain_mutes WHERE viewer_account_id = $1 AND domain = $2;

-- name: UpsertFeedAuthorRestriction :exec
INSERT INTO feed_author_restrictions (account_id, restriction, effective_until) VALUES ($1, $2, $3)
ON CONFLICT (account_id, restriction) DO UPDATE SET effective_until = excluded.effective_until;

-- name: DeleteFeedAuthorRestriction :exec
DELETE FROM feed_author_restrictions WHERE account_id = $1 AND restriction = $2;

-- name: UpsertFeedDomainRestriction :exec
INSERT INTO feed_domain_restrictions (domain, restriction, effective_until) VALUES ($1, $2, $3)
ON CONFLICT (domain, restriction) DO UPDATE SET effective_until = excluded.effective_until;

-- name: DeleteFeedDomainRestriction :exec
DELETE FROM feed_domain_restrictions WHERE domain = $1 AND restriction = $2;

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
-- before = '' starts at the newest entry. A language filter applies when all_languages is 0:
-- entries in an undetermined language ('und') always pass. A restriction or mute applies while
-- its end is NULL or after now. A domain restriction also covers the subdomains of its domain.

-- ListHomeEntries is the home timeline (FR-201) of a viewer: the posts of the viewer and of the
-- accounts the viewer follows, their boosts unless the follow hides them, and the viewer's own
-- boosts, within the read window (id >= window_floor), both of whose bounds a generic plan, that of
-- the read of one entry, can scan an index between. A reply is listed only when its parent's
-- author is known and is the viewer, the reply's own author, or an account the viewer follows.
-- The accounts among follower_ids whose home timelines follow the followee.
-- name: ListFeedFollowersAmong :many
SELECT follower_account_id FROM feed_follow_edges
WHERE followee_account_id = sqlc.arg(followee) AND follower_account_id = ANY(sqlc.arg(follower_ids)::uuid[]);

-- name: ListHomeEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_entries e
WHERE e.author_account_id IN (
    SELECT f.followee_account_id FROM feed_follow_edges f WHERE f.follower_account_id = sqlc.arg(viewer)
    UNION ALL SELECT sqlc.arg(viewer)::uuid)
  AND e.id < COALESCE(sqlc.narg(before)::uuid, 'ffffffff-ffff-ffff-ffff-ffffffffffff')
  AND e.id >= COALESCE(sqlc.narg(window_floor)::uuid, '00000000-0000-0000-0000-000000000000')
  AND (e.kind = 'post' OR e.author_account_id = sqlc.arg(viewer) OR EXISTS (
    SELECT 1 FROM feed_follow_edges f
    WHERE f.follower_account_id = sqlc.arg(viewer) AND f.followee_account_id = e.author_account_id AND f.show_boosts))
  AND (NOT e.is_reply OR e.in_reply_to_account_id IN (sqlc.arg(viewer), e.author_account_id) OR EXISTS (
    SELECT 1 FROM feed_follow_edges f
    WHERE f.follower_account_id = sqlc.arg(viewer) AND f.followee_account_id = e.in_reply_to_account_id))
  AND (e.visibility <> 'direct' OR e.author_account_id = sqlc.arg(viewer) OR EXISTS (
    SELECT 1 FROM feed_direct_recipients d WHERE d.recipient_account_id = sqlc.arg(viewer) AND d.entry_id = e.id))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.arg(viewer)
      AND x.target_account_id IN (e.author_account_id, e.original_author_account_id)
      AND (x.expires_at IS NULL OR x.expires_at > sqlc.arg(now)::timestamptz))
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id IN (e.author_account_id, e.original_author_account_id) AND r.restriction = 'profile_view'
      AND (r.effective_until IS NULL OR r.effective_until > sqlc.arg(now)::timestamptz))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_restrictions dr
    WHERE dr.restriction = 'profile_view'
      AND (dr.effective_until IS NULL OR dr.effective_until > sqlc.arg(now)::timestamptz)
      AND (dr.domain IN (e.author_domain, e.original_author_domain)
        OR right(e.author_domain, length(dr.domain) + 1) = '.' || dr.domain
        OR right(e.original_author_domain, length(dr.domain) + 1) = '.' || dr.domain))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.arg(viewer) AND e.kind = 'boost' AND e.author_account_id <> sqlc.arg(viewer)
      AND (dm.domain = e.original_author_domain OR right(e.original_author_domain, length(dm.domain) + 1) = '.' || dm.domain))
  AND (sqlc.arg(all_languages)::boolean OR e.language = 'und'
    OR split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) = ANY(sqlc.arg(language_heads)::text[])
    OR (split_part(e.language, '-', 1) = ANY(sqlc.arg(language_bases)::text[])
      AND split_part(e.language, '-', 2) !~ '^[A-Z][a-z]{3}$'
      AND split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) <> ALL(sqlc.arg(other_language_regions)::text[])))
ORDER BY e.id DESC
LIMIT sqlc.arg(page_limit);

-- ListLocalEntries is the local timeline (FR-202): the public and local posts of local accounts
-- (public only when include_local is 0, for visitors that are not logged in), except those of
-- authors kept from discovery and those the viewer (NULL for none) blocks, is blocked by, or mutes,
-- from window_floor (NULL for no bound) up. A reply is listed only when it replies to its own author.
-- The terms of the partial index feed_entries_local are written as it writes them, so that the
-- planner uses it.
-- name: ListLocalEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_entries e
WHERE e.is_local AND e.kind = 'post' AND e.visibility IN ('public', 'local')
  AND (NOT e.is_reply OR e.in_reply_to_account_id = e.author_account_id)
  AND (sqlc.arg(include_local)::boolean OR e.visibility = 'public')
  AND (sqlc.narg(before)::uuid IS NULL OR e.id < sqlc.narg(before)::uuid)
  AND e.id >= COALESCE(sqlc.narg(window_floor)::uuid, '00000000-0000-0000-0000-000000000000')
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id = e.author_account_id
      AND r.restriction IN ('public_discovery', 'visibility_ceiling_private', 'profile_view')
      AND (r.effective_until IS NULL OR r.effective_until > sqlc.arg(now)::timestamptz))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.narg(viewer)::uuid AND x.target_account_id = e.author_account_id
      AND (x.expires_at IS NULL OR x.expires_at > sqlc.arg(now)::timestamptz))
  AND (sqlc.arg(all_languages)::boolean OR e.language = 'und'
    OR split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) = ANY(sqlc.arg(language_heads)::text[])
    OR (split_part(e.language, '-', 1) = ANY(sqlc.arg(language_bases)::text[])
      AND split_part(e.language, '-', 2) !~ '^[A-Z][a-z]{3}$'
      AND split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) <> ALL(sqlc.arg(other_language_regions)::text[])))
ORDER BY e.id DESC
LIMIT sqlc.arg(page_limit);

-- ListPublicEntries is the federated timeline (FR-202): the public posts of local and remote
-- accounts, except those of authors and domains kept from discovery and those the viewer (NULL for
-- none) blocks, is blocked by, or mutes,
-- from window_floor (NULL for no bound) up. A reply is listed only when it replies to its own author.
-- The terms of the partial index feed_entries_public are written as it writes them, so that the
-- planner uses it.
-- name: ListPublicEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_entries e
WHERE e.kind = 'post' AND e.visibility = 'public'
  AND (NOT e.is_reply OR e.in_reply_to_account_id = e.author_account_id)
  AND (sqlc.narg(before)::uuid IS NULL OR e.id < sqlc.narg(before)::uuid)
  AND e.id >= COALESCE(sqlc.narg(window_floor)::uuid, '00000000-0000-0000-0000-000000000000')
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id = e.author_account_id
      AND r.restriction IN ('public_discovery', 'visibility_ceiling_private', 'profile_view')
      AND (r.effective_until IS NULL OR r.effective_until > sqlc.arg(now)::timestamptz))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_restrictions dr
    WHERE dr.restriction IN ('public_discovery', 'profile_view')
      AND (dr.effective_until IS NULL OR dr.effective_until > sqlc.arg(now)::timestamptz)
      AND (dr.domain = e.author_domain OR right(e.author_domain, length(dr.domain) + 1) = '.' || dr.domain))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.narg(viewer)::uuid AND x.target_account_id = e.author_account_id
      AND (x.expires_at IS NULL OR x.expires_at > sqlc.arg(now)::timestamptz))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.narg(viewer)::uuid
      AND (dm.domain = e.author_domain OR right(e.author_domain, length(dm.domain) + 1) = '.' || dm.domain))
  AND (sqlc.arg(all_languages)::boolean OR e.language = 'und'
    OR split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) = ANY(sqlc.arg(language_heads)::text[])
    OR (split_part(e.language, '-', 1) = ANY(sqlc.arg(language_bases)::text[])
      AND split_part(e.language, '-', 2) !~ '^[A-Z][a-z]{3}$'
      AND split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) <> ALL(sqlc.arg(other_language_regions)::text[])))
ORDER BY e.id DESC
LIMIT sqlc.arg(page_limit);

-- ListTagEntries is the timeline of a hashtag (FR-203): the public and local posts with the tag
-- (public only when include_local is false), with the exclusions of ListLocalEntries and of the
-- author's domain. local_only keeps the posts of local authors, and exclude_replies leaves out
-- the posts that reply to a status (the Atom feed of a hashtag, FR-213).
-- name: ListTagEntries :many
SELECT e.id, e.kind, e.status_id, e.author_account_id, e.author_domain, e.original_author_account_id,
  e.original_author_domain, e.visibility, e.is_local, e.language, e.revision_seq, e.is_reply,
  e.in_reply_to_status_id, e.in_reply_to_account_id, e.has_media, e.has_link
FROM feed_tag_entries t
JOIN feed_entries e ON e.id = t.entry_id
WHERE t.tag_id = sqlc.arg(tag_id) AND t.visibility IN ('public', 'local')
  AND (sqlc.arg(include_local)::boolean OR t.visibility = 'public')
  AND (NOT sqlc.arg(local_only)::boolean OR t.is_local)
  AND (NOT sqlc.arg(exclude_replies)::boolean OR NOT e.is_reply)
  AND (sqlc.narg(before)::uuid IS NULL OR t.entry_id < sqlc.narg(before)::uuid)
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id = t.author_account_id
      AND r.restriction IN ('public_discovery', 'visibility_ceiling_private', 'profile_view')
      AND (r.effective_until IS NULL OR r.effective_until > sqlc.arg(now)::timestamptz))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_restrictions dr
    WHERE dr.restriction IN ('public_discovery', 'profile_view')
      AND (dr.effective_until IS NULL OR dr.effective_until > sqlc.arg(now)::timestamptz)
      AND (dr.domain = e.author_domain OR right(e.author_domain, length(dr.domain) + 1) = '.' || dr.domain))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.narg(viewer)::uuid AND x.target_account_id = t.author_account_id
      AND (x.expires_at IS NULL OR x.expires_at > sqlc.arg(now)::timestamptz))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.narg(viewer)::uuid
      AND (dm.domain = e.author_domain OR right(e.author_domain, length(dm.domain) + 1) = '.' || dm.domain))
  AND (sqlc.arg(all_languages)::boolean OR e.language = 'und'
    OR split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) = ANY(sqlc.arg(language_heads)::text[])
    OR (split_part(e.language, '-', 1) = ANY(sqlc.arg(language_bases)::text[])
      AND split_part(e.language, '-', 2) !~ '^[A-Z][a-z]{3}$'
      AND split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) <> ALL(sqlc.arg(other_language_regions)::text[])))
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
  AND (sqlc.narg(before)::uuid IS NULL OR e.id < sqlc.narg(before)::uuid)
  AND ((e.visibility = 'public' AND sqlc.arg(include_public)::boolean)
    OR (e.visibility = 'local' AND sqlc.arg(include_local)::boolean)
    OR (e.visibility = 'unlisted' AND sqlc.arg(include_unlisted)::boolean)
    OR (e.visibility = 'private' AND sqlc.arg(include_private)::boolean)
    OR (sqlc.arg(include_direct)::boolean
    AND e.visibility = 'direct' AND (e.author_account_id = sqlc.narg(viewer)::uuid OR EXISTS (
      SELECT 1 FROM feed_direct_recipients d WHERE d.recipient_account_id = sqlc.narg(viewer)::uuid AND d.entry_id = e.id))))
  AND (e.original_author_account_id = e.author_account_id OR (
    NOT EXISTS (
      SELECT 1 FROM feed_exclusions x
      WHERE x.viewer_account_id = sqlc.narg(viewer)::uuid AND x.target_account_id = e.original_author_account_id
        AND (x.expires_at IS NULL OR x.expires_at > sqlc.arg(now)::timestamptz))
    AND NOT EXISTS (
      SELECT 1 FROM feed_author_restrictions r
      WHERE r.account_id = e.original_author_account_id AND r.restriction = 'profile_view'
        AND (r.effective_until IS NULL OR r.effective_until > sqlc.arg(now)::timestamptz))
    AND NOT EXISTS (
      SELECT 1 FROM feed_domain_restrictions dr
      WHERE dr.restriction = 'profile_view'
        AND (dr.effective_until IS NULL OR dr.effective_until > sqlc.arg(now)::timestamptz)
        AND (dr.domain = e.original_author_domain
          OR right(e.original_author_domain, length(dr.domain) + 1) = '.' || dr.domain))))
  AND (e.original_author_account_id = e.author_account_id OR NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.narg(viewer)::uuid
      AND (dm.domain = e.original_author_domain OR right(e.original_author_domain, length(dm.domain) + 1) = '.' || dm.domain)))
  AND (sqlc.arg(all_languages)::boolean OR e.language = 'und'
    OR split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) = ANY(sqlc.arg(language_heads)::text[])
    OR (split_part(e.language, '-', 1) = ANY(sqlc.arg(language_bases)::text[])
      AND split_part(e.language, '-', 2) !~ '^[A-Z][a-z]{3}$'
      AND split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) <> ALL(sqlc.arg(other_language_regions)::text[])))
  AND (NOT sqlc.arg(exclude_replies)::boolean OR NOT e.is_reply)
  AND (NOT sqlc.arg(exclude_boosts)::boolean OR e.kind = 'post')
  AND (NOT sqlc.arg(only_media)::boolean OR e.has_media)
  AND (NOT sqlc.arg(only_links)::boolean OR e.has_link)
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
  AND (sqlc.narg(before)::uuid IS NULL OR t.entry_id < sqlc.narg(before)::uuid)
  AND ((t.visibility = 'public' AND sqlc.arg(include_public)::boolean)
    OR (t.visibility = 'local' AND sqlc.arg(include_local)::boolean)
    OR (t.visibility = 'unlisted' AND sqlc.arg(include_unlisted)::boolean)
    OR (t.visibility = 'private' AND sqlc.arg(include_private)::boolean)
    OR (sqlc.arg(include_direct)::boolean
    AND t.visibility = 'direct' AND (t.author_account_id = sqlc.narg(viewer)::uuid OR EXISTS (
      SELECT 1 FROM feed_direct_recipients d WHERE d.recipient_account_id = sqlc.narg(viewer)::uuid AND d.entry_id = t.entry_id))))
  AND (sqlc.arg(all_languages)::boolean OR e.language = 'und'
    OR split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) = ANY(sqlc.arg(language_heads)::text[])
    OR (split_part(e.language, '-', 1) = ANY(sqlc.arg(language_bases)::text[])
      AND split_part(e.language, '-', 2) !~ '^[A-Z][a-z]{3}$'
      AND split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) <> ALL(sqlc.arg(other_language_regions)::text[])))
  AND (NOT sqlc.arg(exclude_replies)::boolean OR NOT e.is_reply)
  AND (NOT sqlc.arg(only_media)::boolean OR e.has_media)
  AND (NOT sqlc.arg(only_links)::boolean OR e.has_link)
ORDER BY t.entry_id DESC
LIMIT sqlc.arg(page_limit);

-- Relation facts of a page, for re-applying CanView ---------------------------------------------

-- name: ListFeedFollowedAmong :many
SELECT followee_account_id FROM feed_follow_edges
WHERE follower_account_id = sqlc.arg(viewer) AND followee_account_id = ANY(sqlc.arg(account_ids)::uuid[]);

-- name: ListFeedExclusionsAmong :many
SELECT target_account_id, reason FROM feed_exclusions
WHERE viewer_account_id = sqlc.arg(viewer) AND (expires_at IS NULL OR expires_at > sqlc.arg(now)::timestamptz)
  AND target_account_id = ANY(sqlc.arg(account_ids)::uuid[]);

-- name: ListFeedDomainMutesAmong :many
SELECT domain FROM feed_domain_mutes
WHERE viewer_account_id = sqlc.arg(viewer) AND domain = ANY(sqlc.arg(domains)::text[]);

-- name: ListFeedAuthorRestrictionsAmong :many
SELECT account_id, restriction FROM feed_author_restrictions
WHERE (effective_until IS NULL OR effective_until > sqlc.arg(now)::timestamptz)
  AND account_id = ANY(sqlc.arg(account_ids)::uuid[]);

-- name: ListFeedDomainRestrictionsAmong :many
SELECT domain, restriction FROM feed_domain_restrictions
WHERE (effective_until IS NULL OR effective_until > sqlc.arg(now)::timestamptz)
  AND domain = ANY(sqlc.arg(domains)::text[]);

-- name: ListFeedDirectEntriesAmong :many
SELECT entry_id FROM feed_direct_recipients
WHERE recipient_account_id = sqlc.arg(viewer) AND entry_id = ANY(sqlc.arg(entry_ids)::uuid[]);

-- tag_usage (ADR-0092 section 1): the posts of visibility public, local, and unlisted count; the
-- statements run after feed_tag_entries has changed, and last_used_at is read back from it.

-- ListCountedFeedTagIDs returns the tags of an entry that tag_usage counts.
-- name: ListCountedFeedTagIDs :many
SELECT tag_id FROM feed_tag_entries WHERE entry_id = $1 AND visibility IN ('public', 'local', 'unlisted') ORDER BY tag_id;

-- ListTagUsageOf returns the usage of the tags among ids that have a row.
-- name: ListTagUsageOf :many
SELECT tag_id, statuses_count, last_used_at FROM tag_usage WHERE tag_id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY tag_id;

-- Lists (data-model 4.6, ADR-0013) -----------------------------------------------------------------

-- name: InsertList :exec
INSERT INTO lists (id, owner_account_id, created_at) VALUES ($1, $2, $3);

-- name: UpsertListName :exec
INSERT INTO list_names (list_id, name) VALUES ($1, $2)
ON CONFLICT (list_id) DO UPDATE SET name = excluded.name;

-- name: GetList :one
SELECT l.id, l.owner_account_id, l.created_at, n.name,
  (SELECT count(*) FROM list_members m WHERE m.list_id = l.id) AS members_count
FROM lists l JOIN list_names n ON n.list_id = l.id
WHERE l.id = $1;

-- name: ListListsOfOwner :many
SELECT l.id, l.owner_account_id, l.created_at, n.name,
  (SELECT count(*) FROM list_members m WHERE m.list_id = l.id) AS members_count
FROM lists l JOIN list_names n ON n.list_id = l.id
WHERE l.owner_account_id = $1
ORDER BY l.id;

-- name: CountListsOfOwner :one
SELECT count(*) FROM lists WHERE owner_account_id = $1;

-- name: DeleteListMembersOfList :exec
DELETE FROM list_members WHERE list_id = $1;

-- name: DeleteListName :exec
DELETE FROM list_names WHERE list_id = $1;

-- name: DeleteList :exec
DELETE FROM lists WHERE id = $1;

-- name: InsertListMember :execrows
INSERT INTO list_members (list_id, member_account_id, owner_account_id, added_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (list_id, member_account_id) DO NOTHING;

-- name: DeleteListMember :exec
DELETE FROM list_members WHERE list_id = $1 AND member_account_id = $2;

-- name: CountListMembers :one
SELECT count(*) FROM list_members WHERE list_id = $1;

-- ListListMembers returns the members of a list after the member ID after (NULL starts at the
-- first), in the order of their IDs.
-- name: ListListMembers :many
SELECT member_account_id FROM list_members
WHERE list_id = sqlc.arg(list_id) AND (sqlc.narg(after)::uuid IS NULL OR member_account_id > sqlc.narg(after)::uuid)
ORDER BY member_account_id
LIMIT sqlc.arg(page_limit);

-- name: FeedFollowEdgeExists :one
SELECT EXISTS (SELECT 1 FROM feed_follow_edges WHERE follower_account_id = $1 AND followee_account_id = $2);

-- name: ListListIDsWithMember :many
SELECT list_id FROM list_members WHERE owner_account_id = $1 AND member_account_id = $2 ORDER BY list_id;

-- DeleteListMembersOfFollow takes the followee of an ended follow out of every list of the
-- follower.
-- name: DeleteListMembersOfFollow :exec
DELETE FROM list_members WHERE owner_account_id = $1 AND member_account_id = $2;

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
  AND (sqlc.narg(before)::uuid IS NULL OR e.id < sqlc.narg(before)::uuid)
  AND e.id >= COALESCE(sqlc.narg(window_floor)::uuid, '00000000-0000-0000-0000-000000000000')
  AND (e.kind = 'post' OR e.author_account_id = sqlc.arg(viewer) OR EXISTS (
    SELECT 1 FROM feed_follow_edges f
    WHERE f.follower_account_id = sqlc.arg(viewer) AND f.followee_account_id = e.author_account_id AND f.show_boosts))
  AND (NOT e.is_reply OR e.in_reply_to_account_id IN (sqlc.arg(viewer), e.author_account_id) OR EXISTS (
    SELECT 1 FROM feed_follow_edges f
    WHERE f.follower_account_id = sqlc.arg(viewer) AND f.followee_account_id = e.in_reply_to_account_id))
  AND (e.visibility <> 'direct' OR e.author_account_id = sqlc.arg(viewer) OR EXISTS (
    SELECT 1 FROM feed_direct_recipients d WHERE d.recipient_account_id = sqlc.arg(viewer) AND d.entry_id = e.id))
  AND NOT EXISTS (
    SELECT 1 FROM feed_exclusions x
    WHERE x.viewer_account_id = sqlc.arg(viewer)
      AND x.target_account_id IN (e.author_account_id, e.original_author_account_id)
      AND (x.expires_at IS NULL OR x.expires_at > sqlc.arg(now)::timestamptz))
  AND NOT EXISTS (
    SELECT 1 FROM feed_author_restrictions r
    WHERE r.account_id IN (e.author_account_id, e.original_author_account_id) AND r.restriction = 'profile_view'
      AND (r.effective_until IS NULL OR r.effective_until > sqlc.arg(now)::timestamptz))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_restrictions dr
    WHERE dr.restriction = 'profile_view'
      AND (dr.effective_until IS NULL OR dr.effective_until > sqlc.arg(now)::timestamptz)
      AND (dr.domain IN (e.author_domain, e.original_author_domain)
        OR right(e.author_domain, length(dr.domain) + 1) = '.' || dr.domain
        OR right(e.original_author_domain, length(dr.domain) + 1) = '.' || dr.domain))
  AND NOT EXISTS (
    SELECT 1 FROM feed_domain_mutes dm
    WHERE dm.viewer_account_id = sqlc.arg(viewer) AND e.kind = 'boost' AND e.author_account_id <> sqlc.arg(viewer)
      AND (dm.domain = e.original_author_domain OR right(e.original_author_domain, length(dm.domain) + 1) = '.' || dm.domain))
  AND (sqlc.arg(all_languages)::boolean OR e.language = 'und'
    OR split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) = ANY(sqlc.arg(language_heads)::text[])
    OR (split_part(e.language, '-', 1) = ANY(sqlc.arg(language_bases)::text[])
      AND split_part(e.language, '-', 2) !~ '^[A-Z][a-z]{3}$'
      AND split_part(e.language, '-', 1) || '-' || split_part(e.language, '-', 2) <> ALL(sqlc.arg(other_language_regions)::text[])))
ORDER BY e.id DESC
LIMIT sqlc.arg(page_limit);

-- DeleteFeedFollowEdges and DeleteListMembersOfFollows are DeleteFeedFollowEdge and
-- DeleteListMembersOfFollow of many pairs (the unnests of a select list advance together).
-- name: DeleteFeedFollowEdges :exec
DELETE FROM feed_follow_edges WHERE (follower_account_id, followee_account_id) IN (
  SELECT unnest(sqlc.arg(follower_ids)::uuid[]), unnest(sqlc.arg(followee_ids)::uuid[]));

-- name: DeleteListMembersOfFollows :exec
DELETE FROM list_members WHERE (owner_account_id, member_account_id) IN (
  SELECT unnest(sqlc.arg(follower_ids)::uuid[]), unnest(sqlc.arg(followee_ids)::uuid[]));

-- The rows of an entry's direct recipients and tag entries, and the tag usage that they change,
-- written with one statement each (the unnests of a select list advance together). Tag usage:
-- AddManyTagUsage adds n posts to the usage of each tag; DeleteManyDrainedTagUsage deletes the
-- usage of each tag that n posts fewer would leave at zero; AdjustManyTagUsage adds delta (which
-- may be zero or negative) posts to each tag that has a row, and reads its last_used_at again.

-- name: InsertFeedDirectRecipients :exec
INSERT INTO feed_direct_recipients (entry_id, recipient_account_id)
SELECT sqlc.arg(entry_id)::uuid, unnest(sqlc.arg(recipient_account_ids)::uuid[])
ON CONFLICT DO NOTHING;

-- name: InsertFeedTagEntries :exec
INSERT INTO feed_tag_entries (tag_id, entry_id, author_account_id, visibility, is_local, revised_at)
SELECT unnest(sqlc.arg(tag_ids)::uuid[]), sqlc.arg(entry_id)::uuid, sqlc.arg(author_account_id)::uuid, sqlc.arg(visibility)::text,
  sqlc.arg(is_local)::boolean, sqlc.arg(revised_at)::timestamptz
ON CONFLICT DO NOTHING;

-- name: AddManyTagUsage :exec
INSERT INTO tag_usage (tag_id, statuses_count, last_used_at)
SELECT d.tag_id, d.n, (SELECT max(f.revised_at) FROM feed_tag_entries f WHERE f.tag_id = d.tag_id AND f.visibility IN ('public', 'local', 'unlisted'))
FROM (SELECT unnest(sqlc.arg(tag_ids)::uuid[]) AS tag_id, unnest(sqlc.arg(ns)::bigint[]) AS n) d
ON CONFLICT (tag_id) DO UPDATE SET statuses_count = tag_usage.statuses_count + excluded.statuses_count, last_used_at = excluded.last_used_at;

-- name: DeleteManyDrainedTagUsage :exec
DELETE FROM tag_usage t
USING (SELECT unnest(sqlc.arg(tag_ids)::uuid[]) AS tag_id, unnest(sqlc.arg(ns)::bigint[]) AS n) d
WHERE t.tag_id = d.tag_id AND t.statuses_count <= d.n;

-- name: AdjustManyTagUsage :exec
UPDATE tag_usage t SET statuses_count = t.statuses_count + d.delta,
  last_used_at = (SELECT max(f.revised_at) FROM feed_tag_entries f WHERE f.tag_id = t.tag_id AND f.visibility IN ('public', 'local', 'unlisted'))
FROM (SELECT unnest(sqlc.arg(tag_ids)::uuid[]) AS tag_id, unnest(sqlc.arg(deltas)::bigint[]) AS delta) d
WHERE t.tag_id = d.tag_id;

-- UpsertFeedFollowEdges is UpsertFeedFollowEdge of many edges (the unnests of a select list
-- advance together).
-- name: UpsertFeedFollowEdges :exec
INSERT INTO feed_follow_edges (follower_account_id, followee_account_id, show_boosts)
SELECT unnest(sqlc.arg(follower_ids)::uuid[]), unnest(sqlc.arg(followee_ids)::uuid[]), unnest(sqlc.arg(show_boosts)::boolean[])
ON CONFLICT (follower_account_id, followee_account_id) DO UPDATE SET show_boosts = excluded.show_boosts;

-- The rows of the entries of many deleted statuses, each statement as the one of one entry above
-- does for every entry it names.

-- name: DeleteFeedDirectRecipientsOf :exec
DELETE FROM feed_direct_recipients WHERE entry_id = ANY(sqlc.arg(entry_ids)::uuid[]);

-- name: ListCountedFeedTagIDsOf :many
SELECT tag_id FROM feed_tag_entries WHERE entry_id = ANY(sqlc.arg(entry_ids)::uuid[]) AND visibility IN ('public', 'local', 'unlisted') ORDER BY tag_id;

-- name: DeleteFeedTagEntriesOf :exec
DELETE FROM feed_tag_entries WHERE entry_id = ANY(sqlc.arg(entry_ids)::uuid[]);

-- name: DeleteFeedEntriesOfStatuses :exec
DELETE FROM feed_entries WHERE status_id = ANY(sqlc.arg(status_ids)::uuid[]);

-- The facts of many viewers, each as the query of one viewer above reads it, for deciding one new
-- entry for many streams at once.

-- name: ListFeedFollowedAmongOf :many
SELECT follower_account_id, followee_account_id FROM feed_follow_edges
WHERE follower_account_id = ANY(sqlc.arg(viewers)::uuid[]) AND followee_account_id = ANY(sqlc.arg(account_ids)::uuid[]);

-- name: ListFeedExclusionsAmongOf :many
SELECT viewer_account_id, target_account_id, reason FROM feed_exclusions
WHERE viewer_account_id = ANY(sqlc.arg(viewers)::uuid[]) AND (expires_at IS NULL OR expires_at > sqlc.arg(now)::timestamptz)
  AND target_account_id = ANY(sqlc.arg(account_ids)::uuid[]);

-- name: ListFeedDomainMutesAmongOf :many
SELECT viewer_account_id, domain FROM feed_domain_mutes
WHERE viewer_account_id = ANY(sqlc.arg(viewers)::uuid[]) AND domain = ANY(sqlc.arg(domains)::text[]);

-- name: ListFeedDirectEntriesAmongOf :many
SELECT recipient_account_id, entry_id FROM feed_direct_recipients
WHERE recipient_account_id = ANY(sqlc.arg(viewers)::uuid[]) AND entry_id = ANY(sqlc.arg(entry_ids)::uuid[]);

-- UpsertFeedExclusions is UpsertFeedExclusion of many exclusions (the unnests of a select list
-- advance together; an empty expiry is none).
-- name: UpsertFeedExclusions :exec
INSERT INTO feed_exclusions (viewer_account_id, target_account_id, reason, expires_at)
SELECT unnest(sqlc.arg(viewer_account_ids)::uuid[]), unnest(sqlc.arg(target_account_ids)::uuid[]), unnest(sqlc.arg(reasons)::text[]),
  NULLIF(unnest(sqlc.arg(expires_ats)::text[]), '')::timestamptz
ON CONFLICT (viewer_account_id, target_account_id, reason) DO UPDATE SET expires_at = excluded.expires_at;

-- The rows that a rebuild derived (InsertReplayed, ADR-0172 §4), many entries in one statement each
-- (the unnests of a select list advance together).

-- name: InsertManyFeedEntries :exec
INSERT INTO feed_entries (
  id, kind, status_id, author_account_id, author_domain, original_author_account_id,
  original_author_domain, visibility, is_local, language, revision_seq, is_reply,
  in_reply_to_status_id, in_reply_to_account_id, has_media, has_link
)
SELECT unnest(sqlc.arg(ids)::uuid[]), unnest(sqlc.arg(kinds)::text[]), unnest(sqlc.arg(status_ids)::uuid[]),
  unnest(sqlc.arg(author_account_ids)::uuid[]), unnest(sqlc.arg(author_domains)::text[]),
  unnest(sqlc.arg(original_author_account_ids)::uuid[]), unnest(sqlc.arg(original_author_domains)::text[]),
  unnest(sqlc.arg(visibilities)::text[]), unnest(sqlc.arg(is_locals)::boolean[]), unnest(sqlc.arg(languages)::text[]),
  unnest(sqlc.arg(revision_seqs)::integer[]), unnest(sqlc.arg(is_replies)::boolean[]),
  NULLIF(unnest(sqlc.arg(in_reply_to_status_ids)::text[]), '')::uuid, NULLIF(unnest(sqlc.arg(in_reply_to_account_ids)::text[]), '')::uuid,
  unnest(sqlc.arg(has_medias)::boolean[]), unnest(sqlc.arg(has_links)::boolean[])
ON CONFLICT (id) DO NOTHING;

-- name: InsertManyFeedDirectRecipients :exec
INSERT INTO feed_direct_recipients (entry_id, recipient_account_id)
SELECT unnest(sqlc.arg(entry_ids)::uuid[]), unnest(sqlc.arg(recipient_account_ids)::uuid[])
ON CONFLICT DO NOTHING;

-- name: InsertManyFeedTagEntries :exec
INSERT INTO feed_tag_entries (tag_id, entry_id, author_account_id, visibility, is_local, revised_at)
SELECT unnest(sqlc.arg(tag_ids)::uuid[]), unnest(sqlc.arg(entry_ids)::uuid[]), unnest(sqlc.arg(author_account_ids)::uuid[]),
  unnest(sqlc.arg(visibilities)::text[]), unnest(sqlc.arg(is_locals)::boolean[]), unnest(sqlc.arg(revised_ats)::timestamptz[])
ON CONFLICT DO NOTHING;
