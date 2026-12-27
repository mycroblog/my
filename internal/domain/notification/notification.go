// SPDX-License-Identifier: AGPL-3.0-only

package notification

import (
	"errors"
	"slices"
	"strconv"
	"time"
)

// Type is the kind of a notification (notifications.type, FR-205).
type Type string

// Notification types. The notification module generates follow, follow_request,
// follow_accepted, mention, boost, favourite, reaction, quote, and poll_closed from the graph and
// content events, and moderation_notice, appeal_decided, report_resolved, and
// relationships_severed from the moderation events, hook_appeal_decided from the review of an
// appeal of a refused post (ADR-0147 §9), custom_emoji_request_decided from the
// custom emoji requests (ADR-0070 §9), and supporter_payment_failed,
// supporter_subscription_ended, and supporter_plan_retired from the supporter subscriptions
// (ADR-0072 §16), and account_moved from the migration of the follows of a moved account
// (ADR-0089). service_closure tells every local user of the announcement of the service closure,
// of the change of its dates, and of its withdrawal, and supporter_service_closure a subscriber
// whose subscription the announcement cancels (ADR-0088 §2). voice_room_started and
// voice_room_invited come from the voice chat rooms (ADR-0100 §8). admin_report, admin_sign_up,
// admin_appeal, admin_webhook_disabled, admin_custom_emoji_request, admin_account_moved,
// admin_service_closure_due, admin_error_group, admin_hook_failing, admin_hook_appeal, and
// admin_domain_list_failing go to the staff whose roles grant the permission they need
// (ModeratorPermission). status tells a subscriber of a new post of an account it subscribes to
// (ADR-0086). announcement tells every local user of a server-wide announcement once it starts
// to show (ADR-0125 §2). auto_delete_limit tells a local account in advance that the server
// maximum of the automatic deletion binds it (ADR-0151 §7). scheduled_status_failed tells the
// author of a scheduled post that it could not be published (ADR-0156 §8). The event_* types come
// from the events of the local users (ADR-0161 §11).
const (
	TypeFollow         Type = "follow"
	TypeFollowRequest  Type = "follow_request"
	TypeFollowAccepted Type = "follow_accepted"
	TypeMention        Type = "mention"
	TypeBoost          Type = "boost"
	TypeFavourite      Type = "favourite"
	// TypeReaction is an emoji reaction to a status of the recipient (FR-116, ADR-0051 §10).
	TypeReaction Type = "reaction"
	// TypeQuote is a quote of a status of the recipient that is shown: approved, or a legacy
	// quote (FR-114, ADR-0069 §5). StatusID is the quoting status.
	TypeQuote            Type = "quote"
	TypePollClosed       Type = "poll_closed"
	TypeModerationNotice Type = "moderation_notice"
	TypeReportResolved   Type = "report_resolved"
	TypeAdminReport      Type = "admin_report"
	TypeAdminSignUp      Type = "admin_sign_up"
	// TypeRelationshipsSevered tells a local account of the follows that a suspension of a
	// domain or a remote account cut (FR-717).
	TypeRelationshipsSevered Type = "relationships_severed"
	TypeAppealDecided        Type = "appeal_decided"
	TypeAdminAppeal          Type = "admin_appeal"
	// TypeAdminWebhookDisabled tells the holders of manage_webhooks that the server disabled a
	// webhook endpoint that kept failing (ADR-0060).
	TypeAdminWebhookDisabled Type = "admin_webhook_disabled"
	// TypeAdminCustomEmojiRequest tells the holders of manage_custom_emojis of a new request to
	// create a custom emoji or to replace the image of one (ADR-0070 §9).
	TypeAdminCustomEmojiRequest Type = "admin_custom_emoji_request"
	// TypeCustomEmojiRequestDecided tells the requester that their custom emoji request was
	// approved or rejected (ADR-0070 §9).
	TypeCustomEmojiRequestDecided Type = "custom_emoji_request_decided"
	// TypeSupporterPaymentFailed tells a subscriber that a payment of their supporter
	// subscription failed and the grace period began (ADR-0072 §16).
	TypeSupporterPaymentFailed Type = "supporter_payment_failed"
	// TypeSupporterSubscriptionEnded tells a subscriber that their supporter subscription lost
	// the plan's role: it lapsed, expired, or was revoked (ADR-0072 §16).
	TypeSupporterSubscriptionEnded Type = "supporter_subscription_ended"
	// TypeSupporterPlanRetired tells a subscriber that their plan was retired and their
	// subscription ends with its period (ADR-0072 §16).
	TypeSupporterPlanRetired Type = "supporter_plan_retired"
	// TypeAccountMoved tells a local account that an account it followed moved (ADR-0089):
	// SourceAccountID is the moved account, AccountMoveID the move, and AccountMoveOutcome what
	// became of the recipient's follow.
	TypeAccountMoved Type = "account_moved"
	// TypeAdminAccountMoved tells the holders of manage_accounts that an account that moderation
	// limits moved, and that the target does not inherit the limit (ADR-0089).
	TypeAdminAccountMoved Type = "admin_account_moved"
	// TypeServiceClosure tells every local user that the closure of the service was announced,
	// that its dates changed, or that it was withdrawn (ADR-0088 §2).
	TypeServiceClosure Type = "service_closure"
	// TypeAdminServiceClosureDue tells the holders of manage_service_closure that the closing
	// date of the announcement in effect has passed, and that they close the server
	// (ADR-0088 §1).
	TypeAdminServiceClosureDue Type = "admin_service_closure_due"
	// TypeSupporterServiceClosure tells a subscriber that the announcement of the service closure
	// cancels their subscription at the end of its period (ADR-0088 §2).
	TypeSupporterServiceClosure Type = "supporter_service_closure"
	// TypeVoiceRoomStarted tells a local follower of a host who sees the room that the host
	// opened a voice chat room (ADR-0100 §8): SourceAccountID is the host and VoiceRoomID the
	// room.
	TypeVoiceRoomStarted Type = "voice_room_started"
	// TypeVoiceRoomInvited tells a local account that it was invited to a voice chat room
	// (ADR-0100 §7, §8): SourceAccountID is the account that invited it and VoiceRoomID the
	// room.
	TypeVoiceRoomInvited Type = "voice_room_invited"
	// TypeAdminErrorGroup tells the holders of manage_errors of a new error group or of a
	// resolved one that regressed (ADR-0103 §8): ErrorGroupChange says which, and ErrorGroupID is
	// the group. At most ErrorGroupHourlyCap of them are made in an hour; the rest of the hour
	// fold into one with ErrorGroupChange others and the hour in ErrorGroupHour.
	TypeAdminErrorGroup Type = "admin_error_group"
	// TypeAdminHookFailing tells the holders of manage_reports that calls of a decision hook keep
	// failing, so that subjects go unreviewed or wait (ADR-0147).
	TypeAdminHookFailing Type = "admin_hook_failing"
	// TypeAdminDomainListFailing tells the holders of manage_domains that the fetches of a
	// subscription to a domain block list keep failing (ADR-0159 §5), so that the list no longer
	// changes the domain actions. It names none.
	TypeAdminDomainListFailing Type = "admin_domain_list_failing"
	// TypeAdminHookAppeal tells the holders of manage_reports that an author appealed a post that
	// the decision hook local.status refused (ADR-0147 §9): HookAppealID is the appeal.
	TypeAdminHookAppeal Type = "admin_hook_appeal"
	// TypeHookAppealDecided tells an author that a moderator reviewed their appeal of a refused post,
	// upheld or overturned (ADR-0147 §9): HookAppealID is the appeal.
	TypeHookAppealDecided Type = "hook_appeal_decided"
	// TypeStatus tells a local account of a new post of an account it subscribes to (ADR-0086):
	// SourceAccountID is the author and StatusID the post.
	TypeStatus Type = "status"
	// TypeAnnouncement tells a local account of a server-wide announcement once it starts to
	// show (ADR-0125 §2): AnnouncementID is the announcement, and it has no source account.
	TypeAnnouncement Type = "announcement"
	// TypeAutoDeleteLimit tells a local account that the server maximum of the automatic deletion
	// binds it, and from when its posts go by the maximum (ADR-0151 §7): AutoDeleteLimitNoticeID is
	// the notice, and it has no source account.
	TypeAutoDeleteLimit Type = "auto_delete_limit"
	// TypeScheduledStatusFailed tells the author of a scheduled post that it could not be
	// published (ADR-0156 §8): DraftScheduleID is the schedule (draft_schedules), whose result
	// says why, and it has no source account.
	TypeScheduledStatusFailed Type = "scheduled_status_failed"
	// TypeReplyRequest, TypeBoostRequest, and TypeQuoteRequest tell the author of a local status
	// of a reply, a boost, or a quote of it that waits for the author's approval (ADR-0155 §10).
	// StatusID is the status, SourceAccountID the account that interacts, and
	// InteractionRequestID the request.
	TypeReplyRequest Type = "reply_request"
	TypeBoostRequest Type = "boost_request"
	TypeQuoteRequest Type = "quote_request"
	// TypeInteractionAccepted and TypeInteractionRejected tell a local account that the author of
	// a status approved or refused its reply, boost, or quote of it (ADR-0155 §10). StatusID is
	// the status interacted with, SourceAccountID its author, and InteractionRequestID the request.
	TypeInteractionAccepted Type = "interaction_accepted"
	TypeInteractionRejected Type = "interaction_rejected"
	// The notifications of an event (ADR-0161 §11): GatheringID is the event and SourceAccountID
	// the account it is from (the organizer, or for event_invited the account that invited).
	// TypeEventInvited tells an account that it was invited to an event.
	TypeEventInvited Type = "event_invited"
	// TypeEventScheduleConfirmed tells those who answered the date poll of an event, and its
	// invitees, that its date was fixed.
	TypeEventScheduleConfirmed Type = "event_schedule_confirmed"
	// TypeEventChanged tells the attendees who answered going or maybe, and the invitees, that the
	// date, the places, or the voice chat room of an event changed.
	TypeEventChanged Type = "event_changed"
	// TypeEventCanceled tells the attendees who answered going or maybe, and the invitees, that an
	// event was canceled.
	TypeEventCanceled Type = "event_canceled"
	// TypeEventReminder reminds an attendee who answered going or maybe of an event that is about
	// to start, at the time before the start that the attendee chose.
	TypeEventReminder Type = "event_reminder"
	// TypeEventStarted tells the attendees who answered going or maybe that an event started.
	TypeEventStarted Type = "event_started"
	// TypeEventRoomUnavailable tells the organizer that the voice chat room of an event cannot
	// open, or could not. It is the server's notice, with no source account.
	TypeEventRoomUnavailable Type = "event_room_unavailable"
	// TypeEventBoardPosted tells the readers of the board of an event who answered going or maybe
	// of a new post on it (ADR-0161 §11, §17). StatusID is the post and SourceAccountID its
	// writer.
	TypeEventBoardPosted Type = "event_board_posted"
	// TypeEventBlockedAttendee tells an attendee who answered going or maybe that someone they
	// block did too (ADR-0161 §18). It is the server's notice, with no source account, and says
	// nothing of who.
	TypeEventBlockedAttendee Type = "event_blocked_attendee"
	// TypeEventAttendanceEnded tells someone who attended an event, answered its date poll, or
	// co-organized it that they can no longer attend it, because of a block (ADR-0161 §18). It is the
	// server's notice, with no source account, and says nothing of why. The recipient no longer sees
	// the event.
	TypeEventAttendanceEnded Type = "event_attendance_ended"
)

