// SPDX-License-Identifier: AGPL-3.0-only

//go:build unix

package media_test

import (
	"io"
	"runtime"
	"testing"

	"github.com/mycroblog/my/internal/app/media"
)

// TestSpoolHeap checks that a spooled file is not on the heap: reading every byte of a file of
// 64 MiB grows the heap by far less than its size.
func TestSpoolHeap(t *testing.T) {
	tempDir(t)
	const size = 64 << 20
	before := heapAlloc()
	s, err := media.NewSpool(io.LimitReader(zeros{}, size), size)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	var sum byte
	for _, b := range s.Bytes() {
		sum |= b
	}
	if s.Len() != size || sum != 0 {
		t.Fatalf("spooled %d bytes, want %d zeros", s.Len(), size)
	}
	if after := heapAlloc(); after > before && after-before > size/8 {
		t.Errorf("the heap grew by %d bytes for a file of %d", after-before, size)
	}
}

func heapAlloc() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
