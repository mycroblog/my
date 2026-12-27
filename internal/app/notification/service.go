// SPDX-License-Identifier: AGPL-3.0-only

package notification

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/notification"
)

// Deps are the ports a Service uses.
type Deps struct {
	UnitOfWork uow.UnitOfWork
	Repository Repository
	Clock      kernel.Clock
	// IDs names the dismissals of the requests (DismissRequest).
	IDs kernel.IDGenerator
	// Staff reads the permissions of the recipients of the moderator notifications, which the
	// list leaves out once the recipient no longer holds them, and which offer the moderator rows
	// of the notification settings; nil holds none.
	Staff Staff
	// SupportersEnabled reports whether the supporter program is on, which offers the supporter
	// row of the notification settings; nil means it is off.
	SupportersEnabled func(ctx context.Context) (bool, error)
	// Announcements tells which announcements the users see now: the list leaves out the
	// notifications of the others (ADR-0125 §2). nil shows none of them.
	Announcements ShownAnnouncements
	// Filters judges the statuses of the unread notifications against the recipient's keyword
	// filters: the unread count leaves out those that a hide filter matches, which the list
	// leaves out too (ADR-0157 §7). nil judges none.
	Filters StatusFilters
	// Stream signals the account's streams once a read commits (stream.KindNotificationsRead);
	// nil signals none.
	Stream stream.Publisher
	// Push tells the account's subscriptions that ask for it of a read; nil tells none.
	Push *Pusher
}

// Reader is who reads notifications: a local account, on the device of a grant.
type Reader struct {
	AccountID string
	// TokenFamilyID is the grant that reads, whose own subscription is not told of the read; ""
	// tells every subscription.
	TokenFamilyID string
}

// ShownAnnouncements tells which server-wide announcements the users see now: published and
// within their window. *appinstance.Service implements it.
type ShownAnnouncements interface {
	ShownAnnouncementIDs(ctx context.Context) ([]string, error)
}

// Service runs the notification module's use cases of a local account's own notifications
// (FR-205): listing them, the read marker and unread count, and dismissing them. The projectors
// that create notifications are registered with RegisterProjectors.
type Service struct {
	d Deps
}

// NewService returns a Service on d.
func NewService(d Deps) *Service { return &Service{d: d} }

// Page sizes of the notification list.
const (
	DefaultPageLimit = 40
	MaxPageLimit     = 80
)

// Query selects a page of an account's notifications, newest first, or oldest first after a
// cursor (After).
type Query struct {
	// Types keeps only notifications of these types; empty keeps every type.
	Types []notification.Type
	// Before is the ID of the last notification of the previous page; "" starts at the newest.
	Before string
	// After, when set, pages forward instead: the page holds the notifications whose ID is
	// greater than After, oldest first, and Before is ignored. A reader that follows new
	// notifications passes the ID of the last one it has, so that a burst larger than a page
	// takes several pages and none is skipped.
	After string
	// Limit is the page size; zero or less means DefaultPageLimit, and it is capped at MaxPageLimit.
	Limit int
	// Omit is what the client that asks does not get.
	Omit Omit
}

// Omit is what the reads of an account's notifications leave out, whatever the account may see,
// because the client that asks does not get it. The zero Omit leaves out nothing.
type Omit struct {
	// Moderator leaves out every moderator notification: a third-party client does not get them
	// (ADR-0090 §4).
	Moderator bool
	// BlockedAttendees leaves out the event_blocked_attendee notifications, which tell that the
	// account blocks someone: a client that does not see its blocks does not get them.
	BlockedAttendees bool
}

// Omits reports whether o leaves out the notifications of type t.
func (o Omit) Omits(t notification.Type) bool {
	_, moderator := notification.ModeratorPermission(t)
	return moderator && o.Moderator || t == notification.TypeEventBlockedAttendee && o.BlockedAttendees
}

func (q Query) limit() int {
	switch {
	case q.Limit <= 0:
		return DefaultPageLimit
	case q.Limit > MaxPageLimit:
		return MaxPageLimit
	}
	return q.Limit
}

