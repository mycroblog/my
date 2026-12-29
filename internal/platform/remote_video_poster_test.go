// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_plugins

package platform_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/media/native"
	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/instance"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	domaininstance "github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// videoWeb is a kernel.HTTPClient that answers a URL that ends in .mp4 with a video of 1280 × 720, one
// that ends in down.mp4 with a 503, and any other with a PNG, counting the requests by the file's name.
type videoWeb struct {
	mu         sync.Mutex
	video, png []byte
	hits       map[string]int
}

func (w *videoWeb) Do(_ context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.hits[req.URL[strings.LastIndex(req.URL, "/")+1:]]++
	status, body := http.StatusOK, w.png
	switch {
	case strings.HasSuffix(req.URL, "down.mp4"):
		status, body = http.StatusServiceUnavailable, nil
	case strings.HasSuffix(req.URL, ".mp4"):
		body = w.video
	}
	return &kernel.HTTPResponse{StatusCode: status, URL: req.URL, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}, nil
}

func (w *videoWeb) count(name string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hits[name]
}

// posterAPI is a prefetchAPI whose remote server also serves videos, with the plugin of videos of
// options, nil for none.
type posterAPI struct {
	*prefetchAPI
	videos *videoWeb
}

func newPosterAPI(t *testing.T, policy string, options *fakeplugin.Options) *posterAPI {
	t.Helper()
	var env map[string]string
	if options != nil {
		o := *options
		o.Media = native.New(native.Options{})
		h, _ := fakeplugin.Connect(o)
		env = map[string]string{"MY_MEDIA_VIDEO": "plugin", "MY_PLUGIN_MEDIA_VIDEO_ADDRESS": fakeplugin.ServeUnix(t, h)}
	}
	e := &posterAPI{
		prefetchAPI: &prefetchAPI{web: &imageWeb{hits: map[string]int{}}, clock: testkit.NewClock(time.Now()), meter: testkit.NewMeter()},
		videos: &videoWeb{
			video: testkit.MP4File(testkit.MP4Options{VideoCodec: "avc1", Width: 1280, Height: 720, Frames: 30, Seconds: 1}),
			png:   testkit.FixturePNG(4, 3, false), hits: map[string]int{},
		},
	}
	e.statusesClient = newStatusesClientWith(t, env, platform.AppOptions{HTTPClient: e.videos, Clock: e.clock, Meter: e.meter}, "alice")
	if _, err := e.app.Instance.SetSetting(t.Context(), instance.SetSettingInput{Key: domaininstance.SettingRemoteMediaPolicy, Value: policy}); err != nil {
		t.Fatal(err)
	}
	return e
}

// posterVideo is an attachment video /files/<name>.mp4 that declares nothing.
func posterVideo(name string) appcontent.RemoteAttachmentInput {
	return appcontent.RemoteAttachmentInput{Type: "Document", URL: "https://remote.example/files/" + name + ".mp4", ContentType: "video/mp4"}
}

// attachments returns the attachments of a public post as the client API shows them to a visitor.
func (e *posterAPI) attachments(t *testing.T, statusID string) []clientapi.MediaAttachment {
	t.Helper()
	var st clientapi.Status
	if res := e.do("", http.MethodGet, "/statuses/"+statusID, nil, &st); res.StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d", res.StatusCode)
	}
	return st.MediaAttachments
}

