// SPDX-License-Identifier: AGPL-3.0-only

package timeline

import (
	"context"

	"github.com/mycroblog/my/internal/adapter/db/postgres"
	"github.com/mycroblog/my/internal/adapter/db/postgres/timelinegen"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
)

// InsertList implements timeline.Repository.
func (r *Repository) InsertList(ctx context.Context, tx uow.Tx, l apptimeline.List) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	if err := q.InsertList(ctx, timelinegen.InsertListParams{ID: l.ID, OwnerAccountID: l.OwnerAccountID, CreatedAt: l.CreatedAt}); err != nil {
		return postgres.Wrap(err, "insert list")
	}
	return postgres.Wrap(q.UpsertListName(ctx, timelinegen.UpsertListNameParams{ListID: l.ID, Name: l.Name}), "insert list name")
}

// RenameList implements timeline.Repository.
func (r *Repository) RenameList(ctx context.Context, tx uow.Tx, id, name string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.UpsertListName(ctx, timelinegen.UpsertListNameParams{ListID: id, Name: name}), "rename list")
}

// DeleteList implements timeline.Repository.
func (r *Repository) DeleteList(ctx context.Context, tx uow.Tx, id string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	for _, step := range []func(context.Context, string) error{q.DeleteListMembersOfList, q.DeleteListName, q.DeleteList} {
		if err := step(ctx, id); err != nil {
			return postgres.Wrap(err, "delete list")
		}
	}
	return nil
}

// FindList implements timeline.Repository.
func (r *Repository) FindList(ctx context.Context, tx uow.Tx, id string) (apptimeline.List, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return apptimeline.List{}, err
	}
	return listFrom(q.GetList(ctx, id))
}

// List implements timeline.Repository.
func (r *Repository) List(ctx context.Context, id string) (apptimeline.List, error) {
	return listFrom(r.db.reader().GetList(ctx, id))
}

func listFrom(row timelinegen.GetListRow, err error) (apptimeline.List, error) {
	if err != nil {
		return apptimeline.List{}, postgres.NotFound(err, apptimeline.ErrNotFound, "list")
	}
	return apptimeline.List{ID: row.ID, OwnerAccountID: row.OwnerAccountID, Name: row.Name, CreatedAt: postgres.UTC(row.CreatedAt), MembersCount: int(row.MembersCount)}, nil
}

// CountLists implements timeline.Repository.
func (r *Repository) CountLists(ctx context.Context, tx uow.Tx, ownerAccountID string) (int, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return 0, err
	}
	n, err := q.CountListsOfOwner(ctx, ownerAccountID)
	return int(n), postgres.Wrap(err, "count lists")
}

// Following implements timeline.Repository.
func (r *Repository) Following(ctx context.Context, tx uow.Tx, followerAccountID, followeeAccountID string) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	ok, err := q.FeedFollowEdgeExists(ctx, timelinegen.FeedFollowEdgeExistsParams{
		FollowerAccountID: followerAccountID, FolloweeAccountID: followeeAccountID,
	})
	return ok, postgres.Wrap(err, "look up feed follow edge")
}

// InsertListMember implements timeline.Repository.
func (r *Repository) InsertListMember(ctx context.Context, tx uow.Tx, m apptimeline.ListMember) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	n, err := q.InsertListMember(ctx, timelinegen.InsertListMemberParams{
		ListID: m.ListID, MemberAccountID: m.MemberAccountID, OwnerAccountID: m.OwnerAccountID, AddedAt: m.AddedAt,
	})
	return n == 1, postgres.Wrap(err, "insert list member")
}

// DeleteListMember implements timeline.Repository.
func (r *Repository) DeleteListMember(ctx context.Context, tx uow.Tx, listID, memberAccountID string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.DeleteListMember(ctx, timelinegen.DeleteListMemberParams{ListID: listID, MemberAccountID: memberAccountID}), "delete list member")
}

// CountListMembers implements timeline.Repository.
func (r *Repository) CountListMembers(ctx context.Context, tx uow.Tx, listID string) (int, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return 0, err
	}
	n, err := q.CountListMembers(ctx, listID)
	return int(n), postgres.Wrap(err, "count list members")
}

