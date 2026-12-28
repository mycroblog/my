// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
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

// Remote URLs of the prefetch tests that probeNet does not answer by itself.
const (
	prefetchSlow     = "https://remote.example/files/slow-"        // waits for prefetchNet.gate
	prefetchTimeout  = "https://remote.example/files/timeout.png"  // no answer within the deadline
	prefetchCutShort = "https://remote.example/files/cutshort.png" // a body not sent within the deadline
)

// prefetchNet is a probeNet that records how long each request may still take by its context (0
// for no deadline), and that holds the requests of the URLs under prefetchSlow until gate is
// closed, sending their URLs on entered.
type prefetchNet struct {
	probeNet
	boundsMu sync.Mutex
	bounds   map[string]time.Duration
	entered  chan string
	gate     chan struct{}
	down     atomic.Bool // every request is answered with 503
}

func (n *prefetchNet) Do(ctx context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	n.boundsMu.Lock()
	n.bounds[req.URL] = timeLeft(ctx)
	n.boundsMu.Unlock()
	res, err := n.probeNet.Do(ctx, req)
	switch {
	case n.down.Load():
		return &kernel.HTTPResponse{StatusCode: http.StatusServiceUnavailable, Header: http.Header{}, URL: req.URL, Body: http.NoBody}, nil
	case strings.HasPrefix(req.URL, prefetchSlow):
		n.entered <- req.URL
		select {
		case <-n.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	case req.URL == prefetchTimeout:
		return nil, context.DeadlineExceeded
	case req.URL == prefetchCutShort:
		body := io.MultiReader(bytes.NewReader(n.png[:len(n.png)/2]), failingReader{context.DeadlineExceeded})
		return &kernel.HTTPResponse{StatusCode: http.StatusOK, Header: http.Header{}, URL: req.URL, Body: io.NopCloser(body)}, nil
	}
	return res, err
}

func (n *prefetchNet) bound(u string) time.Duration {
	n.boundsMu.Lock()
	defer n.boundsMu.Unlock()
	return n.bounds[u]
}

// timeLeft returns the time until the deadline of ctx, 0 for none.
func timeLeft(ctx context.Context) time.Duration {
	if d, ok := ctx.Deadline(); ok {
		return time.Until(d)
	}
	return 0
}

// boundWatch records the shortest time that a call other than the fetch had left by its context.
type boundWatch struct {
	mu    sync.Mutex
	calls int
	min   time.Duration
}

func (b *boundWatch) see(ctx context.Context) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls++
	if left := timeLeft(ctx); left != 0 && (b.min == 0 || left < b.min) {
		b.min = left
	}
}

// watchedPreviews is a FakeMediaProcessor whose previews are seen by a boundWatch.
type watchedPreviews struct {
	testkit.FakeMediaProcessor
	watch *boundWatch
}

func (p watchedPreviews) Preview(ctx context.Context, data []byte, l media.Limits, s media.Sizes, r media.Request) (media.Variant, error) {
	p.watch.see(ctx)
	return p.FakeMediaProcessor.Preview(ctx, data, l, s, r)
}

// watchedBlobs is a blob store whose writes are seen by a boundWatch.
type watchedBlobs struct {
	blob.Store
	watch *boundWatch
}

func (b watchedBlobs) Put(ctx context.Context, key string, r io.Reader, opts blob.PutOptions) (blob.Info, error) {
	b.watch.see(ctx)
	return b.Store.Put(ctx, key, r, opts)
}

// prefetchEnv is a media service with an outbox and a caching media proxy on prefetchNet, whose
// policy starts as all.
type prefetchEnv struct {
	*cacheEnv
	net             *prefetchNet
	outbox          *testkit.RecordingOutbox
	proxy           *appcontent.MediaProxy
	service         *appcontent.MediaService
	handler         queue.Handler
	jobHandlers     *queue.JobHandlerRegistry
	previews, blobs *boundWatch
}

