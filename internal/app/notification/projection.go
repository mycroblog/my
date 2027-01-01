// SPDX-License-Identifier: AGPL-3.0-only

package notification

import (
	"context"
	"fmt"
	"slices"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	apphook "github.com/mycroblog/my/internal/app/hook"
	"github.com/mycroblog/my/internal/app/kernel"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/notification"
)

// Accounts is the part of the account module's public API that the projectors read: whether a
// recipient is a local account, and the domain of a source. Only local accounts receive
// notifications here; remote ones are notified by their own servers. *appaccount.Service
// implements it.
type Accounts interface {
	IsLocal(ctx context.Context, tx uow.Tx, accountID string) (bool, error)
	// DomainOf returns the domain of a remote account, "" for a local or unknown one.
	DomainOf(ctx context.Context, tx uow.Tx, accountID string) (string, error)
	// DeactivatedTx reports whether a local account's owner deactivated it: nothing reaches it
	// until it comes back, and what it missed is not delivered then (ADR-0089 §16).
	DeactivatedTx(ctx context.Context, tx uow.Tx, id string) (bool, error)
}

// Relationships is the part of the graph module's public API that the projectors read: whether
// a block between the recipient and the source, or the recipient's mute of the source with
// hide_notifications, keeps the notification from being created, whether a block alone does, for
// a notification that passes a mute (Notification.PassesMute), and whether the recipient follows
// the source. *appgraph.Service implements it.
type Relationships interface {
	HidesNotifications(ctx context.Context, tx uow.Tx, recipientID, sourceID string) (bool, error)
	BlockedEitherWay(ctx context.Context, tx uow.Tx, a, b string) (bool, error)
	Follows(ctx context.Context, tx uow.Tx, followerID, followeeID string) (bool, error)
}

// ReachPolicy is the part of the moderation module's public API that the projectors read:
// whether the source's restrictions, its own and its domain's, include unsolicited_reach, so
// that it notifies only the accounts that follow it.
// *appmoderation.AccountPolicy implements it.
type ReachPolicy interface {
	UnsolicitedReachRestrictedTx(ctx context.Context, tx uow.Tx, accountID string) (bool, error)
}

// ProjectorDeps are the ports the notification projectors use.
type ProjectorDeps struct {
	Repository    Repository
	Accounts      Accounts
	Relationships Relationships
	// Reach keeps the notifications of a source with unsolicited_reach from the recipients
	// that do not follow it; nil restricts no source.
	Reach ReachPolicy
	// Conversations reads the conversations of the statuses that the thread mutes are checked
	// against (ADR-0158 §8); nil mutes no thread.
	Conversations Conversations
	// Ages and Mentions read the facts of the conditions new_account and
	// unsolicited_private_mention of the notification policy (ADR-0158 §6); nil meets neither.
	Ages     AccountAges
	Mentions PrivateMentions
	IDs      kernel.IDGenerator
	// Clock tells how old a fetched post is.
	Clock kernel.Clock
	// Push enqueues the Web Push messages of the new notifications; nil pushes none.
	Push *Pusher
	// Email enqueues the emails of the new notifications whose recipients get them by email;
	// nil emails none.
	Email *EmailScheduler
	// PostJobs enqueues JobNotifyPostSubscribers for the new posts of the accounts with
	// subscribers (ADR-0086 §15); nil notifies no subscriber.
	PostJobs queue.Outbox
}