// List returns accountID's notifications that are not dismissed, newest first (oldest first
// with q.After). It leaves out
// the notifications from accounts that accountID blocks or is blocked by, or mutes with
// hide_notifications, at the time of reading, also those notified before the block or mute,
// and the notifications about deleted statuses. It also leaves out the moderator notifications
// whose permission (notification.ModeratorPermission) the roles of accountID's user no longer
// grant, and the notifications of the announcements that are withdrawn or ended.
// An unknown type in q.Types fails with notification.ErrInvalidType.
func (s *Service) List(ctx context.Context, accountID string, q Query) ([]notification.Notification, error) {
	for _, t := range q.Types {
		if !t.Valid() {
			return nil, fmt.Errorf("type %q: %w", t, notification.ErrInvalidType)
		}
	}
	hidden, err := s.hidden(ctx, accountID, q.Omit)
	if err != nil {
		return nil, err
	}
	if q.After != "" {
		return s.d.Repository.ListNotificationsAfter(ctx, accountID, q.Types, hidden, q.After, q.limit(), s.d.Clock.Now())
	}
	return s.d.Repository.ListNotifications(ctx, accountID, q.Types, hidden, q.Before, q.limit(), s.d.Clock.Now())
}

// Listed reports whether List would return accountID's notification id now: it exists for
// accountID, is not dismissed, and no block, mute, domain mute, deleted status, lost
// permission, or withdrawn or ended announcement hides it. The Web Push job checks it before sending.
func (s *Service) Listed(ctx context.Context, accountID, id string) (bool, error) {
	hidden, err := s.hidden(ctx, accountID, Omit{})
	if err != nil {
		return false, err
	}
	return s.d.Repository.NotificationListed(ctx, accountID, id, hidden, s.d.Clock.Now())
}

// Get returns accountID's notification id when List would return it now, as Listed tells;
// omit leaves out what Query.Omit does. A
// notification that is not accountID's, is dismissed, or that List leaves out fails with
// ErrNotFound.
func (s *Service) Get(ctx context.Context, accountID, id string, omit Omit) (notification.Notification, error) {
	hidden, err := s.hidden(ctx, accountID, omit)
	if err != nil {
		return notification.Notification{}, err
	}
	listed, err := s.d.Repository.NotificationListed(ctx, accountID, id, hidden, s.d.Clock.Now())
	if err != nil {
		return notification.Notification{}, err
	}
	if !listed {
		return notification.Notification{}, fmt.Errorf("notification %s of %s: %w", id, accountID, ErrNotFound)
	}
	var n notification.Notification
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		n, err = s.own(ctx, tx, accountID, id)
		return err
	})
	return n, err
}

// ReadMarker returns accountID's read marker; an account that has read nothing has a marker
// with an empty LastReadID.
func (s *Service) ReadMarker(ctx context.Context, accountID string) (notification.ReadMarker, error) {
	m, err := s.d.Repository.FindReadMarker(ctx, accountID)
	if errors.Is(err, ErrNotFound) {
		return notification.ReadMarker{AccountID: accountID}, nil
	}
	return m, err
}

// Unread reports whether accountID's notification id is unread now, as
// notification.ReadMarker.Unread defines it.
func (s *Service) Unread(ctx context.Context, accountID, id string) (bool, error) {
	read, err := s.ReadOf(ctx, accountID, []string{id})
	return !read[id], err
}

// ReadOf returns which of accountID's notifications ids are read, as the complement of
// notification.ReadMarker.Unread: at or behind the read marker, or read on their own (ReadOne).
func (s *Service) ReadOf(ctx context.Context, accountID string, ids []string) (map[string]bool, error) {
	m, err := s.ReadMarker(ctx, accountID)
	if err != nil {
		return nil, err
	}
	var past []string
	for _, id := range ids {
		if m.Unread(id, false) {
			past = append(past, id)
		}
	}
	own, err := s.d.Repository.ReadAmong(ctx, accountID, past)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = !m.Unread(id, slices.Contains(own, id))
	}
	return out, nil
}

