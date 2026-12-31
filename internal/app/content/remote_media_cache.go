// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mycroblog/my/internal/app/blob"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// RemoteMediaPolicy is the remote_media_policy instance setting (FR-409, ADR-0005): which
// remote media files the media proxy keeps a copy of.
type RemoteMediaPolicy string

// Values of RemoteMediaPolicy.
const (
	// RemoteMediaCacheNone keeps no copy: the proxy relays every request.
	RemoteMediaCacheNone RemoteMediaPolicy = "none"
	// RemoteMediaCacheAvatars keeps the avatars, headers, and custom emoji images.
	RemoteMediaCacheAvatars RemoteMediaPolicy = "avatars"
	// RemoteMediaCacheAll keeps every remote media file.
	RemoteMediaCacheAll RemoteMediaPolicy = "all"
)

// ProxySettings are the instance settings of the media proxy.
type ProxySettings struct {
	Policy RemoteMediaPolicy
	// CacheTTL is remote_media_cache_ttl_seconds: how long a copy is kept, and the max-age of the
	// proxy's responses.
	CacheTTL time.Duration
	// MaxCacheSize bounds the total size of the cache in bytes; zero means
	// DefaultRemoteMediaCacheMaxSize. The cleanup deletes the least recently accessed copies
	// over it.
	MaxCacheSize int64
}

const (
	// JobCleanupRemoteMedia deletes the copies of the remote media cache past their expiry and
	// those over the size limit (FR-803); no payload.
	JobCleanupRemoteMedia = "media.purge_remote_cache"
	// DefaultRemoteMediaCacheMaxSize is the default size limit of the remote media cache.
	DefaultRemoteMediaCacheMaxSize int64 = 1 << 30
	// cacheCleanupTime bounds a run of JobCleanupRemoteMedia: it starts no batch after it, so that the
	// run ends well within the lease of its job (queue.DefaultLease).
	cacheCleanupTime = 2 * time.Minute
	// remoteMediaPrefix starts the private blob keys of the cached copies.
	remoteMediaPrefix = "remote/"
	// cacheTouchInterval is the granularity of last_accessed_at: a copy served again within it
	// is not written again, so that serving a copy rarely writes to the database.
	cacheTouchInterval = time.Hour
	// expiredCopyLimit is how long after its expiry a copy may still be served while it is fetched
	// again. JobCleanupRemoteMedia, which runs every hour, usually deletes it before.
	expiredCopyLimit = 2 * time.Hour
	// expiredCopyMaxAge is the max-age of a response with an expired copy.
	expiredCopyMaxAge = time.Minute
)

// refresher returns what enqueues the JobPrefetchRemoteImage that fetches m again, or nil when that
// job would not: for the image of a link card, which has no owner, and for a file not declared an
// image.
func (p *MediaProxy) refresher(m content.RemoteMedia) func(ctx context.Context) error {
	if p.d.Outbox == nil || m.OwnerAccountID == "" || m.DeclaredMediaType != content.MediaTypeImage {
		return nil
	}
	return func(ctx context.Context) error {
		return p.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return p.d.Outbox.EnqueueTx(ctx, tx, prefetchRemoteImageJob(m.MediaID)) })
	}
}

// RegisterJobs registers the cleanup of the remote media cache on reg and its hourly schedule on
// sched.
func (p *MediaProxy) RegisterJobs(reg *queue.JobHandlerRegistry, sched *queue.Scheduler) {
	reg.Register(JobCleanupRemoteMedia, func(ctx context.Context, _ queue.Job) queue.Result {
		if _, err := p.CleanupCache(ctx); err != nil {
			return queue.Retry(0, err)
		}
		return queue.Done()
	})
	sched.Add(queue.Schedule{Name: JobCleanupRemoteMedia, Every: DefaultCleanupInterval, Job: queue.NewJob{Type: JobCleanupRemoteMedia}})
}

