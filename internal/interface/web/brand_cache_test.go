// SPDX-License-Identifier: AGPL-3.0-only

package web_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/i18n"
	"github.com/mycroblog/my/internal/interface/web"
	"github.com/mycroblog/my/pkg/testkit"
)

// maxCachedBody is the size of the largest brand file that is kept in memory.
const maxCachedBody = 2<<20 - 1

var errBlobStore = errors.New("the blob store failed")

// openFunc opens the content of the brand file key (revision/rendition).
type openFunc func(ctx context.Context, key string) (io.ReadCloser, bool, error)

// brandStore is fakeBrands with a blob store that concurrent requests may read and that can block
// or fail. It counts the reads of each file and the readers left open.
type brandStore struct {
	*fakeBrands
	// open, when set, replaces files.
	open openFunc

	mu       sync.Mutex
	reads    map[string]int
	unclosed int
}

func newBrandStore() *brandStore {
	return &brandStore{fakeBrands: newBrands(), reads: map[string]int{}}
}

// messages are the catalogs that the handlers share: each would otherwise compile its own.
var messages = sync.OnceValues(func() (*i18n.Bundle, error) { return i18n.Load() })

// handler returns a handler on s with nothing in memory.
func (s *brandStore) handler(t *testing.T) http.Handler {
	t.Helper()
	m, err := messages()
	if err != nil {
		t.Fatal(err)
	}
	_, mux := newHandler(t, web.Options{Brands: s.brands, BrandFile: s.file, Messages: m})
	return mux
}

func (s *brandStore) file(ctx context.Context, id string, r instance.BrandRendition) (instance.BrandFile, web.BrandOpener, bool, error) {
	file, _, ok, err := s.fakeBrands.file(ctx, id, r)
	if !ok || err != nil {
		return file, nil, ok, err
	}
	key := id + "/" + string(r)
	return file, func(ctx context.Context) (io.ReadCloser, bool, error) {
		s.mu.Lock()
		s.reads[key]++
		s.mu.Unlock()
		open := s.open
		if open == nil {
			open = serving(s.files[key])
		}
		body, ok, err := open(ctx, key)
		if !ok || err != nil {
			return nil, ok, err
		}
		s.mu.Lock()
		s.unclosed++
		s.mu.Unlock()
		return &countedReader{ReadCloser: body, s: s}, true, nil
	}, true, nil
}

type countedReader struct {
	io.ReadCloser
	s    *brandStore
	once sync.Once
}

func (r *countedReader) Close() error {
	r.once.Do(func() {
		r.s.mu.Lock()
		r.s.unclosed--
		r.s.mu.Unlock()
	})
	return r.ReadCloser.Close()
}

// checkReads checks that the files were read as often as want says, and every reader closed.
func (s *brandStore) checkReads(t *testing.T, what string, want map[string]int) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !maps.Equal(s.reads, want) {
		t.Errorf("%s: reads of the blob store = %v, want %v", what, s.reads, want)
	}
	if s.unclosed != 0 {
		t.Errorf("%s: %d readers were not closed", what, s.unclosed)
	}
}

// addSVG adds the n-th revision, of one SVG file, and returns the path and the key of the file.
func (s *brandStore) addSVG(n uint32) (path, key string) {
	id := testkit.OrderedID(n)
	r := instance.RenditionSVG
	s.revs[id] = instance.BrandRevision{ID: id, Kind: instance.BrandIcon, Action: instance.BrandSet, Files: []instance.BrandFile{
		{Rendition: r, ContentType: r.ContentType(), Width: 100, Height: 100, SHA256: strings.ReplaceAll(id, "-", "")},
	}}
	return "/brand/" + id + "/svg.svg", id + "/" + string(r)
}

// inMemory reports which of paths mux serves from memory. It empties the blob store: a missing
// blob is not kept, so that looking for a file neither adds one nor evicts one.
func (s *brandStore) inMemory(t *testing.T, mux http.Handler, paths ...string) []bool {
	t.Helper()
	s.open = empty
	got := make([]bool, len(paths))
	for i, p := range paths {
		switch rec := get(mux, p, nil); rec.Code {
		case http.StatusOK:
			got[i] = true
		case http.StatusNotFound:
		default:
			t.Fatalf("GET %s = %d, want 200 from memory or 404", p, rec.Code)
		}
	}
	return got
}

// serving is a blob store that holds body for every file.
func serving(body []byte) openFunc {
	return func(context.Context, string) (io.ReadCloser, bool, error) {
		return io.NopCloser(bytes.NewReader(body)), true, nil
	}
}

