// SPDX-License-Identifier: AGPL-3.0-only

package notificationtest

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/pkg/testkit"
)

// NotificationContract verifies the notification repository of a database adapter by its methods
// alone, the port contract of ADR-0153 §1: notifications inserted once per recipient and dedupe
// key, also concurrently, and found by ID; the lists newest and oldest first with their types,
// hidden types, shown announcements, and pages, and the count and the check of one notification
// that read the same; the dismissals, exclusions in force, domain exclusions of a domain and its
// subdomains, and deleted statuses that hide notifications; the read marker, which only moves
// forward; the notifications read on their own past it, which the count and the unread statuses
// leave out and the marker deletes as it passes them; several notifications read or dismissed
// together, and the types of those of an account; the settings, replaced per group and channel;
// the error group notices of an hour, also added concurrently, and their prune; the projections emptied for a rebuild with the statuses
// notified of; the subscriptions to new posts and the requests for them; the thread mutes,
// inserted once, read by conversation and account, and moved by a merge; and the notification
// policy: its choices, the filtered notifications out of the list and in their source's request,
// the accepted sources, the dismissals of the requests, and the rebuild of the requests. The notification use
// cases on top of it are NotificationFlows, which internal/flowtest/notification runs once on
// SQLite.
func NotificationContract(t *testing.T, newHarness NotificationFactory) {
	t.Helper()
	cases := []struct {
		name string
		run  func(t *testing.T, r *notificationRepo)
	}{
		{"InsertsAndFindsNotifications", notificationRepoInserts},
		{"InsertsOnceConcurrently", notificationRepoConcurrentInserts},
		{"ListsWithTypesAndPages", notificationRepoLists},
		{"HidesDismissedExcludedAndDeleted", notificationRepoHides},
		{"PassesAMuteAndNoBlock", notificationRepoPassesMute},
		{"AdvancesTheReadMarker", notificationRepoReadMarker},
		{"KeepsReadsPastTheMarker", notificationRepoReads},
		{"ReadsAndDismissesSeveral", notificationRepoSeveral},
		{"ReplacesSettings", notificationRepoSettings},
		{"InsertsForManyRecipients", notificationRepoInsertsFor},
		{"CountsErrorGroupNotices", notificationRepoErrorGroupNotices},
		{"EmptiesTheProjections", notificationRepoRebuild},
		{"KeepsSubscriptions", notificationRepoSubscriptions},
		{"KeepsSubscriptionRequests", notificationRepoSubscriptionRequests},
		{"DeletesManySubscriptions", notificationRepoDeleteMany},
		{"InsertsEachForManyRecipients", notificationRepoInsertsForEach},
		{"RecordsManyDeletedStatuses", notificationRepoDeletedStatuses},
		{"UpsertsAndDeletesManyExclusions", notificationRepoManyExclusions},
		{"KeepsThreadMutes", notificationRepoThreadMutes},
		{"SavesPolicyChoices", notificationRepoPolicies},
		{"KeepsRequestsOfFilteredNotifications", notificationRepoRequests},
		{"DismissesAndHidesRequests", notificationRepoRequestDismissals},
		{"RebuildsRequests", notificationRepoRebuildRequests},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, uow.Options{})
			clock := testkit.NewClock(time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC))
			tc.run(t, &notificationRepo{h: h, repo: h.Notifications, clock: clock, ids: testkit.NewIDGenerator(clock)})
		})
	}
}

type notificationRepo struct {
	h     NotificationHarness
	repo  appnotification.Repository
	clock *testkit.Clock
	ids   *testkit.IDGenerator
}

func (r *notificationRepo) tx(t *testing.T, fn func(ctx context.Context, tx uow.Tx) error) {
	t.Helper()
	if err := r.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error { return fn(t.Context(), tx) }); err != nil {
		t.Fatal(err)
	}
}

// insert inserts n with an ID and a time when it has none, a dedupe key of its ID when it has
// none, and reports whether it was inserted; the clock moves on a second.
func (r *notificationRepo) insert(t *testing.T, n notification.Notification) (notification.Notification, bool) {
	t.Helper()
	if n.ID == "" {
		n.ID = r.ids.NewID()
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = r.clock.Now()
	}
	if n.DedupeKey == "" {
		n.DedupeKey = string(n.Type) + ":" + n.ID
	}
	var inserted bool
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		var err error
		inserted, err = r.repo.InsertNotification(ctx, tx, n)
		return err
	})
	r.clock.Advance(time.Second)
	return n, inserted
}

// notify inserts a notification of type typ to recipient from source ("" for the instance).
func (r *notificationRepo) notify(t *testing.T, recipient string, typ notification.Type, source string) notification.Notification {
	t.Helper()
	n, ok := r.insert(t, notification.Notification{RecipientAccountID: recipient, Type: typ, SourceAccountID: source})
	if !ok {
		t.Fatalf("InsertNotification(%+v) inserted nothing", n)
	}
	return n
}

// list returns the IDs of the recipient's visible notifications at the clock's time, newest first.
func (r *notificationRepo) list(t *testing.T, recipient string, types []notification.Type, hidden appnotification.Hidden, before string, limit int) []string {
	t.Helper()
	ns, err := r.repo.ListNotifications(t.Context(), recipient, types, hidden, before, limit, r.clock.Now())
	if err != nil {
		t.Fatalf("ListNotifications: %v", err)
	}
	return notificationIDs(ns)
}

func notificationIDs(ns []notification.Notification) []string {
	out := []string{}
	for _, n := range ns {
		out = append(out, n.ID)
	}
	return out
}

// sameNotification reports whether got is want as stored, with its times compared as instants.
func sameNotification(got, want notification.Notification) bool {
	if !got.CreatedAt.Equal(want.CreatedAt) || !got.ErrorGroupHour.Equal(want.ErrorGroupHour) {
		return false
	}
	got.CreatedAt, got.ErrorGroupHour = want.CreatedAt, want.ErrorGroupHour
	return reflect.DeepEqual(got, want)
}

