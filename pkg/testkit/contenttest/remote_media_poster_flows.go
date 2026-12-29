// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/blob"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/pkg/testkit"
)

// posterFrames is a media.FrameMaker that answers a PNG for a video of 1280 × 720, or fails with
// err; undeclared makes it a plugin that makes no frames, and describeErr one that cannot be asked.
// With gate set, each frame sends on entered and waits for gate.
type posterFrames struct {
	mu          sync.Mutex
	undeclared  bool
	describeErr error
	err         error
	data        []byte
	made        int
	entered     chan struct{}
	gate        chan struct{}
}

func newPosterFrames() *posterFrames { return &posterFrames{data: testkit.FixturePNG(16, 9, false)} }

func (f *posterFrames) MakesFrames(context.Context) (bool, error) {
	return !f.undeclared && f.describeErr == nil, f.describeErr
}

func (f *posterFrames) MakeFrame(ctx context.Context, video []byte, _ media.Limits, _ media.Box) (media.Frame, error) {
	f.mu.Lock()
	f.made++
	f.mu.Unlock()
	if f.gate != nil {
		f.entered <- struct{}{}
		select {
		case <-f.gate:
		case <-ctx.Done():
			return media.Frame{}, ctx.Err()
		}
	}
	if f.err != nil {
		return media.Frame{}, f.err
	}
	if !bytes.Equal(video, fakeMP4) {
		return media.Frame{}, fmt.Errorf("testkit: the frame maker got %d bytes, not the remote video", len(video))
	}
	return media.Frame{Data: f.data, Width: 1280, Height: 720}, nil
}

func (f *posterFrames) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.made
}

// posterAnswer is what posterNet answers a URL.
type posterAnswer struct {
	status int
	body   []byte
	err    error
}

// posterNet is a kernel.HTTPClient that answers fakeMP4, or the answer of the URL, and counts the
// requests by URL.
type posterNet struct {
	mu      sync.Mutex
	answers map[string]posterAnswer
	hits    map[string]int
}

func (n *posterNet) Do(_ context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hits[req.URL]++
	a, ok := n.answers[req.URL]
	if !ok {
		a = posterAnswer{status: http.StatusOK, body: fakeMP4}
	}
	if a.err != nil {
		return nil, a.err
	}
	return &kernel.HTTPResponse{StatusCode: a.status, Header: http.Header{}, URL: req.URL, Body: io.NopCloser(bytes.NewReader(a.body))}, nil
}

func (n *posterNet) count(u string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hits[u]
}

func (n *posterNet) total() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	total := 0
	for _, c := range n.hits {
		total += c
	}
	return total
}

// posterRejects is the moderation policy that rejects the media of every domain while set.
type posterRejects struct{ rejects *bool }

func (r posterRejects) RejectsMedia(context.Context, string) (bool, error) { return *r.rejects, nil }

func (r posterRejects) RejectsMediaTx(context.Context, uow.Tx, string) (bool, error) {
	return *r.rejects, nil
}

// posterOptions change the ports of a posterEnv; the zero value is those of the environment, a
// frame maker that works, and the policy none.
type posterOptions struct {
	frames    media.FrameMaker
	noFrames  bool // MediaDeps.Frames is nil
	blobs     blob.Store
	repo      appcontent.MediaRepository
	policy    appcontent.RemoteMediaPolicy
	processor media.Processor
}

// posterEnv is a media service that makes posters, with an outbox and a media proxy on posterNet.
type posterEnv struct {
	*mediaEnv
	net     *posterNet
	rejects bool
	outbox  *testkit.RecordingOutbox
	proxy   *appcontent.MediaProxy
	service *appcontent.MediaService
	handler queue.Handler
	retries queue.RetryPolicy
}

