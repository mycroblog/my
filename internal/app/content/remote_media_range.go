// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/content"
)

const (
	// RemoteMediaTypeNamespace is the KeyValueStore namespace of the media types that the media proxy
	// detected for its answers to byte ranges, keyed by the SHA-256 of the URL.
	RemoteMediaTypeNamespace = "content.remote_media_type"
	// RemoteMediaTypeTTL is how long a detected type is remembered, so that seeking in a file does not
	// read its head again for each range.
	RemoteMediaTypeTTL = time.Hour
)

// ByteRange is a range of the bytes of a file as a client asks for it (RFC 9110 §14.1.2), before
// the length of the file is known.
type ByteRange struct {
	// First is the first byte asked for, or -1 for the last Last bytes of the file.
	First int64
	// Last is the last byte asked for, inclusive, or -1 for the end of the file. With a First of -1
	// it is how many bytes are asked for.
	Last int64
}

// ServedRange is the part of a file that a ProxiedMedia holds.
type ServedRange struct {
	// First and Last are the first and the last byte of the part, inclusive.
	First, Last int64
	// Size is the length of the whole file.
	Size int64
}

// RangeNotSatisfiableError reports a ByteRange that has no byte of the file.
type RangeNotSatisfiableError struct {
	// Size is the length of the whole file.
	Size int64
}

// Error implements error.
func (e *RangeNotSatisfiableError) Error() string {
	return fmt.Sprintf("content: the range has no byte of a file of %d bytes", e.Size)
}

// resolve returns the part that r asks for of a file of size bytes, and false when it has none.
func (r ByteRange) resolve(size int64) (ServedRange, bool) {
	s := ServedRange{First: r.First, Last: r.Last, Size: size}
	if r.First < 0 {
		s.First, s.Last = max(0, size-r.Last), size-1
	} else if r.Last < 0 || r.Last >= size {
		s.Last = size - 1
	}
	return s, s.First <= s.Last
}

// within returns r without the positions past limit, the most bytes a file may have.
func (r ByteRange) within(limit int64) ByteRange {
	switch {
	case r.Last < limit:
	case r.First < 0:
		r.Last = limit
	default:
		r.Last = -1
	}
	return r
}

// header returns the Range header that asks for r.
func (r ByteRange) header() string {
	first, last := "", ""
	if r.First >= 0 {
		first = strconv.FormatInt(r.First, 10)
	}
	if r.Last >= 0 {
		last = strconv.FormatInt(r.Last, 10)
	}
	return "bytes=" + first + "-" + last
}

// mediaHead is the range that tells the type of a file.
var mediaHead = ByteRange{First: 0, Last: content.SniffHeadLength - 1}

// wholeFile is the range from the start of a file to its end (bytes=0-).
var wholeFile = ByteRange{First: 0, Last: -1}

// hasHead reports whether r holds mediaHead.
func (r ByteRange) hasHead() bool {
	return r.First == 0 && (r.Last < 0 || r.Last >= mediaHead.Last)
}

// errNoUsableRange reports a remote server whose answer to a range cannot be served as a part, though
// the whole file may be: the caller fetches that instead.
var errNoUsableRange = errors.New("content: no usable range of the remote media file")

// OpenRange fetches the part rng of the full variant of a remote video or sound as Open does, with a
// ProxiedMedia.Range that tells the part. It returns the whole file, without a Range, for an image or
// another variant, and when the remote server does not serve the range. It fails with a
// *RangeNotSatisfiableError for a range that has no byte of the file.
func (p *MediaProxy) OpenRange(ctx context.Context, mediaID, variant, sig string, rng ByteRange) (*ProxiedMedia, error) {
	return p.openSigned(ctx, mediaID, variant, sig, fetchMode{keep: p.keepAfter, reader: true, rng: &rng})
}

// rangeable reports whether the proxy answers a byte range of m, unless its content is an image.
func rangeable(m content.RemoteMedia) bool {
	return m.DeclaredMediaType != content.MediaTypeImage && !isEmojiImage(m)
}

func isImageType(contentType string) bool { return strings.HasPrefix(contentType, "image/") }

// advertiseRanges completes pm.AcceptRanges: a copy or a file fetched whole can always seek.
func advertiseRanges(m content.RemoteMedia, pm *ProxiedMedia) {
	_, seeks := pm.Body.(io.Seeker)
	pm.AcceptRanges = (pm.AcceptRanges || seeks) && rangeable(m) && !isImageType(pm.ContentType)
}

