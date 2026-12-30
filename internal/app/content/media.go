// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"slices"
	"strings"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/blob"
	apphook "github.com/mycroblog/my/internal/app/hook"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// Job types of the media files.
const (
	// JobProcessMedia processes one upload: payload {"media_id": "..."}.
	JobProcessMedia = "media.process"
	// JobCleanupMedia deletes the uploads that nothing attached in time (FR-803); no payload.
	JobCleanupMedia = "media.purge_unattached"
	// JobPurgeReplacedMedia deletes the processing results that newer ones replaced long enough
	// ago, with their blobs; no payload.
	JobPurgeReplacedMedia = "media.purge_replaced"
	// JobReprocessWalk walks the uploads processed before a time and queues a JobReprocess for
	// each, one batch at a time: payload {"before": "...", "after": "..."}.
	JobReprocessWalk = "media.reprocess_walk"
	// JobReprocess processes one upload again with the current settings: payload
	// {"media_id": "...", "before": "..."}.
	JobReprocess = "media.reprocess"
)

// Defaults of MediaDeps.
const (
	// DefaultUnattachedTTL is how long an upload may stay unattached before the cleanup deletes
	// it.
	DefaultUnattachedTTL = 24 * time.Hour
	// DefaultCleanupInterval is the period of the cleanup schedule.
	DefaultCleanupInterval = time.Hour
	// DefaultReplacedRetention is how long a replaced processing result stays after the result
	// that replaced it. Pages that are open, caches, and other servers still hold its URLs.
	DefaultReplacedRetention = 30 * 24 * time.Hour
	// ReprocessBatch is the number of uploads that one JobReprocessWalk queues, and
	// ReprocessBatchInterval the wait before the next one.
	ReprocessBatch         = 100
	ReprocessBatchInterval = time.Minute
	// uploadFrameTimeout is the longest wait for the frame of an uploaded video.
	uploadFrameTimeout = time.Minute
	// cleanupBatch is the number of uploads one cleanup query looks at; cleanupMaxBatches
	// bounds the batches of one run, and the next run continues.
	cleanupBatch      = 100
	cleanupMaxBatches = 10
)

// ErrContentTypeMismatch reports an upload whose declared media type differs from the type of
// its content (ADR-0019 §8).
var ErrContentTypeMismatch = errors.New("content: the declared content type does not match the content")

// MediaReferrer is a module that refers to media files from outside the content module's
// status revisions, such as the account module's avatars and headers. The cleanup keeps every
// file that a referrer reports as referenced.
type MediaReferrer interface {
	IsMediaReferenced(ctx context.Context, mediaID string) (bool, error)
}

// MediaDeps are the ports a MediaService uses.
type MediaDeps struct {
	UnitOfWork uow.UnitOfWork
	Repository MediaRepository
	Blobs      blob.Store
	Processor  media.Processor
	// Outbox enqueues the processing job in the upload's transaction, and the probe of a remote
	// image in the transaction that records it. When it is nil, Jobs enqueues the processing
	// job after the commit, and remote images are not probed.
	Outbox queue.Outbox
	Jobs   queue.JobQueue
	Clock  kernel.Clock
	IDs    kernel.IDGenerator
	// Limits bound uploads; zero fields take media.DefaultLimits.
	Limits media.Limits
	// Sizes bound the variants; zero fields take media.DefaultSizes.
	Sizes media.Sizes
	// AVLimits bound video and audio uploads (ADR-0005 §9); zero fields take
	// media.DefaultAVLimits.
	AVLimits media.AVLimits
	// UnattachedTTL is how long an upload may stay unattached; zero means DefaultUnattachedTTL.
	UnattachedTTL time.Duration
	// ReplacedRetention is how long a replaced processing result stays; zero means
	// DefaultReplacedRetention.
	ReplacedRetention time.Duration
	Referrers         []MediaReferrer
	// Proxy signs the media proxy URLs that present remote media files (ADR-0005 §10);
	// nil presents no remote file.
	Proxy *MediaProxy
	// Frames makes the posters of the uploaded videos that come without one, and of the remote videos
	// that declare none (JobMakeRemotePoster); nil makes none.
	Frames media.FrameMaker
	// Review asks the hook media.check about each upload before its result is ready; nil asks
	// nothing.
	Review *MediaReview
	// Logger logs what jobs survive; nil means slog.Default().
	Logger *slog.Logger
}

// MediaService runs the use cases of media files: uploads, their processing, focal points,
// and the cleanup of unattached uploads (FR-105, FR-803, ADR-0005, ADR-0019 §8).
//
// An upload is checked and stored synchronously: the content must be an accepted format
// detected from its bytes, within the size and dimension limits. The file as received stays in
// blob storage under a private key (uploads/<id>) until the media.process job has re-encoded
// it without metadata into public variants for its purpose (ADR-0005): small, medium, and
// large still ones, and for an animation also moving ones, under keys that name the
// processing result (media/<id>/<result>/<size>.<ext> and
// media/<id>/<result>/<size>-animated.<ext>), so that they never change and can be cached for
// good. Then the job deletes the file as received, so that no location data is kept. Using a
// file for another purpose processes its large variant again for that purpose.
//
// A video or audio file is never transcoded (ADR-0005 §9): the job remuxes it without metadata
// into one large animated variant (media/<id>/<result>/large-animated.<ext>), and processes the
// poster that the client sent with it, or else the cover embedded in the file, or else a frame of
// the video (MediaDeps.Frames), into the still variants and the blurhash of an attachment.
type MediaService struct {
	d MediaDeps
	// prefetches holds the runs of JobPrefetchRemoteImage in progress.
	prefetches chan struct{}
	// posters holds the runs of JobMakeRemotePoster in progress.
	posters chan struct{}
}

