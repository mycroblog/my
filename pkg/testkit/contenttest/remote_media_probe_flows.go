// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/pkg/testkit"
)

// Remote URLs of the probe tests and what probeNet answers for them.
const (
	probePNG     = "https://remote.example/files/still.png"      // a PNG
	probeCorrupt = "https://remote.example/files/corrupt.png"    // bytes the processor rejects
	probeMissing = "https://remote.example/files/missing.png"    // 404
	probeDown    = "https://remote.example/files/down.png"       // 503
	probeOffline = "https://remote.example/files/offline.png"    // a network error
	probeBlurred = "LEHV6nWB2yk8pyo0adR*.7kCMdnj"                // a declared blurhash
	probePoster  = "https://remote.example/files/poster.png"     // the still of a video
	probeVideo   = "https://remote.example/files/video.mp4"      // a video
	probeAvatar  = "https://remote.example/files/avatar.png"     // an avatar
	probeUnknown = "https://remote.example/files/undeclared.png" // a file of no declared type
)

// probeNet is a kernel.HTTPClient that answers each probe URL as the constants above say and
// counts the requests by URL.
type probeNet struct {
	mu   sync.Mutex
	png  []byte
	hits map[string]int
}

var errProbeOffline = errors.New("testkit: connection refused")

func (n *probeNet) Do(_ context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hits[req.URL]++
	respond := func(status int, body []byte) (*kernel.HTTPResponse, error) {
		return &kernel.HTTPResponse{StatusCode: status, Header: http.Header{}, URL: req.URL, Body: io.NopCloser(bytes.NewReader(body))}, nil
	}
	switch req.URL {
	case probeOffline:
		return nil, errProbeOffline
	case probeMissing:
		return respond(http.StatusNotFound, nil)
	case probeDown:
		return respond(http.StatusServiceUnavailable, nil)
	case probeCorrupt:
		return respond(http.StatusOK, append(append([]byte{}, n.png[:8]...), []byte("corrupt")...))
	default:
		return respond(http.StatusOK, n.png)
	}
}

func (n *probeNet) count(u string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hits[u]
}

func (n *probeNet) total() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	total := 0
	for _, c := range n.hits {
		total += c
	}
	return total
}

// probeEnv is a media service with an outbox that keeps the jobs it is given and a media proxy
// on probeNet.
type probeEnv struct {
	*mediaEnv
	net     *probeNet
	outbox  *testkit.RecordingOutbox
	service *appcontent.MediaService
	handler queue.Handler
}

func newProbeEnv(t *testing.T, e *mediaEnv) *probeEnv {
	t.Helper()
	p := &probeEnv{mediaEnv: e, net: &probeNet{png: testkit.FixturePNG(4, 3, false), hits: map[string]int{}}, outbox: &testkit.RecordingOutbox{}}
	proxy, err := appcontent.NewMediaProxy(appcontent.ProxyDeps{
		Repository: e.h.Media, HTTP: p.net, Accounts: remoteDomains{}, Policy: noMediaRejects{},
		Settings: func(context.Context) (appcontent.ProxySettings, error) {
			return appcontent.ProxySettings{Policy: appcontent.RemoteMediaCacheNone, CacheTTL: time.Hour}, nil
		},
		UnitOfWork: e.h.UnitOfWork, Blobs: e.blobs, Clock: e.clock, ProfileImages: e.referrers,
		Keys: [][]byte{bytes.Repeat([]byte("k"), 32)}, BaseURL: "https://social.example",
		Processor: placeholderOnly{},
	})
	if err != nil {
		t.Fatal(err)
	}
	p.service = p.serviceWith(proxy)
	reg := &queue.JobHandlerRegistry{}
	p.service.RegisterJobs(reg, queue.NewScheduler(nil, e.clock, nil))
	h, _, ok := reg.Lookup(appcontent.JobProbeRemoteImage)
	if !ok {
		t.Fatalf("RegisterJobs registers no handler of %s", appcontent.JobProbeRemoteImage)
	}
	p.handler = h
	return p
}

// placeholderOnly is a FakeMediaProcessor whose Process fails: the probe makes only the placeholder
// of a remote image, never its variants.
type placeholderOnly struct{ testkit.FakeMediaProcessor }

func (placeholderOnly) Process(context.Context, []byte, media.Limits, media.Sizes, media.Request) (media.Output, error) {
	return media.Output{}, errors.New("testkit: the probe made every variant of a remote image")
}

