// SPDX-License-Identifier: AGPL-3.0-only

package contract_test

import (
	"errors"
	"testing"

	"github.com/mycroblog/my/internal/adapter/media/native"
	"github.com/mycroblog/my/internal/adapter/plugin/contract"
	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	"github.com/mycroblog/my/internal/adapter/plugin/kind"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/pkg/testkit"
)

// The case of Frame passes a plugin that declares it and keeps its rules, skips one that does not declare it, and fails
// one whose frame the server would refuse, that refuses the video, or that declares Frame without implementing it.
func TestMediaFrameCase(t *testing.T) {
	square := func([]byte, media.Box) (fakeplugin.FrameAnswer, error) {
		return fakeplugin.FrameAnswer{Width: 1920, Height: 1080, Parts: []fakeplugin.FramePart{
			{Format: media.FormatPNG, Width: 16, Height: 16, Data: testkit.FixturePNG(16, 16, false)},
		}}, nil
	}
	for _, tc := range []struct {
		name string
		o    fakeplugin.Options
		want contract.Outcome
	}{
		{"declared", fakeplugin.Options{MediaFrames: true}, contract.Pass},
		{"undeclared", fakeplugin.Options{MediaVideoCodecs: []string{media.CodecHEVC}}, contract.Skip},
		{"without Describe", fakeplugin.Options{}, contract.Skip},
		{"another aspect ratio", fakeplugin.Options{MediaFrames: true, MediaFrame: square}, contract.Fail},
		{"a refused video", fakeplugin.Options{MediaFrames: true, MediaFrame: func([]byte, media.Box) (fakeplugin.FrameAnswer, error) {
			return fakeplugin.FrameAnswer{}, media.ErrCorrupt
		}}, contract.Fail},
		{"a failure", fakeplugin.Options{MediaFrames: true, MediaFrame: func([]byte, media.Box) (fakeplugin.FrameAnswer, error) {
			return fakeplugin.FrameAnswer{}, errors.New("disk full")
		}}, contract.Fail},
		{"unimplemented", fakeplugin.Options{MediaFrames: true, MediaFrameUnimplemented: true}, contract.Fail},
	} {
		tc.o.Media = native.New(native.Options{})
		if r := runMediaKind(t, kind.MediaVideo, tc.o)["frame"]; r.Case != "frame" || r.Outcome != tc.want || tc.want == contract.Fail && r.Detail == "" {
			t.Errorf("%s: %+v, want %v", tc.name, r, tc.want)
		}
	}
	if r, ok := runMediaKind(t, kind.MediaImage, fakeplugin.Options{Media: native.New(native.Options{}), MediaFrames: true})["frame"]; ok {
		t.Errorf("the case ran for a plugin of images: %+v", r)
	}
}