// posterJobs returns the pending poster jobs, and fails on two of one file.
func (e *posterAPI) posterJobs(t *testing.T) map[string]bool {
	t.Helper()
	jobs, err := e.app.JobInspector.ListJobs(t.Context(), e.clock.Now(), queue.JobFilter{Type: appcontent.JobMakeRemotePoster}, queue.JobPosition{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, j := range jobs {
		if out[string(j.Payload)] {
			t.Errorf("two poster jobs with the payload %s", j.Payload)
		}
		out[string(j.Payload)] = true
	}
	return out
}

// get requests a URL of the instance as a browser does.
func (e *posterAPI) get(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, u.RequestURI(), nil)
	req.Host = u.Host
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// TestRemoteVideoPosters receives a post that reaches no local account, as a relay brings one, under
// each remote_media_policy: its videos without a still have a preview_url, a blurhash, and
// dimensions once their jobs have run, the preview is a WebP within the small box that no request to
// the remote server answers, and a video with a still, an image, and an audio file get no such job.
func TestRemoteVideoPosters(t *testing.T) {
	t.Parallel()
	for _, policy := range []string{"none", "avatars", "all"} {
		t.Run(policy, func(t *testing.T) {
			t.Parallel()
			e := newPosterAPI(t, policy, &fakeplugin.Options{MediaFrames: true})
			stranger := e.remote(t, "stranger")
			declared := posterVideo("declared")
			declared.Blurhash, declared.Width, declared.Height = prefetchBlurhash, 640, 480
			id := e.receive(t, e.note(stranger, "videos", posterVideo("bare"), declared))
			withStill := posterVideo("still")
			withStill.PosterURL, withStill.PosterContentType = "https://remote.example/files/still.png", "image/png"
			others := e.receive(t, e.note(stranger, "others", withStill, bareImage("image"),
				appcontent.RemoteAttachmentInput{Type: "Audio", URL: "https://remote.example/files/a.mp3", ContentType: "audio/mpeg"}))

			before := e.attachments(t, id)
			if len(before) != 2 || before[0].PreviewUrl != nil || before[1].PreviewUrl != nil {
				t.Fatalf("attachments before the jobs = %+v, want two without a preview_url", before)
			}
			jobs := e.posterJobs(t)
			if len(jobs) != 2 {
				t.Errorf("poster jobs = %v, want one per video without a still", jobs)
			}
			for _, m := range e.attachments(t, others) {
				if jobs[`{"media_id":"`+m.Id+`"}`] {
					t.Errorf("the %s %s has a poster job", m.Type, m.Id)
				}
			}
			e.drain(t)
			if n := e.videos.count("still.mp4"); n != 0 {
				t.Errorf("the video with a still was fetched %d times", n)
			}

			got := e.attachments(t, id)
			for i, want := range []struct {
				blurhash      string
				width, height int
			}{{"", 1280, 720}, {prefetchBlurhash, 640, 480}} {
				m := got[i]
				if m.PreviewUrl == nil || m.Blurhash == nil || *m.Blurhash == "" || want.blurhash != "" && *m.Blurhash != want.blurhash ||
					m.Meta.Width == nil || int(*m.Meta.Width) != want.width || m.Meta.Height == nil || int(*m.Meta.Height) != want.height {
					t.Errorf("video %d = %+v, want a preview_url, a blurhash (declared %q), and %d×%d", i, m, want.blurhash, want.width, want.height)
					continue
				}
				if u, err := url.Parse(*m.PreviewUrl); err != nil || !strings.HasPrefix(u.Path, appcontent.ProxyPathPrefix) || u.Query().Get("sig") == "" {
					t.Errorf("preview_url = %s, want a signed URL of the media proxy", *m.PreviewUrl)
				}
				rec := e.get(t, *m.PreviewUrl)
				if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/webp" {
					t.Errorf("GET preview_url = %d %s, want a WebP", rec.Code, rec.Header().Get("Content-Type"))
					continue
				}
				probe, err := native.New(native.Options{}).Inspect(t.Context(), rec.Body.Bytes(), media.Limits{})
				if err != nil || probe.Width != 640 || probe.Height != 360 {
					t.Errorf("the preview is %d×%d, %v; want the video in the small box, 640×360", probe.Width, probe.Height, err)
				}
			}
			for _, name := range []string{"bare.mp4", "declared.mp4"} {
				if n := e.videos.count(name); n != 1 {
					t.Errorf("%s was requested %d times, want once for the job", name, n)
				}
			}
		})
	}
}

// TestRemoteVideoPosterOfAnEdit checks that an edit of a post enqueues a poster job for the video it
// adds and none for the one that has its poster.
func TestRemoteVideoPosterOfAnEdit(t *testing.T) {
	t.Parallel()
	e := newPosterAPI(t, "none", &fakeplugin.Options{MediaFrames: true})
	in := e.note(e.remote(t, "carol"), "edited", posterVideo("first"))
	id := e.receive(t, in)
	e.drain(t)
	in.RevisedAt = in.RevisedAt.Add(time.Second)
	in.Attachments = []appcontent.RemoteAttachmentInput{posterVideo("first"), posterVideo("second")}
	if err := e.app.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		_, err := e.app.Content.ReviseRemoteStatus(t.Context(), tx, in)
		return err
	}); err != nil {
		t.Fatalf("ReviseRemoteStatus: %v", err)
	}
	if jobs := e.posterJobs(t); len(jobs) != 1 {
		t.Errorf("poster jobs of the edit = %v, want one, of the added video", jobs)
	}
	e.drain(t)
	for i, m := range e.attachments(t, id) {
		if m.PreviewUrl == nil {
			t.Errorf("video %d of the edited post has no preview_url", i)
		}
	}
	if first, second := e.videos.count("first.mp4"), e.videos.count("second.mp4"); first != 1 || second != 1 {
		t.Errorf("the videos were requested %d and %d times, want once each", first, second)
	}
}

