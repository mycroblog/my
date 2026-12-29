// SPDX-License-Identifier: AGPL-3.0-only

package web_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/interface/web"
	"github.com/mycroblog/my/pkg/testkit"
)

const faviconPath = "/favicon.ico"

// builtInFavicon stands for the build's favicon.ico, which the server serves as it is.
const builtInFavicon = "the build's icon"

// faviconBuild is fakeBuild with ico as its favicon.ico.
func faviconBuild(ico []byte) fstest.MapFS {
	build := fakeBuild()
	delete(build, web.ETagsPath)
	build["favicon.ico"] = &fstest.MapFile{Data: ico}
	return listed(build)
}

// faviconSite is brandStore with a clock, which counts the calls of Options.Brands and
// Options.BrandFile and can have them block or fail.
type faviconSite struct {
	*brandStore
	clock *testkit.Clock
	logs  bytes.Buffer
	// onBrands and onFile, when set, run in each call and fail it with their error.
	onBrands, onFile func(ctx context.Context) error

	brandsCalls, fileCalls atomic.Int32
}

func newFaviconSite() *faviconSite {
	return &faviconSite{brandStore: newBrandStore(), clock: testkit.NewClock(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))}
}

func (s *faviconSite) brands(ctx context.Context) (instance.Brands, error) {
	s.brandsCalls.Add(1)
	if s.onBrands != nil {
		if err := s.onBrands(ctx); err != nil {
			return instance.Brands{}, err
		}
	}
	return s.brandStore.brands(ctx)
}

func (s *faviconSite) file(ctx context.Context, id string, r instance.BrandRendition) (instance.BrandFile, web.BrandOpener, bool, error) {
	s.fileCalls.Add(1)
	if s.onFile != nil {
		if err := s.onFile(ctx); err != nil {
			return instance.BrandFile{}, nil, false, err
		}
	}
	return s.brandStore.file(ctx, id, r)
}

// handler returns a handler on s and build, whose log is s.logs, empty after the start.
func (s *faviconSite) handler(t *testing.T, build fstest.MapFS) http.Handler {
	t.Helper()
	m, err := messages()
	if err != nil {
		t.Fatal(err)
	}
	_, mux := newHandler(t, web.Options{
		Build: build, Brands: s.brands, BrandFile: s.file, Messages: m, Now: s.clock.Now,
		Logger: slog.New(slog.NewTextHandler(&s.logs, nil)),
		NotFound: func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "the server's 404", http.StatusNotFound)
		},
	})
	s.logs.Reset()
	return mux
}

// setIcon sets an icon whose favicon renditions are PNG files, opaque or not, and returns them.
func (s *faviconSite) setIcon(name string, alpha bool) (icon *instance.BrandRevision, png32, png48 []byte) {
	icon = s.add(instance.BrandIcon, name)
	png32, png48 = testkit.FixturePNG(32, 32, alpha), testkit.FixturePNG(48, 48, alpha)
	s.files[icon.ID+"/"+string(instance.RenditionFavicon32)] = png32
	s.files[icon.ID+"/"+string(instance.RenditionFavicon48)] = png48
	return icon, png32, png48
}

// setFiles replaces the records of icon's files.
func (s *faviconSite) setFiles(icon *instance.BrandRevision, files []instance.BrandFile) {
	rev := *icon
	rev.Files = files
	s.revs[rev.ID] = rev
	s.current.Set(&rev)
}

// checkCalls checks how often Options.Brands and Options.BrandFile were called so far.
func (s *faviconSite) checkCalls(t *testing.T, what string, brands, files int32) {
	t.Helper()
	if b, f := s.brandsCalls.Load(), s.fileCalls.Load(); b != brands || f != files {
		t.Errorf("%s: %d calls of Brands and %d of BrandFile, want %d and %d", what, b, f, brands, files)
	}
}

// icoEntry is one image of an ICO file.
type icoEntry struct {
	width, height int
	data          []byte
}

