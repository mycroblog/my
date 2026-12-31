// SPDX-License-Identifier: AGPL-3.0-only

package content

import "github.com/mycroblog/my/internal/domain/content"

// Event types of the content module's statuses, for uow.Projectors. Every
// status command emits exactly one of them inside its transaction, after writing the resource
// and event rows, so that the projectors of this module (status_heads, status_mention_index,
// status_reply_links, status_counters, account_post_counters, local_post_counters) and of other
// modules (timeline's feed_* entries, notification's mention notifications) see the same facts. Each event carries
// everything its subscribers need; they never read the content tables.
//
//   - EventStatusCreated: a status was posted, with its first revision.
//   - EventStatusRevised: a status was edited; the event carries the new revision (FR-109).
//   - EventStatusDeleted: a status was deleted; the deletion is its tombstone (FR-108).
//   - EventStatusesDeleted: many statuses were deleted together (StatusesDeleted).
const (
	EventStatusCreated   = "content.status_created"
	EventStatusRevised   = "content.status_revised"
	EventStatusDeleted   = "content.status_deleted"
	EventStatusesDeleted = "content.statuses_deleted"
)

// StatusCreated is emitted when a status and its first revision are inserted.
type StatusCreated struct {
	Status   content.Status
	Revision content.Revision
	// ConversationID is the conversation that the status belongs to (ADR-0154 §2), after the
	// merges that storing it caused, whose ConversationMerged events come before this one.
	ConversationID string
	// HeldReply is whether the status is a reply held out of the thread of its parent until its
	// request is approved (ADR-0155 §6, §7): it is not linked to its parent nor counted, and it
	// notifies no one. A local one is published to no one either (Unpublished). StatusReleased
	// releases it.
	HeldReply bool
	// ReplyLink is the link of the status to its parent that storing it made in
	// status_reply_links: set for a reply that is not held whose parent is stored and live, nil
	// otherwise. A parent stored later links the reply then (LinkedReplies of its StatusCreated),
	// the release of a held reply links it (StatusReleased.ReplyLink), and the deletion of the
	// parent takes the link away.
	ReplyLink *content.ReplyLink
	// LinkedReplies are the links that storing the status made from the stored replies that
	// waited for it as their parent: those neither deleted nor held, the status itself left out.
	LinkedReplies []content.ReplyLink
}

// Unpublished reports whether the status is shown to its author alone until StatusReleased: a
// local reply that waits for its approval (ADR-0155 §7). The timelines, search, webhooks, the
// notifications, and the federation leave it out.
func (e StatusCreated) Unpublished() bool { return e.HeldReply && e.Status.IsLocal }

// Fetched reports whether this server fetched the status st with its first revision rev, such as
// for a profile, a thread, or a search, rather than received it in an activity: it may be of any age.
func Fetched(st content.Status, rev content.Revision) bool {
	return !st.IsLocal && (rev.Remote == nil || rev.Remote.ActivityURI == "")
}

// EventType implements uow.Event.
func (StatusCreated) EventType() string { return EventStatusCreated }

// StatusRevised is emitted when a later revision of a status is inserted. Status is the
// status the revision belongs to; its facts (author, visibility, reply target) never change.
type StatusRevised struct {
	Status   content.Status
	Revision content.Revision
	// HeldReply is whether the status is a held reply (StatusCreated.HeldReply).
	HeldReply bool
}

// Unpublished reports whether the status is shown to its author alone (StatusCreated.Unpublished).
func (e StatusRevised) Unpublished() bool { return e.HeldReply && e.Status.IsLocal }

// EventType implements uow.Event.
func (StatusRevised) EventType() string { return EventStatusRevised }

// StatusDeleted is emitted when the deletion of a status is inserted.
type StatusDeleted struct {
	Deletion content.Deletion
	Status   content.Status
}

// EventType implements uow.Event.
func (StatusDeleted) EventType() string { return EventStatusDeleted }

// StatusesDeleted is StatusDeleted of many statuses that one command deletes together (a
// moderation action on statuses), emitted once for all of them. A module that projects
// StatusDeleted projects it too, as it projects each of Deletions, with a number of statements
// that does not grow with them.
type StatusesDeleted struct {
	Deletions []StatusDeleted
}

// EventType implements uow.Event.
func (StatusesDeleted) EventType() string { return EventStatusesDeleted }

// ByAccountErasure reports whether the erasure of the author's deleted account recorded the
// deletion: the Delete of the actor stands for it, so it sends no Delete.
func (e StatusDeleted) ByAccountErasure() bool {
	return e.Deletion.Origin == content.DeletedByAccountDeletion
}

// Streamed reports whether the streams tell their viewers of the deletion (ADR-0013 §19): one by
// the author, a moderator, or a remote Delete. The purges of many statuses at once (an account's
// erasure, the automatic deletion, the retention) are not streamed; the clients drop those
// statuses when they read again.
func (e StatusDeleted) Streamed() bool {
	switch e.Deletion.Origin {
	case content.DeletedByAuthor, content.DeletedByModeration, content.DeletedByRemote:
		return true
	}
	return false
}

// EventPollTallyObserved is emitted when new counts of a remote poll are recorded; the
// poll_tallies projection follows the newest observation.
const EventPollTallyObserved = "content.poll_tally_observed"

// PollTallyObserved is emitted when a tally observation of a poll is inserted.
type PollTallyObserved struct {
	Observation content.PollTallyObservation
}

// EventType implements uow.Event.
func (PollTallyObserved) EventType() string { return EventPollTallyObserved }
