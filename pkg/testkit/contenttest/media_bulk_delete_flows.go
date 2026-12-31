// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/blob"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/pkg/testkit"
)

// maxDeleteBatch is the most keys that a cleanup gives one DeleteMany.
const maxDeleteBatch = 100

// putBlob stores a blob of one byte under key.
func (e *mediaEnv) putBlob(t *testing.T, key string) {
	t.Helper()
	if _, err := e.blobs.Put(t.Context(), key, strings.NewReader("x"), blob.PutOptions{}); err != nil {
		t.Fatal(err)
	}
}

// addDueBlobs stores n blobs whose deletions are due and returns their keys in order.
func (e *mediaEnv) addDueBlobs(t *testing.T, n int) []string {
	t.Helper()
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("uploads/due-%04d", i)
		e.putBlob(t, keys[i])
	}
	err := e.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		for _, k := range keys {
			if err := e.h.Media.RecordBlobDeletion(t.Context(), tx, k, e.clock.Now().Add(-time.Minute)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// checkLeft checks that the blobs stored, and the keys on the work list of deletions, are exactly
// want.
func (e *mediaEnv) checkLeft(t *testing.T, when string, want ...string) {
	t.Helper()
	want = slices.Sorted(slices.Values(want))
	if got := e.blobs.Keys(); !slices.Equal(got, want) {
		t.Errorf("%s: blobs %v, want %v", when, got, want)
	}
	due := slices.Sorted(slices.Values(e.dueBlobDeletions(t, e.clock.Now().Add(1000*24*time.Hour))))
	if !slices.Equal(due, want) {
		t.Errorf("%s: deletions %v, want %v", when, due, want)
	}
}

// checkBatches checks that batches hold each of keys once, in as few calls as batches of at most
// maxDeleteBatch allow.
func checkBatches(t *testing.T, batches [][]string, keys []string) {
	t.Helper()
	for i, b := range batches {
		if len(b) > maxDeleteBatch {
			t.Errorf("batch %d deletes %d blobs, want at most %d", i, len(b), maxDeleteBatch)
		}
	}
	if want := (len(keys) + maxDeleteBatch - 1) / maxDeleteBatch; len(batches) != want {
		t.Errorf("%d calls of DeleteMany for %d blobs, want %d", len(batches), len(keys), want)
	}
	got := slices.Sorted(slices.Values(slices.Concat(batches...)))
	if !slices.Equal(got, slices.Sorted(slices.Values(keys))) {
		t.Errorf("DeleteMany got %d keys, want each of the %d once", len(got), len(keys))
	}
}

// mediaForgetsOnlyDeletedBlobs checks that when some blobs of a batch are not deleted, only those
// stay on the work list, tried once in that run, and the next run retries them alone.
func mediaForgetsOnlyDeletedBlobs(t *testing.T, e *mediaEnv) {
	keys := e.addDueBlobs(t, 20)
	failing := []string{keys[0], keys[7], keys[19]}
	flaky := &flakyBlobs{Store: e.blobs}
	flaky.failDeletesOf(failing...)
	svc := e.serviceOn(flaky, e.h.Media)
	if _, err := svc.CleanupUnattached(t.Context()); err != nil {
		t.Fatalf("CleanupUnattached with some failing deletions = %v", err)
	}
	checkBatches(t, flaky.deleteBatches(), keys)
	e.checkLeft(t, "after the partial failure", failing...)

	flaky.failDeletesOf()
	if _, err := svc.CleanupUnattached(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkBatches(t, flaky.deleteBatches(), failing)
	e.checkLeft(t, "after the next run")
}

// mediaDeletesDueBlobsInBatches checks that the blobs on the work list are deleted with one
// DeleteMany per batch.
func mediaDeletesDueBlobsInBatches(t *testing.T, e *mediaEnv) {
	keys := e.addDueBlobs(t, 2*maxDeleteBatch+50)
	flaky := &flakyBlobs{Store: e.blobs}
	svc := e.serviceOn(flaky, e.h.Media)
	// A run may stop after a batch and leave the rest to the next.
	for range 3 {
		if _, err := svc.CleanupUnattached(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	checkBatches(t, flaky.deleteBatches(), keys)
	e.checkLeft(t, "after the runs")
}

// mediaRetriesReceivedFiles checks that a processing job whose received file is not deleted is
// tried again, which deletes the file and keeps the result.
func mediaRetriesReceivedFiles(t *testing.T, e *mediaEnv) {
	m := e.upload(t, testkit.FixturePNG(4, 3, false))
	flaky := &flakyBlobs{Store: e.blobs}
	flaky.failDeletesOf(m.Upload.BlobKey)
	svc := e.serviceOn(flaky, e.h.Media)
	if res := svc.Process(t.Context(), m.File.ID, ""); res.IsDone() {
		t.Error("Process is done with the received file left")
	}
	if len(e.blobs.Bytes(m.Upload.BlobKey)) == 0 {
		t.Fatal("the failing deletion deleted the received file")
	}
	flaky.failDeletesOf()
	if res := svc.Process(t.Context(), m.File.ID, ""); !res.IsDone() {
		t.Fatalf("the second Process = %+v, want Done", res)
	}
	got := e.media(t, m.File.ID)
	if !got.Ready() {
		t.Fatalf("Result = %+v", got.Result)
	}
	if keys := e.blobs.Keys(); len(keys) != len(got.Result.Variants) || slices.Contains(keys, m.Upload.BlobKey) {
		t.Errorf("after the retry, blobs %v; want the variants alone", keys)
	}
}

// copySize is the size of the copies that addCopies records.
const copySize = 10

// addCopies records n copies of remote files with their blobs, each fetched, accessed, and expiring
// a second after the one before; the first expires at expiry.
func (c *cacheEnv) addCopies(t *testing.T, n int, expiry time.Time) []content.RemoteMediaCacheEntry {
	t.Helper()
	entries := make([]content.RemoteMediaCacheEntry, n)
	for i := range entries {
		at := c.clock.Now().Add(-24*time.Hour + time.Duration(i)*time.Second)
		entries[i] = content.RemoteMediaCacheEntry{
			URL: fmt.Sprintf("https://remote.example/copy-%04d.png", i), BlobKey: fmt.Sprintf("remote/copy-%04d", i),
			ContentType: "image/png", FileSize: copySize, FetchedAt: at, LastAccessedAt: at,
			ExpiresAt: expiry.Add(time.Duration(i) * time.Second),
		}
	}
	c.putCopies(t, entries...)
	return entries
}

// putCopies records entries, each replacing the one of its URL, and stores their blobs.
func (c *cacheEnv) putCopies(t *testing.T, entries ...content.RemoteMediaCacheEntry) {
	t.Helper()
	for _, en := range entries {
		c.putBlob(t, en.BlobKey)
	}
	err := c.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		for _, en := range entries {
			if err := c.h.Media.UpsertRemoteMediaCache(t.Context(), tx, en); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func copyKeys(entries []content.RemoteMediaCacheEntry) []string {
	keys := make([]string, len(entries))
	for i, en := range entries {
		keys[i] = en.BlobKey
	}
	return keys
}

// checkRows checks that the copies of kept have a row and those of evicted have none.
func (c *cacheEnv) checkRows(t *testing.T, evicted, kept []content.RemoteMediaCacheEntry) {
	t.Helper()
	for _, en := range evicted {
		if _, ok := c.entry(t, en.URL); ok {
			t.Errorf("the row of the evicted copy %s is left", en.URL)
		}
	}
	for _, en := range kept {
		if got, ok := c.entry(t, en.URL); !ok || got.BlobKey != en.BlobKey {
			t.Errorf("the row of the kept copy %s = %+v, %v; want the blob %s", en.URL, got, ok, en.BlobKey)
		}
	}
}

// mediaEvictsRemoteCopiesInBatches checks that the cleanup of the remote media cache deletes the
// blobs of the expired copies with one DeleteMany per batch.
func mediaEvictsRemoteCopiesInBatches(t *testing.T, e *mediaEnv) {
	c := newCacheEnv(t, e, 0)
	entries := c.addCopies(t, 2*maxDeleteBatch+50, e.clock.Now().Add(-time.Hour))
	flaky := &flakyBlobs{Store: e.blobs}
	if n, err := c.proxyWith(t, e.h.Media, flaky, c.net, 0).CleanupCache(t.Context()); err != nil || n != len(entries) {
		t.Fatalf("CleanupCache = %d, %v; want %d", n, err, len(entries))
	}
	checkBatches(t, flaky.deleteBatches(), copyKeys(entries))
	c.checkRows(t, entries, nil)
	e.checkLeft(t, "after the cleanup")
}

// mediaEvictsRemoteCopiesDownToTheLimit checks that the cleanup evicts the least recently accessed
// copies in batches and stops in the middle of one, once the rest is within the limit.
func mediaEvictsRemoteCopiesDownToTheLimit(t *testing.T, e *mediaEnv) {
	const evicted, kept = maxDeleteBatch + 20, 30
	c := newCacheEnv(t, e, 0)
	entries := c.addCopies(t, evicted+kept, e.clock.Now().Add(time.Hour))
	flaky := &flakyBlobs{Store: e.blobs}
	if n, err := c.proxyWith(t, e.h.Media, flaky, c.net, kept*copySize).CleanupCache(t.Context()); err != nil || n != evicted {
		t.Fatalf("CleanupCache = %d, %v; want %d", n, err, evicted)
	}
	checkBatches(t, flaky.deleteBatches(), copyKeys(entries[:evicted]))
	c.checkRows(t, entries[:evicted], entries[evicted:])
	if got := e.blobs.Keys(); !slices.Equal(got, copyKeys(entries[evicted:])) {
		t.Errorf("blobs %v, want the %d most recently accessed", got, kept)
	}
}

// mediaEvictsManyRemoteCopiesInOneRun checks that one run of the cleanup deletes every expired copy,
// and every copy over the limit but no more, when they are more than a thousand.
func mediaEvictsManyRemoteCopiesInOneRun(t *testing.T, e *mediaEnv) {
	const evicted, kept = 10*maxDeleteBatch + 20, 5
	for _, tc := range []struct {
		name    string
		expiry  time.Duration
		maxSize int64
		kept    int
	}{{"expired", -time.Hour, 0, 0}, {"over the limit", time.Hour, kept * copySize, kept}} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCacheEnv(t, e, 0)
			entries := c.addCopies(t, evicted+tc.kept, e.clock.Now().Add(tc.expiry))
			if n, err := c.proxyOn(t, e.h.Media, tc.maxSize).CleanupCache(t.Context()); err != nil || n != evicted {
				t.Fatalf("CleanupCache = %d, %v; want %d", n, err, evicted)
			}
			c.checkKeptAndClear(t, entries[evicted:])
		})
	}
}

// checkKeptAndClear checks that the blobs of kept are the only ones left, and deletes these copies.
func (c *cacheEnv) checkKeptAndClear(t *testing.T, kept []content.RemoteMediaCacheEntry) {
	t.Helper()
	if got := c.blobs.Keys(); !slices.Equal(got, copyKeys(kept)) {
		t.Errorf("%d blobs are left, want the %d most recently accessed", len(got), len(kept))
	}
	c.clock.Advance(48 * time.Hour)
	if _, err := c.proxyOn(t, c.h.Media, 0).CleanupCache(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// slowCleanup is a media repository on which each batch of the cleanup of the remote media cache
// takes a minute.
type slowCleanup struct {
	appcontent.MediaRepository
	advance func(time.Duration)
}

func (s slowCleanup) ListExpiredRemoteMediaCache(ctx context.Context, now time.Time, limit int) ([]content.RemoteMediaCacheEntry, error) {
	s.advance(time.Minute)
	return s.MediaRepository.ListExpiredRemoteMediaCache(ctx, now, limit)
}

func (s slowCleanup) ListLeastRecentlyAccessedRemoteMediaCache(ctx context.Context, limit int) ([]content.RemoteMediaCacheEntry, error) {
	s.advance(time.Minute)
	return s.MediaRepository.ListLeastRecentlyAccessedRemoteMediaCache(ctx, limit)
}

// mediaEndsRemoteCopyCleanupInTime checks that a slow run of the cleanup ends without an error, within
// the lease of its job, before it has deleted every copy, and that the next runs delete the rest.
func mediaEndsRemoteCopyCleanupInTime(t *testing.T, e *mediaEnv) {
	const evicted, kept = 6 * maxDeleteBatch, 5
	for _, tc := range []struct {
		name    string
		expiry  time.Duration
		maxSize int64
		kept    int
	}{{"expired", -time.Hour, 0, 0}, {"over the limit", 24 * time.Hour, kept * copySize, kept}} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCacheEnv(t, e, 0)
			entries := c.addCopies(t, evicted+tc.kept, e.clock.Now().Add(tc.expiry))
			proxy := c.proxyOn(t, slowCleanup{MediaRepository: e.h.Media, advance: func(d time.Duration) { e.clock.Advance(d) }}, tc.maxSize)
			start := e.clock.Now()
			n, err := proxy.CleanupCache(t.Context())
			if err != nil || n == 0 || n >= evicted {
				t.Fatalf("a slow CleanupCache = %d, %v; want some of the %d copies", n, err, evicted)
			}
			if took := e.clock.Now().Sub(start); took >= queue.DefaultLease {
				t.Errorf("the run took %v, want less than the lease of %v", took, queue.DefaultLease)
			}
			for deleted := n; deleted < evicted; deleted += n {
				if n, err = proxy.CleanupCache(t.Context()); err != nil || n == 0 {
					t.Fatalf("CleanupCache after %d copies = %d, %v; want more", deleted, n, err)
				}
			}
			c.checkKeptAndClear(t, entries[evicted:])
		})
	}
}

// mediaRetriesFailedRemoteCopies checks that when some blobs of evicted copies are not deleted,
// only those stay on the work list, and the next cleanup retries them alone.
func mediaRetriesFailedRemoteCopies(t *testing.T, e *mediaEnv) {
	c := newCacheEnv(t, e, 0)
	entries := c.addCopies(t, 6, e.clock.Now().Add(-time.Hour))
	failing := []string{entries[1].BlobKey, entries[4].BlobKey}
	flaky := &flakyBlobs{Store: e.blobs}
	flaky.failDeletesOf(failing...)
	proxy := c.proxyWith(t, e.h.Media, flaky, c.net, 0)
	if n, err := proxy.CleanupCache(t.Context()); err != nil || n != len(entries) {
		t.Fatalf("CleanupCache with some failing deletions = %d, %v; want %d", n, err, len(entries))
	}
	c.checkRows(t, entries, nil)
	e.checkLeft(t, "after the partial failure", failing...)

	flaky.failDeletesOf()
	if n, err := proxy.CleanupCache(t.Context()); err != nil || n != 0 {
		t.Fatalf("the next CleanupCache = %d, %v; want 0", n, err)
	}
	checkBatches(t, flaky.deleteBatches(), failing)
	e.checkLeft(t, "after the next cleanup")
}

// mediaKeepsCopiesRefreshedAmongOthers checks that a copy fetched again after the cleanup listed it
// keeps its row and its blob while the others of its batch go, among the expired copies and among
// those over the limit.
func mediaKeepsCopiesRefreshedAmongOthers(t *testing.T, e *mediaEnv) {
	for _, tc := range []struct {
		name    string
		expiry  time.Duration
		maxSize int64
	}{{"expired", -time.Hour, 0}, {"over the limit", time.Hour, copySize}} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCacheEnv(t, e, 0)
			entries := c.addCopies(t, 3, e.clock.Now().Add(tc.expiry))
			fresh := entries[0]
			fresh.BlobKey += "-fresh"
			fresh.FetchedAt, fresh.LastAccessedAt, fresh.ExpiresAt = e.clock.Now(), e.clock.Now(), e.clock.Now().Add(time.Hour)
			repo := &racingCleanup{MediaRepository: e.h.Media, refresh: func() { c.putCopies(t, fresh) }}
			if n, err := c.proxyOn(t, repo, tc.maxSize).CleanupCache(t.Context()); err != nil || n != 2 {
				t.Fatalf("CleanupCache = %d, %v; want 2", n, err)
			}
			c.checkRows(t, entries[1:], []content.RemoteMediaCacheEntry{fresh})
			if len(e.blobs.Bytes(fresh.BlobKey)) == 0 {
				t.Error("the blob of the refreshed copy is gone")
			}
			for _, k := range copyKeys(entries[1:]) {
				if len(e.blobs.Bytes(k)) != 0 {
					t.Errorf("the blob %s of an evicted copy is left", k)
				}
			}
		})
	}
}