// PassesMute reports whether a notification of type t can reach a recipient who mutes its source:
// the date of an event, its changes, its cancellation, its reminders, and its start, for those who
// answered the event or its date poll (Notification.PassesMute, ADR-0161 §18), so that nobody
// travels to an event that was moved or canceled.
func (t Type) PassesMute() bool {
	switch t {
	case TypeEventScheduleConfirmed, TypeEventChanged, TypeEventCanceled, TypeEventReminder, TypeEventStarted:
		return true
	}
	return false
}

// Event reports whether t is one of the notifications of an event (ADR-0161 §11).
func (t Type) Event() bool {
	switch t {
	case TypeEventInvited, TypeEventScheduleConfirmed, TypeEventChanged, TypeEventCanceled, TypeEventReminder,
		TypeEventStarted, TypeEventRoomUnavailable, TypeEventBoardPosted, TypeEventBlockedAttendee,
		TypeEventAttendanceEnded:
		return true
	}
	return false
}

// EventFromServer reports whether t is a notification of an event that comes from the server, with
// no source account, so that no block or mute of an account hides it.
func (t Type) EventFromServer() bool {
	return t == TypeEventRoomUnavailable || t == TypeEventBlockedAttendee || t == TypeEventAttendanceEnded
}

// EventTypes are the notifications of an event, in a stable order.
var EventTypes = []Type{
	TypeEventInvited, TypeEventScheduleConfirmed, TypeEventChanged, TypeEventCanceled, TypeEventReminder,
	TypeEventStarted, TypeEventRoomUnavailable, TypeEventBoardPosted, TypeEventBlockedAttendee,
	TypeEventAttendanceEnded,
}

