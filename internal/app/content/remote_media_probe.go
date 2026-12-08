// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// JobProbeRemoteImage reads the blurhash of a remote attachment image that declares none, and
// its dimensions when they are undeclared (ADR-0005 §10): payload {"media_id": "..."}.
const JobProbeRemoteImage = "media.probe_remote_image"

type probeRemoteImagePayload struct {
	MediaID string `json:"media_id"`
}

// probeRemoteImageJob returns the JobProbeRemoteImage of a remote media file; one waits per file.
func probeRemoteImageJob(mediaID string) queue.NewJob {
	payload, _ := json.Marshal(probeRemoteImagePayload{MediaID: mediaID})
	return queue.NewJob{Type: JobProbeRemoteImage, Payload: payload, IdempotencyKey: JobProbeRemoteImage + ":" + mediaID}
}

// handleProbeRemoteImage runs a JobProbeRemoteImage: a remote server that does not answer is
// retried by the default policy, as a remote failure; nothing else is retried but a failure here.
func (s *MediaService) handleProbeRemoteImage(ctx context.Context, j queue.Job) queue.Result {
	var p probeRemoteImagePayload
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.MediaID == "" {
		return queue.Fail(fmt.Errorf("probe remote image payload: %q", j.Payload))
	}
	err := s.ProbeRemoteImage(ctx, p.MediaID)
	switch {
	case errors.Is(err, ErrProxyUpstream):
		return queue.RetryRemote(0, err)
	case err != nil:
		return queue.Retry(0, err)
	}
	return queue.Done()
}

// ProbeRemoteImage reads a remote attachment image that declares no blurhash through the media
// proxy, under its rules (the domain restrictions, the federation mode, the format and size
// limits, and the cache of remote_media_policy), makes only its placeholder (the blurhash of its
// small variant, from its first frame), and stores its blurhash, and its width and height when
// undeclared, on the remote media file.
// A file that is gone, has a blurhash, is not an image, or that the proxy refuses or the
// processor rejects is left as it is, with a nil error; so is every file without a proxy that
// can process images. It fails with an error wrapping ErrProxyUpstream when the remote server
// cannot be reached or answers with a 5xx status, which a later run may not.
func (s *MediaService) ProbeRemoteImage(ctx context.Context, mediaID string) error {
	p := s.d.Proxy
	if p == nil || p.d.Processor == nil {
		return nil
	}
	m, err := s.d.Repository.FindRemoteMedia(ctx, mediaID)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil
	case err != nil:
		return err
	case m.Blurhash != "" || m.DeclaredMediaType != content.MediaTypeImage:
		return nil
	}
	skip := func(why string, err error) error {
		s.d.Logger.DebugContext(ctx, "remote image not probed", slog.String("media_id", mediaID), slog.String("why", why), slog.Any("error", err))
		return nil
	}
	pm, err := p.open(ctx, mediaID, ProxyFull)
	switch {
	case errors.Is(err, ErrNotFound):
		return skip("refused", err)
	case err != nil:
		return err
	}
	defer func() { _ = pm.Body.Close() }()
	if !strings.HasPrefix(pm.ContentType, "image/") {
		return skip("not an image", nil)
	}
	data, err := readProxied(pm)
	if err != nil {
		if err := readError(m, err); !errors.Is(err, ErrNotFound) {
			return err
		}
		return skip("too large", err)
	}
	out, err := p.d.Processor.Placeholder(ctx, data, media.Limits{}, p.d.Sizes, media.Request{Purpose: media.PurposeAttachment})
	switch {
	case media.Rejected(err):
		return skip("rejected", err)
	case err != nil:
		return fmt.Errorf("content: probe remote image %s: %w", mediaID, err)
	case out.Blurhash == "":
		return skip("no blurhash", nil)
	}
	width, height := m.Width, m.Height
	if width <= 0 || height <= 0 {
		width, height = out.Width, out.Height
	}
	return s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		_, err := s.d.Repository.SetRemoteMediaProbe(ctx, tx, mediaID, out.Blurhash, width, height)
		return err
	})
}
