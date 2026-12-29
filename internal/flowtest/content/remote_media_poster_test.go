// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/app/blob"
	"github.com/mycroblog/my/internal/app/content"
	domain "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/pkg/testkit"
)

// mediaGate is a MediaFederation that proxies media while open, and records what it was asked.
type mediaGate struct {
	open   bool
	owners []string
}

func (g *mediaGate) ProxiesMedia(_ context.Context, owner string, _ bool) (bool, error) {
	g.owners = append(g.owners, owner)
	return g.open, nil
}

// The poster that the server made of a remote video is served from blob storage under the rules of
// the media proxy: its signature, the restrictions of the owner's domain and of the file's host, and
// the federation mode. One whose blob is missing is not found. The remote server is never asked.
func TestMediaProxyServesStoredPosters(t *testing.T) {
	t.Parallel()
	const key = "posters/one"
	still := testkit.FixturePNG(4, 3, false)
	for _, tc := range []struct {
		name string
		edit func(e *rangeEnv, g *mediaGate, blobs *testkit.MemoryBlobStore, sig *string)
		want error
	}{
		{"served", func(*rangeEnv, *mediaGate, *testkit.MemoryBlobStore, *string) {}, nil},
		{"no signature", func(_ *rangeEnv, _ *mediaGate, _ *testkit.MemoryBlobStore, sig *string) { *sig = "" }, content.ErrNotFound},
		{"the signature of the video", func(e *rangeEnv, _ *mediaGate, _ *testkit.MemoryBlobStore, sig *string) {
			*sig = signature(t, e.proxy, content.ProxyFull)
		}, content.ErrNotFound},
		{"a rejected owner", func(e *rangeEnv, _ *mediaGate, _ *testkit.MemoryBlobStore, _ *string) { e.rej["remote.example"] = true }, content.ErrNotFound},
		{"a rejected host", func(e *rangeEnv, _ *mediaGate, _ *testkit.MemoryBlobStore, _ *string) { e.rej["cdn.example"] = true }, content.ErrNotFound},
		{"the federation mode", func(_ *rangeEnv, g *mediaGate, _ *testkit.MemoryBlobStore, _ *string) { g.open = false }, content.ErrNotFound},
		{"a missing blob", func(_ *rangeEnv, _ *mediaGate, blobs *testkit.MemoryBlobStore, _ *string) {
			if err := blobs.Delete(t.Context(), key); err != nil {
				t.Fatal(err)
			}
		}, content.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gate := &mediaGate{open: true}
			var blobs *testkit.MemoryBlobStore
			e := newRangeEnv(t, func(e *rangeEnv, d *content.ProxyDeps) {
				blobs = testkit.NewMemoryBlobStore(e.clock)
				d.Federation, d.Blobs = gate, blobs
			})
			if _, err := blobs.Put(t.Context(), key, bytes.NewReader(still), blob.PutOptions{ContentType: "image/png"}); err != nil {
				t.Fatal(err)
			}
			e.remote.Set(rangeURL, testkit.RemoteFile{Body: numbered(mp4Start), ContentType: "video/mp4"})
			e.repo.files[remoteMP] = domain.RemoteMedia{
				MediaID: remoteMP, OwnerAccountID: ownerID, RemoteURL: rangeURL, DeclaredMediaType: domain.MediaTypeVideo,
				Purpose: domain.PurposeAttachment, PosterBlobKey: key,
			}
			sig := signature(t, e.proxy, content.ProxySmall)
			tc.edit(e, gate, blobs, &sig)
			m, err := e.proxy.Open(t.Context(), remoteMP, string(content.ProxySmall), sig)
			if !errors.Is(err, tc.want) {
				t.Errorf("Open = %v, want %v", err, tc.want)
			}
			if err == nil {
				var body bytes.Buffer
				if _, err := body.ReadFrom(m.Body); err != nil || !bytes.Equal(body.Bytes(), still) || !strings.HasPrefix(m.ContentType, "image/") {
					t.Errorf("Open = %s, %d bytes, %v; want the stored still", m.ContentType, body.Len(), err)
				}
				_ = m.Body.Close()
				if len(gate.owners) == 0 || gate.owners[0] != ownerID {
					t.Errorf("the federation mode was asked about %v, want the owner", gate.owners)
				}
			}
			if n := len(e.remote.Requests(rangeURL)); n != 0 {
				t.Errorf("%d requests to the remote server, want none", n)
			}
		})
	}
}

// signature returns the signature of the variant of remoteMP that proxy signs.
func signature(t *testing.T, proxy *content.MediaProxy, variant content.ProxyVariant) string {
	t.Helper()
	u, err := url.Parse(proxy.URL(remoteMP, variant))
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("sig")
}
