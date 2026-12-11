// SPDX-License-Identifier: AGPL-3.0-only

package timeline

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/timeline"
)

// errEntryExists reports a second entry with one ID. Entry IDs are status and boost IDs, which
// their modules insert once, so it means that the projectors are registered twice.
var errEntryExists = errors.New("timeline: the feed entry already exists")

// RegisterProjectors registers the timeline module's synchronous projectors. They read only the events and the feed_* tables:
//   - feed_entries holds a post entry for each status that is not deleted, with the language of
//     its current revision and whether it has media and a link (a link of a URL of localHosts, the
//     hosts of this instance, does not count), and a boost entry for each live boost of such a
//     status, which has those of the status; a post that
//     replies to a status has the parent and its author while content links them
//     (StatusCreated.ReplyLink and LinkedReplies, StatusReleased.ReplyLink), and loses them with
//     the deletion of the parent;
//   - feed_direct_recipients holds the current mentions of each direct post, and
//     feed_conversation_participants and feed_conversations its parties by conversation, which
//     follow the merges of conversations (conversations.go);
//   - feed_tag_entries holds the current tags of each post, and tag_usage counts those of the
//     posts that CountsTagUsage (ADR-0092 §1);
//   - feed_follow_edges holds each active follow with its show_boosts preference, and the end of
//     a follow takes its followee out of every list of the follower (list_members);
//   - feed_exclusions holds both directions of each block in force and each mute;
//   - feed_domain_mutes holds each domain mute;
//   - feed_author_restrictions holds profile_view for each deleted account, local or remote,
//     whose entries disappear at once while the purge removes them later.
//
// Register them after the content projectors, so that a command that those reject (such as a
// concurrent boost of the same pair) never reaches them. RebuildProjections applies the same
// projectors to the events that the source modules replay, so updating incrementally and
// rebuilding agree.
func RegisterProjectors(r *uow.Projectors, repo Repository, moderated ModeratedEffects, localHosts []string) {
	r.Register(appcontent.EventStatusCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.StatusCreated)
		s, rev := ev.Status, ev.Revision
		domain, err := domainOf(s.IsLocal, s.URI)
		if err != nil {
			return err
		}
		er := entryRevision(rev.Language, rev.Seq, len(rev.Attachments), appcontent.FirstExternalLink(rev, localHosts))
		entry := Entry{
			ID: s.ID, Kind: timeline.KindPost, StatusID: s.ID,
			AuthorAccountID: s.AuthorAccountID, AuthorDomain: domain,
			OriginalAuthorAccountID: s.AuthorAccountID, OriginalAuthorDomain: domain,
			Visibility: s.Visibility, IsLocal: s.IsLocal, Language: er.Language, RevisionSeq: er.Seq,
			IsReply: s.InReplyToURI != "", HasMedia: er.HasMedia, HasLink: er.HasLink,
		}
		if l := ev.ReplyLink; l != nil {
			entry.InReplyToStatusID, entry.InReplyToAccountID = l.ParentStatusID, l.ParentAuthorAccountID
		}
		if err := insertEntry(ctx, tx, repo, entry); err != nil {
			return err
		}
		if len(ev.LinkedReplies) > 0 {
			replies := make([]string, len(ev.LinkedReplies))
			for i, l := range ev.LinkedReplies {
				replies[i] = l.StatusID
			}
			if err := repo.SetReplyTargets(ctx, tx, s.ID, s.AuthorAccountID, replies); err != nil {
				return err
			}
		}
		if err := projectFirstRevision(ctx, tx, repo, entry, rev.MentionedAccountIDs, rev.TagIDs, rev.RevisedAt); err != nil {
			return err
		}
		if s.Visibility != appcontent.VisibilityDirect || ev.ConversationID == "" {
			return nil
		}
		return repo.AddConversationEntry(ctx, tx, ev.ConversationID, s.ID, directParties(s.AuthorAccountID, rev.MentionedAccountIDs))
	})
	r.Register(appcontent.EventStatusRevised, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		rev := e.(appcontent.StatusRevised).Revision
		entry, err := repo.Entry(ctx, tx, rev.StatusID)
		if errors.Is(err, ErrNotFound) {
			return nil // the status is deleted
		}
		if err != nil || rev.Seq <= entry.RevisionSeq {
			return err
		}
		if err := repo.UpdateRevision(ctx, tx, rev.StatusID, entryRevision(rev.Language, rev.Seq, len(rev.Attachments), appcontent.FirstExternalLink(rev, localHosts))); err != nil {
			return err
		}
		if err := projectRevision(ctx, tx, repo, entry, rev.MentionedAccountIDs, rev.TagIDs, rev.RevisedAt); err != nil {
			return err
		}
		if entry.Visibility != appcontent.VisibilityDirect {
			return nil
		}
		return repo.ReplaceConversationEntryParties(ctx, tx, entry.ID, directParties(entry.AuthorAccountID, rev.MentionedAccountIDs))
	})
	r.Register(appcontent.EventStatusDeleted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		st := e.(appcontent.StatusDeleted).Status
		if err := repo.DeleteStatusEntries(ctx, tx, st.ID); err != nil {
			return err
		}
		// The replies to it lose their parent, as content unlinks them.
		if err := repo.ClearReplyTargetsTo(ctx, tx, []string{st.ID}); err != nil {
			return err
		}
		if st.Visibility != appcontent.VisibilityDirect {
			return nil
		}
		return repo.DeleteConversationEntries(ctx, tx, []string{st.ID})
	})
	r.Register(appcontent.EventStatusesDeleted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ds := e.(appcontent.StatusesDeleted).Deletions
		ids := make([]string, len(ds))
		var direct []string
		for i, d := range ds {
			ids[i] = d.Status.ID
			if d.Status.Visibility == appcontent.VisibilityDirect {
				direct = append(direct, d.Status.ID)
			}
		}
		if err := repo.DeleteStatusEntriesOf(ctx, tx, ids); err != nil {
			return err
		}
		if err := repo.ClearReplyTargetsTo(ctx, tx, ids); err != nil {
			return err
		}
		if len(direct) == 0 {
			return nil
		}
		return repo.DeleteConversationEntries(ctx, tx, direct)
	})
	// The release of a held reply links it to its parent (ADR-0155 §6).
	r.Register(appcontent.EventStatusReleased, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.StatusReleased)
		if ev.ReplyLink == nil {
			return nil
		}
		return repo.SetReplyTargets(ctx, tx, ev.ReplyLink.ParentStatusID, ev.ReplyLink.ParentAuthorAccountID, []string{ev.Status.ID})
	})
	registerConversationProjectors(r, repo)
	r.Register(appcontent.EventBoosted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.Boosted)
		b := ev.Boost
		post, err := repo.Entry(ctx, tx, b.StatusID)
		if errors.Is(err, ErrNotFound) {
			return nil // the status is deleted
		}
		if err != nil {
			return err
		}
		domain, err := domainOf(b.IsLocal, b.URI)
		if err != nil {
			return err
		}
		return insertEntry(ctx, tx, repo, Entry{
			ID: b.ID, Kind: timeline.KindBoost, StatusID: b.StatusID,
			AuthorAccountID: b.BoosterAccountID, AuthorDomain: domain,
			OriginalAuthorAccountID: post.OriginalAuthorAccountID, OriginalAuthorDomain: post.OriginalAuthorDomain,
			Visibility: b.Visibility, IsLocal: b.IsLocal, Language: post.Language, RevisionSeq: post.RevisionSeq,
			HasMedia: post.HasMedia, HasLink: post.HasLink,
		})
	})
	r.Register(appcontent.EventBoostRetracted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return repo.DeleteEntry(ctx, tx, e.(appcontent.BoostRetracted).Boost.ID)
	})

	r.Register(appgraph.EventFollowed, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.Followed)
		return repo.UpsertFollowEdge(ctx, tx, FollowEdge{
			FollowerAccountID: ev.Follow.FollowerAccountID, FolloweeAccountID: ev.Follow.FolloweeAccountID, ShowBoosts: ev.Preferences.ShowBoosts,
		})
	})
	r.Register(appgraph.EventFollowsCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		var es []FollowEdge
		for _, f := range e.(appgraph.FollowsCreated).Followed {
			es = append(es, FollowEdge{FollowerAccountID: f.Follow.FollowerAccountID, FolloweeAccountID: f.Follow.FolloweeAccountID, ShowBoosts: f.Preferences.ShowBoosts})
		}
		return repo.UpsertFollowEdges(ctx, tx, es)
	})
	r.Register(appgraph.EventFollowAccepted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.FollowAccepted)
		return repo.UpsertFollowEdge(ctx, tx, FollowEdge{
			FollowerAccountID: ev.Follow.FollowerAccountID, FolloweeAccountID: ev.Follow.FolloweeAccountID, ShowBoosts: ev.Preferences.ShowBoosts,
		})
	})
	r.Register(appgraph.EventFollowTerminated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.FollowTerminated)
		if !ev.WasActive() {
			return nil
		}
		// The followee leaves every list of the follower with the follow, whatever ended it, and
		// a new follow does not bring it back (ADR-0013 §11).
		if err := repo.DeleteListMembersOfFollow(ctx, tx, ev.Follow.FollowerAccountID, ev.Follow.FolloweeAccountID); err != nil {
			return err
		}
		return repo.DeleteFollowEdge(ctx, tx, ev.Follow.FollowerAccountID, ev.Follow.FolloweeAccountID)
	})
	r.Register(appgraph.EventFollowsTerminated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		var followers, followees []string
		for _, t := range e.(appgraph.FollowsTerminated).Terminations {
			if t.WasActive() {
				followers, followees = append(followers, t.Follow.FollowerAccountID), append(followees, t.Follow.FolloweeAccountID)
			}
		}
		if err := repo.DeleteListMembersOfFollows(ctx, tx, followers, followees); err != nil {
			return err
		}
		return repo.DeleteFollowEdges(ctx, tx, followers, followees)
	})
	r.Register(appgraph.EventFollowPreferencesChanged, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.FollowPreferencesChanged)
		if !ev.Active() {
			return nil
		}
		return repo.UpsertFollowEdge(ctx, tx, FollowEdge{
			FollowerAccountID: ev.Follow.FollowerAccountID, FolloweeAccountID: ev.Follow.FolloweeAccountID, ShowBoosts: ev.Preferences.ShowBoosts,
		})
	})
	r.Register(appgraph.EventBlocked, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		b := e.(appgraph.Blocked).Block
		for _, x := range blockExclusions(b.BlockerAccountID, b.BlockedAccountID) {
			if err := repo.UpsertExclusion(ctx, tx, x); err != nil {
				return err
			}
		}
		return nil
	})
	r.Register(appgraph.EventUnblocked, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		b := e.(appgraph.Unblocked).Block
		for _, x := range blockExclusions(b.BlockerAccountID, b.BlockedAccountID) {
			if err := repo.DeleteExclusion(ctx, tx, x.ViewerAccountID, x.TargetAccountID, x.Reason); err != nil {
				return err
			}
		}
		return nil
	})
	r.Register(appgraph.EventMuted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		m := e.(appgraph.Muted).Mute
		return repo.UpsertExclusion(ctx, tx, Exclusion{
			ViewerAccountID: m.AccountID, TargetAccountID: m.TargetAccountID, Reason: timeline.ExcludedMute, ExpiresAt: m.ExpiresAt,
		})
	})
	r.Register(appgraph.EventBlocksCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		var xs []Exclusion
		for _, b := range e.(appgraph.BlocksCreated).Blocks {
			xs = append(xs, blockExclusions(b.Block.BlockerAccountID, b.Block.BlockedAccountID)...)
		}
		return repo.UpsertExclusions(ctx, tx, xs)
	})
	r.Register(appgraph.EventMutesCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		var xs []Exclusion
		for _, mu := range e.(appgraph.MutesCreated).Mutes {
			m := mu.Mute
			xs = append(xs, Exclusion{ViewerAccountID: m.AccountID, TargetAccountID: m.TargetAccountID, Reason: timeline.ExcludedMute, ExpiresAt: m.ExpiresAt})
		}
		return repo.UpsertExclusions(ctx, tx, xs)
	})
	r.Register(appgraph.EventUnmuted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.Unmuted)
		return repo.DeleteExclusion(ctx, tx, ev.AccountID, ev.TargetAccountID, timeline.ExcludedMute)
	})
	r.Register(appgraph.EventDomainMuted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		m := e.(appgraph.DomainMuted).Mute
		return repo.InsertDomainMute(ctx, tx, DomainMute{ViewerAccountID: m.AccountID, Domain: m.Domain})
	})
	r.Register(appgraph.EventDomainUnmuted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.DomainUnmuted)
		return repo.DeleteDomainMute(ctx, tx, ev.AccountID, ev.Domain)
	})

	registerLifecycleProjector(r, repo, moderated)
}

