// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"errors"
	"slices"
	"testing"
)

// TestOTLPAuth checks otlp_auth (ADR-0055 §21): none by default, google with or without an
// OTLP exporter, and nothing else.
func TestOTLPAuth(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{"none by default", minimal(), OTLPAuthNone},
		{"none", with(minimal(), "MY_OTLP_AUTH", "none"), OTLPAuthNone},
		{"google without an OTLP exporter", with(minimal(), "MY_OTLP_AUTH", "google"), OTLPAuthGoogle},
		{"google with OTLP traces", with(minimal(), "MY_OTLP_AUTH", "google", "MY_TRACES_EXPORTER", "otlp"), OTLPAuthGoogle},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, _, err := Load(source(tc.env, nil))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.OTLPAuth != tc.want {
				t.Errorf("OTLPAuth = %q, want %q", cfg.OTLPAuth, tc.want)
			}
		})
	}
	for _, v := range []string{"sigv4", "Google", "bearer"} {
		t.Run("refuses "+v, func(t *testing.T) {
			t.Parallel()
			_, _, err := Load(source(with(minimal(), "MY_OTLP_AUTH", v), nil))
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("Load = %v, want a ValidationError", err)
			}
			if !slices.ContainsFunc(verr.Issues, func(i Issue) bool { return i.Key == "otlp_auth" }) {
				t.Errorf("issues = %v, want one of otlp_auth", verr.Issues)
			}
		})
	}
}