// RegisterProjectors registers the synchronous projectors that create notifications from the
// graph, content, and moderation events, in the transaction of the command that emits them:
//
//   - graph.followed: follow, to the followee.
//   - graph.follow_requested: follow_request, to the followee.
//   - graph.follow_accepted: follow_accepted, to the follower.
//   - content.status_created and content.status_revised: mention, to each account the revision
//     mentions; an edit notifies only the accounts it newly mentions. A post that was fetched, and
//     not delivered, notifies only within fetchedMentionFor of its publication (ADR-0006 §11).
//   - content.boosted: boost, to the status's author.
//   - content.favourited: favourite, to the status's author.
//   - content.reacted: reaction, to the status's author, with the reaction's emoji. Its dedupe
//     key is per emoji (notification.ReactionKey), so a reaction with another emoji notifies
//     again (ADR-0051 §10).
//   - content.poll_closed: poll_closed, to the author of the poll without a source, and to each
//     account that voted in it from the author, once per poll (notification.PollClosedKey).
//   - moderation.report_resolved: report_resolved, to the reporter when the reporter is a local
//     account. It comes from the instance and has no source account. Its dedupe key is the
//     report's (notification.ReportResolvedKey), so only the first resolution notifies: a
//     report reopened and resolved again does not notify again.
//   - moderation.account_action_issued: moderation_notice, to the account the action is on when
//     the action notifies it. It comes from the instance and has no source account.
//   - moderation.relationships_severed: relationships_severed, to the local account that lost
//     follows to a suspension, once per severance (notification.RelationshipsSeveredKey). It
//     comes from the instance and has no source account.
//   - graph.follow_migrated: account_moved, to the local follower of an account that moved, from
//     that account, with what became of the follow (ADR-0089), once per move
//     (notification.AccountMovedKey). The follower may no longer follow the moved account, so a
//     limit on it does not keep the notification back.
//   - moderation.appeal_decided: appeal_decided, to the account that appealed. It comes from
//     the instance and has no source account; its dedupe key is the appeal's
//     (notification.AppealDecidedKey).
//   - content.auto_delete_limit_noticed: auto_delete_limit, to the account that the server maximum
//     of the automatic deletion newly binds (ADR-0151 §7), once per notice
//     (notification.AutoDeleteLimitKey). It comes from the instance and has no source account.
//   - content.draft_schedule_failed: scheduled_status_failed, to the author of a scheduled post
//     that could not be published (ADR-0156 §8), once per schedule
//     (notification.ScheduledStatusFailedKey). It comes from the instance and has no source account.
//   - hook.appeal_decided: hook_appeal_decided, to the author who appealed a post that local.status
//     refused, upheld or overturned (ADR-0147 §9). It comes from the instance and has no source
//     account; its dedupe key is the appeal's (notification.HookAppealDecidedKey).
//   - content.custom_emoji_request_recorded of an approval or a rejection:
//     custom_emoji_request_decided, to the requester's local account (ADR-0070 §9). It comes from
//     the instance and has no source account; its dedupe key is the request's
//     (notification.CustomEmojiRequestDecidedKey). A withdrawal and a lapse notify nobody.
//
// A notification goes only to a local recipient other than its source, and not to a deactivated
// recipient (ADR-0089 §16), or when either blocks the other, the recipient mutes the source with hide_notifications or mutes its domain
// (FR-304; a notification that passes a mute reaches one who mutes the source, ADR-0161 §18), the source has unsolicited_reach (a limit on it or its domain) and the recipient
// does not follow it, the recipient mutes the conversation of the status of a
// notification.ThreadMuted type (the quoted status for a quote; ADR-0158 §8), or the recipient
// turned the type's group off in the app (FR-210). Each notification
// has a dedupe key unique per recipient (notification.FollowKey, MentionKey, InteractionKey,
// ModerationNoticeKey),
// so projecting an event again, or a repeated boost or favourite, creates nothing more. Then the
// recipient's notification policy (ADR-0158, notification.Classify) accepts, filters, or drops a
// notification of the types it applies to: a dropped one is not created, and a filtered one waits
// in its source's request and is delivered nowhere. Each new accepted notification enqueues its
// Web Push messages through d.Push, and its email through d.Email when the recipient gets its group
// by email, in the same transaction.
//
// The exclusion projectors keep notification_exclusions, which the list and the unread count
// apply at read time, so that a later block or mute also hides the notifications that came
// before it (a mute, none with Notification.PassesMute):
//
//   - graph.blocked: block from the blocker to the blocked account, and blocked_by back.
//   - graph.unblocked: deletes both.
//   - graph.muted: mute from the account to the target with the mute's expiry when the mute
//     hides notifications; deletes it otherwise.
//   - graph.unmuted: deletes the mute.
//   - graph.domain_muted: a domain exclusion of the domain, which hides the notifications whose
//     source_domain is the domain or one of its subdomains.
//   - graph.domain_unmuted: deletes it.
//
// The projector of content.status_deleted records the status in notification_deleted_statuses
// when a notification is about it, which the list and the unread count also apply, so that the
// mention, boost, and favourite notifications about a deleted status no longer appear. A
// deleted status gets no notifications later, so one without them needs no row. Notifications
// are events and stay until the erasure job deletes them.
//
// The projector of content.conversation_merged moves the thread mutes of the merged conversation
// to the one it was merged into (registerThreadMuteProjector).
//
// The subscription projectors (registerSubscriptionProjectors) keep the subscriptions to new
// posts in step with the follows and blocks, and enqueue the status notifications of a new post.
//
// Register them after the graph, content, and moderation projectors.
func RegisterProjectors(r *uow.Projectors, d ProjectorDeps) {
	p := &projector{d: d}
	registerSubscriptionProjectors(r, d)
	registerAutoDeleteProjector(r, p)
	registerScheduledStatusProjector(r, p)
	r.Register(appgraph.EventFollowed, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.Followed)
		f := ev.Follow
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: f.FolloweeAccountID, SourceAccountID: f.FollowerAccountID, Type: notification.TypeFollow,
			DedupeKey: notification.FollowKey(notification.TypeFollow, f.ID), CreatedAt: ev.Acceptance.AcceptedAt,
		})
	})
	r.Register(appgraph.EventFollowRequested, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		f := e.(appgraph.FollowRequested).Follow
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: f.FolloweeAccountID, SourceAccountID: f.FollowerAccountID, Type: notification.TypeFollowRequest,
			DedupeKey: notification.FollowKey(notification.TypeFollowRequest, f.ID), CreatedAt: f.RequestedAt,
		})
	})
	r.Register(appgraph.EventFollowsCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.FollowsCreated)
		// As the projectors of Followed and FollowRequested notify each followee, grouped by
		// followee and type.
		groups := map[[2]string][]notification.Notification{}
		var keys [][2]string
		add := func(n notification.Notification) {
			k := [2]string{n.RecipientAccountID, string(n.Type)}
			if _, ok := groups[k]; !ok {
				keys = append(keys, k)
			}
			groups[k] = append(groups[k], n)
		}
		for _, f := range ev.Followed {
			add(notification.Notification{
				RecipientAccountID: f.Follow.FolloweeAccountID, SourceAccountID: f.Follow.FollowerAccountID, Type: notification.TypeFollow,
				DedupeKey: notification.FollowKey(notification.TypeFollow, f.Follow.ID), CreatedAt: f.Acceptance.AcceptedAt,
			})
		}
		for _, f := range ev.Requested {
			add(notification.Notification{
				RecipientAccountID: f.Follow.FolloweeAccountID, SourceAccountID: f.Follow.FollowerAccountID, Type: notification.TypeFollowRequest,
				DedupeKey: notification.FollowKey(notification.TypeFollowRequest, f.Follow.ID), CreatedAt: f.Follow.RequestedAt,
			})
		}
		for _, k := range keys {
			if err := p.notifyFromMany(ctx, tx, groups[k]); err != nil {
				return err
			}
		}
		return nil
	})
	r.Register(appgraph.EventFollowAccepted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.FollowAccepted)
		f := ev.Follow
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: f.FollowerAccountID, SourceAccountID: f.FolloweeAccountID, Type: notification.TypeFollowAccepted,
			DedupeKey: notification.FollowKey(notification.TypeFollowAccepted, f.ID), CreatedAt: ev.Acceptance.AcceptedAt,
		})
	})
	registerExclusionProjectors(r, d.Repository)
	registerThreadMuteProjector(r, d.Repository)
	// A reply held out of its thread mentions no one (ADR-0155 §6).
	r.Register(appcontent.EventStatusCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.StatusCreated)
		if ev.HeldReply || p.pastFetched(ev.Status, ev.Revision) {
			return nil
		}
		return p.mentions(ctx, tx, ev.Status.ID, ev.Status.AuthorAccountID, ev.Revision.MentionedAccountIDs, ev.Revision.RevisedAt)
	})
	r.Register(appcontent.EventStatusRevised, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.StatusRevised)
		if ev.HeldReply || p.pastFetched(ev.Status, ev.Revision) {
			return nil
		}
		return p.mentions(ctx, tx, ev.Status.ID, ev.Status.AuthorAccountID, ev.Revision.MentionedAccountIDs, ev.Revision.RevisedAt)
	})
	// A post of the board of an event mentions only the accounts that read the board (ADR-0161
	// §17), which the event names.
	r.Register(appcontent.EventBoardStatusPosted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.BoardStatusPosted)
		return p.mentions(ctx, tx, ev.Status.ID, ev.Status.AuthorAccountID, ev.MentionedReaderIDs, ev.Revision.RevisedAt)
	})
	r.Register(appcontent.EventBoardStatusRevised, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.BoardStatusRevised)
		return p.mentions(ctx, tx, ev.Status.ID, ev.Status.AuthorAccountID, ev.MentionedReaderIDs, ev.Revision.RevisedAt)
	})
	// An approved reply mentions its accounts when it is released into its thread.
	r.Register(appcontent.EventStatusReleased, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.StatusReleased)
		return p.mentions(ctx, tx, ev.Status.ID, ev.Status.AuthorAccountID, ev.Revision.MentionedAccountIDs, ev.Revision.RevisedAt)
	})
	r.Register(appcontent.EventInteractionRequested, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.InteractionRequested)
		return p.interactionRequested(ctx, tx, ev)
	})
	r.Register(appcontent.EventInteractionAnswered, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.InteractionAnswered)
		return p.interactionAnswered(ctx, tx, ev)
	})
	registerDeletedStatusProjector(r, d.Repository)
	r.Register(appcontent.EventBoosted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.Boosted)
		return p.interaction(ctx, tx, notification.TypeBoost, ev.Status, ev.Boost.BoosterAccountID, ev.Boost.BoostedAt)
	})
	r.Register(appcontent.EventFavourited, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.Favourited)
		return p.interaction(ctx, tx, notification.TypeFavourite, ev.Status, ev.Favourite.AccountID, ev.Favourite.CreatedAt)
	})
	r.Register(appcontent.EventReacted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.Reacted)
		re, st := ev.Reaction, ev.Status
		if !st.IsLocal {
			return nil // a remote author is notified by its own server
		}
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: st.AuthorAccountID, SourceAccountID: re.AccountID, Type: notification.TypeReaction, StatusID: st.ID,
			ReactionEmoji: re.Emoji.Unicode, ReactionCustomEmojiID: re.Emoji.CustomEmojiID,
			DedupeKey: notification.ReactionKey(st.ID, re.AccountID, re.Emoji.Key()), CreatedAt: re.CreatedAt,
		})
	})
	// A quote of a local status notifies its author once the quote is shown: a legacy one when
	// it is recorded, an FEP-044f one when it is approved (ADR-0069 §5).
	r.Register(appcontent.EventQuoteRecorded, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.QuoteRecorded)
		if ev.Quote.Form != appcontent.QuoteFormLegacy {
			return nil
		}
		return p.quote(ctx, tx, ev.Status, ev.Quoted, ev.RecordedAt)
	})
	r.Register(appcontent.EventQuoteChanged, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.QuoteChanged)
		if ev.Event.Kind != appcontent.QuoteEventAccepted {
			return nil
		}
		return p.quote(ctx, tx, ev.Status, ev.Quoted, ev.Event.OccurredAt)
	})
	r.Register(appcontent.EventPollClosed, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.PollClosed)
		return p.pollClosed(ctx, tx, ev)
	})
	r.Register(appmoderation.EventReportResolved, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appmoderation.ReportResolved)
		// The reporter of a report that a hook filed is the instance actor, whom nobody reads
		// notifications for (ADR-0147 §7).
		if ev.Report.HookOrigin != nil {
			return nil
		}
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: ev.Report.ReporterAccountID, Type: notification.TypeReportResolved, ReportID: ev.Report.ID,
			DedupeKey: notification.ReportResolvedKey(ev.Report.ID), CreatedAt: ev.Resolution.ResolvedAt,
		})
	})
	r.Register(appmoderation.EventAccountActionIssued, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		a := e.(appmoderation.AccountActionIssued).Action
		if !a.NotifyTarget {
			return nil
		}
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: a.TargetAccountID, Type: notification.TypeModerationNotice, ModerationActionID: a.ID,
			DedupeKey: notification.ModerationNoticeKey(a.ID), CreatedAt: a.IssuedAt,
		})
	})
	r.Register(appgraph.EventFollowMigrated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.FollowMigrated)
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: ev.AccountID, SourceAccountID: ev.SourceAccountID, Type: notification.TypeAccountMoved,
			AccountMoveID: ev.MoveID, AccountMoveOutcome: notification.MoveOutcome(ev.Outcome),
			DedupeKey: notification.AccountMovedKey(ev.MoveID), CreatedAt: ev.At,
		})
	})
	r.Register(appgraph.EventFollowsMigrated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		// As the projector of FollowMigrated notifies each follower, with one notifyAll per
		// outcome, the notifications of one outcome differing only by their recipient.
		byOutcome := map[appgraph.MigrationOutcome][]string{}
		var outcomes []appgraph.MigrationOutcome
		var first appgraph.FollowMigrated
		for i, m := range e.(appgraph.FollowsMigrated).Migrations {
			if i == 0 {
				first = m
			}
			if _, ok := byOutcome[m.Outcome]; !ok {
				outcomes = append(outcomes, m.Outcome)
			}
			byOutcome[m.Outcome] = append(byOutcome[m.Outcome], m.AccountID)
		}
		for _, o := range outcomes {
			n := notification.Notification{
				SourceAccountID: first.SourceAccountID, Type: notification.TypeAccountMoved,
				AccountMoveID: first.MoveID, AccountMoveOutcome: notification.MoveOutcome(o),
				DedupeKey: notification.AccountMovedKey(first.MoveID), CreatedAt: first.At,
			}
			if err := p.notifyAll(ctx, tx, n, byOutcome[o]); err != nil {
				return err
			}
		}
		return nil
	})
	r.Register(appmoderation.EventRelationshipsSevered, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		sv := e.(appmoderation.RelationshipsSevered).Severance
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: sv.AccountID, Type: notification.TypeRelationshipsSevered, SeveranceID: sv.ID,
			DedupeKey: notification.RelationshipsSeveredKey(sv.ID), CreatedAt: sv.OccurredAt,
		})
	})
	r.Register(appmoderation.EventManyRelationshipsSevered, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		svs := e.(appmoderation.ManyRelationshipsSevered).Severances
		ns := make([]notification.Notification, len(svs))
		for i, sv := range svs {
			ns[i] = notification.Notification{
				RecipientAccountID: sv.AccountID, Type: notification.TypeRelationshipsSevered, SeveranceID: sv.ID,
				DedupeKey: notification.RelationshipsSeveredKey(sv.ID), CreatedAt: sv.OccurredAt,
			}
		}
		return p.notifyEach(ctx, tx, ns)
	})
	r.Register(appmoderation.EventAppealDecided, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appmoderation.AppealDecided)
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: ev.Appeal.AccountID, Type: notification.TypeAppealDecided, AppealID: ev.Appeal.ID,
			DedupeKey: notification.AppealDecidedKey(ev.Appeal.ID), CreatedAt: ev.Decision.DecidedAt,
		})
	})
	r.Register(apphook.EventAppealDecided, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(apphook.AppealDecided)
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: ev.Appeal.AccountID, Type: notification.TypeHookAppealDecided, HookAppealID: ev.Appeal.ID,
			DedupeKey: notification.HookAppealDecidedKey(ev.Appeal.ID), CreatedAt: ev.Review.DecidedAt,
		})
	})
	r.Register(appcontent.EventCustomEmojiRequestRecorded, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appcontent.CustomEmojiRequestRecorded)
		if ev.Outcome == nil || ev.RequesterAccountID == "" ||
			ev.Action != appcontent.CustomEmojiRequestApproved && ev.Action != appcontent.CustomEmojiRequestRejected {
			return nil
		}
		return p.notify(ctx, tx, notification.Notification{
			RecipientAccountID: ev.RequesterAccountID, Type: notification.TypeCustomEmojiRequestDecided, CustomEmojiRequestID: ev.Request.ID,
			DedupeKey: notification.CustomEmojiRequestDecidedKey(ev.Request.ID), CreatedAt: ev.At,
		})
	})
}

