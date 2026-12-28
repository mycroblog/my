// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/kernel"
	appnotification "github.com/mycroblog/my/internal/app/notification"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/interface/clientapi/apitest"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// pushService records the messages posted to it and answers them with status.
type pushService struct {
	mu     sync.Mutex
	status int
	reqs   []*kernel.HTTPRequest
}

func (p *pushService) Do(_ context.Context, r *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reqs = append(p.reqs, r)
	return &kernel.HTTPResponse{StatusCode: p.status, Header: http.Header{}, URL: r.URL, Body: io.NopCloser(strings.NewReader(""))}, nil
}

func (p *pushService) sent() []*kernel.HTTPRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*kernel.HTTPRequest(nil), p.reqs...)
}

// openPushMessage is the message of a notification that openPush decrypts.
func openPushMessage(t *testing.T, body []byte, ua *ecdh.PrivateKey, auth []byte) appnotification.PushPayload {
	t.Helper()
	plain := openPush(t, body, ua, auth)
	var p appnotification.PushPayload
	if err := json.Unmarshal(plain, &p); err != nil {
		t.Fatalf("payload %q: %v", plain, err)
	}
	return p
}

// openPush decrypts a message body for the browser's key (RFC 8291 §3.4) and returns its payload.
func openPush(t *testing.T, body []byte, ua *ecdh.PrivateKey, auth []byte) []byte {
	t.Helper()
	salt, idLen := body[:16], int(body[20])
	as, err := ecdh.P256().NewPublicKey(body[21 : 21+idLen])
	if err != nil {
		t.Fatal(err)
	}
	secret, err := ua.ECDH(as)
	if err != nil {
		t.Fatal(err)
	}
	info := append(append([]byte("WebPush: info\x00"), ua.PublicKey().Bytes()...), as.Bytes()...)
	ikm, _ := hkdf.Key(sha256.New, secret, auth, string(info), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[21+idLen:], nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	return plain[:len(plain)-1]
}

// TestWebPush drives Web Push end to end on the real database with the inline queue: the
// server key in the instance, registering the subscription of a grant with its alerts, also every type and
// ones the server does not know, the
// encrypted message of a mention in the recipient's locale, no message for a type the
// subscription does not take, and the deletion of a subscription that the push service
// reports gone.
func TestWebPush(t *testing.T) {
	t.Parallel()
	const vapidKey = "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_QUEUE": "inline", "MY_VAPID_PRIVATE_KEY": vapidKey,
	})
	service := &pushService{status: http.StatusCreated}
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler), HTTPClient: service})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	h, spec, ctx := app.Handler(), apitest.Load(t), t.Context()

	alice, err := app.Identity.CreateAdmin(ctx, identity.CreateAdminInput{
		Username: "alice", Email: "alice@example.com", Password: "correct horse battery staple",
	})
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	if _, err := app.Identity.UpdatePreferences(ctx, alice.User.ID, identity.PreferencesUpdate{Locale: new("ja")}); err != nil {
		t.Fatalf("UpdatePreferences: %v", err)
	}
	bob, err := app.Identity.RegisterLocalUser(ctx, identity.RegisterInput{
		Username: "bob", Password: "correct horse battery staple", DisplayName: "Bob", Locale: "en",
	})
	if err != nil {
		t.Fatalf("RegisterLocalUser: %v", err)
	}
	token := issueAccessToken(t, app, alice.User.ID, "push read:blocks")
	send := func(method, path, body string) *http.Response {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		return spec.Serve(t, h, req)
	}

	res := spec.Serve(t, h, httptest.NewRequest(http.MethodGet, "/api/v1/instance", nil))
	var inst clientapi.Instance
	if err := json.NewDecoder(res.Body).Decode(&inst); err != nil {
		t.Fatal(err)
	}
	if inst.PushServerKey == nil || *inst.PushServerKey == "" {
		t.Fatal("the instance has no push_server_key")
	}

	if res := send(http.MethodGet, "/api/v1/push/subscription", ""); res.StatusCode != http.StatusNotFound {
		t.Fatalf("GET before subscribing = %d, want 404", res.StatusCode)
	}
	ua, err := ecdh.P256().GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	auth := []byte("0123456789abcdef")
	subscribe := `{"endpoint":"https://push.example.net/send/1","keys":{"p256dh":"` +
		base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()) + `","auth":"` + base64.RawURLEncoding.EncodeToString(auth) +
		`"},"alerts":["mention","mention"]}`
	if res := send(http.MethodPut, "/api/v1/push/subscription", strings.Replace(subscribe, "https://", "http://", 1)); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("PUT with an http endpoint = %d, want 422", res.StatusCode)
	}
	// A subscription may name every notification type (#4172), event_blocked_attendee with a scope of blocks.
	var sub clientapi.PushSubscription
	every := []string{}
	for _, v := range spec.Doc().Components.Schemas["NotificationType"].Value.Enum {
		every = append(every, v.(string))
	}
	alerts, err := json.Marshal(every)
	if err != nil {
		t.Fatal(err)
	}
	res = send(http.MethodPut, "/api/v1/push/subscription", strings.Replace(subscribe, `["mention","mention"]`, string(alerts), 1))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("PUT with every type = %d, want 200", res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(&sub); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, a := range sub.Alerts {
		got = append(got, string(a))
	}
	slices.Sort(got)
	slices.Sort(every)
	if len(every) == 0 || !slices.Equal(got, every) {
		t.Errorf("alerts = %v, want every type %v", got, every)
	}

	// A type that the server does not know is left out of the alerts and kept among the exceptions.
	for _, tc := range []struct{ body, alerts, except string }{
		{`["poke","mention"]`, `["mention"]`, `null`},
		{`["poke"]`, `[]`, `null`},
		{`[],"alerts_except":["poke","mention","mention"]`, ``, `["mention","poke"]`},
		{`["mention"],"alerts_except":[]`, ``, `[]`},
	} {
		body := strings.Replace(subscribe, `["mention","mention"]`, tc.body, 1)
		for _, req := range []struct{ method, body string }{{http.MethodPut, body}, {http.MethodGet, ""}} {
			res := send(req.method, "/api/v1/push/subscription", req.body)
			if res.StatusCode != http.StatusOK {
				t.Fatalf("%s with alerts %s = %d, want 200", req.method, tc.body, res.StatusCode)
			}
			sub = clientapi.PushSubscription{}
			if err := json.NewDecoder(res.Body).Decode(&sub); err != nil {
				t.Fatal(err)
			}
			want := tc.alerts
			if want == "" { // every type but the exceptions that the server knows
				types := 0
				for _, v := range every {
					if !strings.Contains(tc.except, `"`+v+`"`) {
						types++
						if !slices.Contains(sub.Alerts, clientapi.NotificationType(v)) {
							t.Errorf("%s with alerts %s: %s is not pushed", req.method, tc.body, v)
						}
					}
				}
				if len(sub.Alerts) != types {
					t.Errorf("%s with alerts %s: %d types pushed, want %d", req.method, tc.body, len(sub.Alerts), types)
				}
			} else if got, _ := json.Marshal(sub.Alerts); string(got) != want {
				t.Errorf("%s with alerts %s = %s, want %s", req.method, tc.body, got, want)
			}
			if got, _ := json.Marshal(sub.AlertsExcept); string(got) != tc.except {
				t.Errorf("%s with alerts %s: alerts_except = %s, want %s", req.method, tc.body, got, tc.except)
			}
		}
	}
	if res := send(http.MethodPut, "/api/v1/push/subscription", strings.Replace(subscribe, `["mention","mention"]`, `[],"alerts_except":["Poke!"]`, 1)); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("PUT with an exception that is no name = %d, want 422", res.StatusCode)
	}

	res = send(http.MethodPut, "/api/v1/push/subscription", subscribe)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("PUT = %d", res.StatusCode)
	}
	sub = clientapi.PushSubscription{}
	if err := json.NewDecoder(res.Body).Decode(&sub); err != nil {
		t.Fatal(err)
	}
	if len(sub.Alerts) != 1 || sub.Alerts[0] != clientapi.NotificationTypeMention || sub.ServerKey != *inst.PushServerKey {
		t.Errorf("subscription = %+v", sub)
	}

	post := func(text string) string {
		t.Helper()
		p, err := app.Content.Create(ctx, appcontent.CreateInput{
			AuthorAccountID: bob.AccountID, TextInput: appcontent.TextInput{Text: text}, Visibility: domcontent.VisibilityPublic,
		})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		return p.Status.ID
	}
	post("@alice hello")
	reqs := service.sent()
	if len(reqs) != 1 {
		t.Fatalf("%d messages, want 1", len(reqs))
	}
	if reqs[0].URL != "https://push.example.net/send/1" || !strings.HasPrefix(reqs[0].Header.Get("Authorization"), "vapid t=") {
		t.Errorf("message to %s with Authorization %q", reqs[0].URL, reqs[0].Header.Get("Authorization"))
	}
	msg := openPushMessage(t, reqs[0].Body, ua, auth)
	if msg.Type != "mention" || msg.Path != "/notifications/"+msg.NotificationID || msg.Lang != "ja" || msg.Title != "Bobさんがあなたをメンションしました" || msg.NotificationID == "" ||
		msg.UnreadCount == nil || *msg.UnreadCount != 1 {
		t.Errorf("message = %+v", msg)
	}

	// A favourite is a type the subscription does not take.
	alicePost, err := app.Content.Create(ctx, appcontent.CreateInput{
		AuthorAccountID: alice.AccountID, TextInput: appcontent.TextInput{Text: "hi"}, Visibility: domcontent.VisibilityPublic,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Interactions.Favourite(ctx, bob.AccountID, alicePost.Status.ID); err != nil {
		t.Fatal(err)
	}
	if n := len(service.sent()); n != 1 {
		t.Errorf("%d messages after a favourite, want 1", n)
	}

	// The push service reports the subscription gone: it is deleted.
	service.mu.Lock()
	service.status = http.StatusGone
	service.mu.Unlock()
	post("@alice again")
	if n := len(service.sent()); n != 2 {
		t.Errorf("%d messages, want 2", n)
	}
	if res := send(http.MethodGet, "/api/v1/push/subscription", ""); res.StatusCode != http.StatusNotFound {
		t.Errorf("GET after 410 = %d, want 404", res.StatusCode)
	}
	if res := send(http.MethodDelete, "/api/v1/push/subscription", ""); res.StatusCode != http.StatusNoContent {
		t.Errorf("DELETE = %d, want 204", res.StatusCode)
	}
}

// TestWebPushOff checks that an instance without vapid_private_key offers no Web Push.
func TestWebPushOff(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_QUEUE": "inline"})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	h, spec := app.Handler(), apitest.Load(t)
	alice, err := app.Identity.CreateAdmin(t.Context(), identity.CreateAdminInput{
		Username: "alice", Email: "alice@example.com", Password: "correct horse battery staple",
	})
	if err != nil {
		t.Fatal(err)
	}
	res := spec.Serve(t, h, httptest.NewRequest(http.MethodGet, "/api/v1/instance", nil))
	var inst clientapi.Instance
	if err := json.NewDecoder(res.Body).Decode(&inst); err != nil {
		t.Fatal(err)
	}
	if inst.PushServerKey != nil {
		t.Errorf("push_server_key = %q, want none", *inst.PushServerKey)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/push/subscription", strings.NewReader(
		`{"endpoint":"https://push.example.net/1","keys":{"p256dh":"x","auth":"y"},"alerts":[]}`))
	req.Header.Set("Authorization", "Bearer "+issueAccessToken(t, app, alice.User.ID, "push"))
	req.Header.Set("Content-Type", "application/json")
	if res := spec.Serve(t, h, req); res.StatusCode != http.StatusNotFound {
		t.Errorf("PUT = %d, want 404", res.StatusCode)
	}
}

