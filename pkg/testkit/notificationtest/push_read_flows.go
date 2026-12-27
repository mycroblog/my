// SPDX-License-Identifier: AGPL-3.0-only

package notificationtest

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/pkg/testkit"
)

// pushMaxPayload is the largest plaintext of a message (RFC 8291 §4).
const pushMaxPayload = 3993

// notificationPushReads checks the messages about reads: to the subscriptions that ask for them,
// except the one of the grant that read; one for the reads of a few seconds, with the state after
// the last; none for a request that changes nothing; without the moderator notifications to a
// third-party client; and of low urgency, on one topic, within the size of a message.
func notificationPushReads(t *testing.T, e *notificationEnv) {
	ctx := t.Context()
	alice, bob := e.user(t, "alice"), e.user(t, "bob")
	e.staff.set(alice, notification.PermissionManageReports)
	repo, ok := e.nh.Notifications.(appnotification.PushRepository)
	if !ok {
		t.Fatal("the notification repository is no PushRepository")
	}
	outbox, sender, jobs := &testkit.RecordingOutbox{}, &stubPushSender{outcome: appnotification.PushDelivered}, &queue.JobHandlerRegistry{}
	svc := appnotification.NewService(appnotification.Deps{
		UnitOfWork: e.nh.UnitOfWork, Repository: e.nh.Notifications, Clock: e.Clock, IDs: e.IDs, Staff: e.staff,
		Push: &appnotification.Pusher{Repository: repo, Outbox: outbox},
	})
	pushes := appnotification.NewPushService(appnotification.PushDeps{
		UnitOfWork: e.nh.UnitOfWork, Repository: repo, Clock: e.Clock, IDs: e.IDs, Sender: sender, Reads: svc, Host: testkit.ContractHost,
		Audience: &stubPushAudience{thirdParty: map[string]bool{testkit.NamedID("app"): true}},
	})
	pushes.RegisterPushJobs(jobs)
	subscribe := func(account, family string, reads bool) string {
		t.Helper()
		s, err := pushes.Subscribe(ctx, appnotification.SubscribeInput{
			AccountID: account, TokenFamilyID: testkit.NamedID(family), Endpoint: "https://push.example.net/" + family,
			KeyP256DH: contractPushP256DH, KeyAuth: contractPushAuth, Alerts: []notification.Type{notification.TypeFavourite}, NotificationsRead: reads,
		})
		if err != nil {
			t.Fatalf("Subscribe(%s) = %v", family, err)
		}
		return s.ID
	}
	// run runs the jobs enqueued since the last run as the queue does, one per idempotency key, at
	// the time each asks for, and returns the messages that they send, by subscription.
	run := func() map[string][]appnotification.PushReadPayload {
		t.Helper()
		handler, _, _ := jobs.Lookup(appnotification.JobPush)
		seen, out := map[string]bool{}, map[string][]appnotification.PushReadPayload{}
		for _, j := range outbox.Take() {
			if j.IdempotencyKey == "" || seen[j.IdempotencyKey] {
				continue
			}
			seen[j.IdempotencyKey] = true
			if !j.RunAt.After(e.Clock.Now()) {
				t.Errorf("a message about reads runs at %v, want after now, %v", j.RunAt, e.Clock.Now())
			}
			var target struct {
				SubscriptionID string `json:"subscription_id"`
			}
			if err := json.Unmarshal(j.Payload, &target); err != nil {
				t.Fatal(err)
			}
			before := len(sender.sent())
			if r := handler(ctx, queue.Job{ID: e.IDs.NewID(), Type: j.Type, Payload: j.Payload, Attempt: 1}); !r.IsDone() {
				t.Fatalf("push = %+v", r)
			}
			for _, m := range sender.sent()[before:] {
				var p appnotification.PushReadPayload
				if err := json.Unmarshal(m.Payload, &p); err != nil {
					t.Fatal(err)
				}
				if p.Type != "notifications_read" || m.Urgency != appnotification.PushUrgencyLow || m.Topic != "notifications_read" || len(m.Payload) > pushMaxPayload {
					t.Errorf("message = %+v of %d bytes, want notifications_read of low urgency", m, len(m.Payload))
				}
				out[target.SubscriptionID] = append(out[target.SubscriptionID], p)
			}
		}
		e.Clock.Advance(time.Minute)
		return out
	}
	expect := func(step string, want map[string][]appnotification.PushReadPayload) {
		t.Helper()
		if got := run(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: messages = %+v, want %+v", step, got, want)
		}
	}
	type messages = map[string][]appnotification.PushReadPayload
	state := func(last string, unread int64, ids ...string) []appnotification.PushReadPayload {
		return []appnotification.PushReadPayload{{Type: "notifications_read", LastReadID: last, UnreadCount: unread, IDs: ids}}
	}

	phone, app := subscribe(alice, "phone", true), subscribe(alice, "app", true)
	subscribe(alice, "browser", false)
	subscribe(alice, "computer", true)
	subscribe(bob, "bob", true)
	computer := appnotification.Reader{AccountID: alice, TokenFamilyID: testkit.NamedID("computer")}

	filed := appmoderation.ReportFiled{FirstOpen: true, Report: moderation.Report{
		ID: e.IDs.NewID(), ReporterAccountID: bob, TargetAccountID: bob, Category: moderation.CategorySpam, FiledAt: e.Clock.Now(),
	}}
	for range 99 {
		e.favourite(t, bob, e.post(t, alice, "hello").Status.ID)
	}
	if err := e.nh.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return tx.Emit(ctx, filed) }); err != nil {
		t.Fatal(err)
	}
	var ids []string // newest first
	for before := ""; ; before = ids[len(ids)-1] {
		ns, err := svc.List(ctx, alice, appnotification.Query{Before: before, Limit: appnotification.MaxPageLimit})
		if err != nil {
			t.Fatal(err)
		}
		if len(ns) == 0 {
			break
		}
		ids = append(ids, notificationIDs(ns)...)
	}
	if len(ids) != 100 {
		t.Fatalf("%d notifications, want 100", len(ids))
	}
	e.Clock.Set(e.Clock.Now().Truncate(time.Minute).Add(time.Minute))
	report := ids[0]
	mark := func(id string) {
		t.Helper()
		if _, err := svc.MarkRead(ctx, computer, id); err != nil {
			t.Fatalf("MarkRead = %v", err)
		}
	}
	one := func(id string) {
		t.Helper()
		if err := svc.ReadOne(ctx, computer, id); err != nil {
			t.Fatalf("ReadOne = %v", err)
		}
	}

	mark(ids[50])
	expect("the marker passes 50", messages{phone: state(ids[50], 50), app: state(ids[50], 49)})
	mark(ids[50])
	mark(ids[60])
	one(ids[60])
	if err := svc.ReadSeveral(ctx, computer, ids[55:70], appnotification.Omit{}); err != nil {
		t.Fatal(err)
	}
	expect("reads that change nothing", messages{})
	one(report)
	expect("the report on its own", messages{phone: state(ids[50], 49, report), app: state(ids[50], 49)})
	one(report)
	expect("the report again", messages{})
	for i := 10; i > 0; i-- {
		one(ids[i])
		e.Clock.Advance(100 * time.Millisecond)
	}
	expect("ten in a second", messages{phone: state(ids[50], 39, ids[:11]...), app: state(ids[50], 39, ids[1:11]...)})
	mark(ids[0])
	expect("the marker at the newest", messages{phone: state(ids[0], 0), app: state(ids[0], 0)})

	// More reads on their own than a message holds: the newest of them.
	carol := e.user(t, "carol")
	phone = subscribe(carol, "phone", true)
	for range 100 {
		e.favourite(t, bob, e.post(t, carol, "hello").Status.ID)
	}
	var hers []string
	for before := ""; len(hers) < 100; before = hers[len(hers)-1] {
		ns, err := svc.List(ctx, carol, appnotification.Query{Before: before, Limit: appnotification.MaxPageLimit})
		if err != nil || len(ns) == 0 {
			t.Fatalf("List = %d, %v", len(ns), err)
		}
		hers = append(hers, notificationIDs(ns)...)
	}
	if err := svc.ReadSeveral(ctx, appnotification.Reader{AccountID: carol}, hers, appnotification.Omit{}); err != nil {
		t.Fatal(err)
	}
	expect("a hundred at once", messages{phone: state("", 0, hers[:90]...)})
}
