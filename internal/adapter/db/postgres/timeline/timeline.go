// SPDX-License-Identifier: AGPL-3.0-only

package timeline

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/mycroblog/my/internal/adapter/db/postgres"
	"github.com/mycroblog/my/internal/adapter/db/postgres/timelinegen"
	appcontent "github.com/mycroblog/my/internal/app/content"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/timeline"
)

// Repository implements timeline.Repository on PostgreSQL.
type Repository struct {
	db *moduleDB
}

var _ apptimeline.Repository = (*Repository)(nil)

// NewRepository returns the timeline module's repository on d.
func NewRepository(d *postgres.DB) *Repository {
	return &Repository{db: &moduleDB{d}}
}

// InsertEntry implements timeline.Repository.
func (r *Repository) InsertEntry(ctx context.Context, tx uow.Tx, e apptimeline.Entry) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	seq, err := postgres.ToInt32(e.RevisionSeq, "revision seq")
	if err != nil {
		return false, err
	}
	n, err := q.InsertFeedEntry(ctx, timelinegen.InsertFeedEntryParams{
		ID: e.ID, Kind: string(e.Kind), StatusID: e.StatusID,
		AuthorAccountID: e.AuthorAccountID, AuthorDomain: e.AuthorDomain,
		OriginalAuthorAccountID: e.OriginalAuthorAccountID, OriginalAuthorDomain: e.OriginalAuthorDomain,
		Visibility: string(e.Visibility), IsLocal: e.IsLocal, Language: e.Language, RevisionSeq: seq,
		IsReply:           e.IsReply,
		InReplyToStatusID: postgres.ToNullString(e.InReplyToStatusID), InReplyToAccountID: postgres.ToNullString(e.InReplyToAccountID),
		HasMedia: e.HasMedia, HasLink: e.HasLink,
	})
	if err != nil {
		return false, postgres.Wrap(err, "insert feed entry")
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
		return apptimeline.Entry{}, postgres.NotFound(err, apptimeline.ErrNotFound, "feed entry "+id)
	}
	return entryFrom(row), nil
}