// newPrefetchEnv returns a prefetchEnv whose copies go to store, the environment's blob storage
// when nil. Its proxy remembers no failures.
func newPrefetchEnv(t *testing.T, e *mediaEnv, store blob.Store) *prefetchEnv {
	t.Helper()
	return newPrefetchEnvWith(t, e, store, nil)
}

// newPrefetchEnvWith is newPrefetchEnv with a proxy that remembers the failures in kv.
func newPrefetchEnvWith(t *testing.T, e *mediaEnv, store blob.Store, kv kernel.KeyValueStore) *prefetchEnv {
	t.Helper()
	if store == nil {
		store = e.blobs
	}
	p := &prefetchEnv{
		cacheEnv: newCacheEnv(t, e, 0), outbox: &testkit.RecordingOutbox{}, previews: &boundWatch{}, blobs: &boundWatch{},
		net: &prefetchNet{
			probeNet: probeNet{png: testkit.FixturePNG(4, 3, false), hits: map[string]int{}},
			bounds:   map[string]time.Duration{}, entered: make(chan string, 16), gate: make(chan struct{}),
		},
	}
	proxy, err := appcontent.NewMediaProxy(appcontent.ProxyDeps{
		Repository: e.h.Media, HTTP: p.net, Accounts: remoteDomains{}, Policy: noMediaRejects{},
		Settings: func(context.Context) (appcontent.ProxySettings, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			return p.settings, nil
		},
		UnitOfWork: e.h.UnitOfWork, Blobs: watchedBlobs{store, p.blobs}, Clock: e.clock, KV: kv, Outbox: p.outbox, ProfileImages: e.referrers,
		Keys: [][]byte{bytes.Repeat([]byte("k"), 32)}, BaseURL: "https://social.example",
		Processor: watchedPreviews{watch: p.previews},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proxy.Close(context.Background()) })
	p.proxy = proxy
	p.service = appcontent.NewMediaService(appcontent.MediaDeps{
		UnitOfWork: e.h.UnitOfWork, Repository: e.h.Media, Blobs: e.blobs, Processor: testkit.FakeMediaProcessor{},
		Outbox: p.outbox, Jobs: e.jobs, Clock: e.clock, IDs: e.ids, Limits: media.Limits{MaxBytes: 1 << 20},
		Referrers: []appcontent.MediaReferrer{e.referrers}, Proxy: proxy,
	})
	reg := &queue.JobHandlerRegistry{}
	p.service.RegisterJobs(reg, queue.NewScheduler(nil, e.clock, nil))
	h, _, ok := reg.Lookup(appcontent.JobPrefetchRemoteImage)
	if !ok {
		t.Fatalf("RegisterJobs registers no handler of %s", appcontent.JobPrefetchRemoteImage)
	}
	p.handler, p.jobHandlers = h, reg
	return p
}

// image records an attachment image at u with blurhash, "" for none.
func (p *prefetchEnv) image(t *testing.T, u, blurhash string) content.RemoteMedia {
	t.Helper()
	return p.imageOf(t, mediaOwner, u, blurhash)
}

// imageOf is image for another owner, whose file at u is another media file.
func (p *prefetchEnv) imageOf(t *testing.T, owner, u, blurhash string) content.RemoteMedia {
	t.Helper()
	return p.recordAs(t, appcontent.RemoteMediaInput{
		OwnerAccountID: owner, RemoteURL: u, DeclaredContentType: "image/png", DeclaredMediaType: content.MediaTypeImage, Blurhash: blurhash,
	})
}

func (p *prefetchEnv) recordAs(t *testing.T, in appcontent.RemoteMediaInput) content.RemoteMedia {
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

// job builds the run number attempt of the prefetch job of a media file.
func (p *prefetchEnv) job(t *testing.T, mediaID string, attempt int) queue.Job {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"media_id": mediaID})
	if err != nil {
		t.Fatal(err)
	}
	j, err := queue.NewJob{Type: appcontent.JobPrefetchRemoteImage, Payload: payload}.Build(p.ids.NewID(), p.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	j.Attempt = attempt
	return j
}