// parseICO reads an ICO file by its format: a header of 6 bytes, an entry of 16 bytes for each
// image, and the images, which must follow the entries without overlapping.
func parseICO(t *testing.T, ico []byte) []icoEntry {
	t.Helper()
	le := binary.LittleEndian
	if len(ico) < 6 || le.Uint16(ico) != 0 || le.Uint16(ico[2:]) != 1 {
		t.Fatalf("not an ICO file: %d bytes, starting %q", len(ico), ico[:min(len(ico), 32)])
	}
	n := int(le.Uint16(ico[4:]))
	end := 6 + 16*n
	if n == 0 || len(ico) < end {
		t.Fatalf("an ICO file of %d bytes with %d images", len(ico), n)
	}
	size := func(b byte) int {
		if b == 0 { // 256 does not fit in the byte
			return 256
		}
		return int(b)
	}
	var images []icoEntry
	for i := range n {
		e := ico[6+16*i:][:16]
		length, offset := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
		if e[3] != 0 || le.Uint16(e[4:]) > 1 {
			t.Errorf("entry %d: reserved byte %d, %d color planes", i, e[3], le.Uint16(e[4:]))
		}
		if length == 0 || offset < end || offset+length > len(ico) {
			t.Fatalf("entry %d: %d bytes at %d, in a file of %d bytes whose previous part ends at %d", i, length, offset, len(ico), end)
		}
		end = offset + length
		images = append(images, icoEntry{size(e[0]), size(e[1]), ico[offset:end]})
	}
	return images
}

func checkImages(t *testing.T, what string, ico []byte, want ...icoEntry) {
	t.Helper()
	got := parseICO(t, ico)
	if len(got) != len(want) {
		t.Fatalf("%s: %d images, want %d", what, len(got), len(want))
	}
	for i, g := range got {
		if w := want[i]; g.width != w.width || g.height != w.height || !bytes.Equal(g.data, w.data) {
			t.Errorf("%s: image %d is %dx%d of %d bytes (the stored file: %t), want %dx%d of %d bytes",
				what, i, g.width, g.height, len(g.data), bytes.Equal(g.data, w.data), w.width, w.height, len(w.data))
		}
	}
}

// getFavicon gets /favicon.ico and checks that it is a 200 with the headers of an icon.
func getFavicon(t *testing.T, mux http.Handler, what string) *httptest.ResponseRecorder {
	t.Helper()
	rec := get(mux, faviconPath, nil)
	checkFaviconHeaders(t, what, rec)
	return rec
}

func checkFaviconHeaders(t *testing.T, what string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s = %d %q, want 200", what, rec.Code, rec.Body)
	}
	for k, want := range map[string]string{
		"Content-Type":           "image/x-icon",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "public, max-age=3600",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s %s = %q, want %q", what, k, got, want)
		}
	}
	if rec.Header().Get("ETag") == "" {
		t.Errorf("%s has no ETag", what)
	}
}

func TestFaviconHoldsTheFilesOfTheIcon(t *testing.T) {
	const r32, r48 = instance.RenditionFavicon32, instance.RenditionFavicon48
	for _, tc := range []struct {
		name string
		// files changes the records of the icon.
		files func([]instance.BrandFile) []instance.BrandFile
		want  func(png32, png48 []byte) []icoEntry
	}{
		{
			"both renditions", slices.Clone[[]instance.BrandFile],
			func(png32, png48 []byte) []icoEntry { return []icoEntry{{32, 32, png32}, {48, 48, png48}} },
		},
		{
			"without favicon-32", without(r32),
			func(_, png48 []byte) []icoEntry { return []icoEntry{{48, 48, png48}} },
		},
		{
			"without favicon-48", without(r48),
			func(png32, _ []byte) []icoEntry { return []icoEntry{{32, 32, png32}} },
		},
		{
			"the sizes of the records",
			func(files []instance.BrandFile) []instance.BrandFile {
				files = slices.Clone(files)
				for i := range files {
					switch files[i].Rendition {
					case r32:
						files[i].Width, files[i].Height = 32, 20
					case r48:
						files[i].Width, files[i].Height = 30, 48
					}
				}
				return files
			},
			func(png32, png48 []byte) []icoEntry { return []icoEntry{{32, 20, png32}, {30, 48, png48}} },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newFaviconSite()
			icon, png32, png48 := s.setIcon("icon", true)
			s.setFiles(icon, tc.files(icon.Files))
			// The icon of the site needs none of the build.
			for name, build := range map[string]fstest.MapFS{"with": faviconBuild([]byte(builtInFavicon)), "without": fakeBuild()} {
				what := "GET " + name + " a favicon.ico in the build"
				rec := getFavicon(t, s.handler(t, build), what)
				checkImages(t, what, rec.Body.Bytes(), tc.want(png32, png48)...)
			}
		})
	}
}

