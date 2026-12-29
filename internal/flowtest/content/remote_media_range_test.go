// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	domain "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/pkg/testkit"
)

const rangeURL = "https://cdn.example/v.mp4"

// mp4Start begins an MP4 file, enough to detect it.
const mp4Start = "\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isomiso2mp41"

// numbered returns 2000 bytes that begin with start and whose parts differ from each other.
func numbered(start string) []byte {
	b := bytes.NewBufferString(start)
	for i := 0; b.Len() < 2000; i++ {
		b.WriteString(strconv.Itoa(i) + ",")
	}
	return b.Bytes()[:2000]
}

// closedFederation is a federation mode that lets no remote media file through.
type closedFederation struct{}

func (closedFederation) ProxiesMedia(context.Context, string, bool) (bool, error) { return false, nil }

// rangeEnv is a media proxy that keeps no copies, on remote servers that serve ranges.
type rangeEnv struct {
	proxy  *content.MediaProxy
	repo   proxyRepo
	remote *testkit.RemoteFiles
	rej    rejected
	clock  *testkit.Clock
}

func newRangeEnv(t *testing.T, set func(e *rangeEnv, d *content.ProxyDeps)) *rangeEnv {
	t.Helper()
	e := &rangeEnv{
		repo: proxyRepo{files: map[string]domain.RemoteMedia{}}, remote: testkit.NewRemoteFiles(), rej: rejected{},
		clock: testkit.NewClock(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)),
	}
	d := content.ProxyDeps{
		Repository: e.repo, HTTP: e.remote, Accounts: domains{ownerID: "remote.example"}, Policy: e.rej,
		Settings: func(context.Context) (content.ProxySettings, error) {
			return content.ProxySettings{Policy: content.RemoteMediaCacheNone, CacheTTL: time.Hour}, nil
		},
		Clock: e.clock, KV: testkit.NewKeyValueStore(e.clock), Processor: stubPreview{}, Logger: slog.New(slog.DiscardHandler),
		Keys: [][]byte{bytes.Repeat([]byte("k"), 32)}, BaseURL: "https://social.example",
	}
	if set != nil {
		set(e, &d)
	}
	p, err := content.NewMediaProxy(d)
	if err != nil {
		t.Fatal(err)
	}
	e.proxy = p
	return e
}

// add records the file remoteMP at rangeURL as a file of kind.
func (e *rangeEnv) add(kind domain.MediaType, f testkit.RemoteFile) {
	e.repo.files[remoteMP] = domain.RemoteMedia{MediaID: remoteMP, OwnerAccountID: ownerID, RemoteURL: rangeURL, DeclaredMediaType: kind}
	e.remote.Set(rangeURL, f)
}

// read opens a range of a variant of the file and reads it.
func (e *rangeEnv) read(t *testing.T, variant content.ProxyVariant, rng content.ByteRange) (*content.ProxiedMedia, []byte, error) {
	t.Helper()
	u, err := url.Parse(e.proxy.URL(remoteMP, variant))
	if err != nil {
		t.Fatal(err)
	}
	m, err := e.proxy.OpenRange(t.Context(), remoteMP, string(variant), u.Query().Get("sig"), rng)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = m.Body.Close() }()
	data, err := io.ReadAll(m.Body)
	return m, data, err
}