// UpdateRevision implements timeline.Repository.
func (r *Repository) UpdateRevision(ctx context.Context, tx uow.Tx, statusID string, rev apptimeline.EntryRevision) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	n, err := postgres.ToInt32(rev.Seq, "revision seq")
	if err != nil {
		return err
	}
	_, err = q.UpdateFeedEntriesRevision(ctx, timelinegen.UpdateFeedEntriesRevisionParams{
		Language: rev.Language, RevisionSeq: n, HasMedia: rev.HasMedia, HasLink: rev.HasLink, StatusID: statusID,
	})
	return postgres.Wrap(err, "update the revision of feed entries")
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
	return postgres.Wrap(q.DeleteFeedEntry(ctx, id), "delete feed entry")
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
	return postgres.Wrap(q.DeleteFeedEntriesOfStatus(ctx, statusID), "delete feed entries of a status")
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
	list := statusIDs
	if err := q.DeleteFeedDirectRecipientsOf(ctx, list); err != nil {
		return postgres.Wrap(err, "delete feed direct recipients")
	}
	used, err := q.ListCountedFeedTagIDsOf(ctx, list)
	if err != nil {
		return postgres.Wrap(err, "list the counted tags of feed entries")
	}
	if err := q.DeleteFeedTagEntriesOf(ctx, list); err != nil {
		return postgres.Wrap(err, "delete feed tag entries")
	}
	deltas := make(map[string]int64, len(used))
	for _, id := range used {
		deltas[id]--
	}
	if err := applyTagUsage(ctx, q, deltas); err != nil {
		return err
	}
	return postgres.Wrap(q.DeleteFeedEntriesOfStatuses(ctx, list), "delete feed entries of statuses")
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
	return postgres.Wrap(q.SetFeedReplyTargets(ctx, timelinegen.SetFeedReplyTargetsParams{
		ParentStatusID: parentStatusID, ParentAccountID: parentAccountID, StatusIds: replyStatusIDs,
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
	return postgres.Wrap(q.ClearFeedReplyTargetsTo(ctx, parentStatusIDs), "clear the reply targets of feed entries")
}

func deleteEntryChildren(ctx context.Context, q *timelinegen.Queries, entryID string) error {
	if err := q.DeleteFeedDirectRecipients(ctx, entryID); err != nil {
		return postgres.Wrap(err, "delete feed direct recipients")
	}
	used, err := q.ListCountedFeedTagIDs(ctx, entryID)
	if err != nil {
		return postgres.Wrap(err, "list the counted tags of a feed entry")
	}
	if err := q.DeleteFeedTagEntries(ctx, entryID); err != nil {
		return postgres.Wrap(err, "delete feed tag entries")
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
	var add, drain, adjust struct {
		ids []string
		ns  []int64
	}
	for _, id := range slices.Sorted(maps.Keys(deltas)) {
		switch d := deltas[id]; {
		case d > 0:
			add.ids, add.ns = append(add.ids, id), append(add.ns, d)
		default:
			if d < 0 {
				drain.ids, drain.ns = append(drain.ids, id), append(drain.ns, -d)
			}
			adjust.ids, adjust.ns = append(adjust.ids, id), append(adjust.ns, d)
		}
	}
	if len(add.ids) > 0 {
		if err := q.AddManyTagUsage(ctx, timelinegen.AddManyTagUsageParams{TagIds: add.ids, Ns: add.ns}); err != nil {
			return postgres.Wrap(err, "add tag usage")
		}
	}
	if len(drain.ids) > 0 {
		if err := q.DeleteManyDrainedTagUsage(ctx, timelinegen.DeleteManyDrainedTagUsageParams{TagIds: drain.ids, Ns: drain.ns}); err != nil {
			return postgres.Wrap(err, "delete drained tag usage")
		}
	}
	if len(adjust.ids) > 0 {
		if err := q.AdjustManyTagUsage(ctx, timelinegen.AdjustManyTagUsageParams{TagIds: adjust.ids, Deltas: adjust.ns}); err != nil {
			return postgres.Wrap(err, "adjust tag usage")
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
		return postgres.Wrap(err, "delete feed direct recipients")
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
	return postgres.Wrap(q.InsertFeedDirectRecipients(ctx, timelinegen.InsertFeedDirectRecipientsParams{EntryID: entryID, RecipientAccountIds: accountIDs}), "insert feed direct recipients")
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
			return postgres.Wrap(err, "list the counted tags of a feed entry")
		}
		if err := q.DeleteFeedTagEntries(ctx, e.ID); err != nil {
			return postgres.Wrap(err, "delete feed tag entries")
		}
		for _, id := range used {
			deltas[id]--
		}
	}
	counts := apptimeline.CountsTagUsage(e.Visibility)
	added := map[string]bool{}
	if len(tagIDs) > 0 {
		err := q.InsertFeedTagEntries(ctx, timelinegen.InsertFeedTagEntriesParams{
			TagIds: tagIDs, EntryID: e.ID, AuthorAccountID: e.AuthorAccountID, Visibility: string(e.Visibility), IsLocal: e.IsLocal,
			RevisedAt: postgres.UTC(revisedAt),
		})
		if err != nil {
			return postgres.Wrap(err, "insert feed tag entries")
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
	return postgres.Wrap(q.UpsertFeedFollowEdge(ctx, timelinegen.UpsertFeedFollowEdgeParams{
		FollowerAccountID: e.FollowerAccountID, FolloweeAccountID: e.FolloweeAccountID, ShowBoosts: e.ShowBoosts,
	}), "upsert feed follow edge")
}

// DeleteFollowEdge implements timeline.Repository.
func (r *Repository) DeleteFollowEdge(ctx context.Context, tx uow.Tx, followerAccountID, followeeAccountID string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.DeleteFeedFollowEdge(ctx, timelinegen.DeleteFeedFollowEdgeParams{
		FollowerAccountID: followerAccountID, FolloweeAccountID: followeeAccountID,
	}), "delete feed follow edge")
}

// UpsertExclusion implements timeline.Repository.
func (r *Repository) UpsertExclusion(ctx context.Context, tx uow.Tx, x apptimeline.Exclusion) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.UpsertFeedExclusion(ctx, timelinegen.UpsertFeedExclusionParams{
		ViewerAccountID: x.ViewerAccountID, TargetAccountID: x.TargetAccountID, Reason: string(x.Reason), ExpiresAt: (x.ExpiresAt),
	}), "upsert feed exclusion")
}

// DeleteExclusion implements timeline.Repository.
func (r *Repository) DeleteExclusion(ctx context.Context, tx uow.Tx, viewerAccountID, targetAccountID string, reason timeline.ExclusionReason) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.DeleteFeedExclusion(ctx, timelinegen.DeleteFeedExclusionParams{
		ViewerAccountID: viewerAccountID, TargetAccountID: targetAccountID, Reason: string(reason),
	}), "delete feed exclusion")
}

