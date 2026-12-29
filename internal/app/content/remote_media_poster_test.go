// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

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
		edit func(e *proxyEnv, g *mediaGate, blobs *testkit.MemoryBlobStore, sig *string)
		want error
	}{
		{"served", func(*proxyEnv, *mediaGate, *testkit.MemoryBlobStore, *string) {}, nil},
		{"no signature", func(_ *proxyEnv, _ *mediaGate, _ *testkit.MemoryBlobStore, sig *string) { *sig = "" }, content.ErrNotFound},
		{"the signature of the video", func(e *proxyEnv, _ *mediaGate, _ *testkit.MemoryBlobStore, sig *string) {
			*sig = signature(t, e.proxy, content.ProxyFull)
		}, content.ErrNotFound},
		{"a rejected owner", func(e *proxyEnv, _ *mediaGate, _ *testkit.MemoryBlobStore, _ *string) { e.rej["remote.example"] = true }, content.ErrNotFound},
		{"a rejected host", func(e *proxyEnv, _ *mediaGate, _ *testkit.MemoryBlobStore, _ *string) { e.rej["cdn.example"] = true }, content.ErrNotFound},
		{"the federation mode", func(_ *proxyEnv, g *mediaGate, _ *testkit.MemoryBlobStore, _ *string) { g.open = false }, content.ErrNotFound},
		{"a missing blob", func(_ *proxyEnv, _ *mediaGate, blobs *testkit.MemoryBlobStore, _ *string) {
			if err := blobs.Delete(t.Context(), key); err != nil {
				t.Fatal(err)
			}
		}, content.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, gate := newProxyEnv(t), &mediaGate{open: true}
			clock := testkit.NewClock(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
			blobs := testkit.NewMemoryBlobStore(clock)
			if _, err := blobs.Put(t.Context(), key, bytes.NewReader(still), blob.PutOptions{ContentType: "image/png"}); err != nil {
				t.Fatal(err)
			}
			e.repo.files[remoteMP] = domain.RemoteMedia{
				MediaID: remoteMP, OwnerAccountID: ownerID, RemoteURL: "https://cdn.example/v.mp4", DeclaredMediaType: domain.MediaTypeVideo,
				Purpose: domain.PurposeAttachment, PosterBlobKey: key,
			}
			proxy, err := content.NewMediaProxy(content.ProxyDeps{
				Repository: e.repo, HTTP: e.http, Accounts: domains{ownerID: "remote.example"}, Policy: e.rej, Federation: gate, Blobs: blobs, Clock: clock,
				Settings: func(context.Context) (content.ProxySettings, error) {
					return content.ProxySettings{Policy: content.RemoteMediaCacheNone, CacheTTL: time.Hour}, nil
				},
				Keys: [][]byte{bytes.Repeat([]byte("k"), 32)}, BaseURL: "https://social.example/", Processor: stubPreview{},
			})
			if err != nil {
				t.Fatal(err)
			}
			e.proxy = proxy
			sig := signature(t, proxy, content.ProxySmall)
			tc.edit(e, gate, blobs, &sig)
			m, err := proxy.Open(t.Context(), remoteMP, string(content.ProxySmall), sig)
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
			if n := len(e.http.requests); n != 0 {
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
