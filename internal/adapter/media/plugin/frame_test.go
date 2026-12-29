// SPDX-License-Identifier: AGPL-3.0-only

package plugin_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/media/native"
	mediaplugin "github.com/mycroblog/my/internal/adapter/media/plugin"
	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	mediav1 "github.com/mycroblog/my/internal/adapter/plugin/gen/my/plugin/media/v1"
	"github.com/mycroblog/my/internal/adapter/plugin/kind"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/pkg/testkit"
)

// frameBox is the small box of an attachment, and frameVideo a video of twice its width and height.
var (
	frameBox   = media.Box{MaxPixels: 640 * 360}
	frameVideo = testkit.MP4File(testkit.MP4Options{VideoCodec: "avc1", Width: 1280, Height: 720, Frames: 30, Seconds: 1})
)

// frameAnswer is a frame of 640 × 360 of frameVideo, as a plugin that keeps the rules answers it.
func frameAnswer() fakeplugin.FrameAnswer {
	return fakeplugin.FrameAnswer{Width: 1280, Height: 720, Parts: []fakeplugin.FramePart{
		{Format: media.FormatPNG, Width: 640, Height: 360, Data: testkit.FixturePNG(640, 360, false)},
	}}
}

// makesFrames checks what MakesFrames of p answers, and that it makes calls calls of the plugin.
func makesFrames(t *testing.T, when string, p *mediaplugin.Processor, rec *fakeplugin.Recorder, want bool, calls int) {
	t.Helper()
	before := rec.Calls()
	got, err := p.MakesFrames(t.Context())
	if n := rec.Calls() - before; err != nil || got != want || int(n) != calls {
		t.Errorf("%s: MakesFrames = %v, %v after %d calls, want %v after %d", when, got, err, n, want, calls)
	}
}

// The plugin of videos that declares frames makes the still of an MP4 and a WebM, scaled into the box, with the video's
// dimensions beside it.
func TestThePluginMakesFrames(t *testing.T) {
	t.Parallel()
	p, _ := serving(t, native.New(native.Options{}), fakeplugin.Options{MediaFrames: true})
	for name, video := range map[string][]byte{
		"mp4":  frameVideo,
		"webm": testkit.WebMFile(testkit.WebMOptions{VideoCodec: "V_VP9", Width: 1280, Height: 720, Frames: 30, Seconds: 1}),
	} {
		frame, err := p.MakeFrame(t.Context(), video, media.Limits{}, frameBox)
		if err != nil {
			t.Errorf("MakeFrame(%s) = %v", name, err)
			continue
		}
		if frame.Width != 1280 || frame.Height != 720 {
			t.Errorf("MakeFrame(%s) tells a video of %d×%d, want 1280×720", name, frame.Width, frame.Height)
		}
		probe, err := native.New(native.Options{}).Inspect(t.Context(), frame.Data, media.Limits{})
		if err != nil || probe.Width != 640 || probe.Height != 360 {
			t.Errorf("MakeFrame(%s) made %+v, %v; want an image of 640×360", name, probe, err)
		}
	}
}