// serviceWith is a media service of the environment with the outbox and proxy.
func (p *probeEnv) serviceWith(proxy *appcontent.MediaProxy) *appcontent.MediaService {
	return appcontent.NewMediaService(appcontent.MediaDeps{
		UnitOfWork: p.h.UnitOfWork, Repository: p.h.Media, Blobs: p.blobs, Processor: testkit.FakeMediaProcessor{},
		Outbox: p.outbox, Jobs: p.jobs, Clock: p.clock, IDs: p.ids, Limits: media.Limits{MaxBytes: 1 << 20},
		Referrers: []appcontent.MediaReferrer{p.referrers}, Proxy: proxy,
	})
}

// record records a remote media file through the probe environment's service.
func (p *probeEnv) record(t *testing.T, in appcontent.RemoteMediaInput) content.RemoteMedia {
	t.Helper()
	if in.OwnerAccountID == "" {
		in.OwnerAccountID = mediaOwner
	}
	var m content.RemoteMedia
	err := p.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		var err error
		m, err = p.service.RecordRemoteMedia(t.Context(), tx, in)
		return err
	})
	if err != nil {
		t.Fatalf("RecordRemoteMedia(%s): %v", in.RemoteURL, err)
	}
	return m
}

// image records an attachment image at u, declared as a PNG.
func (p *probeEnv) image(t *testing.T, u string) content.RemoteMedia {
	t.Helper()
	return p.record(t, appcontent.RemoteMediaInput{RemoteURL: u, DeclaredContentType: "image/png", DeclaredMediaType: content.MediaTypeImage})
}

func (p *probeEnv) find(t *testing.T, id string) content.RemoteMedia {
	t.Helper()
	m, err := p.h.Media.FindRemoteMedia(t.Context(), id)
	if err != nil {
		t.Fatalf("FindRemoteMedia(%s): %v", id, err)
	}
	return m
}

// probes returns the media IDs of the probe jobs enqueued since the last call, and fails on any
// other job.
func (p *probeEnv) probes(t *testing.T) []string {
	t.Helper()
	var ids []string
	for _, j := range p.outbox.Take() {
		if j.Type != appcontent.JobProbeRemoteImage {
			t.Errorf("enqueued %s, want only %s", j.Type, appcontent.JobProbeRemoteImage)
			continue
		}
		var payload struct {
			MediaID string `json:"media_id"`
		}
		if err := json.Unmarshal(j.Payload, &payload); err != nil || payload.MediaID == "" {
			t.Errorf("payload %s, %v; want {\"media_id\": ...}", j.Payload, err)
		}
		ids = append(ids, payload.MediaID)
	}
	return ids
}

// run runs the probe job of a media file through the registered handler.
func (p *probeEnv) run(t *testing.T, mediaID string) queue.Result {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"media_id": mediaID})
	if err != nil {
		t.Fatal(err)
	}
	j, err := queue.NewJob{Type: appcontent.JobProbeRemoteImage, Payload: payload}.Build(p.ids.NewID(), p.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	j.Attempt = 1
	return p.handler(t.Context(), j)
}

// mediaProbesRemoteImages checks that a remote attachment image recorded without a blurhash gets a
// probe job in the transaction that records it, and that the job reads the image through the
// proxy and stores its blurhash, with its width and height only when they were undeclared.
func mediaProbesRemoteImages(t *testing.T, e *mediaEnv) {
	p := newProbeEnv(t, e)

	bare := p.image(t, probePNG)
	if got := p.probes(t); len(got) != 1 || got[0] != bare.MediaID {
		t.Fatalf("probe jobs of an image without a blurhash = %v, want [%s]", got, bare.MediaID)
	}
	if res := p.run(t, bare.MediaID); !res.IsDone() {
		t.Fatalf("probe job = %+v, want Done", res)
	}
	got := p.find(t, bare.MediaID)
	if got.Blurhash == "" || got.Width != 4 || got.Height != 3 {
		t.Errorf("probed image = %+v, want a blurhash and the image's 4 × 3", got)
	}
	if n := p.net.count(probePNG); n != 1 {
		t.Errorf("the probe fetched the image %d times, want 1", n)
	}
	// A second run, as a redelivered job, fetches nothing and keeps what the first stored.
	if res := p.run(t, bare.MediaID); !res.IsDone() {
		t.Errorf("probe job again = %+v, want Done", res)
	}
	if again := p.find(t, bare.MediaID); again.Blurhash != got.Blurhash || p.net.count(probePNG) != 1 {
		t.Errorf("probe again = %+v after %d fetches, want %q kept and no fetch", again, p.net.count(probePNG), got.Blurhash)
	}

	sized := p.record(t, appcontent.RemoteMediaInput{
		RemoteURL: probePNG + "?sized", DeclaredContentType: "image/png", DeclaredMediaType: content.MediaTypeImage, Width: 640, Height: 480,
	})
	if got := p.probes(t); len(got) != 1 || got[0] != sized.MediaID {
		t.Fatalf("probe jobs of a sized image without a blurhash = %v, want [%s]", got, sized.MediaID)
	}
	if err := p.service.ProbeRemoteImage(t.Context(), sized.MediaID); err != nil {
		t.Fatalf("ProbeRemoteImage: %v", err)
	}
	if got := p.find(t, sized.MediaID); got.Blurhash == "" || got.Width != 640 || got.Height != 480 {
		t.Errorf("probed sized image = %+v, want a blurhash and the declared 640 × 480", got)
	}
}

