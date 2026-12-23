// SPDX-License-Identifier: AGPL-3.0-only

package notification

import (
	"context"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/notification"
)

// ErrNotFound reports that no row matches a lookup, or a notification that does not belong to
// the account acting on it.
var ErrNotFound = kernel.NotFound("notification: not found")

// ReadNotification is a notification that its recipient read on its own.
type ReadNotification struct {
	ID   string
	Type notification.Type
}

// Repository is the persistence port of the notification module: notifications, their
// dismissals, read markers, the exclusions projected from the graph module's blocks, mutes, and
// domain mutes, and the statuses that the content module deleted. The database
// adapters implement it and pass notificationtest.NotificationContract, and the flows of the use cases on
// them are notificationtest.NotificationFlows (internal/flowtest/notification).
//
// Methods that take a uow.Tx run inside that transaction; the others read committed data outside
// any transaction. Lookups that find nothing return an error wrapping ErrNotFound.
type Repository interface {
	SubscriptionRepository
	ThreadMuteRepository
	PolicyRepository

	// InsertNotification inserts a notification and reports false, writing nothing, when the
	// recipient already has one with the same dedupe key.
	InsertNotification(ctx context.Context, tx uow.Tx, n notification.Notification) (bool, error)
	// InsertNotificationsFor inserts with one statement, for each of recipients, n with the ID at
	// the same index of ids and its recipient, as InsertNotification inserts each, and returns
	// the recipients it inserted one for.
	InsertNotificationsFor(ctx context.Context, tx uow.Tx, n notification.Notification, ids, recipients []string) (map[string]bool, error)
	// InsertNotificationsForEach is InsertNotificationsFor of ns, which differ by their ID,
	// recipient, source, source domain, severance, dedupe key, and time, and share every other
	// field with ns[0]; it returns, by ID, those it inserted.
	InsertNotificationsForEach(ctx context.Context, tx uow.Tx, ns []notification.Notification) (map[string]bool, error)
	// AddErrorGroupNotice adds one admin_error_group notice to the hour that starts at hour, in
	// tx, and returns the hour's notices with it; concurrent transactions each add theirs.
	AddErrorGroupNotice(ctx context.Context, tx uow.Tx, hour time.Time) (int64, error)
	// ErrorGroupNotices returns the admin_error_group notices of the hour that starts at hour.
	ErrorGroupNotices(ctx context.Context, hour time.Time) (int64, error)
	// ErrorGroupNoticesOf returns the notices of each of hours that has some, by the hour in UTC,
	// as ErrorGroupNotices returns those of one, with one query.
	ErrorGroupNoticesOf(ctx context.Context, hours []time.Time) (map[time.Time]int64, error)
	// DeleteErrorGroupNoticesBefore deletes the notices of the hours that start before before, in
	// one statement outside any transaction, and returns how many hours it deleted.
	DeleteErrorGroupNoticesBefore(ctx context.Context, before time.Time) (int64, error)
	// Notification returns a notification by ID.
	Notification(ctx context.Context, tx uow.Tx, id string) (notification.Notification, error)
	// InsertDismissal inserts a dismissal and reports false, writing nothing, when the
	// notification is already dismissed.
	InsertDismissal(ctx context.Context, tx uow.Tx, d notification.Dismissal) (bool, error)
	// DismissByDedupeKey dismisses the notification of the recipient with dedupeKey at at, if
	// there is one that is not dismissed.
	DismissByDedupeKey(ctx context.Context, tx uow.Tx, recipientAccountID, dedupeKey string, at time.Time) error
	// AdvanceReadMarker sets the account's marker to m.LastReadID unless it is already there or
	// past it, and reports whether it moved. It deletes the account's reads (InsertRead) up to
	// and including m.LastReadID either way, which the marker now covers.
	AdvanceReadMarker(ctx context.Context, tx uow.Tx, m notification.ReadMarker) (bool, error)
	// InsertRead records that the account read its notification notificationID on its own;
	// recording it again, or one that the account's marker is at or past, writes nothing and
	// reports false.
	InsertRead(ctx context.Context, tx uow.Tx, accountID, notificationID string) (bool, error)
	// TypesAmong returns inside tx the types of those of ids that are notifications of accountID,
	// by ID.
	TypesAmong(ctx context.Context, tx uow.Tx, accountID string, ids []string) (map[string]notification.Type, error)
	// InsertDismissals is InsertDismissal of several notifications, dismissed at at.
	InsertDismissals(ctx context.Context, tx uow.Tx, ids []string, at time.Time) error
	// InsertReads is InsertRead of several notifications; it reports whether it wrote any.
	InsertReads(ctx context.Context, tx uow.Tx, accountID string, ids []string) (bool, error)
	// NewestReads returns up to limit of the notifications that the account read on its own
	// (InsertRead) and its marker has not passed, newest first.
	NewestReads(ctx context.Context, accountID string, limit int) ([]ReadNotification, error)
	// SaveNotificationSettings stores the account's choices of settings (FR-210), replacing an
	// earlier choice of the same group and channel, as chosen at at.
	SaveNotificationSettings(ctx context.Context, tx uow.Tx, settings []notification.Setting, at time.Time) error
	// NotificationSettingsTx returns inside tx the settings that the account chose, in order of
	// group and channel.
	NotificationSettingsTx(ctx context.Context, tx uow.Tx, accountID string) ([]notification.Setting, error)
	// NotificationSettingsOfTx returns inside tx the saved settings of each of accountIDs that has
	// some, by account, as NotificationSettingsTx returns those of one, with one query.
	NotificationSettingsOfTx(ctx context.Context, tx uow.Tx, accountIDs []string) (map[string][]notification.Setting, error)
	// NotificationSettings is NotificationSettingsTx outside any transaction.
	NotificationSettings(ctx context.Context, accountID string) ([]notification.Setting, error)

	// Projections, written only by this module's projectors.

	// UpsertExclusion inserts an exclusion, or replaces the expiry of the one with the same
	// viewer, target, and reason.
	UpsertExclusion(ctx context.Context, tx uow.Tx, x notification.Exclusion) error
	// UpsertExclusions is UpsertExclusion of each of xs, with one statement.
	UpsertExclusions(ctx context.Context, tx uow.Tx, xs []notification.Exclusion) error
	// DeleteExclusionsOf is DeleteExclusion of the pairs (viewerIDs[i], targetIDs[i]) for reason.
	DeleteExclusionsOf(ctx context.Context, tx uow.Tx, viewerIDs, targetIDs []string, reason notification.ExclusionReason) error
	// DeleteExclusion deletes the exclusion of the viewer, target, and reason, if any.
	DeleteExclusion(ctx context.Context, tx uow.Tx, viewerAccountID, targetAccountID string, reason notification.ExclusionReason) error
	// InsertDomainExclusion records that the viewer mutes a domain and its subdomains, which
	// hides the notifications whose source domain it covers; recording it again changes nothing.
	InsertDomainExclusion(ctx context.Context, tx uow.Tx, viewerAccountID, domain string) error
	// DeleteDomainExclusion deletes the viewer's exclusion of a domain, if any.
	DeleteDomainExclusion(ctx context.Context, tx uow.Tx, viewerAccountID, domain string) error
	// DomainExcluded reports whether an exclusion of the viewer covers domain: the domain itself
	// or one of its parent domains.
	DomainExcluded(ctx context.Context, tx uow.Tx, viewerAccountID, domain string) (bool, error)
	// DomainExcludedAmong returns the viewers among viewerAccountIDs for whom DomainExcluded is
	// true, with one query.
	DomainExcludedAmong(ctx context.Context, tx uow.Tx, viewerAccountIDs []string, domain string) (map[string]bool, error)
	// InsertDeletedStatus records that a status is deleted, so that the notifications about it
	// are no longer visible. Recording it again changes nothing.
	InsertDeletedStatus(ctx context.Context, tx uow.Tx, statusID string) error
	// RecordDeletedStatuses is recordDeletedStatus of each of statusIDs: it inserts those that a
	// notification is about, with one read and one insert.
	RecordDeletedStatuses(ctx context.Context, tx uow.Tx, statusIDs []string) error
	// DeleteAllExclusions (with the domain exclusions) and DeleteAllDeletedStatuses empty the
	// projections, for a rebuild.
	DeleteAllExclusions(ctx context.Context, tx uow.Tx) error
	DeleteAllDeletedStatuses(ctx context.Context, tx uow.Tx) error
	// ListNotifiedStatusIDs returns every status that a notification, dismissed or not, is
	// about, in order, for rebuilding notification_deleted_statuses.
	ListNotifiedStatusIDs(ctx context.Context, tx uow.Tx) ([]string, error)

	// Lookups.

	// ListNotifications returns the recipient's visible notifications, newest first, starting
	// after the notification ID before ("" for the newest) and returning at most limit
	// notifications. A non-empty types keeps only notifications of those types, and hidden
	// leaves out the notifications of its types and of the announcements it does not show. A
	// notification is visible when it is not dismissed, no exclusion of the recipient that is in
	// force at now has its source as the target, no domain exclusion of the recipient covers its
	// source domain, and its status, if any, is not recorded as deleted.
	ListNotifications(ctx context.Context, recipientAccountID string, types []notification.Type, hidden Hidden, before string, limit int, now time.Time) ([]notification.Notification, error)
	// ListNotificationsAfter is ListNotifications in the other direction: the recipient's
	// visible notifications whose ID is greater than after, oldest first, at most limit.
	ListNotificationsAfter(ctx context.Context, recipientAccountID string, types []notification.Type, hidden Hidden, after string, limit int, now time.Time) ([]notification.Notification, error)
	// NotificationListed reports whether the notification id is the recipient's and visible
	// as in ListNotifications with hidden.
	NotificationListed(ctx context.Context, recipientAccountID, id string, hidden Hidden, now time.Time) (bool, error)
	// CountNotificationsAfter counts the recipient's visible notifications, as in
	// ListNotifications with hidden, whose ID is greater than after ("" counts them all) and that
	// the recipient did not read on its own (InsertRead): with the marker as after, the unread
	// ones of notification.ReadMarker.Unread.
	CountNotificationsAfter(ctx context.Context, recipientAccountID, after string, hidden Hidden, now time.Time) (int64, error)
	// ReadAmong returns those of ids that the account read on its own (InsertRead), in order of
	// ID.
	ReadAmong(ctx context.Context, accountID string, ids []string) ([]string, error)
	// UnreadNotificationStatuses returns the status of each of the newest limit notifications that
	// CountNotificationsAfter counts and that have a status, once per notification, newest first.
	UnreadNotificationStatuses(ctx context.Context, recipientAccountID, after string, hidden Hidden, now time.Time, limit int) ([]string, error)
	// FindReadMarker returns an account's read marker; ErrNotFound means it has read nothing.
	FindReadMarker(ctx context.Context, accountID string) (notification.ReadMarker, error)
	// StatusHasNotifications reports whether a notification, dismissed or not, is about the status.
	StatusHasNotifications(ctx context.Context, tx uow.Tx, statusID string) (bool, error)
}

// Hidden is what the reads of the notifications leave out besides the dismissals, the
// exclusions, and the deleted statuses, as of the moment of reading.
type Hidden struct {
	// Types are the moderator types whose permission the recipient's roles no longer grant.
	Types []notification.Type
	// ShownAnnouncements are the announcements that the users see now: the notifications of
	// the other announcements (withdrawn or ended) are left out (ADR-0125 §2).
	ShownAnnouncements []string
}