// NewMediaService returns a MediaService on d.
func NewMediaService(d MediaDeps) *MediaService {
	d.Limits = d.Limits.WithDefaults()
	d.Sizes = d.Sizes.WithDefaults()
	d.AVLimits = d.AVLimits.WithDefaults()
	if d.UnattachedTTL <= 0 {
		d.UnattachedTTL = DefaultUnattachedTTL
	}
	if d.ReplacedRetention <= 0 {
		d.ReplacedRetention = DefaultReplacedRetention
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &MediaService{
		d: d, prefetches: make(chan struct{}, RemoteImagePrefetchConcurrency), posters: make(chan struct{}, RemotePosterConcurrency),
	}
}

// Limits returns the upload limits of images in effect.
func (s *MediaService) Limits() media.Limits { return s.d.Limits }

// MaxUploadBytes returns the size limit of an uploaded file, an image or a video or audio file.
func (s *MediaService) MaxUploadBytes() int64 { return max(s.d.Limits.MaxBytes, s.d.AVLimits.MaxBytes) }

// RegisterJobs registers the media job handlers on reg and the cleanup schedule on sched.
func (s *MediaService) RegisterJobs(reg *queue.JobHandlerRegistry, sched *queue.Scheduler) {
	reg.Register(JobProcessMedia, s.handleProcess)
	reg.Register(JobCleanupMedia, s.handleCleanup)
	reg.Register(JobPurgeReplacedMedia, s.handlePurgeReplaced)
	reg.Register(JobReprocessWalk, s.handleReprocessWalk)
	reg.Register(JobReprocess, s.handleReprocess)
	reg.Register(JobProbeRemoteImage, s.handleProbeRemoteImage)
	reg.Register(JobPrefetchRemoteImage, s.handlePrefetchRemoteImage)
	reg.Register(JobMakeRemotePoster, s.handleMakeRemotePoster)
	sched.Add(queue.Schedule{Name: JobCleanupMedia, Every: DefaultCleanupInterval, Job: queue.NewJob{Type: JobCleanupMedia}})
	sched.Add(queue.Schedule{Name: JobPurgeReplacedMedia, Every: DefaultCleanupInterval, Job: queue.NewJob{Type: JobPurgeReplacedMedia}})
}

// UploadInput describes an upload.
type UploadInput struct {
	OwnerAccountID string
	// Content reads the file. The bytes of a reader with a Bytes method (a media.Spool, a
	// *bytes.Buffer) are used where they are, without a copy: a video or audio file is up to
	// AVLimits.MaxBytes, which the caller holds already.
	Content io.Reader
	// DeclaredContentType is the media type the client sent, or "". It is never trusted: an
	// upload whose content is of another type fails with ErrContentTypeMismatch.
	DeclaredContentType string
	// Description is the alternative text, or "" for none.
	Description string
	// Purpose is what the file is for, which picks the sizes of its variants; "" is
	// content.PurposeAttachment.
	Purpose content.MediaPurpose
	// Poster is the image that a video or audio attachment shows before it plays, which the
	// client takes from the file (ADR-0005 §9); nil for none. It is ignored for an image. Its
	// bytes are used as Content's are.
	Poster io.Reader
}

// ErrInvalidPurpose reports an upload for an unknown purpose.
var ErrInvalidPurpose = errors.New("content: unknown media purpose")

// Upload checks and stores an upload and enqueues its processing. An image is checked against
// the image limits; a video or audio file (an attachment only) against the video and audio
// limits, with its container parsed and its codecs checked. It fails with an error wrapping
// media.ErrUnsupportedFormat (media.ErrUnsupportedCodec for a codec such as HEVC),
// media.ErrTooLarge, media.ErrDimensions, media.ErrTooLong, media.ErrCorrupt,
// ErrContentTypeMismatch, or ErrInvalidPoster for content it does not accept, and with
// content.ErrDescriptionTooLong or content.ErrInvalidDescription for a description it does not
// accept.
func (s *MediaService) Upload(ctx context.Context, in UploadInput) (Media, error) {
	if err := content.ValidateMediaDescription(in.Description); err != nil {
		return Media{}, err
	}
	if in.Purpose == "" {
		in.Purpose = content.PurposeAttachment
	}
	if !in.Purpose.Valid() {
		return Media{}, fmt.Errorf("%w: %q", ErrInvalidPurpose, in.Purpose)
	}
	av := s.d.AVLimits
	data, err := readUploadContent(in.Content, s.MaxUploadBytes()+1)
	if err != nil {
		return Media{}, fmt.Errorf("content: read upload: %w", err)
	}
	file := content.MediaFile{ID: s.d.IDs.NewID(), OwnerAccountID: in.OwnerAccountID, Origin: content.MediaOriginUpload, CreatedAt: s.d.Clock.Now()}
	up := content.UploadedMedia{MediaID: file.ID, BlobKey: uploadKey(file.ID), FileSize: int64(len(data))}
	var poster []byte
	if format := media.SniffAV(data); format != "" {
		if up.ContentType, poster, err = s.checkAV(ctx, in, data, format, av); err != nil {
			return Media{}, err
		}
	} else {
		probe, err := s.d.Processor.Inspect(ctx, data, s.d.Limits)
		if err != nil {
			return Media{}, err
		}
		if err := checkDeclaredType(in.DeclaredContentType, probe.Format); err != nil {
			return Media{}, err
		}
		up.ContentType = probe.Format.ContentType()
	}
	// The keys are reserved before the blobs are written, so that a blob whose write fails
	// after it was stored, or whose upload is never recorded, is still found and deleted.
	journal := s.journal()
	keys := []string{up.BlobKey}
	if poster != nil {
		keys = append(keys, posterKey(file.ID))
	}
	if err := journal.reserve(ctx, keys...); err != nil {
		return Media{}, err
	}
	if _, err := s.d.Blobs.Put(ctx, up.BlobKey, storedBody(in.Content, data), blob.PutOptions{ContentType: up.ContentType}); err != nil {
		journal.discard(ctx, keys...)
		return Media{}, err
	}
	if poster != nil {
		if _, err := s.d.Blobs.Put(ctx, posterKey(file.ID), storedBody(in.Poster, poster), blob.PutOptions{}); err != nil {
			journal.discard(ctx, keys...)
			return Media{}, err
		}
	}
	job := processJob(file.ID, in.Purpose, "")
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := journal.keep(ctx, tx, keys...); err != nil {
			return err
		}
		if err := s.d.Repository.InsertMediaFile(ctx, tx, file); err != nil {
			return err
		}
		if err := s.d.Repository.InsertUploadedMedia(ctx, tx, up); err != nil {
			return err
		}
		if in.Description != "" {
			if err := s.d.Repository.UpsertDescription(ctx, tx, content.MediaDescription{MediaID: file.ID, Text: in.Description}); err != nil {
				return err
			}
		}
		if s.d.Outbox != nil {
			return s.d.Outbox.EnqueueTx(ctx, tx, job)
		}
		return nil
	})
	if err != nil {
		// A commit that failed to answer may have recorded the upload.
		if _, ferr := s.d.Repository.FindUploadedMedia(context.WithoutCancel(ctx), file.ID); !errors.Is(ferr, ErrNotFound) {
			return Media{}, err
		}
		journal.discard(ctx, keys...)
		return Media{}, err
	}
	if s.d.Outbox == nil {
		if err := s.d.Jobs.Enqueue(ctx, job); err != nil {
			s.d.Logger.ErrorContext(ctx, "media processing not enqueued", slog.String("media_id", file.ID), slog.Any("error", err))
		}
	}
	return s.Media(ctx, file.ID)
}

// storedBody returns the reader that stores data, read from r by readUploadContent. A
// media.Spool's bytes are a mapping that its Close releases, after which a read of them stops the
// process, and a blob store may read its body after Put returns (an HTTP transport does), so a
// spool is stored through its own reader, which reads the file and only fails once closed.
func storedBody(r io.Reader, data []byte) io.Reader {
	if sp, ok := r.(*media.Spool); ok {
		return io.NewSectionReader(sp, 0, int64(len(data)))
	}
	return bytes.NewReader(data)
}

// readUploadContent reads at most n bytes of r, taking those of a reader with a Bytes method (a
// media.Spool, a *bytes.Buffer) without a copy.
func readUploadContent(r io.Reader, n int64) ([]byte, error) {
	if b, ok := r.(interface{ Bytes() []byte }); ok {
		data := b.Bytes()
		return data[:min(int64(len(data)), n)], nil
	}
	return io.ReadAll(io.LimitReader(r, n))
}

// checkAV checks a video or audio upload of the container format against av (ADR-0005 §9): it
// must be an attachment whose declared type, if any, is one of the container's, and its poster,
// if any, an image within the image limits. It returns the media type of the file as served and
// the poster.
func (s *MediaService) checkAV(ctx context.Context, in UploadInput, data []byte, format media.Format, av media.AVLimits) (string, []byte, error) {
	if in.Purpose != content.PurposeAttachment {
		return "", nil, fmt.Errorf("%w: a %s file as %s", media.ErrUnsupportedFormat, format, in.Purpose)
	}
	if mt, _, _ := mime.ParseMediaType(in.DeclaredContentType); in.DeclaredContentType != "" && mt != "application/octet-stream" && !format.Declares(in.DeclaredContentType) {
		return "", nil, fmt.Errorf("%w: declared %s, content is %s", ErrContentTypeMismatch, in.DeclaredContentType, format)
	}
	probe, err := s.d.Processor.InspectAV(ctx, data, av)
	if err != nil {
		return "", nil, err
	}
	if in.Poster == nil {
		return probe.ContentType, nil, nil
	}
	poster, err := readUploadContent(in.Poster, s.d.Limits.MaxBytes+1)
	if err != nil {
		return "", nil, fmt.Errorf("content: read poster: %w", err)
	}
	if _, err := s.d.Processor.Inspect(ctx, poster, s.d.Limits); err != nil {
		return "", nil, fmt.Errorf("%w: the poster: %w", ErrInvalidPoster, err)
	}
	return probe.ContentType, poster, nil
}