// DeleteListMembersOfFollow implements timeline.Repository.
func (r *Repository) DeleteListMembersOfFollow(ctx context.Context, tx uow.Tx, ownerAccountID, memberAccountID string) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.DeleteListMembersOfFollow(ctx, timelinegen.DeleteListMembersOfFollowParams{
		OwnerAccountID: ownerAccountID, MemberAccountID: memberAccountID,
	}), "delete list members of a follow")
}

// DeleteListMembersWithoutFollow implements timeline.Repository.
func (r *Repository) DeleteListMembersWithoutFollow(ctx context.Context, tx uow.Tx) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	return postgres.Wrap(q.DeleteListMembersWithoutFollow(ctx), "delete list members without a follow")
}

// ListsOf implements timeline.Repository.
func (r *Repository) ListsOf(ctx context.Context, ownerAccountID string) ([]apptimeline.List, error) {
	rows, err := r.db.reader().ListListsOfOwner(ctx, ownerAccountID)
	if err != nil {
		return nil, postgres.Wrap(err, "list lists")
	}
	out := make([]apptimeline.List, len(rows))
	for i, row := range rows {
		out[i] = apptimeline.List{ID: row.ID, OwnerAccountID: row.OwnerAccountID, Name: row.Name, CreatedAt: postgres.UTC(row.CreatedAt), MembersCount: int(row.MembersCount)}
	}
	return out, nil
}

// ListMembers implements timeline.Repository.
func (r *Repository) ListMembers(ctx context.Context, listID, after string, limit int) ([]string, error) {
	lim, err := postgres.ToInt32(limit, "page limit")
	if err != nil {
		return nil, err
	}
	ids, err := r.db.reader().ListListMembers(ctx, timelinegen.ListListMembersParams{ListID: listID, After: postgres.ToNullString(after), PageLimit: lim})
	return ids, postgres.Wrap(err, "list list members")
}

// ListIDsWithMember implements timeline.Repository.
func (r *Repository) ListIDsWithMember(ctx context.Context, ownerAccountID, memberAccountID string) ([]string, error) {
	ids, err := r.db.reader().ListListIDsWithMember(ctx, timelinegen.ListListIDsWithMemberParams{
		OwnerAccountID: ownerAccountID, MemberAccountID: memberAccountID,
	})
	return ids, postgres.Wrap(err, "list the lists with a member")
}

// AllListMembers implements timeline.Repository.
func (r *Repository) AllListMembers(ctx context.Context) ([]apptimeline.ListMember, error) {
	rows, err := r.db.reader().ListAllListMembers(ctx)
	if err != nil {
		return nil, postgres.Wrap(err, "list all list members")
	}
	out := make([]apptimeline.ListMember, len(rows))
	for i, row := range rows {
		out[i] = apptimeline.ListMember{
			ListID: row.ListID, MemberAccountID: row.MemberAccountID, OwnerAccountID: row.OwnerAccountID, AddedAt: postgres.UTC(row.AddedAt),
		}
	}
	return out, nil
}

// ListListEntries implements timeline.Repository.
func (r *Repository) ListListEntries(ctx context.Context, lq apptimeline.ListTimelineQuery) ([]apptimeline.Entry, error) {
	langs := languages(lq.Languages)
	limit, err := postgres.ToInt32(lq.Limit, "page limit")
	if err != nil {
		return nil, err
	}
	rows, err := r.db.reader().ListListEntries(ctx, timelinegen.ListListEntriesParams{
		ListID: lq.ListID, Viewer: lq.ViewerAccountID, Before: postgres.ToNullString(lq.Before), WindowFloor: postgres.ToNullString(lq.Floor), Now: lq.Now,
		AllLanguages: langs.all, LanguageHeads: langs.heads, LanguageBases: langs.bases, OtherLanguageRegions: langs.otherRegions, PageLimit: limit,
	})
	return entriesFrom(rows, err, "list list entries")
}
