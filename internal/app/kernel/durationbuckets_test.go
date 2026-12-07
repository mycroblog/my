// SPDX-License-Identifier: AGPL-3.0-only

package kernel_test

import (
	"slices"
	"testing"

	"github.com/mycroblog/my/internal/app/kernel"
)

// TestDurationBucketsUnchanged checks that the bounds of the semantic conventions, which the HTTP
// histograms and the bounds up to 10 s of the long ones use, are those the dashboard reads.
func TestDurationBucketsUnchanged(t *testing.T) {
	want := []float64{0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10}
	if !slices.Equal(kernel.DurationBuckets, want) {
		t.Errorf("DurationBuckets = %v, want %v", kernel.DurationBuckets, want)
	}
}

// TestLongDurationBuckets checks that the long bounds keep every bound up to 10 s and go on, in
// increasing order, to the 5-minute lease of a job (#3867).
func TestLongDurationBuckets(t *testing.T) {
	b := kernel.LongDurationBuckets
	if len(b) <= len(kernel.DurationBuckets) || !slices.Equal(b[:len(kernel.DurationBuckets)], kernel.DurationBuckets) {
		t.Fatalf("LongDurationBuckets = %v, want DurationBuckets %v then longer bounds", b, kernel.DurationBuckets)
	}
	for _, v := range b[len(kernel.DurationBuckets):] {
		if v <= 10 {
			t.Errorf("long bound %v is not above 10 s", v)
		}
	}
	if !slices.IsSorted(b) || len(slices.Compact(slices.Clone(b))) != len(b) {
		t.Errorf("LongDurationBuckets = %v, want strictly increasing", b)
	}
	if last := b[len(b)-1]; last < 300 {
		t.Errorf("the last bound is %v s, want at least the 5-minute lease", last)
	}
}
