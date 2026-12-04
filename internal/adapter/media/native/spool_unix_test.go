// SPDX-License-Identifier: AGPL-3.0-only

//go:build unix

package native_test

import (
	"bytes"
	"io"
	"runtime"
	"testing"

	"github.com/mycroblog/my/internal/adapter/media/native"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestRemuxToFromSpools checks the way the processing job remuxes a video: from a spooled file
// into another spool, a file of 48 MiB allocates far less than its size, and the result is the
// file that Remux returns.
func TestRemuxToFromSpools(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	const frames, frameBytes = 384, 128 << 10
	data := testkit.MP4File(testkit.MP4Options{VideoCodec: "avc1", AudioCodec: "mp4a", Width: 1280, Height: 720, Frames: frames, Seconds: 16, FrameBytes: frameBytes})
	p := native.New(native.Options{})

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	in, err := media.NewSpool(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	var out media.AVOutput
	file, err := media.WriteSpool(func(w io.Writer) error {
		var err error
		out, err = media.RemuxTo(t.Context(), p, in.Bytes(), media.AVLimits{}, w)
		return err
	})
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > uint64(len(data))/8 {
		t.Errorf("remuxing a file of %d MiB from and to spools allocated %d MiB", len(data)>>20, allocated>>20)
	}
	want, err := p.Remux(t.Context(), data, media.AVLimits{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(file.Bytes(), want.Data) || out.Data != nil || out.AVProbe != want.AVProbe {
		t.Errorf("RemuxTo wrote %d bytes (probe %+v), Remux returns %d (probe %+v)", file.Len(), out.AVProbe, len(want.Data), want.AVProbe)
	}
}