var errCacheDelete = errors.New("testkit: cache row deletion failed")

// failingCacheDelete is a media repository that fails to delete the cache entry of url.
type failingCacheDelete struct {
	appcontent.MediaRepository
	url string
}

func (f failingCacheDelete) DeleteRemoteMediaCache(ctx context.Context, tx uow.Tx, url string, fetchedAt time.Time) (bool, error) {
	if url == f.url {
		return false, errCacheDelete
	}
	return f.MediaRepository.DeleteRemoteMediaCache(ctx, tx, url, fetchedAt)
}

// mediaDeletesBlobsBeforeAFailedRow checks that when the row of a copy cannot be deleted, the blobs
// of the rows deleted before it go, and the copy keeps its row and its blob.
func mediaDeletesBlobsBeforeAFailedRow(t *testing.T, e *mediaEnv) {
	c := newCacheEnv(t, e, 0)
	entries := c.addCopies(t, 4, e.clock.Now().Add(-time.Hour))
	repo := failingCacheDelete{MediaRepository: e.h.Media, url: entries[3].URL}
	if _, err := c.proxyOn(t, repo, 0).CleanupCache(t.Context()); !errors.Is(err, errCacheDelete) {
		t.Fatalf("CleanupCache = %v, want the row's error", err)
	}
	c.checkRows(t, entries[:3], entries[3:])
	if got := e.blobs.Keys(); !slices.Equal(got, copyKeys(entries[3:])) {
		t.Errorf("blobs %v, want only that of the row left", got)
	}
}

