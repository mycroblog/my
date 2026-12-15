// SPDX-License-Identifier: AGPL-3.0-only

package timelinetest

import (
	"context"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/timeline"
)

// timelineRepoAnyHome checks InAnyHome: an entry is in a home timeline by the follow of its author
// (of its booster, with boosts shown), by a followed hashtag, or as a direct message to a follower;
// a reply also needs a parent whose author the viewer follows; and the viewer's block or unexpired
// mute of the author, or of the boosted author, takes it out. It reads what its transaction wrote.
func timelineRepoAnyHome(t *testing.T, r *timelineRepo) {
	public := appcontent.VisibilityPublic
	viewer, other := r.local(), r.local()
	followed, quiet, stranger := r.remote(), r.remote(), r.remote()
	r.follow(t, viewer, followed, true)
	r.follow(t, viewer, quiet, false)
	tag, unfollowedTag := r.ids.NewID(), r.ids.NewID()
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		_, err := r.repo.InsertTagFollow(ctx, tx, apptimeline.TagFollow{AccountID: viewer.id, TagID: tag, FollowedAt: r.clock.Now()})
		return err
	})
	check := func(name, entryID string, want bool) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			got, err := r.repo.InAnyHome(ctx, tx, entryID, r.clock.Now())
			if err != nil {
				return err
			}
			if got != want {
				t.Errorf("InAnyHome(%s) = %v, want %v", name, got, want)
			}
			return nil
		})
	}

	followeds := r.post(t, followed, public, entryOpts{})
	strangers := r.post(t, stranger, public, entryOpts{})
	viewers := r.post(t, viewer, public, entryOpts{})
	check("a followed author's post", followeds.ID, true)
	check("a post of an author whose boosts are hidden", r.post(t, quiet, public, entryOpts{}).ID, true)
	check("a private post of a followed author", r.post(t, followed, appcontent.VisibilityPrivate, entryOpts{}).ID, true)
	check("an unfollowed author's post", strangers.ID, false)
	check("an unknown ID", r.ids.NewID(), false)

	// Replies, by the author of their parent.
	check("a reply to a followed author", r.post(t, quiet, public, entryOpts{parent: &followeds}).ID, true)
	check("a reply to its own author", r.post(t, followed, public, entryOpts{parent: &followeds}).ID, true)
	check("a reply to the viewer", r.post(t, followed, public, entryOpts{parent: &viewers}).ID, true)
	check("a reply to an account not followed", r.post(t, followed, public, entryOpts{parent: &strangers}).ID, false)
	orphan := r.post(t, followed, public, entryOpts{reply: true})
	check("a reply to an unknown parent", orphan.ID, false)
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return r.repo.SetReplyTargets(ctx, tx, followeds.StatusID, followed.id, []string{orphan.StatusID})
	})
	check("a reply whose parent arrived", orphan.ID, true)

	// Boosts, by the follow of the booster and its show_boosts.
	boost := r.boost(t, followed, strangers)
	check("a boost of a followed account", boost.ID, true)
	check("the post that it boosts", strangers.ID, false)
	check("a boost of an account whose boosts are hidden", r.boost(t, quiet, strangers).ID, false)
	check("a boost of an account not followed", r.boost(t, stranger, followeds).ID, false)

	// Followed hashtags.
	tagged := r.post(t, stranger, public, entryOpts{tags: []string{tag}})
	check("a post with a followed hashtag", tagged.ID, true)
	check("a post with another hashtag", r.post(t, stranger, public, entryOpts{tags: []string{unfollowedTag}}).ID, false)
	check("an unlisted post with a followed hashtag", r.post(t, stranger, appcontent.VisibilityUnlisted, entryOpts{tags: []string{tag}}).ID, false)

	// Direct posts, by their recipients.
	check("a direct post to a follower", r.post(t, followed, appcontent.VisibilityDirect, entryOpts{direct: []string{viewer.id}}).ID, true)
	check("a direct post to another account", r.post(t, followed, appcontent.VisibilityDirect, entryOpts{direct: []string{other.id}}).ID, false)

	// What the transaction has written counts before it commits.
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		err := r.repo.UpsertFollowEdge(ctx, tx, apptimeline.FollowEdge{FollowerAccountID: other.id, FolloweeAccountID: stranger.id, ShowBoosts: true})
		if err != nil {
			return err
		}
		if got, err := r.repo.InAnyHome(ctx, tx, strangers.ID, r.clock.Now()); err != nil || !got {
			t.Errorf("InAnyHome in the transaction of the follow = %v, %v; want true", got, err)
		}
		return r.repo.DeleteFollowEdge(ctx, tx, other.id, stranger.id)
	})
	check("the post after the unfollow", strangers.ID, false)

	// A mute counts until it expires, for posts, hashtags, and the boosts of the muted author.
	expires := r.clock.Now().Add(time.Hour)
	r.exclude(t, viewer, followed, timeline.ExcludedMute, &expires)
	r.exclude(t, viewer, stranger, timeline.ExcludedMute, &expires)
	check("a muted author's post", followeds.ID, false)
	check("a muted author's post with a followed hashtag", tagged.ID, false)
	r.follow(t, other, followed, true)
	check("a post that one of two followers mutes", followeds.ID, true)
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return r.repo.DeleteFollowEdge(ctx, tx, other.id, followed.id)
	})
	r.clock.Advance(time.Hour)
	check("a post after the mute expired", followeds.ID, true)
	check("a post with a followed hashtag after the mute expired", tagged.ID, true)
	r.exclude(t, viewer, stranger, timeline.ExcludedMute, nil)
	check("a boost of a muted author's post", boost.ID, false)

	for _, reason := range []timeline.ExclusionReason{timeline.ExcludedBlock, timeline.ExcludedBlockedBy} {
		author := r.remote()
		r.follow(t, viewer, author, true)
		p := r.post(t, author, public, entryOpts{})
		check("a post before the "+string(reason), p.ID, true)
		r.exclude(t, viewer, author, reason, nil)
		check("a post after the "+string(reason), p.ID, false)
	}
}