// registerLifecycleProjector registers the projector of the lifecycle of accounts:
// feed_author_restrictions holds profile_view for each deleted or deactivated account, and a
// reactivation puts back what moderation has in effect (ADR-0089 §15), so a suspension goes on.
func registerLifecycleProjector(r *uow.Projectors, repo Repository, moderated ModeratedEffects) {
	r.Register(appaccount.EventLifecycleEventRecorded, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appaccount.LifecycleEventRecorded)
		id := ev.Event.AccountID
		switch {
		case ev.Deletes(), ev.Deactivates():
			// A deletion's restriction has no end of its own, and a
			// deactivation lasts until the reactivation.
			return repo.UpsertAuthorRestriction(ctx, tx, AuthorRestriction{AccountID: id, Restriction: timeline.RestrictProfileView})
		case ev.Reactivates(), ev.RestoresRemoteActor():
			var effects []appmoderation.Effect
			if moderated != nil {
				var err error
				if effects, err = moderated.AccountEffectsTx(ctx, tx, id); err != nil {
					return err
				}
			}
			return replaceRestrictions(effects, func(r timeline.Restriction, until *time.Time) error {
				return repo.UpsertAuthorRestriction(ctx, tx, AuthorRestriction{AccountID: id, Restriction: r, EffectiveUntil: until})
			}, func(r timeline.Restriction) error {
				return repo.DeleteAuthorRestriction(ctx, tx, id, r)
			})
		}
		return nil
	})
}

