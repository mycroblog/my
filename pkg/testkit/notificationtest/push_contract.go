// SPDX-License-Identifier: AGPL-3.0-only

package notificationtest

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/pkg/testkit"
)

// PushHarness is one database under test: an empty database with the product schema, its
// UnitOfWork, and the Web Push subscriptions of the notification repository on it.
type PushHarness struct {
	UnitOfWork uow.UnitOfWork
	Push       appnotification.PushRepository
}

// PushFactory returns a harness on a new, empty database. The factory registers the cleanup
// of everything it creates with t.Cleanup.
type PushFactory func(t *testing.T) PushHarness

// PushSubscriptionContract verifies the Web Push subscriptions of a database adapter together
// with the notification module's PushService (FR-206): one subscription per grant and per
// endpoint, the alerts in a stable order, changing the alerts of a grant's browser in place,
// the subscriptions that take a type, those that take every type but some, deleting the subscription of a grant, and the push job,
// which sends to a subscription that takes the type while its grant is active, sends nothing
// once the subscription is gone, and deletes a subscription that the push service reports gone
// or whose grant has ended.
func PushSubscriptionContract(t *testing.T, newHarness PushFactory) {
	t.Helper()
	cases := []struct {
		name string
		run  func(t *testing.T, e *pushEnv)
	}{
		{"KeepsOneSubscriptionPerGrantAndEndpoint", pushSubscriptions},
		{"ListsTheSubscriptionsOfAType", pushSubscriptionIDs},
		{"TakesEveryTypeButTheExceptions", pushEveryType},
		{"RejectsInvalidSubscriptions", pushRejects},
		{"SendsOnlyToLiveSubscriptions", pushJobs},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, newPushEnv(t, newHarness)) })
	}
}

// Keys of the example of RFC 8291 Appendix A.
const (
	contractPushP256DH = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	contractPushAuth   = "BTBZMqHH6r4Tts7J_aSIgg"
	contractPushAcct   = "01890a5d-ac96-774b-bcce-b302099a8057"
)

type pushEnv struct {
	h        PushHarness
	clock    *testkit.Clock
	sender   *stubPushSender
	audience *stubPushAudience
	svc      *appnotification.PushService
	jobs     *queue.JobHandlerRegistry
}

func newPushEnv(t *testing.T, newHarness PushFactory) *pushEnv {
	t.Helper()
	h := newHarness(t)
	clock := testkit.NewClock(time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC))
	e := &pushEnv{
		h: h, clock: clock, sender: &stubPushSender{outcome: appnotification.PushDelivered},
		audience: &stubPushAudience{ended: map[string]bool{}}, jobs: &queue.JobHandlerRegistry{},
	}
	e.svc = appnotification.NewPushService(appnotification.PushDeps{
		UnitOfWork: h.UnitOfWork, Repository: h.Push, Clock: clock, IDs: testkit.NewIDGenerator(clock),
		Sender: e.sender, Audience: e.audience, Host: "social.example",
	})
	e.svc.RegisterPushJobs(e.jobs)
	return e
}

func (e *pushEnv) subscribe(t *testing.T, family, endpoint string, alerts ...notification.Type) notification.PushSubscription {
	t.Helper()
	s, err := e.svc.Subscribe(t.Context(), appnotification.SubscribeInput{
		AccountID: contractPushAcct, TokenFamilyID: family, Endpoint: endpoint,
		KeyP256DH: contractPushP256DH, KeyAuth: contractPushAuth + "==", Alerts: alerts,
	})
	if err != nil {
		t.Fatalf("Subscribe(%s, %s): %v", family, endpoint, err)
	}
	return s
}