func notificationRepoInserts(t *testing.T, r *notificationRepo) {
	alice, bob := r.ids.NewID(), r.ids.NewID()
	mention, ok := r.insert(t, notification.Notification{
		RecipientAccountID: alice, Type: notification.TypeMention, SourceAccountID: bob, SourceDomain: "remote.example",
		StatusID: r.ids.NewID(), DedupeKey: "mention:1",
	})
	if !ok {
		t.Fatal("InsertNotification(mention) inserted nothing")
	}
	others, _ := r.insert(t, notification.Notification{
		RecipientAccountID: alice, Type: notification.TypeAdminErrorGroup, ErrorGroupChange: notification.ErrorGroupOthers,
		ErrorGroupHour: notification.ErrorGroupHour(r.clock.Now()), DedupeKey: "others:1",
	})
	closure, _ := r.insert(t, notification.Notification{
		RecipientAccountID: alice, Type: notification.TypeServiceClosure, ServiceClosureEventID: r.ids.NewID(),
		ServiceClosureChange: notification.ClosureAnnounced, DedupeKey: "closure:1",
	})
	severed, _ := r.insert(t, notification.Notification{
		RecipientAccountID: alice, Type: notification.TypeRelationshipsSevered, SeveranceID: r.ids.NewID(), DedupeKey: "severed:1",
	})
	voice, _ := r.insert(t, notification.Notification{
		RecipientAccountID: alice, Type: notification.TypeVoiceRoomStarted, SourceAccountID: bob, VoiceRoomID: r.ids.NewID(), DedupeKey: "voice:1",
	})
	for _, want := range []notification.Notification{mention, others, closure, severed, voice} {
		var got notification.Notification
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			var err error
			got, err = r.repo.Notification(ctx, tx, want.ID)
			return err
		})
		if !sameNotification(got, want) {
			t.Errorf("Notification(%s) = %+v, want %+v", want.ID, got, want)
		}
	}

	// The same dedupe key inserts nothing for the same recipient, and inserts for another.
	if _, ok := r.insert(t, notification.Notification{RecipientAccountID: alice, Type: notification.TypeMention, SourceAccountID: bob, DedupeKey: "mention:1"}); ok {
		t.Error("InsertNotification of a dedupe key again inserted it")
	}
	if _, ok := r.insert(t, notification.Notification{RecipientAccountID: bob, Type: notification.TypeMention, SourceAccountID: alice, DedupeKey: "mention:1"}); !ok {
		t.Error("InsertNotification of another recipient's dedupe key inserted nothing")
	}
	if got := r.list(t, alice, nil, appnotification.Hidden{}, "", 10); len(got) != 5 {
		t.Errorf("notifications of alice = %v, want 5", got)
	}

	err := r.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		_, err := r.repo.Notification(t.Context(), tx, r.ids.NewID())
		return err
	})
	if !errors.Is(err, appnotification.ErrNotFound) {
		t.Errorf("Notification(unknown) = %v, want ErrNotFound", err)
	}
}

func notificationRepoConcurrentInserts(t *testing.T, r *notificationRepo) {
	alice, bob := r.ids.NewID(), r.ids.NewID()
	const n = 8
	var wg sync.WaitGroup
	inserted := make([]bool, n)
	errs := make([]error, n)
	for i := range n {
		id := r.ids.NewID()
		wg.Go(func() {
			errs[i] = r.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
				var err error
				inserted[i], err = r.repo.InsertNotification(t.Context(), tx, notification.Notification{
					ID: id, RecipientAccountID: alice, Type: notification.TypeFavourite, SourceAccountID: bob,
					DedupeKey: "favourite:1", CreatedAt: r.clock.Now(),
				})
				return err
			})
		})
	}
	wg.Wait()
	count := 0
	for i := range n {
		if errs[i] != nil {
			t.Errorf("InsertNotification %d = %v", i, errs[i])
		}
		if inserted[i] {
			count++
		}
	}
	if got := r.list(t, alice, nil, appnotification.Hidden{}, "", 10); count != 1 || len(got) != 1 {
		t.Errorf("%d concurrent inserts of one dedupe key inserted %d, listed %v; want 1", n, count, got)
	}
}

func notificationRepoLists(t *testing.T, r *notificationRepo) {
	ctx := t.Context()
	alice, bob, carol := r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	follow := r.notify(t, alice, notification.TypeFollow, bob)
	mention := r.notify(t, alice, notification.TypeMention, bob)
	report := r.notify(t, alice, notification.TypeAdminReport, "")
	shown, _ := r.insert(t, notification.Notification{RecipientAccountID: alice, Type: notification.TypeAnnouncement, AnnouncementID: r.ids.NewID()})
	ended, _ := r.insert(t, notification.Notification{RecipientAccountID: alice, Type: notification.TypeAnnouncement, AnnouncementID: r.ids.NewID()})
	favourite := r.notify(t, alice, notification.TypeFavourite, carol)
	r.notify(t, bob, notification.TypeFollow, alice)
	hidden := appnotification.Hidden{ShownAnnouncements: []string{shown.AnnouncementID}}

	all := []string{favourite.ID, shown.ID, report.ID, mention.ID, follow.ID}
	if got := r.list(t, alice, nil, hidden, "", 10); !slices.Equal(got, all) {
		t.Errorf("ListNotifications = %v, want %v, newest first without the ended announcement", got, all)
	}
	if got := r.list(t, alice, nil, appnotification.Hidden{ShownAnnouncements: []string{shown.AnnouncementID, ended.AnnouncementID}}, "", 10); len(got) != 6 {
		t.Errorf("ListNotifications with both announcements shown = %v, want 6", got)
	}
	if got := r.list(t, alice, nil, hidden, "", 2); !slices.Equal(got, all[:2]) {
		t.Errorf("ListNotifications(limit 2) = %v, want %v", got, all[:2])
	}
	if got := r.list(t, alice, nil, hidden, report.ID, 10); !slices.Equal(got, all[3:]) {
		t.Errorf("ListNotifications(before the report) = %v, want %v", got, all[3:])
	}
	if got := r.list(t, alice, []notification.Type{notification.TypeFollow, notification.TypeFavourite}, hidden, "", 10); !slices.Equal(got, []string{favourite.ID, follow.ID}) {
		t.Errorf("ListNotifications(follow, favourite) = %v", got)
	}
	withoutReports := appnotification.Hidden{Types: []notification.Type{notification.TypeAdminReport}, ShownAnnouncements: hidden.ShownAnnouncements}
	if got := r.list(t, alice, nil, withoutReports, "", 10); !slices.Equal(got, []string{favourite.ID, shown.ID, mention.ID, follow.ID}) {
		t.Errorf("ListNotifications hiding admin_report = %v", got)
	}

	after, err := r.repo.ListNotificationsAfter(ctx, alice, nil, hidden, follow.ID, 2, r.clock.Now())
	if got := notificationIDs(after); err != nil || !slices.Equal(got, []string{mention.ID, report.ID}) {
		t.Errorf("ListNotificationsAfter(the follow, 2) = %v, %v; want the next two, oldest first", got, err)
	}
	after, err = r.repo.ListNotificationsAfter(ctx, alice, []notification.Type{notification.TypeFavourite}, hidden, follow.ID, 10, r.clock.Now())
	if got := notificationIDs(after); err != nil || !slices.Equal(got, []string{favourite.ID}) {
		t.Errorf("ListNotificationsAfter(favourite) = %v, %v", got, err)
	}

	for _, c := range []struct {
		id     string
		hidden appnotification.Hidden
		want   bool
	}{
		{mention.ID, hidden, true}, {ended.ID, hidden, false}, {report.ID, withoutReports, false}, {r.ids.NewID(), hidden, false},
	} {
		if ok, err := r.repo.NotificationListed(ctx, alice, c.id, c.hidden, r.clock.Now()); err != nil || ok != c.want {
			t.Errorf("NotificationListed(%s) = %v, %v; want %v", c.id, ok, err, c.want)
		}
	}
	if ok, err := r.repo.NotificationListed(ctx, bob, mention.ID, hidden, r.clock.Now()); err != nil || ok {
		t.Errorf("NotificationListed(another recipient's) = %v, %v; want false", ok, err)
	}

	if n, err := r.repo.CountNotificationsAfter(ctx, alice, "", hidden, r.clock.Now()); err != nil || n != 5 {
		t.Errorf("CountNotificationsAfter(all) = %d, %v; want 5", n, err)
	}
	if n, err := r.repo.CountNotificationsAfter(ctx, alice, mention.ID, withoutReports, r.clock.Now()); err != nil || n != 2 {
		t.Errorf("CountNotificationsAfter(the mention, without reports) = %d, %v; want 2", n, err)
	}
}

