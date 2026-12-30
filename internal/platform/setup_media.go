// SPDX-License-Identifier: AGPL-3.0-only

package platform

import (
	"context"
	"fmt"

	blobfs "github.com/mycroblog/my/internal/adapter/blob/fs"
	"github.com/mycroblog/my/internal/adapter/media/native"
	"github.com/mycroblog/my/internal/adapter/telemetry/sysmetrics"
	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	mediahttp "github.com/mycroblog/my/internal/interface/media"
	"github.com/mycroblog/my/internal/platform/config"
)

// setUpMedia builds the blob store, the media processor, the media proxy, and the media use
// cases with the custom emoji.
func (a *App) setUpMedia(cfg *config.Config, medias content.MediaRepository, linkCards content.LinkCardMediaReader,
	emojis content.CustomEmojiRepository, statuses content.Repository,
) error {
	if err := a.setBlobs(cfg); err != nil {
		return err
	}
	if err := a.setMediaProcessor(cfg); err != nil {
		return err
	}
	// The media service presents remote files with the proxy's signed URLs, so the proxy comes first.
	var err error
	if a.MediaProxy, err = newMediaProxy(cfg, medias, linkCards, a); err != nil {
		return err
	}
	return a.setMedia(cfg, medias, emojis, statuses)
}

// setUpMediaHTTP registers the HTTP handlers of the media files and the media proxy.
func (a *App) setUpMediaHTTP() {
	mediahttp.New(mediahttp.Options{Blobs: a.Blobs, Problem: a.writeStatusProblem, Logger: a.Logger, Errors: a.ErrorReporter}).Register(surfaceRouter{a, surfaceMedia})
	mediahttp.NewProxy(mediahttp.ProxyOptions{Media: a.MediaProxy, Problem: a.writeStatusProblem, Logger: a.Logger, Errors: a.ErrorReporter}).Register(surfaceRouter{a, surfaceMedia})
}

// setMediaProcessor builds the media processor, which the media proxy and the media use cases
// share. The built-in processor handles every kind of media whose setting is native, and the
// plugins the others.
func (a *App) setMediaProcessor(cfg *config.Config) error {
	builtin := native.New(native.Options{})
	if cfg.MediaImage != "plugin" && cfg.MediaVideo != "plugin" && cfg.MediaAudio != "plugin" {
		a.MediaProcessor = builtin
		return nil
	}
	p, err := newPluginMediaProcessor(cfg, builtin, a.Meter, a.Tracer)
	if err != nil {
		return err
	}
	a.MediaProcessor = p
	return nil
}

// videoFrames returns what makes the posters of videos that come without one: the plugin of videos, or nil without
// one, since the built-in processor decodes no video (ADR-0146 §13).
func videoFrames(cfg *config.Config, p media.Processor) media.FrameMaker {
	if cfg.MediaVideo != "plugin" {
		return nil
	}
	f, _ := p.(media.FrameMaker)
	return f
}

// setMedia builds the media use cases, and registers their jobs, schedules, and projectors.
func (a *App) setMedia(cfg *config.Config, repo content.MediaRepository, emojis content.CustomEmojiRepository, statuses content.Repository) error {
	// The probes of remote images are enqueued in the transactions that record them, as are the
	// uploads' processing jobs.
	outbox := a.Outbox
	if outbox == nil {
		outbox = queue.AfterCommit(a.Projectors, a.Jobs, a.Logger)
	}
	a.Media = content.NewMediaService(content.MediaDeps{
		UnitOfWork: a.UnitOfWork, Repository: repo, Blobs: a.Blobs, Processor: a.MediaProcessor,
		Outbox: outbox, Jobs: a.Jobs, Clock: a.Clock, IDs: a.IDs,
		Limits: media.Limits{
			MaxBytes: cfg.MediaMaxImageBytes, MaxSide: cfg.MediaMaxImageSide, MaxPixels: cfg.MediaMaxImagePixels,
		},
		AVLimits: media.AVLimits{
			MaxBytes: cfg.MediaMaxAVBytes, MaxVideoDuration: cfg.MediaMaxVideoDuration, MaxAudioDuration: cfg.MediaMaxAudioDuration,
		},
		UnattachedTTL:     cfg.MediaUnattachedTTL,
		ReplacedRetention: cfg.MediaReplacedRetention,
		// Avatars and headers refer to media files from the account module, the instance's images
		// from the instance module, and the pending custom emoji requests to their images
		// (ADR-0070 §2).
		Referrers: []content.MediaReferrer{a.Accounts, a.Instance, content.PendingCustomEmojiRequestMedia(emojis)},
		Proxy:     a.MediaProxy,
		Frames:    videoFrames(cfg, a.MediaProcessor),
		Review:    a.mediaReview(),
		Logger:    a.Logger,
	})
	a.Media.RegisterJobs(a.Handlers, a.Scheduler)
	// After the projectors of the timelines and the notifications, which tell what a post reaches.
	a.Media.RegisterRemoteImageProjectors(a.Projectors, content.RemoteImageDeps{
		Statuses: statuses, Homes: a.Timeline, Notifications: a.Notifications, Avatars: a.Accounts,
		Policy: func(ctx context.Context, tx uow.Tx) (content.RemoteMediaPolicy, error) {
			s, err := a.Instance.KeptSettingsTx(ctx, tx)
			return content.RemoteMediaPolicy(s.RemoteMediaPolicy()), err
		},
	})
	a.CustomEmojis = content.NewCustomEmojiService(content.CustomEmojiDeps{
		UnitOfWork: a.UnitOfWork, Repository: emojis, Media: a.Media, Clock: a.Clock, IDs: a.IDs,
		MaxBytes: cfg.CustomEmojiMaxBytes,
		Creators: emojiCreators{a}, Quota: emojiQuota{a}, InstanceAccount: a.emojiImageOwner,
	})
	return nil
}

