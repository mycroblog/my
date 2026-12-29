// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"database/sql"
	"errors"

	"github.com/mycroblog/my/internal/adapter/db/sqlite"
	"github.com/mycroblog/my/internal/adapter/db/sqlite/contentgen"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// InsertRemoteMedia implements content.MediaRepository.
func (r *MediaRepository) InsertRemoteMedia(ctx context.Context, tx uow.Tx, m content.RemoteMedia) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	var fx, fy sql.NullFloat64
	if m.Focus != nil {
		fx, fy = sql.NullFloat64{Float64: m.Focus.X, Valid: true}, sql.NullFloat64{Float64: m.Focus.Y, Valid: true}
	}
	n, err := q.InsertRemoteMedia(ctx, contentgen.InsertRemoteMediaParams{
		MediaID: m.MediaID, OwnerAccountID: m.OwnerAccountID, RemoteUrl: m.RemoteURL,
		DeclaredContentType: sqlite.ToNullString(m.DeclaredContentType), DeclaredMediaType: string(m.DeclaredMediaType), Purpose: string(m.Purpose),
		Width: toNullInt(m.Width), Height: toNullInt(m.Height), Blurhash: sqlite.ToNullString(m.Blurhash),
		FocusX: fx, FocusY: fy, Description: sqlite.ToNullString(m.Description), PosterMediaID: sqlite.ToNullString(m.PosterMediaID),
	})
	return n > 0, sqlite.Wrap(err, "insert remote media")
}

// RemoteMediaByURL implements content.MediaRepository.
func (r *MediaRepository) RemoteMediaByURL(ctx context.Context, tx uow.Tx, ownerAccountID, remoteURL string) (content.RemoteMedia, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return content.RemoteMedia{}, err
	}
	row, err := q.GetRemoteMediaByURL(ctx, contentgen.GetRemoteMediaByURLParams{OwnerAccountID: ownerAccountID, RemoteUrl: remoteURL})
	if err != nil {
		return content.RemoteMedia{}, sqlite.NotFound(err, appcontent.ErrNotFound, "remote media "+remoteURL)
	}
	return remoteMedia(row), nil
}

// FindRemoteMedia implements content.MediaRepository.
func (r *MediaRepository) FindRemoteMedia(ctx context.Context, mediaID string) (content.RemoteMedia, error) {
	row, err := r.db.reader().GetRemoteMedia(ctx, mediaID)
	if err != nil {
		return content.RemoteMedia{}, sqlite.NotFound(err, appcontent.ErrNotFound, "remote media "+mediaID)
	}
	return remoteMedia(row), nil
}

// ListRemoteMedia implements content.MediaRepository.
func (r *MediaRepository) ListRemoteMedia(ctx context.Context, ids []string) ([]content.RemoteMedia, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	list, err := sqlite.JSONList(ids)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.reader().ListRemoteMedia(ctx, list)
	if err != nil {
		return nil, sqlite.Wrap(err, "list remote media")
	}
	out := make([]content.RemoteMedia, 0, len(rows))
	for _, row := range rows {
		out = append(out, remoteMedia(row))
	}
	return out, nil
}

func remoteMedia(row contentgen.RemoteMedium) content.RemoteMedia {
	m := content.RemoteMedia{
		MediaID: row.MediaID, OwnerAccountID: row.OwnerAccountID, RemoteURL: row.RemoteUrl,
		DeclaredContentType: row.DeclaredContentType.String, DeclaredMediaType: content.MediaType(row.DeclaredMediaType), Purpose: content.MediaPurpose(row.Purpose),
		Width: int(row.Width.Int64), Height: int(row.Height.Int64), Blurhash: row.Blurhash.String,
		Description: row.Description.String, PosterMediaID: row.PosterMediaID.String,
		PosterBlobKey: row.PosterBlobKey.String,
	}
	if row.FocusX.Valid && row.FocusY.Valid {
		m.Focus = &content.MediaFocus{MediaID: row.MediaID, X: row.FocusX.Float64, Y: row.FocusY.Float64}
	}
	return m
}

// SetRemoteMediaProbe implements content.MediaRepository.
func (r *MediaRepository) SetRemoteMediaProbe(ctx context.Context, tx uow.Tx, mediaID, blurhash string, width, height int) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	n, err := q.SetRemoteMediaProbe(ctx, contentgen.SetRemoteMediaProbeParams{
		Blurhash: sqlite.ToNullString(blurhash), Width: toNullInt(width), Height: toNullInt(height), MediaID: mediaID,
	})
	return n > 0, sqlite.Wrap(err, "set remote media probe")
}

// SetRemoteMediaPoster implements content.MediaRepository.
func (r *MediaRepository) SetRemoteMediaPoster(ctx context.Context, tx uow.Tx, p content.RemoteMediaPoster) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	n, err := q.SetRemoteMediaPoster(ctx, contentgen.SetRemoteMediaPosterParams{
		PosterBlobKey: sqlite.ToNullString(p.BlobKey), Blurhash: sqlite.ToNullString(p.Blurhash), Width: toNullInt(p.Width), Height: toNullInt(p.Height), MediaID: p.MediaID,
	})
	return n > 0, sqlite.Wrap(err, "set remote media poster")
}

// deleteUnreferencedRemoteMedia deletes the remote subtype of a media file unless something uses
// it, and records the blob of its made poster as due for deletion. It reports whether it deleted it.
func deleteUnreferencedRemoteMedia(ctx context.Context, q *contentgen.Queries, mediaID string) (bool, error) {
	key, err := q.DeleteUnreferencedRemoteMedia(ctx, mediaID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, err
	case !key.Valid:
		return true, nil
	}
	return true, q.UpsertMediaBlobDeletion(ctx, contentgen.UpsertMediaBlobDeletionParams{
		BlobKey: key.String, DeleteAfter: sqlite.ToMillis(appcontent.BlobDeletionDue),
	})
}