// registerExclusionProjectors registers the projectors of notification_exclusions, for
// RegisterProjectors and RebuildExclusions.
func registerExclusionProjectors(r *uow.Projectors, repo Repository) {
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
		if !m.HideNotifications {
			return repo.DeleteExclusion(ctx, tx, m.AccountID, m.TargetAccountID, notification.ExcludedMute)
		}
		return repo.UpsertExclusion(ctx, tx, notification.Exclusion{
			ViewerAccountID: m.AccountID, TargetAccountID: m.TargetAccountID, Reason: notification.ExcludedMute, ExpiresAt: m.ExpiresAt,
		})
	})
	r.Register(appgraph.EventBlocksCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		var xs []notification.Exclusion
		for _, b := range e.(appgraph.BlocksCreated).Blocks {
			xs = append(xs, blockExclusions(b.Block.BlockerAccountID, b.Block.BlockedAccountID)...)
		}
		return repo.UpsertExclusions(ctx, tx, xs)
	})
	r.Register(appgraph.EventMutesCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		// As the projector of Muted: a mute that hides notifications excludes, another does not.
		var xs []notification.Exclusion
		var viewers, targets []string
		for _, mu := range e.(appgraph.MutesCreated).Mutes {
			m := mu.Mute
			if m.HideNotifications {
				xs = append(xs, notification.Exclusion{ViewerAccountID: m.AccountID, TargetAccountID: m.TargetAccountID, Reason: notification.ExcludedMute, ExpiresAt: m.ExpiresAt})
			} else {
				viewers, targets = append(viewers, m.AccountID), append(targets, m.TargetAccountID)
			}
		}
		if err := repo.DeleteExclusionsOf(ctx, tx, viewers, targets, notification.ExcludedMute); err != nil {
			return err
		}
		return repo.UpsertExclusions(ctx, tx, xs)
	})
	r.Register(appgraph.EventUnmuted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.Unmuted)
		return repo.DeleteExclusion(ctx, tx, ev.AccountID, ev.TargetAccountID, notification.ExcludedMute)
	})
	r.Register(appgraph.EventDomainMuted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		m := e.(appgraph.DomainMuted).Mute
		return repo.InsertDomainExclusion(ctx, tx, m.AccountID, m.Domain)
	})
	r.Register(appgraph.EventDomainUnmuted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(appgraph.DomainUnmuted)
		return repo.DeleteDomainExclusion(ctx, tx, ev.AccountID, ev.Domain)
	})
}

