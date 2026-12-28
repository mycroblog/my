// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	appnotification "github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/notification"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

// echoPush answers a registration with the subscription it asks for.
type echoPush struct{ featurePush }

func (echoPush) Subscribe(_ context.Context, in appnotification.SubscribeInput) (notification.PushSubscription, error) {
	return notification.PushSubscription{
		ID: notificationID(1), Endpoint: in.Endpoint, Alerts: notification.NormalizeAlerts(in.Alerts), EveryType: in.EveryType, Except: in.Except,
	}, nil
}

// TestPushOfEveryTypeLeavesOutWhatTheClientDoesNotGet checks that a subscription to every type
// tells a third-party client of no moderator notification, and the server's own client of them.
func TestPushOfEveryTypeLeavesOutWhatTheClientDoesNotGet(t *testing.T) {
	e := newAuthEnv(t, func(o *clientapi.Options) { o.Push = echoPush{} })
	e.auth.tokens["third-push"] = thirdParty(bearer(identity.ScopePush, aliceAccountID))
	e.auth.tokens["own-push"] = bearer(identity.ScopePush, aliceAccountID)
	const body = `{"endpoint":"https://push.example.net/1","keys":{"p256dh":"x","auth":"y"},"alerts":[],"alerts_except":["follow"]}`
	for token, moderator := range map[string]bool{"third-push": false, "own-push": true} {
		res := e.send(t, http.MethodPut, "/push/subscription", token, body)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: PUT = %d, want 200", token, res.StatusCode)
		}
		var sub clientapi.PushSubscription
		if err := json.NewDecoder(res.Body).Decode(&sub); err != nil {
			t.Fatal(err)
		}
		for typ, want := range map[clientapi.NotificationType]bool{
			clientapi.NotificationTypeAdminReport: moderator, clientapi.NotificationTypeMention: true, clientapi.NotificationTypeFollow: false,
		} {
			if got := slices.Contains(sub.Alerts, typ); got != want {
				t.Errorf("%s: %s pushed = %v, want %v", token, typ, got, want)
			}
		}
	}
}
