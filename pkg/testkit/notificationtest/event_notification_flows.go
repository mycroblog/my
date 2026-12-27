// SPDX-License-Identifier: AGPL-3.0-only

package notificationtest

import (
	"testing"

	appgraph "github.com/mycroblog/my/internal/app/graph"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/notification"
)

// singleAccounts and singleRelationships are the ports of the projectors without the optional
// batches of the services that implement them.
type (
	singleAccounts      struct{ appnotification.Accounts }
	singleRelationships struct{ appnotification.Relationships }
)

// notificationEvents checks the notifications of the events (ADR-0161 §18), on ports with their
// batches and without them: a mute of the source hides no notification of a kind that passes a mute
// from the recipients who answered, and hides it from the others, and hides the other kinds from
// both; a block hides every kind from those who answered too; each comes once.
func notificationEvents(t *testing.T, e *notificationEnv) {
	ctx := t.Context()
	names := []string{"answered", "muting", "invited", "blocking", "blocked", "other"}
	alice := e.user(t, "alice")
	users := map[string]string{}
	var recipients []string
	for _, name := range names {
		users[name] = e.user(t, name)
		recipients = append(recipients, users[name])
	}
	answered := []string{users["answered"], users["muting"], users["blocking"], users["blocked"]}
	for _, name := range []string{"muting", "invited"} {
		if _, err := e.graph.Mute(ctx, users[name], alice, appgraph.MuteInput{HideNotifications: true}); err != nil {
			t.Fatalf("Mute = %v", err)
		}
	}
	if _, err := e.graph.Block(ctx, users["blocking"], alice); err != nil {
		t.Fatalf("Block = %v", err)
	}
	if _, err := e.graph.Block(ctx, alice, users["blocked"]); err != nil {
		t.Fatalf("Block = %v", err)
	}

	kinds := []struct {
		kind   appnotification.EventKind
		typ    notification.Type
		passes bool
	}{
		{appnotification.EventScheduleConfirmed, notification.TypeEventScheduleConfirmed, true},
		{appnotification.EventChanged, notification.TypeEventChanged, true},
		{appnotification.EventCanceled, notification.TypeEventCanceled, true},
		{appnotification.EventReminder, notification.TypeEventReminder, true},
		{appnotification.EventStarted, notification.TypeEventStarted, true},
		{appnotification.EventInvited, notification.TypeEventInvited, false},
		{appnotification.EventBoardPosted, notification.TypeEventBoardPosted, false},
	}
	for _, ports := range []struct {
		name          string
		accounts      appnotification.Accounts
		relationships appnotification.Relationships
	}{
		{"batches", e.Accounts, e.graph},
		{"no batches", singleAccounts{e.Accounts}, singleRelationships{e.graph}},
		{"no batch of the accounts", singleAccounts{e.Accounts}, e.graph},
		{"no batch of the relationships", e.Accounts, singleRelationships{e.graph}},
	} {
		n := appnotification.NewGatheringNotifier(appnotification.ProjectorDeps{
			Repository: e.nh.Notifications, Accounts: ports.accounts, Relationships: ports.relationships, Reach: e.reach, IDs: e.IDs,
		})
		for _, k := range kinds {
			event := e.IDs.NewID()
			notice := appnotification.EventNotice{
				Kind: k.kind, GatheringID: event, SourceAccountID: alice, Ref: e.IDs.NewID(), At: e.Clock.Now(), Answered: answered,
			}
			for range 2 {
				if err := e.nh.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return n.NotifyEventTx(ctx, tx, notice, recipients) }); err != nil {
					t.Fatalf("%s: NotifyEventTx(%s) = %v", ports.name, k.kind, err)
				}
			}
			for _, name := range names {
				want := 0
				if name == "answered" || name == "other" || name == "muting" && k.passes {
					want = 1
				}
				got := 0
				for _, l := range e.list(t, users[name], k.typ) {
					if l.GatheringID == event {
						got++
					}
				}
				if got != want {
					t.Errorf("%s: %s has %d %s, want %d", ports.name, name, got, k.typ, want)
				}
			}
		}
	}
}