// MakesFrames asks the plugin once and keeps its declaration until the next Describe; a failed Describe forgets it, and
// a plugin that is down fails MakesFrames instead of telling that it makes none.
func TestMakesFramesKeepsTheDeclaration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		o    fakeplugin.Options
		want bool
	}{
		{"declared", fakeplugin.Options{MediaFrames: true}, true},
		{"declared beside codecs", fakeplugin.Options{MediaFrames: true, MediaVideoCodecs: []string{media.CodecHEVC}}, true},
		{"codecs alone", declaresHEVC, false},
		{"without Describe", fakeplugin.Options{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			asked, rec := serving(t, native.New(native.Options{}), tc.o)
			makesFrames(t, "before a declaration", asked, rec, tc.want, 1)
			makesFrames(t, "again", asked, rec, tc.want, 0)
			described, rec := serving(t, native.New(native.Options{}), tc.o)
			describe(t, described)
			makesFrames(t, "after Describe", described, rec, tc.want, 0)
			if !tc.want {
				before := rec.Calls()
				if _, err := described.MakeFrame(t.Context(), frameVideo, media.Limits{}, frameBox); !errors.Is(err, media.ErrNoFrames) {
					t.Errorf("MakeFrame of a plugin that declares no frames = %v, want ErrNoFrames", err)
				}
				if n := rec.Calls() - before; n != 0 {
					t.Errorf("MakeFrame made %d calls of a plugin that declares no frames", n)
				}
			}
		})
	}

	t.Run("a failed Describe", func(t *testing.T) {
		t.Parallel()
		h, rec := fakeplugin.Connect(fakeplugin.Options{Media: native.New(native.Options{}), MediaFrames: true})
		s := &switchable{h: h}
		p := newProcessor(t, kind.Destination{Address: fakeplugin.ServeUnix(t, s)}, native.New(native.Options{}))
		describe(t, p)
		s.down.Store(true)
		makesFrames(t, "of a declaration while the plugin is down", p, rec, true, 0)
		if err := p.Describe(t.Context()); err == nil {
			t.Error("Describe of a plugin that is down succeeded")
		}
		if got, err := p.MakesFrames(t.Context()); err == nil || got {
			t.Errorf("MakesFrames of a plugin that is down = %v, %v; want an error", got, err)
		}
		s.down.Store(false)
		makesFrames(t, "once the plugin is back", p, rec, true, 1)
	})

	t.Run("no plugin of videos", func(t *testing.T) {
		t.Parallel()
		h, rec := fakeplugin.Connect(fakeplugin.Options{Media: native.New(native.Options{}), MediaFrames: true})
		p := newProcessorWith(t, kind.Destination{Address: fakeplugin.ServeUnix(t, h)}, mediaplugin.Options{})
		makesFrames(t, "with a plugin of images alone", p, rec, false, 0)
		if _, err := p.MakeFrame(t.Context(), frameVideo, media.Limits{}, frameBox); !errors.Is(err, media.ErrNoFrames) {
			t.Errorf("MakeFrame without a plugin of videos = %v, want ErrNoFrames", err)
		}
		if n := rec.Calls(); n != 0 {
			t.Errorf("%d calls reached the plugin of images", n)
		}
	})
}

// The frame is untrusted: what breaks a rule of the protocol is ErrCorrupt or ErrTooLarge, which ends the job.
func TestTheServerChecksTheFrame(t *testing.T) {
	t.Parallel()
	part := func(edit func(p *fakeplugin.FramePart)) func(a *fakeplugin.FrameAnswer) {
		return func(a *fakeplugin.FrameAnswer) { edit(&a.Parts[0]) }
	}
	for _, tc := range []struct {
		name string
		edit func(a *fakeplugin.FrameAnswer)
		want error
	}{
		{"as it should be", func(*fakeplugin.FrameAnswer) {}, nil},
		{"a JPEG", part(func(p *fakeplugin.FramePart) {
			p.Format, p.Data = media.FormatJPEG, testkit.FixtureJPEG(640, 360, 1)
		}), nil},
		{"no part", func(a *fakeplugin.FrameAnswer) { a.Parts = nil }, media.ErrCorrupt},
		{"two parts", func(a *fakeplugin.FrameAnswer) { a.Parts = append(a.Parts, a.Parts[0]) }, media.ErrCorrupt},
		{"another output", part(func(p *fakeplugin.FramePart) { p.Output = mediav1.Output_OUTPUT_STILL_SMALL }), media.ErrCorrupt},
		{"a format the protocol does not allow", part(func(p *fakeplugin.FramePart) {
			p.Format, p.Data = media.FormatGIF, testkit.FixtureGIF(640, 360, 1)
		}), media.ErrCorrupt},
		{"another format than it declares", part(func(p *fakeplugin.FramePart) { p.Format = media.FormatJPEG }), media.ErrCorrupt},
		{"other dimensions than it declares", part(func(p *fakeplugin.FramePart) { p.Width, p.Height = 320, 180 }), media.ErrCorrupt},
		{"no image", part(func(p *fakeplugin.FramePart) { p.Data = []byte("not an image") }), media.ErrCorrupt},
		{"over the byte limit", part(func(p *fakeplugin.FramePart) {
			p.Data = append(p.Data, make([]byte, media.DefaultMaxBytes)...)
		}), media.ErrTooLarge},
		{"outside the box", part(func(p *fakeplugin.FramePart) {
			p.Width, p.Height, p.Data = 1280, 720, testkit.FixturePNG(1280, 720, false)
		}), media.ErrCorrupt},
		{"another aspect ratio", part(func(p *fakeplugin.FramePart) {
			p.Width, p.Height, p.Data = 360, 360, testkit.FixturePNG(360, 360, false)
		}), media.ErrCorrupt},
		{"a video of no dimensions", func(a *fakeplugin.FrameAnswer) { a.Width, a.Height = 0, 0 }, media.ErrCorrupt},
		{"a video of no height", func(a *fakeplugin.FrameAnswer) { a.Height = 0 }, media.ErrCorrupt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			answer := frameAnswer()
			tc.edit(&answer)
			p, _ := serving(t, native.New(native.Options{}), fakeplugin.Options{
				MediaFrames: true, MediaFrame: func([]byte, media.Box) (fakeplugin.FrameAnswer, error) { return answer, nil },
			})
			frame, err := p.MakeFrame(t.Context(), frameVideo, media.Limits{}, frameBox)
			if tc.want == nil {
				if err != nil || !bytes.Equal(frame.Data, answer.Parts[0].Data) {
					t.Errorf("MakeFrame = %d bytes, %v; want the plugin's frame", len(frame.Data), err)
				}
				return
			}
			if !errors.Is(err, tc.want) || !media.Rejected(err) {
				t.Errorf("MakeFrame = %v, want %v", err, tc.want)
			}
		})
	}
}