// ErrInvalidPoster reports a poster of a video or audio upload that is not an accepted image; it
// wraps the error of the image.
var ErrInvalidPoster = errors.New("content: invalid poster")

func checkDeclaredType(declared string, detected media.Format) error {
	if declared == "" {
		return nil
	}
	mt, _, err := mime.ParseMediaType(declared)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrContentTypeMismatch, declared)
	}
	switch mt {
	case "application/octet-stream":
		return nil
	case "image/jpg", "image/pjpeg":
		mt = "image/jpeg"
	case "image/png":
		// An APNG keeps the extension and often the type of a PNG.
		if detected == media.FormatAPNG {
			mt = detected.ContentType()
		}
	case "image/heif":
		if detected == media.FormatHEIC {
			mt = detected.ContentType()
		}
	}
	if mt != detected.ContentType() {
		return fmt.Errorf("%w: declared %s, content is %s", ErrContentTypeMismatch, mt, detected.ContentType())
	}
	return nil
}

func uploadKey(mediaID string) string { return "uploads/" + mediaID }

// posterKey returns the private key of the poster of a video or audio upload, which stays there
// until processing ends like the file as received.
func posterKey(mediaID string) string { return "uploads/" + mediaID + ".poster" }

// playable reports whether contentType is a video or audio type.
func playable(contentType string) bool {
	return strings.HasPrefix(contentType, "video/") || strings.HasPrefix(contentType, "audio/")
}

// variantKey returns the blob key of a variant of a processing result. The result is part of
// the key, so that a key never names other content.
func variantKey(mediaID, resultID string, size content.MediaSize, motion content.MediaMotion, ext string) string {
	name := string(size)
	if motion == content.MotionAnimated {
		name += "-animated"
	}
	return blob.PublicPrefix + mediaID + "/" + resultID + "/" + name + "." + ext
}

type processPayload struct {
	MediaID string               `json:"media_id"`
	Purpose content.MediaPurpose `json:"purpose,omitempty"`
}

// processJob returns the job that processes a media file for a purpose. after is the current
// processing result that the job replaces, "" for the first processing, so that each change of
// purpose is a job of its own.
func processJob(mediaID string, purpose content.MediaPurpose, after string) queue.NewJob {
	payload, _ := json.Marshal(processPayload{MediaID: mediaID, Purpose: purpose})
	key := JobProcessMedia + ":" + mediaID
	if after != "" {
		key += ":" + after + ":" + string(purpose)
	}
	return queue.NewJob{Type: JobProcessMedia, Payload: payload, IdempotencyKey: key}
}

// Media is a media file with its current state.
type Media struct {
	File content.MediaFile
	// Upload is the upload subtype, nil for a remote file.
	Upload *content.UploadedMedia
	// Remote is the remote subtype with the declared values, nil for an upload.
	Remote *content.RemoteMedia
	// Result is the newest processing result, nil while the file is being processed.
	Result *content.MediaProcessingResult
	// Focus is the focal point, nil when none is set (the center).
	Focus *content.MediaFocus
	// Description is the alternative text that the uploader set, or "". An attachment of a
	// status revision has its own copy.
	Description string
}

// Ready reports whether the file was processed successfully and can be shown.
func (m Media) Ready() bool { return m.Result != nil && m.Result.Outcome == content.MediaReady }

// Media returns a media file with its current state.
func (s *MediaService) Media(ctx context.Context, id string) (Media, error) {
	file, err := s.d.Repository.FindMediaFile(ctx, id)
	if err != nil {
		return Media{}, err
	}
	m := Media{File: file}
	if up, err := s.d.Repository.FindUploadedMedia(ctx, id); err == nil {
		m.Upload = &up
	} else if !errors.Is(err, ErrNotFound) {
		return Media{}, err
	}
	if file.Origin == content.MediaOriginRemote {
		rm, err := s.d.Repository.FindRemoteMedia(ctx, id)
		if err != nil {
			return Media{}, err
		}
		m.Remote = &rm
		return m, nil
	}
	if r, err := s.d.Repository.FindLatestProcessingResult(ctx, id); err == nil {
		m.Result = &r
	} else if !errors.Is(err, ErrNotFound) {
		return Media{}, err
	}
	if f, err := s.d.Repository.FindFocus(ctx, id); err == nil {
		m.Focus = &f
	} else if !errors.Is(err, ErrNotFound) {
		return Media{}, err
	}
	if d, err := s.d.Repository.FindDescription(ctx, id); err == nil {
		m.Description = d.Text
	} else if !errors.Is(err, ErrNotFound) {
		return Media{}, err
	}
	return m, nil
}

// OwnMedia returns a media file of accountID with its current state. A file of another
// account fails with ErrNotFound like an unknown one, so that nobody learns of the uploads of
// others: other accounts see a file only as an attachment of a status they may see.
func (s *MediaService) OwnMedia(ctx context.Context, accountID, id string) (Media, error) {
	m, err := s.Media(ctx, id)
	if err != nil {
		return Media{}, err
	}
	if m.File.OwnerAccountID != accountID {
		return Media{}, fmt.Errorf("%w: media file %s of another account", ErrNotFound, id)
	}
	return m, nil
}

// ArticleImage returns the image that the body of an article of accountID shows for the media
// file id (ADR-0160 §4): the large still variant of an upload of accountID that finished
// processing as an image. Any other file, an unknown one included, reports false.
func (s *MediaService) ArticleImage(ctx context.Context, accountID, id string) (ArticleImageSource, bool, error) {
	m, err := s.OwnMedia(ctx, accountID, id)
	if errors.Is(err, ErrNotFound) {
		return ArticleImageSource{}, false, nil
	}
	if err != nil {
		return ArticleImageSource{}, false, err
	}
	if m.File.Origin != content.MediaOriginUpload {
		return ArticleImageSource{}, false, nil
	}
	img, ok := s.Image(m)
	if !ok || img.Media != nil || !img.HasStill() {
		return ArticleImageSource{}, false, nil
	}
	large := img.Still.Large
	return ArticleImageSource{MediaID: id, URL: large.URL, Width: large.Width, Height: large.Height}, true, nil
}

// ErrMediaAttached reports a change to a media file that a status revision attaches: the
// revision has its own copy of the description, so the file can no longer change on its own.
var ErrMediaAttached = errors.New("content: the media file is attached to a status")

// MediaUpdate changes a media file; nil fields keep their value.
type MediaUpdate struct {
	MediaID string
	// Description is the new alternative text; "" removes it.
	Description *string
	// Focus is the new focal point; its MediaID is ignored.
	Focus *content.MediaFocus
}

// Update changes the description or focal point of an unattached media file of accountID and
// returns the file. It fails with content.ErrDescriptionTooLong, content.ErrInvalidDescription,
// or content.ErrInvalidFocus for invalid values, ErrNotFound for an unknown file or one of
// another account, and ErrMediaAttached for a file that a status revision attaches.
func (s *MediaService) Update(ctx context.Context, accountID string, u MediaUpdate) (Media, error) {
	if u.Description != nil {
		if err := content.ValidateMediaDescription(*u.Description); err != nil {
			return Media{}, err
		}
	}
	var focus content.MediaFocus
	if u.Focus != nil {
		focus = content.MediaFocus{MediaID: u.MediaID, X: u.Focus.X, Y: u.Focus.Y}
		if err := focus.Validate(); err != nil {
			return Media{}, err
		}
	}
	if _, err := s.OwnMedia(ctx, accountID, u.MediaID); err != nil {
		return Media{}, err
	}
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if attached, err := s.d.Repository.IsAttached(ctx, tx, u.MediaID); err != nil || attached {
			if err == nil {
				err = ErrMediaAttached
			}
			return err
		}
		switch {
		case u.Description == nil:
		case *u.Description == "":
			if err := s.d.Repository.DeleteDescription(ctx, tx, u.MediaID); err != nil {
				return err
			}
		default:
			if err := s.d.Repository.UpsertDescription(ctx, tx, content.MediaDescription{MediaID: u.MediaID, Text: *u.Description}); err != nil {
				return err
			}
		}
		if u.Focus != nil {
			return s.d.Repository.UpsertFocus(ctx, tx, focus)
		}
		return nil
	})
	if err != nil {
		return Media{}, err
	}
	return s.Media(ctx, u.MediaID)
}