func insertEntry(ctx context.Context, tx uow.Tx, repo Repository, e Entry) error {
	inserted, err := repo.InsertEntry(ctx, tx, e)
	if err != nil {
		return err
	}
	if !inserted {
		return fmt.Errorf("feed entry %s: %w", e.ID, errEntryExists)
	}
	return nil
}

// projectRevision makes the mentions and tags of a post's current revision, from revisedAt, its
// direct recipients (for a direct post) and its tags.
func projectRevision(ctx context.Context, tx uow.Tx, repo Repository, post Entry, mentions, tags []string, revisedAt time.Time) error {
	if post.Visibility == appcontent.VisibilityDirect {
		if err := repo.ReplaceDirectRecipients(ctx, tx, post.ID, mentions); err != nil {
			return err
		}
	}
	return repo.ReplaceTags(ctx, tx, post, tags, revisedAt)
}

// projectFirstRevision is projectRevision of a new post, which has no direct recipients and no
// tags yet.
func projectFirstRevision(ctx context.Context, tx uow.Tx, repo Repository, post Entry, mentions, tags []string, revisedAt time.Time) error {
	if post.Visibility == appcontent.VisibilityDirect {
		if err := repo.InsertDirectRecipients(ctx, tx, post.ID, mentions); err != nil {
			return err
		}
	}
	return repo.InsertTags(ctx, tx, post, tags, revisedAt)
}