// cacheable reports whether the policy keeps a copy of m: every file under all, and under
// avatars the files that a profile uses as its avatar or header or a custom emoji as its image.
func (p *MediaProxy) cacheable(ctx context.Context, m content.RemoteMedia, policy RemoteMediaPolicy) (bool, error) {
	if p.d.Blobs == nil || p.d.UnitOfWork == nil || p.d.Clock == nil {
		return false, nil
	}
	switch policy {
	case RemoteMediaCacheAll:
		return true, nil
	case RemoteMediaCacheAvatars:
		if p.d.ProfileImages != nil {
			ok, err := p.d.ProfileImages.IsMediaReferenced(ctx, m.MediaID)
			if err != nil || ok {
				return ok, err
			}
		}
		return p.d.Repository.IsCustomEmojiImage(ctx, m.MediaID)
	default:
		return false, nil
	}
}

// remoteMediaKey returns a new blob key for a copy of a remote URL (or of its small variant): the
// SHA-256 of the URL and a random part. Each copy has a key of its own, so that the cleanup of
// an expired copy never deletes the blob of the copy that a refresh wrote in its place.
func remoteMediaKey(remoteURL string) string {
	sum := sha256.Sum256([]byte(remoteURL))
	return remoteMediaPrefix + hex.EncodeToString(sum[:]) + "-" + strings.ToLower(rand.Text())
}

// openCached serves the copy of m while it has not expired, and otherwise fetches the file and
// serves it while a copy is kept for ttl. The file is read whole into a spool (media.Spool, a
// temporary file) before anything is served, so that a file over the size limit or cut short is
// neither sent nor kept; the response is served from the spool, and the copy is written from it
// by mode.keep: after the response (keepAfter), so that the response waits for no write to the blob
// store, or before openCached returns (keepNow).
func (p *MediaProxy) openCached(ctx context.Context, m content.RemoteMedia, ttl time.Duration, mode fetchMode) (*ProxiedMedia, error) {
	if pm, err := p.openCopy(ctx, m.RemoteURL, ttl, nil); pm != nil || err != nil {
		if err == nil {
			err = p.checkEmojiCopy(m, pm)
		}
		if err != nil {
			return nil, err
		}
		return pm, nil
	}
	f, err := p.fetch(ctx, m, mode.timeout)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.body.Close() }()
	sp, err := media.WriteSpool(func(w io.Writer) error {
		_, err := io.Copy(w, f.body)
		return err
	})
	switch {
	case errors.Is(err, media.ErrSpool):
		return nil, fmt.Errorf("proxy media %s: %w", m.MediaID, err)
	case err != nil:
		return nil, readError(m, err)
	}
	s := &sharedSpool{sp: sp}
	s.refs.Store(2)
	if err := mode.keep(ctx, m.MediaID, m.RemoteURL, io.NewSectionReader(sp, 0, int64(sp.Len())), f.contentType, ttl, s.release); err != nil {
		s.release() // nothing is served from it
		return nil, err
	}
	return &ProxiedMedia{ContentType: f.contentType, Length: int64(sp.Len()), MaxAge: ttl, Body: &spoolBody{SectionReader: io.NewSectionReader(sp, 0, int64(sp.Len())), s: s}}, nil
}

// sharedSpool is a spool that a response and the write of a copy read at once; the last of
// them to release it closes it.
type sharedSpool struct {
	sp   *media.Spool
	refs atomic.Int32
}

func (s *sharedSpool) release() {
	if s.refs.Add(-1) == 0 {
		_ = s.sp.Close()
	}
}

// spoolBody is the body of a response served from a sharedSpool. Bytes returns its content
// without a copy, valid until Close.
type spoolBody struct {
	*io.SectionReader
	s    *sharedSpool
	once sync.Once
}

func (b *spoolBody) Bytes() []byte { return b.s.sp.Bytes() }

func (b *spoolBody) Close() error {
	b.once.Do(b.s.release)
	return nil
}

// copyWriteTimeout bounds the write of a copy after its response: far longer than a write of the
// largest file takes, so that only a blob store that does not answer reaches it.
const copyWriteTimeout = 10 * time.Minute