// ErrNotAnImage reports a media file that is not a still image, or whose processing failed.
var ErrNotAnImage = errors.New("content: the media file is not a still image")

// CheckImage fails with ErrNotFound for an unknown media file, and with ErrNotAnImage for a
// file that is not a still image: a processed file of another media type, a file whose
// processing failed, or an upload being processed whose format is not an image. It implements
// instance.MediaFiles for the instance's preview image.
func (s *MediaService) CheckImage(ctx context.Context, id string) error {
	m, err := s.Media(ctx, id)
	if err != nil {
		return err
	}
	switch {
	case m.Result != nil && (!m.Ready() || m.Result.MediaType != content.MediaTypeImage):
		return fmt.Errorf("media %s: %w", id, ErrNotAnImage)
	case m.Result == nil && (m.Upload == nil || !strings.HasPrefix(m.Upload.ContentType, "image/")):
		return fmt.Errorf("media %s: %w", id, ErrNotAnImage)
	}
	return nil
}

// URL returns the public URL of a variant.
func (s *MediaService) URL(v content.MediaVariant) string { return s.d.Blobs.PublicURL(v.BlobKey) }

// ImageRef names a media file that an account shows as an image of its own, such as the
// avatar or header of its profile.
type ImageRef struct {
	AccountID string
	MediaID   string
}

// Images returns the image of each ref's media file, keyed by ref, for the files that the ref's
// account owns: the variants of an upload whose processing succeeded, or the media proxy URLs
// of a remote file (RemoteImage); the other refs are absent. It reads the uploads in one
// repository call and the remote files in another, so that presenting a page of accounts reads
// their images together instead of one by one.
func (s *MediaService) Images(ctx context.Context, refs []ImageRef) (map[ImageRef]Image, error) {
	return s.images(ctx, s.reads(), refs)
}

// ImagesTx returns the images of refs as Images does, read in tx with what tx has written (the
// data of the webhook messages, ADR-0060).
func (s *MediaService) ImagesTx(ctx context.Context, tx uow.Tx, refs []ImageRef) (map[ImageRef]Image, error) {
	return s.images(ctx, s.readsIn(tx), refs)
}

// mediaReads are the reads that presenting images and custom emoji needs: those of the
// repository and the media policy outside transactions (MediaService.reads), or in one
// (MediaService.readsIn).
type mediaReads interface {
	ListReadyVariants(ctx context.Context, ids []string) ([]FileVariant, error)
	ListRemoteMedia(ctx context.Context, ids []string) ([]content.RemoteMedia, error)
	ListCurrentCustomEmojis(ctx context.Context, ids []string) ([]content.CurrentCustomEmoji, error)
	RejectsMedia(ctx context.Context, domain string) (bool, error)
}

type repositoryReads struct{ s *MediaService }

func (r repositoryReads) ListReadyVariants(ctx context.Context, ids []string) ([]FileVariant, error) {
	return r.s.d.Repository.ListReadyVariants(ctx, ids)
}

func (r repositoryReads) ListRemoteMedia(ctx context.Context, ids []string) ([]content.RemoteMedia, error) {
	return r.s.d.Repository.ListRemoteMedia(ctx, ids)
}

func (r repositoryReads) ListCurrentCustomEmojis(ctx context.Context, ids []string) ([]content.CurrentCustomEmoji, error) {
	return r.s.d.Repository.ListCurrentCustomEmojis(ctx, ids)
}

func (r repositoryReads) RejectsMedia(ctx context.Context, domain string) (bool, error) {
	return r.s.d.Proxy.d.Policy.RejectsMedia(ctx, domain)
}

type txMediaReads struct {
	s  *MediaService
	tx uow.Tx
}

func (r txMediaReads) ListReadyVariants(ctx context.Context, ids []string) ([]FileVariant, error) {
	return r.s.d.Repository.ListReadyVariantsTx(ctx, r.tx, ids)
}

func (r txMediaReads) ListRemoteMedia(ctx context.Context, ids []string) ([]content.RemoteMedia, error) {
	return r.s.d.Repository.ListRemoteMediaTx(ctx, r.tx, ids)
}

func (r txMediaReads) ListCurrentCustomEmojis(ctx context.Context, ids []string) ([]content.CurrentCustomEmoji, error) {
	return r.s.d.Repository.ListCurrentCustomEmojisTx(ctx, r.tx, ids)
}

func (r txMediaReads) RejectsMedia(ctx context.Context, domain string) (bool, error) {
	return r.s.d.Proxy.d.Policy.RejectsMediaTx(ctx, r.tx, domain)
}

func (s *MediaService) reads() mediaReads { return repositoryReads{s} }

func (s *MediaService) readsIn(tx uow.Tx) mediaReads { return txMediaReads{s: s, tx: tx} }