// mediaErasesNoRowsOnPartialFailure checks that when one blob of a batch is not deleted, the
// erasure keeps every row of the batch and its cursor, and that the next run erases them.
func mediaErasesNoRowsOnPartialFailure(t *testing.T, e *mediaEnv) {
	ctx := t.Context()
	var uploads []appcontent.Media
	for range 3 {
		m := e.upload(t, testkit.FixturePNG(4, 3, false))
		e.process(t, m.File.ID)
		uploads = append(uploads, e.media(t, m.File.ID))
	}
	before, failing := uploads[0], uploads[2]
	flaky := &flakyBlobs{Store: e.blobs}
	flaky.failDeletesOf(mediaLargeKey(failing))
	er := appcontent.NewMediaEraser(appcontent.MediaErasureDeps{UnitOfWork: e.h.UnitOfWork, Repository: e.h.Media, Blobs: flaky})

	step, err := er.EraseAccountData(ctx, appaccount.ErasureTarget{AccountID: mediaOwner}, before.File.ID, 10)
	if !errors.Is(err, errBlobDelete) || step.Done || step.Next != before.File.ID {
		t.Fatalf("EraseAccountData = %+v, %v; want errBlobDelete and the cursor it started from", step, err)
	}
	if got := flaky.deleteBatches(); len(got) != 1 {
		t.Errorf("%d calls of DeleteMany for a batch, want 1", len(got))
	}
	for _, m := range uploads {
		if _, err := e.service.Media(ctx, m.File.ID); err != nil {
			t.Errorf("the failed batch lost a row: %v", err)
		}
	}
	for _, m := range []appcontent.Media{before, failing} {
		if len(e.blobs.Bytes(mediaLargeKey(m))) == 0 {
			t.Errorf("the blob %s is gone", mediaLargeKey(m))
		}
	}

	flaky.failDeletesOf()
	if kept := e.eraseMedia(t, er, mediaOwner, 10); kept {
		t.Error("the next run kept something")
	}
	for _, m := range uploads {
		if _, err := e.service.Media(ctx, m.File.ID); !errors.Is(err, appcontent.ErrNotFound) {
			t.Errorf("Media after the next run = %v, want ErrNotFound", err)
		}
	}
	if keys := e.blobs.Keys(); len(keys) != 0 {
		t.Errorf("the next run left blobs %v", keys)
	}
}