// ErrorGroupChange is what an admin_error_group tells of (notifications.error_group_change).
type ErrorGroupChange string

// What an admin_error_group tells of.
const (
	// ErrorGroupCreated: a new error group.
	ErrorGroupCreated ErrorGroupChange = "created"
	// ErrorGroupRegressed: a resolved group that happened again with another version.
	ErrorGroupRegressed ErrorGroupChange = "regressed"
	// ErrorGroupOthers: the new and regressed groups of an hour beyond ErrorGroupHourlyCap.
	ErrorGroupOthers ErrorGroupChange = "others"
)

// ErrorGroupHourlyCap is how many admin_error_group notifications of single groups the instance
// makes in an hour (ADR-0103 §8); the rest fold into one of ErrorGroupOthers.
const ErrorGroupHourlyCap = 10

// ErrorGroupNoticeRetention is how long the notices of an hour that count against
// ErrorGroupHourlyCap stay: as long as the hourly counts of the error groups. An
// admin_error_group of ErrorGroupOthers older than this folds no count any more.
const ErrorGroupNoticeRetention = 90 * 24 * time.Hour

// Valid reports whether c is a known change.
func (c ErrorGroupChange) Valid() bool {
	return c == ErrorGroupCreated || c == ErrorGroupRegressed || c == ErrorGroupOthers
}

// ErrorGroupHour returns the hour (UTC) whose cap counts an admin_error_group made at t.
func ErrorGroupHour(t time.Time) time.Time { return t.UTC().Truncate(time.Hour) }

// AdminErrorGroupKey is the dedupe key of an admin_error_group notification of a single group:
// one per new group (created, with the group's ID) and per regression (regressed, with the ID
// of its regressed event).
func AdminErrorGroupKey(change ErrorGroupChange, id string) string {
	return string(TypeAdminErrorGroup) + ":" + string(change) + ":" + id
}

// AdminErrorGroupOthersKey is the dedupe key of the admin_error_group notification that folds
// the groups of an hour beyond the cap: one per hour.
func AdminErrorGroupOthersKey(hour time.Time) string {
	return string(TypeAdminErrorGroup) + ":" + string(ErrorGroupOthers) + ":" + hour.UTC().Format(time.RFC3339)
}

// MoveOutcome is what became of a follow of an account that moved (notifications.account_move_outcome).
type MoveOutcome string

// Move outcomes. With MoveFollowed and MoveRequested the recipient follows the target instead
// of the moved account; with the others the recipient still follows the moved account.
const (
	// MoveFollowed: the recipient follows the target.
	MoveFollowed MoveOutcome = "followed"
	// MoveRequested: the recipient's follow of the target awaits its approval.
	MoveRequested MoveOutcome = "requested"
	// MoveBlocking: the recipient blocks the target.
	MoveBlocking MoveOutcome = "blocking"
	// MoveBlockedBy: the target blocks the recipient.
	MoveBlockedBy MoveOutcome = "blocked_by"
	// MoveDomainMuted: the recipient mutes the domain of the target.
	MoveDomainMuted MoveOutcome = "domain_muted"
)

// ClosureChange is what the service closure event of a service_closure did
// (notifications.service_closure_change).
type ClosureChange string

// What a service_closure tells of.
const (
	// ClosureAnnounced: the closure was announced.
	ClosureAnnounced ClosureChange = "announced"
	// ClosureRescheduled: the dates of the announcement changed.
	ClosureRescheduled ClosureChange = "rescheduled"
	// ClosureWithdrawn: the announcement was withdrawn.
	ClosureWithdrawn ClosureChange = "withdrawn"
)

// Valid reports whether c is a known change.
func (c ClosureChange) Valid() bool {
	return c == ClosureAnnounced || c == ClosureRescheduled || c == ClosureWithdrawn
}

// Valid reports whether o is a known move outcome.
func (o MoveOutcome) Valid() bool {
	switch o {
	case MoveFollowed, MoveRequested, MoveBlocking, MoveBlockedBy, MoveDomainMuted:
		return true
	}
	return false
}

// Types are every notification type, in a stable order.
var Types = []Type{
	TypeFollow, TypeFollowRequest, TypeFollowAccepted, TypeMention, TypeBoost, TypeFavourite,
	TypeReaction, TypeQuote, TypePollClosed, TypeModerationNotice, TypeReportResolved, TypeAdminReport, TypeAdminSignUp,
	TypeRelationshipsSevered,
	TypeAppealDecided, TypeAdminAppeal, TypeAdminWebhookDisabled, TypeAdminCustomEmojiRequest, TypeCustomEmojiRequestDecided,
	TypeSupporterPaymentFailed, TypeSupporterSubscriptionEnded, TypeSupporterPlanRetired,
	TypeAccountMoved, TypeAdminAccountMoved,
	TypeServiceClosure, TypeAdminServiceClosureDue, TypeSupporterServiceClosure,
	TypeVoiceRoomStarted, TypeVoiceRoomInvited, TypeAdminErrorGroup, TypeAdminHookFailing, TypeStatus, TypeAnnouncement,
	TypeAdminHookAppeal, TypeHookAppealDecided, TypeAutoDeleteLimit, TypeScheduledStatusFailed,
	TypeReplyRequest, TypeBoostRequest, TypeQuoteRequest, TypeInteractionAccepted, TypeInteractionRejected,
	TypeAdminDomainListFailing,
	TypeEventInvited, TypeEventScheduleConfirmed, TypeEventChanged, TypeEventCanceled, TypeEventReminder,
	TypeEventStarted, TypeEventRoomUnavailable, TypeEventBoardPosted, TypeEventBlockedAttendee,
	TypeEventAttendanceEnded,
}