func newPosterEnv(t *testing.T, e *mediaEnv, o posterOptions) *posterEnv {
	t.Helper()
	if o.frames == nil && !o.noFrames {
		o.frames = newPosterFrames()
	}
	if o.blobs == nil {
		o.blobs = e.blobs
	}
	if o.repo == nil {
		o.repo = e.h.Media
	}
	if o.policy == "" {
		o.policy = appcontent.RemoteMediaCacheNone
	}
	if o.processor == nil {
		o.processor = testkit.FakeMediaProcessor{}
	}
	p := &posterEnv{mediaEnv: e, net: &posterNet{answers: map[string]posterAnswer{}, hits: map[string]int{}}, outbox: &testkit.RecordingOutbox{}}
	proxy, err := appcontent.NewMediaProxy(appcontent.ProxyDeps{
		Repository: o.repo, HTTP: p.net, Accounts: remoteDomains{}, Policy: posterRejects{&p.rejects},
		Settings: func(context.Context) (appcontent.ProxySettings, error) {
			return appcontent.ProxySettings{Policy: o.policy, CacheTTL: time.Hour}, nil
		},
		UnitOfWork: e.h.UnitOfWork, Blobs: o.blobs, Clock: e.clock, Outbox: p.outbox, ProfileImages: e.referrers,
		Keys: [][]byte{bytes.Repeat([]byte("k"), 32)}, BaseURL: "https://social.example", Processor: o.processor,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proxy.Close(context.Background()) })
	p.proxy = proxy
	p.service = appcontent.NewMediaService(appcontent.MediaDeps{
		UnitOfWork: e.h.UnitOfWork, Repository: o.repo, Blobs: o.blobs, Processor: o.processor, Frames: o.frames,
		Outbox: p.outbox, Jobs: e.jobs, Clock: e.clock, IDs: e.ids, Limits: media.Limits{MaxBytes: 1 << 20},
		Referrers: []appcontent.MediaReferrer{e.referrers}, Proxy: proxy,
	})
	reg := &queue.JobHandlerRegistry{}
	p.service.RegisterJobs(reg, queue.NewScheduler(nil, e.clock, nil))
	h, retries, ok := reg.Lookup(appcontent.JobMakeRemotePoster)
	if !ok {
		t.Fatalf("RegisterJobs registers no handler of %s", appcontent.JobMakeRemotePoster)
	}
	p.handler, p.retries = h, retries
	return p
}

// posterFile is the input of an attachment of kind at the URL of name.
func posterFile(name string, kind content.MediaType) appcontent.RemoteMediaInput {
	return appcontent.RemoteMediaInput{OwnerAccountID: mediaOwner, RemoteURL: "https://remote.example/files/" + name, DeclaredMediaType: kind}
}

func (p *posterEnv) record(t *testing.T, in appcontent.RemoteMediaInput) content.RemoteMedia {
	t.Helper()
	var m content.RemoteMedia
	err := p.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) (err error) {
		m, err = p.service.RecordRemoteMedia(t.Context(), tx, in)
		return err
	})
	if err != nil {
		t.Fatalf("RecordRemoteMedia(%s): %v", in.RemoteURL, err)
	}
	return m
}

// video records an attachment video at the URL of name that declares nothing.
func (p *posterEnv) video(t *testing.T, name string) content.RemoteMedia {
	t.Helper()
	return p.record(t, posterFile(name, content.MediaTypeVideo))
}

func (p *posterEnv) find(t *testing.T, id string) content.RemoteMedia {
	t.Helper()
	m, err := p.h.Media.FindRemoteMedia(t.Context(), id)
	if err != nil {
		t.Fatalf("FindRemoteMedia(%s): %v", id, err)
	}
	return m
}

