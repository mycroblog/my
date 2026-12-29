// SPDX-License-Identifier: AGPL-3.0-only

package testkit

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
)

// RemoteFile is a file of RemoteFiles.
type RemoteFile struct {
	Body []byte
	// ContentType is what the server claims, whatever Body is.
	ContentType string
	// IgnoresRanges makes the server answer a Range with the whole file.
	IgnoresRanges bool
	// Alter, when set, changes each answer before the client gets it.
	Alter func(*kernel.HTTPResponse)
}

// RemoteFiles is a kernel.HTTPClient of remote servers that serve files, with byte ranges as
// net/http serves them (RFC 9110 §14), and records the requests.
type RemoteFiles struct {
	mu       sync.Mutex
	files    map[string]RemoteFile
	requests map[string][]string
	sent     map[string]int
}

// NewRemoteFiles returns servers without files.
func NewRemoteFiles() *RemoteFiles {
	return &RemoteFiles{files: map[string]RemoteFile{}, requests: map[string][]string{}, sent: map[string]int{}}
}

// Set serves f at url, in the place of what was there.
func (r *RemoteFiles) Set(url string, f RemoteFile) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files[url] = f
}

// Requests returns the Range header of every request for url, "" for a request of the whole file.
func (r *RemoteFiles) Requests(url string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.requests[url]...)
}

// Sent returns how many bytes of bodies the answers for url had.
func (r *RemoteFiles) Sent(url string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sent[url]
}

// Do implements kernel.HTTPClient.
func (r *RemoteFiles) Do(ctx context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.files[req.URL]
	if !ok {
		return nil, fmt.Errorf("testkit: no remote file %s", req.URL)
	}
	rng := req.Header.Get("Range")
	r.requests[req.URL] = append(r.requests[req.URL], rng)

	in, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, http.NoBody)
	if err != nil {
		return nil, err
	}
	if rng != "" && !f.IgnoresRanges {
		in.Header.Set("Range", rng)
	}
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", f.ContentType)
	http.ServeContent(rec, in, "", time.Time{}, bytes.NewReader(f.Body))
	r.sent[req.URL] += rec.Body.Len()
	out := rec.Result()
	if f.IgnoresRanges {
		out.Header.Del("Accept-Ranges")
	}
	resp := &kernel.HTTPResponse{StatusCode: out.StatusCode, Header: out.Header, URL: req.URL, Body: out.Body}
	if f.Alter != nil {
		f.Alter(resp)
	}
	return resp, nil
}
