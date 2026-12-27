// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"errors"
	"testing"
	"time"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/domain/gathering"
	domainnotification "github.com/mycroblog/my/internal/domain/notification"
)

// TestEventOrganizerKeepsItsEventAcrossABlock checks ADR-0161 §9 and §18 through the app: a block
// between the organizer and a co-organizer, either way, takes the event from the co-organizer and
// not from the organizer, who still reads, changes, and cancels it.
func TestEventOrganizerKeepsItsEventAcrossABlock(t *testing.T) {
	t.Parallel()
	for name, pair := range map[string][2]string{
		"the organizer blocks":    {"alice", "bob"},
		"the co-organizer blocks": {"bob", "alice"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEventEnv(t, "bob")
			ctx := t.Context()
			if _, err := e.app.Events.AssignCoorganizer(ctx, e.ids["alice"], e.event.ID, e.ids["bob"]); err != nil {
				t.Fatalf("AssignCoorganizer = %v", err)
			}
			if _, err := e.app.Graph.Block(ctx, e.ids[pair[0]], e.ids[pair[1]]); err != nil {
				t.Fatal(err)
			}
			if v, err := e.app.Events.Get(ctx, e.ids["alice"], e.event.ID); err != nil || !v.Viewer.Board.Writes {
				t.Errorf("Get(the organizer) = %+v, %v; want the event and its board", v.Viewer, err)
			}
			if _, err := e.app.Events.Get(ctx, e.ids["bob"], e.event.ID); !errors.Is(err, appgathering.ErrNotFound) {
				t.Errorf("Get(the co-organizer) = %v, want ErrNotFound", err)
			}
			title := "Chess night"
			if _, err := e.app.Events.Update(ctx, e.ids["alice"], e.event.ID, appgathering.Patch{Title: &title}); err != nil {
				t.Errorf("Update = %v", err)
			}
			if _, err := e.app.Events.Cancel(ctx, e.ids["alice"], e.event.ID, ""); err != nil {
				t.Errorf("Cancel = %v", err)
			}
		})
	}
}

// TestEventRoomUnavailableReachesTheOrganizerAcrossABlock checks ADR-0161 §9 and §10 through the
// app: after a block between the organizer and a co-organizer, either way, the organizer still gets
// event_room_unavailable when the room of the event cannot open, and the co-organizer nothing of the room.
func TestEventRoomUnavailableReachesTheOrganizerAcrossABlock(t *testing.T) {
	t.Parallel()
	for name, pair := range map[string][2]string{
		"the organizer blocks":    {"bob", "carol"},
		"the co-organizer blocks": {"carol", "bob"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newVoiceEventEnv(t, "bob", "carol")
			ctx := t.Context()
			// The room of alice's event is the one that the server allows.
			e.createVoiceEvent(t, "alice", gathering.VisibilityPublic, 3*time.Hour)
			e.event = e.createVoiceEvent(t, "bob", gathering.VisibilityPublic, 3*time.Hour+10*time.Minute)
			if _, err := e.app.Events.AssignCoorganizer(ctx, e.ids["bob"], e.event.ID, e.ids["carol"]); err != nil {
				t.Fatalf("AssignCoorganizer = %v", err)
			}
			if _, err := e.app.Graph.Block(ctx, e.ids[pair[0]], e.ids[pair[1]]); err != nil {
				t.Fatal(err)
			}
			e.drain(t)
			e.at(t, 3*time.Hour+time.Minute)
			e.at(t, 3*time.Hour+11*time.Minute)
			wantNotices(t, "bob", e.notices(t, "bob"), eventNotice{
				domainnotification.TypeEventRoomUnavailable,
				domainnotification.EventRoomUnavailableKey(e.event.Confirmation.ID, string(gathering.RoomTooManyRooms), string(gathering.CheckpointStart)),
			})
			for _, n := range e.notices(t, "carol") {
				// She may hear that she can no longer attend (event_attendance_ended), and of no room.
				if n.Type != domainnotification.TypeEventAttendanceEnded {
					t.Errorf("carol: notification %+v, want none of the room", n)
				}
			}
		})
	}
}
