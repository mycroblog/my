// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/domain/gathering"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/notification"
)

// The reminders of the events and the events of the notifications (ADR-0161 §11, §12): how long
// before the start of an event that the user answered going or maybe it is reminded, under
// /preferences/event_reminders, and the event that an event_* notification carries.

// EventReminderSettings reads and changes the reminders of an account. *appgathering.Service
// implements it, next to Events.
type EventReminderSettings interface {
	Reminders(ctx context.Context, accountID string) (appgathering.Reminders, error)
	// SetReminders sets the reminders; nil restores the defaults.
	SetReminders(ctx context.Context, accountID string, minutes []int) (appgathering.Reminders, error)
}

// eventReminderSettings returns the reminders of the events, nil on a server without them.
func (s *Server) eventReminderSettings() EventReminderSettings {
	r, _ := s.o.Events.(EventReminderSettings)
	return r
}

func newEventReminders(r appgathering.Reminders) EventReminders {
	minutes := append([]int{}, r.Minutes...)
	return EventReminders{MinutesBefore: minutes, Defaults: r.Defaults}
}

// GetEventReminders implements getEventReminders.
func (s *Server) GetEventReminders(ctx context.Context, _ GetEventRemindersRequestObject) (GetEventRemindersResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	settings := s.eventReminderSettings()
	if settings == nil {
		body, headers := s.notFound(ctx)
		return GetEventRemindersdefaultApplicationProblemPlusJSONResponse{Body: body, Headers: headers, StatusCode: http.StatusNotFound}, nil
	}
	r, err := settings.Reminders(ctx, v.AccountID)
	if err != nil {
		return nil, fmt.Errorf("clientapi: the event reminders of %s: %w", v.AccountID, err)
	}
	cache := cacheNoStore
	return GetEventReminders200JSONResponse{Body: newEventReminders(r), Headers: GetEventReminders200ResponseHeaders{CacheControl: &cache}}, nil
}

// UpdateEventReminders implements updateEventReminders.
func (s *Server) UpdateEventReminders(ctx context.Context, req UpdateEventRemindersRequestObject) (UpdateEventRemindersResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	settings := s.eventReminderSettings()
	if settings == nil {
		body, headers := s.notFound(ctx)
		return UpdateEventRemindersdefaultApplicationProblemPlusJSONResponse{Body: body, Headers: headers, StatusCode: http.StatusNotFound}, nil
	}
	// minutes_before or defaults says what to do: a body with neither would turn the reminders
	// off without asking.
	var minutes []int
	switch {
	case req.Body != nil && req.Body.Defaults != nil && *req.Body.Defaults:
	case req.Body != nil && req.Body.MinutesBefore != nil:
		minutes = append([]int{}, *req.Body.MinutesBefore...)
	default:
		return UpdateEventRemindersdefaultApplicationProblemPlusJSONResponse(
			s.fieldProblem(ctx, "minutes_before", s.Localizer(ctx).ServerErrorsInvalidValue())), nil
	}
	r, err := settings.SetReminders(ctx, v.AccountID, minutes)
	if errors.Is(err, gathering.ErrInvalidReminders) {
		return UpdateEventRemindersdefaultApplicationProblemPlusJSONResponse(
			s.fieldProblem(ctx, "minutes_before", s.Localizer(ctx).ServerErrorsInvalidValue())), nil
	}
	if err != nil {
		return nil, fmt.Errorf("clientapi: update the event reminders of %s: %w", v.AccountID, err)
	}
	cache := cacheNoStore
	return UpdateEventReminders200JSONResponse{Body: newEventReminders(r), Headers: UpdateEventReminders200ResponseHeaders{CacheControl: &cache}}, nil
}

// notifiedEvents returns, by ID, the events of the notifications ns as the viewer sees them now,
// read together, without those that the viewer no longer sees; none when the server has no events. The
// event of an event_attendance_ended is left out even when the viewer sees it again: only its title
// goes with it (endedEventTitles).
func (s *Server) notifiedEvents(ctx context.Context, viewer Viewer, ns []notification.Notification) (map[string]Event, error) {
	if s.o.Events == nil || !viewer.Scope.Grants(identity.ScopeReadEvents) {
		return nil, nil
	}
	ids := notifiedIDs(ns, func(n notification.Notification) string {
		if n.Type == notification.TypeEventAttendanceEnded {
			return ""
		}
		return n.GatheringID
	})
	if len(ids) == 0 {
		return nil, nil
	}
	views, err := s.o.Events.VisibleAmong(ctx, viewer.AccountID, ids)
	if err != nil || len(views) == 0 {
		return nil, err
	}
	events, err := s.newEvents(ctx, views)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Event, len(events))
	for _, e := range events {
		out[e.Id] = e
	}
	return out, nil
}

// endedEventTitles returns, by the ID of the notification, the titles of the events of the
// event_attendance_ended among ns as of each notification, without those that are gone, read
// together; none without read:events.
func (s *Server) endedEventTitles(ctx context.Context, viewer Viewer, ns []notification.Notification) (map[string]string, error) {
	if s.o.Events == nil || !viewer.Scope.Grants(identity.ScopeReadEvents) {
		return nil, nil
	}
	var ids []string
	var asked []appgathering.TitleAt
	for _, n := range ns {
		if n.Type == notification.TypeEventAttendanceEnded {
			ids = append(ids, n.ID)
			asked = append(asked, appgathering.TitleAt{GatheringID: n.GatheringID, At: n.CreatedAt})
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	titles, err := s.o.Events.TitlesAt(ctx, asked)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(ids))
	for i, id := range ids {
		if titles[i] != "" {
			out[id] = titles[i]
		}
	}
	return out, nil
}