// checkKept checks whether the file of m and its small variant have a cache entry with a blob,
// without waiting for writes after responses (MediaProxy.Flush).
func (p *prefetchEnv) checkKept(t *testing.T, when string, m content.RemoteMedia, want bool) {
	t.Helper()
	for _, k := range []string{m.RemoteURL, smallKey(m)} {
		entry, ok := p.entry(t, k)
		if ok != want || ok && len(p.mediaEnv.blobs.Bytes(entry.BlobKey)) == 0 {
			t.Errorf("%s, cache entry %s = %+v, %v; want %v", when, k, entry, ok, want)
		}
	}
}

// mediaPrefetchesRemoteImages checks that the prefetch records the small variant and the file
// before it returns, that the first requests for both then reach no remote server, that one fetch
// also reads a missing blurhash, and that an unexpired copy is not fetched again.
func mediaPrefetchesRemoteImages(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnv(t, e, nil)
	for name, blurhash := range map[string]string{"declared": probeBlurred, "without a blurhash": ""} {
		t.Run(name, func(t *testing.T) {
			m := p.image(t, probePNG+"?"+strings.ReplaceAll(name, " ", "-"), blurhash)
			if err := p.service.PrefetchRemoteImage(t.Context(), m.MediaID); err != nil {
				t.Fatalf("PrefetchRemoteImage: %v", err)
			}
			p.checkKept(t, "after the prefetch", m, true)
			for _, v := range []appcontent.ProxyVariant{appcontent.ProxySmall, appcontent.ProxyFull} {
				if _, _, err := serveRemote(t, p.proxy, m, v); err != nil {
					t.Errorf("Open(%s) = %v", v, err)
				}
			}
			got, err := p.h.Media.FindRemoteMedia(t.Context(), m.MediaID)
			if err != nil || got.Blurhash == "" || blurhash != "" && got.Blurhash != blurhash {
				t.Errorf("after the prefetch = %+v, %v; want a blurhash, the declared one kept", got, err)
			}
			if res := p.handler(t.Context(), p.job(t, m.MediaID, 1)); !res.IsDone() {
				t.Errorf("the job of an image with a copy = %+v, want Done", res)
			}
			if n := p.net.count(m.RemoteURL); n != 1 {
				t.Errorf("fetched %d times for the prefetch, two requests, and another job, want once", n)
			}
			// Past its expiry the image is fetched ahead again.
			p.clock.Advance(2 * time.Hour)
			if res := p.handler(t.Context(), p.job(t, m.MediaID, 1)); !res.IsDone() || p.net.count(m.RemoteURL) != 2 {
				t.Errorf("the job after the expiry = %+v with %d fetches, want Done with 2", res, p.net.count(m.RemoteURL))
			}
		})
	}
}

