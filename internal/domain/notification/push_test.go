// SPDX-License-Identifier: AGPL-3.0-only

package notification_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/domain/notification"
)

const (
	p256dh = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	auth   = "BTBZMqHH6r4Tts7J_aSIgg"

	subscriptionID = "01890a5d-ac96-7000-8000-000000000001"
	accountID      = "01890a5d-ac96-7000-8000-000000000002"
	familyID       = "01890a5d-ac96-7000-8000-000000000003"
)

func TestNormalizeAlerts(t *testing.T) {
	got := notification.NormalizeAlerts([]notification.Type{notification.TypeMention, "poke", notification.TypeFollow, notification.TypeMention})
	if want := []notification.Type{notification.TypeFollow, notification.TypeMention}; !slices.Equal(got, want) {
		t.Errorf("NormalizeAlerts = %v, want %v", got, want)
	}
	if got := notification.NormalizeAlerts(nil); len(got) != 0 {
		t.Errorf("NormalizeAlerts(nil) = %v", got)
	}
}

func TestNormalizeExceptions(t *testing.T) {
	got, err := notification.NormalizeExceptions([]notification.Type{"poke", notification.TypeMention, notification.TypeFollow, "poke"})
	if want := []notification.Type{notification.TypeFollow, notification.TypeMention, "poke"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("NormalizeExceptions = %v, %v; want %v", got, err, want)
	}
	for name, types := range map[string][]notification.Type{
		"empty name": {""}, "not a name": {"Poke!"}, "long name": {notification.Type(strings.Repeat("a", 65))},
		"too many": slices.Repeat([]notification.Type{"poke"}, notification.MaxPushExceptions+1),
	} {
		if _, err := notification.NormalizeExceptions(types); !errors.Is(err, notification.ErrInvalidPushExceptions) {
			t.Errorf("%s: NormalizeExceptions = %v, want ErrInvalidPushExceptions", name, err)
		}
	}
}

func TestPushSubscriptionValidate(t *testing.T) {
	valid := notification.PushSubscription{
		ID: subscriptionID, AccountID: accountID, TokenFamilyID: familyID, Endpoint: "https://push.example.net/send/1",
		KeyP256DH: p256dh, KeyAuth: auth, Alerts: []notification.Type{notification.TypeMention},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("Validate = %v", err)
	}
	cases := []struct {
		name   string
		change func(*notification.PushSubscription)
		want   error
	}{
		{"http", func(s *notification.PushSubscription) { s.Endpoint = "http://push.example.net/1" }, notification.ErrInvalidPushEndpoint},
		{"no host", func(s *notification.PushSubscription) { s.Endpoint = "https:///1" }, notification.ErrInvalidPushEndpoint},
		{"user info", func(s *notification.PushSubscription) { s.Endpoint = "https://u:p@push.example.net/1" }, notification.ErrInvalidPushEndpoint},
		{"fragment", func(s *notification.PushSubscription) { s.Endpoint = "https://push.example.net/1#x" }, notification.ErrInvalidPushEndpoint},
		{"long", func(s *notification.PushSubscription) {
			s.Endpoint = "https://push.example.net/" + strings.Repeat("a", notification.MaxPushEndpointBytes)
		}, notification.ErrInvalidPushEndpoint},
		{"compressed key", func(s *notification.PushSubscription) { s.KeyP256DH = "AyVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcx" }, notification.ErrInvalidPushKey},
		{"not on the curve", func(s *notification.PushSubscription) { s.KeyP256DH = "BA" + strings.Repeat("A", 85) }, notification.ErrInvalidPushKey},
		{"short auth", func(s *notification.PushSubscription) { s.KeyAuth = "BTBZ" }, notification.ErrInvalidPushKey},
		{"unsorted alerts", func(s *notification.PushSubscription) {
			s.Alerts = []notification.Type{notification.TypeMention, notification.TypeFollow}
		}, notification.ErrInvalidType},
		{"alerts beside every type", func(s *notification.PushSubscription) { s.EveryType = true }, notification.ErrInvalidType},
		{"exceptions without every type", func(s *notification.PushSubscription) {
			s.Except = []notification.Type{notification.TypeFollow}
		}, notification.ErrInvalidPushExceptions},
	}
	for _, tc := range cases {
		s := valid
		tc.change(&s)
		if err := s.Validate(); !errors.Is(err, tc.want) {
			t.Errorf("%s: Validate = %v, want %v", tc.name, err, tc.want)
		}
	}
	if p, a := notification.NormalizePushKeys(p256dh+"=", auth+"=="); p != p256dh || a != auth {
		t.Errorf("NormalizePushKeys = %q, %q", p, a)
	}
	if !valid.Alerted(notification.TypeMention) || valid.Alerted(notification.TypeBoost) {
		t.Error("Alerted")
	}
	every := valid
	every.Alerts, every.EveryType, every.Except = nil, true, []notification.Type{notification.TypeMention, "poke"}
	if err := every.Validate(); err != nil {
		t.Errorf("Validate of every type = %v", err)
	}
	if every.Alerted(notification.TypeMention) || every.Alerted("poke") || !every.Alerted(notification.TypeBoost) || !every.Alerted("added_later") {
		t.Error("Alerted of every type")
	}
}
