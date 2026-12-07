// SPDX-License-Identifier: AGPL-3.0-only

package plugin_test

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/media/native"
	mediaplugin "github.com/mycroblog/my/internal/adapter/media/plugin"
	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	"github.com/mycroblog/my/internal/adapter/plugin/kind"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/pkg/testkit"
)

// declaresHEVC is the declaration of a plugin of videos that converts HEVC to H.264.
var declaresHEVC = fakeplugin.Options{MediaVideoCodecs: []string{media.CodecHEVC}}

// containers are the two containers of an HEVC video that a phone records: MP4 and QuickTime.
var containers = []struct {
	name      string
	quickTime bool
}{{"mp4", false}, {"mov", true}}

// hevcFile returns a video of 640 × 360 in HEVC, of 30 frames over a second, with a sound track.
func hevcFile(quickTime bool) []byte {
	return testkit.MP4File(testkit.MP4Options{VideoCodec: "hvc1", AudioCodec: "mp4a", Width: 640, Height: 360, Frames: 30, Seconds: 1, QuickTime: quickTime})
}

// remuxing is the processor behind a plugin, counting the files it remuxes; remux, when set, replaces its output.
type remuxing struct {
	*native.Processor

	remuxes atomic.Int64
	remux   func(out *media.AVOutput)
}

func newRemuxing() *remuxing { return &remuxing{Processor: native.New(native.Options{})} }

func (r *remuxing) Remux(ctx context.Context, data []byte, limits media.AVLimits) (media.AVOutput, error) {
	r.remuxes.Add(1)
	out, err := r.Processor.Remux(ctx, data, limits)
	if r.remux != nil {
		r.remux(&out)
		return out, nil
	}
	return out, err
}

// remuxers are Remux and RemuxTo of p, each returning the output and the file it gives.
func remuxers(p *mediaplugin.Processor) map[string]func(ctx context.Context, data []byte, limits media.AVLimits) (media.AVOutput, []byte, error) {
	return map[string]func(ctx context.Context, data []byte, limits media.AVLimits) (media.AVOutput, []byte, error){
		"Remux": func(ctx context.Context, data []byte, limits media.AVLimits) (media.AVOutput, []byte, error) {
			out, err := p.Remux(ctx, data, limits)
			return out, out.Data, err
		},
		"RemuxTo": func(ctx context.Context, data []byte, limits media.AVLimits) (media.AVOutput, []byte, error) {
			var w bytes.Buffer
			out, err := p.RemuxTo(ctx, data, limits, &w)
			return out, w.Bytes(), err
		},
	}
}

// assertH264 checks that file, the output of an HEVC video of hevcFile, is H.264 in MP4 as the built-in processor reads
// it, and that probe tells the same.
func assertH264(t *testing.T, what string, probe media.AVProbe, file []byte) {
	t.Helper()
	read, err := native.New(native.Options{}).InspectAV(t.Context(), file, media.AVLimits{})
	if err != nil {
		t.Errorf("%s: the built-in processor reads the output as %v", what, err)
		return
	}
	for name, got := range map[string]media.AVProbe{"the output": read, "the probe": probe} {
		if got.Format != media.FormatMP4 || got.Kind != media.AVVideo || got.ContentType != "video/mp4" || got.VideoCodec != "h264" ||
			got.AudioCodec != "aac" || got.Width != 640 || got.Height != 360 {
			t.Errorf("%s: %s = %+v, want H.264 in MP4 of 640×360", what, name, got)
		}
	}
}

// With a plugin of videos that declares HEVC, InspectAV accepts an MP4 or QuickTime file with an HEVC track within the
// limits from its headers, without calling the plugin, and Remux and RemuxTo hand it to the plugin and give H.264 in
// the same container.
func TestDeclaredHEVCIsAcceptedAndConverted(t *testing.T) {
	t.Parallel()
	behind := newRemuxing()
	p, rec := serving(t, behind, declaresHEVC)
	describe(t, p)
	for _, c := range containers {
		data := hevcFile(c.quickTime)
		calls := rec.Calls()
		probe, err := p.InspectAV(t.Context(), data, media.AVLimits{})
		if err != nil || probe.Kind != media.AVVideo || probe.VideoCodec != media.CodecHEVC || probe.Width != 640 || probe.Height != 360 ||
			probe.Duration < 950*time.Millisecond || probe.Duration > 1050*time.Millisecond {
			t.Errorf("InspectAV(%s) = %+v, %v, want an HEVC video of 640×360 and 1 s", c.name, probe, err)
		}
		if n := rec.Calls(); n != calls {
			t.Errorf("InspectAV(%s) made %d calls of the plugin", c.name, n-calls)
		}
		for name, run := range remuxers(p) {
			before := behind.remuxes.Load()
			out, file, err := run(t.Context(), data, media.AVLimits{})
			if err != nil {
				t.Errorf("%s(%s) = %v", name, c.name, err)
				continue
			}
			if behind.remuxes.Load() != before+1 {
				t.Errorf("%s(%s) reached the plugin %d times, want 1", name, c.name, behind.remuxes.Load()-before)
			}
			assertH264(t, name+"("+c.name+")", out.AVProbe, file)
		}
	}
}