// TestMediaProxyRelaysRanges checks that a range is asked of the remote server and only that part
// served, with the type detected from the content whatever the server claims.
func TestMediaProxyRelaysRanges(t *testing.T) {
	t.Parallel()
	mp4, mp3 := numbered(mp4Start), numbered("ID3\x04\x00\x00\x00\x00\x00\x00\xFF\xFB\x90\x00")
	// The middle of the video looks like a page.
	copy(mp4[500:], "<!doctype html><script>alert(1)</script>")
	for _, file := range []struct {
		name        string
		kind        domain.MediaType
		body        []byte
		contentType string
	}{
		{"video", domain.MediaTypeVideo, mp4, "video/mp4"},
		{"gifv", domain.MediaTypeGIFV, mp4, "video/mp4"},
		{"audio", domain.MediaTypeAudio, mp3, "audio/mpeg"},
	} {
		for _, tc := range []struct {
			rng         content.ByteRange
			first, last int64
		}{
			{content.ByteRange{First: 0, Last: 0}, 0, 0},
			{content.ByteRange{First: 0, Last: 9}, 0, 9},
			{content.ByteRange{First: 0, Last: 999}, 0, 999},
			{content.ByteRange{First: 5, Last: 9}, 5, 9},
			{content.ByteRange{First: 500, Last: 509}, 500, 509},
			{content.ByteRange{First: 500, Last: -1}, 500, 1999},
			{content.ByteRange{First: 500, Last: 5000}, 500, 1999},
			{content.ByteRange{First: 0, Last: -1}, 0, 1999},
			{content.ByteRange{First: -1, Last: 10}, 1990, 1999},
			{content.ByteRange{First: -1, Last: 5000}, 0, 1999},
		} {
			t.Run(fmt.Sprintf("%s %+v", file.name, tc.rng), func(t *testing.T) {
				t.Parallel()
				e := newRangeEnv(t, nil)
				e.add(file.kind, testkit.RemoteFile{Body: file.body, ContentType: "text/html"})
				m, got, err := e.read(t, content.ProxyFull, tc.rng)
				if err != nil {
					t.Fatalf("OpenRange = %v", err)
				}
				if want := file.body[tc.first : tc.last+1]; !bytes.Equal(got, want) || m.Length != int64(len(want)) {
					t.Errorf("served %d bytes of a length of %d, want the bytes %d-%d", len(got), m.Length, tc.first, tc.last)
				}
				if want := (content.ServedRange{First: tc.first, Last: tc.last, Size: 2000}); m.Range == nil || *m.Range != want {
					t.Errorf("Range = %+v, want %+v", m.Range, want)
				}
				if m.ContentType != file.contentType || !m.AcceptRanges || m.MaxAge != time.Hour {
					t.Errorf("OpenRange = %s, AcceptRanges %v, MaxAge %v; want %s with ranges for an hour", m.ContentType, m.AcceptRanges, m.MaxAge, file.contentType)
				}
				for _, r := range e.remote.Requests(rangeURL) {
					if r == "" {
						t.Error("the whole file was asked of the remote server")
					}
				}
				if part := int(tc.last - tc.first + 1); e.remote.Sent(rangeURL) > part+domain.SniffHeadLength {
					t.Errorf("the remote server sent %d bytes for a part of %d", e.remote.Sent(rangeURL), part)
				}
			})
		}
	}
}

// TestMediaProxyServesWholeFilesForRanges checks what a range leaves whole: the file of a server
// that ignores it, an image, declared as one or not, and the small variant.
func TestMediaProxyServesWholeFilesForRanges(t *testing.T) {
	t.Parallel()
	mp4 := numbered(mp4Start)
	small, _ := stubPreview{}.Preview(t.Context(), pngData, media.Limits{}, media.Sizes{}, media.Request{})
	for _, tc := range []struct {
		name        string
		kind        domain.MediaType
		file        testkit.RemoteFile
		variant     content.ProxyVariant
		contentType string
		want        []byte
	}{
		{"server without ranges", domain.MediaTypeVideo, testkit.RemoteFile{Body: mp4, IgnoresRanges: true}, content.ProxyFull, "video/mp4", mp4},
		{"image", domain.MediaTypeImage, testkit.RemoteFile{Body: pngData}, content.ProxyFull, "image/png", pngData},
		{"image declared as a video", domain.MediaTypeVideo, testkit.RemoteFile{Body: pngData, ContentType: "video/mp4"}, content.ProxyFull, "image/png", pngData},
		{"small variant", domain.MediaTypeImage, testkit.RemoteFile{Body: pngData}, content.ProxySmall, small.ContentType, small.Data},
	} {
		for _, rng := range []content.ByteRange{{First: 0, Last: 9}, {First: 5, Last: 9}, {First: 80, Last: 89}, {First: 80, Last: -1}, {First: 0, Last: -1}, {First: -1, Last: 10}} {
			t.Run(fmt.Sprintf("%s %+v", tc.name, rng), func(t *testing.T) {
				t.Parallel()
				e := newRangeEnv(t, nil)
				e.add(tc.kind, tc.file)
				m, got, err := e.read(t, tc.variant, rng)
				if err != nil {
					t.Fatalf("OpenRange = %v", err)
				}
				if !bytes.Equal(got, tc.want) || m.Range != nil || m.ContentType != tc.contentType || m.AcceptRanges {
					t.Errorf("OpenRange = %d bytes, %+v; want the whole %s without ranges", len(got), m, tc.contentType)
				}
			})
		}
	}
}

