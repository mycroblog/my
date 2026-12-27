// SPDX-License-Identifier: AGPL-3.0-only

package timeline

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/mycroblog/my/internal/adapter/db/sqlite"
	"github.com/mycroblog/my/internal/adapter/db/sqlite/timelinegen"
	appcontent "github.com/mycroblog/my/internal/app/content"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/timeline"
	"github.com/mycroblog/my/internal/i18n"
)

// Repository implements timeline.Repository on SQLite.
type Repository struct {
	db *moduleDB
}

var _ apptimeline.Repository = (*Repository)(nil)

// NewRepository returns the timeline module's repository on d.
func NewRepository(d *sqlite.DB) *Repository {
	return &Repository{db: &moduleDB{d}}
}

// InsertEntry implements timeline.Repository.
func (r *Repository) InsertEntry(ctx context.Context, tx uow.Tx, e apptimeline.Entry) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	n, err := q.InsertFeedEntry(ctx, timelinegen.InsertFeedEntryParams{
		ID: e.ID, Kind: string(e.Kind), StatusID: e.StatusID,
		AuthorAccountID: e.AuthorAccountID, AuthorDomain: e.AuthorDomain,
		OriginalAuthorAccountID: e.OriginalAuthorAccountID, OriginalAuthorDomain: e.OriginalAuthorDomain,
		Visibility: string(e.Visibility), IsLocal: sqlite.BoolToInt(e.IsLocal), Language: e.Language, RevisionSeq: int64(e.RevisionSeq),
		IsReply:           sqlite.BoolToInt(e.IsReply),
		InReplyToStatusID: sqlite.ToNullString(e.InReplyToStatusID), InReplyToAccountID: sqlite.ToNullString(e.InReplyToAccountID),
		HasMedia: sqlite.BoolToInt(e.HasMedia), HasLink: sqlite.BoolToInt(e.HasLink),
	})
	if err != nil {
		return false, sqlite.Wrap(err, "insert feed entry")
	}
	return n == 1, nil
}

// Entry implements timeline.Repository.
func (r *Repository) Entry(ctx context.Context, tx uow.Tx, id string) (apptimeline.Entry, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return apptimeline.Entry{}, err
	}
	row, err := q.GetFeedEntry(ctx, id)
	if err != nil {
		return apptimeline.Entry{}, sqlite.NotFound(err, apptimeline.ErrNotFound, "feed entry "+id)
	}
	return entryFrom(row), nil
}

// UpdateRevision implements timeline.Repository.
func (r *Repository) UpdateRevision(ctx context.Context, tx uow.Tx, statusID string, rev apptimeline.EntryRevision) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	_, err = q.UpdateFeedEntriesRevision(ctx, timelinegen.UpdateFeedEntriesRevisionParams{
		Language: rev.Language, RevisionSeq: int64(rev.Seq),
		HasMedia: sqlite.BoolToInt(rev.HasMedia), HasLink: sqlite.BoolToInt(rev.HasLink), StatusID: statusID,
	})
	return sqlite.Wrap(err, "update the revision of feed entries")
}

// DeleteEntry implements timeline.Repository.
func (r *Repository) DeleteEntry(ctx context.Context, tx uow.Tx, id string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	if err := deleteEntryChildren(ctx, q, id); err != nil {
		return err
	}
	return sqlite.Wrap(q.DeleteFeedEntry(ctx, id), "delete feed entry")
}

// DeleteStatusEntries implements timeline.Repository. Only the post entry (ID = status ID) has
// direct recipients and tags.
func (r *Repository) DeleteStatusEntries(ctx context.Context, tx uow.Tx, statusID string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	if err := deleteEntryChildren(ctx, q, statusID); err != nil {
		return err
	}
	return sqlite.Wrap(q.DeleteFeedEntriesOfStatus(ctx, statusID), "delete feed entries of a status")
}