// mediaProbesEditedRemoteImages checks the edit of a remote post: recording again an image that
// still has no blurhash enqueues its probe again, and one that has one since enqueues nothing.
func mediaProbesEditedRemoteImages(t *testing.T, e *mediaEnv) {
	p := newProbeEnv(t, e)
	first := p.image(t, probePNG)
	p.probes(t)

	if again := p.image(t, probePNG); again.MediaID != first.MediaID {
		t.Fatalf("recording again = %s, want the file %s", again.MediaID, first.MediaID)
	}
	if got := p.probes(t); len(got) != 1 || got[0] != first.MediaID {
		t.Errorf("probe jobs of the edit = %v, want [%s]", got, first.MediaID)
	}
	if err := p.service.ProbeRemoteImage(t.Context(), first.MediaID); err != nil {
		t.Fatalf("ProbeRemoteImage: %v", err)
	}
	p.image(t, probePNG)
	if got := p.probes(t); len(got) != 0 {
		t.Errorf("probe jobs of an edit after the probe = %v, want none", got)
	}
}

// mediaKeepsDeclaredBlurhashes checks that a remote image with a declared blurhash keeps it and is
// never fetched, and that only attachment images are probed: no job is enqueued for an avatar, a
// video, or a file of no declared type, and the probe of the video and the undeclared file leaves
// each as it is.
func mediaKeepsDeclaredBlurhashes(t *testing.T, e *mediaEnv) {
	p := newProbeEnv(t, e)
	declared := p.record(t, appcontent.RemoteMediaInput{
		RemoteURL: probePNG, DeclaredContentType: "image/png", DeclaredMediaType: content.MediaTypeImage, Blurhash: probeBlurred,
	})
	p.record(t, appcontent.RemoteMediaInput{RemoteURL: probeAvatar, DeclaredMediaType: content.MediaTypeImage, Purpose: content.PurposeAvatar})
	others := []content.RemoteMedia{
		declared,
		p.record(t, appcontent.RemoteMediaInput{RemoteURL: probeVideo, DeclaredContentType: "video/mp4", DeclaredMediaType: content.MediaTypeVideo}),
		p.record(t, appcontent.RemoteMediaInput{RemoteURL: probeUnknown}),
	}
	if got := p.probes(t); len(got) != 0 {
		t.Errorf("probe jobs = %v, want none for a declared blurhash, an avatar, a video, or an undeclared file", got)
	}
	// The probe of a file with a blurhash, or of one not declared an image, leaves it as it is.
	for _, m := range others {
		if err := p.service.ProbeRemoteImage(t.Context(), m.MediaID); err != nil {
			t.Errorf("ProbeRemoteImage(%s) = %v, want nil", m.RemoteURL, err)
		}
		if got := p.find(t, m.MediaID); got.Blurhash != m.Blurhash || got.Width != m.Width || got.Height != m.Height {
			t.Errorf("after the probe %s = %+v, want it unchanged %+v", m.RemoteURL, got, m)
		}
	}
	if got := p.find(t, declared.MediaID).Blurhash; got != probeBlurred {
		t.Errorf("declared blurhash = %q, want %q", got, probeBlurred)
	}
	if n := p.net.total(); n != 0 {
		t.Errorf("the probes made %d fetches, want none", n)
	}
}