// Valid reports whether t is a known notification type.
func (t Type) Valid() bool {
	switch t {
	case TypeFollow, TypeFollowRequest, TypeFollowAccepted, TypeMention, TypeBoost, TypeFavourite,
		TypeReaction, TypeQuote, TypePollClosed, TypeModerationNotice, TypeReportResolved, TypeAdminReport, TypeAdminSignUp,
		TypeRelationshipsSevered, TypeAppealDecided, TypeAdminAppeal, TypeAdminWebhookDisabled,
		TypeAdminCustomEmojiRequest, TypeCustomEmojiRequestDecided,
		TypeSupporterPaymentFailed, TypeSupporterSubscriptionEnded, TypeSupporterPlanRetired,
		TypeAccountMoved, TypeAdminAccountMoved,
		TypeServiceClosure, TypeAdminServiceClosureDue, TypeSupporterServiceClosure,
		TypeVoiceRoomStarted, TypeVoiceRoomInvited, TypeAdminErrorGroup, TypeAdminHookFailing, TypeStatus, TypeAnnouncement,
		TypeAdminHookAppeal, TypeHookAppealDecided, TypeAutoDeleteLimit, TypeScheduledStatusFailed,
		TypeReplyRequest, TypeBoostRequest, TypeQuoteRequest, TypeInteractionAccepted, TypeInteractionRejected,
		TypeAdminDomainListFailing:
		return true
	}
	return t.Event()
}

// Notification is one notification to a local account: an event that happened to it
// (notifications). It never changes; dismissing it is a separate Dismissal.
//
// DedupeKey is unique per recipient, so that processing the same domain event again, or an
// action that the source repeats, inserts nothing: see the *Key functions.
type Notification struct {
	ID                 string
	RecipientAccountID string
	Type               Type
	SourceAccountID    string // "" for moderation_notice, report_resolved, relationships_severed, and the admin types, which come from the instance
	// SourceDomain is the domain of a remote source account, which the recipient's domain mutes
	// match (FR-304); "" for a local source or none.
	SourceDomain       string
	StatusID           string // "" unless the notification is about a status
	ModerationActionID string // "" unless the notification is a moderation_notice
	ReportID           string // "" unless the notification is a report_resolved or an admin_report
	SubjectUserID      string // "" unless the notification is an admin_sign_up: the user who signed up
	SeveranceID        string // "" unless the notification is a relationships_severed
	AppealID           string // "" unless the notification is an appeal_decided or an admin_appeal
	// HookAppealID is the appeal of a refused post (hook_decision_appeals) of an admin_hook_appeal
	// or a hook_appeal_decided, "" for the other types.
	HookAppealID string
	// CustomEmojiRequestID is the custom emoji request of an admin_custom_emoji_request or a
	// custom_emoji_request_decided, "" for the other types.
	CustomEmojiRequestID string
	// SupporterSubscriptionID is the supporter subscription of a supporter_payment_failed, a
	// supporter_subscription_ended, or a supporter_plan_retired, "" for the other types.
	SupporterSubscriptionID string
	// ReactionEmoji and ReactionCustomEmojiID are the emoji of a reaction: a Unicode emoji or a
	// custom emoji (custom_emojis.id), exactly one of them; both "" for the other types.
	ReactionEmoji         string
	ReactionCustomEmojiID string
	// AccountMoveID is the move of an account_moved or an admin_account_moved, "" for the other
	// types; AccountMoveOutcome is what became of the recipient's follow, for an account_moved
	// only.
	AccountMoveID      string
	AccountMoveOutcome MoveOutcome
	// ServiceClosureEventID is the service closure event of a service_closure, the announcement
	// whose closing date has passed of an admin_service_closure_due, and the announcement that
	// cancels the subscription of a supporter_service_closure; "" for the other types.
	// ServiceClosureChange is what the event did, for a service_closure only.
	ServiceClosureEventID string
	ServiceClosureChange  ClosureChange
	// VoiceRoomID is the voice chat room of a voice_room_started or a voice_room_invited, ""
	// for the other types.
	VoiceRoomID string
	// ErrorGroupChange is what an admin_error_group tells of, "" for the other types;
	// ErrorGroupID is its group, "" for one of ErrorGroupOthers, and ErrorGroupHour the hour that
	// one of ErrorGroupOthers folds, zero for the others.
	ErrorGroupChange ErrorGroupChange
	ErrorGroupID     string
	ErrorGroupHour   time.Time
	// AnnouncementID is the announcement of an announcement, "" for the other types.
	AnnouncementID string
	// AutoDeleteLimitNoticeID is the notice of the server maximum of the automatic deletion
	// (status_auto_delete_limit_notices) of an auto_delete_limit, "" for the other types.
	AutoDeleteLimitNoticeID string
	// DraftScheduleID is the schedule of a draft (draft_schedules) of a scheduled_status_failed,
	// "" for the other types.
	DraftScheduleID string
	// GatheringID is the event (gatherings) of the event_* types, "" for the other types.
	GatheringID string
	// InteractionRequestID is the request (interaction_requests) of the notifications of the
	// approvals of interactions, "" for the other types.
	InteractionRequestID string
	// PassesMute reports that no mute of the source by the recipient hides the notification, made
	// before it or after: the recipient answered the event, or its date poll, that it is about
	// (ADR-0161 §18). A block still hides it. It is false for the types that Type.PassesMute refuses.
	PassesMute bool
	DedupeKey  string
	CreatedAt  time.Time
}