// registerDeletedStatusProjector registers the projector of notification_deleted_statuses, for
// RegisterProjectors.
func registerDeletedStatusProjector(r *uow.Projectors, repo Repository) {
	r.Register(appcontent.EventStatusDeleted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return recordDeletedStatus(ctx, tx, repo, e.(appcontent.StatusDeleted).Deletion.StatusID)
	})
	r.Register(appcontent.EventStatusesDeleted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return repo.RecordDeletedStatuses(ctx, tx, deletedStatusIDs(e.(appcontent.StatusesDeleted).Deletions))
	})
	r.Register(appcontent.EventBoardStatusesDeleted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return repo.RecordDeletedStatuses(ctx, tx, deletedStatusIDs(e.(appcontent.BoardStatusesDeleted).Deletions))
	})
}

// deletedStatusIDs returns the IDs of the statuses of ds.
func deletedStatusIDs(ds []appcontent.StatusDeleted) []string {
	ids := make([]string, len(ds))
	for i, d := range ds {
		ids[i] = d.Deletion.StatusID
	}
	return ids
}

// recordDeletedStatus records a deleted status in notification_deleted_statuses when a
// notification is about it. Most deletions by the retention purge (ADR-0006) are of remote
// statuses that nobody was notified of, and they need no row.
func recordDeletedStatus(ctx context.Context, tx uow.Tx, repo Repository, statusID string) error {
	notified, err := repo.StatusHasNotifications(ctx, tx, statusID)
	if err != nil || !notified {
		return err
	}
	return repo.InsertDeletedStatus(ctx, tx, statusID)
}