// TestWebPushQueuedBeforeDeactivation runs, once the recipient has deactivated the account, a job
// that a mention queued before it: the message stays unsent (ADR-0089 §16).
func TestWebPushQueuedBeforeDeactivation(t *testing.T) {
	t.Parallel()
	const vapidKey = "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"
	service := &pushService{status: http.StatusCreated}
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_VAPID_PRIVATE_KEY": vapidKey,
	})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler), HTTPClient: service})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	h, spec, ctx := app.Handler(), apitest.Load(t), t.Context()
	const password = "correct horse battery staple"
	if _, err := app.Identity.CreateAdmin(ctx, identity.CreateAdminInput{Username: "root", Email: "root@example.com", Password: password}); err != nil {
		t.Fatal(err)
	}
	alice, err := app.Identity.RegisterLocalUser(ctx, identity.RegisterInput{Username: "alice", Password: password, Locale: "en"})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := app.Identity.RegisterLocalUser(ctx, identity.RegisterInput{Username: "bob", Password: password, Locale: "en"})
	if err != nil {
		t.Fatal(err)
	}
	token := issueAccessToken(t, app, alice.User.ID, "")
	send := func(method, path, body string) *http.Response {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		return spec.Serve(t, h, req)
	}
	ua, err := ecdh.P256().GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	subscribe := `{"endpoint":"https://push.example.net/send/1","keys":{"p256dh":"` +
		base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()) + `","auth":"` + base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef")) +
		`"},"alerts":["mention"]}`
	if res := send(http.MethodPut, "/api/v1/push/subscription", subscribe); res.StatusCode != http.StatusOK {
		t.Fatalf("PUT = %d", res.StatusCode)
	}
	drain := func() {
		t.Helper()
		for {
			ran, err := app.Runner.RunOnce(ctx)
			if err != nil {
				t.Fatalf("RunOnce: %v", err)
			}
			if !ran {
				return
			}
		}
	}
	post := func(text string) {
		t.Helper()
		if _, err := app.Content.Create(ctx, appcontent.CreateInput{
			AuthorAccountID: bob.AccountID, TextInput: appcontent.TextInput{Text: text}, Visibility: domcontent.VisibilityPublic,
		}); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	// A mention before: the worker sends it, so the path works.
	post("@alice before")
	drain()
	if n := len(service.sent()); n != 1 {
		t.Fatalf("%d messages before the deactivation, want 1", n)
	}

	// A mention queued before the deactivation, which the worker runs after it.
	post("@alice just before")
	if res := send(http.MethodPost, "/api/v1/accounts/deactivation", `{"password":"`+password+`"}`); res.StatusCode != http.StatusOK {
		t.Fatalf("POST /accounts/deactivation = %d", res.StatusCode)
	}
	drain()
	if n := len(service.sent()); n != 1 {
		t.Errorf("%d messages after the deactivation, want the 1 from before", n)
	}
}

