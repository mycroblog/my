// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"errors"
	"testing"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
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