func (e *pushEnv) ofFamily(t *testing.T, family string) (notification.PushSubscription, bool) {
	t.Helper()
	s, err := e.h.Push.FindPushSubscriptionOfFamily(t.Context(), family)
	if errors.Is(err, appnotification.ErrNotFound) {
		return s, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return s, true
}

func pushSubscriptions(t *testing.T, e *pushEnv) {
	first := e.subscribe(t, testkit.NamedID("family-1"), "https://push.example.net/1", notification.TypeMention, notification.TypeFollow, notification.TypeMention)
	if want := []notification.Type{notification.TypeFollow, notification.TypeMention}; !reflect.DeepEqual(first.Alerts, want) {
		t.Errorf("alerts = %v, want %v", first.Alerts, want)
	}
	if first.KeyAuth != contractPushAuth {
		t.Errorf("auth = %q, want it without padding", first.KeyAuth)
	}
	got, ok := e.ofFamily(t, testkit.NamedID("family-1"))
	if !ok || !reflect.DeepEqual(got, first) {
		t.Errorf("FindPushSubscriptionOfFamily = %+v, %v; want %+v", got, ok, first)
	}
	if byID, err := e.h.Push.FindPushSubscription(t.Context(), first.ID); err != nil || !reflect.DeepEqual(byID, first) {
		t.Errorf("FindPushSubscription = %+v, %v", byID, err)
	}

	// The same browser changes its alerts: the subscription stays.
	e.clock.Advance(time.Minute)
	changed := e.subscribe(t, testkit.NamedID("family-1"), "https://push.example.net/1", notification.TypeBoost)
	if changed.ID != first.ID || !changed.CreatedAt.Equal(first.CreatedAt) || !changed.UpdatedAt.After(first.UpdatedAt) {
		t.Errorf("changed = %+v, want the ID and creation of %+v", changed, first)
	}
	if got, _ := e.ofFamily(t, testkit.NamedID("family-1")); !reflect.DeepEqual(got.Alerts, []notification.Type{notification.TypeBoost}) {
		t.Errorf("alerts after the change = %v", got.Alerts)
	}

	// Another grant registers the same endpoint: it takes the endpoint over.
	other := e.subscribe(t, testkit.NamedID("family-2"), "https://push.example.net/1", notification.TypeMention)
	if _, ok := e.ofFamily(t, testkit.NamedID("family-1")); ok {
		t.Error("the first grant keeps a subscription with the endpoint of the second")
	}
	if _, err := e.h.Push.FindPushSubscription(t.Context(), first.ID); !errors.Is(err, appnotification.ErrNotFound) {
		t.Errorf("FindPushSubscription of the replaced = %v, want ErrNotFound", err)
	}

	// The grant subscribes another browser: it replaces its subscription.
	moved := e.subscribe(t, testkit.NamedID("family-2"), "https://push.example.net/2", notification.TypeMention)
	if moved.ID == other.ID {
		t.Error("a new endpoint keeps the ID of the old subscription")
	}
	if got, _ := e.ofFamily(t, testkit.NamedID("family-2")); got.Endpoint != "https://push.example.net/2" {
		t.Errorf("endpoint = %s", got.Endpoint)
	}

	// Being told of the reads is asked for, kept, and taken back by registering without it.
	for _, want := range []bool{true, false} {
		in := appnotification.SubscribeInput{
			AccountID: contractPushAcct, TokenFamilyID: testkit.NamedID("family-2"), Endpoint: "https://push.example.net/2",
			KeyP256DH: contractPushP256DH, KeyAuth: contractPushAuth, NotificationsRead: want,
		}
		if _, err := e.svc.Subscribe(t.Context(), in); err != nil {
			t.Fatal(err)
		}
		if got, _ := e.ofFamily(t, testkit.NamedID("family-2")); got.NotificationsRead != want {
			t.Errorf("NotificationsRead = %v, want %v", got.NotificationsRead, want)
		}
	}

	if err := e.svc.Unsubscribe(t.Context(), testkit.NamedID("family-2")); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.ofFamily(t, testkit.NamedID("family-2")); ok {
		t.Error("Unsubscribe left the subscription")
	}
	if err := e.svc.Unsubscribe(t.Context(), testkit.NamedID("family-2")); err != nil {
		t.Errorf("Unsubscribe again: %v", err)
	}
}

func pushSubscriptionIDs(t *testing.T, e *pushEnv) {
	a := e.subscribe(t, testkit.NamedID("family-a"), "https://push.example.net/a", notification.TypeMention, notification.TypeBoost)
	b := e.subscribe(t, testkit.NamedID("family-b"), "https://push.example.net/b", notification.TypeMention)
	ids := func(acct string, typ notification.Type) []string {
		t.Helper()
		var out []string
		err := e.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
			var err error
			out, err = e.h.Push.PushSubscriptionIDs(t.Context(), tx, acct, typ)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := ids(contractPushAcct, notification.TypeMention); !reflect.DeepEqual(got, []string{a.ID, b.ID}) {
		t.Errorf("mention = %v, want %v", got, []string{a.ID, b.ID})
	}
	if got := ids(contractPushAcct, notification.TypeBoost); !reflect.DeepEqual(got, []string{a.ID}) {
		t.Errorf("boost = %v", got)
	}
	if got := ids(contractPushAcct, notification.TypeFollow); len(got) != 0 {
		t.Errorf("follow = %v", got)
	}
	if got := ids("01890a5d-ac96-774b-bcce-b302099a8058", notification.TypeMention); len(got) != 0 {
		t.Errorf("another account = %v", got)
	}
	other := "01890a5d-ac96-774b-bcce-b302099a8058"
	var of map[string][]string
	if err := e.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) (err error) {
		of, err = e.h.Push.PushSubscriptionIDsOf(t.Context(), tx, []string{contractPushAcct, other}, notification.TypeMention)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if want := map[string][]string{contractPushAcct: {a.ID, b.ID}}; !reflect.DeepEqual(of, want) {
		t.Errorf("PushSubscriptionIDsOf(mention) = %v, want %v, as PushSubscriptionIDs", of, want)
	}
	err := e.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		deleted, err := e.h.Push.DeletePushSubscription(t.Context(), tx, a.ID)
		if err == nil && !deleted {
			t.Error("DeletePushSubscription reports nothing deleted")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(contractPushAcct, notification.TypeBoost); len(got) != 0 {
		t.Errorf("boost after the deletion = %v", got)
	}
}

// pushEveryType checks a subscription to every type: it takes also a type that this version does not
// know, but none of its exceptions, which are kept when they are unknown, and go with it.
func pushEveryType(t *testing.T, e *pushEnv) {
	const addedLater, exceptLater = notification.Type("added_later"), notification.Type("poke")
	family, endpoint := testkit.NamedID("family-every"), "https://push.example.net/every"
	subscribe := func(except ...notification.Type) notification.PushSubscription {
		t.Helper()
		s, err := e.svc.Subscribe(t.Context(), appnotification.SubscribeInput{
			AccountID: contractPushAcct, TokenFamilyID: family, Endpoint: endpoint, KeyP256DH: contractPushP256DH, KeyAuth: contractPushAuth,
			Alerts: []notification.Type{notification.TypeMention}, EveryType: true, Except: except,
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := e.ofFamily(t, family); !reflect.DeepEqual(got, s) {
			t.Errorf("FindPushSubscriptionOfFamily = %+v, want %+v", got, s)
		}
		return s
	}
	takes := func(typ notification.Type) bool {
		t.Helper()
		var one []string
		var several map[string][]string
		if err := e.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) (err error) {
			if one, err = e.h.Push.PushSubscriptionIDs(t.Context(), tx, contractPushAcct, typ); err != nil {
				return err
			}
			several, err = e.h.Push.PushSubscriptionIDsOf(t.Context(), tx, []string{contractPushAcct}, typ)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if len(one) != len(several[contractPushAcct]) {
			t.Errorf("%s: PushSubscriptionIDs = %v, PushSubscriptionIDsOf = %v", typ, one, several)
		}
		return len(one) == 1
	}
	check := func(want map[notification.Type]bool) {
		t.Helper()
		for typ, w := range want {
			if got := takes(typ); got != w {
				t.Errorf("takes %s = %v, want %v", typ, got, w)
			}
		}
	}
	first := subscribe(exceptLater, notification.TypeBoost)
	if want := []notification.Type{notification.TypeBoost, exceptLater}; !reflect.DeepEqual(first.Except, want) {
		t.Errorf("exceptions = %v, want %v", first.Except, want)
	}
	check(map[notification.Type]bool{notification.TypeMention: true, notification.TypeFollow: true, addedLater: true, notification.TypeBoost: false, exceptLater: false})

	// Registering again replaces the exceptions, and naming the types ends taking every type.
	if again := subscribe(); again.ID != first.ID {
		t.Errorf("ID = %s after the change, want %s", again.ID, first.ID)
	}
	check(map[notification.Type]bool{notification.TypeBoost: true, exceptLater: true})
	e.subscribe(t, family, endpoint, notification.TypeFollow, exceptLater)
	got, _ := e.ofFamily(t, family)
	if got.EveryType || !reflect.DeepEqual(got.Alerts, []notification.Type{notification.TypeFollow}) {
		t.Errorf("subscription = %+v, want follow alone, without the unknown type", got)
	}
	check(map[notification.Type]bool{notification.TypeFollow: true, notification.TypeMention: false, addedLater: false})

	subscribe(notification.TypeBoost)
	if err := e.svc.Unsubscribe(t.Context(), family); err != nil {
		t.Fatal(err)
	}
	check(map[notification.Type]bool{notification.TypeMention: false})
}

func pushRejects(t *testing.T, e *pushEnv) {
	cases := []struct {
		name string
		in   appnotification.SubscribeInput
		want error
	}{
		{"http endpoint", appnotification.SubscribeInput{Endpoint: "http://push.example.net/1", KeyP256DH: contractPushP256DH, KeyAuth: contractPushAuth}, notification.ErrInvalidPushEndpoint},
		{"relative endpoint", appnotification.SubscribeInput{Endpoint: "/push", KeyP256DH: contractPushP256DH, KeyAuth: contractPushAuth}, notification.ErrInvalidPushEndpoint},
		{"short key", appnotification.SubscribeInput{Endpoint: "https://push.example.net/1", KeyP256DH: "BCVx", KeyAuth: contractPushAuth}, notification.ErrInvalidPushKey},
		{"short auth", appnotification.SubscribeInput{Endpoint: "https://push.example.net/1", KeyP256DH: contractPushP256DH, KeyAuth: "BTBZ"}, notification.ErrInvalidPushKey},
		{"exception that is no name", appnotification.SubscribeInput{Endpoint: "https://push.example.net/1", KeyP256DH: contractPushP256DH, KeyAuth: contractPushAuth, EveryType: true, Except: []notification.Type{"Poke!"}}, notification.ErrInvalidPushExceptions},
	}
	for _, tc := range cases {
		tc.in.AccountID, tc.in.TokenFamilyID = contractPushAcct, testkit.NamedID("family")
		if _, err := e.svc.Subscribe(t.Context(), tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: Subscribe = %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, ok := e.ofFamily(t, testkit.NamedID("family")); ok {
		t.Error("an invalid subscription was stored")
	}
}

func pushJobs(t *testing.T, e *pushEnv) {
	handler, _, ok := e.jobs.Lookup(appnotification.JobPush)
	if !ok {
		t.Fatal("no handler of JobPush")
	}
	sub := e.subscribe(t, testkit.NamedID("family-j"), "https://push.example.net/j", notification.TypeMention)
	run := func(subID string, typ notification.Type) queue.Result {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{
			"subscription_id": subID, "notification_id": "01890a5d-ac96-774b-bcce-b302099a8059", "account_id": contractPushAcct,
			"type": string(typ), "source_account_id": "01890a5d-ac96-774b-bcce-b302099a805a", "status_id": "01890a5d-ac96-774b-bcce-b302099a805b",
		})
		return handler(t.Context(), queue.Job{ID: testkit.NamedID("job"), Type: appnotification.JobPush, Payload: payload, Attempt: 1})
	}

	if r := run(sub.ID, notification.TypeMention); !r.IsDone() {
		t.Fatalf("push = %+v", r)
	}
	if r := run(sub.ID, notification.TypeMention); !r.IsDone() {
		t.Fatalf("push again = %+v", r)
	}
	sent := e.sender.sent()
	if len(sent) != 2 || sent[0].Topic != "01890a5dac96774bbcceb302099a8059" || sent[0].Topic != sent[1].Topic || sent[0].TTL != appnotification.PushTTL {
		t.Fatalf("sent = %+v, want two messages with the notification's topic", sent)
	}
	var payload appnotification.PushPayload
	if err := json.Unmarshal(sent[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Type != notification.TypeMention || payload.Title == "" || payload.Path != "/notifications/"+payload.NotificationID || payload.NotificationID != "01890a5d-ac96-774b-bcce-b302099a8059" {
		t.Errorf("payload = %+v", payload)
	}

	// A type that the subscription does not take sends nothing.
	if r := run(sub.ID, notification.TypeFollow); !r.IsDone() || len(e.sender.sent()) != 2 {
		t.Errorf("follow = %+v, %d sent", r, len(e.sender.sent()))
	}

	// A temporary failure is retried; the push service's Retry-After wins.
	e.sender.set(appnotification.PushRetry, time.Minute)
	if r := run(sub.ID, notification.TypeMention); !r.IsRetry() || r.After() != time.Minute {
		t.Errorf("retry = %+v", r)
	}

	// The push service reports the subscription gone: it is deleted, and the job is done.
	e.sender.set(appnotification.PushGone, 0)
	if r := run(sub.ID, notification.TypeMention); !r.IsDone() {
		t.Errorf("gone = %+v", r)
	}
	if _, ok := e.ofFamily(t, testkit.NamedID("family-j")); ok {
		t.Error("a gone subscription remains")
	}
	n := len(e.sender.sent())
	if r := run(sub.ID, notification.TypeMention); !r.IsDone() || len(e.sender.sent()) != n {
		t.Errorf("push to a deleted subscription = %+v, %d sent", r, len(e.sender.sent())-n)
	}

	// A grant that ended: its subscription is deleted without a message.
	e.sender.set(appnotification.PushDelivered, 0)
	ended := e.subscribe(t, testkit.NamedID("family-ended"), "https://push.example.net/ended", notification.TypeMention)
	e.audience.end(testkit.NamedID("family-ended"))
	n = len(e.sender.sent())
	if r := run(ended.ID, notification.TypeMention); !r.IsDone() || len(e.sender.sent()) != n {
		t.Errorf("push to an ended grant = %+v, %d sent", r, len(e.sender.sent())-n)
	}
	if _, ok := e.ofFamily(t, testkit.NamedID("family-ended")); ok {
		t.Error("the subscription of an ended grant remains")
	}
}

type stubPushSender struct {
	mu      sync.Mutex
	outcome appnotification.PushOutcome
	after   time.Duration
	msgs    []appnotification.PushMessage
}

func (s *stubPushSender) set(o appnotification.PushOutcome, after time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outcome, s.after = o, after
}

func (s *stubPushSender) sent() []appnotification.PushMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]appnotification.PushMessage(nil), s.msgs...)
}

func (s *stubPushSender) ServerKey() string { return contractPushP256DH }

func (s *stubPushSender) Send(_ context.Context, _ notification.PushSubscription, m appnotification.PushMessage) (appnotification.PushResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, m)
	return appnotification.PushResult{Outcome: s.outcome, StatusCode: 201, RetryAfter: s.after}, nil
}

type stubPushAudience struct {
	mu    sync.Mutex
	ended map[string]bool
	// thirdParty holds the grants of other clients than the server's own.
	thirdParty map[string]bool
}

func (a *stubPushAudience) end(family string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ended[family] = true
}

func (a *stubPushAudience) GrantActive(_ context.Context, family string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.ended[family], nil
}

func (a *stubPushAudience) Omit(_ context.Context, family string) (appnotification.Omit, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return appnotification.Omit{Moderator: a.thirdParty[family]}, nil
}

func (a *stubPushAudience) Deactivated(context.Context, string) (bool, error) { return false, nil }

func (a *stubPushAudience) Locale(context.Context, string) (string, error) { return "en", nil }

func (a *stubPushAudience) Account(context.Context, string) (appnotification.PushAccount, error) {
	return appnotification.PushAccount{DisplayName: "Carol", Acct: "carol@remote.example"}, nil
}

// StatusVisible shows every status: the recheck of visibility is the push job's own test.
func (a *stubPushAudience) StatusVisible(context.Context, string, string) (bool, error) {
	return true, nil
}