// mediaProbeLeavesFailures checks the fetches that fail: a refused fetch (404) and an image the
// processor rejects leave the file without a blurhash with a nil error and a done job; an
// unreachable server and a 5xx fail with ErrProxyUpstream and a job to retry; a gone file and a
// service without a proxy do nothing.
func mediaProbeLeavesFailures(t *testing.T, e *mediaEnv) {
	p := newProbeEnv(t, e)
	for _, u := range []string{probeMissing, probeCorrupt} {
		m := p.image(t, u)
		if err := p.service.ProbeRemoteImage(t.Context(), m.MediaID); err != nil {
			t.Errorf("ProbeRemoteImage(%s) = %v, want nil", u, err)
		}
		if res := p.run(t, m.MediaID); !res.IsDone() {
			t.Errorf("probe job of %s = %+v, want Done", u, res)
		}
		if got := p.find(t, m.MediaID); got.Blurhash != "" || got.Width != 0 || got.Height != 0 {
			t.Errorf("after a refused probe %s = %+v, want no blurhash and no size", u, got)
		}
		if p.net.count(u) == 0 {
			t.Errorf("%s was not fetched", u)
		}
	}
	for _, u := range []string{probeDown, probeOffline} {
		m := p.image(t, u)
		if err := p.service.ProbeRemoteImage(t.Context(), m.MediaID); !errors.Is(err, appcontent.ErrProxyUpstream) {
			t.Errorf("ProbeRemoteImage(%s) = %v, want ErrProxyUpstream", u, err)
		}
		if res := p.run(t, m.MediaID); res.IsDone() || res.IsFail() {
			t.Errorf("probe job of %s = %+v, want one to retry", u, res)
		}
		if got := p.find(t, m.MediaID); got.Blurhash != "" {
			t.Errorf("after a failed probe %s = %+v, want no blurhash", u, got)
		}
	}
	if err := p.service.ProbeRemoteImage(t.Context(), "0192f0c1-0000-7000-8000-00000000dead"); err != nil {
		t.Errorf("ProbeRemoteImage(a gone file) = %v, want nil", err)
	}
	if res := p.run(t, "0192f0c1-0000-7000-8000-00000000dead"); !res.IsDone() {
		t.Errorf("probe job of a gone file = %+v, want Done", res)
	}

	unproxied := p.image(t, probePNG)
	before := p.net.total()
	if err := p.serviceWith(nil).ProbeRemoteImage(t.Context(), unproxied.MediaID); err != nil {
		t.Errorf("ProbeRemoteImage without a proxy = %v, want nil", err)
	}
	if got := p.find(t, unproxied.MediaID); got.Blurhash != "" || p.net.total() != before {
		t.Errorf("without a proxy = %+v after %d fetches, want no blurhash and no fetch", got, p.net.total()-before)
	}
}

// mediaRecordsRemotePosters checks the still that a remote video, gifv, or audio file declares:
// it is recorded as a remote image of the same owner, which the file's PosterMediaID points to,
// with no probe job; a file without one, and an image that declares one, have none.
func mediaRecordsRemotePosters(t *testing.T, e *mediaEnv) {
	p := newProbeEnv(t, e)
	for _, kind := range []content.MediaType{content.MediaTypeVideo, content.MediaTypeGIFV, content.MediaTypeAudio} {
		u := "https://remote.example/files/" + string(kind)
		m := p.record(t, appcontent.RemoteMediaInput{
			RemoteURL: u, DeclaredMediaType: kind, PosterURL: u + "-poster.png", PosterContentType: "image/png",
		})
		if m.PosterMediaID == "" || m.PosterMediaID == m.MediaID {
			t.Errorf("%s with a poster = %+v, want a poster of its own", kind, m)
			continue
		}
		if got := p.find(t, m.MediaID); got.PosterMediaID != m.PosterMediaID {
			t.Errorf("stored %s = %+v, want the poster %s", kind, got, m.PosterMediaID)
		}
		poster := p.find(t, m.PosterMediaID)
		if poster.RemoteURL != u+"-poster.png" || poster.OwnerAccountID != mediaOwner || poster.DeclaredMediaType != content.MediaTypeImage ||
			poster.DeclaredContentType != "image/png" || poster.PosterMediaID != "" {
			t.Errorf("poster of %s = %+v, want a remote PNG image of the owner", kind, poster)
		}
	}
	plain := p.record(t, appcontent.RemoteMediaInput{RemoteURL: probeVideo, DeclaredContentType: "video/mp4", DeclaredMediaType: content.MediaTypeVideo})
	if plain.PosterMediaID != "" || p.find(t, plain.MediaID).PosterMediaID != "" {
		t.Errorf("video without a poster = %+v, want none", plain)
	}
	image := p.record(t, appcontent.RemoteMediaInput{
		RemoteURL: probePNG, DeclaredMediaType: content.MediaTypeImage, Blurhash: probeBlurred, PosterURL: probePoster, PosterContentType: "image/png",
	})
	if image.PosterMediaID != "" {
		t.Errorf("image with a poster = %+v, want the poster ignored", image)
	}
	if got := p.probes(t); len(got) != 0 {
		t.Errorf("probe jobs = %v, want none for posters", got)
	}
}