// notificationRepoPassesMute checks that a mute hides no notification with PassesMute from the
// list, the pages after an ID, the check of one, and the unread count, and that a block does.
func notificationRepoPassesMute(t *testing.T, r *notificationRepo) {
	ctx := t.Context()
	alice, bob := r.ids.NewID(), r.ids.NewID()
	event := notification.Notification{Type: notification.TypeEventCanceled, SourceAccountID: bob, GatheringID: r.ids.NewID()}
	one := event
	one.RecipientAccountID, one.PassesMute = alice, true
	passing, _ := r.insert(t, one)
	one.PassesMute = false
	subject, _ := r.insert(t, one)
	many := event
	many.PassesMute, many.DedupeKey, many.CreatedAt = true, "many", r.clock.Now()
	batched := r.ids.NewID()
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		_, err := r.repo.InsertNotificationsFor(ctx, tx, many, []string{batched}, []string{alice})
		return err
	})
	exclude := func(reason notification.ExclusionReason) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			return r.repo.UpsertExclusion(ctx, tx, notification.Exclusion{ViewerAccountID: alice, TargetAccountID: bob, Reason: reason})
		})
	}
	check := func(when string, want ...string) {
		t.Helper()
		if got := r.list(t, alice, nil, appnotification.Hidden{}, "", 10); !slices.Equal(got, want) {
			t.Errorf("%s: ListNotifications = %v, want %v", when, got, want)
		}
		after, err := r.repo.ListNotificationsAfter(ctx, alice, nil, appnotification.Hidden{}, "00000000-0000-0000-0000-000000000000", 10, r.clock.Now())
		got := notificationIDs(after)
		slices.Reverse(got)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: ListNotificationsAfter = %v, %v; want %v", when, got, err, want)
		}
		if n, err := r.repo.CountNotificationsAfter(ctx, alice, "", appnotification.Hidden{}, r.clock.Now()); err != nil || n != int64(len(want)) {
			t.Errorf("%s: CountNotificationsAfter = %d, %v; want %d", when, n, err, len(want))
		}
		for _, id := range []string{passing.ID, subject.ID, batched} {
			if ok, err := r.repo.NotificationListed(ctx, alice, id, appnotification.Hidden{}, r.clock.Now()); err != nil || ok != slices.Contains(want, id) {
				t.Errorf("%s: NotificationListed(%s) = %v, %v", when, id, ok, err)
			}
		}
	}
	check("before", batched, subject.ID, passing.ID)
	exclude(notification.ExcludedMute)
	check("muted", batched, passing.ID)
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		n, err := r.repo.Notification(ctx, tx, passing.ID)
		if err == nil && !n.PassesMute {
			t.Errorf("Notification = %+v, want PassesMute", n)
		}
		return err
	})
	exclude(notification.ExcludedBlockedBy)
	check("muted and blocked")
}

func notificationRepoHides(t *testing.T, r *notificationRepo) {
	ctx := t.Context()
	alice, bob, carol, dave := r.ids.NewID(), r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	fromBob := r.notify(t, alice, notification.TypeFollow, bob)
	fromCarol := r.notify(t, alice, notification.TypeFollow, carol)
	fromDave := r.notify(t, alice, notification.TypeFollow, dave)
	fromRemote, _ := r.insert(t, notification.Notification{
		RecipientAccountID: alice, Type: notification.TypeFollow, SourceAccountID: r.ids.NewID(), SourceDomain: "social.muted.example",
	})
	fromOther, _ := r.insert(t, notification.Notification{
		RecipientAccountID: alice, Type: notification.TypeFollow, SourceAccountID: r.ids.NewID(), SourceDomain: "notmuted.example",
	})
	status := r.ids.NewID()
	aboutStatus, _ := r.insert(t, notification.Notification{RecipientAccountID: alice, Type: notification.TypeFavourite, SourceAccountID: bob, StatusID: status})
	visible := func() []string { return r.list(t, alice, nil, appnotification.Hidden{}, "", 10) }
	if got := visible(); len(got) != 6 {
		t.Fatalf("notifications = %v, want 6", got)
	}

	// A dismissal is recorded once and hides its notification.
	for i, want := range []bool{true, false} {
		var ok bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			var err error
			ok, err = r.repo.InsertDismissal(ctx, tx, notification.Dismissal{NotificationID: fromDave.ID, DismissedAt: r.clock.Now()})
			return err
		})
		if ok != want {
			t.Errorf("InsertDismissal #%d = %v, want %v", i+1, ok, want)
		}
	}
	if has, err := r.statusHasNotifications(t, status); err != nil || !has {
		t.Errorf("StatusHasNotifications = %v, %v; want true", has, err)
	}

	// An exclusion hides its target's notifications while it is in force; upserting it replaces its expiry.
	soon := r.clock.Now().Add(time.Hour)
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return errors.Join(
			r.repo.UpsertExclusion(ctx, tx, notification.Exclusion{ViewerAccountID: alice, TargetAccountID: bob, Reason: notification.ExcludedBlock}),
			r.repo.UpsertExclusion(ctx, tx, notification.Exclusion{ViewerAccountID: alice, TargetAccountID: carol, Reason: notification.ExcludedMute, ExpiresAt: &soon}),
			r.repo.UpsertExclusion(ctx, tx, notification.Exclusion{ViewerAccountID: carol, TargetAccountID: alice, Reason: notification.ExcludedMute}),
			r.repo.InsertDomainExclusion(ctx, tx, alice, "muted.example"),
			r.repo.InsertDomainExclusion(ctx, tx, alice, "muted.example"),
			r.repo.InsertDeletedStatus(ctx, tx, status),
			r.repo.InsertDeletedStatus(ctx, tx, status),
		)
	})
	if got, want := visible(), []string{fromOther.ID}; !slices.Equal(got, want) {
		t.Errorf("with the exclusions = %v, want %v", got, want)
	}
	if n, err := r.repo.CountNotificationsAfter(ctx, alice, "", appnotification.Hidden{}, r.clock.Now()); err != nil || n != 1 {
		t.Errorf("CountNotificationsAfter with the exclusions = %d, %v; want 1", n, err)
	}
	if ok, err := r.repo.NotificationListed(ctx, alice, aboutStatus.ID, appnotification.Hidden{}, r.clock.Now()); err != nil || ok {
		t.Errorf("NotificationListed(about a deleted status) = %v, %v; want false", ok, err)
	}
	for domain, want := range map[string]bool{"muted.example": true, "a.b.muted.example": true, "notmuted.example": false, "example": false} {
		var got bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			var err error
			got, err = r.repo.DomainExcluded(ctx, tx, alice, domain)
			return err
		})
		if got != want {
			t.Errorf("DomainExcluded(%s) = %v, want %v", domain, got, want)
		}
	}
	for domain, want := range map[string]bool{"muted.example": true, "a.b.muted.example": true, "notmuted.example": false} {
		var got map[string]bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
			got, err = r.repo.DomainExcludedAmong(ctx, tx, []string{alice, r.ids.NewID()}, domain)
			return err
		})
		if got[alice] != want || len(got) > 1 {
			t.Errorf("DomainExcludedAmong(%s) = %v, want alice %v alone, as DomainExcluded", domain, got, want)
		}
	}

	// The mute expires; the block and the domain mute go when deleted.
	r.clock.Advance(2 * time.Hour)
	if got, want := visible(), []string{fromOther.ID, fromCarol.ID}; !slices.Equal(got, want) {
		t.Errorf("after the mute expired = %v, want %v", got, want)
	}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		later := r.clock.Now().Add(time.Hour)
		return errors.Join(
			r.repo.UpsertExclusion(ctx, tx, notification.Exclusion{ViewerAccountID: alice, TargetAccountID: carol, Reason: notification.ExcludedMute, ExpiresAt: &later}),
			r.repo.DeleteExclusion(ctx, tx, alice, bob, notification.ExcludedBlock),
			r.repo.DeleteExclusion(ctx, tx, alice, bob, notification.ExcludedMute),
			r.repo.DeleteDomainExclusion(ctx, tx, alice, "muted.example"),
		)
	})
	if got, want := visible(), []string{fromOther.ID, fromRemote.ID, fromBob.ID}; !slices.Equal(got, want) {
		t.Errorf("after the mute was renewed and the block lifted = %v, want %v", got, want)
	}
	if has, err := r.statusHasNotifications(t, r.ids.NewID()); err != nil || has {
		t.Errorf("StatusHasNotifications(another status) = %v, %v; want false", has, err)
	}
}