// failing is a blob store that opens nothing.
func failing(context.Context, string) (io.ReadCloser, bool, error) { return nil, false, errBlobStore }

// failingMidway is a blob store whose files fail after their first bytes.
func failingMidway(context.Context, string) (io.ReadCloser, bool, error) {
	return io.NopCloser(io.MultiReader(strings.NewReader("the first half"), iotest.ErrReader(errBlobStore))), true, nil
}

// empty is a blob store that has no file.
func empty(context.Context, string) (io.ReadCloser, bool, error) { return nil, false, nil }

func mustGet(t *testing.T, mux http.Handler, path string) {
	t.Helper()
	if rec := get(mux, path, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", path, rec.Code)
	}
}

// start sends a GET with ctx on a goroutine of its own and returns where its response arrives.
func start(ctx context.Context, mux http.Handler, path string) <-chan *httptest.ResponseRecorder {
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		done <- rec
	}()
	return done
}

// checkWaiting checks that the request of done has not returned.
func checkWaiting(t *testing.T, what string, done <-chan *httptest.ResponseRecorder) {
	t.Helper()
	select {
	case rec := <-done:
		t.Fatalf("%s returned %d %q before the read ended", what, rec.Code, rec.Body)
	default:
	}
}

// checkResponse waits for the response of done and checks it; the body only of a 200.
func checkResponse(t *testing.T, what string, done <-chan *httptest.ResponseRecorder, code int, body string) {
	t.Helper()
	if rec := <-done; rec.Code != code || code == http.StatusOK && rec.Body.String() != body {
		t.Errorf("%s = %d %q, want %d %q", what, rec.Code, rec.Body, code, body)
	}
}

func TestBrandFileIsReadOncePerRevisionAndRendition(t *testing.T) {
	s := newBrandStore()
	first, second := s.add(instance.BrandIcon, "first"), s.add(instance.BrandIcon, "second")
	mux := s.handler(t)
	for range 3 {
		for path, want := range map[string]string{
			"/brand/" + first.ID + "/svg.svg":      "svg of first",
			"/brand/" + first.ID + "/pwa-192.png":  "pwa-192 of first",
			"/brand/" + second.ID + "/svg.svg":     "svg of second",
			"/brand/" + second.ID + "/pwa-192.png": "pwa-192 of second",
		} {
			if rec := get(mux, path, nil); rec.Code != http.StatusOK || rec.Body.String() != want {
				t.Errorf("GET %s = %d %q, want 200 %q", path, rec.Code, rec.Body, want)
			}
		}
	}
	want := map[string]int{first.ID + "/svg": 1, first.ID + "/pwa-192": 1, second.ID + "/svg": 1, second.ID + "/pwa-192": 1}
	s.checkReads(t, "three rounds of requests", want)

	// The memory belongs to the Handler.
	mustGet(t, s.handler(t), "/brand/"+first.ID+"/svg.svg")
	want[first.ID+"/svg"]++
	s.checkReads(t, "a request to another Handler", want)
}