// DeleteStatusEntriesOf implements timeline.Repository.
func (r *Repository) DeleteStatusEntriesOf(ctx context.Context, tx uow.Tx, statusIDs []string) error {
	if len(statusIDs) == 0 {
		return nil
	}
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	list, err := sqlite.JSONList(statusIDs)
	if err != nil {
		return err
	}
	if err := q.DeleteFeedDirectRecipientsOf(ctx, list); err != nil {
		return sqlite.Wrap(err, "delete feed direct recipients")
	}
	used, err := q.ListCountedFeedTagIDsOf(ctx, list)
	if err != nil {
		return sqlite.Wrap(err, "list the counted tags of feed entries")
	}
	if err := q.DeleteFeedTagEntriesOf(ctx, list); err != nil {
		return sqlite.Wrap(err, "delete feed tag entries")
	}
	deltas := make(map[string]int64, len(used))
	for _, id := range used {
		deltas[id]--
	}
	if err := applyTagUsage(ctx, q, deltas); err != nil {
		return err
	}
	return sqlite.Wrap(q.DeleteFeedEntriesOfStatuses(ctx, list), "delete feed entries of statuses")
}

// SetReplyTargets implements timeline.Repository.
func (r *Repository) SetReplyTargets(ctx context.Context, tx uow.Tx, parentStatusID, parentAccountID string, replyStatusIDs []string) error {
	if len(replyStatusIDs) == 0 {
		return nil
	}
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	list, err := sqlite.JSONList(replyStatusIDs)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.SetFeedReplyTargets(ctx, timelinegen.SetFeedReplyTargetsParams{
		ParentStatusID: parentStatusID, ParentAccountID: parentAccountID, StatusIds: list,
	}), "set the reply targets of feed entries")
}

// ClearReplyTargetsTo implements timeline.Repository.
func (r *Repository) ClearReplyTargetsTo(ctx context.Context, tx uow.Tx, parentStatusIDs []string) error {
	if len(parentStatusIDs) == 0 {
		return nil
	}
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	list, err := sqlite.JSONList(parentStatusIDs)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.ClearFeedReplyTargetsTo(ctx, list), "clear the reply targets of feed entries")
}

func deleteEntryChildren(ctx context.Context, q *timelinegen.Queries, entryID string) error {
	if err := q.DeleteFeedDirectRecipients(ctx, entryID); err != nil {
		return sqlite.Wrap(err, "delete feed direct recipients")
	}
	used, err := q.ListCountedFeedTagIDs(ctx, entryID)
	if err != nil {
		return sqlite.Wrap(err, "list the counted tags of a feed entry")
	}
	if err := q.DeleteFeedTagEntries(ctx, entryID); err != nil {
		return sqlite.Wrap(err, "delete feed tag entries")
	}
	deltas := make(map[string]int64, len(used))
	for _, id := range used {
		deltas[id]--
	}
	return applyTagUsage(ctx, q, deltas)
}

// applyTagUsage adds deltas[tag] posts to the usage of each tag, in tag order, after
// feed_tag_entries has changed, and reads its last_used_at again (tag_usage, ADR-0092 §1). A
// tag's usage that drops to zero is deleted.
func applyTagUsage(ctx context.Context, q *timelinegen.Queries, deltas map[string]int64) error {
	type usage struct {
		TagID string `json:"tag_id"`
		N     int64  `json:"n"`
	}
	var add, drain, adjust []usage
	for _, id := range slices.Sorted(maps.Keys(deltas)) {
		switch d := deltas[id]; {
		case d > 0:
			add = append(add, usage{TagID: id, N: d})
		default:
			if d < 0 {
				drain = append(drain, usage{TagID: id, N: -d})
			}
			adjust = append(adjust, usage{TagID: id, N: d})
		}
	}
	for _, step := range []struct {
		rows []usage
		run  func(context.Context, string) error
		what string
	}{{add, q.AddManyTagUsage, "add tag usage"}, {drain, q.DeleteManyDrainedTagUsage, "delete drained tag usage"}, {adjust, q.AdjustManyTagUsage, "adjust tag usage"}} {
		if len(step.rows) == 0 {
			continue
		}
		list, err := json.Marshal(step.rows)
		if err != nil {
			return err
		}
		if err := step.run(ctx, string(list)); err != nil {
			return sqlite.Wrap(err, step.what)
		}
	}
	return nil
}