// notificationRepoDeletedStatuses records the deleted statuses of many at once, those that a
// notification is about, which hides their notifications as InsertDeletedStatus does.
func notificationRepoDeletedStatuses(t *testing.T, r *notificationRepo) {
	alice, bob := r.ids.NewID(), r.ids.NewID()
	kept, gone := r.ids.NewID(), r.ids.NewID()
	r.insert(t, notification.Notification{RecipientAccountID: alice, Type: notification.TypeFavourite, SourceAccountID: bob, StatusID: kept})
	r.insert(t, notification.Notification{RecipientAccountID: alice, Type: notification.TypeFavourite, SourceAccountID: bob, StatusID: gone})
	visible := func() int { return len(r.list(t, alice, nil, appnotification.Hidden{}, "", 10)) }
	if n := visible(); n != 2 {
		t.Fatalf("notifications = %d, want 2", n)
	}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return errors.Join(r.repo.RecordDeletedStatuses(ctx, tx, []string{gone, r.ids.NewID()}), r.repo.RecordDeletedStatuses(ctx, tx, []string{gone}),
			r.repo.RecordDeletedStatuses(ctx, tx, nil))
	})
	if n := visible(); n != 1 {
		t.Errorf("notifications after RecordDeletedStatuses = %d, want the one of the live status", n)
	}
}

// notificationRepoManyExclusions upserts and deletes many exclusions at once, which hide their
// targets' notifications as UpsertExclusion and DeleteExclusion do.
func notificationRepoManyExclusions(t *testing.T, r *notificationRepo) {
	alice, bob, carol := r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	r.notify(t, alice, notification.TypeFollow, bob)
	r.notify(t, alice, notification.TypeFollow, carol)
	visible := func() int { return len(r.list(t, alice, nil, appnotification.Hidden{}, "", 10)) }
	soon := r.clock.Now().Add(time.Hour)
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return errors.Join(r.repo.UpsertExclusions(ctx, tx, []notification.Exclusion{
			{ViewerAccountID: alice, TargetAccountID: bob, Reason: notification.ExcludedBlock},
			{ViewerAccountID: alice, TargetAccountID: carol, Reason: notification.ExcludedMute, ExpiresAt: &soon},
		}), r.repo.UpsertExclusions(ctx, tx, nil))
	})
	if n := visible(); n != 0 {
		t.Errorf("notifications with the exclusions = %d, want none", n)
	}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return errors.Join(r.repo.DeleteExclusionsOf(ctx, tx, []string{alice, alice}, []string{carol, bob}, notification.ExcludedMute), r.repo.DeleteExclusionsOf(ctx, tx, nil, nil, notification.ExcludedMute))
	})
	if n := visible(); n != 1 {
		t.Errorf("notifications after DeleteExclusionsOf of the mutes = %d, want carol's (bob's is a block)", n)
	}
}

func (r *notificationRepo) statusHasNotifications(t *testing.T, statusID string) (bool, error) {
	t.Helper()
	var has bool
	err := r.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		var err error
		has, err = r.repo.StatusHasNotifications(t.Context(), tx, statusID)
		return err
	})
	return has, err
}

func notificationRepoReadMarker(t *testing.T, r *notificationRepo) {
	alice := r.ids.NewID()
	if _, err := r.repo.FindReadMarker(t.Context(), alice); !errors.Is(err, appnotification.ErrNotFound) {
		t.Errorf("FindReadMarker before reading = %v, want ErrNotFound", err)
	}
	first, second, third := r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	for _, c := range []struct {
		id    string
		moved bool
		at    string
	}{{second, true, second}, {second, false, second}, {first, false, second}, {third, true, third}} {
		var moved bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			var err error
			moved, err = r.repo.AdvanceReadMarker(ctx, tx, notification.ReadMarker{AccountID: alice, LastReadID: c.id})
			return err
		})
		m, err := r.repo.FindReadMarker(t.Context(), alice)
		if moved != c.moved || err != nil || m.LastReadID != c.at || m.AccountID != alice {
			t.Errorf("AdvanceReadMarker(%s) = %v, marker %+v, %v; want %v at %s", c.id, moved, m, err, c.moved, c.at)
		}
	}
}