// mediaPrefetchesUnderThePolicy checks that the prefetch looks at the policy when it runs: none
// keeps nothing and fetches only what a missing blurhash needs, and avatars keeps the avatars alone.
func mediaPrefetchesUnderThePolicy(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnv(t, e, nil)
	avatar := p.recordAs(t, appcontent.RemoteMediaInput{
		OwnerAccountID: mediaOwner, RemoteURL: probeAvatar, DeclaredMediaType: content.MediaTypeImage, Purpose: content.PurposeAvatar,
	})
	e.referrers[avatar.MediaID] = true
	declared, bare := p.image(t, probePNG, probeBlurred), p.image(t, probePNG+"?bare", "")
	run := func(m content.RemoteMedia) {
		t.Helper()
		if res := p.handler(t.Context(), p.job(t, m.MediaID, 1)); !res.IsDone() {
			t.Errorf("prefetch of %s = %+v, want Done", m.RemoteURL, res)
		}
	}

	p.set(appcontent.RemoteMediaCacheNone, time.Hour)
	for _, m := range []content.RemoteMedia{avatar, declared, bare} {
		run(m)
		p.checkKept(t, "under none", m, false)
	}
	if a, d, b := p.net.count(avatar.RemoteURL), p.net.count(declared.RemoteURL), p.net.count(bare.RemoteURL); a != 0 || d != 0 || b != 1 {
		t.Errorf("none fetched the avatar %d, the declared image %d, and the one without a blurhash %d times; want 0, 0, 1", a, d, b)
	}
	if got, err := p.h.Media.FindRemoteMedia(t.Context(), bare.MediaID); err != nil || got.Blurhash == "" {
		t.Errorf("the image without a blurhash under none = %+v, %v; want one read", got, err)
	}

	p.set(appcontent.RemoteMediaCacheAvatars, time.Hour)
	run(avatar)
	run(declared)
	p.checkKept(t, "under avatars", declared, false)
	if a, d := p.net.count(avatar.RemoteURL), p.net.count(declared.RemoteURL); a != 1 || d != 0 {
		t.Errorf("avatars fetched the avatar %d and the attachment %d times, want 1 and 0", a, d)
	}
	if _, _, err := serveRemote(t, p.proxy, avatar, appcontent.ProxySmall); err != nil || p.net.count(avatar.RemoteURL) != 1 {
		t.Errorf("the avatar after its prefetch: %v after %d fetches, want the copy", err, p.net.count(avatar.RemoteURL))
	}
}

// mediaEndsFailedPrefetches checks the outcomes of a file that cannot be had: a refused or
// rejected one, and a gone media file, are done at once; a server that does not answer is retried
// and done at the last run, also for an image that still lacks a blurhash.
func mediaEndsFailedPrefetches(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnv(t, e, nil)
	for _, u := range []string{probeMissing, probeCorrupt} {
		for _, blurhash := range []string{probeBlurred, ""} {
			m := p.imageOf(t, p.ids.NewID(), u, blurhash)
			if err := p.service.PrefetchRemoteImage(t.Context(), m.MediaID); err != nil {
				t.Errorf("PrefetchRemoteImage(%s) = %v, want nil", m.RemoteURL, err)
			}
			if res := p.handler(t.Context(), p.job(t, m.MediaID, 1)); !res.IsDone() {
				t.Errorf("prefetch of %s = %+v, want Done", m.RemoteURL, res)
			}
			if _, ok := p.entry(t, smallKey(m)); ok || p.net.count(u) == 0 {
				t.Errorf("%s: small copy kept %v after %d fetches, want none after a try", u, ok, p.net.count(u))
			}
		}
	}
	const gone = "0192f0c1-0000-7000-8000-00000000dead"
	if res := p.handler(t.Context(), p.job(t, gone, 1)); !res.IsDone() {
		t.Errorf("prefetch of a gone file = %+v, want Done", res)
	}

	for _, u := range []string{probeDown, probeOffline, prefetchTimeout, prefetchCutShort} {
		m := p.image(t, u, probeBlurred)
		if err := p.service.PrefetchRemoteImage(t.Context(), m.MediaID); !errors.Is(err, appcontent.ErrProxyUpstream) {
			t.Errorf("PrefetchRemoteImage(%s) = %v, want ErrProxyUpstream", u, err)
		}
		for attempt := 1; attempt < appcontent.RemoteImagePrefetchAttempts; attempt++ {
			if res := p.handler(t.Context(), p.job(t, m.MediaID, attempt)); !res.IsRetry() {
				t.Errorf("run %d of the prefetch of %s = %+v, want Retry", attempt, u, res)
			}
		}
		if res := p.handler(t.Context(), p.job(t, m.MediaID, appcontent.RemoteImagePrefetchAttempts)); !res.IsDone() {
			t.Errorf("the last run of the prefetch of %s = %+v, want Done", u, res)
		}
		p.checkKept(t, "after the failed prefetches", m, false)
	}

	bare := p.imageOf(t, p.ids.NewID(), probeDown, "")
	for attempt := 1; attempt <= appcontent.RemoteImagePrefetchAttempts; attempt++ {
		last := attempt == appcontent.RemoteImagePrefetchAttempts
		if res := p.handler(t.Context(), p.job(t, bare.MediaID, attempt)); res.IsRetry() == last || res.IsDone() != last {
			t.Errorf("run %d of an image without a blurhash = %+v, want Done only at the last", attempt, res)
		}
	}
}