// TestMediaProxyTellsWhetherItServesRanges checks AcceptRanges of a whole file.
func TestMediaProxyTellsWhetherItServesRanges(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		kind domain.MediaType
		file testkit.RemoteFile
		want bool
	}{
		"video of a server with ranges": {domain.MediaTypeVideo, testkit.RemoteFile{Body: numbered(mp4Start)}, true},
		"video of a server that refuses them": {domain.MediaTypeVideo, testkit.RemoteFile{Body: numbered(mp4Start), Alter: func(r *kernel.HTTPResponse) {
			r.Header.Set("Accept-Ranges", "none")
		}}, false},
		"image of a server with ranges": {domain.MediaTypeImage, testkit.RemoteFile{Body: pngData}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRangeEnv(t, nil)
			e.add(tc.kind, tc.file)
			u, _ := url.Parse(e.proxy.URL(remoteMP, content.ProxyFull))
			m, err := e.proxy.Open(t.Context(), remoteMP, "full", u.Query().Get("sig"))
			if err != nil {
				t.Fatal(err)
			}
			_ = m.Body.Close()
			if m.AcceptRanges != tc.want || m.Range != nil {
				t.Errorf("Open = %+v, want AcceptRanges %v and no Range", m, tc.want)
			}
		})
	}
}

// TestMediaProxyRefusesRangesWithoutBytes checks the ranges past the end, and that of the last 0
// bytes (RFC 9110 §14.1.2).
func TestMediaProxyRefusesRangesWithoutBytes(t *testing.T) {
	t.Parallel()
	for name, rng := range map[string]content.ByteRange{
		"from the size": {First: 2000, Last: -1}, "past the end": {First: 5000, Last: 5009}, "the last 0 bytes": {First: -1, Last: 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRangeEnv(t, nil)
			e.add(domain.MediaTypeVideo, testkit.RemoteFile{Body: numbered(mp4Start)})
			var refused *content.RangeNotSatisfiableError
			if _, _, err := e.read(t, content.ProxyFull, rng); !errors.As(err, &refused) || refused.Size != 2000 {
				t.Errorf("OpenRange = %v, want a RangeNotSatisfiableError of 2000 bytes", err)
			}
		})
	}
}