func notificationRepoReads(t *testing.T, r *notificationRepo) {
	ctx := t.Context()
	alice, bob, carol := r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	insertWithStatus := func(recipient string) notification.Notification {
		n, ok := r.insert(t, notification.Notification{RecipientAccountID: recipient, Type: notification.TypeMention, SourceAccountID: carol, StatusID: r.ids.NewID()})
		if !ok {
			t.Fatalf("InsertNotification to %s inserted nothing", recipient)
		}
		return n
	}
	a, b, c := insertWithStatus(alice), insertWithStatus(alice), insertWithStatus(alice)
	other := insertWithStatus(bob)
	read := func(account, id string, want bool) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			wrote, err := r.repo.InsertRead(ctx, tx, account, id)
			if err == nil && wrote != want {
				t.Errorf("InsertRead(%s) = %v, want %v", id, wrote, want)
			}
			return err
		})
	}
	newest := func(account string, limit int, want ...notification.Notification) {
		t.Helper()
		got, err := r.repo.NewestReads(ctx, account, limit)
		wanted := make([]appnotification.ReadNotification, len(want))
		for i, n := range want {
			wanted[i] = appnotification.ReadNotification{ID: n.ID, Type: n.Type}
		}
		if err != nil || !slices.Equal(got, wanted) {
			t.Errorf("NewestReads(%s, %d) = %v, %v; want %v", account, limit, got, err, wanted)
		}
	}
	among := func(account string, ids ...string) []string {
		t.Helper()
		got, err := r.repo.ReadAmong(ctx, account, ids)
		if err != nil {
			t.Fatalf("ReadAmong(%s) = %v", account, err)
		}
		return got
	}
	if got := among(alice, a.ID, b.ID, c.ID); len(got) != 0 {
		t.Errorf("ReadAmong before any read = %v, want none", got)
	}
	if got := among(alice); len(got) != 0 {
		t.Errorf("ReadAmong of no IDs = %v, want none", got)
	}
	newest(alice, 10)
	read(alice, c.ID, true)
	read(alice, c.ID, false) // again: writes nothing
	read(alice, a.ID, true)
	read(bob, other.ID, true)
	newest(alice, 10, c, a)
	newest(alice, 1, c)
	if got, want := among(alice, c.ID, b.ID, a.ID, other.ID), []string{a.ID, c.ID}; !slices.Equal(got, want) {
		t.Errorf("ReadAmong(alice) = %v, want %v in order of ID", got, want)
	}
	if got, err := r.repo.CountNotificationsAfter(ctx, alice, "", appnotification.Hidden{}, r.clock.Now()); err != nil || got != 1 {
		t.Errorf("CountNotificationsAfter with a and c read = %d, %v; want 1 (b)", got, err)
	}
	if got, err := r.repo.UnreadNotificationStatuses(ctx, alice, "", appnotification.Hidden{}, r.clock.Now(), 10); err != nil || !slices.Equal(got, []string{b.StatusID}) {
		t.Errorf("UnreadNotificationStatuses with a and c read = %v, %v; want b's status", got, err)
	}
	// The marker at b passes a (and b): their reads go, c's stays.
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		_, err := r.repo.AdvanceReadMarker(ctx, tx, notification.ReadMarker{AccountID: alice, LastReadID: b.ID})
		return err
	})
	if got, want := among(alice, a.ID, b.ID, c.ID), []string{c.ID}; !slices.Equal(got, want) {
		t.Errorf("ReadAmong after the marker passed a = %v, want %v", got, want)
	}
	// A read of one the marker is at or past writes nothing.
	read(alice, a.ID, false)
	read(alice, b.ID, false)
	newest(alice, 10, c)
	if got, want := among(alice, a.ID, b.ID, c.ID), []string{c.ID}; !slices.Equal(got, want) {
		t.Errorf("ReadAmong after reading behind the marker = %v, want %v", got, want)
	}
	if got, err := r.repo.CountNotificationsAfter(ctx, alice, b.ID, appnotification.Hidden{}, r.clock.Now()); err != nil || got != 0 {
		t.Errorf("CountNotificationsAfter the marker with c read = %d, %v; want 0", got, err)
	}
	// A marker that does not move still deletes nothing it does not pass, and bob's reads stay.
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		_, err := r.repo.AdvanceReadMarker(ctx, tx, notification.ReadMarker{AccountID: alice, LastReadID: a.ID})
		return err
	})
	if got := among(alice, c.ID); !slices.Equal(got, []string{c.ID}) {
		t.Errorf("ReadAmong after a marker that did not move = %v, want c", got)
	}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		_, err := r.repo.AdvanceReadMarker(ctx, tx, notification.ReadMarker{AccountID: alice, LastReadID: c.ID})
		return err
	})
	if got := among(alice, c.ID); len(got) != 0 {
		t.Errorf("ReadAmong after the marker passed c = %v, want none", got)
	}
	if got := among(bob, other.ID); !slices.Equal(got, []string{other.ID}) {
		t.Errorf("bob's reads after alice's marker moved = %v, want his", got)
	}
}

func notificationRepoSeveral(t *testing.T, r *notificationRepo) {
	ctx := t.Context()
	alice, bob, carol := r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	a := r.notify(t, alice, notification.TypeFollow, carol)
	b := r.notify(t, alice, notification.TypeFavourite, carol)
	c := r.notify(t, alice, notification.TypeAdminReport, "")
	d := r.notify(t, alice, notification.TypeFollow, bob)
	other := r.notify(t, bob, notification.TypeFollow, carol)
	all := []string{a.ID, b.ID, c.ID, d.ID, other.ID}

	// Only the account's own notifications have a type; bob's and a missing one have none.
	typesAmong := func(account string, ids ...string) map[string]notification.Type {
		t.Helper()
		var got map[string]notification.Type
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			var err error
			got, err = r.repo.TypesAmong(ctx, tx, account, ids)
			return err
		})
		return got
	}
	want := map[string]notification.Type{a.ID: a.Type, c.ID: c.Type}
	if got := typesAmong(alice, a.ID, c.ID, other.ID, r.ids.NewID()); !maps.Equal(got, want) {
		t.Errorf("TypesAmong(alice) = %v, want %v", got, want)
	}

	// The marker at a: reading a again writes nothing, and the others are read, once.
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		_, err := r.repo.AdvanceReadMarker(ctx, tx, notification.ReadMarker{AccountID: alice, LastReadID: a.ID})
		return err
	})
	readAmong := func(account string, want ...string) {
		t.Helper()
		if got, err := r.repo.ReadAmong(ctx, account, all); err != nil || !slices.Equal(got, want) {
			t.Errorf("ReadAmong(%s) = %v, %v; want %v", account, got, err, want)
		}
	}
	for i, ids := range [][]string{{a.ID, b.ID}, {a.ID, b.ID}, {b.ID, c.ID}} {
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			wrote, err := r.repo.InsertReads(ctx, tx, alice, ids)
			if want := i != 1; err == nil && wrote != want {
				t.Errorf("InsertReads #%d = %v, want %v", i, wrote, want)
			}
			return err
		})
	}
	readAmong(alice, b.ID, c.ID)
	readAmong(bob)
	if got, err := r.repo.CountNotificationsAfter(ctx, alice, a.ID, appnotification.Hidden{}, r.clock.Now()); err != nil || got != 1 {
		t.Errorf("CountNotificationsAfter with b and c read = %d, %v; want 1 (d)", got, err)
	}

	// Dismissing several, also with ones that are dismissed already.
	for _, ids := range [][]string{{a.ID, b.ID}, {a.ID, b.ID}, {b.ID, c.ID}} {
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			return r.repo.InsertDismissals(ctx, tx, ids, r.clock.Now())
		})
	}
	if got := r.list(t, alice, nil, appnotification.Hidden{}, "", 10); !slices.Equal(got, []string{d.ID}) {
		t.Errorf("alice's notifications after dismissing a, b and c = %v, want d", got)
	}
	if got := r.list(t, bob, nil, appnotification.Hidden{}, "", 10); !slices.Equal(got, []string{other.ID}) {
		t.Errorf("bob's notifications = %v, want his", got)
	}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		if again, err := r.repo.InsertDismissal(ctx, tx, notification.Dismissal{NotificationID: a.ID, DismissedAt: r.clock.Now()}); err != nil || again {
			t.Errorf("InsertDismissal of one dismissed with others = %v, %v; want false", again, err)
		}
		return nil
	})
	// A dismissed notification is still the account's.
	if got := typesAmong(alice, a.ID); !maps.Equal(got, map[string]notification.Type{a.ID: a.Type}) {
		t.Errorf("TypesAmong of a dismissed notification = %v, want its type", got)
	}
}

