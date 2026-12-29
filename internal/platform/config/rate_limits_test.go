// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"errors"
	"slices"
	"testing"
)

func TestLoadRateLimits(t *testing.T) {
	cfg, _, err := Load(source(with(minimal(), "MY_CONFIG", "my.toml", "MY_RATE_LIMIT_POSTS", "600"),
		map[string]string{"my.toml": "rate_limit_posts = 100\nrate_limit_reports = 7\n"}))
	if err != nil {
		t.Fatal(err)
	}
	want := defaultRateLimits
	want.Posts, want.Reports = 600, 7
	if cfg.RateLimits != want {
		t.Errorf("RateLimits = %+v, want %+v", cfg.RateLimits, want)
	}
}

func TestLoadRejectsRateLimits(t *testing.T) {
	for _, v := range []string{"0", "-1", "many", "2147483648"} {
		_, _, err := Load(source(with(minimal(), "MY_RATE_LIMIT_POSTS", v), nil))
		want := []string{"rate_limit_posts (MY_RATE_LIMIT_POSTS): must be a whole number from 1 to 2147483647"}
		var invalid *ValidationError
		if !errors.As(err, &invalid) {
			t.Fatalf("rate_limit_posts = %s: %v, want a validation error", v, err)
		}
		var got []string
		for _, i := range invalid.Issues {
			got = append(got, i.String())
		}
		if !slices.Equal(got, want) {
			t.Errorf("rate_limit_posts = %s: %q, want %q", v, got, want)
		}
	}
}
