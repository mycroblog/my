// SPDX-License-Identifier: AGPL-3.0-only

package queue_test

import (
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
)

// TestJobDurationBuckets checks that my.job.duration keeps the bounds up to 10 s and tells apart
// runs of 30 s, 1 min, 2 min and the 5-minute lease (#3867).
func TestJobDurationBuckets(t *testing.T) {
	b := queue.JobDuration.Buckets
	n := len(kernel.DurationBuckets)
	if len(b) < n || !slices.Equal(b[:n], kernel.DurationBuckets) {
		t.Fatalf("JobDuration.Buckets = %v, want the bounds %v first", b, kernel.DurationBuckets)
	}
	seen := map[int]time.Duration{}
	for _, d := range []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, queue.DefaultLease} {
		// A value v falls in the bucket of the first bound >= v; len(b) is +Inf.
		i := sort.SearchFloat64s(b, d.Seconds())
		if i == len(b) {
			t.Errorf("a run of %v falls in +Inf (bounds %v)", d, b)
			continue
		}
		if prev, ok := seen[i]; ok {
			t.Errorf("runs of %v and %v fall in the same bucket (bounds %v)", prev, d, b)
		}
		seen[i] = d
	}
}
