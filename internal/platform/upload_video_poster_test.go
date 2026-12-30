// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_plugins

package platform_test

import (
	"bytes"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestUploadedVideoPosters uploads videos with a plugin of videos: one without a thumbnail and a cover
// gets the poster and the blurhash of a frame, and the plugin is asked for none when the video brings
// its own. Without a plugin, or when it makes no frames, refuses the video, or fails, the video is ready
// after one run of its job, without a poster.
func TestUploadedVideoPosters(t *testing.T) {
	t.Parallel()
	picture := testkit.FixturePNG(64, 36, false)
	frame := func(err error) func([]byte, media.Box) (fakeplugin.FrameAnswer, error) {
		return func([]byte, media.Box) (fakeplugin.FrameAnswer, error) {
			if err != nil {
				return fakeplugin.FrameAnswer{}, err
			}
			return fakeplugin.FrameAnswer{Width: 1280, Height: 720, Parts: []fakeplugin.FramePart{
				{Format: media.FormatPNG, Width: 64, Height: 36, Data: picture},
			}}, nil
		}
	}
	for _, tc := range []struct {
		name             string
		options          *fakeplugin.Options
		thumbnail, cover []byte
		poster           bool
		calls            int32
	}{
		{"a frame", &fakeplugin.Options{MediaFrames: true, MediaFrame: frame(nil)}, nil, nil, true, 1},
		{"a thumbnail", &fakeplugin.Options{MediaFrames: true, MediaFrame: frame(nil)}, picture, nil, true, 0},
		{"a cover", &fakeplugin.Options{MediaFrames: true, MediaFrame: frame(nil)}, nil, picture, true, 0},
		{"no plugin", nil, nil, nil, false, 0},
		{"a plugin without frames", &fakeplugin.Options{MediaFrame: frame(nil)}, nil, nil, false, 0},
		{"a refused video", &fakeplugin.Options{MediaFrames: true, MediaFrame: frame(media.ErrUnsupportedCodec)}, nil, nil, false, 1},
		{"a plugin that fails", &fakeplugin.Options{MediaFrames: true, MediaFrame: frame(errors.New("disk full"))}, nil, nil, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			if tc.options != nil {
				answer := tc.options.MediaFrame
				tc.options.MediaFrame = func(video []byte, box media.Box) (fakeplugin.FrameAnswer, error) {
					calls.Add(1)
					return answer(video, box)
				}
			}
			e := newPosterAPI(t, "none", tc.options)
			in := appcontent.UploadInput{
				OwnerAccountID: e.ids["alice"],
				Content: bytes.NewReader(testkit.MP4File(testkit.MP4Options{
					VideoCodec: "avc1", Width: 1280, Height: 720, Frames: 30, Seconds: 1, Cover: tc.cover,
				})),
			}
			if tc.thumbnail != nil {
				in.Poster = bytes.NewReader(tc.thumbnail)
			}
			m, err := e.app.Media.Upload(t.Context(), in)
			if err != nil {
				t.Fatal(err)
			}
			if res := e.app.Media.Process(t.Context(), m.File.ID, ""); !res.IsDone() {
				t.Fatalf("Process = %+v, want done", res)
			}
			var got clientapi.MediaAttachment
			if res := e.do("alice", http.MethodGet, "/media/"+m.File.ID, nil, &got); res.StatusCode != http.StatusOK {
				t.Fatalf("GET media = %d", res.StatusCode)
			}
			if got.State != "ready" || got.Type != "video" || got.Url == nil {
				t.Errorf("media = %+v, want a ready video", got)
			}
			if (got.PreviewUrl != nil) != tc.poster || (got.Blurhash != nil) != tc.poster {
				t.Errorf("preview_url %v, blurhash %v; want them: %t", got.PreviewUrl, got.Blurhash, tc.poster)
			}
			if n := calls.Load(); n != tc.calls {
				t.Errorf("the plugin was asked for %d frames, want %d", n, tc.calls)
			}
		})
	}
}