// ReplaceDirectRecipients implements timeline.Repository.
func (r *Repository) ReplaceDirectRecipients(ctx context.Context, tx uow.Tx, entryID string, accountIDs []string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	if err := q.DeleteFeedDirectRecipients(ctx, entryID); err != nil {
		return sqlite.Wrap(err, "delete feed direct recipients")
	}
	return r.InsertDirectRecipients(ctx, tx, entryID, accountIDs)
}

// InsertDirectRecipients implements timeline.Repository.
func (r *Repository) InsertDirectRecipients(ctx context.Context, tx uow.Tx, entryID string, accountIDs []string) error {
	if len(accountIDs) == 0 {
		return nil
	}
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	list, err := sqlite.JSONList(accountIDs)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.InsertFeedDirectRecipients(ctx, timelinegen.InsertFeedDirectRecipientsParams{EntryID: entryID, RecipientAccountIds: list}), "insert feed direct recipients")
}

// ReplaceTags implements timeline.Repository.
func (r *Repository) ReplaceTags(ctx context.Context, tx uow.Tx, e apptimeline.Entry, tagIDs []string, revisedAt time.Time) error {
	return r.writeTags(ctx, tx, e, tagIDs, revisedAt, true)
}

// InsertTags implements timeline.Repository.
func (r *Repository) InsertTags(ctx context.Context, tx uow.Tx, e apptimeline.Entry, tagIDs []string, revisedAt time.Time) error {
	return r.writeTags(ctx, tx, e, tagIDs, revisedAt, false)
}

// writeTags makes tagIDs the tags of e; with replace, it takes out the tags e had first.
func (r *Repository) writeTags(ctx context.Context, tx uow.Tx, e apptimeline.Entry, tagIDs []string, revisedAt time.Time, replace bool) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	deltas := map[string]int64{}
	if replace {
		used, err := q.ListCountedFeedTagIDs(ctx, e.ID)
		if err != nil {
			return sqlite.Wrap(err, "list the counted tags of a feed entry")
		}
		if err := q.DeleteFeedTagEntries(ctx, e.ID); err != nil {
			return sqlite.Wrap(err, "delete feed tag entries")
		}
		for _, id := range used {
			deltas[id]--
		}
	}
	counts := apptimeline.CountsTagUsage(e.Visibility)
	added := map[string]bool{}
	if len(tagIDs) > 0 {
		list, err := sqlite.JSONList(tagIDs)
		if err != nil {
			return err
		}
		err = q.InsertFeedTagEntries(ctx, timelinegen.InsertFeedTagEntriesParams{
			TagIds: list, EntryID: e.ID, AuthorAccountID: e.AuthorAccountID, Visibility: string(e.Visibility), IsLocal: sqlite.BoolToInt(e.IsLocal),
			RevisedAt: sqlite.ToMillis(revisedAt),
		})
		if err != nil {
			return sqlite.Wrap(err, "insert feed tag entries")
		}
	}
	for _, id := range tagIDs {
		if counts && !added[id] { // a tag listed twice counts once
			added[id] = true
			deltas[id]++
		}
	}
	return applyTagUsage(ctx, q, deltas)
}

// UpsertFollowEdge implements timeline.Repository.
func (r *Repository) UpsertFollowEdge(ctx context.Context, tx uow.Tx, e apptimeline.FollowEdge) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.UpsertFeedFollowEdge(ctx, timelinegen.UpsertFeedFollowEdgeParams{
		FollowerAccountID: e.FollowerAccountID, FolloweeAccountID: e.FolloweeAccountID, ShowBoosts: sqlite.BoolToInt(e.ShowBoosts),
	}), "upsert feed follow edge")
}