// blockExclusions are the exclusions of a block: the blocker excludes the blocked account, and
// the blocked account excludes the blocker.
func blockExclusions(blocker, blocked string) []Exclusion {
	return []Exclusion{
		{ViewerAccountID: blocker, TargetAccountID: blocked, Reason: timeline.ExcludedBlock},
		{ViewerAccountID: blocked, TargetAccountID: blocker, Reason: timeline.ExcludedBlockedBy},
	}
}

// domainOf returns the domain of the account behind a status or boost: "" for a local one, the
// lowercased host of its URI for a remote one.
func domainOf(isLocal bool, uri string) (string, error) {
	if isLocal {
		return "", nil
	}
	u, err := url.Parse(uri)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("timeline: remote object %q has no host", uri)
	}
	return strings.ToLower(u.Hostname()), nil
}

// entryRevision returns what a revision gives the entries of its status, from its language, its
// seq, its count of attachments, and its first link not of a URL of this instance ("" for none).
func entryRevision(lang string, seq, attachments int, link string) EntryRevision {
	return EntryRevision{Language: language(lang), Seq: seq, HasMedia: attachments > 0, HasLink: link != ""}
}

func language(lang string) string {
	if lang == "" {
		return timeline.UndeterminedLanguage
	}
	return lang
}