func notificationRepoSettings(t *testing.T, r *notificationRepo) {
	alice, bob := r.ids.NewID(), r.ids.NewID()
	set := func(s ...notification.Setting) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			return r.repo.SaveNotificationSettings(ctx, tx, s, r.clock.Now())
		})
		r.clock.Advance(time.Second)
	}
	if got, err := r.repo.NotificationSettings(t.Context(), alice); err != nil || len(got) != 0 {
		t.Errorf("NotificationSettings before choosing = %+v, %v; want none", got, err)
	}
	set(
		notification.Setting{AccountID: alice, Group: notification.GroupMention, Channel: notification.ChannelEmail, Enabled: true},
		notification.Setting{AccountID: alice, Group: notification.GroupFollow, Channel: notification.ChannelInApp, Enabled: false},
		notification.Setting{AccountID: bob, Group: notification.GroupFollow, Channel: notification.ChannelInApp, Enabled: true},
	)
	set(
		notification.Setting{AccountID: alice, Group: notification.GroupMention, Channel: notification.ChannelEmail, Enabled: false},
		notification.Setting{AccountID: alice, Group: notification.GroupMention, Channel: notification.ChannelInApp, Enabled: true},
	)
	want := []notification.Setting{
		{AccountID: alice, Group: notification.GroupFollow, Channel: notification.ChannelInApp, Enabled: false},
		{AccountID: alice, Group: notification.GroupMention, Channel: notification.ChannelEmail, Enabled: false},
		{AccountID: alice, Group: notification.GroupMention, Channel: notification.ChannelInApp, Enabled: true},
	}
	if got, err := r.repo.NotificationSettings(t.Context(), alice); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("NotificationSettings = %+v, %v; want %+v, by group and channel", got, err, want)
	}
	var inTx []notification.Setting
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		var err error
		inTx, err = r.repo.NotificationSettingsTx(ctx, tx, alice)
		return err
	})
	if !reflect.DeepEqual(inTx, want) {
		t.Errorf("NotificationSettingsTx = %+v, want %+v", inTx, want)
	}
	var of map[string][]notification.Setting
	r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
		of, err = r.repo.NotificationSettingsOfTx(ctx, tx, []string{alice, bob, r.ids.NewID()})
		return err
	})
	if !reflect.DeepEqual(of[alice], want) || len(of[bob]) != 1 || !of[bob][0].Enabled || len(of) != 2 {
		t.Errorf("NotificationSettingsOfTx = %+v; want those of alice and bob, as NotificationSettingsTx", of)
	}
	if got, err := r.repo.NotificationSettings(t.Context(), bob); err != nil || len(got) != 1 || !got[0].Enabled {
		t.Errorf("NotificationSettings of bob = %+v, %v", got, err)
	}
}

func notificationRepoErrorGroupNotices(t *testing.T, r *notificationRepo) {
	ctx := t.Context()
	hour := notification.ErrorGroupHour(r.clock.Now())
	next := hour.Add(time.Hour)
	const n = 8
	var wg sync.WaitGroup
	counts := make([]int64, n)
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			errs[i] = r.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
				var err error
				counts[i], err = r.repo.AddErrorGroupNotice(ctx, tx, hour)
				return err
			})
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("AddErrorGroupNotice %d = %v", i, err)
		}
	}
	slices.Sort(counts)
	if !slices.Equal(counts, []int64{1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Errorf("concurrent AddErrorGroupNotice returned %v, want each count once", counts)
	}
	var c int64
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		var err error
		c, err = r.repo.AddErrorGroupNotice(ctx, tx, next)
		return err
	})
	if c != 1 {
		t.Errorf("AddErrorGroupNotice of the next hour = %d, want 1", c)
	}
	for at, want := range map[time.Time]int64{hour: n, next: 1, next.Add(time.Hour): 0} {
		if got, err := r.repo.ErrorGroupNotices(ctx, at); err != nil || got != want {
			t.Errorf("ErrorGroupNotices(%v) = %d, %v; want %d", at, got, err, want)
		}
	}
	if got, err := r.repo.ErrorGroupNoticesOf(ctx, []time.Time{hour, next, next.Add(time.Hour)}); err != nil {
		t.Errorf("ErrorGroupNoticesOf = %v", err)
	} else {
		byMilli := map[int64]int64{}
		for at, c := range got {
			byMilli[at.UnixMilli()] = c
		}
		if want := map[int64]int64{hour.UnixMilli(): n, next.UnixMilli(): 1}; !reflect.DeepEqual(byMilli, want) {
			t.Errorf("ErrorGroupNoticesOf = %v (by millisecond); want %v", byMilli, want)
		}
	}
	if d, err := r.repo.DeleteErrorGroupNoticesBefore(ctx, next); err != nil || d != 1 {
		t.Errorf("DeleteErrorGroupNoticesBefore(the next hour) = %d, %v; want 1", d, err)
	}
	if got, err := r.repo.ErrorGroupNotices(ctx, hour); err != nil || got != 0 {
		t.Errorf("ErrorGroupNotices of a deleted hour = %d, %v; want 0", got, err)
	}
	if got, err := r.repo.ErrorGroupNotices(ctx, next); err != nil || got != 1 {
		t.Errorf("ErrorGroupNotices of the kept hour = %d, %v; want 1", got, err)
	}
	if d, err := r.repo.DeleteErrorGroupNoticesBefore(ctx, next); err != nil || d != 0 {
		t.Errorf("DeleteErrorGroupNoticesBefore again = %d, %v; want 0", d, err)
	}
}

func notificationRepoRebuild(t *testing.T, r *notificationRepo) {
	alice, bob := r.ids.NewID(), r.ids.NewID()
	s1, s2 := r.ids.NewID(), r.ids.NewID()
	r.insert(t, notification.Notification{RecipientAccountID: alice, Type: notification.TypeFavourite, SourceAccountID: bob, StatusID: s2})
	dismissed, _ := r.insert(t, notification.Notification{RecipientAccountID: bob, Type: notification.TypeMention, SourceAccountID: alice, StatusID: s1})
	r.insert(t, notification.Notification{RecipientAccountID: bob, Type: notification.TypeBoost, SourceAccountID: alice, StatusID: s2})
	r.notify(t, alice, notification.TypeFollow, bob)
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		_, err := r.repo.InsertDismissal(ctx, tx, notification.Dismissal{NotificationID: dismissed.ID, DismissedAt: r.clock.Now()})
		return errors.Join(err,
			r.repo.UpsertExclusion(ctx, tx, notification.Exclusion{ViewerAccountID: alice, TargetAccountID: bob, Reason: notification.ExcludedBlock}),
			r.repo.InsertDomainExclusion(ctx, tx, alice, "muted.example"),
			r.repo.InsertDeletedStatus(ctx, tx, s2),
		)
	})
	if got := r.list(t, alice, nil, appnotification.Hidden{}, "", 10); len(got) != 0 {
		t.Fatalf("notifications of alice = %v, want none", got)
	}

	var ids []string
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		var err error
		if ids, err = r.repo.ListNotifiedStatusIDs(ctx, tx); err != nil {
			return err
		}
		return errors.Join(r.repo.DeleteAllExclusions(ctx, tx), r.repo.DeleteAllDeletedStatuses(ctx, tx))
	})
	if want := []string{s1, s2}; !slices.Equal(ids, want) {
		t.Errorf("ListNotifiedStatusIDs = %v, want %v, each once in order", ids, want)
	}
	if got := r.list(t, alice, nil, appnotification.Hidden{}, "", 10); len(got) != 2 {
		t.Errorf("notifications of alice after emptying the projections = %v, want 2", got)
	}
	var excluded bool
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		var err error
		excluded, err = r.repo.DomainExcluded(ctx, tx, alice, "muted.example")
		return err
	})
	if excluded {
		t.Error("DeleteAllExclusions kept a domain exclusion")
	}
}