func (s *MediaService) images(ctx context.Context, reads mediaReads, refs []ImageRef) (map[ImageRef]Image, error) {
	out := map[ImageRef]Image{}
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		if ref.MediaID != "" && !slices.Contains(ids, ref.MediaID) {
			ids = append(ids, ref.MediaID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	variants, err := reads.ListReadyVariants(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("content: the images %v: %w", ids, err)
	}
	files := map[string]content.MediaFile{}
	byID := map[string][]content.MediaVariant{}
	for _, v := range variants {
		files[v.File.ID] = v.File
		byID[v.File.ID] = append(byID[v.File.ID], v.Variant)
	}
	var rest []string
	for _, ref := range refs {
		if f, ok := files[ref.MediaID]; ok {
			if img, ok := s.image(byID[ref.MediaID]); ok && f.OwnerAccountID == ref.AccountID {
				out[ref] = img
			}
		} else if ref.MediaID != "" && !slices.Contains(rest, ref.MediaID) {
			rest = append(rest, ref.MediaID)
		}
	}
	if len(rest) == 0 || s.d.Proxy == nil {
		return out, nil
	}
	remote, err := reads.ListRemoteMedia(ctx, rest)
	if err != nil {
		return nil, fmt.Errorf("content: the remote images %v: %w", rest, err)
	}
	byRemote := make(map[string]content.RemoteMedia, len(remote))
	for _, m := range remote {
		byRemote[m.MediaID] = m
	}
	for _, ref := range refs {
		if m, ok := byRemote[ref.MediaID]; ok && m.OwnerAccountID == ref.AccountID {
			out[ref], _ = s.RemoteImage(m)
		}
	}
	return out, nil
}

// Image returns the image of a media file as clients load it: the variants of an upload whose
// processing succeeded, or the media proxy URLs of a remote file; false for a file that has
// neither.
func (s *MediaService) Image(m Media) (Image, bool) {
	if m.Remote != nil {
		return s.RemoteImage(*m.Remote)
	}
	if !m.Ready() {
		return Image{}, false
	}
	return s.image(m.Result.Variants)
}

// image presents the variants of a processing result; false without the still ones, unless it
// is a video or audio file, whose poster is optional.
func (s *MediaService) image(variants []content.MediaVariant) (Image, bool) {
	var (
		img             Image
		still, animated int
		moving          ImageVariants
	)
	for _, v := range variants {
		iv := ImageVariant{URL: s.URL(v), ContentType: v.ContentType, Width: v.Width, Height: v.Height, Size: v.FileSize}
		if playable(v.ContentType) {
			img.Media = &iv
			continue
		}
		set := &img.Still
		if v.Motion == content.MotionAnimated {
			set, animated = &moving, animated+1
		} else {
			still++
		}
		switch v.Size {
		case content.SizeSmall:
			set.Small = iv
		case content.SizeMedium:
			set.Medium = iv
		case content.SizeLarge:
			set.Large = iv
		}
	}
	if still != len(content.MediaSizes) {
		if img.Media != nil {
			return Image{Media: img.Media}, true
		}
		return Image{}, false
	}
	if animated == len(content.MediaSizes) {
		img.Animated = &moving
	}
	return img, true
}

// RemoteImage returns the image of a remote media file through the media proxy:
// the file itself as the medium and large variants, with the declared dimensions, and, for
// a file that may be an image, the proxy's small still variant as the small one (ADR-0005 §10);
// a video or audio file (gifv included) is its Media, with the still variants of its declared
// poster (RemoteMedia.PosterMediaID) when it has one, or the small still that the server made of it
// (RemoteMedia.PosterBlobKey), the only one, for each size. It returns false when no proxy is
// configured.
func (s *MediaService) RemoteImage(m content.RemoteMedia) (Image, bool) {
	if s.d.Proxy == nil {
		return Image{}, false
	}
	switch m.DeclaredMediaType {
	case content.MediaTypeVideo, content.MediaTypeGIFV, content.MediaTypeAudio:
		file := ImageVariant{
			URL: s.d.Proxy.URL(m.MediaID, ProxyFull), ContentType: m.DeclaredContentType, Width: m.Width, Height: m.Height,
		}
		img := Image{Media: &file}
		switch {
		case m.PosterMediaID != "":
			img.Still = s.remoteStill(content.RemoteMedia{MediaID: m.PosterMediaID})
		case m.PosterBlobKey != "":
			small := ImageVariant{URL: s.d.Proxy.URL(m.MediaID, ProxySmall)}
			img.Still = ImageVariants{Small: small, Medium: small, Large: small}
		}
		return img, true
	}
	return Image{Still: s.remoteStill(m)}, true
}

// remoteStill returns the still variants of a remote image through the media proxy.
func (s *MediaService) remoteStill(m content.RemoteMedia) ImageVariants {
	full := ImageVariant{URL: s.d.Proxy.URL(m.MediaID, ProxyFull), Width: m.Width, Height: m.Height}
	small := full
	if s.d.Proxy.d.Processor != nil {
		small = ImageVariant{URL: s.d.Proxy.URL(m.MediaID, ProxySmall)}
	}
	return ImageVariants{Small: small, Medium: full, Large: full}
}

// ErrNotOwner reports a change to a media file of another account.
var ErrNotOwner = errors.New("content: the media file belongs to another account")

// CheckProfileImage reports whether accountID may use a media file as its avatar or header
// (purpose): the account uploaded it and its processing succeeded. A file processed for
// another purpose is processed again for this one in the background, and shows its current
// variants until then. It implements the account module's CheckProfileImage and fails with an
// error wrapping appaccount.ErrUnusableImage otherwise.
func (s *MediaService) CheckProfileImage(ctx context.Context, accountID, mediaID string, purpose content.MediaPurpose) error {
	m, err := s.Media(ctx, mediaID)
	if errors.Is(err, ErrNotFound) {
		return fmt.Errorf("media %s: %w", mediaID, appaccount.ErrUnusableImage)
	}
	if err != nil {
		return err
	}
	if m.Upload == nil || m.File.OwnerAccountID != accountID || !m.Ready() || m.Result.MediaType != content.MediaTypeImage {
		return fmt.Errorf("media %s: %w", mediaID, appaccount.ErrUnusableImage)
	}
	return s.RequirePurpose(ctx, m, purpose)
}

// RequirePurpose enqueues the processing of a ready media file for purpose unless its current
// result is for that purpose already.
func (s *MediaService) RequirePurpose(ctx context.Context, m Media, purpose content.MediaPurpose) error {
	if !m.Ready() || m.Result.Purpose == purpose {
		return nil
	}
	if err := s.d.Jobs.Enqueue(ctx, processJob(m.File.ID, purpose, m.Result.ID)); err != nil {
		return fmt.Errorf("content: process media %s for %s: %w", m.File.ID, purpose, err)
	}
	return nil
}

// SetFocus sets the focal point of a media file that accountID owns. It fails with
// content.ErrInvalidFocus for a point outside the image, ErrNotFound for an unknown file, and
// ErrNotOwner for a file of another account.
func (s *MediaService) SetFocus(ctx context.Context, accountID string, f content.MediaFocus) error {
	if err := f.Validate(); err != nil {
		return err
	}
	file, err := s.d.Repository.FindMediaFile(ctx, f.MediaID)
	if err != nil {
		return err
	}
	if file.OwnerAccountID != accountID {
		return ErrNotOwner
	}
	return s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return s.d.Repository.UpsertFocus(ctx, tx, f) })
}

func (s *MediaService) handleProcess(ctx context.Context, j queue.Job) queue.Result {
	var p processPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.MediaID == "" {
		return queue.Fail(fmt.Errorf("media.process: bad payload %s", j.Payload))
	}
	return s.Process(ctx, p.MediaID, p.Purpose)
}

// Process processes a media file for purpose ("" is content.PurposeAttachment). An upload is
// re-encoded from the file as received into its variants, the result is recorded, and the file
// as received is deleted. A file whose current result is for another purpose is processed
// again from its large variant. It is idempotent: a file whose current result is for purpose
// only has its received file deleted again, and a file that is gone (cleaned up) is done.
// Content the processor rejects records a failed result when the file is processed for the
// first time.
func (s *MediaService) Process(ctx context.Context, mediaID string, purpose content.MediaPurpose) queue.Result {
	if purpose == "" {
		purpose = content.PurposeAttachment
	}
	if !purpose.Valid() {
		return queue.Fail(fmt.Errorf("media.process: %w: %q", ErrInvalidPurpose, purpose))
	}
	var up *content.UploadedMedia
	switch u, err := s.d.Repository.FindUploadedMedia(ctx, mediaID); {
	case err == nil:
		up = &u
	case !errors.Is(err, ErrNotFound):
		return queue.Retry(0, err)
	}
	var current *content.MediaProcessingResult
	switch r, err := s.d.Repository.FindLatestProcessingResult(ctx, mediaID); {
	case err == nil:
		current = &r
	case !errors.Is(err, ErrNotFound):
		return queue.Retry(0, err)
	}
	switch {
	case current != nil && current.Purpose == purpose:
		return s.deleteReceived(ctx, up)
	case current == nil && up == nil:
		return queue.Done() // cleaned up
	case current != nil && current.Outcome != content.MediaReady:
		return s.deleteReceived(ctx, up) // a failed file stays failed
	case current != nil && current.MediaType != content.MediaTypeImage:
		s.d.Logger.WarnContext(ctx, "a video or audio file is not processed for another purpose", slog.String("media_id", mediaID), slog.String("purpose", string(purpose)))
		return s.deleteReceived(ctx, up)
	}

	req := media.Request{Purpose: media.Purpose(purpose)}
	switch f, err := s.d.Repository.FindFocus(ctx, mediaID); {
	case err == nil:
		req.FocusX, req.FocusY = f.X, f.Y
	case !errors.Is(err, ErrNotFound):
		return queue.Retry(0, err)
	}
	result := content.MediaProcessingResult{
		ID: s.d.IDs.NewID(), MediaID: mediaID, Purpose: purpose, MediaType: content.MediaTypeImage, ProcessedAt: s.d.Clock.Now(),
	}
	if current == nil && playable(up.ContentType) {
		variants, release, res := s.processAV(ctx, up, &result, req)
		defer release()
		if res != nil {
			return *res
		}
		return s.finish(ctx, up, true, result, variants)
	}
	key := ""
	if current == nil {
		key = up.BlobKey
	} else {
		key = sourceVariant(*current).BlobKey
	}
	out, err := s.processBlob(ctx, key, req)
	var variants []sizedVariant
	switch {
	case err == nil:
		result.Outcome = content.MediaReady
		result.Width, result.Height, result.Blurhash = out.Width, out.Height, out.Blurhash
		if current != nil && current.Width > 0 {
			// The source is a variant: keep the size of the original.
			result.Width, result.Height = current.Width, current.Height
		}
		variants = stillAndAnimated(out)
	case current != nil && (media.Rejected(err) || errors.Is(err, blob.ErrNotFound)):
		s.d.Logger.WarnContext(ctx, "media reprocessing failed", slog.String("media_id", mediaID), slog.String("purpose", string(purpose)), slog.Any("error", err))
		return s.deleteReceived(ctx, up)
	case media.Rejected(err) || errors.Is(err, blob.ErrNotFound):
		s.d.Logger.WarnContext(ctx, "media processing failed", slog.String("media_id", mediaID), slog.Any("error", err))
		result.Outcome, result.MediaType = content.MediaFailed, content.MediaTypeUnknown
	default:
		return queue.Retry(0, err)
	}
	return s.finish(ctx, up, current == nil, result, variants)
}