// The limits of a video hold before the plugin and its declaration: an HEVC file beyond them is refused for them, by
// InspectAV and by Remux, and never sent.
func TestDeclaredHEVCIsCheckedBeforeThePlugin(t *testing.T) {
	t.Parallel()
	behind := newRemuxing()
	p, _ := serving(t, behind, declaresHEVC)
	describe(t, p)
	for _, c := range containers {
		for _, tc := range []struct {
			name   string
			opts   testkit.MP4Options
			limits media.AVLimits
			want   error
		}{
			{"pixels", testkit.MP4Options{Width: 7680, Height: 4320, Frames: 30, Seconds: 1}, media.AVLimits{}, media.ErrDimensions},
			{"frame rate", testkit.MP4Options{Width: 640, Height: 360, Frames: 240, Seconds: 1}, media.AVLimits{}, media.ErrDimensions},
			{"duration", testkit.MP4Options{Width: 640, Height: 360, Frames: 30, Seconds: 2}, media.AVLimits{MaxVideoDuration: time.Second}, media.ErrTooLong},
		} {
			o := tc.opts
			o.VideoCodec, o.QuickTime = "hvc1", c.quickTime
			data := testkit.MP4File(o)
			if _, err := p.InspectAV(t.Context(), data, tc.limits); !errors.Is(err, tc.want) {
				t.Errorf("InspectAV(%s over the %s) = %v, want %v", c.name, tc.name, err, tc.want)
			}
			for name, run := range remuxers(p) {
				if _, _, err := run(t.Context(), data, tc.limits); !errors.Is(err, tc.want) || !media.Rejected(err) {
					t.Errorf("%s(%s over the %s) = %v, want %v", name, c.name, tc.name, err, tc.want)
				}
			}
		}
	}
	if n := behind.remuxes.Load(); n != 0 {
		t.Errorf("%d files over the limits reached the plugin", n)
	}
}

// assertHEVCRefused checks that p refuses the HEVC files of both containers with ErrUnsupportedCodec, in InspectAV, Remux,
// and RemuxTo, and that none reaches behind.
func assertHEVCRefused(t *testing.T, p *mediaplugin.Processor, behind *remuxing) {
	t.Helper()
	before := behind.remuxes.Load()
	promptly(t, "InspectAV", func() {
		for _, c := range containers {
			if _, err := p.InspectAV(t.Context(), hevcFile(c.quickTime), media.AVLimits{}); !errors.Is(err, media.ErrUnsupportedCodec) || !media.Rejected(err) {
				t.Errorf("InspectAV(%s) = %v, want ErrUnsupportedCodec", c.name, err)
			}
		}
	})
	for _, c := range containers {
		for name, run := range remuxers(p) {
			if _, _, err := run(t.Context(), hevcFile(c.quickTime), media.AVLimits{}); !errors.Is(err, media.ErrUnsupportedCodec) || !media.Rejected(err) {
				t.Errorf("%s(%s) = %v, want ErrUnsupportedCodec", name, c.name, err)
			}
		}
	}
	if n := behind.remuxes.Load() - before; n != 0 {
		t.Errorf("%d refused files reached the plugin", n)
	}
}

