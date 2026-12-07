// SPDX-License-Identifier: AGPL-3.0-only

package postgres

import (
	"os"
	"os/exec"
	"testing"
	"time"
	_ "time/tzdata" // the zone of TZ below, on a host without a zone database

	"github.com/mycroblog/my/internal/app/uow"
)

// localZone is the process's local time zone in the run of TestTimestampsComeBackInUTC that
// checks the timestamps. It is set through TZ, which the process reads once, since writing
// time.Local races with the goroutines of the test server.
const localZone = "Asia/Tokyo"

// TestTimestampsComeBackInUTC checks that a timestamptz comes back in UTC whatever the process's
// local time zone is, as the SQLite adapter returns it (#2508): pgx would return it in time.Local.
// It runs the test binary again with TZ set to localZone.
func TestTimestampsComeBackInUTC(t *testing.T) {
	if os.Getenv("TZ") != localZone {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestTimestampsComeBackInUTC$", "-test.count=1") //nolint:gosec // G204: the test binary itself
		cmd.Env = append(os.Environ(), "TZ="+localZone)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("the run in %s failed: %v\n%s", localZone, err, out)
		}
		return
	}
	if _, offset := time.Now().Zone(); offset == 0 {
		t.Fatalf("the local time zone is UTC, not %s", localZone)
	}

	db := newTestDB(t, uow.Options{})
	want := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	var got time.Time
	if err := db.pool.QueryRow(t.Context(), "SELECT $1::timestamptz", want).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got.Location() != time.UTC || !got.Equal(want) {
		t.Errorf("timestamptz came back as %v (%v), want %v in UTC", got, got.Location(), want)
	}
}
