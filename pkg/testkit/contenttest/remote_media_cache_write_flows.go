// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/blob"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/pkg/testkit"
)

// gatedBlobs is a blob store whose writes of remote copies wait: each sends its key on started,
// then stores the blob and succeeds once release is called, or, when its context ends first,
// stores the blob and fails with the context's error, as a write cut after the object was
// published does. It records the keys of the remote copies read and written.
type gatedBlobs struct {
	blob.Store
	started chan string
	gate    chan struct{}
	once    sync.Once
	mu      sync.Mutex
	puts    []string
	gets    []string
}

func newGatedBlobs(store blob.Store) *gatedBlobs {
	return &gatedBlobs{Store: store, started: make(chan string, 16), gate: make(chan struct{})}
}

func (g *gatedBlobs) release() { g.once.Do(func() { close(g.gate) }) }

func (g *gatedBlobs) Put(ctx context.Context, key string, r io.Reader, opts blob.PutOptions) (blob.Info, error) {
	if !strings.HasPrefix(key, "remote/") {
		return g.Store.Put(ctx, key, r, opts)
	}
	g.mu.Lock()
	g.puts = append(g.puts, key)
	g.mu.Unlock()
	g.started <- key
	select {
	case <-g.gate:
		return g.Store.Put(ctx, key, r, opts)
	case <-ctx.Done():
		if _, err := g.Store.Put(context.WithoutCancel(ctx), key, r, opts); err != nil {
			return blob.Info{}, err
		}
		return blob.Info{}, ctx.Err()
	}
}

func (g *gatedBlobs) Get(ctx context.Context, key string) (io.ReadCloser, blob.Info, error) {
	if strings.HasPrefix(key, "remote/") {
		g.mu.Lock()
		g.gets = append(g.gets, key)
		g.mu.Unlock()
	}
	return g.Store.Get(ctx, key)
}

// counts returns the numbers of remote copies written and read.
func (g *gatedBlobs) counts() (puts, gets int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.puts), len(g.gets)
}

// brokenNet is a kernel.HTTPClient that answers every request with the first half of body and
// then fails with err: kernel.ErrResponseTooLarge as the HTTPClient does past the purpose's
// limit, or io.ErrUnexpectedEOF for a body cut short.
type brokenNet struct {
	body []byte
	err  error
}