// posterJobs returns the poster jobs enqueued since the last call by the media file of each.
func (p *posterEnv) posterJobs(t *testing.T) map[string][]queue.NewJob {
	t.Helper()
	jobs := map[string][]queue.NewJob{}
	for _, j := range p.outbox.Take() {
		if j.Type != appcontent.JobMakeRemotePoster {
			continue
		}
		var payload struct {
			MediaID string `json:"media_id"`
		}
		if err := json.Unmarshal(j.Payload, &payload); err != nil || payload.MediaID == "" || j.IdempotencyKey == "" {
			t.Errorf("job %+v with the payload %s, %v; want {\"media_id\": ...} and an idempotency key", j, j.Payload, err)
		}
		jobs[payload.MediaID] = append(jobs[payload.MediaID], j)
	}
	return jobs
}

// run runs the run number attempt of the poster job of a media file through the registered handler.
func (p *posterEnv) run(t *testing.T, mediaID string, attempt int) queue.Result {
	t.Helper()
	return p.handler(t.Context(), p.job(t, mediaID, attempt))
}

func (p *posterEnv) job(t *testing.T, mediaID string, attempt int) queue.Job {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"media_id": mediaID})
	if err != nil {
		t.Fatal(err)
	}
	j, err := queue.NewJob{Type: appcontent.JobMakeRemotePoster, Payload: payload}.Build(p.ids.NewID(), p.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	j.Attempt = attempt
	return j
}

// checkUnchanged checks that the stored file is still m, without a poster, and that no blob is left.
func (p *posterEnv) checkUnchanged(t *testing.T, when string, m content.RemoteMedia) {
	t.Helper()
	if got := p.find(t, m.MediaID); !reflect.DeepEqual(got, m) || got.PosterBlobKey != "" {
		t.Errorf("%s: the file = %+v, want it unchanged %+v", when, got, m)
	}
	if keys := p.blobs.Keys(); len(keys) != 0 {
		t.Errorf("%s: blobs %v are left, want none", when, keys)
	}
	if _, _, err := serveRemote(t, p.proxy, m, appcontent.ProxySmall); !errors.Is(err, appcontent.ErrNotFound) {
		t.Errorf("%s: Open(small) = %v, want ErrNotFound", when, err)
	}
}

// mediaMakesRemotePosters checks that a remote video and a gifv recorded without a still each get
// one job, which stores a small still with the blurhash and the dimensions that the document did not
// declare, under every remote_media_policy; that the media proxy then serves the still from blob
// storage without a request, past the time that a cached copy lives; and that the video is not kept.
func mediaMakesRemotePosters(t *testing.T, e *mediaEnv) {
	for _, policy := range []appcontent.RemoteMediaPolicy{appcontent.RemoteMediaCacheNone, appcontent.RemoteMediaCacheAvatars, appcontent.RemoteMediaCacheAll} {
		t.Run(string(policy), func(t *testing.T) {
			p := newPosterEnv(t, e, posterOptions{policy: policy})
			blurred, sized := posterFile(string(policy)+"-blurred.mp4", content.MediaTypeVideo), posterFile(string(policy)+"-sized.mp4", content.MediaTypeVideo)
			blurred.Blurhash = "UDECLARED"
			sized.Width, sized.Height = 640, 480
			for _, tc := range []struct {
				name          string
				in            appcontent.RemoteMediaInput
				width, height int
			}{
				{"video", posterFile(string(policy)+"-bare.mp4", content.MediaTypeVideo), 1280, 720},
				{"gifv", posterFile(string(policy)+"-gifv.mp4", content.MediaTypeGIFV), 1280, 720},
				{"declared blurhash", blurred, 1280, 720},
				{"declared size", sized, 640, 480},
			} {
				m := p.record(t, tc.in)
				if jobs := p.posterJobs(t); len(jobs) != 1 || len(jobs[m.MediaID]) != 1 {
					t.Errorf("%s: poster jobs = %+v, want one of %s", tc.name, jobs, m.MediaID)
				}
				if res := p.run(t, m.MediaID, 1); !res.IsDone() {
					t.Fatalf("%s: the job = %+v, want Done", tc.name, res)
				}
				got := p.find(t, m.MediaID)
				if got.PosterBlobKey == "" || got.PosterMediaID != "" || got.Width != tc.width || got.Height != tc.height ||
					got.Blurhash == "" || tc.in.Blurhash != "" && got.Blurhash != tc.in.Blurhash {
					t.Fatalf("%s: after the job = %+v, want a poster, a blurhash (declared %q), and %d×%d", tc.name, got, tc.in.Blurhash, tc.width, tc.height)
				}
				if strings.HasPrefix(got.PosterBlobKey, blob.PublicPrefix) {
					t.Errorf("%s: the poster is under the public key %s", tc.name, got.PosterBlobKey)
				}
				still := p.blobs.Bytes(got.PosterBlobKey)
				p.clock.Advance(48 * time.Hour)
				pm, body, err := serveRemote(t, p.proxy, m, appcontent.ProxySmall)
				if err != nil || len(body) == 0 || !bytes.Equal(body, still) || !strings.HasPrefix(pm.ContentType, "image/") {
					t.Errorf("%s: Open(small) = %+v, %d bytes, %v; want the stored still of %d bytes", tc.name, pm, len(body), err, len(still))
				}
				// A job delivered again makes nothing.
				if res := p.run(t, m.MediaID, 1); !res.IsDone() || !reflect.DeepEqual(p.find(t, m.MediaID), got) {
					t.Errorf("%s: the job again = %+v with the file %+v, want Done and it unchanged", tc.name, res, p.find(t, m.MediaID))
				}
				if n := p.net.count(m.RemoteURL); n != 1 {
					t.Errorf("%s: %d requests for the video, want one", tc.name, n)
				}
				if _, err := p.h.Media.FindRemoteMediaCache(t.Context(), m.RemoteURL); !errors.Is(err, appcontent.ErrNotFound) {
					t.Errorf("%s: FindRemoteMediaCache(the video) = %v, want ErrNotFound", tc.name, err)
				}
			}
		})
	}
}