// without returns a change of an icon's records that removes those of rs.
func without(rs ...instance.BrandRendition) func([]instance.BrandFile) []instance.BrandFile {
	return func(files []instance.BrandFile) []instance.BrandFile {
		return slices.DeleteFunc(slices.Clone(files), func(f instance.BrandFile) bool { return slices.Contains(rs, f.Rendition) })
	}
}

func TestFaviconWithoutAnIconIsTheBuiltIn(t *testing.T) {
	for name, set := range map[string]func(s *faviconSite){
		"no icon": func(*faviconSite) {},
		"only a logo": func(s *faviconSite) {
			s.add(instance.BrandLogo, "logo")
		},
		"an icon with neither rendition": func(s *faviconSite) {
			icon, _, _ := s.setIcon("icon", true)
			s.setFiles(icon, without(instance.RenditionFavicon32, instance.RenditionFavicon48)(icon.Files))
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newFaviconSite()
			set(s)
			if rec := getFavicon(t, s.handler(t, faviconBuild([]byte(builtInFavicon))), "GET"); rec.Body.String() != builtInFavicon {
				t.Errorf("GET = %q, want the build's favicon.ico", rec.Body)
			}

			// A build without the file: the server's 404, not the shell.
			mux := s.handler(t, fakeBuild())
			if rec := get(mux, faviconPath, nil); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "the server's 404") {
				t.Errorf("GET without a favicon.ico in the build = %d %q, want Options.NotFound", rec.Code, rec.Body)
			}
			if rec := request(mux, http.MethodHead, faviconPath, nil); rec.Code != http.StatusNotFound {
				t.Errorf("HEAD without a favicon.ico in the build = %d, want 404", rec.Code)
			}
		})
	}

	t.Run("no brand options", func(t *testing.T) {
		_, mux := newHandler(t, web.Options{Build: faviconBuild([]byte(builtInFavicon))})
		if rec := getFavicon(t, mux, "GET"); rec.Body.String() != builtInFavicon {
			t.Errorf("GET = %q, want the build's favicon.ico", rec.Body)
		}
	})
}

// TestBuiltInFavicon reads the favicon.ico that the web build copies to its root.
func TestBuiltInFavicon(t *testing.T) {
	ico, err := os.ReadFile("../../../web/brand/favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	rec := getFavicon(t, newFaviconSite().handler(t, faviconBuild(ico)), "GET")
	if !bytes.Equal(rec.Body.Bytes(), ico) {
		t.Errorf("GET = %d bytes, want the %d bytes of the file", rec.Body.Len(), len(ico))
	}
	var sizes []int
	for _, image := range parseICO(t, rec.Body.Bytes()) {
		if image.width != image.height {
			t.Errorf("an image of %dx%d", image.width, image.height)
		}
		sizes = append(sizes, image.width)
	}
	if !slices.Contains(sizes, 32) || !slices.Contains(sizes, 48) {
		t.Errorf("sizes = %v, want 32 and 48 among them", sizes)
	}
}

func TestFaviconConditionalAndHeadRequests(t *testing.T) {
	for _, withIcon := range []bool{false, true} {
		s := newFaviconSite()
		what := "the built-in icon"
		if withIcon {
			what = "the site's icon"
			s.setIcon("icon", true)
		}
		mux := s.handler(t, faviconBuild([]byte(builtInFavicon)))
		etag := getFavicon(t, mux, "GET "+what).Header().Get("ETag")

		head := request(mux, http.MethodHead, faviconPath, nil)
		checkFaviconHeaders(t, "HEAD "+what, head)
		if head.Body.Len() != 0 || head.Header().Get("ETag") != etag {
			t.Errorf("HEAD %s = %d bytes, ETag %q, want none and %q", what, head.Body.Len(), head.Header().Get("ETag"), etag)
		}
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := request(mux, method, faviconPath, http.Header{"If-None-Match": {etag}})
			if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
				t.Errorf("conditional %s %s = %d, %d bytes, want 304 without a body", method, what, rec.Code, rec.Body.Len())
			}
			if h := rec.Header(); h.Get("ETag") != etag || h.Get("Cache-Control") != "public, max-age=3600" {
				t.Errorf("conditional %s %s headers = %v", method, what, h)
			}
		}
		if rec := get(mux, faviconPath, map[string]string{"If-None-Match": `"other"`}); rec.Code != http.StatusOK {
			t.Errorf("GET %s with another tag = %d, want 200", what, rec.Code)
		}
	}
}