var (
	// ErrSelfNotification reports a notification whose source is its recipient: nobody is
	// notified of their own actions.
	ErrSelfNotification = errors.New("notification: an account is not notified of its own actions")
	// ErrInvalidType reports an unknown notification type.
	ErrInvalidType = errors.New("notification: unknown notification type")
)

// Validate checks the invariants of a new notification.
func (n Notification) Validate() error {
	if n.ID == "" || n.RecipientAccountID == "" || n.DedupeKey == "" {
		return errors.New("notification: a notification needs an ID, a recipient, and a dedupe key")
	}
	if !n.Type.Valid() {
		return ErrInvalidType
	}
	if n.SourceAccountID == n.RecipientAccountID {
		return ErrSelfNotification
	}
	if (n.Type == TypeReportResolved || n.Type == TypeAdminReport) != (n.ReportID != "") {
		return errors.New("notification: a report_resolved or an admin_report, and only they, name a report")
	}
	if (n.Type == TypeModerationNotice) != (n.ModerationActionID != "") {
		return errors.New("notification: a moderation_notice, and only it, names a moderation action")
	}
	if (n.Type == TypeRelationshipsSevered) != (n.SeveranceID != "") || (n.Type == TypeRelationshipsSevered && n.SourceAccountID != "") {
		return errors.New("notification: a relationships_severed, and only it, names a severance, and it has no source account")
	}
	if (n.Type == TypeAppealDecided || n.Type == TypeAdminAppeal) != (n.AppealID != "") {
		return errors.New("notification: an appeal_decided or an admin_appeal, and only they, name an appeal")
	}
	if hookAppeal := n.Type == TypeAdminHookAppeal || n.Type == TypeHookAppealDecided; hookAppeal != (n.HookAppealID != "") ||
		(hookAppeal && n.SourceAccountID != "") {
		return errors.New("notification: an admin_hook_appeal or a hook_appeal_decided, and only they, name an appeal of a refused post, and they have no source account")
	}
	if (n.Type == TypeAdminCustomEmojiRequest || n.Type == TypeCustomEmojiRequestDecided) != (n.CustomEmojiRequestID != "") {
		return errors.New("notification: an admin_custom_emoji_request or a custom_emoji_request_decided, and only they, name a custom emoji request")
	}
	if n.Type.Supporter() != (n.SupporterSubscriptionID != "") || (n.Type.Supporter() && n.SourceAccountID != "") {
		return errors.New("notification: the supporter notifications, and only they, name a supporter subscription, and they have no source account")
	}
	if hasEmoji := n.ReactionEmoji != "" || n.ReactionCustomEmojiID != ""; (n.Type == TypeReaction) != hasEmoji ||
		(n.ReactionEmoji != "" && n.ReactionCustomEmojiID != "") {
		return errors.New("notification: a reaction, and only it, names one emoji")
	}
	moves := n.Type == TypeAccountMoved || n.Type == TypeAdminAccountMoved
	if moves != (n.AccountMoveID != "") || (n.Type == TypeAccountMoved) != (n.AccountMoveOutcome != "") ||
		(n.AccountMoveOutcome != "" && !n.AccountMoveOutcome.Valid()) ||
		(n.Type == TypeAccountMoved && n.SourceAccountID == "") {
		return errors.New("notification: an account_moved or an admin_account_moved, and only they, name a move, and an account_moved has the moved account and an outcome")
	}
	closure := n.Type == TypeServiceClosure || n.Type == TypeAdminServiceClosureDue || n.Type == TypeSupporterServiceClosure
	if closure != (n.ServiceClosureEventID != "") || (n.Type == TypeServiceClosure) != (n.ServiceClosureChange != "") ||
		(n.ServiceClosureChange != "" && !n.ServiceClosureChange.Valid()) || (closure && n.SourceAccountID != "") {
		return errors.New("notification: the service closure notifications, and only they, name a service closure event, a service_closure what it did, and they have no source account")
	}
	if voice := n.Type == TypeVoiceRoomStarted || n.Type == TypeVoiceRoomInvited; voice != (n.VoiceRoomID != "") ||
		(voice && n.SourceAccountID == "") {
		return errors.New("notification: a voice_room_started or a voice_room_invited, and only they, name a voice chat room, and they have a source account")
	}
	if err := n.validateErrorGroup(); err != nil {
		return err
	}
	if n.Type == TypeStatus && (n.StatusID == "" || n.SourceAccountID == "") {
		return errors.New("notification: a status names its post and its author")
	}
	if approval := n.Type.Approval(); approval != (n.InteractionRequestID != "") || (approval && (n.StatusID == "" || n.SourceAccountID == "")) {
		return errors.New("notification: the notifications of the approvals of interactions, and only they, name a request, and they name a status and an account")
	}
	if (n.Type == TypeAnnouncement) != (n.AnnouncementID != "") || (n.Type == TypeAnnouncement && n.SourceAccountID != "") {
		return errors.New("notification: an announcement, and only it, names an announcement, and it has no source account")
	}
	if limit := n.Type == TypeAutoDeleteLimit; limit != (n.AutoDeleteLimitNoticeID != "") || (limit && n.SourceAccountID != "") {
		return errors.New("notification: an auto_delete_limit, and only it, names a notice of the maximum, and it has no source account")
	}
	if failed := n.Type == TypeScheduledStatusFailed; failed != (n.DraftScheduleID != "") || (failed && n.SourceAccountID != "") {
		return errors.New("notification: a scheduled_status_failed, and only it, names a draft schedule, and it has no source account")
	}
	// The server's own notices of an event are from nobody; the others are from an account
	// (ADR-0161 §11).
	if event := n.Type.Event(); event != (n.GatheringID != "") ||
		(event && (n.SourceAccountID == "") != n.Type.EventFromServer()) {
		return errors.New("notification: the notifications of an event, and only they, name an event, and they have a source account but those from the server, which have none")
	}
	if n.PassesMute && !n.Type.PassesMute() {
		return errors.New("notification: only the notifications of the date of an event, its changes, and its cancellation pass a mute")
	}
	if n.Type == TypeEventBoardPosted && n.StatusID == "" {
		return errors.New("notification: an event_board_posted names the post of the board")
	}
	switch {
	case n.Type == TypeAdminReport && (n.ReportID == "" || n.SourceAccountID != ""),
		n.Type == TypeAdminAccountMoved && n.SourceAccountID != "",
		n.Type == TypeAdminServiceClosureDue && n.SourceAccountID != "",
		n.Type == TypeAdminAppeal && n.SourceAccountID != "",
		n.Type == TypeAdminWebhookDisabled && n.SourceAccountID != "",
		n.Type == TypeAdminHookFailing && n.SourceAccountID != "",
		n.Type == TypeAdminDomainListFailing && n.SourceAccountID != "",
		n.Type == TypeAdminCustomEmojiRequest && n.SourceAccountID != "",
		n.Type == TypeCustomEmojiRequestDecided && n.SourceAccountID != "",
		n.Type == TypeAdminSignUp && (n.SubjectUserID == "" || n.SourceAccountID != ""):
		return errors.New("notification: a moderator notification needs its subject and has no source account")
	}
	return nil
}