// mediaMakesNoOtherPosters checks the files that get no poster job and that the use case leaves as
// they are without a fetch: a video that declares a still, an image, an audio file, a file of no
// declared type, and a profile image declared a video.
func mediaMakesNoOtherPosters(t *testing.T, e *mediaEnv) {
	frames := newPosterFrames()
	p := newPosterEnv(t, e, posterOptions{frames: frames})
	still := posterFile("still.mp4", content.MediaTypeVideo)
	still.PosterURL, still.PosterContentType = "https://remote.example/files/still.png", "image/png"
	avatar := posterFile("avatar.mp4", content.MediaTypeVideo)
	avatar.Purpose = content.PurposeAvatar
	for name, in := range map[string]appcontent.RemoteMediaInput{
		"a video with a still": still, "an image": posterFile("image.png", content.MediaTypeImage), "an audio file": posterFile("audio.mp3", content.MediaTypeAudio),
		"an undeclared file": posterFile("undeclared", content.MediaTypeUnknown), "an avatar": avatar,
	} {
		m := p.record(t, in)
		if jobs := p.posterJobs(t); len(jobs) != 0 {
			t.Errorf("%s: poster jobs = %+v, want none", name, jobs)
		}
		if err := p.service.MakeRemotePoster(t.Context(), m.MediaID); err != nil {
			t.Errorf("%s: MakeRemotePoster = %v, want nil", name, err)
		}
		if got := p.find(t, m.MediaID); !reflect.DeepEqual(got, m) {
			t.Errorf("%s: after MakeRemotePoster = %+v, want it unchanged %+v", name, got, m)
		}
	}
	if res := p.run(t, p.ids.NewID(), 1); !res.IsDone() {
		t.Errorf("the job of a gone file = %+v, want Done", res)
	}
	if n, made := p.net.total(), frames.calls(); n != 0 || made != 0 {
		t.Errorf("%d requests and %d frames, want none", n, made)
	}
}