// DeleteFollowEdge implements timeline.Repository.
func (r *Repository) DeleteFollowEdge(ctx context.Context, tx uow.Tx, followerAccountID, followeeAccountID string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.DeleteFeedFollowEdge(ctx, timelinegen.DeleteFeedFollowEdgeParams{
		FollowerAccountID: followerAccountID, FolloweeAccountID: followeeAccountID,
	}), "delete feed follow edge")
}

// UpsertExclusion implements timeline.Repository.
func (r *Repository) UpsertExclusion(ctx context.Context, tx uow.Tx, x apptimeline.Exclusion) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.UpsertFeedExclusion(ctx, timelinegen.UpsertFeedExclusionParams{
		ViewerAccountID: x.ViewerAccountID, TargetAccountID: x.TargetAccountID, Reason: string(x.Reason), ExpiresAt: sqlite.ToNullMillis(x.ExpiresAt),
	}), "upsert feed exclusion")
}

// DeleteExclusion implements timeline.Repository.
func (r *Repository) DeleteExclusion(ctx context.Context, tx uow.Tx, viewerAccountID, targetAccountID string, reason timeline.ExclusionReason) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.DeleteFeedExclusion(ctx, timelinegen.DeleteFeedExclusionParams{
		ViewerAccountID: viewerAccountID, TargetAccountID: targetAccountID, Reason: string(reason),
	}), "delete feed exclusion")
}

// UpsertAuthorRestriction implements timeline.Repository.
func (r *Repository) UpsertAuthorRestriction(ctx context.Context, tx uow.Tx, ar apptimeline.AuthorRestriction) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.UpsertFeedAuthorRestriction(ctx, timelinegen.UpsertFeedAuthorRestrictionParams{
		AccountID: ar.AccountID, Restriction: string(ar.Restriction), EffectiveUntil: sqlite.ToNullMillis(ar.EffectiveUntil),
	}), "upsert feed author restriction")
}

// DeleteAuthorRestriction implements timeline.Repository.
func (r *Repository) DeleteAuthorRestriction(ctx context.Context, tx uow.Tx, accountID string, restriction timeline.Restriction) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.DeleteFeedAuthorRestriction(ctx, timelinegen.DeleteFeedAuthorRestrictionParams{
		AccountID: accountID, Restriction: string(restriction),
	}), "delete feed author restriction")
}

// UpsertDomainRestriction implements timeline.Repository.
func (r *Repository) UpsertDomainRestriction(ctx context.Context, tx uow.Tx, dr apptimeline.DomainRestriction) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.UpsertFeedDomainRestriction(ctx, timelinegen.UpsertFeedDomainRestrictionParams{
		Domain: dr.Domain, Restriction: string(dr.Restriction), EffectiveUntil: sqlite.ToNullMillis(dr.EffectiveUntil),
	}), "upsert feed domain restriction")
}

// DeleteDomainRestriction implements timeline.Repository.
func (r *Repository) DeleteDomainRestriction(ctx context.Context, tx uow.Tx, domain string, restriction timeline.Restriction) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.DeleteFeedDomainRestriction(ctx, timelinegen.DeleteFeedDomainRestrictionParams{
		Domain: domain, Restriction: string(restriction),
	}), "delete feed domain restriction")
}

// InsertDomainMute implements timeline.Repository.
func (r *Repository) InsertDomainMute(ctx context.Context, tx uow.Tx, m apptimeline.DomainMute) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.InsertFeedDomainMute(ctx, timelinegen.InsertFeedDomainMuteParams{
		ViewerAccountID: m.ViewerAccountID, Domain: m.Domain,
	}), "insert feed domain mute")
}

// DeleteDomainMute implements timeline.Repository.
func (r *Repository) DeleteDomainMute(ctx context.Context, tx uow.Tx, viewerAccountID, domain string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return sqlite.Wrap(q.DeleteFeedDomainMute(ctx, timelinegen.DeleteFeedDomainMuteParams{
		ViewerAccountID: viewerAccountID, Domain: domain,
	}), "delete feed domain mute")
}