// finish asks the hook media.check about a result that is ready, before anyone can use the file,
// then stores the variants and records the result. A reject turns the result into a failure with
// no variant; the file as received goes all the same, so nothing of the file is kept. first says
// that the file is processed for the first time, which alone asks the plugin.
func (s *MediaService) finish(ctx context.Context, up *content.UploadedMedia, first bool, result content.MediaProcessingResult, variants []sizedVariant) queue.Result {
	verdict := mediaVerdict{Result: apphook.Result{Effect: apphook.Allow}}
	if result.Outcome == content.MediaReady {
		var err error
		if verdict, err = s.review(ctx, first, result, variants); err != nil {
			return queue.Retry(0, err)
		}
		if verdict.Effect == apphook.Reject {
			result, variants = s.rejectedResult(ctx, result), nil
		}
	}
	if len(variants) > 0 {
		if err := s.storeVariants(ctx, &result, variants); err != nil {
			return queue.Retry(0, err)
		}
	}
	return s.recordResult(ctx, up, result, func(tx uow.Tx) error { return s.applyReview(ctx, tx, verdict, result.Purpose) })
}

// recordResult records a processing result, then deletes the file as received. The variants of
// a result that is not recorded, because the transaction failed or a concurrent run of the same
// job recorded its result first, are deleted. apply, when not nil, runs in the transaction that
// records the result.
func (s *MediaService) recordResult(ctx context.Context, up *content.UploadedMedia, result content.MediaProcessingResult, apply func(uow.Tx) error) queue.Result {
	// A concurrent run of the same job may have recorded its result first.
	return s.record(ctx, up, result, func(tx uow.Tx) (bool, error) {
		return s.d.Repository.HasProcessingResult(ctx, tx, result.MediaID, result.Purpose)
	}, apply)
}

// record records a processing result unless lost reports, in the transaction, that another result
// took its place. apply, when not nil, runs after the result is recorded in the same transaction.
func (s *MediaService) record(ctx context.Context, up *content.UploadedMedia, result content.MediaProcessingResult, isLost func(uow.Tx) (bool, error), apply func(uow.Tx) error) queue.Result {
	journal := s.journal()
	keys := make([]string, 0, len(result.Variants))
	for _, v := range result.Variants {
		keys = append(keys, v.BlobKey)
	}
	lost := false
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		lost = false
		done, err := isLost(tx)
		if err != nil {
			return err
		}
		if done {
			lost = true
			return nil
		}
		if err := journal.keep(ctx, tx, keys...); err != nil {
			return err
		}
		if err := s.d.Repository.InsertProcessingResult(ctx, tx, result); err != nil {
			return err
		}
		if apply != nil {
			return apply(tx)
		}
		return nil
	})
	if err != nil {
		// A commit that failed to answer may have recorded the result.
		if r, ferr := s.d.Repository.FindLatestProcessingResult(context.WithoutCancel(ctx), result.MediaID); ferr == nil && r.ID != result.ID || errors.Is(ferr, ErrNotFound) {
			journal.discard(ctx, keys...)
		}
		return queue.Retry(0, err)
	}
	if lost {
		journal.discard(ctx, keys...)
	}
	return s.deleteReceived(ctx, up)
}

// processAV remuxes a video or audio upload into result (ADR-0005 §9): the file without
// metadata as its large animated variant, and the poster, or else the cover embedded in the
// file, or else a frame of the video, as its still variants and blurhash. A poster that is not an accepted image is left out.
// Content the processor rejects makes result a failure. It returns the variants to store, the
// function that releases them once they are stored, and the job's result when the job must stop
// or be retried, nil when result is to be recorded.
//
// The file and its remuxed copy, each up to AVLimits.MaxBytes, are spooled (media.Spool), not
// held on the heap; the remuxed copy is stored from its spool.
func (s *MediaService) processAV(ctx context.Context, up *content.UploadedMedia, result *content.MediaProcessingResult, req media.Request) ([]sizedVariant, func(), *queue.Result) {
	var spools []*media.Spool
	release := func() {
		for _, sp := range spools {
			_ = sp.Close()
		}
	}
	retry := func(err error) ([]sizedVariant, func(), *queue.Result) {
		r := queue.Retry(0, err)
		return nil, release, &r
	}
	av := s.d.AVLimits
	in, err := s.spoolBlob(ctx, up.BlobKey, av.MaxBytes)
	var out media.AVOutput
	var file *media.Spool
	if err == nil {
		spools = append(spools, in)
		file, err = media.WriteSpool(func(w io.Writer) error {
			var err error
			out, err = media.RemuxTo(ctx, s.d.Processor, in.Bytes(), av, w)
			return err
		})
	}
	if err == nil {
		spools = append(spools, file)
	}
	switch {
	case media.Rejected(err) || errors.Is(err, blob.ErrNotFound):
		s.d.Logger.WarnContext(ctx, "media processing failed", slog.String("media_id", up.MediaID), slog.Any("error", err))
		result.Outcome, result.MediaType = content.MediaFailed, content.MediaTypeUnknown
		return nil, release, nil
	case err != nil:
		return retry(err)
	}
	result.Outcome, result.MediaType = content.MediaReady, content.MediaTypeVideo
	if out.Kind == media.AVAudio {
		result.MediaType = content.MediaTypeAudio
	}
	result.Width, result.Height, result.DurationMS = out.Width, out.Height, int(out.Duration.Milliseconds())
	poster, err := s.readBlob(ctx, posterKey(up.MediaID), s.d.Limits.MaxBytes)
	switch {
	case errors.Is(err, blob.ErrNotFound):
		poster = out.Cover
	case err != nil:
		return retry(err)
	}
	if poster == nil && out.Kind == media.AVVideo {
		if poster = s.uploadFrame(ctx, up.MediaID, file.Bytes()); ctx.Err() != nil {
			return retry(ctx.Err())
		}
	}
	var variants []sizedVariant
	if poster != nil {
		req.Purpose = media.PurposeAttachment
		still, err := s.d.Processor.Process(ctx, poster, s.d.Limits, s.d.Sizes, req)
		switch {
		case media.Rejected(err):
			s.d.Logger.WarnContext(ctx, "media poster left out", slog.String("media_id", up.MediaID), slog.Any("error", err))
		case err != nil:
			return retry(err)
		default:
			still.Animated = nil
			result.Blurhash = still.Blurhash
			variants = stillAndAnimated(still)
		}
	}
	variants = append(variants, sizedVariant{
		size: content.SizeLarge, motion: content.MotionAnimated, file: file,
		v: media.Variant{Data: file.Bytes(), ContentType: out.ContentType, Extension: out.Extension, Width: out.Width, Height: out.Height},
	})
	return variants, release, nil
}