// mediaMakesOnePosterPerFile checks a post received again or edited: before the poster is made, its
// video's job has the idempotency key of the first, so that the queue keeps one; afterwards, it
// enqueues nothing.
func mediaMakesOnePosterPerFile(t *testing.T, e *mediaEnv) {
	p := newPosterEnv(t, e, posterOptions{})
	m := p.video(t, "again.mp4")
	if again := p.video(t, "again.mp4"); again.MediaID != m.MediaID {
		t.Fatalf("recording again = %s, want the file %s", again.MediaID, m.MediaID)
	}
	jobs := p.posterJobs(t)[m.MediaID]
	if len(jobs) == 0 {
		t.Fatal("recording a video enqueued no poster job")
	}
	for _, j := range jobs {
		if j.IdempotencyKey != jobs[0].IdempotencyKey {
			t.Errorf("the jobs of one file have the idempotency keys %q and %q", jobs[0].IdempotencyKey, j.IdempotencyKey)
		}
	}
	other := p.video(t, "other.mp4")
	if js := p.posterJobs(t)[other.MediaID]; len(js) != 1 || js[0].IdempotencyKey == jobs[0].IdempotencyKey {
		t.Errorf("the jobs of another file = %+v, want one with a key of its own", js)
	}
	if res := p.run(t, m.MediaID, 1); !res.IsDone() {
		t.Fatalf("the job = %+v, want Done", res)
	}
	if again := p.video(t, "again.mp4"); again.PosterBlobKey == "" {
		t.Errorf("recording again = %+v, want the file with its poster", again)
	}
	if jobs := p.posterJobs(t); len(jobs) != 0 {
		t.Errorf("recording a video with a poster enqueued %+v, want nothing", jobs)
	}
}

// mediaMakesNoPostersWithoutFrames checks an instance whose videos no plugin takes frames of: without
// a frame maker nothing is enqueued, and a job that runs without one, with a plugin that does not
// declare frames, or with one that then answers it makes none, ends without a poster, and without a
// fetch where that is known before.
func mediaMakesNoPostersWithoutFrames(t *testing.T, e *mediaEnv) {
	undeclared, unimplemented := newPosterFrames(), newPosterFrames()
	undeclared.undeclared, unimplemented.err = true, media.ErrNoFrames
	for _, tc := range []struct {
		name    string
		o       posterOptions
		fetches int
	}{
		{"no frame maker", posterOptions{noFrames: true}, 0},
		{"undeclared", posterOptions{frames: undeclared}, 0},
		{"unimplemented", posterOptions{frames: unimplemented}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPosterEnv(t, e, tc.o)
			m := p.video(t, strings.ReplaceAll(tc.name, " ", "-")+".mp4")
			if jobs := p.posterJobs(t); tc.o.noFrames && len(jobs) != 0 {
				t.Errorf("poster jobs = %+v, want none", jobs)
			}
			if res := p.run(t, m.MediaID, 1); !res.IsDone() {
				t.Errorf("the job = %+v, want Done", res)
			}
			if n := p.net.total(); n != tc.fetches {
				t.Errorf("%d requests, want %d", n, tc.fetches)
			}
			p.checkUnchanged(t, "after the job", m)
		})
	}
	if n := undeclared.calls(); n != 0 {
		t.Errorf("a plugin that does not declare frames was asked for %d", n)
	}
}