// openRange serves the range of mode from the copy of m, if the policy keeps one, or else from the
// remote server. Without a copy yet, the range of the whole file, which players start with, leaves one
// as a request without a range does (openCached). Any other leaves none, since a copy needs the whole
// file and the reader of a small part would wait for it.
func (p *MediaProxy) openRange(ctx context.Context, m content.RemoteMedia, ttl time.Duration, cache bool, mode fetchMode) (*ProxiedMedia, error) {
	if cache && *mode.rng == wholeFile {
		pm, err := p.openCached(ctx, m, ttl, mode)
		if err != nil {
			return nil, err
		}
		return cutCopy(m, pm, wholeFile)
	}
	if cache {
		if pm, err := p.openCopy(ctx, m.RemoteURL, ttl, nil); err != nil {
			return nil, err
		} else if pm != nil {
			return cutCopy(m, pm, *mode.rng)
		}
	}
	pm, err := p.relayRange(ctx, m, *mode.rng)
	switch {
	case errors.Is(err, errNoUsableRange):
		mode.paced = mode.reader
		if pm, err = p.relay(ctx, m, ttl, mode); err != nil {
			return nil, err
		}
		pm.AcceptRanges = false // whatever the server says of itself
	case err != nil:
		return nil, err
	}
	pm.MaxAge = ttl
	return pm, nil
}

// cutCopy returns the part rng of the copy pm, or pm itself when it is an image or cannot seek.
func cutCopy(m content.RemoteMedia, pm *ProxiedMedia, rng ByteRange) (*ProxiedMedia, error) {
	seeker, ok := pm.Body.(io.Seeker)
	if !ok || isImageType(pm.ContentType) {
		return pm, nil
	}
	part, ok := rng.resolve(pm.Length)
	if !ok {
		_ = pm.Body.Close()
		return nil, fmt.Errorf("proxy media %s: %w", m.MediaID, &RangeNotSatisfiableError{Size: pm.Length})
	}
	if _, err := seeker.Seek(part.First, io.SeekStart); err != nil {
		_ = pm.Body.Close()
		return nil, fmt.Errorf("proxy media %s: seek: %w", m.MediaID, err)
	}
	pm.setPart(part, pm.Body, pm.Body)
	return pm, nil
}

// setPart makes pm the part of a file whose bytes r reads.
func (pm *ProxiedMedia) setPart(part ServedRange, r io.Reader, c io.Closer) {
	pm.Range, pm.AcceptRanges = &part, true
	pm.Length = part.Last - part.First + 1
	pm.Body = &partBody{r: r, c: c, left: pm.Length}
}

// relayRange requests rng of m from its server and relays the answer. It fails with errNoUsableRange
// when the whole file has to be fetched instead. The failures of the server count as those of
// fetch, up to the start of the body: the reader sets the pace of the rest.
func (p *MediaProxy) relayRange(ctx context.Context, m content.RemoteMedia, rng ByteRange) (*ProxiedMedia, error) {
	failures, err := p.failuresOf(ctx, m)
	if err != nil {
		return nil, err
	}
	pm, err := p.requestRange(ctx, m, rng)
	if err != nil {
		failures.failed(ctx, err)
		return nil, err
	}
	failures.succeeded(ctx)
	return pm, nil
}

// requestRange requests rng of m, after the head of the file when neither rng nor the memory of the
// proxy tells the type of the file, so that no part is served without a type detected from the content
// (ADR-0019 §8). A server that answers a request with the whole file ends it: that answer is served.
func (p *MediaProxy) requestRange(ctx context.Context, m content.RemoteMedia, rng ByteRange) (*ProxiedMedia, error) {
	limits, _ := kernel.DefaultHTTPLimits(kernel.HTTPPurposeVideo)
	rng = rng.within(limits.MaxBodyBytes)
	contentType := ""
	if !rng.hasHead() {
		// A range that no file within the limit satisfies is never sent: the head tells the length.
		// Servers answer such ones wrongly (bytes=-0), which would count as their failures.
		_, possible := rng.resolve(limits.MaxBodyBytes)
		if possible {
			contentType = p.rememberedType(ctx, m)
		}
		if contentType == "" {
			a, err := p.askRange(ctx, m, mediaHead)
			if err != nil {
				return nil, err
			}
			if a.whole != nil {
				return a.whole.relayed()
			}
			contentType, _, err = p.detectPart(ctx, m, a)
			_ = a.body.Close()
			if err != nil {
				return nil, err
			}
			if _, ok := rng.resolve(a.part.Size); !ok && !isImageType(contentType) {
				return nil, fmt.Errorf("proxy media %s: %w", m.MediaID, &RangeNotSatisfiableError{Size: a.part.Size})
			}
		}
		if isImageType(contentType) {
			return nil, errNoUsableRange
		}
	}

	a, err := p.askRange(ctx, m, rng)
	if err != nil {
		return nil, err
	}
	if a.whole != nil {
		return a.whole.relayed()
	}
	body := io.Reader(a.body)
	if contentType == "" {
		var head []byte
		contentType, head, err = p.detectPart(ctx, m, a)
		if err == nil && isImageType(contentType) {
			err = errNoUsableRange
		}
		if err != nil {
			_ = a.body.Close()
			return nil, err
		}
		body = io.MultiReader(bytes.NewReader(head), body)
	}
	pm := &ProxiedMedia{ContentType: contentType}
	pm.setPart(a.part, body, a.body)
	return pm, nil
}