// mediaRepoRemoteProbe checks SetRemoteMediaProbe, which writes the blurhash and size read from a
// remote image only while the file has no blurhash, and the poster of a remote video, which the
// repository keeps as the ID of another remote media file.
func mediaRepoRemoteProbe(t *testing.T, r *mediaRepo) {
	ctx := t.Context()
	owner := r.id()
	insert := func(rm content.RemoteMedia) content.RemoteMedia {
		t.Helper()
		r.se.Clock.Advance(time.Second)
		rm.MediaID, rm.OwnerAccountID = r.id(), owner
		if rm.Purpose == "" {
			rm.Purpose = content.PurposeAttachment
		}
		m := content.MediaFile{ID: rm.MediaID, OwnerAccountID: owner, Origin: content.MediaOriginRemote, CreatedAt: r.se.Clock.Now()}
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			if err := r.repo.InsertMediaFile(ctx, tx, m); err != nil {
				return err
			}
			ok, err := r.repo.InsertRemoteMedia(ctx, tx, rm)
			if err == nil && !ok {
				t.Errorf("InsertRemoteMedia(%s) = false, want true", rm.RemoteURL)
			}
			return err
		})
		return rm
	}
	set := func(id, blurhash string, w, h int) bool {
		t.Helper()
		var ok bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
			ok, err = r.repo.SetRemoteMediaProbe(ctx, tx, id, blurhash, w, h)
			return err
		})
		return ok
	}
	find := func(id string) content.RemoteMedia {
		t.Helper()
		m, err := r.repo.FindRemoteMedia(ctx, id)
		if err != nil {
			t.Fatalf("FindRemoteMedia(%s): %v", id, err)
		}
		return m
	}

	bare := insert(content.RemoteMedia{RemoteURL: "https://remote.example/a.png", DeclaredMediaType: content.MediaTypeImage})
	if !set(bare.MediaID, "LEHV6nWB2yk8", 4, 3) {
		t.Error("SetRemoteMediaProbe(no blurhash) = false, want true")
	}
	want := bare
	want.Blurhash, want.Width, want.Height = "LEHV6nWB2yk8", 4, 3
	if got := find(bare.MediaID); !reflect.DeepEqual(got, want) {
		t.Errorf("after SetRemoteMediaProbe = %+v, want %+v", got, want)
	}
	if set(bare.MediaID, "UOTHER", 8, 6) {
		t.Error("SetRemoteMediaProbe(a probed file) = true, want false")
	}
	if got := find(bare.MediaID); !reflect.DeepEqual(got, want) {
		t.Errorf("after a second SetRemoteMediaProbe = %+v, want it unchanged %+v", got, want)
	}

	declared := insert(content.RemoteMedia{
		RemoteURL: "https://remote.example/b.png", DeclaredMediaType: content.MediaTypeImage, Blurhash: "LDECLARED", Width: 640, Height: 480,
	})
	if set(declared.MediaID, "UOTHER", 4, 3) {
		t.Error("SetRemoteMediaProbe(a declared blurhash) = true, want false")
	}
	if got := find(declared.MediaID); !reflect.DeepEqual(got, declared) {
		t.Errorf("declared = %+v, want it unchanged %+v", got, declared)
	}
	if set(r.id(), "UOTHER", 4, 3) {
		t.Error("SetRemoteMediaProbe(a gone file) = true, want false")
	}

	poster := insert(content.RemoteMedia{RemoteURL: "https://remote.example/p.png", DeclaredContentType: "image/png", DeclaredMediaType: content.MediaTypeImage})
	video := insert(content.RemoteMedia{
		RemoteURL: "https://remote.example/v.mp4", DeclaredContentType: "video/mp4", DeclaredMediaType: content.MediaTypeVideo, PosterMediaID: poster.MediaID,
	})
	if got := find(video.MediaID); !reflect.DeepEqual(got, video) {
		t.Errorf("FindRemoteMedia(a video with a poster) = %+v, want %+v", got, video)
	}
	got, err := r.repo.ListRemoteMedia(ctx, []string{video.MediaID, poster.MediaID})
	if want := []content.RemoteMedia{poster, video}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ListRemoteMedia = %+v, %v; want %+v", got, err, want)
	}
}
