// SPDX-License-Identifier: AGPL-3.0-only

package media_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/interface/media"
)

// rangeRemote serves a file of 10 bytes: whole for Open, and as part or err say for OpenRange,
// whose range it records.
type rangeRemote struct {
	part  *content.ProxiedMedia
	err   error
	asked *content.ByteRange
}

func (r *rangeRemote) Open(context.Context, string, string, string) (*content.ProxiedMedia, error) {
	return &content.ProxiedMedia{ContentType: "video/mp4", Length: 10, MaxAge: time.Hour, Body: io.NopCloser(strings.NewReader("0123456789")), AcceptRanges: true}, nil
}

func (r *rangeRemote) OpenRange(_ context.Context, _, _, _ string, rng content.ByteRange) (*content.ProxiedMedia, error) {
	r.asked = &rng
	return r.part, r.err
}

// partOf returns the bytes 2 to 4 of the file, which body reads.
func partOf(body io.Reader) *content.ProxiedMedia {
	return &content.ProxiedMedia{
		ContentType: "video/mp4", Length: 3, MaxAge: time.Hour, Body: io.NopCloser(body),
		Range: &content.ServedRange{First: 2, Last: 4, Size: 10}, AcceptRanges: true,
	}
}

func request(h http.Handler, method string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/media/proxy/ok/full?sig=good", nil)
	req.Header = header
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func wantHeaders(t *testing.T, rec *httptest.ResponseRecorder, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestProxyAnswersRanges(t *testing.T) {
	for header, want := range map[string]content.ByteRange{
		"bytes=2-4": {First: 2, Last: 4},
		"bytes=0-0": {First: 0, Last: 0},
		"bytes=2-":  {First: 2, Last: -1},
		"bytes=0-":  {First: 0, Last: -1},
		"bytes=-3":  {First: -1, Last: 3},
	} {
		t.Run(header, func(t *testing.T) {
			r := &rangeRemote{part: partOf(strings.NewReader("234"))}
			rec := request(newProxyServer(r), http.MethodGet, http.Header{"Range": {header}})
			if r.asked == nil || *r.asked != want {
				t.Fatalf("asked for %+v, want %+v", r.asked, want)
			}
			if rec.Code != http.StatusPartialContent || rec.Body.String() != "234" {
				t.Errorf("GET = %d %q, want the part", rec.Code, rec.Body.String())
			}
			wantHeaders(t, rec, map[string]string{
				"Content-Range": "bytes 2-4/10", "Content-Length": "3", "Accept-Ranges": "bytes",
				"Content-Type": "video/mp4", "Cache-Control": "public, max-age=3600",
				"X-Content-Type-Options": "nosniff", "Content-Security-Policy": "default-src 'none'; sandbox",
				"Cross-Origin-Resource-Policy": "cross-origin", "Content-Disposition": "inline",
			})
		})
	}
}

// The requests whose Range the proxy ignores get the whole file (RFC 9110 §13.1.5, §14.2).
func TestProxyIgnoresOtherRanges(t *testing.T) {
	check := func(t *testing.T, method string, header http.Header, body string) {
		t.Helper()
		r := &rangeRemote{part: partOf(strings.NewReader("234"))}
		rec := request(newProxyServer(r), method, header)
		if rec.Code != http.StatusOK || rec.Body.String() != body || r.asked != nil {
			t.Errorf("%s = %d %q after asking for the range %+v; want the whole file", method, rec.Code, rec.Body.String(), r.asked)
		}
		wantHeaders(t, rec, map[string]string{"Content-Range": "", "Content-Length": "10", "Accept-Ranges": "bytes"})
	}
	for _, v := range []string{
		"bytes=0-1,3-4", "bytes=", "bytes=-", "bytes=a-b", "bytes=2-b", "bytes=4-2", "bytes=+2-4", "bytes=--3",
		"bytes=2-4-6", "items=2-4", "2-4", "bytes 2-4",
	} {
		t.Run(v, func(t *testing.T) { check(t, http.MethodGet, http.Header{"Range": {v}}, "0123456789") })
	}
	t.Run("If-Range", func(t *testing.T) {
		check(t, http.MethodGet, http.Header{"Range": {"bytes=2-4"}, "If-Range": {`"etag"`}}, "0123456789")
	})
	t.Run("HEAD", func(t *testing.T) { check(t, http.MethodHead, http.Header{"Range": {"bytes=2-4"}}, "") })
}

// A range that comes back as the whole file, as of a server without ranges, is a 200.
func TestProxyAnswersARangeWithTheWholeFile(t *testing.T) {
	whole := &content.ProxiedMedia{ContentType: "video/mp4", Length: 10, MaxAge: time.Hour, Body: io.NopCloser(strings.NewReader("0123456789"))}
	rec := request(newProxyServer(&rangeRemote{part: whole}), http.MethodGet, http.Header{"Range": {"bytes=2-4"}})
	if rec.Code != http.StatusOK || rec.Body.String() != "0123456789" {
		t.Errorf("GET = %d %q, want the whole file", rec.Code, rec.Body.String())
	}
	if v, ok := rec.Header()["Accept-Ranges"]; ok {
		t.Errorf("Accept-Ranges = %q, want none", v)
	}
	wantHeaders(t, rec, map[string]string{"Content-Range": "", "Content-Length": "10"})
}

func TestProxyRefusesRanges(t *testing.T) {
	problem := func(w http.ResponseWriter, _ *http.Request, status int) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "problem")
	}
	for name, tc := range map[string]struct {
		err          error
		status       int
		contentRange string
		body         string
	}{
		"no byte":       {fmt.Errorf("proxy: %w", &content.RangeNotSatisfiableError{Size: 10}), http.StatusRequestedRangeNotSatisfiable, "bytes */10", ""},
		"not served":    {fmt.Errorf("proxy: %w", content.ErrNotFound), http.StatusNotFound, "", "problem"},
		"upstream down": {fmt.Errorf("proxy: %w", content.ErrProxyUpstream), http.StatusBadGateway, "", "problem"},
	} {
		t.Run(name, func(t *testing.T) {
			m := mux{http.NewServeMux()}
			media.NewProxy(media.ProxyOptions{Media: &rangeRemote{err: tc.err}, Problem: problem}).Register(m)
			rec := request(m, http.MethodGet, http.Header{"Range": {"bytes=2-4"}})
			if rec.Code != tc.status || rec.Body.String() != tc.body {
				t.Errorf("GET = %d %q, want %d %q", rec.Code, rec.Body.String(), tc.status, tc.body)
			}
			wantHeaders(t, rec, map[string]string{"Content-Range": tc.contentRange})
			if got := rec.Header().Get("Cache-Control"); tc.contentRange != "" && got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

// A part that breaks off aborts the response, so that the client does not take it for complete.
func TestProxyAbortsOnPartsCutShort(t *testing.T) {
	for name, err := range map[string]error{"cut short": io.ErrUnexpectedEOF, "too large": kernel.ErrResponseTooLarge} {
		t.Run(name, func(t *testing.T) {
			h := newProxyServer(&rangeRemote{part: partOf(io.MultiReader(strings.NewReader("23"), errReader{err}))})
			defer func() {
				if p := recover(); p != http.ErrAbortHandler { //nolint:errorlint // the handler panics with the sentinel itself
					t.Errorf("panic = %v, want http.ErrAbortHandler", p)
				}
			}()
			request(h, http.MethodGet, http.Header{"Range": {"bytes=2-4"}})
			t.Error("the response was not aborted")
		})
	}
}
