// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mycroblog/my/internal/app/blob"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
)

// pendingBlobGrace is how long a blob that is being written may stay unrecorded before the
// cleanup deletes it as abandoned: far longer than an upload request or a processing job runs.
const pendingBlobGrace = 24 * time.Hour

// BlobDeletionDue is the time of a deletion that is due at once, for the repositories that release a
// blob with the row that refers to it: the next cleanup deletes the blob.
var BlobDeletionDue = time.Unix(0, 0).UTC()

// errBlobAbandoned reports a blob that the cleanup deleted as abandoned before the row that
// refers to it was recorded; the attempt that wrote it starts again under a new key.
var errBlobAbandoned = errors.New("content: a blob being written was deleted as abandoned")

// blobJournal keeps the work list of blob deletions (media_blob_deletions), so that a blob of
// the media files or of the remote media cache is never left with nothing that refers to it.
// The blob store cannot list its keys, so every key is in a row of the database from before its
// blob is written until after its blob is deleted:
//
//   - a writer reserves its keys, due after pendingBlobGrace, before it writes the blobs, and
//     keeps them in the transaction that records the rows that refer to them; a failed or losing
//     attempt discards them, and what it cannot delete the cleanup deletes once due;
//   - a deletion releases the keys of the rows it deletes in the same transaction, due at once,
//     and then deletes the blobs; what fails stays for the next cleanup, which moves
//     what fails again behind the other deletions due.
//
// Deleting a missing blob succeeds, so every step is safe to repeat.
type blobJournal struct {
	uow    uow.UnitOfWork
	repo   MediaRepository
	blobs  blob.Store
	clock  kernel.Clock
	logger *slog.Logger
}

// reserve records keys, due after the grace period, before their blobs are written.
func (j blobJournal) reserve(ctx context.Context, keys ...string) error {
	due := j.clock.Now().Add(pendingBlobGrace)
	return j.uow.Tx(ctx, func(tx uow.Tx) error {
		for _, k := range keys {
			if err := j.repo.RecordBlobDeletion(ctx, tx, k, due); err != nil {
				return err
			}
		}
		return nil
	})
}

// keep removes the records of reserved keys in tx, the transaction that records the rows that
// refer to their blobs. It fails with errBlobAbandoned when a record is gone: the cleanup took
// the blob as abandoned.
func (j blobJournal) keep(ctx context.Context, tx uow.Tx, keys ...string) error {
	for _, k := range keys {
		ok, err := j.repo.ForgetBlobDeletion(ctx, tx, k)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: %s", errBlobAbandoned, k)
		}
	}
	return nil
}

// release records keys due at once in tx, the transaction that deletes the rows that refer to
// their blobs.
func (j blobJournal) release(ctx context.Context, tx uow.Tx, keys ...string) error {
	now := j.clock.Now()
	for _, k := range keys {
		if err := j.repo.RecordBlobDeletion(ctx, tx, k, now); err != nil {
			return err
		}
	}
	return nil
}

// discard deletes the blobs that an attempt wrote but did not record, even when ctx is done.
// What it cannot delete stays reserved, and the cleanup deletes it once due.
func (j blobJournal) discard(ctx context.Context, keys ...string) {
	j.deleteNow(context.WithoutCancel(ctx), keys...)
}

// deleteNow deletes the blobs of keys, then the records of those that are gone in one
// transaction, and returns how many it deleted and the keys of the blobs it could not delete. A
// failure is logged and leaves the records of its keys for the cleanup.
func (j blobJournal) deleteNow(ctx context.Context, keys ...string) (deleted int, failed []string) {
	if len(keys) == 0 {
		return 0, nil
	}
	gone := keys
	if err := j.blobs.DeleteMany(ctx, keys); err != nil {
		gone, failed = nil, keys
		// Any other error does not say which blobs are gone, so every record stays.
		if de, ok := errors.AsType[*blob.DeleteError](err); ok {
			failed = nil
			for _, k := range keys {
				if _, ok := de.Failed[k]; ok {
					failed = append(failed, k)
				} else {
					gone = append(gone, k)
				}
			}
		}
		j.logger.WarnContext(ctx, "media blobs not deleted; the cleanup retries",
			slog.Int("failed", len(failed)), slog.Int("deleted", len(gone)), slog.Any("error", err))
	}
	if len(gone) == 0 {
		return 0, failed
	}
	err := j.uow.Tx(ctx, func(tx uow.Tx) error {
		for _, k := range gone {
			if _, err := j.repo.ForgetBlobDeletion(ctx, tx, k); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		j.logger.WarnContext(ctx, "media blob deletions not recorded; the cleanup retries", slog.Int("deleted", len(gone)), slog.Any("error", err))
		return 0, failed
	}
	return len(gone), failed
}

// postpone moves the recorded deletions of keys behind the others that are due, so that blobs that
// cannot be deleted do not keep those from their turn.
func (j blobJournal) postpone(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	now := j.clock.Now()
	return j.uow.Tx(ctx, func(tx uow.Tx) error {
		for _, k := range keys {
			if err := j.repo.PostponeBlobDeletion(ctx, tx, k, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// sweep deletes the blobs whose deletion is due, postpones those it cannot delete, and returns how
// many it deleted. One run looks at a bounded number of keys, and ends when it can delete none of a
// batch, as when the store is down; the next run continues behind them.
func (j blobJournal) sweep(ctx context.Context) (int, error) {
	deleted := 0
	for range cleanupMaxBatches {
		keys, err := j.repo.ListDueBlobDeletions(ctx, j.clock.Now(), cleanupBatch)
		if err != nil {
			return deleted, err
		}
		n, failed := j.deleteNow(ctx, keys...)
		deleted += n
		if err := j.postpone(ctx, failed); err != nil {
			return deleted, err
		}
		if len(keys) < cleanupBatch || n == 0 {
			break
		}
	}
	return deleted, nil
}