func notificationRepoSubscriptions(t *testing.T, r *notificationRepo) {
	ctx := t.Context()
	alice := r.ids.NewID()
	targets := []string{r.ids.NewID(), r.ids.NewID(), r.ids.NewID()}
	subscribe := func(s notification.Subscription) bool {
		t.Helper()
		var ok bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			var err error
			ok, err = r.repo.InsertSubscription(ctx, tx, s)
			return err
		})
		return ok
	}
	// The first two at the same time, the third a second later.
	at := r.clock.Now()
	for i, target := range targets {
		if i == 2 {
			at = at.Add(time.Second)
		}
		if !subscribe(notification.Subscription{AccountID: alice, TargetAccountID: target, CreatedAt: at}) {
			t.Fatalf("InsertSubscription(%d) inserted nothing", i)
		}
	}
	if subscribe(notification.Subscription{AccountID: alice, TargetAccountID: targets[0], CreatedAt: at}) {
		t.Error("InsertSubscription again inserted it")
	}
	subscribers := []string{r.ids.NewID(), r.ids.NewID(), alice}
	slices.Sort(subscribers)
	for _, s := range subscribers {
		if s != alice {
			subscribe(notification.Subscription{AccountID: s, TargetAccountID: targets[0], CreatedAt: at})
		}
	}

	var count int64
	var has, none bool
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		var err1, err2, err3 error
		count, err1 = r.repo.CountSubscriptions(ctx, tx, alice)
		has, err2 = r.repo.HasSubscribers(ctx, tx, targets[0])
		none, err3 = r.repo.HasSubscribers(ctx, tx, alice)
		return errors.Join(err1, err2, err3)
	})
	if count != 3 || !has || none {
		t.Errorf("CountSubscriptions = %d, HasSubscribers = %v, of a target without = %v; want 3, true, false", count, has, none)
	}
	if ok, err := r.repo.Subscribed(ctx, alice, targets[1]); err != nil || !ok {
		t.Errorf("Subscribed = %v, %v; want true", ok, err)
	}
	if ok, err := r.repo.Subscribed(ctx, targets[1], alice); err != nil || ok {
		t.Errorf("Subscribed the other way = %v, %v; want false", ok, err)
	}
	if got, err := r.repo.SubscribedAmong(ctx, alice, append(slices.Clone(targets), alice)); err != nil || len(got) != len(targets) {
		t.Errorf("SubscribedAmong = %v, %v; want the %d targets", got, err, len(targets))
	} else {
		for _, id := range targets {
			if !got[id] {
				t.Errorf("SubscribedAmong leaves out %s", id)
			}
		}
	}

	// Newest first, and by target in descending order at the same time.
	tied := []string{targets[0], targets[1]}
	slices.Sort(tied)
	want := []string{targets[2], tied[1], tied[0]}
	page, err := r.repo.ListSubscriptions(ctx, alice, appnotification.SubscriptionCursor{}, 2)
	if got := subscriptionTargets(page); err != nil || !slices.Equal(got, want[:2]) {
		t.Errorf("ListSubscriptions(2) = %v, %v; want %v", got, err, want[:2])
	}
	if len(page) == 2 {
		if !page[0].CreatedAt.Equal(at) || page[0].AccountID != alice {
			t.Errorf("ListSubscriptions[0] = %+v, want alice's at %v", page[0], at)
		}
		rest, err := r.repo.ListSubscriptions(ctx, alice, appnotification.SubscriptionCursorOf(page[1]), 2)
		if got := subscriptionTargets(rest); err != nil || !slices.Equal(got, want[2:]) {
			t.Errorf("ListSubscriptions after the second = %v, %v; want %v", got, err, want[2:])
		}
	}

	got, err := r.repo.ListSubscribers(ctx, targets[0], "", 2)
	if err != nil || !slices.Equal(got, subscribers[:2]) {
		t.Errorf("ListSubscribers(2) = %v, %v; want %v", got, err, subscribers[:2])
	}
	got, err = r.repo.ListSubscribers(ctx, targets[0], subscribers[1], 10)
	if err != nil || !slices.Equal(got, subscribers[2:]) {
		t.Errorf("ListSubscribers after the second = %v, %v; want %v", got, err, subscribers[2:])
	}
	if n, err := r.repo.CountSubscribers(ctx, targets[0]); err != nil || n != 3 {
		t.Errorf("CountSubscribers = %d, %v; want 3", n, err)
	}

	for i, want := range []bool{true, false} {
		var ok bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			var err error
			ok, err = r.repo.DeleteSubscription(ctx, tx, alice, targets[0])
			return err
		})
		if ok != want {
			t.Errorf("DeleteSubscription #%d = %v, want %v", i+1, ok, want)
		}
	}
	if ok, err := r.repo.Subscribed(ctx, alice, targets[0]); err != nil || ok {
		t.Errorf("Subscribed after the delete = %v, %v; want false", ok, err)
	}
	if n, err := r.repo.CountSubscribers(ctx, targets[0]); err != nil || n != 2 {
		t.Errorf("CountSubscribers after the delete = %d, %v; want 2", n, err)
	}
}

func subscriptionTargets(ss []notification.Subscription) []string {
	out := []string{}
	for _, s := range ss {
		out = append(out, s.TargetAccountID)
	}
	return out
}

func notificationRepoSubscriptionRequests(t *testing.T, r *notificationRepo) {
	ctx := t.Context()
	alice, bob, carol := r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	req := notification.SubscriptionRequest{AccountID: alice, TargetAccountID: bob, CreatedAt: r.clock.Now()}
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return errors.Join(r.repo.InsertSubscriptionRequest(ctx, tx, req), r.repo.InsertSubscriptionRequest(ctx, tx, req))
	})
	if ok, err := r.repo.SubscriptionRequested(ctx, alice, bob); err != nil || !ok {
		t.Errorf("SubscriptionRequested = %v, %v; want true", ok, err)
	}
	if ok, err := r.repo.SubscriptionRequested(ctx, alice, carol); err != nil || ok {
		t.Errorf("SubscriptionRequested(another target) = %v, %v; want false", ok, err)
	}
	if ok, err := r.repo.Subscribed(ctx, alice, bob); err != nil || ok {
		t.Errorf("Subscribed with a request = %v, %v; want false", ok, err)
	}
	for i, want := range []bool{true, false} {
		var ok bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			var err error
			ok, err = r.repo.DeleteSubscriptionRequest(ctx, tx, alice, bob)
			return err
		})
		if ok != want {
			t.Errorf("DeleteSubscriptionRequest #%d = %v, want %v", i+1, ok, want)
		}
	}
	if ok, err := r.repo.SubscriptionRequested(ctx, alice, bob); err != nil || ok {
		t.Errorf("SubscriptionRequested after the delete = %v, %v; want false", ok, err)
	}
}