// Without a declaration of HEVC, HEVC is refused as the built-in processor refuses it: by a plugin of videos without
// Describe, one that answers nothing, one that declares other codecs or image formats only, and without a plugin of
// videos at all.
func TestWithoutADeclarationHEVCIsRefused(t *testing.T) {
	t.Parallel()

	t.Run("unimplemented", func(t *testing.T) {
		t.Parallel()
		behind := newRemuxing()
		p, _ := serving(t, behind, fakeplugin.Options{})
		if err := p.Describe(t.Context()); err != nil {
			t.Errorf("Describe of a plugin without it = %v, want nil", err)
		}
		assertHEVCRefused(t, p, behind)
	})

	t.Run("before any declaration, of a plugin without Describe", func(t *testing.T) {
		t.Parallel()
		behind := newRemuxing()
		p, _ := serving(t, behind, fakeplugin.Options{})
		assertHEVCRefused(t, p, behind)
	})

	t.Run("an empty answer", func(t *testing.T) {
		t.Parallel()
		behind := newRemuxing()
		o := declaresHEVC
		o.Broken = true
		p, _ := serving(t, behind, o)
		_ = p.Describe(t.Context())
		promptly(t, "InspectAV", func() {
			for _, c := range containers {
				if _, err := p.InspectAV(t.Context(), hevcFile(c.quickTime), media.AVLimits{}); !errors.Is(err, media.ErrUnsupportedCodec) {
					t.Errorf("InspectAV(%s) = %v, want ErrUnsupportedCodec", c.name, err)
				}
			}
		})
		for _, c := range containers {
			if _, err := p.Remux(t.Context(), hevcFile(c.quickTime), media.AVLimits{}); err == nil {
				t.Errorf("Remux(%s) of a plugin that answers nothing succeeded", c.name)
			}
		}
	})

	t.Run("other codecs", func(t *testing.T) {
		t.Parallel()
		behind := newRemuxing()
		p, _ := serving(t, behind, fakeplugin.Options{MediaVideoCodecs: []string{"av1", "vvc"}})
		describe(t, p)
		assertHEVCRefused(t, p, behind)
	})

	t.Run("image formats only", func(t *testing.T) {
		t.Parallel()
		behind := newRemuxing()
		p, _ := serving(t, behind, fakeplugin.Options{MediaInputFormats: allExtended})
		describe(t, p)
		assertHEVCRefused(t, p, behind)
		if _, err := p.Inspect(t.Context(), avifImage, media.Limits{}); err != nil {
			t.Errorf("Inspect(declared avif) = %v", err)
		}
	})

	t.Run("no plugin of videos", func(t *testing.T) {
		t.Parallel()
		h, rec := fakeplugin.Connect(fakeplugin.Options{Media: newRemuxing(), MediaInputFormats: allExtended, MediaVideoCodecs: []string{media.CodecHEVC}})
		p := newProcessorWith(t, kind.Destination{Address: fakeplugin.ServeUnix(t, h)}, mediaplugin.Options{})
		describe(t, p)
		calls := rec.Calls()
		for _, c := range containers {
			if _, err := p.InspectAV(t.Context(), hevcFile(c.quickTime), media.AVLimits{}); !errors.Is(err, media.ErrUnsupportedCodec) {
				t.Errorf("InspectAV(%s) = %v, want ErrUnsupportedCodec", c.name, err)
			}
			for name, run := range remuxers(p) {
				if _, _, err := run(t.Context(), hevcFile(c.quickTime), media.AVLimits{}); !errors.Is(err, media.ErrUnsupportedCodec) || !media.Rejected(err) {
					t.Errorf("%s(%s) = %v, want ErrUnsupportedCodec", name, c.name, err)
				}
			}
		}
		if n := rec.Calls() - calls; n != 0 {
			t.Errorf("%d calls reached the plugin of images", n)
		}
	})
}

// A failed Describe forgets the declaration of HEVC, so that HEVC is refused at the upload until a call succeeds again.
func TestAFailedDescribeForgetsHEVC(t *testing.T) {
	t.Parallel()
	behind := newRemuxing()
	h, _ := fakeplugin.Connect(fakeplugin.Options{Media: behind, MediaVideoCodecs: []string{media.CodecHEVC}})
	s := &switchable{h: h}
	p := newProcessor(t, kind.Destination{Address: fakeplugin.ServeUnix(t, s)}, native.New(native.Options{}))
	describe(t, p)
	if _, err := p.InspectAV(t.Context(), hevcFile(false), media.AVLimits{}); err != nil {
		t.Fatalf("InspectAV(declared hevc) = %v", err)
	}
	s.down.Store(true)
	if err := p.Describe(t.Context()); err == nil || media.Rejected(err) {
		t.Errorf("Describe of a plugin that is down = %v, want a temporary failure", err)
	}
	promptly(t, "InspectAV", func() {
		for _, c := range containers {
			if _, err := p.InspectAV(t.Context(), hevcFile(c.quickTime), media.AVLimits{}); !errors.Is(err, media.ErrUnsupportedCodec) {
				t.Errorf("InspectAV(%s) after a failed Describe = %v, want ErrUnsupportedCodec", c.name, err)
			}
		}
	})
	if _, err := p.Remux(t.Context(), hevcFile(false), media.AVLimits{}); err == nil {
		t.Error("Remux(hevc) of a plugin that is down succeeded")
	}
	s.down.Store(false)
	describe(t, p)
	if _, err := p.InspectAV(t.Context(), hevcFile(true), media.AVLimits{}); err != nil {
		t.Errorf("InspectAV(declared hevc) after the plugin is back = %v", err)
	}
}

