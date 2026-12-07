// SPDX-License-Identifier: AGPL-3.0-only

package sysmetrics_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"sort"
	"testing"

	"github.com/mycroblog/my/internal/adapter/telemetry/sysmetrics"
	"github.com/mycroblog/my/internal/app/blob"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestAdapterOperationDurationBuckets checks that my.adapter.operation.duration keeps the bounds
// up to 10 s and tells apart a blob operation of 30 s from one of 2 min (#3867), as the decorator
// declares it.
func TestAdapterOperationDurationBuckets(t *testing.T) {
	m := testkit.NewMeter()
	s := sysmetrics.Blobs(newBlobs(), m, kernel.NopTracer{}, "blob.test")
	if _, err := s.Put(t.Context(), "a/b.txt", bytes.NewReader([]byte("x")), blob.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	i, ok := m.Instrument(sysmetrics.AdapterOperationDuration.Name)
	if !ok {
		t.Fatalf("Blobs did not declare %s", sysmetrics.AdapterOperationDuration.Name)
	}
	n := len(kernel.DurationBuckets)
	if len(i.Buckets) < n || !slices.Equal(i.Buckets[:n], kernel.DurationBuckets) {
		t.Fatalf("buckets = %v, want the bounds %v first", i.Buckets, kernel.DurationBuckets)
	}
	short, long := sort.SearchFloat64s(i.Buckets, 30), sort.SearchFloat64s(i.Buckets, 120)
	if short == long || long == len(i.Buckets) {
		t.Errorf("30 s falls in bucket %d and 2 min in bucket %d of %v, want two finite buckets", short, long, i.Buckets)
	}
	checkMeter(t, m)
}

// TestHTTPClientDurationBuckets checks that http.client.request.duration keeps the bounds of the
// semantic conventions.
func TestHTTPClientDurationBuckets(t *testing.T) {
	if !slices.Equal(sysmetrics.HTTPClientRequestDuration.Buckets, kernel.DurationBuckets) {
		t.Errorf("HTTPClientRequestDuration.Buckets = %v, want %v", sysmetrics.HTTPClientRequestDuration.Buckets, kernel.DurationBuckets)
	}
}

// TestAdapterOperationSizeInstrument checks the declaration of the size histogram (#3868): the
// labels of my.adapter.operation.duration and no label of the object, and bounds that tell a
// few KB from media_max_av_bytes (100 MB).
func TestAdapterOperationSizeInstrument(t *testing.T) {
	i := sysmetrics.AdapterOperationSize
	if i.Unit != "By" {
		t.Errorf("Unit = %q, want By", i.Unit)
	}
	if want := sysmetrics.AdapterOperationDuration.LabelKeys; !slices.Equal(i.LabelKeys, want) {
		t.Errorf("LabelKeys = %v, want those of the duration %v", i.LabelKeys, want)
	}
	if !slices.IsSorted(i.Buckets) || len(slices.Compact(slices.Clone(i.Buckets))) != len(i.Buckets) {
		t.Fatalf("Buckets = %v, want strictly increasing", i.Buckets)
	}
	seen := map[int]float64{}
	for _, size := range []float64{3 << 10, 100 << 10, 2 << 20, 100 << 20} {
		b := sort.SearchFloat64s(i.Buckets, size)
		if b == len(i.Buckets) {
			t.Errorf("%v bytes fall in +Inf (bounds %v)", size, i.Buckets)
			continue
		}
		if prev, ok := seen[b]; ok {
			t.Errorf("%v and %v bytes fall in the same bucket (bounds %v)", prev, size, i.Buckets)
		}
		seen[b] = size
	}
}

// brokenBlobs is a blob store whose Put and Get fail with an error other than ErrNotFound.
type brokenBlobs struct{ blob.Store }

func (brokenBlobs) Put(context.Context, string, io.Reader, blob.PutOptions) (blob.Info, error) {
	return blob.Info{}, errors.New("down")
}

func (brokenBlobs) Get(context.Context, string) (io.ReadCloser, blob.Info, error) {
	return nil, blob.Info{}, errors.New("down")
}

// TestBlobsRecordsSizes checks that a Put that succeeds and a Get that opens a blob record its
// bytes with the labels of the duration, and that nothing else does (#3868).
func TestBlobsRecordsSizes(t *testing.T) {
	name := sysmetrics.AdapterOperationSize.Name
	content := bytes.Repeat([]byte("x"), 5000)

	t.Run("put and get", func(t *testing.T) {
		m := testkit.NewMeter()
		s := sysmetrics.Blobs(newBlobs(), m, kernel.NopTracer{}, "blob.test")
		ctx := t.Context()
		if _, err := s.Put(ctx, "a/b.bin", bytes.NewReader(content), blob.PutOptions{}); err != nil {
			t.Fatal(err)
		}
		r, _, err := s.Get(ctx, "a/b.bin")
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Close()
		for _, op := range []string{"put", "get"} {
			got := m.Measurements(name, map[string]string{"my.operation": op})
			if len(got) != 1 {
				t.Errorf("%s: %d sizes, want 1: %v", op, len(got), got)
				continue
			}
			want := map[string]string{"my.adapter": "blob.test", "my.operation": op, "my.outcome": sysmetrics.OutcomeSuccess}
			if got[0].Value != float64(len(content)) {
				t.Errorf("%s: size %v, want %d", op, got[0].Value, len(content))
			}
			if len(got[0].Labels) != len(want) {
				t.Errorf("%s: labels %v, want %v", op, got[0].Labels, want)
			}
			for k, v := range want {
				if got[0].Labels[k] != v {
					t.Errorf("%s: label %s = %q, want %q", op, k, got[0].Labels[k], v)
				}
			}
		}
		if i, ok := m.Instrument(name); !ok || i.Unit != "By" || !slices.Equal(i.Buckets, sysmetrics.AdapterOperationSize.Buckets) {
			t.Errorf("declared %s = %+v, %v; want AdapterOperationSize", name, i, ok)
		}
		checkMeter(t, m)
	})

	t.Run("nothing for the other operations", func(t *testing.T) {
		m := testkit.NewMeter()
		mem := newBlobs()
		s := sysmetrics.Blobs(mem, m, kernel.NopTracer{}, "blob.test")
		ctx := t.Context()
		if _, err := mem.Put(ctx, "a/b.bin", bytes.NewReader(content), blob.PutOptions{}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.Get(ctx, "a/missing.bin"); !errors.Is(err, blob.ErrNotFound) {
			t.Fatalf("Get of a missing blob = %v", err)
		}
		if _, err := s.Head(ctx, "a/b.bin"); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, "a/b.bin"); err != nil {
			t.Fatal(err)
		}
		broken := sysmetrics.Blobs(brokenBlobs{newBlobs()}, m, kernel.NopTracer{}, "blob.test")
		if _, err := broken.Put(ctx, "a/c.bin", bytes.NewReader(content), blob.PutOptions{}); err == nil {
			t.Fatal("Put succeeded")
		}
		if _, _, err := broken.Get(ctx, "a/c.bin"); err == nil {
			t.Fatal("Get succeeded")
		}
		if got := m.Measurements(name, nil); len(got) != 0 {
			t.Errorf("sizes recorded: %v, want none", got)
		}
		if got := len(m.Measurements(sysmetrics.AdapterOperationDuration.Name, nil)); got != 5 {
			t.Errorf("%d durations, want 5", got)
		}
		checkMeter(t, m)
	})

	t.Run("not on the unit line", func(t *testing.T) {
		m := sysmetrics.NewUnitLineMeter()
		s := sysmetrics.Blobs(newBlobs(), m, kernel.NopTracer{}, "blob.test")
		ctx, end := m.Begin(t.Context())
		defer end()
		if _, err := s.Put(ctx, "a/b.bin", bytes.NewReader(content), blob.PutOptions{}); err != nil {
			t.Fatal(err)
		}
		wantAbsent(t, unitLine(ctx, t, m), name)
	})
}