// uploadFrame returns a frame of the remuxed video of an upload, for its poster, or nil when
// MediaDeps.Frames makes none. The author waits for the upload, so a failure leaves the video
// without a poster instead of holding it back, and the call may take no more than
// uploadFrameTimeout, nor than half of what ctx has left: the rest stores the video.
func (s *MediaService) uploadFrame(ctx context.Context, mediaID string, video []byte) []byte {
	if s.d.Frames == nil {
		return nil
	}
	timeout := uploadFrameTimeout
	if deadline, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline)/2)
	}
	fctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	f, err := s.d.Frames.MakeFrame(fctx, video, s.d.Limits, s.d.Sizes.Attachment.Medium)
	if err != nil {
		if !errors.Is(err, media.ErrNoFrames) {
			s.d.Logger.WarnContext(ctx, "media poster not made", slog.String("media_id", mediaID), slog.Any("error", err))
		}
		return nil
	}
	return f.Data
}

// spoolBlob spools the blob of key (media.Spool), failing past maxBytes with media.ErrTooLarge.
func (s *MediaService) spoolBlob(ctx context.Context, key string, maxBytes int64) (*media.Spool, error) {
	r, _, err := s.d.Blobs.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	sp, err := media.NewSpool(r, maxBytes)
	switch {
	case errors.Is(err, media.ErrTooLarge), errors.Is(err, media.ErrSpool):
		return nil, fmt.Errorf("content: %s: %w", key, err)
	case err != nil:
		return nil, fmt.Errorf("content: read %s: %w", key, err)
	}
	return sp, nil
}

// readBlob reads the blob of key, failing past maxBytes with media.ErrTooLarge.
func (s *MediaService) readBlob(ctx context.Context, key string, maxBytes int64) ([]byte, error) {
	r, _, err := s.d.Blobs.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("content: read %s: %w", key, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: %s", media.ErrTooLarge, key)
	}
	return data, nil
}

// sourceVariant returns the variant that processing a file again starts from: the large moving
// variant of an animation, the large still one otherwise.
func sourceVariant(r content.MediaProcessingResult) content.MediaVariant {
	if v, ok := r.Variant(content.SizeLarge, content.MotionAnimated); ok {
		return v
	}
	v, _ := r.Variant(content.SizeLarge, content.MotionStill)
	return v
}

// sizedVariant is a variant of a processing result with its size and motion.
type sizedVariant struct {
	size   content.MediaSize
	motion content.MediaMotion
	v      media.Variant
	// file is the spool whose bytes v.Data are, nil when they are on the heap. The variant is
	// stored through it: a blob store may read its body after Put returns, and a read of a
	// released mapping stops the process.
	file *media.Spool
}

// stillAndAnimated returns the variants of out: the still ones, and for an animation the
// animated ones.
func stillAndAnimated(out media.Output) []sizedVariant {
	var vs []sizedVariant
	sets := []struct {
		motion content.MediaMotion
		v      *media.Variants
	}{{content.MotionStill, &out.Still}, {content.MotionAnimated, out.Animated}}
	for _, set := range sets {
		if set.v == nil {
			continue
		}
		for i, size := range content.MediaSizes {
			vs = append(vs, sizedVariant{size: size, motion: set.motion, v: set.v.Variant(media.AllSizes[i])})
		}
	}
	return vs
}

// storeVariants puts variants in blob storage under keys of result and adds them to result.
// The keys are reserved first, so that the blobs of a run that fails or loses to a concurrent
// run are found and deleted (blobJournal); recordResult keeps them. A failed write deletes what
// the run wrote.
func (s *MediaService) storeVariants(ctx context.Context, result *content.MediaProcessingResult, variants []sizedVariant) error {
	keys := make([]string, len(variants))
	for i, sv := range variants {
		keys[i] = variantKey(result.MediaID, result.ID, sv.size, sv.motion, sv.v.Extension)
	}
	journal := s.journal()
	if err := journal.reserve(ctx, keys...); err != nil {
		return err
	}
	for i, sv := range variants {
		var body io.Reader = bytes.NewReader(sv.v.Data)
		if sv.file != nil {
			body = io.NewSectionReader(sv.file, 0, int64(sv.file.Len()))
		}
		info, err := s.d.Blobs.Put(ctx, keys[i], body, blob.PutOptions{ContentType: sv.v.ContentType})
		if err != nil {
			journal.discard(ctx, keys...)
			return err
		}
		result.Variants = append(result.Variants, content.MediaVariant{
			ResultID: result.ID, Size: sv.size, Motion: sv.motion, BlobKey: keys[i], ContentType: sv.v.ContentType,
			FileSize: info.Size, Width: sv.v.Width, Height: sv.v.Height,
		})
	}
	return nil
}

// journal returns the work list of blob deletions on the service's ports.
func (s *MediaService) journal() blobJournal {
	return blobJournal{uow: s.d.UnitOfWork, repo: s.d.Repository, blobs: s.d.Blobs, clock: s.d.Clock, logger: s.d.Logger}
}

func (s *MediaService) processBlob(ctx context.Context, key string, req media.Request) (media.Output, error) {
	r, _, err := s.d.Blobs.Get(ctx, key)
	if err != nil {
		return media.Output{}, err
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(io.LimitReader(r, s.d.Limits.MaxBytes+1))
	if err != nil {
		return media.Output{}, fmt.Errorf("content: read %s: %w", key, err)
	}
	return s.d.Processor.Process(ctx, data, s.d.Limits, s.d.Sizes, req)
}

// deleteReceived deletes the file as received once it has a result; a failed deletion is
// retried with the job.
func (s *MediaService) deleteReceived(ctx context.Context, up *content.UploadedMedia) queue.Result {
	if up == nil {
		return queue.Done()
	}
	if err := s.d.Blobs.DeleteMany(ctx, []string{up.BlobKey, posterKey(up.MediaID)}); err != nil {
		return queue.Retry(0, err)
	}
	return queue.Done()
}

func (s *MediaService) handleCleanup(ctx context.Context, _ queue.Job) queue.Result {
	if _, err := s.CleanupUnattached(ctx); err != nil {
		return queue.Retry(0, err)
	}
	return queue.Done()
}

// CleanupUnattached deletes the uploads older than the unattached TTL that no status revision
// attaches and no referrer references, with their blobs, and returns how many it deleted. It
// first deletes the blobs that are due on the work list of blob deletions (blobJournal): those
// of earlier deletions whose blob deletion failed, and those that a failed upload or processing
// left. One run looks at a bounded number of uploads; the next run continues.
func (s *MediaService) CleanupUnattached(ctx context.Context) (int, error) {
	if _, err := s.journal().sweep(ctx); err != nil {
		return 0, err
	}
	before := s.d.Clock.Now().Add(-s.d.UnattachedTTL)
	deleted, after := 0, ""
	for range cleanupMaxBatches {
		ids, err := s.d.Repository.ListUnattachedUploads(ctx, after, before, cleanupBatch)
		if err != nil {
			return deleted, err
		}
		for _, id := range ids {
			ok, err := s.deleteUnattached(ctx, id)
			if err != nil {
				return deleted, err
			}
			if ok {
				deleted++
			}
		}
		if len(ids) < cleanupBatch {
			break
		}
		after = ids[len(ids)-1]
	}
	return deleted, nil
}

// deleteUnattached deletes an unattached upload. Its rows go in one transaction that records
// its blob keys on the work list of blob deletions, unless a status revision attached it since
// it was listed; then the blobs go, and a blob whose deletion fails stays on the list for the
// next run.
func (s *MediaService) deleteUnattached(ctx context.Context, id string) (bool, error) {
	for _, r := range s.d.Referrers {
		referenced, err := r.IsMediaReferenced(ctx, id)
		if err != nil || referenced {
			return false, err
		}
	}
	keys, err := mediaBlobKeys(ctx, s.d.Repository, id)
	if err != nil {
		return false, err
	}
	journal := s.journal()
	var deleted bool
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		var err error
		if deleted, err = s.d.Repository.DeleteUnattachedMedia(ctx, tx, id); err != nil || !deleted {
			return err
		}
		return journal.release(ctx, tx, keys...)
	})
	if err != nil || !deleted {
		return false, err
	}
	journal.deleteNow(ctx, keys...)
	return true, nil
}