// TestBrandFileIsTheSameFromMemory compares each response of a handler that has the file in memory
// with the one of a handler that reads it.
func TestBrandFileIsTheSameFromMemory(t *testing.T) {
	s := newBrandStore()
	icon := s.add(instance.BrandIcon, "icon")
	for _, file := range []struct {
		path      string
		rendition instance.BrandRendition
	}{
		{"/brand/" + icon.ID + "/svg.svg", instance.RenditionSVG},
		{"/brand/" + icon.ID + "/pwa-192.png", instance.RenditionPWA192},
		{"/brand/" + icon.ID + "/apple-touch-180.png", instance.RenditionAppleTouch},
		{"/apple-touch-icon.png", instance.RenditionAppleTouch},
	} {
		record, _ := icon.File(file.rendition)
		content := string(file.rendition) + " of icon"
		etag := `"` + record.SHA256 + `"`
		for _, tc := range []struct {
			name, method string
			header       http.Header
			code         int
			body         string // not checked for a 416
		}{
			{"GET", http.MethodGet, nil, 200, content},
			{"HEAD", http.MethodHead, nil, 200, ""},
			{"another tag", http.MethodGet, http.Header{"If-None-Match": {`"other"`}}, 200, content},
			{"a range", http.MethodGet, http.Header{"Range": {"bytes=1-2"}}, 206, content[1:3]},
			{"a suffix range", http.MethodGet, http.Header{"Range": {"bytes=-4"}}, 206, "icon"},
			{"an open range", http.MethodGet, http.Header{"Range": {"bytes=2-"}}, 206, content[2:]},
			{"HEAD of a range", http.MethodHead, http.Header{"Range": {"bytes=1-2"}}, 206, ""},
			{"a range past the end", http.MethodGet, http.Header{"Range": {"bytes=1000-"}}, 416, ""},
			{"a range if the tag matches", http.MethodGet, http.Header{"Range": {"bytes=1-2"}, "If-Range": {etag}}, 206, content[1:3]},
			{"a range if another tag matches", http.MethodGet, http.Header{"Range": {"bytes=1-2"}, "If-Range": {`"other"`}}, 200, content},
			{"a matching tag", http.MethodGet, http.Header{"If-None-Match": {etag}}, 304, ""},
		} {
			what := file.path + " " + tc.name
			fromStore := request(s.handler(t), tc.method, file.path, tc.header)

			warm := s.handler(t)
			mustGet(t, warm, file.path)
			clear(s.reads)
			fromMemory := request(warm, tc.method, file.path, tc.header)
			s.checkReads(t, what, map[string]int{})

			if fromStore.Code != tc.code || tc.code != 416 && fromStore.Body.String() != tc.body {
				t.Errorf("%s from the store = %d %q, want %d %q", what, fromStore.Code, fromStore.Body, tc.code, tc.body)
			}
			if fromMemory.Code != fromStore.Code || fromMemory.Body.String() != fromStore.Body.String() {
				t.Errorf("%s from memory = %d %q, from the store %d %q", what, fromMemory.Code, fromMemory.Body, fromStore.Code, fromStore.Body)
			}
			if !reflect.DeepEqual(fromMemory.Header(), fromStore.Header()) {
				t.Errorf("%s headers from memory = %v, from the store %v", what, fromMemory.Header(), fromStore.Header())
			}
		}
	}
}

func TestAppleTouchIconSharesTheMemoryOfItsFile(t *testing.T) {
	s := newBrandStore()
	icon := s.add(instance.BrandIcon, "icon")
	cacheControl := map[string]string{
		"/apple-touch-icon.png":                      "no-cache",
		"/brand/" + icon.ID + "/apple-touch-180.png": "public, max-age=31536000, immutable",
	}
	for first := range cacheControl {
		clear(s.reads)
		mux := s.handler(t)
		mustGet(t, mux, first)
		for path, want := range cacheControl {
			rec := get(mux, path, nil)
			if rec.Code != http.StatusOK || rec.Body.String() != "apple-touch-180 of icon" || rec.Header().Get("Cache-Control") != want {
				t.Errorf("GET %s after %s = %d %q, Cache-Control %q, want %q", path, first, rec.Code, rec.Body, rec.Header().Get("Cache-Control"), want)
			}
		}
		s.checkReads(t, "both paths, first "+first, map[string]int{icon.ID + "/apple-touch-180": 1})
	}
}

func TestWhichBrandRequestsFillTheMemory(t *testing.T) {
	s := newBrandStore()
	icon := s.add(instance.BrandIcon, "icon")
	svg, _ := icon.File(instance.RenditionSVG)
	path, once := "/brand/"+icon.ID+"/svg.svg", map[string]int{icon.ID + "/svg": 1}
	for _, tc := range []struct {
		name, method string
		header       http.Header
		code         int
		reads        map[string]int
	}{
		{"HEAD", http.MethodHead, nil, 200, once},
		{"a range", http.MethodGet, http.Header{"Range": {"bytes=1-2"}}, 206, once},
		{"a matching If-None-Match", http.MethodGet, http.Header{"If-None-Match": {`"` + svg.SHA256 + `"`}}, 304, nil},
	} {
		clear(s.reads)
		mux := s.handler(t)
		if rec := request(mux, tc.method, path, tc.header); rec.Code != tc.code {
			t.Errorf("%s = %d, want %d", tc.name, rec.Code, tc.code)
		}
		s.checkReads(t, tc.name, tc.reads)
		if rec := get(mux, path, nil); rec.Code != http.StatusOK || rec.Body.String() != "svg of icon" {
			t.Errorf("GET after %s = %d %q", tc.name, rec.Code, rec.Body)
		}
		s.checkReads(t, "GET after "+tc.name, once)
	}
}

func TestBrandFileInMemoryNeedsItsRecord(t *testing.T) {
	s := newBrandStore()
	path, key := s.addSVG(1)
	s.open = serving([]byte("<svg/>"))
	mux := s.handler(t)
	mustGet(t, mux, path)
	clear(s.revs)
	if rec := get(mux, path, nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET without a record = %d %q, want 404", rec.Code, rec.Body)
	}
	s.checkReads(t, "a request without a record", map[string]int{key: 1})
}

