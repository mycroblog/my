// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"container/list"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
)

const (
	// DocumentCacheTTL is how long Objects serves the built document of a public or unlisted
	// status, counted from before it was built: the max-age that ADR-0018 §5 gives it.
	DocumentCacheTTL = time.Minute
	// DocumentCacheEntries is how many built documents Objects keeps at most, the least recently
	// used going first. It is fixed, not a setting: the cache is for the few statuses that many
	// servers fetch at once.
	DocumentCacheEntries = 256
)

// documentBuildTimeout bounds one build of a document, which no request's cancellation ends. It is
// shorter than DocumentCacheTTL, so that a request that joins a build gets nothing older.
const documentBuildTimeout = 30 * time.Second

// documentKey is what a built document depends on that a request reads before it asks for the
// document: a revision or a restriction of the author that changed asks for another document.
type documentKey struct {
	statusID, revisionID string
	// visibility is the effective one, which addresses the document.
	visibility appcontent.Visibility
	// activity tells the Create from the Note.
	activity bool
}

// cacheable reports whether the documents of a status of the effective visibility v, which are the
// same for everyone who may see it, may be kept.
func cacheable(v appcontent.Visibility) bool {
	return v == appcontent.VisibilityPublic || v == appcontent.VisibilityUnlisted
}

// builtDocument is the document of a live status and the URL of its page. It is shared: its body has
// no spare capacity, so that appending to it copies it.
type builtDocument struct {
	body []byte
	url  string
}

// documentCache keeps built documents in memory for DocumentCacheTTL, and builds a document once
// for the concurrent requests that do not find it. It decides nothing about who may see a document:
// its caller does, for every request, before it asks.
type documentCache struct {
	clock kernel.Clock

	mu      sync.Mutex
	entries map[documentKey]*list.Element
	lru     *list.List // of documentEntry, the most recently used first
	builds  map[documentKey]*documentBuild
}

type documentEntry struct {
	key     documentKey
	doc     builtDocument
	expires time.Time
}

// documentBuild is a build under way: done closes when it ends, with its result in the other fields.
type documentBuild struct {
	done chan struct{}
	doc  builtDocument
	err  error
}

var errDocumentBuildUnfinished = errors.New("the build of the document did not finish")

func newDocumentCache(clock kernel.Clock) *documentCache {
	return &documentCache{clock: clock, entries: map[documentKey]*list.Element{}, lru: list.New(), builds: map[documentKey]*documentBuild{}}
}

// document returns the document of key, which build builds when the cache has none. An error is not
// kept. The request that starts a build stays until it ends, even when its client has gone, since
// the build serves every request that joined it; one that joined leaves when its ctx ends.
func (c *documentCache) document(ctx context.Context, key documentKey, build func(context.Context) (builtDocument, error)) (builtDocument, error) {
	c.mu.Lock()
	if doc, ok := c.fresh(key); ok {
		c.mu.Unlock()
		return doc, nil
	}
	if b, ok := c.builds[key]; ok {
		c.mu.Unlock()
		select {
		case <-b.done:
			return b.doc, b.err
		case <-ctx.Done():
			return builtDocument{}, ctx.Err()
		}
	}
	// A build that panics leaves this error to those who joined it.
	b := &documentBuild{done: make(chan struct{}), err: errDocumentBuildUnfinished}
	c.builds[key] = b
	c.mu.Unlock()
	expires := c.clock.Now().Add(DocumentCacheTTL)
	defer func() {
		c.mu.Lock()
		delete(c.builds, key)
		if b.err == nil {
			c.keep(documentEntry{key: key, doc: b.doc, expires: expires})
		}
		c.mu.Unlock()
		close(b.done)
	}()

	buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), documentBuildTimeout)
	defer cancel()
	doc, err := build(buildCtx)
	doc.body = slices.Clip(doc.body)
	b.doc, b.err = doc, err
	return b.doc, b.err
}

// fresh returns the document kept for key, and drops one that has expired. The caller holds c.mu.
func (c *documentCache) fresh(key documentKey) (builtDocument, bool) {
	el, ok := c.entries[key]
	if !ok {
		return builtDocument{}, false
	}
	e := el.Value.(documentEntry)
	if !c.clock.Now().Before(e.expires) {
		c.lru.Remove(el)
		delete(c.entries, key)
		return builtDocument{}, false
	}
	c.lru.MoveToFront(el)
	return e.doc, true
}

// keep adds e, whose key has no entry, and drops the least recently used entries over
// DocumentCacheEntries. The caller holds c.mu.
func (c *documentCache) keep(e documentEntry) {
	c.entries[e.key] = c.lru.PushFront(e)
	for c.lru.Len() > DocumentCacheEntries {
		last := c.lru.Remove(c.lru.Back()).(documentEntry)
		delete(c.entries, last.key)
	}
}
