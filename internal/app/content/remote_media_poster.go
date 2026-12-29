// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	mathrand "math/rand/v2"
	"strings"
	"time"

	"github.com/mycroblog/my/internal/app/blob"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

const (
	// JobMakeRemotePoster makes the poster of a remote attachment video that declares none
	// (ADR-0005 §10): payload {"media_id": "..."}.
	JobMakeRemotePoster = "media.make_remote_poster"
	// RemotePosterAttempts is the number of runs of a JobMakeRemotePoster whose remote server does not
	// answer or whose plugin fails. After the last the job ends without a poster and without becoming a
	// dead job. A failure of this server's stores is retried by the default policy.
	RemotePosterAttempts = 5
	// RemotePosterConcurrency is how many JobMakeRemotePoster a process runs at once, each with a video
	// of up to 100 MiB in a temporary file; the others are postponed.
	RemotePosterConcurrency = 2
	// remotePosterWait is the shortest wait of a postponed run; the longest is three times it.
	remotePosterWait = 10 * time.Second
	// remotePosterPrefix starts the private blob keys of the made posters.
	remotePosterPrefix = "posters/"
)

// errPosterProcessing reports that a processor, usually a plugin, failed for now.
var errPosterProcessing = errors.New("content: the poster was not made")

// errPosterNotNeeded rolls back the record of a poster whose video is gone or has one.
var errPosterNotNeeded = errors.New("content: the remote video is gone or has a poster")

type makeRemotePosterPayload struct {
	MediaID string `json:"media_id"`
}

// makeRemotePosterJob returns the JobMakeRemotePoster of a remote media file; one waits per file.
func makeRemotePosterJob(mediaID string) queue.NewJob {
	payload, _ := json.Marshal(makeRemotePosterPayload{MediaID: mediaID})
	key := JobMakeRemotePoster + ":" + mediaID
	return queue.NewJob{Type: JobMakeRemotePoster, Payload: payload, IdempotencyKey: key, OrderingKey: key}
}

// needsPoster reports whether m is an attachment video without a poster, declared or made.
func needsPoster(m content.RemoteMedia) bool {
	video := m.DeclaredMediaType == content.MediaTypeVideo || m.DeclaredMediaType == content.MediaTypeGIFV
	return video && m.Purpose == content.PurposeAttachment && m.PosterMediaID == "" && m.PosterBlobKey == ""
}

// makesPosters reports whether the service can enqueue and run JobMakeRemotePoster.
func (s *MediaService) makesPosters() bool {
	return s.d.Frames != nil && s.d.Blobs != nil && s.readsRemoteImages()
}

// makesPosterOf reports whether m gets a JobMakeRemotePoster.
func (s *MediaService) makesPosterOf(m content.RemoteMedia) bool {
	return s.makesPosters() && needsPoster(m)
}

// handleMakeRemotePoster runs a JobMakeRemotePoster.
func (s *MediaService) handleMakeRemotePoster(ctx context.Context, j queue.Job) queue.Result {
	var p makeRemotePosterPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.MediaID == "" {
		return queue.Fail(fmt.Errorf("make remote poster payload: %q", j.Payload))
	}
	select {
	case s.posters <- struct{}{}:
		defer func() { <-s.posters }()
	default:
		return queue.Postpone(remotePosterWait + mathrand.N(2*remotePosterWait)) //nolint:gosec // spreading jobs needs no cryptographic randomness
	}
	err := s.MakeRemotePoster(ctx, p.MediaID)
	upstream := errors.Is(err, ErrProxyUpstream)
	switch {
	case err == nil:
		return queue.Done()
	// A run that the server's stop cut short proves nothing; one that used up its time counts.
	case !errors.Is(ctx.Err(), context.Canceled) && (errors.Is(err, errRemoteMediaGivenUp) ||
		j.Attempt >= RemotePosterAttempts && (upstream || errors.Is(err, errPosterProcessing))):
		s.d.Logger.InfoContext(ctx, "remote poster not made", slog.String("media_id", p.MediaID), slog.Int("attempts", j.Attempt), slog.Any("error", err))
		return queue.Done()
	case upstream:
		return queue.RetryRemote(0, err)
	}
	return queue.Retry(0, err)
}

// MakeRemotePoster makes the poster of a remote attachment video that has none: it fetches the
// file through the media proxy, under its rules (the domain restrictions, the federation mode, the
// format and size limits), takes a frame of it with MediaDeps.Frames, and stores the small still of
// the frame, whatever remote_media_policy says, with the video's blurhash, width, and height
// when undeclared. The video itself is not kept. A file that is gone, has a poster, or is not a
// video, or that the proxy refuses or a processor rejects, is left as it is with a nil error; so is
// every file while no plugin makes frames, without fetching it. It fails with an error wrapping
// ErrProxyUpstream when the remote server cannot be reached or answers with a 5xx status, and with
// another when a processor or a store fails.
func (s *MediaService) MakeRemotePoster(ctx context.Context, mediaID string) error {
	if !s.makesPosters() {
		return nil
	}
	m, err := s.d.Repository.FindRemoteMedia(ctx, mediaID)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil
	case err != nil:
		return err
	case !needsPoster(m):
		return nil
	}
	switch ok, err := s.d.Frames.MakesFrames(ctx); {
	case err != nil:
		return fmt.Errorf("%w: %w", errPosterProcessing, err)
	case !ok:
		return nil
	}
	skip := func(why string, err error) error {
		s.d.Logger.DebugContext(ctx, "remote poster not made", slog.String("media_id", mediaID), slog.String("why", why), slog.Any("error", err))
		return nil
	}
	poster, small, err := s.posterOf(ctx, m)
	switch {
	case errors.Is(err, ErrNotFound):
		return skip("refused", err)
	case media.Rejected(err):
		return skip("rejected", err)
	case errors.Is(err, media.ErrNoFrames):
		return skip("no frames", err)
	case err != nil:
		return fmt.Errorf("content: poster of %s: %w", mediaID, err)
	}
	return s.keepPoster(ctx, poster, small)
}