func TestWhichBrandReadsAreKeptInMemory(t *testing.T) {
	for _, tc := range []struct {
		name string
		open openFunc
		code int
		kept bool
	}{
		{"a failed open", failing, 500, false},
		{"a failed read", failingMidway, 500, false},
		{"a missing blob", empty, 404, false},
		{"a body of 2 MiB", serving(make([]byte, maxCachedBody+1)), 200, false},
		{"the largest body kept", serving(make([]byte, maxCachedBody)), 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newBrandStore()
			path, key := s.addSVG(1)
			mux := s.handler(t)
			s.open = tc.open
			if rec := get(mux, path, nil); rec.Code != tc.code {
				t.Errorf("GET = %d, want %d", rec.Code, tc.code)
			}
			s.checkReads(t, "the first request", map[string]int{key: 1})
			if tc.kept {
				mustGet(t, mux, path)
				s.checkReads(t, "the second request", map[string]int{key: 1})
				return
			}
			// The next request reads the blob store again, and what it then has is kept.
			s.open = serving([]byte("<svg/>"))
			for range 2 {
				if rec := get(mux, path, nil); rec.Code != http.StatusOK || rec.Body.String() != "<svg/>" {
					t.Errorf("GET with a small file in the store = %d, %d bytes", rec.Code, rec.Body.Len())
				}
			}
			s.checkReads(t, "two more requests", map[string]int{key: 2})
		})
	}
}

// TestBrandMemoryIsBounded requests more revisions than the memory holds and counts those that it
// kept, each of which takes at least its body and 512 bytes.
func TestBrandMemoryIsBounded(t *testing.T) {
	for _, tc := range []struct {
		name          string
		size, atLeast int
		revisions     uint32
	}{
		{"largest files", maxCachedBody, 2, 12},
		{"1 MiB files", 1 << 20, 3, 24},
		{"tiny files", 1, 1000, web.BrandCacheBytes/512 + 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newBrandStore()
			s.open = serving(make([]byte, tc.size))
			mux := s.handler(t)
			var paths []string
			for n := range tc.revisions {
				path, _ := s.addSVG(n)
				paths = append(paths, path)
				mustGet(t, mux, path)
			}
			kept, oldest := 0, len(paths)
			for i, in := range s.inMemory(t, mux, paths...) {
				if in {
					kept++
					oldest = min(oldest, i)
				}
			}
			if limit := web.BrandCacheBytes / (tc.size + 512); kept > limit || kept < tc.atLeast {
				t.Errorf("%d of %d files of %d bytes are in memory, want %d to %d", kept, len(paths), tc.size, tc.atLeast, limit)
			}
			if oldest != len(paths)-kept {
				t.Errorf("the %d files in memory are not the last requested: the first of them is %d of %d", kept, oldest, len(paths))
			}
		})
	}
}

// TestBrandMemoryEvictsTheLeastRecentlyUsed reads two files and then n others, with and without a
// hit on the first file in between, for every n up to the one that evicts both.
func TestBrandMemoryEvictsTheLeastRecentlyUsed(t *testing.T) {
	for _, hit := range []bool{false, true} {
		evictedOne := false
		for n := range uint32(9) {
			s := newBrandStore()
			s.open = serving(make([]byte, 1<<20))
			mux := s.handler(t)
			older, _ := s.addSVG(100)
			newer, _ := s.addSVG(101)
			mustGet(t, mux, older)
			mustGet(t, mux, newer)
			if hit {
				mustGet(t, mux, older)
				older, newer = newer, older
			}
			for i := range n {
				path, _ := s.addSVG(i)
				mustGet(t, mux, path)
			}
			in := s.inMemory(t, mux, older, newer)
			if in[0] && !in[1] {
				t.Errorf("hit on the first file %t, %d more files: the more recently used file was evicted first", hit, n)
			}
			evictedOne = evictedOne || !in[0] && in[1]
		}
		if !evictedOne {
			t.Errorf("hit on the first file %t: no number of files evicts only the least recently used one", hit)
		}
	}
}

