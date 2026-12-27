// SPDX-License-Identifier: AGPL-3.0-only

package notification

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/internal/i18n"
)

// The notifications of the events of the local users (ADR-0161 §11): the gathering module calls
// GatheringNotifier inside the transactions of its jobs, which decide the recipients when they
// run and check that each one sees the event, but for the event_attendance_ended, whose recipients
// no longer do. Every notification of an event but
// event_room_unavailable, the server's notice to the organizer of its own event,
// event_attendance_ended, and
// event_blocked_attendee, its notice of someone the recipient blocks, which names nobody, is from an
// account (the organizer, or the account that invited), so the exclusions of the other
// notifications from accounts apply: none to the source itself or to a remote or deactivated account, none when
// either blocks the other or the recipient mutes the source with hide_notifications, none from a
// source with unsolicited_reach to a recipient who does not follow it. A mute does not keep the
// date, the changes, and the cancellation of an event from a recipient who answered it
// (EventNotice.Answered). The notification policy
// (ADR-0158) does not hold them: they are about events the recipient answered or was invited to.
// Their messages and emails name the title of the event and never its places.

// EventMail is what words a notification of an event as of the notification: the title, the start
// in the event's time zone, its hosts, and for a reminder how long before the start it is.
type EventMail struct {
	Title    string    `json:"title"`
	StartsAt time.Time `json:"starts_at"`
	// TimeZone is the IANA name of the event's time zone.
	TimeZone string `json:"time_zone"`
	// OrganizerID and CoorganizerIDs are the hosts that the email names.
	OrganizerID    string   `json:"organizer_id,omitempty"`
	CoorganizerIDs []string `json:"coorganizer_ids,omitempty"`
	// MinutesBefore is how long before the start an event_reminder is.
	MinutesBefore int `json:"minutes_before,omitempty"`
}

// EventKind is which notification of an event an EventNotice is.
type EventKind string

// Event kinds, one per notification type of the events.
const (
	EventInvited           EventKind = "invited"
	EventScheduleConfirmed EventKind = "schedule_confirmed"
	EventChanged           EventKind = "changed"
	EventCanceled          EventKind = "canceled"
	EventReminder          EventKind = "reminder"
	EventStarted           EventKind = "started"
	EventRoomUnavailable   EventKind = "room_unavailable"
	EventBoardPosted       EventKind = "board_posted"
	EventBlockedAttendee   EventKind = "blocked_attendee"
	EventAttendanceEnded   EventKind = "attendance_ended"
)

// EventNotice is a notification of an event to many recipients: everything but the recipient.
type EventNotice struct {
	Kind        EventKind
	GatheringID string
	// SourceAccountID is the account the notification is from.
	SourceAccountID string
	// Ref is what the notification is about, which its dedupe key names: the invitation of an
	// invited, the revision or the confirmation of a changed, the post of a board_posted, which the
	// notification is about too, the attendee whom the recipients of a blocked_attendee block, and
	// the confirmation of the others. The event of a canceled
	// needs none, nor does an attendance_ended, which At tells apart.
	Ref string
	// Reason and Checkpoint are why the room of a room_unavailable cannot open and when the server
	// found it out.
	Reason, Checkpoint string
	At                 time.Time
	// Answered are those of the recipients who answer going or maybe to the event, or answered its
	// date poll: no mute of the source, made before the notification or after it, hides from them
	// the notifications of the kinds whose type passes a mute (notification.Type.PassesMute,
	// ADR-0161 §18). The other recipients, and the other kinds, are subject to it.
	Answered []string
	Mail     EventMail
}

// typeAndKey returns the notification type of n and its dedupe key; ok is false for an unknown
// kind.
func (n EventNotice) typeAndKey() (notification.Type, string, bool) {
	switch n.Kind {
	case EventInvited:
		return notification.TypeEventInvited, notification.EventInvitedKey(n.Ref), true
	case EventScheduleConfirmed:
		return notification.TypeEventScheduleConfirmed, notification.EventScheduleConfirmedKey(n.Ref), true
	case EventChanged:
		return notification.TypeEventChanged, notification.EventChangedKey(n.Ref), true
	case EventCanceled:
		return notification.TypeEventCanceled, notification.EventCanceledKey(n.GatheringID), true
	case EventReminder:
		return notification.TypeEventReminder, notification.EventReminderKey(n.Ref, n.Mail.MinutesBefore), true
	case EventStarted:
		return notification.TypeEventStarted, notification.EventStartedKey(n.Ref), true
	case EventRoomUnavailable:
		return notification.TypeEventRoomUnavailable, notification.EventRoomUnavailableKey(n.Ref, n.Reason, n.Checkpoint), true
	case EventBoardPosted:
		return notification.TypeEventBoardPosted, notification.EventBoardPostedKey(n.Ref), true
	case EventBlockedAttendee:
		return notification.TypeEventBlockedAttendee, notification.EventBlockedAttendeeKey(n.GatheringID, n.Ref), true
	case EventAttendanceEnded:
		return notification.TypeEventAttendanceEnded, notification.EventAttendanceEndedKey(n.GatheringID, n.At), true
	}
	return "", "", false
}

// ErrUnknownEventKind reports an EventNotice of no known kind.
var ErrUnknownEventKind = errors.New("notification: unknown kind of a notification of an event")

// GatheringNotifier creates the notifications of the events.
type GatheringNotifier struct {
	p *projector
}

// NewGatheringNotifier returns a GatheringNotifier on the ports of the projectors.
func NewGatheringNotifier(d ProjectorDeps) *GatheringNotifier {
	return &GatheringNotifier{p: &projector{d: d}}
}

