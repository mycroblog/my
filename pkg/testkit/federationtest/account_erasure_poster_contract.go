// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"context"
	"errors"
	"slices"
	"testing"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// erasureRepoPosters checks that the erasure of an account's remote media files records the posters
// that the server made of its videos as due for deletion at once, each with the batch that deletes
// its file, and leaves those of other accounts.
func erasureRepoPosters(t *testing.T, r *erasureRepo) {
	ctx := t.Context()
	erased, other := r.account(t), r.account(t)
	video := func(owner, poster string) string {
		id := r.ids.NewID()
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			if err := r.h.Media.InsertMediaFile(ctx, tx, content.MediaFile{ID: id, OwnerAccountID: owner, Origin: content.MediaOriginRemote, CreatedAt: r.clock.Now()}); err != nil {
				return err
			}
			if _, err := r.h.Media.InsertRemoteMedia(ctx, tx, content.RemoteMedia{
				MediaID: id, OwnerAccountID: owner, RemoteURL: "https://remote.example/" + id + ".mp4", DeclaredMediaType: content.MediaTypeVideo, Purpose: content.PurposeAttachment,
			}); err != nil || poster == "" {
				return err
			}
			ok, err := r.h.Media.SetRemoteMediaPoster(ctx, tx, content.RemoteMediaPoster{MediaID: id, BlobKey: poster, Blurhash: "LMADE", Width: 4, Height: 3})
			if err == nil && !ok {
				t.Errorf("SetRemoteMediaPoster(%s) = false, want true", poster)
			}
			return err
		})
		return id
	}
	files := []string{video(erased, "posters/a"), video(erased, "posters/b"), video(erased, "")}
	kept := video(other, "posters/kept")

	for i := 0; ; i++ {
		if i == 10 {
			t.Fatal("EraseInteractionsBy still erases after 10 calls")
		}
		var n int64
		r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
			n, err = r.h.ContentErasure.EraseInteractionsBy(ctx, tx, erased, 1)
			return err
		})
		due, err := r.h.Media.ListDueBlobDeletions(ctx, appcontent.BlobDeletionDue, 10)
		if err != nil {
			t.Fatal(err)
		}
		for j, key := range []string{"posters/a", "posters/b"} {
			_, err := r.h.Media.FindRemoteMedia(ctx, files[j])
			if gone := errors.Is(err, appcontent.ErrNotFound); gone != slices.Contains(due, key) {
				t.Errorf("after batch %d, the file of %s is gone: %v, and the deletions due are %v", i+1, key, gone, due)
			}
		}
		if n == 0 {
			slices.Sort(due)
			if want := []string{"posters/a", "posters/b"}; !slices.Equal(due, want) {
				t.Errorf("after the erasure, ListDueBlobDeletions = %v, want %v", due, want)
			}
			break
		}
	}
	for _, id := range files {
		if _, err := r.h.Media.FindRemoteMedia(ctx, id); !errors.Is(err, appcontent.ErrNotFound) {
			t.Errorf("FindRemoteMedia(an erased account's file) = %v, want ErrNotFound", err)
		}
	}
	if m, err := r.h.Media.FindRemoteMedia(ctx, kept); err != nil || m.PosterBlobKey != "posters/kept" {
		t.Errorf("FindRemoteMedia(the other account's) = %+v, %v; want it kept with its poster", m, err)
	}
}