// relayed returns the whole file that a server sent in answer to a range.
func (f *fetchedMedia) relayed() (*ProxiedMedia, error) {
	if f.kind == content.MediaTypeImage {
		_ = f.body.Close()
		return nil, errNoUsableRange // relay knows how to serve an image
	}
	return &ProxiedMedia{ContentType: f.contentType, Length: f.length, Body: f.body}, nil
}

// rangeAnswer is the answer of a remote server to a range: a part of the file, or the whole file.
type rangeAnswer struct {
	whole *fetchedMedia
	part  ServedRange
	body  io.ReadCloser // of part
}

// askRange requests rng of m and checks the answer: a part has to be the one asked for, or its start,
// of a file within the size limit.
func (p *MediaProxy) askRange(ctx context.Context, m content.RemoteMedia, rng ByteRange) (*rangeAnswer, error) {
	resp, err := p.get(ctx, m, http.Header{"Range": {rng.header()}})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		f, err := p.whole(m, resp)
		if err != nil {
			return nil, err
		}
		return &rangeAnswer{whole: f}, nil
	}
	part, err := checkPart(m, rng, resp)
	if err != nil {
		_ = resp.Body.Close()
		return nil, err
	}
	return &rangeAnswer{part: part, body: &partBody{r: resp.Body, c: resp.Body, left: part.Last - part.First + 1}}, nil
}

// checkPart checks a 206 or 416 answer to rng and returns the part that a 206 holds.
func checkPart(m content.RemoteMedia, rng ByteRange, resp *kernel.HTTPResponse) (ServedRange, error) {
	value := resp.Header.Get("Content-Range")
	inconsistent := func() error {
		return fmt.Errorf("proxy media %s: status %d with the Content-Range %q for %s: %w", m.MediaID, resp.StatusCode, value, rng.header(), ErrProxyUpstream)
	}
	unsatisfied := resp.StatusCode == http.StatusRequestedRangeNotSatisfiable
	if unsatisfied && value == "" {
		return ServedRange{}, errNoUsableRange // it does not tell the length, which the client needs
	}
	got, ok := parseContentRange(value)
	switch {
	case !ok, unsatisfied != (got.First < 0):
		return ServedRange{}, inconsistent()
	case got.Size < 0:
		return ServedRange{}, errNoUsableRange // the length cannot be checked against the limit
	}
	limits, _ := kernel.DefaultHTTPLimits(kernel.HTTPPurposeVideo)
	if got.Size > limits.MaxBodyBytes {
		return ServedRange{}, fmt.Errorf("proxy media %s: %d bytes: %w: %w", m.MediaID, got.Size, ErrNotFound, kernel.ErrResponseTooLarge)
	}
	want, satisfiable := rng.resolve(got.Size)
	switch {
	case unsatisfied && satisfiable, !unsatisfied && !satisfiable:
		return ServedRange{}, inconsistent()
	case got.Size == 0:
		return ServedRange{}, fmt.Errorf("proxy media %s: empty: %w: %w", m.MediaID, ErrNotFound, ErrUnsupportedRemoteMedia)
	case unsatisfied:
		return ServedRange{}, fmt.Errorf("proxy media %s: %w", m.MediaID, &RangeNotSatisfiableError{Size: got.Size})
	case got.First != want.First || got.Last > want.Last:
		// A server may send less than it was asked for (RFC 9110 §15.3.7), but nothing else.
		return ServedRange{}, inconsistent()
	}
	if ce := resp.Header.Get("Content-Encoding"); ce != "" && !strings.EqualFold(ce, "identity") {
		return ServedRange{}, errNoUsableRange // a part of the encoded file
	}
	if cl := resp.Header.Get("Content-Length"); cl != "" && cl != strconv.FormatInt(got.Last-got.First+1, 10) {
		return ServedRange{}, inconsistent()
	}
	return got, nil
}