// Remux and RemuxTo, which a job runs, describe the plugin first when they meet HEVC before any declaration, and the
// declaration they get holds for InspectAV after them.
func TestRemuxDescribesFirst(t *testing.T) {
	t.Parallel()
	for name := range remuxers(nil) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			behind := newRemuxing()
			p, _ := serving(t, behind, declaresHEVC)
			out, file, err := remuxers(p)[name](t.Context(), hevcFile(true), media.AVLimits{})
			if err != nil {
				t.Fatalf("%s(hevc) before a declaration = %v", name, err)
			}
			assertH264(t, name, out.AVProbe, file)
			if n := behind.remuxes.Load(); n != 1 {
				t.Errorf("the plugin remuxed %d files, want 1", n)
			}
			if _, err := p.InspectAV(t.Context(), hevcFile(false), media.AVLimits{}); err != nil {
				t.Errorf("InspectAV(hevc) after %s described the plugin = %v", name, err)
			}
		})
	}
}

// Run describes the plugin of videos when it is the only plugin with a declaration to ask.
func TestRunDescribesThePluginOfVideos(t *testing.T) {
	t.Parallel()
	h, _ := fakeplugin.Connect(fakeplugin.Options{Media: newRemuxing(), MediaVideoCodecs: []string{media.CodecHEVC}})
	p, err := mediaplugin.New(mediaplugin.Options{
		Builtin: native.New(native.Options{}), Video: newConn(t, kind.MediaVideo, kind.Destination{Address: fakeplugin.ServeUnix(t, h)}),
		DescribeInterval: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Run(ctx)
	}()
	accepted := testkit.Eventually(t, within, func() bool {
		_, err := p.InspectAV(t.Context(), hevcFile(false), media.AVLimits{})
		return err == nil
	})
	cancel()
	promptly(t, "Run after its context ended", func() { <-done })
	if !accepted {
		t.Fatal("Run did not describe the plugin of videos")
	}
}

// The output of a declared codec is untrusted: one still in HEVC, or in another container than the input's, is
// media.ErrCorrupt, and so fails the media.
func TestTheOutputOfHEVCMustBeH264InItsContainer(t *testing.T) {
	t.Parallel()
	webm := testkit.WebMFile(testkit.WebMOptions{VideoCodec: "V_VP9", AudioCodec: "A_OPUS", Width: 640, Height: 360, Frames: 30, Seconds: 1})
	for _, c := range containers {
		for _, tc := range []struct {
			name  string
			o     fakeplugin.Options
			remux func(out *media.AVOutput)
		}{
			{"still in HEVC", fakeplugin.Options{MediaVideoCodecs: []string{media.CodecHEVC}, MediaKeepCodec: true}, nil},
			{"in WebM", declaresHEVC, func(out *media.AVOutput) {
				*out = media.AVOutput{
					AVProbe: media.AVProbe{Format: media.FormatWebM, Kind: media.AVVideo, ContentType: "video/webm", Extension: "webm", Width: 640, Height: 360, Duration: time.Second, VideoCodec: "vp9", AudioCodec: "opus"},
					Data:    webm,
				}
			}},
		} {
			t.Run(c.name+" "+tc.name, func(t *testing.T) {
				t.Parallel()
				behind := newRemuxing()
				behind.remux = tc.remux
				p, _ := serving(t, behind, tc.o)
				describe(t, p)
				for name, run := range remuxers(p) {
					_, file, err := run(t.Context(), hevcFile(c.quickTime), media.AVLimits{})
					if !errors.Is(err, media.ErrCorrupt) || !media.Rejected(err) {
						t.Errorf("%s = %v, want ErrCorrupt", name, err)
					}
					if name == "RemuxTo" && len(file) != 0 {
						t.Errorf("RemuxTo wrote %d bytes of a refused output", len(file))
					}
				}
				if tc.remux != nil && behind.remuxes.Load() == 0 {
					t.Error("the file never reached the plugin")
				}
			})
		}
	}
}