// blockExclusions are the exclusions of blocker's block of blocked: each hides the other's
// notifications.
func blockExclusions(blocker, blocked string) []notification.Exclusion {
	return []notification.Exclusion{
		{ViewerAccountID: blocker, TargetAccountID: blocked, Reason: notification.ExcludedBlock},
		{ViewerAccountID: blocked, TargetAccountID: blocker, Reason: notification.ExcludedBlockedBy},
	}
}

type projector struct {
	d ProjectorDeps
}

// fetchedMentionFor is how long after its publication a fetched post still notifies the accounts it
// mentions. The activity that delivers it may come after the fetch, and then finds it stored and
// notifies nobody.
const fetchedMentionFor = time.Hour

// pastFetched reports whether the revision rev of st came from a fetch, such as of a profile or a
// thread, too long after the post's publication for its mentions to be news.
func (p *projector) pastFetched(st appcontent.Status, rev appcontent.Revision) bool {
	return appcontent.Fetched(st, rev) && p.d.Clock.Now().Sub(st.PublishedAt) > fetchedMentionFor
}

func (p *projector) mentions(ctx context.Context, tx uow.Tx, statusID, authorID string, mentioned []string, at time.Time) error {
	return p.notifyAll(ctx, tx, notification.Notification{
		SourceAccountID: authorID, Type: notification.TypeMention, StatusID: statusID,
		DedupeKey: notification.MentionKey(statusID), CreatedAt: at,
	}, mentioned)
}

// pollClosed notifies the author of a poll that has ended, without a source, and each voter,
// from the author; notify keeps the local recipients. The author who voted in the own poll is
// notified once (the dedupe key is the poll's).
func (p *projector) pollClosed(ctx context.Context, tx uow.Tx, ev appcontent.PollClosed) error {
	st, at := ev.Status, *ev.Poll.ClosesAt
	key := notification.PollClosedKey(ev.Poll.ID)
	err := p.notify(ctx, tx, notification.Notification{
		RecipientAccountID: st.AuthorAccountID, Type: notification.TypePollClosed, StatusID: st.ID, DedupeKey: key, CreatedAt: at,
	})
	if err != nil {
		return err
	}
	// The author is the source of the voters' notifications, which leaves the author out of them.
	return p.notifyAll(ctx, tx, notification.Notification{
		SourceAccountID: st.AuthorAccountID, Type: notification.TypePollClosed, StatusID: st.ID, DedupeKey: key, CreatedAt: at,
	}, ev.VoterAccountIDs)
}

// quote notifies the local author of the status quoted of the quote quoting.
func (p *projector) quote(ctx context.Context, tx uow.Tx, quoting appcontent.StatusRef, quoted *appcontent.StatusRef, at time.Time) error {
	if quoted == nil || !quoted.IsLocal {
		return nil // a remote author is notified by its own server
	}
	// The thread of a quote is that of the status quoted (ADR-0158 §8).
	if muted, err := p.threadMuted(ctx, tx, quoted.AuthorAccountID, quoted.ID); err != nil || muted {
		return err
	}
	return p.notify(ctx, tx, notification.Notification{
		RecipientAccountID: quoted.AuthorAccountID, SourceAccountID: quoting.AuthorAccountID, Type: notification.TypeQuote,
		StatusID: quoting.ID, DedupeKey: notification.InteractionKey(notification.TypeQuote, quoting.ID, quoting.AuthorAccountID),
		CreatedAt: at,
	})
}

// requestTypes are the notifications of the requests of each kind.
var requestTypes = map[appcontent.InteractionKind]notification.Type{
	appcontent.InteractionReply:    notification.TypeReplyRequest,
	appcontent.InteractionAnnounce: notification.TypeBoostRequest,
	appcontent.InteractionQuote:    notification.TypeQuoteRequest,
}

// interactionRequested notifies the local author of the status of a request that waits for the
// author's approval (ADR-0155 §10): of its kind, from the account that interacts.
func (p *projector) interactionRequested(ctx context.Context, tx uow.Tx, ev appcontent.InteractionRequested) error {
	r, target := ev.Request, ev.Target
	if ev.State.State != appcontent.InteractionRequestPending || target == nil || !target.IsLocal {
		return nil
	}
	t := requestTypes[r.Kind]
	return p.notify(ctx, tx, notification.Notification{
		RecipientAccountID: target.AuthorAccountID, SourceAccountID: r.InteractingAccountID, Type: t, StatusID: target.ID,
		InteractionRequestID: r.ID, DedupeKey: notification.ApprovalKey(t, r.ID), CreatedAt: r.CreatedAt,
	})
}

// interactionAnswered notifies the local account whose interaction the author of its target
// answered (ADR-0155 §10): accepted or rejected, from the author, about the status interacted
// with. That is the answer of a remote server, and the answer of a local author (Deferred); the
// approval of a local interaction that the rules gave at once notifies no one.
func (p *projector) interactionAnswered(ctx context.Context, tx uow.Tx, ev appcontent.InteractionAnswered) error {
	r, target := ev.Request, ev.Target
	if ev.Event.Kind == appcontent.InteractionEventWithdrawn {
		// A withdrawn request asks the author nothing any more.
		if target == nil || !target.IsLocal {
			return nil
		}
		t := requestTypes[r.Kind]
		return p.d.Repository.DismissByDedupeKey(ctx, tx, target.AuthorAccountID, notification.ApprovalKey(t, r.ID), ev.Event.OccurredAt)
	}
	told := r.Direction == appcontent.DirectionOutbound || r.Direction == appcontent.DirectionLocal && ev.Deferred
	if target == nil || !told {
		return nil
	}
	t := notification.TypeInteractionAccepted
	switch ev.State.State {
	case appcontent.InteractionRequestAccepted:
	case appcontent.InteractionRequestRejected:
		t = notification.TypeInteractionRejected
	default:
		return nil
	}
	return p.notify(ctx, tx, notification.Notification{
		RecipientAccountID: r.InteractingAccountID, SourceAccountID: target.AuthorAccountID, Type: t, StatusID: target.ID,
		InteractionRequestID: r.ID, DedupeKey: notification.ApprovalKey(t, r.ID), CreatedAt: ev.Event.OccurredAt,
	})
}

