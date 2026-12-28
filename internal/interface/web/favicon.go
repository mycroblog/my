// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"context"
	"encoding/binary"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/mycroblog/my/internal/domain/instance"
)

// FaviconKeep is how long a Handler keeps the /favicon.ico it made from the brand icon before it
// reads the icon again, so that a change of the icon is served after at most this time.
const FaviconKeep = time.Minute

const (
	// faviconPath is the icon that clients look for without a link: the build's file, unless the
	// brand icon is set.
	faviconPath = "favicon.ico"
	// faviconContentType is what browsers and the WHATWG MIME Sniffing Standard call an ICO file.
	faviconContentType = "image/x-icon"
	// cacheFavicon lets clients keep the icon for an hour: they ask for it often, and its URL is fixed.
	cacheFavicon = "public, max-age=3600"
)

// faviconCache keeps the /favicon.ico of the brand icon for FaviconKeep, and makes it once for the
// concurrent requests that find none.
type faviconCache struct {
	flight singleflight.Group
	kept   atomic.Pointer[keptFavicon]
}

// keptFavicon is the ICO file made at madeAt; ico is nil when the build's file applies.
type keptFavicon struct {
	ico    []byte
	etag   string
	madeAt time.Time
}

// serveFavicon serves /favicon.ico: an ICO file of the brand icon's 32 and 48 px files, or the
// build's file when there is none, and the server's 404 when the build has no such file either.
func (h *Handler) serveFavicon(w http.ResponseWriter, r *http.Request) {
	icon, err := h.currentFavicon(r.Context())
	if err != nil {
		// Logged once by the read that failed, not by each request that waited for it.
		internalError(w)
		return
	}
	if icon.ico == nil {
		if _, ok := h.files[faviconPath]; !ok {
			h.o.NotFound(w, r)
			return
		}
	}
	hd := w.Header()
	hd.Set("Content-Type", faviconContentType)
	hd.Set("X-Content-Type-Options", "nosniff")
	if icon.ico == nil {
		h.serveFile(w, r, faviconPath, cacheFavicon)
		return
	}
	hd.Set("Cache-Control", cacheFavicon)
	document{body: icon.ico, etag: icon.etag, contentType: faviconContentType}.serve(w, r)
}

// currentFavicon returns the kept icon while it is fresh, and makes it again otherwise. The end of
// ctx does not end the making, whose result serves every request; a failure is logged and not kept.
func (h *Handler) currentFavicon(ctx context.Context) (*keptFavicon, error) {
	if h.o.Brands == nil || h.o.BrandFile == nil {
		return &keptFavicon{}, nil
	}
	if k := h.freshFavicon(); k != nil {
		return k, nil
	}
	v, err, _ := h.favicon.flight.Do(faviconPath, func() (any, error) {
		// A request that found the icon stale may come after another flight made it.
		if k := h.freshFavicon(); k != nil {
			return k, nil
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), brandReadTimeout)
		defer cancel()
		k := &keptFavicon{madeAt: h.now()}
		var err error
		if k.ico, err = h.brandFavicon(ctx); err != nil {
			h.o.Logger.ErrorContext(ctx, "web: read the brand icon for /favicon.ico failed", slog.Any("error", err))
			return nil, err
		}
		if k.ico != nil {
			k.etag = etag(k.ico)
		}
		h.favicon.kept.Store(k)
		return k, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*keptFavicon), nil
}

// freshFavicon returns the kept icon, or nil when there is none or it is FaviconKeep old.
func (h *Handler) freshFavicon() *keptFavicon {
	k := h.favicon.kept.Load()
	if k == nil || h.now().Sub(k.madeAt) >= FaviconKeep {
		return nil
	}
	return k
}

// brandFavicon makes the ICO file of the current brand icon from its files that are stored, nil
// when it is not set or has neither.
func (h *Handler) brandFavicon(ctx context.Context) ([]byte, error) {
	b, err := h.o.Brands(ctx)
	if err != nil || b.Icon == nil {
		return nil, err
	}
	var images []icoImage
	for _, rendition := range []instance.BrandRendition{instance.RenditionFavicon32, instance.RenditionFavicon48} {
		f, open, found, err := h.o.BrandFile(ctx, b.Icon.ID, rendition)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		body, found, err := h.brandFiles.content(ctx, brandFileRef{revisionID: b.Icon.ID, rendition: rendition}, open)
		if err != nil {
			return nil, err
		}
		if found {
			images = append(images, icoImage{width: f.Width, height: f.Height, png: body})
		}
	}
	if len(images) == 0 {
		return nil, nil
	}
	return encodeICO(images), nil
}

// icoImage is a PNG file, less than 256 pixels wide and high, to put into an ICO file.
type icoImage struct {
	width, height int
	png           []byte
}

// encodeICO returns the ICO file that holds the PNG files as they are: the header, a directory
// entry of each image, then the images, all numbers little-endian.
func encodeICO(images []icoImage) []byte {
	const headerBytes, entryBytes = 6, 16
	offset := headerBytes + entryBytes*len(images)
	size := offset
	for _, img := range images {
		size += len(img.png)
	}
	le := binary.LittleEndian
	ico := make([]byte, 0, size)
	ico = le.AppendUint16(ico, 0)                   // reserved
	ico = le.AppendUint16(ico, 1)                   // an icon, not a cursor
	ico = le.AppendUint16(ico, uint16(len(images))) //nolint:gosec // the icon renditions are a handful
	for _, img := range images {
		ico = append(ico, byte(img.width), byte(img.height), 0, 0) //nolint:gosec // the sizes are below 256; then no palette, and a reserved byte
		ico = le.AppendUint16(ico, 1)                              // color planes
		ico = le.AppendUint16(ico, 32)                             // bits per pixel
		ico = le.AppendUint32(ico, uint32(len(img.png)))           //nolint:gosec // brandCache.content bounds it by maxBrandFileBytes
		ico = le.AppendUint32(ico, uint32(offset))                 //nolint:gosec // the sum of the bounded sizes before it
		offset += len(img.png)
	}
	for _, img := range images {
		ico = append(ico, img.png...)
	}
	return ico
}