// mediaRetriesPrefetchesNotKept checks that a copy that cannot be written is an error of this
// server: the prefetch is retried by the default policy, past the runs of a remote failure.
func mediaRetriesPrefetchesNotKept(t *testing.T, e *mediaEnv) {
	store := &flakyBlobs{Store: e.blobs, putFails: func(k string) bool { return strings.HasPrefix(k, "remote/") }}
	p := newPrefetchEnv(t, e, store)
	m := p.image(t, probePNG, probeBlurred)
	if err := p.service.PrefetchRemoteImage(t.Context(), m.MediaID); err == nil || errors.Is(err, appcontent.ErrProxyUpstream) {
		t.Errorf("PrefetchRemoteImage with a failing blob store = %v, want an error that is not ErrProxyUpstream", err)
	}
	for attempt := 1; attempt <= appcontent.RemoteImagePrefetchAttempts+1; attempt++ {
		if res := p.handler(t.Context(), p.job(t, m.MediaID, attempt)); !res.IsRetry() {
			t.Errorf("run %d with a failing blob store = %+v, want Retry", attempt, res)
		}
	}
	p.checkKept(t, "after the failed writes", m, false)
}

// mediaBoundsPrefetchFetches checks that the context of a prefetch's request ends within
// RemoteImagePrefetchTimeout, with and without a blurhash to read, while the preview, the writes of
// the copies, and the probe have no such bound.
func mediaBoundsPrefetchFetches(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnv(t, e, nil)
	for _, blurhash := range []string{probeBlurred, ""} {
		m := p.image(t, probePNG+"?prefetch"+blurhash, blurhash)
		if err := p.service.PrefetchRemoteImage(t.Context(), m.MediaID); err != nil {
			t.Fatalf("PrefetchRemoteImage: %v", err)
		}
		if left := p.net.bound(m.RemoteURL); left <= 0 || left > appcontent.RemoteImagePrefetchTimeout {
			t.Errorf("the prefetch's request (blurhash %q) may take %v, want at most %v", blurhash, left, appcontent.RemoteImagePrefetchTimeout)
		}
	}
	for name, w := range map[string]*boundWatch{"preview": p.previews, "blob writes": p.blobs} {
		if w.calls == 0 || w.min != 0 && w.min <= appcontent.RemoteImagePrefetchTimeout {
			t.Errorf("the %s of the prefetches: %d calls, the shortest bound %v; want some, not under the bound of the fetch", name, w.calls, w.min)
		}
	}

	probed := p.image(t, probePNG+"?probed", "")
	if err := p.service.ProbeRemoteImage(t.Context(), probed.MediaID); err != nil {
		t.Fatalf("ProbeRemoteImage: %v", err)
	}
	if _, ok := p.entry(t, probed.RemoteURL); !ok {
		t.Error("the probe returned before its copy was recorded")
	}
	if left := p.net.bound(probed.RemoteURL); p.net.count(probed.RemoteURL) != 1 || left != 0 && left <= appcontent.RemoteImagePrefetchTimeout {
		t.Errorf("the probe: %d requests with a bound of %v, want one not under the bound of a prefetch", p.net.count(probed.RemoteURL), left)
	}
}

