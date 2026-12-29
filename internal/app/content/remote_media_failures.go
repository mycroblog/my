// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/content"
)

const (
	// RemoteMediaFailureLimit is how many fetches in a row of a remote media file may fail on its
	// server (ErrProxyUpstream) before the media proxy gives the file up for RemoteMediaGiveUpTTL.
	RemoteMediaFailureLimit = 3
	// RemoteMediaGiveUpTTL is how long the proxy answers for a file given up without a request to its
	// server.
	RemoteMediaGiveUpTTL = time.Hour
	// RemoteMediaFailureTTL is how long after the last failure the count below the limit is kept:
	// long enough to give up a file that is asked for about once an hour.
	RemoteMediaFailureTTL = 24 * time.Hour
	// RemoteMediaFailureNamespace is the KeyValueStore namespace of the count, in decimal, keyed by
	// the SHA-256 of the URL.
	RemoteMediaFailureNamespace = "content.remote_media_failure"
)

// errRemoteMediaGivenUp is the ErrProxyUpstream of a file that was given up: nothing was requested.
var errRemoteMediaGivenUp = fmt.Errorf("given up after %d failures: %w", RemoteMediaFailureLimit, ErrProxyUpstream)

// remoteMediaFailures is what is remembered of the failures of one file when its fetch starts. A nil
// one records nothing.
type remoteMediaFailures struct {
	p   *MediaProxy
	m   content.RemoteMedia
	old []byte // the stored count, nil for none
	n   int
}

// failuresOf reads the failures of m before a fetch. It fails with errRemoteMediaGivenUp while m is
// given up. Without a store, or with one that fails, it returns nil: the file is fetched all the same.
func (p *MediaProxy) failuresOf(ctx context.Context, m content.RemoteMedia) (*remoteMediaFailures, error) {
	if p.d.KV == nil {
		return nil, nil
	}
	f := &remoteMediaFailures{p: p, m: m}
	old, err := p.d.KV.Get(ctx, RemoteMediaFailureNamespace, linkCardKey(m.RemoteURL))
	switch {
	case errors.Is(err, kernel.ErrKeyNotFound):
		return f, nil
	case err != nil:
		f.warn(ctx, "read", err)
		return nil, nil
	}
	f.old = old
	f.n, _ = strconv.Atoi(string(old))
	if f.n >= RemoteMediaFailureLimit {
		return nil, fmt.Errorf("proxy media %s: %w", m.MediaID, errRemoteMediaGivenUp)
	}
	return f, nil
}

// failed counts a fetch that ended with err, unless err is not a failure of the remote server or ctx,
// the caller's, is over. Fetches that ran at once count as one, since each replaces the count
// that it started from.
func (f *remoteMediaFailures) failed(ctx context.Context, err error) {
	if f == nil || !errors.Is(err, ErrProxyUpstream) || ctx.Err() != nil {
		return
	}
	n, ttl := f.n+1, RemoteMediaFailureTTL
	if n >= RemoteMediaFailureLimit {
		ttl = RemoteMediaGiveUpTTL
	}
	swapped, serr := f.p.d.KV.CompareAndSwap(ctx, RemoteMediaFailureNamespace, linkCardKey(f.m.RemoteURL), f.old, []byte(strconv.Itoa(n)), ttl)
	switch {
	case serr != nil:
		f.warn(ctx, "write", serr)
	case swapped && n >= RemoteMediaFailureLimit:
		f.p.d.Logger.InfoContext(ctx, "remote media given up", slog.String("media_id", f.m.MediaID),
			slog.Int("failures", n), slog.Duration("for", ttl), slog.Any("error", err))
	}
}

// succeeded clears the count, if there is one.
func (f *remoteMediaFailures) succeeded(ctx context.Context) {
	if f == nil || f.old == nil {
		return
	}
	if err := f.p.d.KV.Delete(ctx, RemoteMediaFailureNamespace, linkCardKey(f.m.RemoteURL)); err != nil {
		f.warn(ctx, "clear", err)
	}
}

func (f *remoteMediaFailures) warn(ctx context.Context, op string, err error) {
	if ctx.Err() != nil {
		return // the reader left
	}
	f.p.d.Logger.WarnContext(ctx, "remote media failure memory", slog.String("op", op), slog.String("media_id", f.m.MediaID), slog.Any("error", err))
}

// watchedBody calls end once with what ended the reads of r: nil at its end, or the error.
type watchedBody struct {
	r   io.Reader
	end func(err error)
}

func (b *watchedBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err != nil && b.end != nil {
		end := b.end
		b.end = nil
		if errors.Is(err, io.EOF) {
			end(nil)
		} else {
			end(err)
		}
	}
	return n, err
}
