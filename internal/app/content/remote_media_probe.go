// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// JobProbeRemoteImage reads the blurhash of a remote attachment image that declares none, and
// its dimensions when they are undeclared (ADR-0005 §10): payload {"media_id": "..."}.
const JobProbeRemoteImage = "media.probe_remote_image"

// RemoteImageProbeAttempts is the number of runs of a JobProbeRemoteImage whose remote server does
// not answer. After the last the job ends without a blurhash and without becoming a dead job.
const RemoteImageProbeAttempts = RemoteImagePrefetchAttempts

type probeRemoteImagePayload struct {
	MediaID string `json:"media_id"`
}

// remoteImageOrder is the ordering key of the jobs that fetch a remote image, so that its probe and
// its prefetch never run at once, and the later finds the copy that the earlier kept.
func remoteImageOrder(mediaID string) string { return "media.remote_image:" + mediaID }

// needsProbe reports whether m is an attachment image without a blurhash.
func needsProbe(m content.RemoteMedia) bool {
	return m.Purpose == content.PurposeAttachment && m.DeclaredMediaType == content.MediaTypeImage && m.Blurhash == ""
}

// readsRemoteImages reports whether the service can enqueue and run the jobs that read remote images.
func (s *MediaService) readsRemoteImages() bool {
	return s.d.Outbox != nil && s.d.Proxy != nil && s.d.Proxy.d.Processor != nil
}

// probeRemoteImageJob returns the JobProbeRemoteImage of a remote media file; one waits per file.
func probeRemoteImageJob(mediaID string) queue.NewJob {
	payload, _ := json.Marshal(probeRemoteImagePayload{MediaID: mediaID})
	return queue.NewJob{
		Type: JobProbeRemoteImage, Payload: payload,
		IdempotencyKey: JobProbeRemoteImage + ":" + mediaID, OrderingKey: remoteImageOrder(mediaID),
	}
}

// handleProbeRemoteImage runs a JobProbeRemoteImage: a remote server that does not answer is
// retried up to RemoteImageProbeAttempts runs, unless the media proxy gave the file up; nothing else
// is retried but a failure here, by the default policy.
func (s *MediaService) handleProbeRemoteImage(ctx context.Context, j queue.Job) queue.Result {
	var p probeRemoteImagePayload
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.MediaID == "" {
		return queue.Fail(fmt.Errorf("probe remote image payload: %q", j.Payload))
	}
	err := s.ProbeRemoteImage(ctx, p.MediaID)
	switch {
	case remoteImageEnds(ctx, err, j.Attempt >= RemoteImageProbeAttempts):
		s.d.Logger.InfoContext(ctx, "remote image not probed", slog.String("media_id", p.MediaID), slog.Int("attempts", j.Attempt), slog.Any("error", err))
		return queue.Done()
	case errors.Is(err, ErrProxyUpstream):
		return queue.RetryRemote(0, err)
	case err != nil:
		return queue.Retry(0, err)
	}
	return queue.Done()
}

// remoteImageEnds reports whether a job that reads a remote image ends with err, a failure of the
// remote server: at its last run, or when the media proxy gave the file up, which outlasts the
// job's next runs. A run that was stopped proves nothing about the server.
func remoteImageEnds(ctx context.Context, err error, last bool) bool {
	return errors.Is(err, ErrProxyUpstream) && ctx.Err() == nil && (last || errors.Is(err, errRemoteMediaGivenUp))
}

// ProbeRemoteImage reads a remote attachment image that declares no blurhash through the media
// proxy, under its rules (the domain restrictions, the federation mode, the format and size
// limits, and the cache of remote_media_policy), makes only its placeholder (the blurhash of its
// small variant, from its first frame), and stores its blurhash, and its width and height when
// undeclared, on the remote media file. The copy that the policy keeps is recorded when it returns.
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
	_, err = s.probe(ctx, m, 0)
	return err
}

// probe runs ProbeRemoteImage on m, an image without a blurhash, and reports whether the proxy
// serves the file as an image that the processor takes. timeout bounds the fetch
// (fetchMode.timeout).
func (s *MediaService) probe(ctx context.Context, m content.RemoteMedia, timeout time.Duration) (bool, error) {
	p, mediaID := s.d.Proxy, m.MediaID
	skip := func(why string, err error) (bool, error) {
		s.d.Logger.DebugContext(ctx, "remote image not probed", slog.String("media_id", mediaID), slog.String("why", why), slog.Any("error", err))
		return false, nil
	}
	pm, err := p.open(ctx, mediaID, ProxyFull, fetchMode{keep: p.keepNow, timeout: timeout})
	switch {
	case errors.Is(err, ErrNotFound):
		return skip("refused", err)
	case err != nil:
		return false, err
	}
	defer func() { _ = pm.Body.Close() }()
	if !strings.HasPrefix(pm.ContentType, "image/") {
		return skip("not an image", nil)
	}
	data, err := readProxied(pm)
	if err != nil {
		if err := readError(m, err); !errors.Is(err, ErrNotFound) {
			return false, err
		}
		return skip("too large", err)
	}
	out, err := p.d.Processor.Placeholder(ctx, data, media.Limits{}, p.d.Sizes, media.Request{Purpose: media.PurposeAttachment})
	switch {
	case media.Rejected(err):
		return skip("rejected", err)
	case err != nil:
		return false, fmt.Errorf("content: probe remote image %s: %w", mediaID, err)
	case out.Blurhash == "":
		return skip("no blurhash", nil)
	}
	width, height := m.Width, m.Height
	if width <= 0 || height <= 0 {
		width, height = out.Width, out.Height
	}
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		_, err := s.d.Repository.SetRemoteMediaProbe(ctx, tx, mediaID, out.Blurhash, width, height)
		return err
	})
	return err == nil, err
}