// TestWebPushOfReads drives the messages about reads end to end on the queue of the database: the
// feature that tells of them, a phone that asks for them, and the marker moved on a computer whose
// own subscription, which asks too, is not told.
func TestWebPushOfReads(t *testing.T) {
	t.Parallel()
	const vapidKey = "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"
	service, clock := &pushService{status: http.StatusCreated}, testkit.NewClock(time.Now())
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_VAPID_PRIVATE_KEY": vapidKey,
	})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler), HTTPClient: service, Clock: clock})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	h, spec, ctx := app.Handler(), apitest.Load(t), t.Context()
	const password = "correct horse battery staple"
	alice, err := app.Identity.CreateAdmin(ctx, identity.CreateAdminInput{Username: "alice", Email: "alice@example.com", Password: password})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := app.Identity.RegisterLocalUser(ctx, identity.RegisterInput{Username: "bob", Password: password, Locale: "en"})
	if err != nil {
		t.Fatal(err)
	}
	send := func(token, method, path, body string, out any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		res := spec.Serve(t, h, req)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s %s = %d", method, path, res.StatusCode)
		}
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	drain := func() []*kernel.HTTPRequest {
		t.Helper()
		before := len(service.sent())
		for {
			ran, err := app.Runner.RunOnce(ctx)
			if err != nil {
				t.Fatalf("RunOnce: %v", err)
			}
			if !ran {
				return service.sent()[before:]
			}
		}
	}
	phone, computer := issueAccessToken(t, app, alice.User.ID, ""), issueAccessToken(t, app, alice.User.ID, "")
	var inst clientapi.Instance
	send(phone, http.MethodGet, "/api/v1/instance", "", &inst)
	if !slices.Contains(inst.Features, "web_push_notifications_read") {
		t.Errorf("features = %v, want web_push_notifications_read", inst.Features)
	}
	ua, err := ecdh.P256().GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	auth := []byte("0123456789abcdef")
	for name, token := range map[string]string{"phone": phone, "computer": computer} {
		var sub clientapi.PushSubscription
		send(token, http.MethodPut, "/api/v1/push/subscription", `{"endpoint":"https://push.example.net/`+name+`","keys":{"p256dh":"`+
			base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes())+`","auth":"`+base64.RawURLEncoding.EncodeToString(auth)+
			`"},"alerts":[],"notifications_read":true}`, &sub)
		if !sub.NotificationsRead {
			t.Errorf("subscription = %+v, want notifications_read", sub)
		}
	}
	for range 2 {
		if _, err := app.Content.Create(ctx, appcontent.CreateInput{
			AuthorAccountID: bob.AccountID, TextInput: appcontent.TextInput{Text: "@alice hello"}, Visibility: domcontent.VisibilityPublic,
		}); err != nil {
			t.Fatal(err)
		}
	}
	drain()
	ns, err := app.Notifications.List(ctx, alice.AccountID, appnotification.Query{})
	if err != nil || len(ns) != 2 {
		t.Fatalf("List = %d, %v; want 2", len(ns), err)
	}
	var marker clientapi.NotificationMarker
	send(computer, http.MethodPut, "/api/v1/notifications/marker", `{"last_read_id":"`+ns[1].ID+`"}`, &marker)
	if got := drain(); len(got) != 0 {
		t.Errorf("%d messages before the window ends, want none", len(got))
	}
	clock.Advance(10 * time.Second)
	reqs := drain()
	if len(reqs) != 1 || reqs[0].URL != "https://push.example.net/phone" || reqs[0].Header.Get("Urgency") != "low" {
		t.Fatalf("messages = %+v, want one of low urgency to the phone", reqs)
	}
	if got, want := string(openPush(t, reqs[0].Body, ua, auth)), `{"type":"notifications_read","last_read_id":"`+ns[1].ID+`","unread_count":1}`; got != want {
		t.Errorf("message = %s, want %s", got, want)
	}
}