// mediaEndsPostersOfRefusedVideos checks that a video that the plugin rejects, for each of the
// reasons, that is not a video, too large, not found, or on a rejected domain, and a frame that is no
// image leave the file as it is, and that the job ends at its first run.
func mediaEndsPostersOfRefusedVideos(t *testing.T, e *mediaEnv) {
	check := func(t *testing.T, p *posterEnv, name string, fetches int) {
		t.Helper()
		m := p.video(t, name)
		if err := p.service.MakeRemotePoster(t.Context(), m.MediaID); err != nil {
			t.Errorf("MakeRemotePoster = %v, want nil", err)
		}
		if n := p.net.count(m.RemoteURL); n != fetches {
			t.Errorf("%d requests, want %d", n, fetches)
		}
		if res := p.run(t, m.MediaID, 1); !res.IsDone() {
			t.Errorf("the job = %+v, want Done at its first run", res)
		}
		p.checkUnchanged(t, "after the job", m)
	}
	for i, reason := range []error{media.ErrUnsupportedFormat, media.ErrUnsupportedCodec, media.ErrTooLarge, media.ErrDimensions, media.ErrCorrupt, media.ErrTooLong} {
		t.Run(reason.Error(), func(t *testing.T) {
			frames := newPosterFrames()
			frames.err = fmt.Errorf("plugin: %w", reason)
			check(t, newPosterEnv(t, e, posterOptions{frames: frames}), fmt.Sprintf("rejected-%d.mp4", i), 1)
			if frames.calls() == 0 {
				t.Error("the video never reached the frame maker")
			}
		})
	}
	t.Run("a frame that is no image", func(t *testing.T) {
		frames := newPosterFrames()
		frames.data = append(testkit.FixturePNG(16, 9, false), "corrupt"...)
		check(t, newPosterEnv(t, e, posterOptions{frames: frames}), "bad-frame.mp4", 1)
	})
	for name, a := range map[string]posterAnswer{
		"an image":   {status: http.StatusOK, body: testkit.FixturePNG(4, 3, false)},
		"an audio":   {status: http.StatusOK, body: fakeMP3},
		"html":       {status: http.StatusOK, body: []byte("<!doctype html><p>gone</p>")},
		"too large":  {err: kernel.ErrResponseTooLarge},
		"not found":  {status: http.StatusNotFound},
		"disallowed": {err: kernel.ErrForbiddenDestination},
	} {
		t.Run(name, func(t *testing.T) {
			frames := newPosterFrames()
			p := newPosterEnv(t, e, posterOptions{frames: frames})
			file := strings.ReplaceAll(name, " ", "-") + ".mp4"
			p.net.answers["https://remote.example/files/"+file] = a
			check(t, p, file, 1)
			if n := frames.calls(); n != 0 {
				t.Errorf("the frame maker was asked for %d frames", n)
			}
		})
	}
	t.Run("a rejected domain", func(t *testing.T) {
		p := newPosterEnv(t, e, posterOptions{})
		p.rejects = true
		check(t, p, "domain.mp4", 0)
	})
}

// failingPosters is a MediaRepository that cannot store a poster.
type failingPosters struct{ appcontent.MediaRepository }

var errPosterStore = errors.New("testkit: the database is down")

func (failingPosters) SetRemoteMediaPoster(context.Context, uow.Tx, content.RemoteMediaPoster) (bool, error) {
	return false, errPosterStore
}

