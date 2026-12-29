// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/mycroblog/my/internal/adapter/db/postgres"
	"github.com/mycroblog/my/internal/adapter/db/postgres/contentgen"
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
	width, err := toNullInt32(m.Width, "width")
	if err != nil {
		return false, err
	}
	height, err := toNullInt32(m.Height, "height")
	if err != nil {
		return false, err
	}
	var fx, fy *float64
	if m.Focus != nil {
		x, y := m.Focus.X, m.Focus.Y
		fx, fy = &x, &y
	}
	n, err := q.InsertRemoteMedia(ctx, contentgen.InsertRemoteMediaParams{
		MediaID: m.MediaID, OwnerAccountID: m.OwnerAccountID, RemoteUrl: m.RemoteURL,
		DeclaredContentType: postgres.ToNullString(m.DeclaredContentType), DeclaredMediaType: string(m.DeclaredMediaType), Purpose: string(m.Purpose),
		Width: width, Height: height, Blurhash: postgres.ToNullString(m.Blurhash),
		FocusX: fx, FocusY: fy, Description: postgres.ToNullString(m.Description), PosterMediaID: postgres.ToNullString(m.PosterMediaID),
	})
	return n > 0, postgres.Wrap(err, "insert remote media")
}

// RemoteMediaByURL implements content.MediaRepository.
func (r *MediaRepository) RemoteMediaByURL(ctx context.Context, tx uow.Tx, ownerAccountID, remoteURL string) (content.RemoteMedia, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return content.RemoteMedia{}, err
	}
	row, err := q.GetRemoteMediaByURL(ctx, contentgen.GetRemoteMediaByURLParams{OwnerAccountID: ownerAccountID, RemoteUrl: remoteURL})
	if err != nil {
		return content.RemoteMedia{}, postgres.NotFound(err, appcontent.ErrNotFound, "remote media "+remoteURL)
	}
	return remoteMedia(row), nil
}

// FindRemoteMedia implements content.MediaRepository.
func (r *MediaRepository) FindRemoteMedia(ctx context.Context, mediaID string) (content.RemoteMedia, error) {
	row, err := r.db.reader().GetRemoteMedia(ctx, mediaID)
	if err != nil {
		return content.RemoteMedia{}, postgres.NotFound(err, appcontent.ErrNotFound, "remote media "+mediaID)
	}
	return remoteMedia(row), nil
}

// ListRemoteMedia implements content.MediaRepository.
func (r *MediaRepository) ListRemoteMedia(ctx context.Context, ids []string) ([]content.RemoteMedia, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.db.reader().ListRemoteMedia(ctx, ids)
	if err != nil {
		return nil, postgres.Wrap(err, "list remote media")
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
		DeclaredContentType: postgres.FromNullString(row.DeclaredContentType), DeclaredMediaType: content.MediaType(row.DeclaredMediaType), Purpose: content.MediaPurpose(row.Purpose),
		Width: fromNullInt32(row.Width), Height: fromNullInt32(row.Height), Blurhash: postgres.FromNullString(row.Blurhash),
		Description: postgres.FromNullString(row.Description), PosterMediaID: postgres.FromNullString(row.PosterMediaID),
		PosterBlobKey: postgres.FromNullString(row.PosterBlobKey),
	}
	if row.FocusX != nil && row.FocusY != nil {
		m.Focus = &content.MediaFocus{MediaID: row.MediaID, X: *row.FocusX, Y: *row.FocusY}
	}
	return m
}

// SetRemoteMediaProbe implements content.MediaRepository.
func (r *MediaRepository) SetRemoteMediaProbe(ctx context.Context, tx uow.Tx, mediaID, blurhash string, width, height int) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	w, err := toNullInt32(width, "width")
	if err != nil {
		return false, err
	}
	h, err := toNullInt32(height, "height")
	if err != nil {
		return false, err
	}
	n, err := q.SetRemoteMediaProbe(ctx, contentgen.SetRemoteMediaProbeParams{
		Blurhash: postgres.ToNullString(blurhash), Width: w, Height: h, MediaID: mediaID,
	})
	return n > 0, postgres.Wrap(err, "set remote media probe")
}

// SetRemoteMediaPoster implements content.MediaRepository.
func (r *MediaRepository) SetRemoteMediaPoster(ctx context.Context, tx uow.Tx, p content.RemoteMediaPoster) (bool, error) {
	q, err := r.db.queries(tx)
	if err != nil {
		return false, err
	}
	w, err := toNullInt32(p.Width, "width")
	if err != nil {
		return false, err
	}
	h, err := toNullInt32(p.Height, "height")
	if err != nil {
		return false, err
	}
	n, err := q.SetRemoteMediaPoster(ctx, contentgen.SetRemoteMediaPosterParams{
		PosterBlobKey: postgres.ToNullString(p.BlobKey), Blurhash: postgres.ToNullString(p.Blurhash), Width: w, Height: h, MediaID: p.MediaID,
	})
	return n > 0, postgres.Wrap(err, "set remote media poster")
}

// deleteUnreferencedRemoteMedia deletes the remote subtype of a media file unless something uses
// it, and records the blob of its made poster as due for deletion. It reports whether it deleted it.
func deleteUnreferencedRemoteMedia(ctx context.Context, q *contentgen.Queries, mediaID string) (bool, error) {
	key, err := q.DeleteUnreferencedRemoteMedia(ctx, mediaID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return false, nil
	case err != nil:
		return false, err
	case key == nil:
		return true, nil
	}
	return true, q.UpsertMediaBlobDeletion(ctx, contentgen.UpsertMediaBlobDeletionParams{
		BlobKey: *key, DeleteAfter: appcontent.BlobDeletionDue,
	})
}