// notificationRepoDeleteMany deletes the subscriptions and the requests of many pairs together,
// as DeleteSubscription and DeleteSubscriptionRequest delete those of one, and nothing else.
func notificationRepoDeleteMany(t *testing.T, r *notificationRepo) {
	ctx := t.Context()
	alice, bob, carol := r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		var errs []error
		for _, p := range [][2]string{{alice, bob}, {alice, carol}, {bob, carol}} {
			_, err := r.repo.InsertSubscription(ctx, tx, notification.Subscription{AccountID: p[0], TargetAccountID: p[1], CreatedAt: r.clock.Now()})
			errs = append(errs, err, r.repo.InsertSubscriptionRequest(ctx, tx, notification.SubscriptionRequest{AccountID: p[0], TargetAccountID: p[1], CreatedAt: r.clock.Now()}))
		}
		return errors.Join(errs...)
	})
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		return errors.Join(
			r.repo.DeleteSubscriptions(ctx, tx, []string{alice, bob}, []string{bob, carol}),
			r.repo.DeleteSubscriptionRequests(ctx, tx, []string{alice, bob}, []string{bob, carol}),
			r.repo.DeleteSubscriptions(ctx, tx, nil, nil), r.repo.DeleteSubscriptionRequests(ctx, tx, nil, nil))
	})
	for _, c := range []struct {
		account, target string
		want            bool
	}{{alice, bob, false}, {bob, carol, false}, {alice, carol, true}} {
		if ok, err := r.repo.Subscribed(ctx, c.account, c.target); err != nil || ok != c.want {
			t.Errorf("Subscribed(%s, %s) after DeleteSubscriptions = %v, %v; want %v", c.account, c.target, ok, err, c.want)
		}
		if ok, err := r.repo.SubscriptionRequested(ctx, c.account, c.target); err != nil || ok != c.want {
			t.Errorf("SubscriptionRequested(%s, %s) after DeleteSubscriptionRequests = %v, %v; want %v", c.account, c.target, ok, err, c.want)
		}
	}
}

// notificationRepoInsertsForEach checks that InsertNotificationsForEach inserts each notification
// as InsertNotification inserts it, and skips the recipients who have one with its dedupe key.
func notificationRepoInsertsForEach(t *testing.T, r *notificationRepo) {
	alice, bob, dave := r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	of := func(recipient string) notification.Notification {
		sv := r.ids.NewID()
		return notification.Notification{
			ID: r.ids.NewID(), RecipientAccountID: recipient, Type: notification.TypeRelationshipsSevered, SeveranceID: sv,
			DedupeKey: notification.RelationshipsSeveredKey(sv), CreatedAt: r.clock.Now(),
		}
	}
	ns := []notification.Notification{of(alice), of(bob)}
	var got map[string]bool
	r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
		got, err = r.repo.InsertNotificationsForEach(ctx, tx, ns)
		return err
	})
	if !maps.Equal(got, map[string]bool{ns[0].ID: true, ns[1].ID: true}) {
		t.Errorf("InsertNotificationsForEach(alice, bob) = %v, want both", got)
	}
	read := func(id string) (n notification.Notification) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
			n, err = r.repo.Notification(ctx, tx, id)
			return err
		})
		return n
	}
	one, _ := r.insert(t, of(dave))
	want := read(one.ID)
	for _, n := range ns {
		want.ID, want.RecipientAccountID, want.SeveranceID, want.DedupeKey = n.ID, n.RecipientAccountID, n.SeveranceID, n.DedupeKey
		if got := read(n.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("Notification(%s) = %+v; want %+v, as InsertNotification inserts it", n.ID, got, want)
		}
	}
	again := ns[0]
	again.ID = r.ids.NewID()
	r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
		got, err = r.repo.InsertNotificationsForEach(ctx, tx, []notification.Notification{again})
		return err
	})
	if len(got) != 0 {
		t.Errorf("InsertNotificationsForEach of a dedupe key again = %v, want none", got)
	}

	// Rows of one recipient that differ by their source, its domain, and their time, without a
	// severance.
	carol := r.ids.NewID()
	follow := func(source, domain string, at time.Time) notification.Notification {
		id := r.ids.NewID()
		return notification.Notification{
			ID: id, RecipientAccountID: carol, Type: notification.TypeFollow, SourceAccountID: source, SourceDomain: domain,
			DedupeKey: notification.FollowKey(notification.TypeFollow, r.ids.NewID()), CreatedAt: at,
		}
	}
	follows := []notification.Notification{follow(r.ids.NewID(), "", r.clock.Now()), follow(r.ids.NewID(), "remote.example", r.clock.Now().Add(time.Second))}
	r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
		got, err = r.repo.InsertNotificationsForEach(ctx, tx, follows)
		return err
	})
	if !maps.Equal(got, map[string]bool{follows[0].ID: true, follows[1].ID: true}) {
		t.Errorf("InsertNotificationsForEach(two follows of carol) = %v, want both", got)
	}
	for _, n := range follows {
		one := n
		one.ID, one.RecipientAccountID, one.DedupeKey = r.ids.NewID(), r.ids.NewID(), "follow:"+r.ids.NewID()
		single, _ := r.insert(t, one)
		want := read(single.ID)
		want.ID, want.RecipientAccountID, want.DedupeKey = n.ID, n.RecipientAccountID, n.DedupeKey
		if got := read(n.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("Notification(%s) = %+v; want %+v, as InsertNotification inserts it", n.ID, got, want)
		}
	}
}

// notificationRepoInsertsFor checks that InsertNotificationsFor inserts for each recipient the
// notification that InsertNotification inserts, and skips the recipients who have one with its
// dedupe key.
func notificationRepoInsertsFor(t *testing.T, r *notificationRepo) {
	alice, bob, carol, dave := r.ids.NewID(), r.ids.NewID(), r.ids.NewID(), r.ids.NewID()
	n := notification.Notification{
		Type: notification.TypeMention, SourceAccountID: r.ids.NewID(), SourceDomain: "remote.example", StatusID: r.ids.NewID(),
		DedupeKey: "mention:" + r.ids.NewID(), CreatedAt: r.clock.Now(),
	}
	insertFor := func(recipients ...string) (map[string]bool, []string) {
		t.Helper()
		ids := make([]string, len(recipients))
		for i := range ids {
			ids[i] = r.ids.NewID()
		}
		var got map[string]bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
			got, err = r.repo.InsertNotificationsFor(ctx, tx, n, ids, recipients)
			return err
		})
		return got, ids
	}
	got, ids := insertFor(alice, bob)
	if !maps.Equal(got, map[string]bool{alice: true, bob: true}) {
		t.Errorf("InsertNotificationsFor(alice, bob) = %v, want both", got)
	}
	// The single insert of the same notification, to compare with.
	one := n
	one.RecipientAccountID = dave
	one, _ = r.insert(t, one)
	read := func(id string) (n notification.Notification) {
		t.Helper()
		r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
			n, err = r.repo.Notification(ctx, tx, id)
			return err
		})
		return n
	}
	want := read(one.ID)
	for i, recipient := range []string{alice, bob} {
		got := read(ids[i])
		want.ID, want.RecipientAccountID = ids[i], recipient
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Notification(%s) = %+v; want %+v, as InsertNotification inserts it", ids[i], got, want)
		}
	}
	if got, _ := insertFor(alice, carol); !maps.Equal(got, map[string]bool{carol: true}) {
		t.Errorf("InsertNotificationsFor(alice again, carol) = %v, want carol alone", got)
	}
	if got, _ := insertFor(); len(got) != 0 {
		t.Errorf("InsertNotificationsFor(nobody) = %v", got)
	}
}