// mediaRetriesPosters checks the failures that a retry may overcome: a server that does not answer,
// a plugin that fails, and one that cannot be asked are retried until the last of
// RemotePosterAttempts, which ends the job without failing it; a failure of this server's stores is
// retried past it, by the default policy. A later run that succeeds makes the poster.
func mediaRetriesPosters(t *testing.T, e *mediaEnv) {
	failing, silent := newPosterFrames(), newPosterFrames()
	failing.err, silent.describeErr = errors.New("testkit: the plugin crashed"), errors.New("testkit: the plugin is down")
	badBlobs := &flakyBlobs{Store: e.blobs, putFails: func(string) bool { return true }}
	for _, tc := range []struct {
		name     string
		o        posterOptions
		answer   posterAnswer
		upstream bool
		store    bool
	}{
		{name: "server error", answer: posterAnswer{status: http.StatusServiceUnavailable}, upstream: true},
		{name: "unreachable", answer: posterAnswer{err: errors.New("testkit: connection refused")}, upstream: true},
		{name: "plugin fails", o: posterOptions{frames: failing}},
		{name: "plugin down", o: posterOptions{frames: silent}},
		{name: "database down", o: posterOptions{repo: failingPosters{e.h.Media}}, store: true},
		{name: "blob storage down", o: posterOptions{blobs: badBlobs}, store: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPosterEnv(t, e, tc.o)
			file := strings.ReplaceAll(tc.name, " ", "-") + ".mp4"
			if tc.answer.status != 0 || tc.answer.err != nil {
				p.net.answers["https://remote.example/files/"+file] = tc.answer
			}
			if got := p.retries.Or(queue.RetryPolicy{MaxAttempts: queue.DefaultMaxAttempts}).MaxAttempts; got <= appcontent.RemotePosterAttempts {
				t.Errorf("MaxAttempts = %d, want more than %d so that the last run is not a dead job", got, appcontent.RemotePosterAttempts)
			}
			m := p.video(t, file)
			if err := p.service.MakeRemotePoster(t.Context(), m.MediaID); err == nil || errors.Is(err, appcontent.ErrProxyUpstream) != tc.upstream {
				t.Errorf("MakeRemotePoster = %v, want an error, ErrProxyUpstream %v", err, tc.upstream)
			}
			for attempt := 1; attempt < appcontent.RemotePosterAttempts; attempt++ {
				if res := p.run(t, m.MediaID, attempt); !res.IsRetry() || tc.store && res.IsRemote() || tc.upstream && !res.IsRemote() {
					t.Errorf("run %d = %+v, want a retry, remote only for a remote failure", attempt, res)
				}
			}
			if res := p.run(t, m.MediaID, appcontent.RemotePosterAttempts); res.IsDone() == tc.store || res.IsRetry() != tc.store {
				t.Errorf("run %d = %+v, want Done, or a retry for a failure of a store", appcontent.RemotePosterAttempts, res)
			}
			p.checkUnchanged(t, "after the runs", m)
		})
	}

	p := newPosterEnv(t, e, posterOptions{})
	m := p.video(t, "recovers.mp4")
	p.net.answers[m.RemoteURL] = posterAnswer{status: http.StatusBadGateway}
	if res := p.run(t, m.MediaID, 1); !res.IsRetry() {
		t.Errorf("the first run = %+v, want a retry", res)
	}
	delete(p.net.answers, m.RemoteURL)
	if res := p.run(t, m.MediaID, 2); !res.IsDone() || p.find(t, m.MediaID).PosterBlobKey == "" {
		t.Errorf("the second run = %+v with %+v, want Done with a poster", res, p.find(t, m.MediaID))
	}
}

// mediaBoundsConcurrentPosters checks that a process makes RemotePosterConcurrency posters at once:
// another is postponed without a request, and runs once they end.
func mediaBoundsConcurrentPosters(t *testing.T, e *mediaEnv) {
	frames := newPosterFrames()
	frames.entered, frames.gate = make(chan struct{}, appcontent.RemotePosterConcurrency+1), make(chan struct{})
	p := newPosterEnv(t, e, posterOptions{frames: frames})
	release := sync.OnceFunc(func() { close(frames.gate) })
	t.Cleanup(release)
	results := make(chan queue.Result, appcontent.RemotePosterConcurrency)
	for i := range appcontent.RemotePosterConcurrency {
		j := p.job(t, p.video(t, fmt.Sprintf("slow-%d.mp4", i)).MediaID, 1)
		go func() { results <- p.handler(t.Context(), j) }()
	}
	for range appcontent.RemotePosterConcurrency {
		select {
		case <-frames.entered:
		case res := <-results:
			t.Fatalf("a job within the bound ended before its frame: %+v", res)
		}
	}
	waiting := p.video(t, "waiting.mp4")
	if res := p.run(t, waiting.MediaID, 1); !res.IsPostponed() || res.After() <= 0 || p.net.count(waiting.RemoteURL) != 0 {
		t.Errorf("a job past the bound = %+v after %d requests, want it postponed without one", res, p.net.count(waiting.RemoteURL))
	}
	release()
	for range appcontent.RemotePosterConcurrency {
		if res := <-results; !res.IsDone() {
			t.Errorf("a job within the bound = %+v, want Done", res)
		}
	}
	if res := p.run(t, waiting.MediaID, 1); !res.IsDone() || p.find(t, waiting.MediaID).PosterBlobKey == "" {
		t.Errorf("the postponed job run again = %+v, want Done with a poster", res)
	}
}