// UpsertAuthorRestriction implements timeline.Repository.
func (r *Repository) UpsertAuthorRestriction(ctx context.Context, tx uow.Tx, ar apptimeline.AuthorRestriction) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.UpsertFeedAuthorRestriction(ctx, timelinegen.UpsertFeedAuthorRestrictionParams{
		AccountID: ar.AccountID, Restriction: string(ar.Restriction), EffectiveUntil: (ar.EffectiveUntil),
	}), "upsert feed author restriction")
}

// DeleteAuthorRestriction implements timeline.Repository.
func (r *Repository) DeleteAuthorRestriction(ctx context.Context, tx uow.Tx, accountID string, restriction timeline.Restriction) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.DeleteFeedAuthorRestriction(ctx, timelinegen.DeleteFeedAuthorRestrictionParams{
		AccountID: accountID, Restriction: string(restriction),
	}), "delete feed author restriction")
}

// UpsertDomainRestriction implements timeline.Repository.
func (r *Repository) UpsertDomainRestriction(ctx context.Context, tx uow.Tx, dr apptimeline.DomainRestriction) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.UpsertFeedDomainRestriction(ctx, timelinegen.UpsertFeedDomainRestrictionParams{
		Domain: dr.Domain, Restriction: string(dr.Restriction), EffectiveUntil: (dr.EffectiveUntil),
	}), "upsert feed domain restriction")
}

// DeleteDomainRestriction implements timeline.Repository.
func (r *Repository) DeleteDomainRestriction(ctx context.Context, tx uow.Tx, domain string, restriction timeline.Restriction) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.DeleteFeedDomainRestriction(ctx, timelinegen.DeleteFeedDomainRestrictionParams{
		Domain: domain, Restriction: string(restriction),
	}), "delete feed domain restriction")
}

// InsertDomainMute implements timeline.Repository.
func (r *Repository) InsertDomainMute(ctx context.Context, tx uow.Tx, m apptimeline.DomainMute) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.InsertFeedDomainMute(ctx, timelinegen.InsertFeedDomainMuteParams{
		ViewerAccountID: m.ViewerAccountID, Domain: m.Domain,
	}), "insert feed domain mute")
}

