// SPDX-License-Identifier: AGPL-3.0-only

package web_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mycroblog/my/internal/interface/web"
)

// maxShareField is the length at which the share target cuts each of title, text and url.
const maxShareField = 16 << 10

// sharePart is a part of a posted share; a part with a filename is a file.
type sharePart struct {
	name, filename, value string
}

// shareForm encodes parts as multipart/form-data and returns the body and its Content-Type.
func shareForm(t *testing.T, parts ...sharePart) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, p := range parts {
		var (
			pw  interface{ Write([]byte) (int, error) }
			err error
		)
		if p.filename != "" {
			pw, err = w.CreateFormFile(p.name, p.filename)
		} else {
			pw, err = w.CreateFormField(p.name)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pw.Write([]byte(p.value)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, w.FormDataContentType()
}

// postShare posts body as contentType to the share target and returns the query of the share
// page it is sent to, after checking that it is sent there by a 303 that no cache keeps.
func postShare(t *testing.T, mux http.Handler, body *bytes.Buffer, contentType string) url.Values {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, web.PathShare, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST %s = %d %s, want 303", web.PathShare, rec.Code, rec.Body)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("Location %q: %v", rec.Header().Get("Location"), err)
	}
	if loc.Scheme != "" || loc.Host != "" || loc.Path != web.PathShare || loc.Fragment != "" {
		t.Fatalf("Location = %q, want the share page %s", loc, web.PathShare)
	}
	return loc.Query()
}

// TestManifestShareTarget checks that the manifest declares the share target that the installed
// client is offered in the system's share sheet by: links, text and media, posted to the share page.
func TestManifestShareTarget(t *testing.T) {
	_, mux := newHandler(t, web.Options{})
	rec := get(mux, web.PathWebManifest, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest = %d", rec.Code)
	}
	var m struct {
		ShareTarget *json.RawMessage `json:"share_target"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.ShareTarget == nil {
		t.Fatalf("manifest has no share_target: %s", rec.Body)
	}
	var got, want any
	if err := json.Unmarshal(*m.ShareTarget, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"action": "/share", "method": "POST", "enctype": "multipart/form-data",
		"params": {"title": "title", "text": "text", "url": "url",
			"files": [{"name": "media", "accept": ["image/*", "video/*", "audio/*"]}]}}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("share_target = %s, want %v", *m.ShareTarget, want)
	}
}

// TestShareWithoutServiceWorker checks that a share no service worker took opens the share page
// filled with its title, text and link, and drops its files.
func TestShareWithoutServiceWorker(t *testing.T) {
	_, mux := newHandler(t, web.Options{})
	tests := []struct {
		name  string
		parts []sharePart
		want  url.Values
	}{
		{
			"a link and text, with an image",
			[]sharePart{
				{name: "title", value: "A page"},
				{name: "text", value: "Read this & that?"},
				{name: "url", value: "https://example.com/a?b=c#d"},
				{name: "media", filename: "cat.png", value: "png bytes"},
			},
			url.Values{"title": {"A page"}, "text": {"Read this & that?"}, "url": {"https://example.com/a?b=c#d"}},
		},
		{
			"text only",
			[]sharePart{{name: "text", value: "hello\nworld"}},
			url.Values{"text": {"hello\nworld"}},
		},
		{
			"trimmed, empty ones left out",
			[]sharePart{
				{name: "title", value: "   "},
				{name: "text", value: ""},
				{name: "url", value: "  https://example.com/  \n"},
			},
			url.Values{"url": {"https://example.com/"}},
		},
		{
			"the first of each name",
			[]sharePart{
				{name: "text", value: "first"},
				{name: "text", value: "second"},
				{name: "title", value: "one"},
				{name: "title", value: "two"},
			},
			url.Values{"text": {"first"}, "title": {"one"}},
		},
		{
			"files and other names are not carried",
			[]sharePart{
				{name: "media", filename: "clip.mp4", value: "mp4 bytes"},
				{name: "url", filename: "link.txt", value: "https://example.com/file"},
				{name: "body", value: "not a share field"},
				{name: "status", value: "not a share field"},
			},
			url.Values{},
		},
		{
			"nothing",
			nil,
			url.Values{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, ct := shareForm(t, tt.parts...)
			if got := postShare(t, mux, body, ct); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("share page query = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestShareCutsLongFields checks that each field is cut at 16 KiB, at a character's boundary.
func TestShareCutsLongFields(t *testing.T) {
	_, mux := newHandler(t, web.Options{})
	ascii := strings.Repeat("a", maxShareField+100)
	wide := strings.Repeat("あ", maxShareField/3+100) // 3 bytes each, so 16 KiB falls inside one
	body, ct := shareForm(t, sharePart{name: "text", value: ascii}, sharePart{name: "title", value: wide})
	q := postShare(t, mux, body, ct)
	if got := q.Get("text"); got != ascii[:maxShareField] {
		t.Errorf("text is %d bytes, want the first %d", len(got), maxShareField)
	}
	title := q.Get("title")
	if len(title) > maxShareField || len(title) < maxShareField-utf8.UTFMax || !utf8.ValidString(title) || !strings.HasPrefix(wide, title) {
		t.Errorf("title is %d bytes (valid UTF-8 %v), want a prefix of at most %d bytes cut between characters",
			len(title), utf8.ValidString(title), maxShareField)
	}
}

// TestShareReadsAtMostOneMebibyte checks that the fields before the first MiB of the body are
// carried and those after it are not, so that a large file does not hold the share up.
func TestShareReadsAtMostOneMebibyte(t *testing.T) {
	_, mux := newHandler(t, web.Options{})
	body, ct := shareForm(t,
		sharePart{name: "title", value: "before"},
		sharePart{name: "media", filename: "big.mp4", value: strings.Repeat("v", 2<<20)},
		sharePart{name: "text", value: "after"},
	)
	if got, want := postShare(t, mux, body, ct), (url.Values{"title": {"before"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("share page query = %q, want %q", got, want)
	}
}

// TestShareThatIsNotAForm checks that a body that is not multipart/form-data, or a broken one,
// opens the share page empty.
func TestShareThatIsNotAForm(t *testing.T) {
	_, mux := newHandler(t, web.Options{})
	tests := []struct {
		name, contentType, body string
	}{
		{"url-encoded", "application/x-www-form-urlencoded", "title=A+page&text=hi&url=https%3A%2F%2Fexample.com%2F"},
		{"JSON", "application/json", `{"title": "A page", "text": "hi"}`},
		{"no Content-Type", "", "title=A+page"},
		{"multipart without a boundary", "multipart/form-data", "title=A+page"},
		{"broken multipart", "multipart/form-data; boundary=xyz", "title=A+page, and no boundary"},
		{"multipart with a broken part", "multipart/form-data; boundary=xyz", "--xyz\r\nnot a header line\r\n\r\nhi\r\n--xyz--\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := postShare(t, mux, bytes.NewBufferString(tt.body), tt.contentType); len(got) != 0 {
				t.Errorf("share page query = %q, want none", got)
			}
		})
	}
}

// TestSharePage checks that the share page itself is still the SPA's shell.
func TestSharePage(t *testing.T) {
	_, mux := newHandler(t, web.Options{})
	rec := get(mux, web.PathShare+"?text=hi&url=https%3A%2F%2Fexample.com%2F", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="root"`) {
		t.Errorf("GET %s = %d, want the shell", web.PathShare, rec.Code)
	}
}