// mediaBoundsReaderFetches checks that a reader's request for an image waits for the remote server
// at most ReaderImageTimeout when the response needs the whole file, that a file only relayed and a
// video have no such bound, and that a server too slow is an upstream error.
func mediaBoundsReaderFetches(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnv(t, e, nil)
	video := p.recordAs(t, appcontent.RemoteMediaInput{
		OwnerAccountID: mediaOwner, RemoteURL: probePNG + "?video", DeclaredContentType: "video/mp4", DeclaredMediaType: content.MediaTypeVideo,
	})
	for _, tc := range []struct {
		name    string
		m       content.RemoteMedia
		variant appcontent.ProxyVariant
		policy  appcontent.RemoteMediaPolicy
		bounded bool
	}{
		{"small, kept", p.image(t, probePNG+"?small", probeBlurred), appcontent.ProxySmall, appcontent.RemoteMediaCacheAll, true},
		{"full, kept", p.image(t, probePNG+"?full", probeBlurred), appcontent.ProxyFull, appcontent.RemoteMediaCacheAll, true},
		{"small, not kept", p.image(t, probePNG+"?small-relayed", probeBlurred), appcontent.ProxySmall, appcontent.RemoteMediaCacheNone, true},
		{"full, relayed", p.image(t, probePNG+"?full-relayed", probeBlurred), appcontent.ProxyFull, appcontent.RemoteMediaCacheNone, false},
		{"video", video, appcontent.ProxyFull, appcontent.RemoteMediaCacheAll, false},
	} {
		p.set(tc.policy, time.Hour)
		// The file of the video is an image: only its request matters here.
		if _, _, err := serveRemote(t, p.proxy, tc.m, tc.variant); err != nil && tc.name != "video" {
			t.Errorf("%s: Open = %v", tc.name, err)
		}
		left := p.net.bound(tc.m.RemoteURL)
		if bounded := left > 0 && left <= appcontent.ReaderImageTimeout; p.net.count(tc.m.RemoteURL) != 1 || bounded != tc.bounded {
			t.Errorf("%s: %d requests with a bound of %v, want one, bounded %v", tc.name, p.net.count(tc.m.RemoteURL), left, tc.bounded)
		}
	}
	p.flush(t, p.proxy)
	p.set(appcontent.RemoteMediaCacheAll, time.Hour)
	for _, u := range []string{prefetchTimeout, prefetchCutShort} {
		for _, v := range []appcontent.ProxyVariant{appcontent.ProxySmall, appcontent.ProxyFull} {
			if _, _, err := serveRemote(t, p.proxy, p.image(t, u, probeBlurred), v); !errors.Is(err, appcontent.ErrProxyUpstream) {
				t.Errorf("Open(%s) of %s = %v, want ErrProxyUpstream", v, u, err)
			}
		}
	}
}

// mediaServesExpiredCopies checks that a reader of a small variant that has expired gets it without
// waiting for the remote server, for a short time, while a job fetches it again; and that one too
// old, one the job would not fetch, and the job itself fetch the file.
func mediaServesExpiredCopies(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnv(t, e, nil)
	p.set(appcontent.RemoteMediaCacheAll, 24*time.Hour)
	m := p.image(t, probePNG+"?expired", probeBlurred)
	card := p.recordAs(t, appcontent.RemoteMediaInput{OwnerAccountID: mediaOwner, RemoteURL: probePNG + "?undeclared", Blurhash: probeBlurred})
	open := func(when string, m content.RemoteMedia, fetches, jobs int, maxAge time.Duration) {
		t.Helper()
		p.outbox.Jobs = nil
		pm, body, err := serveRemote(t, p.proxy, m, appcontent.ProxySmall)
		if err != nil || len(body) == 0 || pm.MaxAge != maxAge {
			t.Fatalf("%s: Open = %+v, %v; want the image with a max-age of %v", when, pm, err, maxAge)
		}
		p.flush(t, p.proxy)
		if n := p.net.count(m.RemoteURL); n != fetches || len(p.outbox.Jobs) != jobs {
			t.Errorf("%s: %d fetches in all and %d jobs, want %d and %d", when, n, len(p.outbox.Jobs), fetches, jobs)
		}
	}
	open("first", m, 1, 0, 24*time.Hour)
	open("first, undeclared", card, 1, 0, 24*time.Hour)
	p.clock.Advance(24*time.Hour + 30*time.Minute)
	open("expired", m, 1, 1, time.Minute)
	if j := p.outbox.Jobs[0]; j.Type != appcontent.JobPrefetchRemoteImage || !strings.Contains(string(j.Payload), m.MediaID) {
		t.Errorf("the job of an expired copy = %s %s, want the prefetch of the image", j.Type, j.Payload)
	}
	open("expired, undeclared", card, 2, 0, 24*time.Hour)
	if res := p.handler(t.Context(), p.job(t, m.MediaID, 1)); !res.IsDone() || p.net.count(m.RemoteURL) != 2 {
		t.Fatalf("the job = %+v with %d fetches, want Done with 2", res, p.net.count(m.RemoteURL))
	}
	open("fetched again", m, 2, 0, 24*time.Hour)
	p.clock.Advance(27 * time.Hour)
	open("long expired", m, 3, 0, 24*time.Hour)
}

