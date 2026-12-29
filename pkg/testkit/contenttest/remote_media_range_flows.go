// SPDX-License-Identifier: AGPL-3.0-only

package contenttest

import (
	"bytes"
	"errors"
	"io"
	"net/url"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/blob"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/pkg/testkit"
)

// rangeVideo is an MP4 file whose parts differ from each other.
func rangeVideo() []byte {
	return testkit.MP4File(testkit.MP4Options{VideoCodec: "avc1", Width: 16, Height: 16, Frames: 40, Seconds: 1})
}

// video records a remote video at remoteURL, which remote serves.
func (c *cacheEnv) video(t *testing.T, remote *testkit.RemoteFiles, remoteURL string, f testkit.RemoteFile) content.RemoteMedia {
	t.Helper()
	remote.Set(remoteURL, f)
	var m content.RemoteMedia
	err := c.h.UnitOfWork.Tx(t.Context(), func(tx uow.Tx) error {
		var err error
		m, err = c.service.RecordRemoteMedia(t.Context(), tx, appcontent.RemoteMediaInput{
			OwnerAccountID: mediaOwner, RemoteURL: remoteURL, DeclaredMediaType: content.MediaTypeVideo,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// openRange opens a part of a remote media file through proxy. The caller closes the body.
func openRange(t *testing.T, proxy *appcontent.MediaProxy, m content.RemoteMedia, rng appcontent.ByteRange) (*appcontent.ProxiedMedia, error) {
	t.Helper()
	u, err := url.Parse(proxy.URL(m.MediaID, appcontent.ProxyFull))
	if err != nil {
		t.Fatal(err)
	}
	return proxy.OpenRange(t.Context(), m.MediaID, string(appcontent.ProxyFull), u.Query().Get("sig"), rng)
}

// wantPart checks that proxy answers rng with the bytes first to last of data.
func wantPart(t *testing.T, proxy *appcontent.MediaProxy, m content.RemoteMedia, data []byte, rng appcontent.ByteRange, first, last int64) {
	t.Helper()
	pm, err := openRange(t, proxy, m, rng)
	if err != nil {
		t.Errorf("OpenRange(%+v) = %v", rng, err)
		return
	}
	defer func() { _ = pm.Body.Close() }()
	got, err := io.ReadAll(pm.Body)
	if want := data[first : last+1]; err != nil || !bytes.Equal(got, want) || pm.Length != int64(len(want)) {
		t.Errorf("OpenRange(%+v) = %d bytes of a length of %d, %v; want the bytes %d-%d", rng, len(got), pm.Length, err, first, last)
	}
	if want := (appcontent.ServedRange{First: first, Last: last, Size: int64(len(data))}); pm.Range == nil || *pm.Range != want {
		t.Errorf("OpenRange(%+v).Range = %+v, want %+v", rng, pm.Range, want)
	}
	if pm.ContentType != "video/mp4" || !pm.AcceptRanges {
		t.Errorf("OpenRange(%+v) = %q with AcceptRanges %v, want video/mp4 with ranges", rng, pm.ContentType, pm.AcceptRanges)
	}
}

// mediaCutsRangesFromKeptCopies checks that the media proxy cuts the ranges of a remote video from
// its kept copy, in memory and in a local file, without a request to the remote server, which here
// serves no ranges itself.
func mediaCutsRangesFromKeptCopies(t *testing.T, e *mediaEnv) {
	data := rangeVideo()
	size := int64(len(data))
	stores := map[string]blob.Store{"memory": e.blobs}
	if e.h.NewFileBlobs != nil {
		stores["files"] = e.h.NewFileBlobs(t)
	}
	c := newCacheEnv(t, e, 0)
	for name, store := range stores {
		t.Run(name, func(t *testing.T) {
			remote := testkit.NewRemoteFiles()
			proxy := c.proxyWith(t, e.h.Media, store, remote, 0)
			m := c.video(t, remote, "https://remote.example/kept-"+name+".mp4", testkit.RemoteFile{Body: data, ContentType: "text/html", IgnoresRanges: true})
			if _, got, err := serveRemote(t, proxy, m, appcontent.ProxyFull); err != nil || !bytes.Equal(got, data) {
				t.Fatalf("Open = %d bytes, %v; want the file", len(got), err)
			}
			c.flush(t, proxy)
			if _, ok := c.entry(t, m.RemoteURL); !ok {
				t.Fatal("no copy is kept")
			}

			for _, tc := range []struct {
				rng         appcontent.ByteRange
				first, last int64
			}{
				{appcontent.ByteRange{First: 0, Last: 0}, 0, 0},
				{appcontent.ByteRange{First: 5, Last: 9}, 5, 9},
				{appcontent.ByteRange{First: 200, Last: 299}, 200, 299},
				{appcontent.ByteRange{First: 0, Last: -1}, 0, size - 1},
				{appcontent.ByteRange{First: 200, Last: -1}, 200, size - 1},
				{appcontent.ByteRange{First: size - 1, Last: -1}, size - 1, size - 1},
				{appcontent.ByteRange{First: 200, Last: size + 100}, 200, size - 1},
				{appcontent.ByteRange{First: -1, Last: 1}, size - 1, size - 1},
				{appcontent.ByteRange{First: -1, Last: 10}, size - 10, size - 1},
				{appcontent.ByteRange{First: -1, Last: size + 100}, 0, size - 1},
			} {
				wantPart(t, proxy, m, data, tc.rng, tc.first, tc.last)
			}
			for _, rng := range []appcontent.ByteRange{{First: size, Last: -1}, {First: size + 5, Last: size + 9}, {First: -1, Last: 0}} {
				var refused *appcontent.RangeNotSatisfiableError
				if _, err := openRange(t, proxy, m, rng); !errors.As(err, &refused) || refused.Size != size {
					t.Errorf("OpenRange(%+v) = %v, want a RangeNotSatisfiableError of %d bytes", rng, err, size)
				}
			}
			if pm, got, err := serveRemote(t, proxy, m, appcontent.ProxyFull); err != nil || !bytes.Equal(got, data) || pm.Range != nil || !pm.AcceptRanges {
				t.Errorf("Open of the copy = %+v, %d bytes, %v; want the whole file with AcceptRanges", pm, len(got), err)
			}
			if reqs := remote.Requests(m.RemoteURL); len(reqs) != 1 {
				t.Errorf("the remote server got the requests %q, want only the first", reqs)
			}
		})
	}
}

// mediaKeepsCopiesOfWholeRangesOnly checks which ranges of a remote video without a copy leave one:
// the range of the whole file under the policy all, and nothing of a part, of a file cut short, or
// under the policy none.
func mediaKeepsCopiesOfWholeRangesOnly(t *testing.T, e *mediaEnv) {
	data := rangeVideo()
	size := int64(len(data))
	c := newCacheEnv(t, e, 0)
	whole := appcontent.ByteRange{First: 0, Last: -1}
	for _, tc := range []struct {
		name        string
		policy      appcontent.RemoteMediaPolicy
		rng         appcontent.ByteRange
		first, last int64
		kept        bool
	}{
		{"all-whole", appcontent.RemoteMediaCacheAll, whole, 0, size - 1, true},
		{"all-part", appcontent.RemoteMediaCacheAll, appcontent.ByteRange{First: 5, Last: 9}, 5, 9, false},
		{"all-head", appcontent.RemoteMediaCacheAll, appcontent.ByteRange{First: 0, Last: 99}, 0, 99, false},
		{"all-tail", appcontent.RemoteMediaCacheAll, appcontent.ByteRange{First: 5, Last: -1}, 5, size - 1, false},
		{"none-whole", appcontent.RemoteMediaCacheNone, whole, 0, size - 1, false},
		{"none-part", appcontent.RemoteMediaCacheNone, appcontent.ByteRange{First: 5, Last: 9}, 5, 9, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c.set(tc.policy, time.Hour)
			remote := testkit.NewRemoteFiles()
			proxy := c.proxyWith(t, e.h.Media, c.blobs, remote, 0)
			m := c.video(t, remote, "https://remote.example/miss-"+tc.name+".mp4", testkit.RemoteFile{Body: data, ContentType: "video/mp4"})
			wantPart(t, proxy, m, data, tc.rng, tc.first, tc.last)
			c.flush(t, proxy)

			entry, ok := c.entry(t, m.RemoteURL)
			if ok != tc.kept {
				t.Fatalf("a copy is kept: %v, want %v", ok, tc.kept)
			}
			if !tc.kept {
				return
			}
			if entry.ContentType != "video/mp4" || entry.FileSize != size || !bytes.Equal(e.blobs.Bytes(entry.BlobKey), data) {
				t.Errorf("cache entry = %+v, want the whole file", entry)
			}
			before := len(remote.Requests(m.RemoteURL))
			wantPart(t, proxy, m, data, appcontent.ByteRange{First: 200, Last: 299}, 200, 299)
			if n := len(remote.Requests(m.RemoteURL)) - before; n != 0 {
				t.Errorf("a range of the copy sent %d requests", n)
			}
		})
	}

	t.Run("cut short", func(t *testing.T) {
		c.set(appcontent.RemoteMediaCacheAll, time.Hour)
		remote := testkit.NewRemoteFiles()
		proxy := c.proxyWith(t, e.h.Media, c.blobs, remote, 0)
		m := c.video(t, remote, "https://remote.example/miss-cut.mp4", testkit.RemoteFile{Body: data, ContentType: "video/mp4", Alter: func(resp *kernel.HTTPResponse) {
			resp.Body = io.NopCloser(io.MultiReader(io.LimitReader(resp.Body, size/2), failingReader{io.ErrUnexpectedEOF}))
		}})
		if pm, err := openRange(t, proxy, m, whole); err == nil {
			if got, err := io.ReadAll(pm.Body); err == nil {
				t.Errorf("a file cut short was served as %d bytes without an error", len(got))
			}
			_ = pm.Body.Close()
		}
		c.flush(t, proxy)
		if entry, ok := c.entry(t, m.RemoteURL); ok {
			t.Errorf("cache entry %+v kept of a file cut short", entry)
		}
	})

	t.Run("reader leaves", func(t *testing.T) {
		remote := testkit.NewRemoteFiles()
		proxy := c.proxyWith(t, e.h.Media, c.blobs, remote, 0)
		m := c.video(t, remote, "https://remote.example/miss-left.mp4", testkit.RemoteFile{Body: data, ContentType: "video/mp4"})
		pm, err := openRange(t, proxy, m, whole)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.CopyN(io.Discard, pm.Body, 10); err != nil {
			t.Fatal(err)
		}
		_ = pm.Body.Close()
		c.flush(t, proxy)
		if entry, ok := c.entry(t, m.RemoteURL); ok && !bytes.Equal(e.blobs.Bytes(entry.BlobKey), data) {
			t.Errorf("cache entry %+v holds a part of the file", entry)
		}
	})
}
