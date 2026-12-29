// SPDX-License-Identifier: AGPL-3.0-only

package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
)

// RemoteMedia opens remote media files for the proxy. content.MediaProxy implements it.
type RemoteMedia interface {
	Open(ctx context.Context, mediaID, variant, sig string) (*content.ProxiedMedia, error)
	// OpenRange opens the part rng of a video or a sound, or the whole file as Open does when no
	// part can be served; it fails with a *content.RangeNotSatisfiableError for a part that has no byte.
	OpenRange(ctx context.Context, mediaID, variant, sig string, rng content.ByteRange) (*content.ProxiedMedia, error)
}

// ProxyOptions configure a ProxyHandler.
type ProxyOptions struct {
	Media RemoteMedia
	// Problem writes error responses; nil writes a plain-text body.
	Problem ProblemWriter
	// Logger logs unexpected errors; nil means slog.Default().
	Logger *slog.Logger
	// Errors receives the errors behind a 500 answer (ADR-0103 §2); nil reports nothing.
	Errors kernel.ErrorReporter
}

// ProxyHandler serves the media proxy: GET and HEAD of
// content.ProxyPathPrefix + "{media_id}/{variant}?sig=..." relay a remote media file from the
// instance's origin (ADR-0005 §10). A missing or wrong signature, an
// unknown file, a rejected domain, a refused destination, and content outside the allowed
// formats or over the size limit are all 404; a remote server that cannot be reached is 502.
//
// A GET with a Range of one part (RFC 9110 §14) of a video or a sound answers 206 with that part, or
// 416 when the file has no byte of it. Several parts, a malformed Range, and an If-Range, since no
// response has a validator to compare it with, get the whole file.
type ProxyHandler struct {
	o ProxyOptions
}

// NewProxy returns a ProxyHandler on o.
func NewProxy(o ProxyOptions) *ProxyHandler {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Errors == nil {
		o.Errors = kernel.NopErrorReporter{}
	}
	if o.Problem == nil {
		o.Problem = func(w http.ResponseWriter, _ *http.Request, status int) {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, http.StatusText(status), status)
		}
	}
	return &ProxyHandler{o: o}
}

// Register registers the handler on r. A GET pattern also matches HEAD; it is more specific
// than the pattern of the public blobs, so it wins over it.
func (h *ProxyHandler) Register(r Router) {
	r.Handle("GET "+content.ProxyPathPrefix+"{media_id}/{variant}", h)
}

// ServeHTTP implements http.Handler.
func (h *ProxyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m, err := h.open(r)
	unsatisfiable, isUnsatisfiable := errors.AsType[*content.RangeNotSatisfiableError](err)
	switch {
	case isUnsatisfiable:
		w.Header().Set("Content-Range", "bytes */"+strconv.FormatInt(unsatisfiable.Size, 10))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	case errors.Is(err, content.ErrNotFound):
		h.o.Logger.DebugContext(r.Context(), "media proxy refused", slog.Any("error", err))
		h.o.Problem(w, r, http.StatusNotFound)
		return
	case errors.Is(err, content.ErrProxyUpstream):
		h.o.Logger.InfoContext(r.Context(), "media proxy fetch failed", slog.Any("error", err))
		h.o.Problem(w, r, http.StatusBadGateway)
		return
	case err != nil:
		h.o.Logger.ErrorContext(r.Context(), "media proxy", slog.Any("error", err))
		h.o.Errors.Report(r.Context(), kernel.NewErrorEvent(err, "")) // the reporter names the route
		h.o.Problem(w, r, http.StatusInternalServerError)
		return
	}
	defer func() { _ = m.Body.Close() }()

	hd := w.Header()
	// The type detected from the content, never the remote server's (ADR-0019 §8).
	hd.Set("Content-Type", m.ContentType)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hd.Set("Cross-Origin-Resource-Policy", "cross-origin")
	hd.Set("Content-Disposition", "inline")
	hd.Set("Cache-Control", "public, max-age="+strconv.FormatInt(int64(m.MaxAge.Seconds()), 10))
	if m.Length >= 0 {
		hd.Set("Content-Length", strconv.FormatInt(m.Length, 10))
	}
	if m.AcceptRanges {
		hd.Set("Accept-Ranges", "bytes")
	}
	if r.Method == http.MethodHead {
		return
	}
	if p := m.Range; p != nil {
		hd.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", p.First, p.Last, p.Size))
		w.WriteHeader(http.StatusPartialContent)
	}
	if _, err := io.Copy(w, m.Body); err != nil {
		// The status is sent: abort the response, so that neither the client nor a CDN takes
		// a truncated file for the whole one.
		h.o.Logger.InfoContext(r.Context(), "media proxy relay aborted", slog.Any("error", err))
		panic(http.ErrAbortHandler)
	}
}

// open opens the file, or the part of it, that r asks for.
func (h *ProxyHandler) open(r *http.Request) (*content.ProxiedMedia, error) {
	id, variant, sig := r.PathValue("media_id"), r.PathValue("variant"), r.URL.Query().Get("sig")
	if rng, ok := requestedRange(r); ok {
		return h.o.Media.OpenRange(r.Context(), id, variant, sig, rng)
	}
	return h.o.Media.Open(r.Context(), id, variant, sig)
}

// requestedRange returns the one byte range that r asks for, and false when r gets the whole file.
func requestedRange(r *http.Request) (content.ByteRange, bool) {
	values := r.Header.Values("Range")
	if r.Method != http.MethodGet || len(values) != 1 || len(r.Header.Values("If-Range")) > 0 {
		return content.ByteRange{}, false
	}
	unit, spec, _ := strings.Cut(values[0], "=")
	first, last, ok := strings.Cut(strings.TrimSpace(spec), "-")
	if !ok || !strings.EqualFold(strings.TrimSpace(unit), "bytes") || first == "" && last == "" {
		return content.ByteRange{}, false
	}
	a, okA := bytePosition(first)
	b, okB := bytePosition(last)
	if !okA || !okB || a >= 0 && b >= 0 && b < a {
		return content.ByteRange{}, false
	}
	return content.ByteRange{First: a, Last: b}, true
}

// bytePosition parses a number of a range: -1 when it is absent, and the largest number for one that
// is larger. It reports false for anything but digits.
func bytePosition(s string) (int64, bool) {
	if s == "" {
		return -1, true
	}
	n, err := strconv.ParseUint(s, 10, 63)
	return int64(n), err == nil || errors.Is(err, strconv.ErrRange) // #nosec G115 -- parsed within 63 bits
}