// parseContentRange parses a Content-Range of bytes (RFC 9110 §14.4). An unsatisfied range has a First
// and a Last of -1, and an unknown length a Size of -1; not both.
func parseContentRange(value string) (ServedRange, bool) {
	unit, rest, _ := strings.Cut(strings.TrimSpace(value), " ")
	positions, size, ok := strings.Cut(rest, "/")
	if !ok || !strings.EqualFold(unit, "bytes") {
		return ServedRange{}, false
	}
	r := ServedRange{First: -1, Last: -1, Size: -1}
	if size != "*" {
		n, err := strconv.ParseUint(size, 10, 63)
		if err != nil {
			return ServedRange{}, false
		}
		r.Size = int64(n) // #nosec G115 -- parsed within 63 bits
	}
	if positions == "*" {
		return r, r.Size >= 0
	}
	first, last, _ := strings.Cut(positions, "-")
	a, errA := strconv.ParseUint(first, 10, 63)
	b, errB := strconv.ParseUint(last, 10, 63)
	r.First, r.Last = int64(a), int64(b) // #nosec G115 -- parsed within 63 bits
	return r, errA == nil && errB == nil && r.First <= r.Last && (r.Size < 0 || r.Last < r.Size)
}

// detectPart detects the type of m from the head of a, a part from the start of the file, remembers
// it, and returns it with the bytes it read.
func (p *MediaProxy) detectPart(ctx context.Context, m content.RemoteMedia, a *rangeAnswer) (contentType string, head []byte, err error) {
	need := min(content.SniffHeadLength, a.part.Size)
	if a.part.Last+1 < need {
		return "", nil, errNoUsableRange // the server sent too little to tell
	}
	head = make([]byte, need)
	if _, err := io.ReadFull(a.body, head); err != nil {
		return "", nil, readError(m, err)
	}
	contentType, _ = content.SniffRemoteMedia(head)
	if contentType == "" {
		return "", nil, fmt.Errorf("proxy media %s: %w: %w", m.MediaID, ErrNotFound, ErrUnsupportedRemoteMedia)
	}
	p.rememberType(ctx, m, contentType)
	return contentType, head, nil
}

// rememberedType returns the type that rememberType kept for m, or "" for none.
func (p *MediaProxy) rememberedType(ctx context.Context, m content.RemoteMedia) string {
	if p.d.KV == nil {
		return ""
	}
	v, err := p.d.KV.Get(ctx, RemoteMediaTypeNamespace, linkCardKey(m.RemoteURL))
	if err != nil {
		if !errors.Is(err, kernel.ErrKeyNotFound) {
			p.warnType(ctx, "read", m, err)
		}
		return ""
	}
	return string(v)
}

// rememberType keeps the detected type of m for RemoteMediaTypeTTL.
func (p *MediaProxy) rememberType(ctx context.Context, m content.RemoteMedia, contentType string) {
	if p.d.KV == nil {
		return
	}
	if err := p.d.KV.Set(ctx, RemoteMediaTypeNamespace, linkCardKey(m.RemoteURL), []byte(contentType), RemoteMediaTypeTTL); err != nil {
		p.warnType(ctx, "write", m, err)
	}
}

func (p *MediaProxy) warnType(ctx context.Context, op string, m content.RemoteMedia, err error) {
	if ctx.Err() != nil {
		return // the reader left
	}
	p.d.Logger.WarnContext(ctx, "remote media type memory", slog.String("op", op), slog.String("media_id", m.MediaID), slog.Any("error", err))
}

// partBody reads exactly left bytes of r: it ends after them, and fails with io.ErrUnexpectedEOF when r
// ends before.
type partBody struct {
	r    io.Reader
	c    io.Closer
	left int64
}

func (b *partBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.r.Read(p)
	b.left -= int64(n)
	if errors.Is(err, io.EOF) && b.left > 0 {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

func (b *partBody) Close() error { return b.c.Close() }