// setBlobs builds the blob store, which the media proxy's cache and the media use cases share.
func (a *App) setBlobs(cfg *config.Config) error {
	switch cfg.Blob {
	case "fs":
		store, err := blobfs.New(blobfs.Options{Dir: cfg.BlobFSDir, BaseURL: cfg.MediaBaseURL()})
		if err != nil {
			return err
		}
		a.Blobs, a.closeBlobs = sysmetrics.Blobs(store, a.Meter, a.Tracer, "blob."+cfg.Blob), store.Close
	case "s3":
		store, err := newS3Blobs(context.Background(), cfg)
		if err != nil {
			return err
		}
		a.Blobs = sysmetrics.Blobs(store, a.Meter, a.Tracer, "blob."+cfg.Blob)
	case "gcs":
		store, closer, err := newGCSBlobs(context.Background(), cfg)
		if err != nil {
			return err
		}
		a.Blobs, a.closeBlobs = sysmetrics.Blobs(store, a.Meter, a.Tracer, "blob."+cfg.Blob), closer.Close
	default:
		return fmt.Errorf("blob %q is not implemented yet", cfg.Blob)
	}
	return nil
}

// newMediaProxy builds the media proxy. Its HMAC key is a secret of the instance module, which
// generates it once and keeps it sealed in the database, so that it stays the same across
// restarts and rotations of the key-encryption key. The proxy loads it on first use: Serve
// loads it at the start, and a schema applied after the start only delays it.
func newMediaProxy(cfg *config.Config, repo content.MediaRepository, cards content.LinkCardMediaReader, a *App) (*content.MediaProxy, error) {
	p, err := content.NewMediaProxy(content.ProxyDeps{
		Repository: repo, HTTP: a.HTTPClient, Accounts: a.Accounts,
		Policy: a.ModerationPolicy,
		Settings: func(ctx context.Context) (content.ProxySettings, error) {
			s, err := a.Instance.Settings(ctx)
			return content.ProxySettings{
				Policy: content.RemoteMediaPolicy(s.RemoteMediaPolicy()), CacheTTL: s.RemoteMediaCacheTTL(),
				MaxCacheSize: s.RemoteMediaCacheMaxBytes(),
			}, err
		},
		// The account module's avatars and headers are what the avatars policy keeps.
		UnitOfWork: a.UnitOfWork, Blobs: a.Blobs, Clock: a.Clock, KV: a.KV, Outbox: a.Outbox, ProfileImages: a.Accounts,
		EmojiMaxBytes: cfg.RemoteCustomEmojiMaxBytes, Processor: a.MediaProcessor,
		KeySource: a.Instance.MediaProxyKey, BaseURL: cfg.MediaBaseURL(), Logger: a.Logger, Reporter: a.ErrorReporter, Tracer: a.Tracer,
		// The federation mode decides which remote files are fetched (ADR-0006).
		Federation: a.mediaGate(),
		// The images of link cards are remote files without an owner (ADR-0062 §3).
		LinkCardMedia: cards,
		// The rules of the link card crawler stop those images too, and no other remote media.
		LinkCardImages: linkCardDomains{a},
	})
	if err != nil {
		return nil, err
	}
	p.RegisterJobs(a.Handlers, a.Scheduler)
	return p, nil
}
