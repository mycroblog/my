// SPDX-License-Identifier: AGPL-3.0-only

package native_test

import (
	"errors"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/media/native"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/pkg/testkit"
)

// The sample entries of an HEVC video track that the built-in processor reads from the headers.
var hevcEntries = []string{"hvc1", "hev1", "dvh1", "dvhe"}

// The built-in processor never decodes HEVC: an MP4 or QuickTime file with an HEVC track within the limits is refused by
// InspectAV and Remux with a *media.CodecError, an ErrUnsupportedCodec whose probe holds what the headers tell.
func TestTheBuiltInRefusesHEVCWithItsProbe(t *testing.T) {
	t.Parallel()
	p := native.New(native.Options{})
	for _, entry := range hevcEntries {
		for _, quickTime := range []bool{false, true} {
			data := testkit.MP4File(testkit.MP4Options{VideoCodec: entry, AudioCodec: "mp4a", Width: 1920, Height: 1080, Frames: 60, Seconds: 2, QuickTime: quickTime})
			name := entry
			if quickTime {
				name += " mov"
			}
			for call, run := range map[string]func() error{
				"InspectAV": func() error { _, err := p.InspectAV(t.Context(), data, media.AVLimits{}); return err },
				"Remux":     func() error { _, err := p.Remux(t.Context(), data, media.AVLimits{}); return err },
			} {
				err := run()
				var codec *media.CodecError
				if !errors.As(err, &codec) || !errors.Is(err, media.ErrUnsupportedCodec) || !media.Rejected(err) {
					t.Errorf("%s(%s) = %v, want a *media.CodecError", call, name, err)
					continue
				}
				got := codec.Probe
				if got.Kind != media.AVVideo || got.VideoCodec != media.CodecHEVC || got.Width != 1920 || got.Height != 1080 ||
					got.Duration < 1950*time.Millisecond || got.Duration > 2050*time.Millisecond {
					t.Errorf("%s(%s) probe = %+v, want a video of hevc, 1920×1080, 2 s", call, name, got)
				}
			}
		}
	}
}

// The limits of a video hold before its codec: an HEVC file beyond them is refused for them, not as an unsupported codec
// that a plugin could convert.
func TestTheBuiltInChecksTheLimitsOfHEVCFirst(t *testing.T) {
	t.Parallel()
	p := native.New(native.Options{})
	for _, quickTime := range []bool{false, true} {
		for _, tc := range []struct {
			name   string
			opts   testkit.MP4Options
			limits media.AVLimits
			want   error
		}{
			{"pixels", testkit.MP4Options{Width: 7680, Height: 4320, Frames: 30, Seconds: 1}, media.AVLimits{}, media.ErrDimensions},
			{"set pixels", testkit.MP4Options{Width: 640, Height: 360, Frames: 30, Seconds: 1}, media.AVLimits{MaxPixels: 640*360 - 1}, media.ErrDimensions},
			{"frame rate", testkit.MP4Options{Width: 640, Height: 360, Frames: 240, Seconds: 1}, media.AVLimits{}, media.ErrDimensions},
			{"set frame rate", testkit.MP4Options{Width: 640, Height: 360, Frames: 30, Seconds: 1}, media.AVLimits{MaxFrameRate: 24}, media.ErrDimensions},
			{"duration", testkit.MP4Options{Width: 640, Height: 360, Frames: 30, Seconds: 301}, media.AVLimits{}, media.ErrTooLong},
			{"set duration", testkit.MP4Options{Width: 640, Height: 360, Frames: 30, Seconds: 2}, media.AVLimits{MaxVideoDuration: time.Second}, media.ErrTooLong},
		} {
			o := tc.opts
			o.VideoCodec, o.QuickTime = "hvc1", quickTime
			data := testkit.MP4File(o)
			for call, run := range map[string]func() error{
				"InspectAV": func() error { _, err := p.InspectAV(t.Context(), data, tc.limits); return err },
				"Remux":     func() error { _, err := p.Remux(t.Context(), data, tc.limits); return err },
			} {
				err := run()
				var codec *media.CodecError
				if !errors.Is(err, tc.want) || errors.As(err, &codec) || errors.Is(err, media.ErrUnsupportedCodec) {
					t.Errorf("%s of an HEVC over the %s (quicktime %t) = %v, want %v", call, tc.name, quickTime, err, tc.want)
				}
			}
		}
	}
}