func (s *MediaService) handlePurgeReplaced(ctx context.Context, _ queue.Job) queue.Result {
	if _, err := s.PurgeReplaced(ctx); err != nil {
		return queue.Retry(0, err)
	}
	return queue.Done()
}

// PurgeReplaced deletes the processing results that a newer result of the same file replaced more
// than the retention ago, with their blobs, and returns how many it deleted (ADR-0005 §7, FR-803).
// A file's newest result, the one it serves, is never deleted. The rows go in one transaction that
// records their keys on the work list of blob deletions, and a blob whose deletion fails stays on
// the list for the next cleanup. One run looks at a bounded number of results; the next continues.
func (s *MediaService) PurgeReplaced(ctx context.Context) (int, error) {
	before := s.d.Clock.Now().Add(-s.d.ReplacedRetention)
	journal := s.journal()
	deleted, after := 0, ""
	for range cleanupMaxBatches {
		ids, err := s.d.Repository.ListReplacedProcessingResults(ctx, after, before, cleanupBatch)
		if err != nil {
			return deleted, err
		}
		for _, id := range ids {
			var keys []string
			err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
				var err error
				if keys, err = s.d.Repository.DeleteProcessingResult(ctx, tx, id); err != nil {
					return err
				}
				return journal.release(ctx, tx, keys...)
			})
			if err != nil {
				return deleted, err
			}
			journal.deleteNow(ctx, keys...)
			deleted++
		}
		if len(ids) < cleanupBatch {
			break
		}
		after = ids[len(ids)-1]
	}
	return deleted, nil
}

// ErrReprocessBeforeInFuture reports a time of reprocessing that has not passed: what is processed
// from now on would be processed again by another run with the same time.
var ErrReprocessBeforeInFuture = errors.New("content: the time to reprocess before is in the future")

type reprocessWalkPayload struct {
	Before time.Time `json:"before"`
	After  string    `json:"after,omitempty"`
}

type reprocessPayload struct {
	MediaID string    `json:"media_id"`
	Before  time.Time `json:"before"`
}

// RequestReprocess queues the processing again, with the current settings, of the uploaded images
// whose current result was processed before the time (ADR-0005 §7). A file processed since is
// left alone, so a second request with the same time does nothing to the files the first one
// processed and picks up the ones it did not reach. Originals are not kept, so each processing
// starts from the large variant and re-encodes it. It fails with ErrReprocessBeforeInFuture for a
// time that has not passed.
func (s *MediaService) RequestReprocess(ctx context.Context, before time.Time) error {
	before = kernel.Normalize(before)
	if before.After(s.d.Clock.Now()) {
		return ErrReprocessBeforeInFuture
	}
	job, err := reprocessWalkJob(reprocessWalkPayload{Before: before}, time.Time{})
	if err != nil {
		return err
	}
	return s.d.Jobs.Enqueue(ctx, job)
}

func reprocessWalkJob(p reprocessWalkPayload, runAt time.Time) (queue.NewJob, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return queue.NewJob{}, err
	}
	key := JobReprocessWalk + ":" + p.Before.Format(time.RFC3339Nano) + ":" + p.After
	return queue.NewJob{Type: JobReprocessWalk, Payload: b, RunAt: runAt, IdempotencyKey: key}, nil
}

func (s *MediaService) handleReprocessWalk(ctx context.Context, j queue.Job) queue.Result {
	var p reprocessWalkPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.Before.IsZero() {
		return queue.Fail(fmt.Errorf("media.reprocess_walk: bad payload %s", j.Payload))
	}
	ids, err := s.d.Repository.ListReprocessableUploads(ctx, p.After, p.Before, ReprocessBatch)
	if err != nil {
		return queue.Retry(0, err)
	}
	jobs := make([]queue.NewJob, 0, len(ids)+1)
	for _, id := range ids {
		b, err := json.Marshal(reprocessPayload{MediaID: id, Before: p.Before})
		if err != nil {
			return queue.Fail(err)
		}
		jobs = append(jobs, queue.NewJob{
			Type: JobReprocess, Payload: b,
			IdempotencyKey: JobReprocess + ":" + id + ":" + p.Before.Format(time.RFC3339Nano),
		})
	}
	if len(ids) == ReprocessBatch {
		next, err := reprocessWalkJob(reprocessWalkPayload{Before: p.Before, After: ids[len(ids)-1]}, s.d.Clock.Now().Add(ReprocessBatchInterval))
		if err != nil {
			return queue.Fail(err)
		}
		jobs = append(jobs, next)
	}
	if len(jobs) > 0 {
		if err := s.d.Jobs.Enqueue(ctx, jobs...); err != nil {
			return queue.Retry(0, err)
		}
	}
	return queue.Done()
}

func (s *MediaService) handleReprocess(ctx context.Context, j queue.Job) queue.Result {
	var p reprocessPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.MediaID == "" || p.Before.IsZero() {
		return queue.Fail(fmt.Errorf("media.reprocess: bad payload %s", j.Payload))
	}
	return s.Reprocess(ctx, p.MediaID, p.Before)
}

// Reprocess processes a media file again from its large variant, for the purpose of its current
// result, unless that result was processed at or after before. It records a new result with keys
// of its own, and PurgeReplaced deletes the one it replaces after the retention. It is idempotent:
// a file already processed, a file that is gone, and a video or audio file are done. Content the
// processor no longer accepts, such as a file past limits lowered since, keeps its current result.
func (s *MediaService) Reprocess(ctx context.Context, mediaID string, before time.Time) queue.Result {
	current, err := s.d.Repository.FindLatestProcessingResult(ctx, mediaID)
	switch {
	case errors.Is(err, ErrNotFound):
		return queue.Done()
	case err != nil:
		return queue.Retry(0, err)
	case !current.ProcessedAt.Before(before), current.Outcome != content.MediaReady, current.MediaType != content.MediaTypeImage:
		return queue.Done()
	}
	req := media.Request{Purpose: media.Purpose(current.Purpose)}
	switch f, err := s.d.Repository.FindFocus(ctx, mediaID); {
	case err == nil:
		req.FocusX, req.FocusY = f.X, f.Y
	case !errors.Is(err, ErrNotFound):
		return queue.Retry(0, err)
	}
	out, err := s.processBlob(ctx, sourceVariant(current).BlobKey, req)
	switch {
	case media.Rejected(err) || errors.Is(err, blob.ErrNotFound):
		s.d.Logger.WarnContext(ctx, "media reprocessing failed", slog.String("media_id", mediaID), slog.Any("error", err))
		return queue.Done()
	case err != nil:
		return queue.Retry(0, err)
	}
	// The source is a variant: keep the size of the original.
	result := content.MediaProcessingResult{
		ID: s.d.IDs.NewID(), MediaID: mediaID, Purpose: current.Purpose, Outcome: content.MediaReady, MediaType: content.MediaTypeImage,
		Width: current.Width, Height: current.Height, Blurhash: out.Blurhash, ProcessedAt: s.d.Clock.Now(),
	}
	if err := s.storeVariants(ctx, &result, stillAndAnimated(out)); err != nil {
		return queue.Retry(0, err)
	}
	// A concurrent run, or a change of purpose, may have replaced the result that this one started from.
	return s.record(ctx, nil, result, func(tx uow.Tx) (bool, error) {
		return s.d.Repository.HasNewerProcessingResult(ctx, tx, mediaID, current.ID)
	}, nil)
}

// StoredBytes returns the bytes that the media files keep in blob storage: those of the local
// uploads (their current variants and the originals waiting for processing), and those of
// the cache of remote files (ADR-0055 §3, my.media.stored_bytes).
func (s *MediaService) StoredBytes(ctx context.Context) (local, remoteCache int64, err error) {
	if local, err = s.d.Repository.LocalMediaSize(ctx); err != nil {
		return 0, 0, err
	}
	if remoteCache, err = s.d.Repository.RemoteMediaCacheSize(ctx); err != nil {
		return 0, 0, err
	}
	return local, remoteCache, nil
}