func (p *projector) interaction(ctx context.Context, tx uow.Tx, t notification.Type, st appcontent.StatusRef, sourceID string, at time.Time) error {
	if !st.IsLocal {
		return nil // a remote author is notified by its own server
	}
	return p.notify(ctx, tx, notification.Notification{
		RecipientAccountID: st.AuthorAccountID, SourceAccountID: sourceID, Type: t, StatusID: st.ID,
		DedupeKey: notification.InteractionKey(t, st.ID, sourceID), CreatedAt: at,
	})
}

// notify inserts n, with its source's domain, unless its recipient is its source, not local, or
// deactivated, the relationship between them hides it, the source may reach only its followers and the
// recipient is none, the recipient mutes the source's domain or the conversation of its status
// (threadOf), or the recipient turned its group off in the app. A notification with the same dedupe key leaves n out.
func (p *projector) notify(ctx context.Context, tx uow.Tx, n notification.Notification) error {
	return p.notifyWith(ctx, tx, n, nil)
}

// notifyWith is notify with the payloads of the Web Push messages and of the email completed by
// complete (nil completes nothing): what words them that the notification row does not hold.
func (p *projector) notifyWith(ctx context.Context, tx uow.Tx, n notification.Notification, complete func(*pushJob)) error {
	if n.RecipientAccountID == n.SourceAccountID {
		return nil
	}
	local, err := p.d.Accounts.IsLocal(ctx, tx, n.RecipientAccountID)
	if err != nil || !local {
		return err
	}
	deactivated, err := p.d.Accounts.DeactivatedTx(ctx, tx, n.RecipientAccountID)
	if err != nil || deactivated {
		return err
	}
	if n.SourceAccountID != "" {
		hides := p.d.Relationships.HidesNotifications
		if n.PassesMute {
			hides = p.d.Relationships.BlockedEitherWay
		}
		hidden, err := hides(ctx, tx, n.RecipientAccountID, n.SourceAccountID)
		if err != nil || hidden {
			return err
		}
		if n.Type != notification.TypeAccountMoved {
			if reached, err := p.reaches(ctx, tx, n.RecipientAccountID, n.SourceAccountID); err != nil || !reached {
				return err
			}
		}
		if n.SourceDomain, err = p.d.Accounts.DomainOf(ctx, tx, n.SourceAccountID); err != nil {
			return err
		}
		if n.SourceDomain != "" {
			muted, err := p.d.Repository.DomainExcluded(ctx, tx, n.RecipientAccountID, n.SourceDomain)
			if err != nil || muted {
				return err
			}
		}
	}
	if threadOf(n) != "" {
		if muted, err := p.threadMuted(ctx, tx, n.RecipientAccountID, threadOf(n)); err != nil || muted {
			return err
		}
	}
	choices, err := choicesTx(ctx, p.d.Repository, tx, n.RecipientAccountID)
	if err != nil {
		return err
	}
	if !choices.TypeEnabled(n.Type, notification.ChannelInApp) {
		return nil // turned off in the app: not created, so delivered nowhere (ADR-0086 §10)
	}
	actions, err := p.classifyEach(ctx, tx, []notification.Notification{n}, nil)
	if err != nil || actions[0] == notification.ActionDrop {
		return err // the recipient's policy drops it (ADR-0158 §2)
	}
	n.ID = p.d.IDs.NewID()
	if err := n.Validate(); err != nil {
		return err
	}
	created, err := p.d.Repository.InsertNotification(ctx, tx, n)
	if err != nil || !created {
		return err
	}
	if actions[0] == notification.ActionFilter {
		return p.filter(ctx, tx, []notification.Notification{n})
	}
	if err := p.d.Push.enqueueWith(ctx, tx, n, complete); err != nil {
		return err
	}
	return p.d.Email.enqueueWith(ctx, tx, n, choices, complete)
}

// notifiableBatch is an Accounts that reads many recipients at once, as *appaccount.Service does.
type notifiableBatch interface {
	NotifiableAmong(ctx context.Context, tx uow.Tx, ids []string) (map[string]bool, error)
}

// relationBatch is a Relationships that reads many recipients at once, as *appgraph.Service does.
type relationBatch interface {
	NotificationRelations(ctx context.Context, tx uow.Tx, recipientIDs []string, sourceID string) (map[string]appgraph.NotificationRelation, error)
}

// notifyAll notifies each of recipients of n, a notification that differs between them only by
// its ID and recipient, as notify notifies each, with a number of queries that does not grow with
// recipients: it reads the recipients' accounts, their relations with the source, their domain
// exclusions, and their settings together, the source's reach restriction and domain once, and
// inserts the notifications and enqueues their messages with one statement each. Without the
// batch reads of Accounts and Relationships it notifies them one by one.
func (p *projector) notifyAll(ctx context.Context, tx uow.Tx, n notification.Notification, recipients []string) error {
	return p.notifyAllWith(ctx, tx, n, recipients, nil)
}

