// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"testing"
	"time"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/domain/content"
)

// remoteRecordsVideoPosters ingests a Note with two remote videos, one shaped as Mastodon and my
// send it, with the poster as the icon Image, and one without an icon: the first records its
// icon as a remote image of the author that its PosterMediaID points to, and the second has none.
func remoteRecordsVideoPosters(t *testing.T, e *remoteStatusEnv) {
	const alice = "https://remote.example/users/alice"
	aliceID := e.follower(t, alice)
	id := alice + "/notes/videos"
	e.expect(t, remoteActivity(t, "Create", id+"/activity", alice, remoteNote(id, alice, remoteNow.Add(-time.Minute), map[string]any{
		"content": "<p>videos</p>",
		"attachment": []any{
			map[string]any{
				"type": "Document", "mediaType": "video/mp4", "url": "https://remote.example/files/v.mp4",
				"icon": map[string]any{"type": "Image", "mediaType": "image/png", "url": "https://remote.example/files/p.png"},
			},
			map[string]any{"type": "Document", "mediaType": "video/mp4", "url": "https://remote.example/files/w.mp4"},
		},
	})), appfederation.InboxHandled)

	rev := e.post(t, id).Revision
	if len(rev.Attachments) != 2 {
		t.Fatalf("attachments = %+v, want the two videos", rev.Attachments)
	}
	video, err := e.h.Media.FindRemoteMedia(t.Context(), rev.Attachments[0].MediaID)
	if err != nil || video.DeclaredMediaType != content.MediaTypeVideo || video.PosterMediaID == "" {
		t.Fatalf("video with an icon = %+v, %v; want a video with a poster", video, err)
	}
	poster, err := e.h.Media.FindRemoteMedia(t.Context(), video.PosterMediaID)
	if err != nil || poster.RemoteURL != "https://remote.example/files/p.png" || poster.OwnerAccountID != aliceID ||
		poster.DeclaredMediaType != content.MediaTypeImage || poster.DeclaredContentType != "image/png" {
		t.Errorf("poster = %+v, %v; want the icon as alice's remote PNG image", poster, err)
	}
	plain, err := e.h.Media.FindRemoteMedia(t.Context(), rev.Attachments[1].MediaID)
	if err != nil || plain.DeclaredMediaType != content.MediaTypeVideo || plain.PosterMediaID != "" {
		t.Errorf("video without an icon = %+v, %v; want a video without a poster", plain, err)
	}
}