// keepAfter keeps the content of r as the cache entry of url (keepCopy) in a goroutine of its own,
// so that the response does not wait for it, and calls done when it is over. The write is
// tracked (copyWrites): Close waits for it and cancels it at the shutdown, and after Close it
// is not started. A failure is logged and leaves no entry, so that the next request fetches the
// file again; keepCopy deletes the blob of a write that is not recorded, and the cleanup deletes
// that of a write the process did not finish (blobJournal). It never fails.
func (p *MediaProxy) keepAfter(ctx context.Context, mediaID, url string, r io.Reader, contentType string, ttl time.Duration, done func()) error {
	wctx, end, ok := p.writes.start(ctx)
	if !ok {
		done()
		return nil
	}
	kernel.Go(wctx, "content.remote_media.keep_copy", p.d.Reporter, func(ctx context.Context) {
		defer end()
		defer done()
		ctx, cancel := context.WithTimeout(ctx, copyWriteTimeout)
		defer cancel()
		if _, err := p.keepCopy(ctx, url, r, contentType, ttl); err != nil {
			p.d.Logger.WarnContext(ctx, "remote media not cached", slog.String("media_id", mediaID), slog.String("url", url), slog.Any("error", err))
		}
	})
	return nil
}

// copyKeeper keeps the content of r as the cache entry of url for ttl, and calls done once it no
// longer reads r: keepAfter or keepNow.
type copyKeeper func(ctx context.Context, mediaID, url string, r io.Reader, contentType string, ttl time.Duration, done func()) error

// keepNow keeps the content of r as the cache entry of url (keepCopy) before it returns, for the
// jobs, whose next read of the file must find the copy. It fails when the copy is not recorded.
func (p *MediaProxy) keepNow(ctx context.Context, mediaID, url string, r io.Reader, contentType string, ttl time.Duration, done func()) error {
	defer done()
	if _, err := p.keepCopy(ctx, url, r, contentType, ttl); err != nil {
		return fmt.Errorf("content: keep a copy of remote media %s: %w", mediaID, err)
	}
	return nil
}

// copyWrites tracks the copies being written after their responses (keepAfter).
type copyWrites struct {
	mu     sync.Mutex
	n      int
	idle   chan struct{} // closed while n is 0
	closed bool
	// stop is done once Close gives up waiting, which cancels the writes.
	stop   context.Context
	cancel context.CancelFunc
}

func newCopyWrites() *copyWrites {
	idle := make(chan struct{})
	close(idle)
	stop, cancel := context.WithCancel(context.Background())
	return &copyWrites{idle: idle, stop: stop, cancel: cancel}
}

// start counts a write and returns its context, with ctx's values but not its cancellation (the
// response is over before the write) and canceled by Close, and the function that ends the
// write. It reports false after Close.
func (w *copyWrites) start(ctx context.Context) (context.Context, func(), bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil, nil, false
	}
	if w.n == 0 {
		w.idle = make(chan struct{})
	}
	w.n++
	wctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	unlink := context.AfterFunc(w.stop, cancel)
	return wctx, func() {
		unlink()
		cancel()
		w.mu.Lock()
		defer w.mu.Unlock()
		w.n--
		if w.n == 0 {
			close(w.idle)
		}
	}, true
}