// notifyAllWith is notifyAll with the payloads of the Web Push messages and of the emails
// completed by complete (nil completes nothing), as notifyWith completes those of one.
func (p *projector) notifyAllWith(ctx context.Context, tx uow.Tx, n notification.Notification, recipients []string, complete func(*pushJob)) error {
	accounts, okA := p.d.Accounts.(notifiableBatch)
	relations, okR := p.d.Relationships.(relationBatch)
	if !okA || !okR {
		for _, id := range recipients {
			one := n
			one.RecipientAccountID = id
			if err := p.notifyWith(ctx, tx, one, complete); err != nil {
				return err
			}
		}
		return nil
	}
	var ids []string
	for _, id := range recipients {
		if id != n.SourceAccountID && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	notifiable, err := accounts.NotifiableAmong(ctx, tx, ids)
	if err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return !notifiable[id] })
	var rels map[string]appgraph.NotificationRelation
	if n.SourceAccountID != "" && len(ids) > 0 {
		rels, err = relations.NotificationRelations(ctx, tx, ids, n.SourceAccountID)
		if err != nil {
			return err
		}
		ids = slices.DeleteFunc(ids, func(id string) bool {
			if n.PassesMute {
				return rels[id].Blocked
			}
			return rels[id].Hidden
		})
		if n.Type != notification.TypeAccountMoved && p.d.Reach != nil && len(ids) > 0 {
			restricted, err := p.d.Reach.UnsolicitedReachRestrictedTx(ctx, tx, n.SourceAccountID)
			if err != nil {
				return err
			}
			if restricted {
				ids = slices.DeleteFunc(ids, func(id string) bool { return !rels[id].Follows })
			}
		}
		if len(ids) == 0 {
			return nil
		}
		if n.SourceDomain, err = p.d.Accounts.DomainOf(ctx, tx, n.SourceAccountID); err != nil {
			return err
		}
		if n.SourceDomain != "" {
			excluded, err := p.d.Repository.DomainExcludedAmong(ctx, tx, ids, n.SourceDomain)
			if err != nil {
				return err
			}
			ids = slices.DeleteFunc(ids, func(id string) bool { return excluded[id] })
		}
	}
	if threadOf(n) != "" && len(ids) > 0 {
		muters, err := p.threadMuters(ctx, tx, threadOf(n), ids)
		if err != nil {
			return err
		}
		ids = slices.DeleteFunc(ids, func(id string) bool { return muters[id] })
	}
	if len(ids) == 0 {
		return nil
	}
	saved, err := p.d.Repository.NotificationSettingsOfTx(ctx, tx, ids)
	if err != nil {
		return fmt.Errorf("notification: the settings of %d recipients: %w", len(ids), err)
	}
	choices := make(map[string]notification.Choices, len(ids))
	var enabled []notification.Notification
	for _, id := range ids {
		c := notification.NewChoices(saved[id])
		if !c.TypeEnabled(n.Type, notification.ChannelInApp) {
			continue // turned off in the app: not created, so delivered nowhere (ADR-0086 §10)
		}
		one := n
		one.RecipientAccountID = id
		choices[id] = c
		enabled = append(enabled, one)
	}
	actions, err := p.classifyEach(ctx, tx, enabled, func(i int) *bool {
		if rels == nil {
			return nil
		}
		f := rels[enabled[i].RecipientAccountID].Follows
		return &f
	})
	if err != nil {
		return err
	}
	filtered := map[string]bool{}
	var kept, newIDs []string
	for i, one := range enabled {
		if actions[i] == notification.ActionDrop {
			continue // the recipient's policy drops it (ADR-0158 §2)
		}
		one.ID = p.d.IDs.NewID()
		if err := one.Validate(); err != nil {
			return err
		}
		filtered[one.RecipientAccountID] = actions[i] == notification.ActionFilter
		kept, newIDs = append(kept, one.RecipientAccountID), append(newIDs, one.ID)
	}
	if len(kept) == 0 {
		return nil
	}
	inserted, err := p.d.Repository.InsertNotificationsFor(ctx, tx, n, newIDs, kept)
	if err != nil {
		return err
	}
	var created, held []notification.Notification
	for i, id := range kept {
		if inserted[id] {
			one := n
			one.ID, one.RecipientAccountID = newIDs[i], id
			if filtered[id] {
				held = append(held, one)
			} else {
				created = append(created, one)
			}
		}
	}
	if err := p.filter(ctx, tx, held); err != nil {
		return err
	}
	if err := p.d.Push.enqueueAll(ctx, tx, created, complete); err != nil {
		return err
	}
	return p.d.Email.enqueueAll(ctx, tx, created, choices, complete)
}

// notifyEach notifies each of ns, notifications without a source that differ only by their ID,
// recipient, severance, and dedupe key, as notify notifies each, with a number of queries that
// does not grow with them: it reads the recipients' accounts and settings together and inserts
// the notifications and enqueues their messages with one statement each. Without the batch read
// of Accounts it notifies them one by one.
func (p *projector) notifyEach(ctx context.Context, tx uow.Tx, ns []notification.Notification) error {
	accounts, ok := p.d.Accounts.(notifiableBatch)
	if !ok {
		for _, n := range ns {
			if err := p.notify(ctx, tx, n); err != nil {
				return err
			}
		}
		return nil
	}
	if len(ns) == 0 {
		return nil
	}
	ids := make([]string, len(ns))
	for i, n := range ns {
		ids[i] = n.RecipientAccountID
	}
	notifiable, err := accounts.NotifiableAmong(ctx, tx, ids)
	if err != nil {
		return err
	}
	ns = slices.DeleteFunc(slices.Clone(ns), func(n notification.Notification) bool { return !notifiable[n.RecipientAccountID] })
	if len(ns) == 0 {
		return nil
	}
	ids = ids[:0]
	for _, n := range ns {
		ids = append(ids, n.RecipientAccountID)
	}
	saved, err := p.d.Repository.NotificationSettingsOfTx(ctx, tx, ids)
	if err != nil {
		return fmt.Errorf("notification: the settings of %d recipients: %w", len(ids), err)
	}
	choices := make(map[string]notification.Choices, len(ns))
	var kept []notification.Notification
	for _, n := range ns {
		c := notification.NewChoices(saved[n.RecipientAccountID])
		if !c.TypeEnabled(n.Type, notification.ChannelInApp) {
			continue // turned off in the app: not created, so delivered nowhere (ADR-0086 §10)
		}
		n.ID = p.d.IDs.NewID()
		if err := n.Validate(); err != nil {
			return err
		}
		choices[n.RecipientAccountID] = c
		kept = append(kept, n)
	}
	if len(kept) == 0 {
		return nil
	}
	inserted, err := p.d.Repository.InsertNotificationsForEach(ctx, tx, kept)
	if err != nil {
		return err
	}
	created := slices.DeleteFunc(kept, func(n notification.Notification) bool { return !inserted[n.ID] })
	if err := p.d.Push.enqueueAll(ctx, tx, created, nil); err != nil {
		return err
	}
	return p.d.Email.enqueueAll(ctx, tx, created, choices, nil)
}