// validateErrorGroup checks the fields of an admin_error_group, which only it has.
func (n Notification) validateErrorGroup() error {
	errorGroup := n.Type == TypeAdminErrorGroup
	switch {
	case errorGroup != (n.ErrorGroupChange != ""), n.ErrorGroupChange != "" && !n.ErrorGroupChange.Valid(),
		!errorGroup && (n.ErrorGroupID != "" || !n.ErrorGroupHour.IsZero()),
		errorGroup && n.SourceAccountID != "",
		errorGroup && (n.ErrorGroupChange == ErrorGroupOthers) != (n.ErrorGroupID == ""),
		errorGroup && (n.ErrorGroupChange == ErrorGroupOthers) == n.ErrorGroupHour.IsZero():
		return errors.New("notification: an admin_error_group, and only it, names a change and a group, or the hour of the others, and it has no source account")
	}
	return nil
}

// Supporter reports whether t is one of the supporter notifications, which tell a subscriber of
// their supporter subscription (ADR-0072 §16).
func (t Type) Supporter() bool {
	return t == TypeSupporterPaymentFailed || t == TypeSupporterSubscriptionEnded || t == TypeSupporterPlanRetired ||
		t == TypeSupporterServiceClosure
}

// SupporterTransitionKey is the dedupe key of a supporter_payment_failed or a
// supporter_subscription_ended notification: one per transition of the subscription that
// entered the state.
func SupporterTransitionKey(t Type, transitionID string) string {
	return string(t) + ":" + transitionID
}

// SupporterPlanRetiredKey is the dedupe key of a supporter_plan_retired notification: one per
// subscription of the plan, which is retired once.
func SupporterPlanRetiredKey(planID, subscriptionID string) string {
	return string(TypeSupporterPlanRetired) + ":" + planID + ":" + subscriptionID
}

// SupporterServiceClosureKey is the dedupe key of a supporter_service_closure notification: one
// per subscription and announcement that starts the notice period.
func SupporterServiceClosureKey(closureEventID, subscriptionID string) string {
	return string(TypeSupporterServiceClosure) + ":" + closureEventID + ":" + subscriptionID
}

// ServiceClosureKey is the dedupe key of a service_closure notification: one per service
// closure event.
func ServiceClosureKey(closureEventID string) string {
	return string(TypeServiceClosure) + ":" + closureEventID
}

// AdminServiceClosureDueKey is the dedupe key of an admin_service_closure_due notification: one
// per announcement whose closing date has passed.
func AdminServiceClosureDueKey(announcementID string) string {
	return string(TypeAdminServiceClosureDue) + ":" + announcementID
}

// FollowKey is the dedupe key of a follow, follow_request, or follow_accepted notification:
// one per follow and type. Following again after unfollowing is a new follow and notifies again.
func FollowKey(t Type, followID string) string { return string(t) + ":" + followID }

// Approval reports whether t is a notification of the approval of an interaction: a request that
// waits for the recipient's answer, or the answer to the recipient's (ADR-0155 §10).
func (t Type) Approval() bool {
	switch t {
	case TypeReplyRequest, TypeBoostRequest, TypeQuoteRequest, TypeInteractionAccepted, TypeInteractionRejected:
		return true
	}
	return false
}

// ApprovalKey is the dedupe key of a notification of type t of the interaction request requestID.
func ApprovalKey(t Type, requestID string) string { return string(t) + ":" + requestID }

// AutoDeleteLimitKey is the dedupe key of an auto_delete_limit notification: one per notice.
func AutoDeleteLimitKey(noticeID string) string { return string(TypeAutoDeleteLimit) + ":" + noticeID }

// ScheduledStatusFailedKey is the dedupe key of a scheduled_status_failed notification: one per
// schedule.
func ScheduledStatusFailedKey(scheduleID string) string {
	return string(TypeScheduledStatusFailed) + ":" + scheduleID
}

// AnnouncementKey is the dedupe key of an announcement notification: one per announcement and
// recipient.
func AnnouncementKey(announcementID string) string {
	return string(TypeAnnouncement) + ":" + announcementID
}

// StatusKey is the dedupe key of a status notification: one per post and recipient.
func StatusKey(statusID string) string { return string(TypeStatus) + ":" + statusID }

// MentionKey is the dedupe key of a mention notification: one per status, so that an edit
// notifies only the accounts it newly mentions.
func MentionKey(statusID string) string { return string(TypeMention) + ":" + statusID }

// InteractionKey is the dedupe key of a boost or favourite notification: one per status and
// source account, so that undoing and repeating the interaction does not notify again.
func InteractionKey(t Type, statusID, sourceAccountID string) string {
	return string(t) + ":" + statusID + ":" + sourceAccountID
}

