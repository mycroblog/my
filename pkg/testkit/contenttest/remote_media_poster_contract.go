// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"context"
	"reflect"
	"slices"
	"testing"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// mediaRepoRemotePoster checks SetRemoteMediaPoster, which records the poster made of a remote video
// once, with the blurhash and the dimensions only where the file has none, and never beside a
// declared still or for a gone file.
func mediaRepoRemotePoster(t *testing.T, r *mediaRepo) {
	owner := r.id()
	insert := func(name string, edit func(*content.RemoteMedia)) content.RemoteMedia {
		t.Helper()
		rm := content.RemoteMedia{
			MediaID: r.id(), OwnerAccountID: owner, RemoteURL: "https://remote.example/" + name, DeclaredContentType: "video/mp4",
			DeclaredMediaType: content.MediaTypeVideo, Purpose: content.PurposeAttachment,
		}
		if edit != nil {
			edit(&rm)
		}
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			m := content.MediaFile{ID: rm.MediaID, OwnerAccountID: owner, Origin: content.MediaOriginRemote, CreatedAt: r.se.Clock.Now()}
			if err := r.repo.InsertMediaFile(ctx, tx, m); err != nil {
				return err
			}
			_, err := r.repo.InsertRemoteMedia(ctx, tx, rm)
			return err
		})
		return rm
	}
	set := func(id, key string) bool {
		t.Helper()
		var ok bool
		r.tx(t, func(ctx context.Context, tx uow.Tx) (err error) {
			ok, err = r.repo.SetRemoteMediaPoster(ctx, tx, content.RemoteMediaPoster{MediaID: id, BlobKey: key, Blurhash: "LMADE", Width: 1280, Height: 720})
			return err
		})
		return ok
	}
	check := func(when string, want content.RemoteMedia) {
		t.Helper()
		if got, err := r.repo.FindRemoteMedia(t.Context(), want.MediaID); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: FindRemoteMedia = %+v, %v; want %+v", when, got, err, want)
		}
	}

	for _, tc := range []struct {
		name string
		edit func(*content.RemoteMedia)
		want func(*content.RemoteMedia)
	}{
		{"undeclared", nil, func(m *content.RemoteMedia) { m.Blurhash, m.Width, m.Height = "LMADE", 1280, 720 }},
		{
			"declared blurhash", func(m *content.RemoteMedia) { m.Blurhash = "LDECLARED" },
			func(m *content.RemoteMedia) { m.Width, m.Height = 1280, 720 },
		},
		{
			"declared size", func(m *content.RemoteMedia) { m.Width, m.Height = 640, 480 },
			func(m *content.RemoteMedia) { m.Blurhash = "LMADE" },
		},
		{
			"declared both", func(m *content.RemoteMedia) { m.Blurhash, m.Width, m.Height = "LDECLARED", 640, 480 },
			func(*content.RemoteMedia) {},
		},
	} {
		m := insert(tc.name, tc.edit)
		if !set(m.MediaID, "posters/"+m.MediaID) {
			t.Errorf("%s: SetRemoteMediaPoster = false, want true", tc.name)
		}
		want := m
		want.PosterBlobKey = "posters/" + m.MediaID
		tc.want(&want)
		check(tc.name, want)
		if set(m.MediaID, "posters/second") {
			t.Errorf("%s: SetRemoteMediaPoster(a file with a poster) = true, want false", tc.name)
		}
		check(tc.name+", set again", want)
		// The reads of several files and by URL tell the poster too.
		if got, err := r.repo.ListRemoteMedia(t.Context(), []string{m.MediaID}); err != nil || !reflect.DeepEqual(got, []content.RemoteMedia{want}) {
			t.Errorf("%s: ListRemoteMedia = %+v, %v; want %+v", tc.name, got, err, want)
		}
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			if got, err := r.repo.RemoteMediaByURL(ctx, tx, owner, m.RemoteURL); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s: RemoteMediaByURL = %+v, %v; want %+v", tc.name, got, err, want)
			}
			return nil
		})
	}

	still := insert("still.png", func(m *content.RemoteMedia) {
		m.DeclaredContentType, m.DeclaredMediaType = "image/png", content.MediaTypeImage
	})
	declared := insert("declared.mp4", func(m *content.RemoteMedia) { m.PosterMediaID = still.MediaID })
	if set(declared.MediaID, "posters/declared") {
		t.Error("SetRemoteMediaPoster(a file with a declared still) = true, want false")
	}
	check("declared still", declared)
	if set(r.id(), "posters/gone") {
		t.Error("SetRemoteMediaPoster(a gone file) = true, want false")
	}
}

// emojiRepoPurgePosters checks that the purge of a remote emoji records the posters of its media
// files as due for deletion at once, and those of an emoji that stays not.
func emojiRepoPurgePosters(t *testing.T, r *emojiRepo) {
	purge, ok := r.repo.(appcontent.EmojiPurgeRepository)
	if !ok {
		t.Fatalf("the custom emoji repository %T does not implement content.EmojiPurgeRepository", r.repo)
	}
	posted := func(shortcode string) (content.CustomEmoji, string) {
		t.Helper()
		e, _ := r.emoji(t, shortcode, "remote.example", "")
		mediaID := r.remoteMedia(t, "https://remote.example/files/"+shortcode)
		r.tx(t, func(ctx context.Context, tx uow.Tx) error {
			ok, err := r.h.Media.SetRemoteMediaPoster(ctx, tx, content.RemoteMediaPoster{MediaID: mediaID, BlobKey: "posters/" + shortcode, Blurhash: "LMADE", Width: 4, Height: 3})
			if err == nil && !ok {
				t.Errorf("SetRemoteMediaPoster(%s) = false, want true", shortcode)
			}
			return err
		})
		return e, mediaID
	}
	purged, purgedMedia := posted("purged")
	posted("kept")
	r.tx(t, func(ctx context.Context, tx uow.Tx) error {
		ok, err := purge.PurgeRemoteEmoji(ctx, tx, purged.ID, []string{purgedMedia})
		if err == nil && !ok {
			t.Error("PurgeRemoteEmoji = false, want true")
		}
		return err
	})
	due, err := r.h.Media.ListDueBlobDeletions(t.Context(), appcontent.BlobDeletionDue, 10)
	if err != nil || !slices.Equal(due, []string{"posters/purged"}) {
		t.Errorf("ListDueBlobDeletions(due at once) = %v, %v; want the poster of the purged emoji's file", due, err)
	}
}