func (n brokenNet) Do(_ context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	body := io.MultiReader(bytes.NewReader(n.body[:len(n.body)/2]), failingReader{n.err})
	return &kernel.HTTPResponse{StatusCode: http.StatusOK, Header: http.Header{}, URL: req.URL, Body: io.NopCloser(body)}, nil
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

// serveWithin opens the variant of m through proxy in a goroutine and fails the test when the
// response does not come, so that a proxy that waits for a blocked write fails instead of
// hanging.
func serveWithin(t *testing.T, proxy *appcontent.MediaProxy, m content.RemoteMedia, variant appcontent.ProxyVariant) (*appcontent.ProxiedMedia, []byte, error) {
	t.Helper()
	type result struct {
		pm   *appcontent.ProxiedMedia
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		pm, data, err := serveRemote(t, proxy, m, variant)
		done <- result{pm, data, err}
	}()
	select {
	case r := <-done:
		return r.pm, r.data, r.err
	case <-time.After(time.Minute):
		t.Fatalf("Open(%s, %s) waits for the blob write", m.RemoteURL, variant)
		return nil, nil, nil
	}
}

// smallKey is the cache URL of the small variant of an attachment image of the environment.
func smallKey(m content.RemoteMedia) string { return m.RemoteURL + "#small-attachment-230400px" }

// mediaAnswersBeforeWritingRemoteCopies checks that the media proxy answers the first request for
// a remote file, of the file or of its small variant, while the writes of its copies to blob
// storage are blocked and without reading a copy back, and that the copies are kept once the
// writes complete.
func mediaAnswersBeforeWritingRemoteCopies(t *testing.T, e *mediaEnv) {
	c := newCacheEnv(t, e, 0)
	want, err := testkit.FakeMediaProcessor{}.Preview(t.Context(), c.data, media.Limits{}, media.Sizes{}, media.Request{Purpose: media.PurposeAttachment})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		variant appcontent.ProxyVariant
		served  []byte
		keys    func(m content.RemoteMedia) []string
	}{
		{appcontent.ProxyFull, c.data, func(m content.RemoteMedia) []string { return []string{m.RemoteURL} }},
		{appcontent.ProxySmall, want.Data, func(m content.RemoteMedia) []string { return []string{m.RemoteURL, smallKey(m)} }},
	} {
		t.Run(string(tc.variant), func(t *testing.T) {
			gated := newGatedBlobs(e.blobs)
			proxy := c.proxyWith(t, e.h.Media, gated, c.net, 0)
			t.Cleanup(gated.release)
			m := c.record(t, "https://remote.example/first-"+string(tc.variant)+".png")

			_, got, err := serveWithin(t, proxy, m, tc.variant)
			if err != nil || !bytes.Equal(got, tc.served) {
				t.Fatalf("first Open = %d bytes, %v; want the %s variant", len(got), err, tc.variant)
			}
			if _, gets := gated.counts(); gets != 0 {
				t.Errorf("the first request read %d copies back from blob storage", gets)
			}
			for _, k := range tc.keys(m) {
				if _, ok := c.entry(t, k); ok {
					t.Errorf("cache entry %s exists while its write is blocked", k)
				}
			}

			gated.release()
			c.flush(t, proxy)
			for _, k := range tc.keys(m) {
				if entry, ok := c.entry(t, k); !ok || len(e.blobs.Bytes(entry.BlobKey)) == 0 {
					t.Errorf("after the writes, cache entry %s = %+v, %v; want one with its blob", k, entry, ok)
				}
			}
			if puts, _ := gated.counts(); puts != len(tc.keys(m)) {
				t.Errorf("%d copies written, want %d", puts, len(tc.keys(m)))
			}
			if _, got, err := serveRemote(t, proxy, m, tc.variant); err != nil || !bytes.Equal(got, tc.served) || c.net.count(m.RemoteURL) != 1 {
				t.Errorf("second Open = %d bytes, %v after %d fetches; want the copy", len(got), err, c.net.count(m.RemoteURL))
			}
		})
	}
}

// mediaNeitherServesNorKeepsBrokenRemoteFiles checks that the media proxy neither serves nor
// keeps a remote file over the size limit or cut short, as the file or as its small variant.
func mediaNeitherServesNorKeepsBrokenRemoteFiles(t *testing.T, e *mediaEnv) {
	c := newCacheEnv(t, e, 0)
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"over the size limit", kernel.ErrResponseTooLarge, appcontent.ErrNotFound},
		{"cut short", io.ErrUnexpectedEOF, appcontent.ErrProxyUpstream},
	} {
		for _, variant := range []appcontent.ProxyVariant{appcontent.ProxyFull, appcontent.ProxySmall} {
			t.Run(tc.name+"/"+string(variant), func(t *testing.T) {
				gated := newGatedBlobs(e.blobs)
				gated.release()
				proxy := c.proxyWith(t, e.h.Media, gated, brokenNet{body: c.data, err: tc.err}, 0)
				m := c.record(t, "https://remote.example/broken-"+strings.ReplaceAll(tc.name, " ", "-")+"-"+string(variant)+".png")

				if pm, got, err := serveRemote(t, proxy, m, variant); !errors.Is(err, tc.want) {
					t.Errorf("Open = %+v, %d bytes, %v; want %v", pm, len(got), err, tc.want)
				}
				c.flush(t, proxy)
				if puts, _ := gated.counts(); puts != 0 {
					t.Errorf("%d copies written", puts)
				}
				for _, k := range []string{m.RemoteURL, smallKey(m)} {
					if entry, ok := c.entry(t, k); ok {
						t.Errorf("cache entry %+v kept", entry)
					}
				}
			})
		}
	}
	if blobs := c.remoteBlobs(); len(blobs) != 0 {
		t.Errorf("remote blobs %v kept", blobs)
	}
}

