// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/uow"
	domain "github.com/mycroblog/my/internal/domain/content"
)

// proxyRepo is a MediaRepository that holds only remote media files.
type proxyRepo struct {
	content.MediaRepository
	files map[string]domain.RemoteMedia
}

func (r proxyRepo) FindRemoteMedia(_ context.Context, id string) (domain.RemoteMedia, error) {
	if m, ok := r.files[id]; ok {
		return m, nil
	}
	return domain.RemoteMedia{}, fmt.Errorf("remote media %s: %w", id, content.ErrNotFound)
}

type domains map[string]string

func (d domains) AccountDomain(_ context.Context, id string) (string, error) {
	if v, ok := d[id]; ok {
		return v, nil
	}
	return "", errors.New("no such account")
}

type rejected map[string]bool

func (r rejected) RejectsMedia(_ context.Context, domain string) (bool, error) { return r[domain], nil }

func (r rejected) RejectsMediaTx(ctx context.Context, _ uow.Tx, domain string) (bool, error) {
	return r.RejectsMedia(ctx, domain)
}

const (
	ownerID  = "0192f0c1-0000-7000-8000-0000000000a1"
	pngID    = "0192f0c1-0000-7000-8000-000000000001"
	remoteMP = "0192f0c1-0000-7000-8000-000000000002"
)

var pngData = append([]byte("\x89PNG\r\n\x1A\n\x00\x00\x00\x0DIHDR"), bytes.Repeat([]byte{0}, 100)...)

// stubPreview is a media.Processor whose preview is the source behind a marker.
type stubPreview struct{ media.Processor }

func (stubPreview) Preview(_ context.Context, data []byte, _ media.Limits, _ media.Sizes, _ media.Request) (media.Variant, error) {
	return media.Variant{Data: append([]byte("small:"), data[:8]...), ContentType: "image/webp", Extension: "webp", Width: 1, Height: 1}, nil
}

var errStoreDown = errors.New("store down")

// downKV is a store whose reads and writes fail.
type downKV struct{ kernel.KeyValueStore }

func (downKV) Get(context.Context, string, string) ([]byte, error) { return nil, errStoreDown }
func (downKV) Set(context.Context, string, string, []byte, time.Duration) error {
	return errStoreDown
}