// mediaBoundsConcurrentPrefetches checks that a process runs RemoteImagePrefetchConcurrency
// prefetches at once: while slow servers hold them, another is postponed without a request, and
// it runs once they end.
func mediaBoundsConcurrentPrefetches(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnv(t, e, nil)
	release := sync.OnceFunc(func() { close(p.net.gate) })
	t.Cleanup(release)
	results := make(chan queue.Result, appcontent.RemoteImagePrefetchConcurrency)
	for i := range appcontent.RemoteImagePrefetchConcurrency {
		j := p.job(t, p.image(t, prefetchSlow+string(rune('a'+i))+".png", probeBlurred).MediaID, 1)
		go func() { results <- p.handler(t.Context(), j) }()
	}
	for range appcontent.RemoteImagePrefetchConcurrency {
		select {
		case <-p.net.entered:
		case res := <-results:
			t.Fatalf("a prefetch within the bound ended before its server answered: %+v", res)
		}
	}

	waiting := p.image(t, probePNG, probeBlurred)
	res := p.handler(t.Context(), p.job(t, waiting.MediaID, 1))
	if !res.IsPostponed() || res.After() < 5*time.Second || res.After() > 15*time.Second {
		t.Errorf("a prefetch past the bound = %+v, want it postponed by 5 to 15 s", res)
	}
	if n := p.net.count(waiting.RemoteURL); n != 0 {
		t.Errorf("the postponed prefetch fetched %d times", n)
	}

	release()
	for range appcontent.RemoteImagePrefetchConcurrency {
		if res := <-results; !res.IsDone() {
			t.Errorf("a slow prefetch = %+v, want Done once its server answers", res)
		}
	}
	if res := p.handler(t.Context(), p.job(t, waiting.MediaID, 1)); !res.IsDone() || p.net.count(waiting.RemoteURL) != 1 {
		t.Errorf("the postponed prefetch run again = %+v after %d fetches, want Done after 1", res, p.net.count(waiting.RemoteURL))
	}
}

// mediaLeavesPostAttachmentJobs checks that recording an attachment of a post enqueues no job: the
// projectors of the post's event choose its one job.
func mediaLeavesPostAttachmentJobs(t *testing.T, e *mediaEnv) {
	p := newPrefetchEnv(t, e, nil)
	in := appcontent.RemoteMediaInput{OwnerAccountID: mediaOwner, RemoteURL: probePNG, DeclaredMediaType: content.MediaTypeImage, PostAttachment: true}
	p.recordAs(t, in)
	if jobs := p.outbox.Take(); len(jobs) != 0 {
		t.Errorf("recording a post's attachment enqueued %+v, want nothing", jobs)
	}
	in.PostAttachment = false
	m := p.recordAs(t, in)
	jobs := p.outbox.Take()
	if len(jobs) != 1 || jobs[0].Type != appcontent.JobProbeRemoteImage || jobs[0].OrderingKey != "media.remote_image:"+m.MediaID {
		t.Errorf("recording another file without a blurhash enqueued %+v, want its probe, ordered with its prefetch", jobs)
	}
}