// posterOf fetches the video m and returns the poster of one of its frames, without a blob key, and
// its small still.
func (s *MediaService) posterOf(ctx context.Context, m content.RemoteMedia) (content.RemoteMediaPoster, media.Variant, error) {
	frame, err := s.frameOf(ctx, m)
	if err != nil {
		return content.RemoteMediaPoster{}, media.Variant{}, err
	}
	p, req := s.d.Proxy, media.Request{Purpose: media.PurposeAttachment}
	small, err := p.preview(ctx, frame.Data, req)
	if err != nil {
		return content.RemoteMediaPoster{}, media.Variant{}, processing(err)
	}
	out := content.RemoteMediaPoster{MediaID: m.MediaID, Width: frame.Width, Height: frame.Height}
	if m.Blurhash == "" {
		ph, err := p.d.Processor.Placeholder(ctx, frame.Data, media.Limits{}, p.d.Sizes, req)
		if err != nil {
			return content.RemoteMediaPoster{}, media.Variant{}, processing(err)
		}
		out.Blurhash = ph.Blurhash
	}
	return out, small, nil
}

// frameOf fetches the video m into a temporary file, closed when it returns, and takes a frame of it.
func (s *MediaService) frameOf(ctx context.Context, m content.RemoteMedia) (media.Frame, error) {
	p := s.d.Proxy
	pm, err := p.open(ctx, m.MediaID, ProxyFull, fetchMode{keep: keepNothing})
	if err != nil {
		return media.Frame{}, err
	}
	defer func() { _ = pm.Body.Close() }()
	if !strings.HasPrefix(pm.ContentType, "video/") {
		return media.Frame{}, fmt.Errorf("%w: the file is %s", media.ErrUnsupportedFormat, pm.ContentType)
	}
	var data []byte
	if b, ok := pm.Body.(interface{ Bytes() []byte }); ok {
		data = b.Bytes() // spooled already
	} else {
		sp, err := media.WriteSpool(func(w io.Writer) error {
			_, err := io.Copy(w, pm.Body)
			return err
		})
		switch {
		case errors.Is(err, media.ErrSpool):
			return media.Frame{}, err
		case err != nil:
			return media.Frame{}, readError(m, err)
		}
		defer func() { _ = sp.Close() }()
		data = sp.Bytes()
	}
	f, err := s.d.Frames.MakeFrame(ctx, data, media.Limits{}, p.d.Sizes.For(media.PurposeAttachment).Small)
	return f, processing(err)
}

// processing marks the failure of a processor that a later run may overcome.
func processing(err error) error {
	if err == nil || media.Rejected(err) || errors.Is(err, media.ErrNoFrames) {
		return err
	}
	return fmt.Errorf("%w: %w", errPosterProcessing, err)
}

// keepNothing is the copyKeeper of a read that adds no copy to the remote media cache.
func keepNothing(_ context.Context, _, _ string, _ io.Reader, _ string, _ time.Duration, release func()) error {
	release()
	return nil
}

// keepPoster stores small under a new key and records it as poster. When the video is gone or got
// a poster meanwhile, it deletes the blob and returns nil.
func (s *MediaService) keepPoster(ctx context.Context, poster content.RemoteMediaPoster, small media.Variant) error {
	journal := s.journal()
	poster.BlobKey = remotePosterPrefix + poster.MediaID + "-" + strings.ToLower(rand.Text())
	if err := journal.reserve(ctx, poster.BlobKey); err != nil {
		return err
	}
	if _, err := s.d.Blobs.Put(ctx, poster.BlobKey, bytes.NewReader(small.Data), blob.PutOptions{ContentType: small.ContentType}); err != nil {
		journal.discard(ctx, poster.BlobKey)
		return err
	}
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := journal.keep(ctx, tx, poster.BlobKey); err != nil {
			return err
		}
		ok, err := s.d.Repository.SetRemoteMediaPoster(ctx, tx, poster)
		if err == nil && !ok {
			return errPosterNotNeeded
		}
		return err
	})
	if err == nil {
		return nil
	}
	// A commit that failed to answer may have recorded the poster.
	if m, ferr := s.d.Repository.FindRemoteMedia(context.WithoutCancel(ctx), poster.MediaID); ferr == nil && m.PosterBlobKey != poster.BlobKey || errors.Is(ferr, ErrNotFound) {
		journal.discard(ctx, poster.BlobKey)
	}
	if errors.Is(err, errPosterNotNeeded) {
		return nil
	}
	return fmt.Errorf("record the poster: %w", err)
}

// openPoster serves the poster that the server made of the remote video m.
func (p *MediaProxy) openPoster(ctx context.Context, m content.RemoteMedia, maxAge time.Duration) (*ProxiedMedia, error) {
	if p.d.Blobs == nil {
		return nil, fmt.Errorf("proxy media %s: no blob store: %w", m.MediaID, ErrNotFound)
	}
	rc, info, err := p.d.Blobs.Get(ctx, m.PosterBlobKey)
	switch {
	case errors.Is(err, blob.ErrNotFound):
		return nil, fmt.Errorf("proxy media %s: no poster: %w", m.MediaID, ErrNotFound)
	case err != nil:
		return nil, err
	}
	return &ProxiedMedia{ContentType: info.ContentType, Length: info.Size, MaxAge: maxAge, Body: rc}, nil
}