// The plugin's rejections of a video are those of the port, its other failures are temporary, and a plugin that answers
// Frame with unimplemented makes no frames.
func TestFailuresOfFrames(t *testing.T) {
	t.Parallel()
	behind := native.New(native.Options{})
	refusing := func(err error) fakeplugin.Options {
		return fakeplugin.Options{MediaFrames: true, MediaFrame: func([]byte, media.Box) (fakeplugin.FrameAnswer, error) {
			return fakeplugin.FrameAnswer{}, err
		}}
	}
	for _, want := range []error{media.ErrUnsupportedFormat, media.ErrUnsupportedCodec, media.ErrTooLarge, media.ErrDimensions, media.ErrCorrupt, media.ErrTooLong} {
		p, _ := serving(t, behind, refusing(want))
		if _, err := p.MakeFrame(t.Context(), frameVideo, media.Limits{}, frameBox); !errors.Is(err, want) || !media.Rejected(err) {
			t.Errorf("MakeFrame = %v, want %v", err, want)
		}
	}
	temporary := func(t *testing.T, p *mediaplugin.Processor) {
		t.Helper()
		if _, err := p.MakeFrame(t.Context(), frameVideo, media.Limits{}, frameBox); err == nil || media.Rejected(err) || errors.Is(err, media.ErrNoFrames) {
			t.Errorf("MakeFrame = %v, want a temporary failure", err)
		}
	}
	t.Run("temporary", func(t *testing.T) {
		t.Parallel()
		p, _ := serving(t, behind, refusing(errors.New("disk full")))
		temporary(t, p)
	})
	for name, o := range map[string]fakeplugin.Options{"no head": {Broken: true}, "deadline": {Block: true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			good, _ := fakeplugin.Connect(fakeplugin.Options{Media: behind, MediaFrames: true})
			s := &switchable{h: good}
			p := newProcessor(t, kind.Destination{Address: fakeplugin.ServeUnix(t, s), Timeout: 2 * time.Second}, behind)
			describe(t, p)
			o.Media, o.MediaFrames = behind, true
			s.h, _ = fakeplugin.Connect(o)
			temporary(t, p)
		})
	}
	t.Run("down", func(t *testing.T) {
		t.Parallel()
		temporary(t, newProcessor(t, kind.Destination{Address: "unix:///nowhere/media.sock"}, behind))
	})
	t.Run("unimplemented", func(t *testing.T) {
		t.Parallel()
		p, _ := serving(t, behind, fakeplugin.Options{MediaFrames: true, MediaFrameUnimplemented: true})
		if _, err := p.MakeFrame(t.Context(), frameVideo, media.Limits{}, frameBox); !errors.Is(err, media.ErrNoFrames) {
			t.Errorf("MakeFrame = %v, want ErrNoFrames", err)
		}
	})
	t.Run("not a video", func(t *testing.T) {
		t.Parallel()
		p, rec := serving(t, behind, fakeplugin.Options{MediaFrames: true})
		describe(t, p)
		before := rec.Calls()
		for name, data := range map[string][]byte{"png": testkit.FixturePNG(4, 3, false), "mp3": testkit.MP3File(10, nil), "svg": []byte("<svg/>")} {
			if _, err := p.MakeFrame(t.Context(), data, media.Limits{}, frameBox); !media.Rejected(err) {
				t.Errorf("MakeFrame(%s) = %v, want a rejection", name, err)
			}
		}
		if n := rec.Calls() - before; n != 0 {
			t.Errorf("%d calls reached the plugin", n)
		}
	})
}