// wait waits until no write is in flight, or until ctx is done.
func (w *copyWrites) wait(ctx context.Context) error {
	w.mu.Lock()
	idle := w.idle
	w.mu.Unlock()
	select {
	case <-idle:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// copyStopTimeout bounds the wait of Close for the writes it canceled, which delete what they
// wrote (blobJournal.discard) before they return.
const copyStopTimeout = 5 * time.Second

// Flush waits until the copies of the remote media cache that responses left to write are
// written or given up, or until ctx is done. A request served while it waits may start another.
func (p *MediaProxy) Flush(ctx context.Context) error { return p.writes.wait(ctx) }

// Close stops the writes of copies after their responses: it lets no new one start, waits for
// those in flight until ctx is done, then cancels them and waits for them to stop, at most
// copyStopTimeout. A canceled write records no cache entry and deletes its blob; a blob it
// cannot delete is deleted by the cleanup (blobJournal). It returns ctx's error when it canceled
// writes.
func (p *MediaProxy) Close(ctx context.Context) error {
	p.writes.mu.Lock()
	p.writes.closed = true
	p.writes.mu.Unlock()
	err := p.writes.wait(ctx)
	if err != nil {
		p.writes.cancel()
		stopCtx, cancel := context.WithTimeout(context.Background(), copyStopTimeout)
		defer cancel()
		_ = p.writes.wait(stopCtx)
	}
	return err
}

// keepCopy writes the content of r under a new key and records it as the cache entry of url for
// ttl. The key is reserved on the work list of blob deletions before the write and kept when
// the entry is recorded, so that a blob whose entry is never recorded is deleted (blobJournal).
// The entry it replaces is read locked, and its blob released, in the same transaction, so that
// of two concurrent refreshes neither leaves the other's blob behind.
func (p *MediaProxy) keepCopy(ctx context.Context, url string, r io.Reader, contentType string, ttl time.Duration) (content.RemoteMediaCacheEntry, error) {
	journal := p.journal()
	key := remoteMediaKey(url)
	if err := journal.reserve(ctx, key); err != nil {
		return content.RemoteMediaCacheEntry{}, err
	}
	info, err := p.d.Blobs.Put(ctx, key, r, blob.PutOptions{ContentType: contentType})
	if err != nil {
		journal.discard(ctx, key)
		return content.RemoteMediaCacheEntry{}, err
	}
	now := p.d.Clock.Now()
	e := content.RemoteMediaCacheEntry{
		URL: url, BlobKey: key, ContentType: contentType, FileSize: info.Size,
		FetchedAt: now, ExpiresAt: now.Add(ttl), LastAccessedAt: now,
	}
	err = p.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := journal.keep(ctx, tx, key); err != nil {
			return err
		}
		// A concurrent first fetch of the URL may insert its entry between the lookup and the
		// insert; the lookup after that finds it.
		for range 3 {
			prev, err := p.d.Repository.LockRemoteMediaCache(ctx, tx, url)
			switch {
			case errors.Is(err, ErrNotFound):
				inserted, err := p.d.Repository.InsertRemoteMediaCache(ctx, tx, e)
				if err != nil || inserted {
					return err
				}
				continue
			case err != nil:
				return err
			}
			if err := p.d.Repository.UpsertRemoteMediaCache(ctx, tx, e); err != nil {
				return err
			}
			if prev.BlobKey == key {
				return nil
			}
			return journal.release(ctx, tx, prev.BlobKey)
		}
		return fmt.Errorf("content: the cache entry of %s keeps changing", url)
	})
	if err != nil {
		// A commit that failed to answer may have recorded the entry.
		if got, ferr := p.d.Repository.FindRemoteMediaCache(context.WithoutCancel(ctx), url); ferr == nil && got.BlobKey != key || errors.Is(ferr, ErrNotFound) {
			journal.discard(ctx, key)
		}
		return content.RemoteMediaCacheEntry{}, fmt.Errorf("record the copy: %w", err)
	}
	return e, nil
}

// journal returns the work list of blob deletions on the proxy's ports.
func (p *MediaProxy) journal() blobJournal {
	return blobJournal{uow: p.d.UnitOfWork, repo: p.d.Repository, blobs: p.d.Blobs, clock: p.d.Clock, logger: p.d.Logger}
}

// openCopy opens the copy of remoteURL, or returns nil when there is none to serve: no entry,
// an expired one, or one whose blob is gone (the cleanup deleted it, or a write was lost). With
// refresh, a copy that expired less than expiredCopyLimit ago is served too, once refresh has
// enqueued the job that fetches it again.
func (p *MediaProxy) openCopy(ctx context.Context, remoteURL string, ttl time.Duration, refresh func(ctx context.Context) error) (*ProxiedMedia, error) {
	e, err := p.d.Repository.FindRemoteMediaCache(ctx, remoteURL)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	}
	now := p.d.Clock.Now()
	if !now.Before(e.ExpiresAt) {
		if refresh == nil || now.Sub(e.ExpiresAt) >= expiredCopyLimit {
			return nil, nil
		}
		if err := refresh(ctx); err != nil {
			p.d.Logger.WarnContext(ctx, "expired remote media not refreshed", slog.String("url", e.URL), slog.Any("error", err))
			return nil, nil
		}
		ttl = min(ttl, expiredCopyMaxAge)
	}
	rc, info, err := p.d.Blobs.Get(ctx, e.BlobKey)
	switch {
	case errors.Is(err, blob.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	}
	if now.Sub(e.LastAccessedAt) >= cacheTouchInterval {
		err := p.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return p.d.Repository.TouchRemoteMediaCache(ctx, tx, e.URL, now) })
		if err != nil {
			// Serving the copy matters more than the order of the size limit's cleanup.
			p.d.Logger.WarnContext(ctx, "remote media cache access not recorded", slog.String("url", e.URL), slog.Any("error", err))
		}
	}
	return &ProxiedMedia{ContentType: e.ContentType, Length: info.Size, MaxAge: ttl, Body: rc}, nil
}

