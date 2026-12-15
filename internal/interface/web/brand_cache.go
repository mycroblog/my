// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"container/list"
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

// BrandCacheBytes bounds the memory in which a Handler keeps the content of brand files, the least
// recently used going first. It is fixed, not a setting, and holds several files of the largest size.
const BrandCacheBytes = 8 << 20

// brandCacheEntryBytes is what an entry counts for besides its content.
const brandCacheEntryBytes = 512

// brandReadTimeout bounds one read of a brand file from the blob store, which no request's
// cancellation ends.
const brandReadTimeout = 30 * time.Second

// brandCache keeps the content of brand files in memory, which never changes within a revision,
// and reads a file once for the concurrent requests that do not find it.
type brandCache struct {
	mu      sync.Mutex
	entries map[brandFileRef]*list.Element
	lru     *list.List // of brandCacheEntry, the most recently used first
	size    int        // the sum of the entries' sizes, at most BrandCacheBytes
	reads   map[brandFileRef]*brandRead
}

type brandCacheEntry struct {
	ref  brandFileRef
	body []byte
}

func (e brandCacheEntry) size() int { return cap(e.body) + brandCacheEntryBytes }

// brandRead is a read under way: done closes when it ends, with its result in the other fields.
type brandRead struct {
	done  chan struct{}
	body  []byte
	found bool
	err   error
}

var errBrandReadUnfinished = errors.New("the read of the brand file did not finish")

func newBrandCache() *brandCache {
	return &brandCache{entries: map[brandFileRef]*list.Element{}, lru: list.New(), reads: map[brandFileRef]*brandRead{}}
}

// content returns the content of the file ref, which open opens, at most maxBrandFileBytes of it,
// and false when the store has none. The caller must not change it. The request that starts a read
// stays until it ends, even when its client has gone, since the read serves every request that
// joined it; one that joined leaves when its ctx ends.
func (c *brandCache) content(ctx context.Context, ref brandFileRef, open BrandOpener) (body []byte, found bool, err error) {
	c.mu.Lock()
	if el, ok := c.entries[ref]; ok {
		c.lru.MoveToFront(el)
		c.mu.Unlock()
		return el.Value.(brandCacheEntry).body, true, nil
	}
	if read, ok := c.reads[ref]; ok {
		c.mu.Unlock()
		select {
		case <-read.done:
			return read.body, read.found, read.err
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
	// A read that panics leaves this error to those who joined it.
	read := &brandRead{done: make(chan struct{}), err: errBrandReadUnfinished}
	c.reads[ref] = read
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.reads, ref)
		// A content as long as the limit may be cut, and is not kept.
		if read.err == nil && read.found && len(read.body) < maxBrandFileBytes {
			c.keep(brandCacheEntry{ref: ref, body: read.body})
		}
		c.mu.Unlock()
		close(read.done)
	}()

	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), brandReadTimeout)
	defer cancel()
	read.body, read.found, read.err = readBrandFile(readCtx, open)
	return read.body, read.found, read.err
}

// keep adds e, whose file has no entry, and drops the least recently used entries over
// BrandCacheBytes. The caller holds c.mu.
func (c *brandCache) keep(e brandCacheEntry) {
	c.entries[e.ref] = c.lru.PushFront(e)
	c.size += e.size()
	for c.size > BrandCacheBytes {
		last := c.lru.Remove(c.lru.Back()).(brandCacheEntry)
		delete(c.entries, last.ref)
		c.size -= last.size()
	}
}

// readBrandFile reads at most maxBrandFileBytes of the file that open opens, and reports false
// when the store has none.
func readBrandFile(ctx context.Context, open BrandOpener) ([]byte, bool, error) {
	rc, found, err := open(ctx)
	if err != nil || !found {
		return nil, false, err
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(io.LimitReader(rc, maxBrandFileBytes))
	if err != nil {
		return nil, false, err
	}
	return body, true, nil
}