// ReactionKey is the dedupe key of a reaction notification: one per status, source account, and
// emoji (the key of the reaction's emoji), so that reacting again with the same emoji does not
// notify again, and reacting with another one does (ADR-0051 §10).
func ReactionKey(statusID, sourceAccountID, emojiKey string) string {
	return string(TypeReaction) + ":" + statusID + ":" + sourceAccountID + ":" + emojiKey
}

// PollClosedKey is the dedupe key of a poll_closed notification: one per poll, so that closing
// the poll again (the job runs at least once) does not notify again.
func PollClosedKey(pollID string) string { return string(TypePollClosed) + ":" + pollID }

// ReportResolvedKey is the dedupe key of a report_resolved notification: one per report, so
// that resolving a reopened report again does not notify the reporter again.
func ReportResolvedKey(reportID string) string { return string(TypeReportResolved) + ":" + reportID }

// ModerationNoticeKey is the dedupe key of a moderation_notice notification: one per action.
func ModerationNoticeKey(actionID string) string {
	return string(TypeModerationNotice) + ":" + actionID
}

// RelationshipsSeveredKey is the dedupe key of a relationships_severed notification: one per
// severance, so that processing the same suspension again does not notify again.
func RelationshipsSeveredKey(severanceID string) string {
	return string(TypeRelationshipsSevered) + ":" + severanceID
}

// Permission is a permission of the roles of the identity module (role_permissions.permission)
// that a moderator notification needs.
type Permission string

// Permissions of the moderator notifications.
const (
	PermissionManageReports  Permission = "manage_reports"
	PermissionManageAccounts Permission = "manage_accounts"
	PermissionManageWebhooks Permission = "manage_webhooks"
	// PermissionManageCustomEmojis is the identity module's manage_custom_emojis.
	PermissionManageCustomEmojis Permission = "manage_custom_emojis"
	// PermissionManageServiceClosure is the identity module's manage_service_closure.
	PermissionManageServiceClosure Permission = "manage_service_closure"
	// PermissionManageErrors is the identity module's manage_errors.
	PermissionManageErrors Permission = "manage_errors"
	// PermissionManageDomains is the identity module's manage_domains.
	PermissionManageDomains Permission = "manage_domains"
)

// ModeratorPermission returns the permission that the recipient of a notification of type t
// needs, when they get it and while they read it, and whether t needs one: admin_report needs
// manage_reports, admin_sign_up, admin_appeal, and admin_account_moved manage_accounts, admin_webhook_disabled
// manage_webhooks, admin_custom_emoji_request manage_custom_emojis,
// admin_service_closure_due manage_service_closure, admin_error_group manage_errors, and
// admin_domain_list_failing manage_domains. The other types need none.
func ModeratorPermission(t Type) (Permission, bool) {
	switch t {
	case TypeAdminReport, TypeAdminHookFailing, TypeAdminHookAppeal:
		return PermissionManageReports, true
	case TypeAdminSignUp, TypeAdminAppeal, TypeAdminAccountMoved:
		return PermissionManageAccounts, true
	case TypeAdminWebhookDisabled:
		return PermissionManageWebhooks, true
	case TypeAdminCustomEmojiRequest:
		return PermissionManageCustomEmojis, true
	case TypeAdminServiceClosureDue:
		return PermissionManageServiceClosure, true
	case TypeAdminErrorGroup:
		return PermissionManageErrors, true
	case TypeAdminDomainListFailing:
		return PermissionManageDomains, true
	}
	return "", false
}

// HiddenTypes returns the types that need a permission that granted does not hold: the
// notifications of a recipient with the permissions granted that the list leaves out.
func HiddenTypes(granted []Permission) []Type {
	var out []Type
	for _, t := range Types {
		p, ok := ModeratorPermission(t)
		if !ok {
			continue
		}
		if !slices.Contains(granted, p) {
			out = append(out, t)
		}
	}
	return out
}

// AdminReportKey is the dedupe key of an admin_report notification: one per report.
func AdminReportKey(reportID string) string { return string(TypeAdminReport) + ":" + reportID }

// AdminSignUpKey is the dedupe key of an admin_sign_up notification: one per user who signed up.
func AdminSignUpKey(userID string) string { return string(TypeAdminSignUp) + ":" + userID }

// AppealDecidedKey is the dedupe key of an appeal_decided notification: one per appeal.
func AppealDecidedKey(appealID string) string { return string(TypeAppealDecided) + ":" + appealID }

// AdminWebhookDisabledKey is the dedupe key of an admin_webhook_disabled notification: one per
// state change of the endpoint that disabled it.
func AdminWebhookDisabledKey(stateChangeID string) string {
	return string(TypeAdminWebhookDisabled) + ":" + stateChangeID
}

// AdminHookFailingKey is the dedupe key of an admin_hook_failing notification: one per hook and UTC
// day, however often its breaker opens.
func AdminHookFailingKey(hook string, at time.Time) string {
	return string(TypeAdminHookFailing) + ":" + hook + ":" + at.UTC().Format(time.DateOnly)
}

// AdminDomainListFailingKey is the dedupe key of an admin_domain_list_failing notification: one
// per fetch that made the failures of the subscription reach the threshold.
func AdminDomainListFailingKey(fetchID string) string {
	return string(TypeAdminDomainListFailing) + ":" + fetchID
}

// AdminCustomEmojiRequestKey is the dedupe key of an admin_custom_emoji_request notification: one
// per request.
func AdminCustomEmojiRequestKey(requestID string) string {
	return string(TypeAdminCustomEmojiRequest) + ":" + requestID
}

// CustomEmojiRequestDecidedKey is the dedupe key of a custom_emoji_request_decided notification:
// one per request, which is decided once.
func CustomEmojiRequestDecidedKey(requestID string) string {
	return string(TypeCustomEmojiRequestDecided) + ":" + requestID
}

// AccountMovedKey is the dedupe key of an account_moved notification: one per move, so that
// running the migration of the follows again does not notify again.
func AccountMovedKey(moveID string) string { return string(TypeAccountMoved) + ":" + moveID }

// AdminAccountMovedKey is the dedupe key of an admin_account_moved notification: one per move.
func AdminAccountMovedKey(moveID string) string { return string(TypeAdminAccountMoved) + ":" + moveID }