// relationFromBatch is a Relationships that reads the relations of one recipient with many
// sources at once, as *appgraph.Service does.
type relationFromBatch interface {
	NotificationRelationsFrom(ctx context.Context, tx uow.Tx, recipientID string, sourceIDs []string) (map[string]appgraph.NotificationRelation, error)
}

// reachBatch is a ReachPolicy that reads the reach restriction of many sources at once, as
// *appmoderation.AccountPolicy does.
type reachBatch interface {
	UnsolicitedReachRestrictedAmongTx(ctx context.Context, tx uow.Tx, ids []string) (map[string]bool, error)
}

// domainsBatch is an Accounts that reads the domains of many accounts at once, as
// *appaccount.Service does.
type domainsBatch interface {
	AccountDomainsTx(ctx context.Context, tx uow.Tx, ids []string) (map[string]string, error)
}

// notifyFromMany notifies the one recipient of ns, notifications of one type that differ by
// their ID, source, dedupe key, and time, as notify notifies each, with a number of queries that
// does not grow with them: it reads the recipient once, its relations with the sources, their
// reach restrictions, and their domains together, the recipient's exclusion of each distinct
// domain, and inserts the notifications and enqueues their messages with one statement each.
// Without the batch reads it notifies them one by one.
func (p *projector) notifyFromMany(ctx context.Context, tx uow.Tx, ns []notification.Notification) error {
	accounts, okA := p.d.Accounts.(notifiableBatch)
	relations, okR := p.d.Relationships.(relationFromBatch)
	domains, okD := p.d.Accounts.(domainsBatch)
	reach, okReach := p.d.Reach.(reachBatch)
	if !okA || !okR || !okD || (p.d.Reach != nil && !okReach) {
		for _, n := range ns {
			if err := p.notify(ctx, tx, n); err != nil {
				return err
			}
		}
		return nil
	}
	ns = slices.DeleteFunc(slices.Clone(ns), func(n notification.Notification) bool { return n.RecipientAccountID == n.SourceAccountID })
	if len(ns) == 0 {
		return nil
	}
	recipient := ns[0].RecipientAccountID
	notifiable, err := accounts.NotifiableAmong(ctx, tx, []string{recipient})
	if err != nil || !notifiable[recipient] {
		return err
	}
	var sources []string
	for _, n := range ns {
		if n.SourceAccountID != "" && !slices.Contains(sources, n.SourceAccountID) {
			sources = append(sources, n.SourceAccountID)
		}
	}
	var rels map[string]appgraph.NotificationRelation
	if len(sources) > 0 {
		rels, err = relations.NotificationRelationsFrom(ctx, tx, recipient, sources)
		if err != nil {
			return err
		}
		ns = slices.DeleteFunc(ns, func(n notification.Notification) bool {
			return n.SourceAccountID != "" && rels[n.SourceAccountID].Hidden
		})
		if p.d.Reach != nil && ns[0].Type != notification.TypeAccountMoved && len(ns) > 0 {
			restricted, err := reach.UnsolicitedReachRestrictedAmongTx(ctx, tx, sources)
			if err != nil {
				return err
			}
			ns = slices.DeleteFunc(ns, func(n notification.Notification) bool {
				return n.SourceAccountID != "" && restricted[n.SourceAccountID] && !rels[n.SourceAccountID].Follows
			})
		}
		if len(ns) == 0 {
			return nil
		}
		ds, err := domains.AccountDomainsTx(ctx, tx, sources)
		if err != nil {
			return err
		}
		excluded := map[string]bool{}
		for i := range ns {
			d := ds[ns[i].SourceAccountID]
			ns[i].SourceDomain = d
			if _, seen := excluded[d]; d != "" && !seen {
				if excluded[d], err = p.d.Repository.DomainExcluded(ctx, tx, recipient, d); err != nil {
					return err
				}
			}
		}
		ns = slices.DeleteFunc(ns, func(n notification.Notification) bool { return excluded[n.SourceDomain] })
	}
	if len(ns) == 0 {
		return nil
	}
	choices, err := choicesTx(ctx, p.d.Repository, tx, recipient)
	if err != nil {
		return err
	}
	if !choices.TypeEnabled(ns[0].Type, notification.ChannelInApp) {
		return nil // turned off in the app: not created, so delivered nowhere (ADR-0086 §10)
	}
	actions, err := p.classifyEach(ctx, tx, ns, func(i int) *bool {
		if rels == nil || ns[i].SourceAccountID == "" {
			return nil
		}
		f := rels[ns[i].SourceAccountID].Follows
		return &f
	})
	if err != nil {
		return err
	}
	filtered := map[string]bool{}
	kept := ns[:0:0]
	for i := range ns {
		if actions[i] == notification.ActionDrop {
			continue // the recipient's policy drops it (ADR-0158 §2)
		}
		ns[i].ID = p.d.IDs.NewID()
		if err := ns[i].Validate(); err != nil {
			return err
		}
		filtered[ns[i].ID] = actions[i] == notification.ActionFilter
		kept = append(kept, ns[i])
	}
	if len(kept) == 0 {
		return nil
	}
	inserted, err := p.d.Repository.InsertNotificationsForEach(ctx, tx, kept)
	if err != nil {
		return err
	}
	var created, held []notification.Notification
	for _, n := range kept {
		switch {
		case !inserted[n.ID]:
		case filtered[n.ID]:
			held = append(held, n)
		default:
			created = append(created, n)
		}
	}
	if err := p.filter(ctx, tx, held); err != nil {
		return err
	}
	if err := p.d.Push.enqueueAll(ctx, tx, created, nil); err != nil {
		return err
	}
	return p.d.Email.enqueueAll(ctx, tx, created, map[string]notification.Choices{recipient: choices}, nil)
}

// reaches reports whether sourceID may notify recipientID: always, unless the source has
// unsolicited_reach, and then only when the recipient follows it.
func (p *projector) reaches(ctx context.Context, tx uow.Tx, recipientID, sourceID string) (bool, error) {
	if p.d.Reach == nil {
		return true, nil
	}
	restricted, err := p.d.Reach.UnsolicitedReachRestrictedTx(ctx, tx, sourceID)
	if err != nil || !restricted {
		return err == nil, err
	}
	return p.d.Relationships.Follows(ctx, tx, recipientID, sourceID)
}