// UnreadCount returns the number of accountID's notifications that List would return and that
// are unread (notification.ReadMarker.Unread); omit counts as Query.Omit lists. It
// leaves out the notifications whose status a hide keyword filter matches (Deps.Filters), which
// the client API leaves out of the list, so that no unread notification stays that cannot be
// read.
func (s *Service) UnreadCount(ctx context.Context, accountID string, omit Omit) (int64, error) {
	m, err := s.ReadMarker(ctx, accountID)
	if err != nil {
		return 0, err
	}
	hidden, err := s.hidden(ctx, accountID, omit)
	if err != nil {
		return 0, err
	}
	now := s.d.Clock.Now()
	n, err := s.d.Repository.CountNotificationsAfter(ctx, accountID, m.LastReadID, hidden, now)
	if err != nil || n == 0 {
		return n, err
	}
	filtered, err := s.unreadHidden(ctx, accountID, m.LastReadID, hidden, now)
	return max(n-filtered, 0), err
}

// hidden returns what the reads of accountID's notifications leave out now: the types of the
// moderator notifications that accountID's user no longer has the permission for, those that omit
// leaves out, and every announcement but those that the users see now.
func (s *Service) hidden(ctx context.Context, accountID string, omit Omit) (Hidden, error) {
	var granted []notification.Permission
	if s.d.Staff != nil && !omit.Moderator {
		var err error
		if granted, err = s.d.Staff.GrantedPermissions(ctx, accountID); err != nil {
			return Hidden{}, fmt.Errorf("notification: the permissions of %s: %w", accountID, err)
		}
	}
	h := Hidden{Types: notification.HiddenTypes(granted)}
	if omit.BlockedAttendees {
		h.Types = append(h.Types, notification.TypeEventBlockedAttendee)
	}
	if s.d.Announcements != nil {
		var err error
		if h.ShownAnnouncements, err = s.d.Announcements.ShownAnnouncementIDs(ctx); err != nil {
			return Hidden{}, fmt.Errorf("notification: the announcements shown: %w", err)
		}
	}
	return h, nil
}

// MarkRead marks the reader's notifications up to and including lastReadID as read, and
// returns the marker; the records of ReadOne that it passes are deleted. The marker only moves forward: marking an older notification changes
// nothing, so clients that report their positions concurrently never move it back.
// lastReadID must be one of the account's notifications (ErrNotFound otherwise).
func (s *Service) MarkRead(ctx context.Context, by Reader, lastReadID string) (notification.ReadMarker, error) {
	accountID := by.AccountID
	var moved bool
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if _, err := s.own(ctx, tx, accountID, lastReadID); err != nil {
			return err
		}
		var err error
		moved, err = s.d.Repository.AdvanceReadMarker(ctx, tx, notification.ReadMarker{AccountID: accountID, LastReadID: lastReadID})
		if err != nil || !moved {
			return err
		}
		return s.d.Push.enqueueRead(ctx, tx, by, s.d.Clock.Now())
	})
	if err != nil {
		return notification.ReadMarker{}, err
	}
	if moved {
		s.signalRead(accountID)
	}
	return s.ReadMarker(ctx, accountID)
}

// ReadOne marks one of the reader's notifications read wherever it is, for every client: it
// leaves the unread count. Marking it again, or one that the read marker already passed, changes
// nothing; a notification of another account fails with ErrNotFound. The marker deletes the
// record once it passes the notification (MarkRead).
func (s *Service) ReadOne(ctx context.Context, by Reader, notificationID string) error {
	accountID := by.AccountID
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if _, err := s.own(ctx, tx, accountID, notificationID); err != nil {
			return err
		}
		read, err := s.d.Repository.InsertRead(ctx, tx, accountID, notificationID)
		if err != nil || !read {
			return err
		}
		return s.d.Push.enqueueRead(ctx, tx, by, s.d.Clock.Now())
	})
	if err == nil {
		s.signalRead(accountID, notificationID)
	}
	return err
}