// TestRemoteVideosWithoutAPoster checks the posts whose videos get none: without a plugin of videos
// or with one that makes no frames nothing is fetched; a rejected video is fetched once; and a server
// that is down and a plugin that fails are asked RemotePosterAttempts times. No job is dead.
func TestRemoteVideosWithoutAPoster(t *testing.T) {
	t.Parallel()
	frame := func(err error) *fakeplugin.Options {
		return &fakeplugin.Options{MediaFrames: true, MediaFrame: func([]byte, media.Box) (fakeplugin.FrameAnswer, error) {
			return fakeplugin.FrameAnswer{}, err
		}}
	}
	for _, tc := range []struct {
		name    string
		options *fakeplugin.Options
		video   string
		fetches int
	}{
		{"no plugin", nil, "v", 0},
		{"a plugin without frames", &fakeplugin.Options{}, "v", 0},
		{"a rejected video", frame(media.ErrUnsupportedCodec), "v", 1},
		{"a server that is down", &fakeplugin.Options{MediaFrames: true}, "down", appcontent.RemotePosterAttempts},
		{"a plugin that fails", frame(errors.New("disk full")), "v", appcontent.RemotePosterAttempts},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newPosterAPI(t, "none", tc.options)
			id := e.receive(t, e.note(e.remote(t, "carol"), "video", posterVideo(tc.video)))
			if jobs := e.posterJobs(t); tc.options == nil && len(jobs) != 0 {
				t.Errorf("poster jobs without a plugin = %v, want none", jobs)
			}
			for range appcontent.RemotePosterAttempts + 2 {
				e.drain(t)
				// More than the longest wait of a retry and of a file given up after failures.
				e.clock.Advance(6 * time.Hour)
			}
			if n := e.videos.count(tc.video + ".mp4"); n != tc.fetches {
				t.Errorf("the video was requested %d times, want %d", n, tc.fetches)
			}
			if got := e.attachments(t, id); len(got) != 1 || got[0].Type != "video" || got[0].PreviewUrl != nil || got[0].Url == nil {
				t.Errorf("attachments = %+v, want the video without a preview_url", got)
			}
			if jobs := e.posterJobs(t); len(jobs) != 0 {
				t.Errorf("poster jobs are still pending: %v", jobs)
			}
			if dead, err := e.app.DeadJobs.ListDeadJobs(t.Context(), appcontent.JobMakeRemotePoster, queue.DeadJobPosition{}, 10); err != nil || len(dead) != 0 {
				t.Errorf("dead poster jobs = %+v, %v; want none", dead, err)
			}
		})
	}
}