// mediaLeavesNoCopyOfFailedRemoteWrites checks that a write of a remote copy that fails, or that
// a shutdown of the proxy cuts, leaves no cache entry and no blob that the work list of blob
// deletions does not delete, and that the next request fetches the file again.
func mediaLeavesNoCopyOfFailedRemoteWrites(t *testing.T, e *mediaEnv) {
	ctx := t.Context()
	c := newCacheEnv(t, e, 0)
	// checkNoCopy checks that the copies of keys are not kept: no entry, and every remote blob left
	// is on the work list of deletions, which the cleanup of the cache then deletes.
	checkNoCopy := func(t *testing.T, keys ...string) {
		t.Helper()
		for _, k := range keys {
			if entry, ok := c.entry(t, k); ok {
				t.Errorf("cache entry %+v kept", entry)
			}
		}
		due := e.dueBlobDeletions(t, e.clock.Now().Add(100*24*time.Hour))
		for _, k := range c.remoteBlobs() {
			if !slices.Contains(due, k) {
				t.Errorf("blob %s is left without a deletion due", k)
			}
		}
		e.clock.Advance(100 * 24 * time.Hour)
		if _, err := c.proxy.CleanupCache(ctx); err != nil {
			t.Fatal(err)
		}
		if blobs := c.remoteBlobs(); len(blobs) != 0 {
			t.Errorf("the cleanup left remote blobs %v", blobs)
		}
	}
	// fetchesAgain checks that a request on the environment's proxy fetches m again, then lets
	// the cleanup delete the copy it keeps.
	fetchesAgain := func(t *testing.T, m content.RemoteMedia) {
		t.Helper()
		before := c.net.count(m.RemoteURL)
		c.open(t, m)
		if n := c.net.count(m.RemoteURL); n != before+1 {
			t.Errorf("the next request fetched %d times, want once", n-before)
		}
		e.clock.Advance(2 * time.Hour)
		if _, err := c.proxy.CleanupCache(ctx); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("failed", func(t *testing.T) {
		flaky := &flakyBlobs{Store: e.blobs, putFails: func(k string) bool { return strings.HasPrefix(k, "remote/") }}
		proxy := c.proxyWith(t, e.h.Media, flaky, c.net, 0)
		want, err := testkit.FakeMediaProcessor{}.Preview(ctx, c.data, media.Limits{}, media.Sizes{}, media.Request{Purpose: media.PurposeAttachment})
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			variant appcontent.ProxyVariant
			served  []byte
		}{{appcontent.ProxyFull, c.data}, {appcontent.ProxySmall, want.Data}} {
			m := c.record(t, "https://remote.example/failed-"+string(tc.variant)+".png")
			if _, got, err := serveRemote(t, proxy, m, tc.variant); err != nil || !bytes.Equal(got, tc.served) {
				t.Fatalf("Open(%s) with a failing write = %d bytes, %v; want the response", tc.variant, len(got), err)
			}
			c.flush(t, proxy)
			checkNoCopy(t, m.RemoteURL, smallKey(m))
			fetchesAgain(t, m)
		}
	})

	t.Run("cut by shutdown", func(t *testing.T) {
		gated := newGatedBlobs(e.blobs)
		proxy := c.proxyWith(t, e.h.Media, gated, c.net, 0)
		m := c.record(t, "https://remote.example/shutdown.png")
		if _, got, err := serveWithin(t, proxy, m, appcontent.ProxyFull); err != nil || !bytes.Equal(got, c.data) {
			t.Fatalf("Open = %d bytes, %v; want the response", len(got), err)
		}
		<-gated.started
		done, cancel := context.WithCancel(ctx)
		cancel()
		if err := proxy.Close(done); !errors.Is(err, context.Canceled) {
			t.Errorf("Close with writes in flight = %v, want the context's error", err)
		}
		checkNoCopy(t, m.RemoteURL)
		fetchesAgain(t, m)

		// A closed proxy still answers, and writes nothing.
		after := c.record(t, "https://remote.example/after-shutdown.png")
		if _, got, err := serveRemote(t, proxy, after, appcontent.ProxyFull); err != nil || !bytes.Equal(got, c.data) {
			t.Errorf("Open after Close = %d bytes, %v; want the response", len(got), err)
		}
		c.flush(t, proxy)
		if _, ok := c.entry(t, after.RemoteURL); ok {
			t.Error("a closed proxy kept a copy")
		}
		if puts, _ := gated.counts(); puts != 1 {
			t.Errorf("%d copies written, want only the one cut", puts)
		}
	})
}