// mediaLeavesNoUnrecordedPosters checks that a run that does not record its poster leaves no blob:
// one that a concurrent run beats, one whose transaction fails, and one whose blob write fails after
// the blob was stored; and that a blob whose deletion fails too goes with a later cleanup.
func mediaLeavesNoUnrecordedPosters(t *testing.T, e *mediaEnv) {
	winner := newPosterEnv(t, e, posterOptions{})
	racing := &flakyBlobs{Store: e.blobs, beforePut: func(string) bool { return true }}
	loser := newPosterEnv(t, e, posterOptions{blobs: racing})
	m := winner.video(t, "raced.mp4")
	racing.hook = func() {
		if res := winner.run(t, m.MediaID, 1); !res.IsDone() {
			t.Errorf("the winning run = %+v, want Done", res)
		}
	}
	if res := loser.run(t, m.MediaID, 1); !res.IsDone() {
		t.Errorf("the losing run = %+v, want Done", res)
	}
	kept := winner.find(t, m.MediaID).PosterBlobKey
	if keys := e.blobs.Keys(); kept == "" || !slices.Equal(keys, []string{kept}) {
		t.Fatalf("after the race: blobs %v, want only the recorded poster %q", keys, kept)
	}
	if due := e.dueBlobDeletions(t, e.clock.Now().Add(100*24*time.Hour)); len(due) != 0 {
		t.Errorf("after the race: deletions %v are left", due)
	}

	everyPut := func(string) bool { return true }
	for name, o := range map[string]posterOptions{
		"transaction": {repo: failingPosters{e.h.Media}},
		"blob-write":  {blobs: &flakyBlobs{Store: e.blobs, putFails: everyPut}},
	} {
		p := newPosterEnv(t, e, o)
		if err := p.service.MakeRemotePoster(t.Context(), p.video(t, name+".mp4").MediaID); err == nil {
			t.Errorf("%s: MakeRemotePoster = nil, want the failure", name)
		}
		if keys := e.blobs.Keys(); !slices.Equal(keys, []string{kept}) {
			t.Errorf("%s: blobs %v, want only %s", name, keys, kept)
		}
	}

	for name, o := range map[string]posterOptions{
		"transaction-undeleted": {repo: failingPosters{e.h.Media}, blobs: &flakyBlobs{Store: e.blobs, failDeletes: true}},
		"blob-write-undeleted":  {blobs: &flakyBlobs{Store: e.blobs, putFails: everyPut, failDeletes: true}},
	} {
		p := newPosterEnv(t, e, o)
		if err := p.service.MakeRemotePoster(t.Context(), p.video(t, name+".mp4").MediaID); err == nil {
			t.Errorf("%s: MakeRemotePoster = nil, want the failure", name)
		}
		if n := len(e.blobs.Keys()); n != 2 {
			t.Errorf("%s: %d blobs, want the poster whose deletion failed beside the kept one", name, n)
		}
		e.clock.Advance(appcontent.DefaultUnattachedTTL + time.Minute)
		if _, err := winner.service.CleanupUnattached(t.Context()); err != nil {
			t.Fatal(err)
		}
		if keys := e.blobs.Keys(); !slices.Equal(keys, []string{kept}) {
			t.Errorf("%s: after the cleanup blobs %v, want only %s", name, keys, kept)
		}
	}
	if got := winner.find(t, m.MediaID).PosterBlobKey; got != kept {
		t.Errorf("the recorded poster = %q, want %q", got, kept)
	}
}