// VoiceRoomStartedKey is the dedupe key of a voice_room_started notification: one per room and
// recipient, so that running the fan-out again notifies nobody twice.
func VoiceRoomStartedKey(roomID string) string { return string(TypeVoiceRoomStarted) + ":" + roomID }

// VoiceRoomInvitedKey is the dedupe key of a voice_room_invited notification: one per
// invitation, which an account gets once per room.
func VoiceRoomInvitedKey(invitationID string) string {
	return string(TypeVoiceRoomInvited) + ":" + invitationID
}

// EventInvitedKey is the dedupe key of an event_invited notification: one per invitation, which
// an account gets once per event.
func EventInvitedKey(invitationID string) string {
	return string(TypeEventInvited) + ":" + invitationID
}

// EventScheduleConfirmedKey is the dedupe key of an event_schedule_confirmed notification: one per
// confirmation of the date and recipient.
func EventScheduleConfirmedKey(confirmationID string) string {
	return string(TypeEventScheduleConfirmed) + ":" + confirmationID
}

// EventChangedKey is the dedupe key of an event_changed notification: one per change and
// recipient, the change named by the revision of the settings or the confirmation of the date
// that made it.
func EventChangedKey(changeID string) string { return string(TypeEventChanged) + ":" + changeID }

// EventCanceledKey is the dedupe key of an event_canceled notification: one per event, which is
// canceled once, and recipient.
func EventCanceledKey(gatheringID string) string {
	return string(TypeEventCanceled) + ":" + gatheringID
}

// EventReminderKey is the dedupe key of an event_reminder notification: one per confirmation of
// the date, minutes before the start, and recipient, so that a new date reminds again and the old
// one never does.
func EventReminderKey(confirmationID string, minutesBefore int) string {
	return string(TypeEventReminder) + ":" + confirmationID + ":" + strconv.Itoa(minutesBefore)
}

// EventStartedKey is the dedupe key of an event_started notification: one per confirmation of the
// date and recipient.
func EventStartedKey(confirmationID string) string {
	return string(TypeEventStarted) + ":" + confirmationID
}

// EventRoomUnavailableKey is the dedupe key of an event_room_unavailable notification: one per
// confirmation of the date, reason, and checkpoint (the confirmation, the day before, the start, or
// the end of the wait).
func EventRoomUnavailableKey(confirmationID, reason, checkpoint string) string {
	return string(TypeEventRoomUnavailable) + ":" + confirmationID + ":" + reason + ":" + checkpoint
}

// EventBoardPostedKey is the dedupe key of an event_board_posted notification: one per post of
// the board and recipient.
func EventBoardPostedKey(statusID string) string {
	return string(TypeEventBoardPosted) + ":" + statusID
}

// EventBlockedAttendeeKey is the dedupe key of an event_blocked_attendee notification: one per
// event, attendee whom the recipient blocks, and recipient, however often that attendee answers.
// It names the attendee, so it stays in the server, as every dedupe key does.
func EventBlockedAttendeeKey(gatheringID, attendeeAccountID string) string {
	return string(TypeEventBlockedAttendee) + ":" + gatheringID + ":" + attendeeAccountID
}

// EventAttendanceEndedKey is the dedupe key of an event_attendance_ended notification: one per event,
// time that the attendance ended, and recipient.
func EventAttendanceEndedKey(gatheringID string, endedAt time.Time) string {
	return string(TypeEventAttendanceEnded) + ":" + gatheringID + ":" + strconv.FormatInt(endedAt.UnixMilli(), 10)
}

// AdminHookAppealKey is the dedupe key of an admin_hook_appeal notification: one per appeal.
func AdminHookAppealKey(appealID string) string { return string(TypeAdminHookAppeal) + ":" + appealID }

// HookAppealDecidedKey is the dedupe key of a hook_appeal_decided notification: one per appeal,
// which is reviewed once.
func HookAppealDecidedKey(appealID string) string {
	return string(TypeHookAppealDecided) + ":" + appealID
}

// AdminAppealKey is the dedupe key of an admin_appeal notification: one per appeal.
func AdminAppealKey(appealID string) string { return string(TypeAdminAppeal) + ":" + appealID }

// Dismissal is the event that the recipient dismissed a notification (notification_dismissals).
// Dismissed notifications leave the list and the unread count.
type Dismissal struct {
	NotificationID string
	DismissedAt    time.Time
}

// ReadMarker is the newest notification an account has read (notification_read_markers, a
// current value). A notification with a greater ID is unread unless the account read it on its
// own (notification_reads), as Unread tells.
type ReadMarker struct {
	AccountID  string
	LastReadID string
}

// Unread is the one definition of an unread notification: the notification id is unread for
// the account of m when it is newer than the marker and the account did not read it on its own
// (read). The unread count, the delayed email, the count of a third-party token, the keyword
// filters of the count, and the accepted requests all read it; the queries of the unread
// notifications apply it in SQL.
func (m ReadMarker) Unread(id string, read bool) bool { return id > m.LastReadID && !read }

// ExclusionReason is why an exclusion hides a target's notifications from a viewer.
type ExclusionReason string

// Exclusion reasons.
const (
	// ExcludedBlock: the viewer blocks the target.
	ExcludedBlock ExclusionReason = "block"
	// ExcludedBlockedBy: the target blocks the viewer.
	ExcludedBlockedBy ExclusionReason = "blocked_by"
	// ExcludedMute: the viewer mutes the target with hide_notifications.
	ExcludedMute ExclusionReason = "mute"
)

// Exclusion hides the notifications whose source is TargetAccountID from ViewerAccountID while
// it is in force: until ExpiresAt, or for good when ExpiresAt is nil (notification_exclusions,
// a projection of the graph module's blocks and mutes). Reading the list and the unread count
// applies the exclusions in force at that time, so a block or mute also hides the notifications
// that came before it, and lifting it shows them again.
type Exclusion struct {
	ViewerAccountID string
	TargetAccountID string
	Reason          ExclusionReason
	ExpiresAt       *time.Time
}