// TestMediaProxyRefusesRangesOfOtherFormats checks that content outside the allowed formats is not
// served by any of its parts, also when the part by itself looks like a video.
func TestMediaProxyRefusesRangesOfOtherFormats(t *testing.T) {
	t.Parallel()
	for name, start := range map[string]string{
		"html": "<!doctype html><script>alert(1)</script>",
		"svg":  `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
	} {
		body := numbered(start)
		copy(body[500:], mp4Start)
		for _, ignores := range []bool{false, true} {
			for _, rng := range []content.ByteRange{{First: 0, Last: 9}, {First: 5, Last: 9}, {First: 500, Last: 999}, {First: 500, Last: -1}, {First: 0, Last: -1}, {First: -1, Last: 1500}} {
				e := newRangeEnv(t, nil)
				e.add(domain.MediaTypeVideo, testkit.RemoteFile{Body: body, ContentType: "video/mp4", IgnoresRanges: ignores})
				for range 2 { // the second time with what the first remembered
					if m, _, err := e.read(t, content.ProxyFull, rng); !errors.Is(err, content.ErrNotFound) {
						t.Errorf("%s: OpenRange(%+v) = %+v, %v; want ErrNotFound", name, rng, m, err)
					}
				}
			}
		}
	}
}

// TestMediaProxyRefusesRangesAsWholeFiles checks that a range passes the same gates as the whole
// file, before any request.
func TestMediaProxyRefusesRangesAsWholeFiles(t *testing.T) {
	t.Parallel()
	seek := content.ByteRange{First: 500, Last: 509}
	for name, set := range map[string]func(e *rangeEnv, d *content.ProxyDeps){
		"domain of the account rejected": func(e *rangeEnv, _ *content.ProxyDeps) { e.rej["remote.example"] = true },
		"domain of the file rejected":    func(e *rangeEnv, _ *content.ProxyDeps) { e.rej["cdn.example"] = true },
		"federation mode":                func(_ *rangeEnv, d *content.ProxyDeps) { d.Federation = closedFederation{} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRangeEnv(t, set)
			e.add(domain.MediaTypeVideo, testkit.RemoteFile{Body: numbered(mp4Start)})
			if _, _, err := e.read(t, content.ProxyFull, seek); !errors.Is(err, content.ErrNotFound) {
				t.Errorf("OpenRange = %v, want ErrNotFound", err)
			}
			if r := e.remote.Requests(rangeURL); len(r) != 0 {
				t.Errorf("the remote server got the requests %q", r)
			}
		})
	}
	t.Run("signature", func(t *testing.T) {
		t.Parallel()
		e := newRangeEnv(t, nil)
		e.add(domain.MediaTypeVideo, testkit.RemoteFile{Body: numbered(mp4Start)})
		u, _ := url.Parse(e.proxy.URL(remoteMP, content.ProxySmall))
		for _, sig := range []string{"", "bad", u.Query().Get("sig")} {
			if _, err := e.proxy.OpenRange(t.Context(), remoteMP, "full", sig, seek); !errors.Is(err, content.ErrNotFound) {
				t.Errorf("OpenRange with the signature %q = %v, want ErrNotFound", sig, err)
			}
		}
		if r := e.remote.Requests(rangeURL); len(r) != 0 {
			t.Errorf("the remote server got the requests %q", r)
		}
	})
}

// TestMediaProxyRemembersTheTypeOfSeeks checks that the head of a file is asked once for
// RemoteMediaTypeTTL, and for each seek when no store remembers it.
func TestMediaProxyRemembersTheTypeOfSeeks(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		set    func(e *rangeEnv, d *content.ProxyDeps)
		second int // the requests of a second seek
	}{
		"a store":         {nil, 1},
		"no store":        {func(_ *rangeEnv, d *content.ProxyDeps) { d.KV = nil }, 2},
		"a failing store": {func(_ *rangeEnv, d *content.ProxyDeps) { d.KV = downKV{} }, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := numbered(mp4Start)
			e := newRangeEnv(t, tc.set)
			e.add(domain.MediaTypeVideo, testkit.RemoteFile{Body: body})
			seek := func(first int64, requests int) {
				t.Helper()
				before := len(e.remote.Requests(rangeURL))
				m, got, err := e.read(t, content.ProxyFull, content.ByteRange{First: first, Last: first + 9})
				if err != nil || m.ContentType != "video/mp4" || !bytes.Equal(got, body[first:first+10]) {
					t.Fatalf("OpenRange from %d = %+v, %q, %v; want the part as video/mp4", first, m, got, err)
				}
				if n := len(e.remote.Requests(rangeURL)) - before; n != requests {
					t.Errorf("the seek to %d sent %d requests, want %d", first, n, requests)
				}
			}
			seek(500, 2)
			seek(900, tc.second)
			e.clock.Advance(content.RemoteMediaTypeTTL)
			seek(1500, 2)

			// The type of one file is not taken for that of another.
			const page = "https://cdn.example/page"
			e.repo.files[remoteMP] = domain.RemoteMedia{MediaID: remoteMP, OwnerAccountID: ownerID, RemoteURL: page, DeclaredMediaType: domain.MediaTypeVideo}
			e.remote.Set(page, testkit.RemoteFile{Body: numbered("<!doctype html>"), ContentType: "video/mp4"})
			if _, _, err := e.read(t, content.ProxyFull, content.ByteRange{First: 500, Last: 509}); !errors.Is(err, content.ErrNotFound) {
				t.Errorf("OpenRange of a page = %v, want ErrNotFound", err)
			}
		})
	}
}

// openAltered reads the range 500-509 of a video whose type a seek before made known, and whose
// answers alter has changed since.
func openAltered(t *testing.T, body []byte, alter func(*kernel.HTTPResponse)) (*content.ProxiedMedia, []byte, error) {
	t.Helper()
	e := newRangeEnv(t, nil)
	e.add(domain.MediaTypeVideo, testkit.RemoteFile{Body: body})
	if _, _, err := e.read(t, content.ProxyFull, content.ByteRange{First: 900, Last: 909}); err != nil {
		t.Fatal(err)
	}
	e.remote.Set(rangeURL, testkit.RemoteFile{Body: body, Alter: alter})
	return e.read(t, content.ProxyFull, content.ByteRange{First: 500, Last: 509})
}

// TestMediaProxyRefusesInconsistentParts checks the answers of a remote server to a range.
func TestMediaProxyRefusesInconsistentParts(t *testing.T) {
	t.Parallel()
	const maxVideo = 100 << 20
	contentRange := func(v string) func(*kernel.HTTPResponse) {
		return func(r *kernel.HTTPResponse) { r.Header.Set("Content-Range", v) }
	}
	part := func(v, body string) func(*kernel.HTTPResponse) {
		return func(r *kernel.HTTPResponse) {
			r.Header.Set("Content-Range", v)
			r.Header.Set("Content-Length", strconv.Itoa(len(body)))
			r.Body = io.NopCloser(strings.NewReader(body))
		}
	}
	length := func(v string) func(*kernel.HTTPResponse) {
		return func(r *kernel.HTTPResponse) { r.Header.Set("Content-Length", v) }
	}
	status := func(v int) func(*kernel.HTTPResponse) {
		return func(r *kernel.HTTPResponse) { r.StatusCode = v }
	}
	for name, tc := range map[string]struct {
		alter func(*kernel.HTTPResponse)
		want  error // nil for a part that is served
	}{
		"consistent":             {nil, nil},
		"without Content-Length": {func(r *kernel.HTTPResponse) { r.Header.Del("Content-Length") }, nil},
		"later start":            {contentRange("bytes 501-510/2000"), content.ErrProxyUpstream},
		"start of the file":      {contentRange("bytes 0-9/2000"), content.ErrProxyUpstream},
		"end beyond the asked":   {part("bytes 500-599/2000", strings.Repeat("a", 100)), content.ErrProxyUpstream},
		"no Content-Range":       {func(r *kernel.HTTPResponse) { r.Header.Del("Content-Range") }, content.ErrProxyUpstream},
		"no size":                {contentRange("bytes 500-509"), content.ErrProxyUpstream},
		"size not a number":      {contentRange("bytes 500-509/x"), content.ErrProxyUpstream},
		"another unit":           {contentRange("items 500-509/2000"), content.ErrProxyUpstream},
		"no unit":                {contentRange("500-509/2000"), content.ErrProxyUpstream},
		"backwards":              {part("bytes 500-499/2000", ""), content.ErrProxyUpstream},
		"end past the size":      {contentRange("bytes 500-509/505"), content.ErrProxyUpstream},
		"overflowing size":       {contentRange("bytes 500-509/99999999999999999999"), content.ErrProxyUpstream},
		"negative start":         {contentRange("bytes -500-509/2000"), content.ErrProxyUpstream},
		"no part":                {contentRange("bytes */2000"), content.ErrProxyUpstream},
		"shorter Content-Length": {length("5"), content.ErrProxyUpstream},
		"longer Content-Length":  {length("15"), content.ErrProxyUpstream},
		"file of the limit":      {contentRange("bytes 500-509/" + strconv.Itoa(maxVideo)), nil},
		"file over the limit":    {contentRange("bytes 500-509/" + strconv.Itoa(maxVideo+1)), content.ErrNotFound},
		"server error":           {status(http.StatusServiceUnavailable), content.ErrProxyUpstream},
		"gone since":             {status(http.StatusGone), content.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := numbered(mp4Start)
			m, got, err := openAltered(t, body, tc.alter)
			if !errors.Is(err, tc.want) {
				t.Errorf("OpenRange = %+v, %v; want %v", m, err, tc.want)
			}
			if tc.want == nil && !bytes.Equal(got, body[500:510]) {
				t.Errorf("OpenRange = %q, %v; want the part", got, err)
			}
		})
	}
}

// TestMediaProxyChecksTheLengthOfParts checks a part whose body does not have the length of its
// Content-Range, which only reading can find: a shorter one fails, and nothing past a longer one
// is served.
func TestMediaProxyChecksTheLengthOfParts(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		length int
		end    error
	}{
		"ends early": {4, io.EOF}, "is cut": {4, io.ErrUnexpectedEOF}, "goes on": {20, io.EOF},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := numbered(mp4Start)
			_, got, err := openAltered(t, body, func(r *kernel.HTTPResponse) {
				r.Header.Del("Content-Length")
				r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body[500:500+tc.length]), iotest.ErrReader(tc.end)))
			})
			if tc.length < 10 && err == nil {
				t.Errorf("a part of %d of 10 bytes was read as %q without an error", tc.length, got)
			}
			if !bytes.HasPrefix(body[500:510], got) {
				t.Errorf("read %q, past the part %q", got, body[500:510])
			}
		})
	}
}