func TestConcurrentBrandRequestsShareOneRead(t *testing.T) {
	for _, tc := range []struct {
		name string
		open openFunc
		code int
	}{
		{"content", serving([]byte("<svg/>")), 200},
		{"a failed open", failing, 500},
		{"a failed read", failingMidway, 500},
		{"a missing blob", empty, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newBrandStore()
				path, key := s.addSVG(1)
				release := make(chan struct{})
				s.open = func(ctx context.Context, key string) (io.ReadCloser, bool, error) {
					<-release
					return tc.open(ctx, key)
				}
				mux := s.handler(t)
				var requests []<-chan *httptest.ResponseRecorder
				for range 10 {
					requests = append(requests, start(t.Context(), mux, path))
				}
				synctest.Wait()
				for _, done := range requests {
					checkWaiting(t, "a concurrent request", done)
				}
				close(release)
				for _, done := range requests {
					checkResponse(t, "a concurrent request", done, tc.code, "<svg/>")
				}
				s.checkReads(t, "10 concurrent requests", map[string]int{key: 1})
			})
		})
	}
}

func TestBrandReadsOfDifferentFilesDoNotBlockEachOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newBrandStore()
		slow, slowKey := s.addSVG(1)
		kept, _ := s.addSVG(2)
		other, _ := s.addSVG(3)
		release := make(chan struct{})
		s.open = func(_ context.Context, key string) (io.ReadCloser, bool, error) {
			if key == slowKey {
				<-release
			}
			return io.NopCloser(strings.NewReader(key)), true, nil
		}
		mux := s.handler(t)
		mustGet(t, mux, kept)
		blocked := start(t.Context(), mux, slow)
		synctest.Wait()
		mustGet(t, mux, kept)
		mustGet(t, mux, other)
		checkWaiting(t, "the slow request", blocked)
		close(release)
		checkResponse(t, "the slow request", blocked, http.StatusOK, slowKey)
	})
}

// TestBrandReadOutlivesTheRequestThatStartedIt has the client that started the read go away, alone
// and with another request waiting for the same read.
func TestBrandReadOutlivesTheRequestThatStartedIt(t *testing.T) {
	for _, joined := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			s := newBrandStore()
			path, key := s.addSVG(1)
			release := make(chan struct{})
			s.open = func(ctx context.Context, _ string) (io.ReadCloser, bool, error) {
				select {
				case <-release:
					return io.NopCloser(strings.NewReader("<svg/>")), true, nil
				case <-ctx.Done():
					return nil, false, ctx.Err()
				}
			}
			mux := s.handler(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			first := start(ctx, mux, path)
			synctest.Wait()
			var second <-chan *httptest.ResponseRecorder
			if joined {
				second = start(t.Context(), mux, path)
				synctest.Wait()
			}
			cancel()
			synctest.Wait()
			if joined {
				checkWaiting(t, "the request that joined", second)
			}
			close(release)
			<-first
			if joined {
				checkResponse(t, "the request that joined", second, http.StatusOK, "<svg/>")
			}
			synctest.Wait()
			checkResponse(t, "a later request", start(t.Context(), mux, path), http.StatusOK, "<svg/>")
			s.checkReads(t, "with the first client gone", map[string]int{key: 1})
		})
	}
}

func TestBrandRequestThatJoinedReturnsWhenItsClientGoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newBrandStore()
		path, key := s.addSVG(1)
		release := make(chan struct{})
		s.open = func(context.Context, string) (io.ReadCloser, bool, error) {
			<-release
			return io.NopCloser(strings.NewReader("<svg/>")), true, nil
		}
		mux := s.handler(t)
		first := start(t.Context(), mux, path)
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		gone, stays := start(ctx, mux, path), start(t.Context(), mux, path)
		synctest.Wait()
		checkWaiting(t, "the request that joined", gone)
		cancel()
		synctest.Wait()
		select {
		case <-gone:
		default:
			t.Error("the request that joined did not return when its context ended")
		}
		checkWaiting(t, "the first request", first)
		checkWaiting(t, "the other request that joined", stays)
		close(release)
		checkResponse(t, "the first request", first, http.StatusOK, "<svg/>")
		checkResponse(t, "the other request that joined", stays, http.StatusOK, "<svg/>")
		s.checkReads(t, "with a joined client gone", map[string]int{key: 1})
	})
}

func TestBrandReadTimesOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newBrandStore()
		path, _ := s.addSVG(1)
		s.open = func(ctx context.Context, _ string) (io.ReadCloser, bool, error) {
			<-ctx.Done()
			return nil, false, ctx.Err()
		}
		mux := s.handler(t)
		began := time.Now()
		checkResponse(t, "a request whose read hangs", start(t.Context(), mux, path), http.StatusInternalServerError, "")
		if got := time.Since(began); got != 30*time.Second {
			t.Errorf("the read ended after %s, want 30s", got)
		}
		s.open = serving([]byte("<svg/>"))
		checkResponse(t, "the next request", start(t.Context(), mux, path), http.StatusOK, "<svg/>")
	})
}
