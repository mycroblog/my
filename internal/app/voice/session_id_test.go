// SPDX-License-Identifier: AGPL-3.0-only

package voice

import (
	"testing"
	"time"
)

// A later session's ID compares greater, so that of two sessions of P2P the one that joined later
// sends the first offer (ADR-0101 §4), once its stream is open (#4097); sessions made at the same
// time still get IDs of their own.
func TestSessionIDsOfLaterSessionsCompareGreater(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	for _, later := range []time.Duration{time.Microsecond, time.Second, 24 * time.Hour, 50 * 365 * 24 * time.Hour} {
		for range 100 {
			if a, b := newSessionID(at), newSessionID(at.Add(later)); a >= b {
				t.Fatalf("the ID of a session %s later = %q, not greater than %q", later, b, a)
			}
		}
	}
	seen := map[string]bool{}
	for range 1000 {
		id := newSessionID(at)
		if seen[id] {
			t.Fatalf("two sessions made at the same time share the ID %q", id)
		}
		seen[id] = true
	}
}