// DeleteDomainMute implements timeline.Repository.
func (r *Repository) DeleteDomainMute(ctx context.Context, tx uow.Tx, viewerAccountID, domain string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.DeleteFeedDomainMute(ctx, timelinegen.DeleteFeedDomainMuteParams{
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
			return postgres.Wrap(err, "empty the feed projections")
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
	ids, err := r.db.reader().ListFeedFollowersAmong(ctx, timelinegen.ListFeedFollowersAmongParams{Followee: followeeID, FollowerIds: followerIDs})
	if err != nil {
		return nil, postgres.Wrap(err, "list feed followers")
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// ListHome implements timeline.Repository.
func (r *Repository) ListHome(ctx context.Context, hq apptimeline.HomeQuery) ([]apptimeline.Entry, error) {
	langs := languages(hq.Window)
	limit, err := postgres.ToInt32(hq.Limit, "page limit")
	if err != nil {
		return nil, err
	}
	q := r.db.plannedReader()
	if hq.OneEntry {
		q = r.db.reader()
	}
	rows, err := q.ListHomeEntries(ctx, timelinegen.ListHomeEntriesParams{
		Viewer: hq.ViewerAccountID, Before: postgres.ToNullString(hq.Before), WindowFloor: postgres.ToNullString(hq.Floor), Now: hq.Now,
		AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: limit,
	})
	return entriesFrom(rows, err, "list home entries")
}

// ListLocal implements timeline.Repository.
func (r *Repository) ListLocal(ctx context.Context, lq apptimeline.LocalQuery) ([]apptimeline.Entry, error) {
	langs := languages(lq.Window)
	limit, err := postgres.ToInt32(lq.Limit, "page limit")
	if err != nil {
		return nil, err
	}
	q := r.db.reader()
	if lq.OneEntry {
		q = r.db.plannedReader() // a generic plan reads every entry from Floor up
	}
	rows, err := q.ListLocalEntries(ctx, timelinegen.ListLocalEntriesParams{
		IncludeLocal: lq.IncludeLocal, Before: postgres.ToNullString(lq.Before), WindowFloor: postgres.ToNullString(lq.Floor), Now: lq.Now, Viewer: postgres.ToNullString(lq.ViewerAccountID),
		AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: limit,
	})
	return entriesFrom(rows, err, "list local entries")
}

// ListPublic implements timeline.Repository.
func (r *Repository) ListPublic(ctx context.Context, pq apptimeline.PublicQuery) ([]apptimeline.Entry, error) {
	langs := languages(pq.Window)
	limit, err := postgres.ToInt32(pq.Limit, "page limit")
	if err != nil {
		return nil, err
	}
	q := r.db.reader()
	if pq.OneEntry {
		q = r.db.plannedReader() // a generic plan reads every entry from Floor up
	}
	rows, err := q.ListPublicEntries(ctx, timelinegen.ListPublicEntriesParams{
		Before: postgres.ToNullString(pq.Before), WindowFloor: postgres.ToNullString(pq.Floor), Now: pq.Now, Viewer: postgres.ToNullString(pq.ViewerAccountID),
		AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: limit,
	})
	return entriesFrom(rows, err, "list public entries")
}

// ListTag implements timeline.Repository.
func (r *Repository) ListTag(ctx context.Context, tq apptimeline.TagQuery) ([]apptimeline.Entry, error) {
	langs := languages(tq.Window)
	limit, err := postgres.ToInt32(tq.Limit, "page limit")
	if err != nil {
		return nil, err
	}
	rows, err := r.db.reader().ListTagEntries(ctx, timelinegen.ListTagEntriesParams{
		TagID: tq.TagID, IncludeLocal: tq.IncludeLocal, LocalOnly: tq.LocalOnly, ExcludeReplies: tq.ExcludeReplies, Before: postgres.ToNullString(tq.Before), Now: tq.Now,
		Viewer: postgres.ToNullString(tq.ViewerAccountID), AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: limit,
	})
	return entriesFrom(rows, err, "list tag entries")
}

// ListProfile implements timeline.Repository.
func (r *Repository) ListProfile(ctx context.Context, pq apptimeline.ProfileQuery) ([]apptimeline.Entry, error) {
	langs := languages(pq.Window)
	limit, err := postgres.ToInt32(pq.Limit, "page limit")
	if err != nil {
		return nil, err
	}
	has := func(v appcontent.Visibility) bool { return slices.Contains(pq.Visibilities, v) }
	if pq.TagID != "" {
		rows, err := r.db.reader().ListProfileTagEntries(ctx, timelinegen.ListProfileTagEntriesParams{
			Author: pq.AuthorAccountID, TagID: pq.TagID, Before: postgres.ToNullString(pq.Before),
			IncludePublic: has(appcontent.VisibilityPublic), IncludeLocal: has(appcontent.VisibilityLocal),
			IncludeUnlisted: has(appcontent.VisibilityUnlisted), IncludePrivate: has(appcontent.VisibilityPrivate),
			IncludeDirect: pq.IncludeDirect, Viewer: postgres.ToNullString(pq.ViewerAccountID),
			ExcludeReplies: pq.ExcludeReplies, OnlyMedia: pq.OnlyMedia, OnlyLinks: pq.OnlyLinks,
			AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: limit,
		})
		return entriesFrom(rows, err, "list profile tag entries")
	}
	rows, err := r.db.reader().ListProfileEntries(ctx, timelinegen.ListProfileEntriesParams{
		Author: pq.AuthorAccountID, Before: postgres.ToNullString(pq.Before),
		IncludePublic: has(appcontent.VisibilityPublic), IncludeLocal: has(appcontent.VisibilityLocal),
		IncludeUnlisted: has(appcontent.VisibilityUnlisted), IncludePrivate: has(appcontent.VisibilityPrivate),
		IncludeDirect: pq.IncludeDirect, Viewer: postgres.ToNullString(pq.ViewerAccountID), Now: pq.Now,
		ExcludeReplies: pq.ExcludeReplies, ExcludeBoosts: pq.ExcludeBoosts, OnlyMedia: pq.OnlyMedia, OnlyLinks: pq.OnlyLinks,
		AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: limit,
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
	accounts := postgres.TextArray(fq.AccountIDs)
	now := fq.Now
	if fq.ViewerAccountID != "" {
		followed, err := q.ListFeedFollowedAmong(ctx, timelinegen.ListFeedFollowedAmongParams{Viewer: fq.ViewerAccountID, AccountIds: accounts})
		if err != nil {
			return f, postgres.Wrap(err, "list followed accounts")
		}
		for _, id := range followed {
			f.Followed[id] = true
		}
		exclusions, err := q.ListFeedExclusionsAmong(ctx, timelinegen.ListFeedExclusionsAmongParams{
			Viewer: fq.ViewerAccountID, Now: now, AccountIds: accounts,
		})
		if err != nil {
			return f, postgres.Wrap(err, "list exclusions")
		}
		for _, x := range exclusions {
			f.Exclusions[x.TargetAccountID] = append(f.Exclusions[x.TargetAccountID], timeline.ExclusionReason(x.Reason))
		}
		entries := postgres.TextArray(fq.EntryIDs)
		direct, err := q.ListFeedDirectEntriesAmong(ctx, timelinegen.ListFeedDirectEntriesAmongParams{Viewer: fq.ViewerAccountID, EntryIds: entries})
		if err != nil {
			return f, postgres.Wrap(err, "list direct entries")
		}
		for _, id := range direct {
			f.Direct[id] = true
		}
	}
	restrictions, err := q.ListFeedAuthorRestrictionsAmong(ctx, timelinegen.ListFeedAuthorRestrictionsAmongParams{Now: now, AccountIds: accounts})
	if err != nil {
		return f, postgres.Wrap(err, "list author restrictions")
	}
	for _, ar := range restrictions {
		f.AccountRestrictions[ar.AccountID] = append(f.AccountRestrictions[ar.AccountID], timeline.Restriction(ar.Restriction))
	}
	domains := postgres.TextArray(fq.Domains)
	domainRestrictions, err := q.ListFeedDomainRestrictionsAmong(ctx, timelinegen.ListFeedDomainRestrictionsAmongParams{Now: now, Domains: domains})
	if err != nil {
		return f, postgres.Wrap(err, "list domain restrictions")
	}
	for _, dr := range domainRestrictions {
		f.DomainRestrictions[dr.Domain] = append(f.DomainRestrictions[dr.Domain], timeline.Restriction(dr.Restriction))
	}
	return f, nil
}

// MutedDomains implements timeline.Repository.
func (r *Repository) MutedDomains(ctx context.Context, viewerAccountID string, domains []string) ([]string, error) {
	muted, err := r.db.reader().ListFeedDomainMutesAmong(ctx, timelinegen.ListFeedDomainMutesAmongParams{Viewer: viewerAccountID, Domains: postgres.TextArray(domains)})
	return muted, postgres.Wrap(err, "list domain mutes")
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
		return p, postgres.Wrap(err, "list feed direct recipients")
	}
	for _, row := range recipients {
		p.DirectRecipients = append(p.DirectRecipients, apptimeline.DirectRecipient(row))
	}
	tags, err := q.ListAllFeedTagEntries(ctx)
	if err != nil {
		return p, postgres.Wrap(err, "list feed tag entries")
	}
	for _, row := range tags {
		p.TagEntries = append(p.TagEntries, apptimeline.TagEntry{
			TagID: row.TagID, EntryID: row.EntryID, AuthorAccountID: row.AuthorAccountID,
			Visibility: appcontent.Visibility(row.Visibility), IsLocal: row.IsLocal, RevisedAt: postgres.UTC(row.RevisedAt),
		})
	}
	usage, err := q.ListAllTagUsage(ctx)
	if err != nil {
		return p, postgres.Wrap(err, "list tag usage")
	}
	p.TagUsage = tagUsageFrom(usage)
	edges, err := q.ListAllFeedFollowEdges(ctx)
	if err != nil {
		return p, postgres.Wrap(err, "list feed follow edges")
	}
	for _, row := range edges {
		p.FollowEdges = append(p.FollowEdges, apptimeline.FollowEdge{
			FollowerAccountID: row.FollowerAccountID, FolloweeAccountID: row.FolloweeAccountID, ShowBoosts: row.ShowBoosts,
		})
	}
	exclusions, err := q.ListAllFeedExclusions(ctx)
	if err != nil {
		return p, postgres.Wrap(err, "list feed exclusions")
	}
	for _, row := range exclusions {
		p.Exclusions = append(p.Exclusions, apptimeline.Exclusion{
			ViewerAccountID: row.ViewerAccountID, TargetAccountID: row.TargetAccountID,
			Reason: timeline.ExclusionReason(row.Reason), ExpiresAt: postgres.UTCPtr(row.ExpiresAt),
		})
	}
	domainMutes, err := q.ListAllFeedDomainMutes(ctx)
	if err != nil {
		return p, postgres.Wrap(err, "list feed domain mutes")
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
		Visibility: appcontent.Visibility(row.Visibility), IsLocal: row.IsLocal,
		Language: row.Language, RevisionSeq: int(row.RevisionSeq), IsReply: row.IsReply,
		InReplyToStatusID:  postgres.FromNullString(row.InReplyToStatusID),
		InReplyToAccountID: postgres.FromNullString(row.InReplyToAccountID),
		HasMedia:           row.HasMedia, HasLink: row.HasLink,
	}
}

func entriesFrom(rows []timelinegen.FeedEntry, err error, what string) ([]apptimeline.Entry, error) {
	if err != nil {
		return nil, postgres.Wrap(err, what)
	}
	out := make([]apptimeline.Entry, len(rows))
	for i, row := range rows {
		out[i] = entryFrom(row)
	}
	return out, nil
}

// languageArgs are the arguments of the queries for the languages of a window.
type languageArgs struct {
	all                        bool
	heads, bases, otherRegions []string
}

func languages(w apptimeline.Window) languageArgs {
	f := w.Languages
	return languageArgs{
		all: !f.Limited, heads: postgres.TextArray(f.Heads), bases: postgres.TextArray(f.Bases), otherRegions: postgres.TextArray(f.OtherRegions),
	}
}

// TagUsageOf implements timeline.Repository.
func (r *Repository) TagUsageOf(ctx context.Context, tagIDs []string) ([]apptimeline.TagUsage, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	rows, err := r.db.reader().ListTagUsageOf(ctx, tagIDs)
	if err != nil {
		return nil, postgres.Wrap(err, "list tag usage")
	}
	return tagUsageFrom(rows), nil
}

func tagUsageFrom(rows []timelinegen.TagUsage) []apptimeline.TagUsage {
	var out []apptimeline.TagUsage
	for _, row := range rows {
		out = append(out, apptimeline.TagUsage{TagID: row.TagID, StatusesCount: row.StatusesCount, LastUsedAt: postgres.UTC(row.LastUsedAt)})
	}
	return out
}