// Source replays events of another module inside tx through emit, for RebuildProjections.
type Source func(ctx context.Context, tx uow.Tx, emit func(uow.Event) error) error

// ContentSource replays the statuses and boosts of the content module (appcontent.ReplayEvents).
func ContentSource(statuses appcontent.Repository, interactions appcontent.InteractionRepository) Source {
	return func(ctx context.Context, tx uow.Tx, emit func(uow.Event) error) error {
		return appcontent.ReplayEvents(ctx, tx, statuses, interactions, emit)
	}
}

// AccountSource replays the deletions and the deactivations in force of accounts of the account
// module (appaccount.ReplayLifecycle).
func AccountSource(repo appaccount.Repository) Source {
	return func(ctx context.Context, tx uow.Tx, emit func(uow.Event) error) error {
		return appaccount.ReplayLifecycle(ctx, tx, repo, emit)
	}
}

// ModerationSource replays the restrictions in effect at the time of clock of the moderation
// module (appmoderation.ReplayEvents).
func ModerationSource(repo appmoderation.Repository, clock kernel.Clock) Source {
	return func(ctx context.Context, tx uow.Tx, emit func(uow.Event) error) error {
		return appmoderation.ReplayEvents(ctx, tx, repo, kernel.Normalize(clock.Now()), emit)
	}
}

// GraphSource replays the follows, blocks, and mutes of the graph module (appgraph.ReplayEvents).
func GraphSource(repo appgraph.Repository) Source {
	return func(ctx context.Context, tx uow.Tx, emit func(uow.Event) error) error {
		return appgraph.ReplayEvents(ctx, tx, repo, emit)
	}
}

// RebuildProjections empties the projections of Projection and derives them again, in one
// transaction, by applying this module's projectors (with localHosts, as RegisterProjectors) to
// the events that sources replay, whose writes a replayBatch gathers.
// The restrictions are left alone: RebuildRestrictions derives them. The lists
// are not projections and stay, but a member whose follow the rebuilt feed_follow_edges no longer
// holds leaves them, as the end of the follow would have taken it out; so a rebuild of the
// projection service shadows list_members with the projection's tables.
func RebuildProjections(ctx context.Context, u uow.UnitOfWork, repo Repository, localHosts []string, sources ...Source) error {
	err := u.Tx(ctx, func(tx uow.Tx) error {
		// The projectors write through a batch, a few statements for many rows (ADR-0172 §4).
		batch := newReplayBatch(repo)
		projectors := &uow.Projectors{}
		RegisterProjectors(projectors, batch, nil, localHosts)
		if err := repo.DeleteProjection(ctx, tx); err != nil {
			return err
		}
		for _, src := range sources {
			if err := src(ctx, tx, func(e uow.Event) error { return projectors.Project(ctx, tx, e) }); err != nil {
				return err
			}
		}
		return batch.DeleteListMembersWithoutFollow(ctx, tx)
	})
	if err != nil {
		return fmt.Errorf("rebuild the feed projections: %w", err)
	}
	return nil
}