// CleanupCache deletes the copies of the remote media cache that have expired, then the least
// recently accessed ones while the cache is over its size limit, and returns how many it
// deleted (FR-803). It first deletes the blobs that are due on the work list of blob deletions
// (blobJournal), such as those of copies that a refresh replaced. Each copy's row goes in a
// transaction that records its blob key on that list, and then the blobs of a batch of rows go
// together; a failure leaves the key for the next run. A row fetched again since it was read is kept, and so is its blob,
// which has a key of its own. A run ends after cacheCleanupTime, or when it can delete none of a
// batch; the next run continues.
func (p *MediaProxy) CleanupCache(ctx context.Context) (int, error) {
	if p.d.Blobs == nil || p.d.UnitOfWork == nil || p.d.Clock == nil {
		return 0, nil
	}
	if _, err := p.journal().sweep(ctx); err != nil {
		return 0, err
	}
	deleted := 0
	now := p.d.Clock.Now()
	inTime := func() bool { return p.d.Clock.Now().Sub(now) < cacheCleanupTime }
	for inTime() {
		entries, err := p.d.Repository.ListExpiredRemoteMediaCache(ctx, now, cleanupBatch)
		if err != nil {
			return deleted, err
		}
		n, _, err := p.evict(ctx, entries, math.MaxInt64)
		deleted += n
		if err != nil {
			return deleted, err
		}
		if len(entries) < cleanupBatch || n == 0 {
			break
		}
	}

	settings, err := p.d.Settings(ctx)
	if err != nil {
		return deleted, err
	}
	maxSize := settings.MaxCacheSize
	if maxSize <= 0 {
		maxSize = DefaultRemoteMediaCacheMaxSize
	}
	size, err := p.d.Repository.RemoteMediaCacheSize(ctx)
	if err != nil {
		return deleted, err
	}
	for size > maxSize && inTime() {
		entries, err := p.d.Repository.ListLeastRecentlyAccessedRemoteMediaCache(ctx, cleanupBatch)
		if err != nil {
			return deleted, err
		}
		n, freed, err := p.evict(ctx, entries, size-maxSize)
		deleted += n
		size -= freed
		if err != nil {
			return deleted, err
		}
		if n == 0 {
			break
		}
	}
	return deleted, nil
}

// evict deletes cache entries in order until it has freed at least enough bytes, and returns how
// many it deleted and their bytes. The row of each goes, unless it was fetched again since it was
// read, in a transaction that records its blob key on the work list of blob deletions; then the
// blobs of the deleted rows go together, also when a later row failed.
func (p *MediaProxy) evict(ctx context.Context, entries []content.RemoteMediaCacheEntry, enough int64) (n int, freed int64, err error) {
	journal := p.journal()
	var keys []string
	defer func() { journal.deleteNow(ctx, keys...) }()
	for _, e := range entries {
		if freed >= enough {
			break
		}
		var deleted bool
		err := p.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			var err error
			if deleted, err = p.d.Repository.DeleteRemoteMediaCache(ctx, tx, e.URL, e.FetchedAt); err != nil || !deleted {
				return err
			}
			return journal.release(ctx, tx, e.BlobKey)
		})
		if err != nil {
			return len(keys), freed, err
		}
		if deleted {
			keys = append(keys, e.BlobKey)
			freed += e.FileSize
		}
	}
	return len(keys), freed, nil
}