// ReadSeveral is ReadOne of the notifications ids, all of them or none: one that is not
// the reader's, or that omit leaves out, fails with ErrNotFound.
func (s *Service) ReadSeveral(ctx context.Context, by Reader, ids []string, omit Omit) error {
	accountID := by.AccountID
	ids = distinct(ids)
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := s.ownAll(ctx, tx, accountID, ids, omit); err != nil {
			return err
		}
		read, err := s.d.Repository.InsertReads(ctx, tx, accountID, ids)
		if err != nil || !read {
			return err
		}
		return s.d.Push.enqueueRead(ctx, tx, by, s.d.Clock.Now())
	})
	if err != nil {
		return err
	}
	for chunk := range slices.Chunk(ids, stream.MaxNotificationIDs) {
		s.signalRead(accountID, chunk...)
	}
	return nil
}

// signalRead tells accountID's streams, on its other tabs and devices, that it read
// notificationIDs, at most stream.MaxNotificationIDs, past its marker, or that its marker moved
// (none).
func (s *Service) signalRead(accountID string, notificationIDs ...string) {
	if s.d.Stream != nil {
		s.d.Stream.Publish(stream.Event{Kind: stream.KindNotificationsRead, AccountID: accountID, NotificationIDs: strings.Join(notificationIDs, ",")})
	}
}

// Dismiss dismisses one of accountID's notifications: it leaves the list and the unread count.
// Dismissing it again changes nothing; a notification of another account fails with ErrNotFound.
func (s *Service) Dismiss(ctx context.Context, accountID, notificationID string) error {
	d := notification.Dismissal{NotificationID: notificationID, DismissedAt: s.d.Clock.Now()}
	return s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if _, err := s.own(ctx, tx, accountID, notificationID); err != nil {
			return err
		}
		_, err := s.d.Repository.InsertDismissal(ctx, tx, d)
		return err
	})
}

// DismissSeveral is Dismiss of the notifications ids, all of them or none, with the failures of
// ReadSeveral.
func (s *Service) DismissSeveral(ctx context.Context, accountID string, ids []string, omit Omit) error {
	ids = distinct(ids)
	return s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := s.ownAll(ctx, tx, accountID, ids, omit); err != nil {
			return err
		}
		return s.d.Repository.InsertDismissals(ctx, tx, ids, s.d.Clock.Now())
	})
}

// distinct returns ids once each, in order.
func distinct(ids []string) []string { return slices.Compact(slices.Sorted(slices.Values(ids))) }

// ownAll fails with ErrNotFound unless each of the distinct ids is a notification of accountID,
// and that omit does not leave it out.
func (s *Service) ownAll(ctx context.Context, tx uow.Tx, accountID string, ids []string, omit Omit) error {
	types, err := s.d.Repository.TypesAmong(ctx, tx, accountID, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		t, ok := types[id]
		if !ok || omit.Omits(t) {
			return fmt.Errorf("notification %s of %s: %w", id, accountID, ErrNotFound)
		}
	}
	return nil
}

// own returns the notification id when it belongs to accountID.
func (s *Service) own(ctx context.Context, tx uow.Tx, accountID, id string) (notification.Notification, error) {
	n, err := s.d.Repository.Notification(ctx, tx, id)
	if err != nil {
		return notification.Notification{}, err
	}
	if n.RecipientAccountID != accountID {
		return notification.Notification{}, fmt.Errorf("notification %s of %s: %w", id, accountID, ErrNotFound)
	}
	return n, nil
}

// StatusNotified reports inside tx whether a notification is about a status, which keeps a
// remote status from the retention purge (ADR-0006).
func (s *Service) StatusNotified(ctx context.Context, tx uow.Tx, statusID string) (bool, error) {
	return s.d.Repository.StatusHasNotifications(ctx, tx, statusID)
}