// NotifyEventTx tells each of recipientIDs inside tx of the notice n, once per recipient and
// dedupe key, with a number of queries that does not grow with them.
func (g *GatheringNotifier) NotifyEventTx(ctx context.Context, tx uow.Tx, n EventNotice, recipientIDs []string) error {
	t, key, ok := n.typeAndKey()
	if !ok {
		return ErrUnknownEventKind
	}
	mail := n.Mail
	one := notification.Notification{
		SourceAccountID: n.SourceAccountID, Type: t, GatheringID: n.GatheringID, DedupeKey: key, CreatedAt: n.At,
	}
	if t == notification.TypeEventBoardPosted {
		// The post of the board, which the Web Push message and the email check that the
		// recipient still reads when they are sent, and whose deletion hides the notification.
		one.StatusID = n.Ref
	}
	var passing, others []string
	for _, id := range recipientIDs {
		if t.PassesMute() && slices.Contains(n.Answered, id) {
			passing = append(passing, id)
		} else {
			others = append(others, id)
		}
	}
	complete := func(job *pushJob) { job.Event = &mail }
	if err := g.p.notifyAllWith(ctx, tx, one, others, complete); err != nil {
		return err
	}
	one.PassesMute = true
	return g.p.notifyAllWith(ctx, tx, one, passing, complete)
}

// The units of the time before the start of a reminder, as push.event_reminder selects them.
const (
	reminderDay    = "day"
	reminderHour   = "hour"
	reminderMinute = "minute"
)

// reminderUnit returns how a reminder minutes before the start reads: in days or hours when it is
// a whole number of them, in minutes otherwise.
func reminderUnit(minutes int) (unit string, count int) {
	switch {
	case minutes > 0 && minutes%(24*60) == 0:
		return reminderDay, minutes / (24 * 60)
	case minutes > 0 && minutes%60 == 0:
		return reminderHour, minutes / 60
	}
	return reminderMinute, minutes
}

// describeEvent returns the title of the Web Push message of a notification of an event, from
// name (the source account) when it names one.
func describeEvent(l *i18n.Localizer, n Wording, name string) string {
	title := l.ServerPushEventUntitled()
	minutes := 0
	if n.Event != nil {
		if n.Event.Title != "" {
			title = n.Event.Title
		}
		minutes = n.Event.MinutesBefore
	}
	switch n.Type {
	case notification.TypeEventInvited:
		return l.ServerPushEventInvited(i18n.ServerPushEventInvitedArgs{Name: name, Title: title})
	case notification.TypeEventScheduleConfirmed:
		return l.ServerPushEventScheduleConfirmed(title)
	case notification.TypeEventChanged:
		return l.ServerPushEventChanged(title)
	case notification.TypeEventCanceled:
		return l.ServerPushEventCanceled(title)
	case notification.TypeEventReminder:
		unit, count := reminderUnit(minutes)
		return l.ServerPushEventReminder(i18n.ServerPushEventReminderArgs{Unit: unit, Count: count, Title: title})
	case notification.TypeEventStarted:
		return l.ServerPushEventStarted(title)
	case notification.TypeEventBoardPosted:
		return l.ServerPushEventBoardPosted(i18n.ServerPushEventBoardPostedArgs{Name: name, Title: title})
	case notification.TypeEventBlockedAttendee:
		return l.ServerPushEventBlockedAttendee(title)
	case notification.TypeEventAttendanceEnded:
		return l.ServerPushEventAttendanceEnded(title)
	default:
		return l.ServerPushEventRoomUnavailable(title)
	}
}

// eventWhenLayout is how an email writes the start of an event: in the event's time zone, whose
// name follows it.
const eventWhenLayout = "2006-01-02 15:04"

// EventWhen returns the start of an event as its emails write it: in the time zone named zone,
// followed by the zone's name, or in UTC when the zone does not load.
func EventWhen(startsAt time.Time, zone string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" {
		loc, zone = time.UTC, "UTC"
	}
	return startsAt.In(loc).Format(eventWhenLayout) + " (" + zone + ")"
}

// EventDetails returns the paragraphs that the email of a notification of an event adds below
// its subject: the start, the organizer, and the co-organizers, named by names, as far as m has them.
// An event_attendance_ended has none: the subject is all it says. It never says
// where the event is held, since emails are forwarded and kept (ADR-0161 §11).
func EventDetails(l *i18n.Localizer, m *EventMail, names map[string]string) []string {
	if m == nil {
		return nil
	}
	var out []string
	if !m.StartsAt.IsZero() {
		out = append(out, l.ServerMailEventWhen(EventWhen(m.StartsAt, m.TimeZone)))
	}
	if name := names[m.OrganizerID]; name != "" {
		out = append(out, l.ServerMailEventOrganizer(name))
	}
	for _, id := range m.CoorganizerIDs {
		if name := names[id]; name != "" {
			out = append(out, l.ServerMailEventCoorganizer(name))
		}
	}
	return out
}

// eventHostNames returns the names of the hosts of m, as a message names an account; a host that
// is gone has none.
func eventHostNames(ctx context.Context, audience PushAudience, m *EventMail) (map[string]string, error) {
	out := map[string]string{}
	if m == nil {
		return out, nil
	}
	for _, id := range append([]string{m.OrganizerID}, m.CoorganizerIDs...) {
		if id == "" {
			continue
		}
		a, err := audience.Account(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return nil, err
		}
		name := a.DisplayName
		if name == "" {
			name = "@" + a.Acct
		}
		out[id] = name
	}
	return out, nil
}