// TestFaviconIsKept checks that repeated requests read nothing until FaviconKeep has passed, from
// which moment on the icon that the site then has is served.
func TestFaviconIsKept(t *testing.T) {
	if web.FaviconKeep != time.Minute {
		t.Errorf("FaviconKeep = %s, want 1m", web.FaviconKeep)
	}
	s := newFaviconSite()
	mux := s.handler(t, faviconBuild([]byte(builtInFavicon)))
	// repeat sends requests until just before the end of FaviconKeep, which all get first.
	repeat := func(what string, first *httptest.ResponseRecorder, brands, files int32) {
		t.Helper()
		for _, d := range []time.Duration{0, web.FaviconKeep / 2, web.FaviconKeep/2 - time.Millisecond} {
			s.clock.Advance(d)
			rec := getFavicon(t, mux, what)
			if !bytes.Equal(rec.Body.Bytes(), first.Body.Bytes()) || rec.Header().Get("ETag") != first.Header().Get("ETag") {
				t.Errorf("%s changed within FaviconKeep", what)
			}
			request(mux, http.MethodHead, faviconPath, nil)
			get(mux, faviconPath, map[string]string{"If-None-Match": first.Header().Get("ETag")})
		}
		s.checkCalls(t, what, brands, files)
		s.clock.Advance(time.Millisecond)
	}

	builtIn := getFavicon(t, mux, "no icon")
	if builtIn.Body.String() != builtInFavicon {
		t.Errorf("no icon = %q, want the build's favicon.ico", builtIn.Body)
	}
	_, a32, a48 := s.setIcon("first", true)
	repeat("no icon", builtIn, 1, 0)

	first := getFavicon(t, mux, "the first icon")
	checkImages(t, "the first icon", first.Body.Bytes(), icoEntry{32, 32, a32}, icoEntry{48, 48, a48})
	_, b32, b48 := s.setIcon("second", false)
	repeat("the first icon", first, 2, 2)

	second := getFavicon(t, mux, "the second icon")
	checkImages(t, "the second icon", second.Body.Bytes(), icoEntry{32, 32, b32}, icoEntry{48, 48, b48})
	s.current.Icon = nil
	repeat("the second icon", second, 3, 4)

	if rec := getFavicon(t, mux, "after clearing the icon"); rec.Body.String() != builtInFavicon {
		t.Errorf("after clearing the icon = %q, want the build's favicon.ico", rec.Body)
	}
	s.checkCalls(t, "after clearing the icon", 4, 4)

	tags := []string{builtIn.Header().Get("ETag"), first.Header().Get("ETag"), second.Header().Get("ETag")}
	if tags[0] == tags[1] || tags[1] == tags[2] || tags[0] == tags[2] {
		t.Errorf("ETags = %q, want one for each icon", tags)
	}
}

func TestFaviconFailedReadIsNotKept(t *testing.T) {
	fail := func(context.Context) error { return errors.New("the database failed") }
	for name, breakSite := range map[string]func(s *faviconSite){
		"the brands":       func(s *faviconSite) { s.onBrands = fail },
		"the record":       func(s *faviconSite) { s.onFile = fail },
		"opening the file": func(s *faviconSite) { s.open = failing },
		"the file, midway": func(s *faviconSite) { s.open = failingMidway },
	} {
		for _, expired := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				s := newFaviconSite()
				mux := s.handler(t, faviconBuild([]byte(builtInFavicon)))
				if expired {
					getFavicon(t, mux, "before the failure")
					s.clock.Advance(web.FaviconKeep)
				}
				_, png32, png48 := s.setIcon("icon", true)
				breakSite(s)
				for range 2 {
					rec := get(mux, faviconPath, nil)
					if cc := rec.Header().Get("Cache-Control"); rec.Code != http.StatusInternalServerError || cc != "no-store" {
						t.Errorf("GET = %d, Cache-Control %q, want 500 with no-store (after an expired icon: %t)", rec.Code, cc, expired)
					}
					if etag := rec.Header().Get("ETag"); etag != "" {
						t.Errorf("a failed GET has the ETag %q", etag)
					}
				}
				s.onBrands, s.onFile, s.open = nil, nil, nil
				rec := getFavicon(t, mux, "GET after the failure")
				checkImages(t, "GET after the failure", rec.Body.Bytes(), icoEntry{32, 32, png32}, icoEntry{48, 48, png48})
			})
		}
	}
}

func TestConcurrentFaviconRequestsShareOneRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFaviconSite()
		_, png32, png48 := s.setIcon("icon", true)
		release := make(chan struct{})
		s.onBrands = func(context.Context) error { <-release; return nil }
		mux := s.handler(t, faviconBuild([]byte(builtInFavicon)))
		var requests []<-chan *httptest.ResponseRecorder
		for range 10 {
			requests = append(requests, start(t.Context(), mux, faviconPath))
		}
		synctest.Wait()
		for _, done := range requests {
			checkWaiting(t, "a concurrent request", done)
		}
		close(release)
		for _, done := range requests {
			rec := <-done
			checkFaviconHeaders(t, "a concurrent request", rec)
			checkImages(t, "a concurrent request", rec.Body.Bytes(), icoEntry{32, 32, png32}, icoEntry{48, 48, png48})
		}
		s.checkCalls(t, "10 concurrent requests", 1, 2)
	})
}

// TestFaviconReadOutlivesACancelledRequest has the client that started the read go away in each
// step of it, alone and with another request waiting for the same read.
func TestFaviconReadOutlivesACancelledRequest(t *testing.T) {
	for _, step := range []string{"brands", "record", "file"} {
		for _, joined := range []bool{false, true} {
			t.Run(step, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					s := newFaviconSite()
					_, png32, png48 := s.setIcon("icon", true)
					release := make(chan struct{})
					wait := func(ctx context.Context) error {
						select {
						case <-release:
							return nil
						case <-ctx.Done():
							return ctx.Err()
						}
					}
					switch step {
					case "brands":
						s.onBrands = wait
					case "record":
						s.onFile = wait
					case "file":
						s.open = func(ctx context.Context, key string) (io.ReadCloser, bool, error) {
							if err := wait(ctx); err != nil {
								return nil, false, err
							}
							return serving(s.files[key])(ctx, key)
						}
					}
					mux := s.handler(t, faviconBuild([]byte(builtInFavicon)))
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					gone := start(ctx, mux, faviconPath)
					synctest.Wait()
					checkWaiting(t, "the first request", gone)
					var stays <-chan *httptest.ResponseRecorder
					if joined {
						stays = start(t.Context(), mux, faviconPath)
						synctest.Wait()
					}
					cancel()
					synctest.Wait()
					if joined {
						checkWaiting(t, "the request that joined", stays)
					}
					close(release)
					<-gone
					if !joined {
						stays = start(t.Context(), mux, faviconPath)
					}
					rec := <-stays
					checkFaviconHeaders(t, "the other request", rec)
					checkImages(t, "the other request", rec.Body.Bytes(), icoEntry{32, 32, png32}, icoEntry{48, 48, png48})
					synctest.Wait()
					getFavicon(t, mux, "a later request")
					s.checkCalls(t, "with the first client gone", 1, 2)
					if s.logs.Len() != 0 {
						t.Errorf("a cancelled request logged:\n%s", &s.logs)
					}
				})
			})
		}
	}
}

// TestFaviconCancelledBeforeItStarts sends a request whose client has already gone.
func TestFaviconCancelledBeforeItStarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFaviconSite()
		_, png32, png48 := s.setIcon("icon", true)
		s.onBrands = func(ctx context.Context) error { return ctx.Err() }
		mux := s.handler(t, faviconBuild([]byte(builtInFavicon)))
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		<-start(ctx, mux, faviconPath)
		synctest.Wait()
		rec := getFavicon(t, mux, "the next request")
		checkImages(t, "the next request", rec.Body.Bytes(), icoEntry{32, 32, png32}, icoEntry{48, 48, png48})
		if s.logs.Len() != 0 {
			t.Errorf("a cancelled request logged:\n%s", &s.logs)
		}
	})
}