// DeleteProjection implements timeline.Repository.
func (r *Repository) DeleteProjection(ctx context.Context, tx uow.Tx) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	for _, del := range []func(context.Context) error{
		q.DeleteAllFeedEntries, q.DeleteAllFeedDirectRecipients, q.DeleteAllFeedTagEntries, q.DeleteAllTagUsage,
		q.DeleteAllFeedFollowEdges, q.DeleteAllFeedExclusions, q.DeleteAllFeedDomainMutes,
		q.DeleteAllFeedConversationParticipants, q.DeleteAllFeedConversations,
	} {
		if err := del(ctx); err != nil {
			return sqlite.Wrap(err, "empty the feed projections")
		}
	}
	return nil
}

// FeedFollowersAmong implements apptimeline.Repository.
func (r *Repository) FeedFollowersAmong(ctx context.Context, followeeID string, followerIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(followerIDs) == 0 {
		return out, nil
	}
	list, err := sqlite.JSONList(followerIDs)
	if err != nil {
		return nil, err
	}
	ids, err := r.db.reader().ListFeedFollowersAmong(ctx, timelinegen.ListFeedFollowersAmongParams{Followee: followeeID, FollowerIds: list})
	if err != nil {
		return nil, sqlite.Wrap(err, "list feed followers")
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// ListHome implements timeline.Repository.
func (r *Repository) ListHome(ctx context.Context, hq apptimeline.HomeQuery) ([]apptimeline.Entry, error) {
	langs, err := languages(hq.Languages)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.reader().ListHomeEntries(ctx, timelinegen.ListHomeEntriesParams{
		Viewer: hq.ViewerAccountID, Before: hq.Before, WindowFloor: hq.Floor, Now: sqlite.ToMillis(hq.Now),
		AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: int64(hq.Limit),
	})
	return entriesFrom(rows, err, "list home entries")
}

// ListLocal implements timeline.Repository.
func (r *Repository) ListLocal(ctx context.Context, lq apptimeline.LocalQuery) ([]apptimeline.Entry, error) {
	langs, err := languages(lq.Languages)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.reader().ListLocalEntries(ctx, timelinegen.ListLocalEntriesParams{
		IncludeLocal: sqlite.BoolToInt(lq.IncludeLocal), Before: lq.Before, WindowFloor: lq.Floor, Now: sqlite.ToMillis(lq.Now), Viewer: lq.ViewerAccountID,
		AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: int64(lq.Limit),
	})
	return entriesFrom(rows, err, "list local entries")
}

// ListPublic implements timeline.Repository.
func (r *Repository) ListPublic(ctx context.Context, pq apptimeline.PublicQuery) ([]apptimeline.Entry, error) {
	langs, err := languages(pq.Languages)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.reader().ListPublicEntries(ctx, timelinegen.ListPublicEntriesParams{
		Before: pq.Before, WindowFloor: pq.Floor, Now: sqlite.ToMillis(pq.Now), Viewer: pq.ViewerAccountID,
		AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: int64(pq.Limit),
	})
	return entriesFrom(rows, err, "list public entries")
}

// ListTag implements timeline.Repository.
func (r *Repository) ListTag(ctx context.Context, tq apptimeline.TagQuery) ([]apptimeline.Entry, error) {
	langs, err := languages(tq.Languages)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.reader().ListTagEntries(ctx, timelinegen.ListTagEntriesParams{
		TagID: tq.TagID, IncludeLocal: sqlite.BoolToInt(tq.IncludeLocal), LocalOnly: sqlite.BoolToInt(tq.LocalOnly), ExcludeReplies: sqlite.BoolToInt(tq.ExcludeReplies), Before: tq.Before, Now: sqlite.ToMillis(tq.Now),
		Viewer: tq.ViewerAccountID, AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: int64(tq.Limit),
	})
	return entriesFrom(rows, err, "list tag entries")
}

// ListProfile implements timeline.Repository.
func (r *Repository) ListProfile(ctx context.Context, pq apptimeline.ProfileQuery) ([]apptimeline.Entry, error) {
	langs, err := languages(pq.Languages)
	if err != nil {
		return nil, err
	}
	has := func(v appcontent.Visibility) int64 {
		for _, w := range pq.Visibilities {
			if w == v {
				return 1
			}
		}
		return 0
	}
	if pq.TagID != "" {
		rows, err := r.db.reader().ListProfileTagEntries(ctx, timelinegen.ListProfileTagEntriesParams{
			Author: pq.AuthorAccountID, TagID: pq.TagID, Before: pq.Before,
			IncludePublic: has(appcontent.VisibilityPublic), IncludeLocal: has(appcontent.VisibilityLocal),
			IncludeUnlisted: has(appcontent.VisibilityUnlisted), IncludePrivate: has(appcontent.VisibilityPrivate),
			IncludeDirect: sqlite.BoolToInt(pq.IncludeDirect), Viewer: pq.ViewerAccountID,
			ExcludeReplies: sqlite.BoolToInt(pq.ExcludeReplies),
			OnlyMedia:      sqlite.BoolToInt(pq.OnlyMedia), OnlyLinks: sqlite.BoolToInt(pq.OnlyLinks),
			AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: int64(pq.Limit),
		})
		return entriesFrom(rows, err, "list profile tag entries")
	}
	rows, err := r.db.reader().ListProfileEntries(ctx, timelinegen.ListProfileEntriesParams{
		Author: pq.AuthorAccountID, Before: pq.Before,
		IncludePublic: has(appcontent.VisibilityPublic), IncludeLocal: has(appcontent.VisibilityLocal),
		IncludeUnlisted: has(appcontent.VisibilityUnlisted), IncludePrivate: has(appcontent.VisibilityPrivate),
		IncludeDirect: sqlite.BoolToInt(pq.IncludeDirect), Viewer: pq.ViewerAccountID, Now: sqlite.ToMillis(pq.Now),
		ExcludeReplies: sqlite.BoolToInt(pq.ExcludeReplies), ExcludeBoosts: sqlite.BoolToInt(pq.ExcludeBoosts),
		OnlyMedia: sqlite.BoolToInt(pq.OnlyMedia), OnlyLinks: sqlite.BoolToInt(pq.OnlyLinks),
		AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: int64(pq.Limit),
	})
	return entriesFrom(rows, err, "list profile entries")
}

// Facts implements timeline.Repository.
func (r *Repository) Facts(ctx context.Context, fq apptimeline.FactsQuery) (apptimeline.Facts, error) {
	q := r.db.reader()
	f := apptimeline.Facts{
		Followed: map[string]bool{}, Exclusions: map[string][]timeline.ExclusionReason{},
		AccountRestrictions: map[string][]timeline.Restriction{}, DomainRestrictions: map[string][]timeline.Restriction{},
		Direct: map[string]bool{},
	}
	accounts, err := sqlite.JSONList(fq.AccountIDs)
	if err != nil {
		return f, err
	}
	now := sqlite.ToMillis(fq.Now)
	if fq.ViewerAccountID != "" {
		followed, err := q.ListFeedFollowedAmong(ctx, timelinegen.ListFeedFollowedAmongParams{Viewer: fq.ViewerAccountID, AccountIds: accounts})
		if err != nil {
			return f, sqlite.Wrap(err, "list followed accounts")
		}
		for _, id := range followed {
			f.Followed[id] = true
		}
		exclusions, err := q.ListFeedExclusionsAmong(ctx, timelinegen.ListFeedExclusionsAmongParams{
			Viewer: fq.ViewerAccountID, Now: now, AccountIds: accounts,
		})
		if err != nil {
			return f, sqlite.Wrap(err, "list exclusions")
		}
		for _, x := range exclusions {
			f.Exclusions[x.TargetAccountID] = append(f.Exclusions[x.TargetAccountID], timeline.ExclusionReason(x.Reason))
		}
		entries, err := sqlite.JSONList(fq.EntryIDs)
		if err != nil {
			return f, err
		}
		direct, err := q.ListFeedDirectEntriesAmong(ctx, timelinegen.ListFeedDirectEntriesAmongParams{Viewer: fq.ViewerAccountID, EntryIds: entries})
		if err != nil {
			return f, sqlite.Wrap(err, "list direct entries")
		}
		for _, id := range direct {
			f.Direct[id] = true
		}
	}
	restrictions, err := q.ListFeedAuthorRestrictionsAmong(ctx, timelinegen.ListFeedAuthorRestrictionsAmongParams{Now: now, AccountIds: accounts})
	if err != nil {
		return f, sqlite.Wrap(err, "list author restrictions")
	}
	for _, ar := range restrictions {
		f.AccountRestrictions[ar.AccountID] = append(f.AccountRestrictions[ar.AccountID], timeline.Restriction(ar.Restriction))
	}
	domains, err := sqlite.JSONList(fq.Domains)
	if err != nil {
		return f, err
	}
	domainRestrictions, err := q.ListFeedDomainRestrictionsAmong(ctx, timelinegen.ListFeedDomainRestrictionsAmongParams{Now: now, Domains: domains})
	if err != nil {
		return f, sqlite.Wrap(err, "list domain restrictions")
	}
	for _, dr := range domainRestrictions {
		f.DomainRestrictions[dr.Domain] = append(f.DomainRestrictions[dr.Domain], timeline.Restriction(dr.Restriction))
	}
	return f, nil
}

// MutedDomains implements timeline.Repository.
func (r *Repository) MutedDomains(ctx context.Context, viewerAccountID string, domains []string) ([]string, error) {
	list, err := sqlite.JSONList(domains)
	if err != nil {
		return nil, err
	}
	muted, err := r.db.reader().ListFeedDomainMutesAmong(ctx, timelinegen.ListFeedDomainMutesAmongParams{Viewer: viewerAccountID, Domains: list})
	return muted, sqlite.Wrap(err, "list domain mutes")
}

// Snapshot implements timeline.Repository.
func (r *Repository) Snapshot(ctx context.Context) (apptimeline.Projection, error) {
	q := r.db.reader()
	var p apptimeline.Projection
	entries, err := q.ListAllFeedEntries(ctx)
	if p.Entries, err = entriesFrom(entries, err, "list feed entries"); err != nil {
		return p, err
	}
	recipients, err := q.ListAllFeedDirectRecipients(ctx)
	if err != nil {
		return p, sqlite.Wrap(err, "list feed direct recipients")
	}
	for _, row := range recipients {
		p.DirectRecipients = append(p.DirectRecipients, apptimeline.DirectRecipient(row))
	}
	tags, err := q.ListAllFeedTagEntries(ctx)
	if err != nil {
		return p, sqlite.Wrap(err, "list feed tag entries")
	}
	for _, row := range tags {
		p.TagEntries = append(p.TagEntries, apptimeline.TagEntry{
			TagID: row.TagID, EntryID: row.EntryID, AuthorAccountID: row.AuthorAccountID,
			Visibility: appcontent.Visibility(row.Visibility), IsLocal: row.IsLocal == 1, RevisedAt: sqlite.FromMillis(row.RevisedAt),
		})
	}
	usage, err := q.ListAllTagUsage(ctx)
	if err != nil {
		return p, sqlite.Wrap(err, "list tag usage")
	}
	p.TagUsage = tagUsageFrom(usage)
	edges, err := q.ListAllFeedFollowEdges(ctx)
	if err != nil {
		return p, sqlite.Wrap(err, "list feed follow edges")
	}
	for _, row := range edges {
		p.FollowEdges = append(p.FollowEdges, apptimeline.FollowEdge{
			FollowerAccountID: row.FollowerAccountID, FolloweeAccountID: row.FolloweeAccountID, ShowBoosts: row.ShowBoosts == 1,
		})
	}
	exclusions, err := q.ListAllFeedExclusions(ctx)
	if err != nil {
		return p, sqlite.Wrap(err, "list feed exclusions")
	}
	for _, row := range exclusions {
		p.Exclusions = append(p.Exclusions, apptimeline.Exclusion{
			ViewerAccountID: row.ViewerAccountID, TargetAccountID: row.TargetAccountID,
			Reason: timeline.ExclusionReason(row.Reason), ExpiresAt: sqlite.FromNullMillis(row.ExpiresAt),
		})
	}
	domainMutes, err := q.ListAllFeedDomainMutes(ctx)
	if err != nil {
		return p, sqlite.Wrap(err, "list feed domain mutes")
	}
	for _, row := range domainMutes {
		p.DomainMutes = append(p.DomainMutes, apptimeline.DomainMute{ViewerAccountID: row.ViewerAccountID, Domain: row.Domain})
	}
	return p, conversationSnapshot(ctx, q, &p)
}

func entryFrom(row timelinegen.FeedEntry) apptimeline.Entry {
	return apptimeline.Entry{
		ID: row.ID, Kind: timeline.Kind(row.Kind), StatusID: row.StatusID,
		AuthorAccountID: row.AuthorAccountID, AuthorDomain: row.AuthorDomain,
		OriginalAuthorAccountID: row.OriginalAuthorAccountID, OriginalAuthorDomain: row.OriginalAuthorDomain,
		Visibility: appcontent.Visibility(row.Visibility), IsLocal: row.IsLocal == 1,
		Language: row.Language, RevisionSeq: int(row.RevisionSeq), IsReply: row.IsReply == 1,
		InReplyToStatusID: row.InReplyToStatusID.String, InReplyToAccountID: row.InReplyToAccountID.String,
		HasMedia: row.HasMedia == 1, HasLink: row.HasLink == 1,
	}
}

func entriesFrom(rows []timelinegen.FeedEntry, err error, what string) ([]apptimeline.Entry, error) {
	if err != nil {
		return nil, sqlite.Wrap(err, what)
	}
	out := make([]apptimeline.Entry, len(rows))
	for i, row := range rows {
		out[i] = entryFrom(row)
	}
	return out, nil
}

// languageArgs are the arguments of the queries for an i18n.LanguageFilter; the lists are JSON.
type languageArgs struct {
	all                        int64
	heads, bases, otherRegions string
}

func languages(f i18n.LanguageFilter) (languageArgs, error) {
	heads, err := sqlite.JSONList(f.Heads)
	if err != nil {
		return languageArgs{}, err
	}
	bases, err := sqlite.JSONList(f.Bases)
	if err != nil {
		return languageArgs{}, err
	}
	otherRegions, err := sqlite.JSONList(f.OtherRegions)
	return languageArgs{all: sqlite.BoolToInt(!f.Limited), heads: heads, bases: bases, otherRegions: otherRegions}, err
}

// TagUsageOf implements timeline.Repository.
func (r *Repository) TagUsageOf(ctx context.Context, tagIDs []string) ([]apptimeline.TagUsage, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	rows, err := r.db.reader().ListTagUsageOf(ctx, tagIDs)
	if err != nil {
		return nil, sqlite.Wrap(err, "list tag usage")
	}
	return tagUsageFrom(rows), nil
}

func tagUsageFrom(rows []timelinegen.TagUsage) []apptimeline.TagUsage {
	var out []apptimeline.TagUsage
	for _, row := range rows {
		out = append(out, apptimeline.TagUsage{TagID: row.TagID, StatusesCount: row.StatusesCount, LastUsedAt: sqlite.FromMillis(row.LastUsedAt)})
	}
	return out
}
