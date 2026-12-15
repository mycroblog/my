// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

const (
	// JobPrefetchRemoteImage fetches a remote image of a post that reached a local account before its
	// first reader asks for it (ADR-0005 §3), and reads the blurhash of one that declares none
	// as JobProbeRemoteImage does: payload {"media_id": "..."}.
	JobPrefetchRemoteImage = "media.prefetch_remote_image"
	// RemoteImagePrefetchAttempts is the number of runs of a JobPrefetchRemoteImage whose remote
	// server does not answer. After the last the job ends without becoming a dead job: the proxy
	// still fetches the file when a client asks for it. One that still has to read a blurhash,
	// which nothing else would, is retried as a JobProbeRemoteImage is.
	RemoteImagePrefetchAttempts = 3
	// RemoteImagePrefetchConcurrency is how many JobPrefetchRemoteImage a process runs at once; the
	// others are postponed, so that slow servers never take every slot of worker_job_concurrency.
	RemoteImagePrefetchConcurrency = 2
	// RemoteImagePrefetchTimeout bounds the fetch of the file, its headers and its body, in a run of
	// JobPrefetchRemoteImage, also when the run reads a blurhash: the job gives its worker back
	// before the deliveries behind it wait long, since the proxy still fetches the file when a client
	// asks for it. The writes of the copies are not in it.
	RemoteImagePrefetchTimeout = 10 * time.Second
	// remoteImagePrefetchWait is the shortest wait of a postponed prefetch; the longest is three times it.
	remoteImagePrefetchWait = 5 * time.Second
)

type prefetchRemoteImagePayload struct {
	MediaID string `json:"media_id"`
}

// prefetchRemoteImageJob returns the JobPrefetchRemoteImage of a remote media file; one waits per
// file.
func prefetchRemoteImageJob(mediaID string) queue.NewJob {
	payload, _ := json.Marshal(prefetchRemoteImagePayload{MediaID: mediaID})
	return queue.NewJob{
		Type: JobPrefetchRemoteImage, Payload: payload,
		IdempotencyKey: JobPrefetchRemoteImage + ":" + mediaID, OrderingKey: remoteImageOrder(mediaID),
	}
}

// handlePrefetchRemoteImage runs a JobPrefetchRemoteImage.
func (s *MediaService) handlePrefetchRemoteImage(ctx context.Context, j queue.Job) queue.Result {
	var p prefetchRemoteImagePayload
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.MediaID == "" {
		return queue.Fail(fmt.Errorf("prefetch remote image payload: %q", j.Payload))
	}
	select {
	case s.prefetches <- struct{}{}:
		defer func() { <-s.prefetches }()
	default:
		return queue.Postpone(remoteImagePrefetchWait + rand.N(2*remoteImagePrefetchWait)) //nolint:gosec // spreading jobs needs no cryptographic randomness
	}
	probing, err := s.prefetch(ctx, p.MediaID)
	last := !probing && j.Attempt >= RemoteImagePrefetchAttempts
	switch {
	case err == nil:
		return queue.Done()
	case errors.Is(err, ErrProxyUpstream) && last:
		s.d.Logger.InfoContext(ctx, "remote image not prefetched", slog.String("media_id", p.MediaID), slog.Int("attempts", j.Attempt), slog.Any("error", err))
		return queue.Done()
	case errors.Is(err, ErrProxyUpstream):
		return queue.RetryRemote(0, err)
	case last && ctx.Err() == nil:
		return queue.Fail(err)
	}
	return queue.Retry(0, err)
}

// PrefetchRemoteImage fetches a remote image through the media proxy, under its rules, and keeps
// its small variant and the file it is made from for remote_media_cache_ttl_seconds, so that the
// first request for the small variant waits for no remote server. Both copies are recorded when
// it returns nil, unless it had nothing to do. It first does what ProbeRemoteImage does for an attachment
// image without a blurhash, with one fetch for both.
// A copy that has not expired is not fetched again. A file that remote_media_policy does not keep
// now, that is gone or not an image, or that the proxy refuses or the processor rejects is left, with
// a nil error. It fails with an error wrapping ErrProxyUpstream when the remote server cannot be
// reached, answers with a 5xx status, or does not send the file within RemoteImagePrefetchTimeout,
// and with another when a copy cannot be kept.
func (s *MediaService) PrefetchRemoteImage(ctx context.Context, mediaID string) error {
	_, err := s.prefetch(ctx, mediaID)
	return err
}

// prefetch is PrefetchRemoteImage; probing tells that err came from reading the blurhash.
func (s *MediaService) prefetch(ctx context.Context, mediaID string) (probing bool, err error) {
	p := s.d.Proxy
	if p == nil || p.d.Processor == nil {
		return false, nil
	}
	m, err := s.d.Repository.FindRemoteMedia(ctx, mediaID)
	switch {
	case errors.Is(err, ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	case m.DeclaredMediaType != content.MediaTypeImage:
		return false, nil
	}
	if needsProbe(m) {
		if served, err := s.probe(ctx, m, RemoteImagePrefetchTimeout); err != nil || !served {
			return err != nil, err
		}
	}
	settings, err := p.d.Settings(ctx)
	if err != nil {
		return false, err
	}
	if keeps, err := p.cacheable(ctx, m, settings.Policy); err != nil || !keeps {
		return false, err
	}
	pm, err := p.open(ctx, mediaID, ProxySmall, fetchMode{keep: p.keepNow, timeout: RemoteImagePrefetchTimeout})
	switch {
	case errors.Is(err, ErrNotFound):
		s.d.Logger.DebugContext(ctx, "remote image not prefetched", slog.String("media_id", mediaID), slog.Any("error", err))
		return false, nil
	case err != nil:
		return false, err
	}
	return false, pm.Body.Close()
}

// HomeReach tells what reaches the home timelines. *timeline.Service implements it.
type HomeReach interface {
	// ReachesHome reports, with what tx has written, whether the status or the boost entryID reaches
	// the home timeline of a local account.
	ReachesHome(ctx context.Context, tx uow.Tx, entryID string) (bool, error)
}

// AccountAvatars tells the avatars of accounts. *account.Service implements it.
type AccountAvatars interface {
	// AvatarMediaIDTx returns the media file of the current avatar of an account, "" for none.
	AvatarMediaIDTx(ctx context.Context, tx uow.Tx, accountID string) (string, error)
}

// RemoteImageDeps are the ports that decide which remote images are fetched ahead.
type RemoteImageDeps struct {
	// Statuses reads the current revisions of statuses.
	Statuses Repository
	Homes    HomeReach
	// Notifications tells the statuses that a notification is about.
	Notifications NotifiedStatuses
	Avatars       AccountAvatars
	// Policy returns the current remote_media_policy. It may be a little old: the job reads it again.
	Policy func(ctx context.Context, tx uow.Tx) (RemoteMediaPolicy, error)
}

// RegisterRemoteImageProjectors registers the projectors that enqueue the jobs of the images of
// remote posts (ADR-0005 §3, §10), in the transaction of the event:
//
//   - a post received or revised enqueues a JobPrefetchRemoteImage for each of its attachment
//     images, the posters of its videos, and its author's avatar when it reaches the home timeline
//     of a local account or a notification is about it, where remote_media_policy keeps a copy of the
//     image and none is kept yet. An attachment image that declares no blurhash and is not prefetched gets a
//     JobProbeRemoteImage;
//   - a boost that reaches a home timeline, the release of a held reply, the arrival of the parent
//     of a reply, and a quote that notifies enqueue the same prefetches of a post received before.
//
// Link card images, headers, custom emoji, and the images of articles are not prefetched. Without
// an Outbox or a proxy that can process images nothing is registered. Register them after the
// projectors of the content, timeline, and notification modules.
func (s *MediaService) RegisterRemoteImageProjectors(r *uow.Projectors, d RemoteImageDeps) {
	if !s.readsRemoteImages() {
		return
	}
	i := &remoteImages{s: s, d: d}
	r.Register(EventStatusCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(StatusCreated)
		if !ev.Status.IsLocal {
			if err := i.received(ctx, tx, ev.Status, ev.Revision); err != nil {
				return err
			}
		}
		return i.repliesLinked(ctx, tx, ev)
	})
	r.Register(EventStatusRevised, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(StatusRevised)
		if ev.Status.IsLocal {
			return nil
		}
		return i.received(ctx, tx, ev.Status, ev.Revision)
	})
	r.Register(EventStatusReleased, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(StatusReleased)
		if ev.Status.IsLocal {
			return nil
		}
		return i.reached(ctx, tx, RefOf(ev.Status), i.statusReaches)
	})
	r.Register(EventBoosted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(Boosted)
		if ev.Status.IsLocal {
			return nil
		}
		return i.reached(ctx, tx, ev.Status, func(ctx context.Context, tx uow.Tx, _ string) (bool, error) {
			return i.d.Homes.ReachesHome(ctx, tx, ev.Boost.ID)
		})
	})
	quoted := func(ctx context.Context, tx uow.Tx, st StatusRef) error {
		if st.IsLocal {
			return nil
		}
		return i.reached(ctx, tx, st, i.d.Notifications.StatusNotified)
	}
	r.Register(EventQuoteRecorded, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return quoted(ctx, tx, e.(QuoteRecorded).Status)
	})
	r.Register(EventQuoteChanged, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return quoted(ctx, tx, e.(QuoteChanged).Status)
	})
}

// remoteImages enqueues the jobs of the images of remote posts.
type remoteImages struct {
	s *MediaService
	d RemoteImageDeps
}

// statusReaches reports whether a status reaches a home timeline or the notifications of a local
// account.
func (i *remoteImages) statusReaches(ctx context.Context, tx uow.Tx, statusID string) (bool, error) {
	ok, err := i.d.Homes.ReachesHome(ctx, tx, statusID)
	if err != nil || ok {
		return ok, err
	}
	return i.d.Notifications.StatusNotified(ctx, tx, statusID)
}

// policy returns remote_media_policy, or RemoteMediaCacheNone when the proxy keeps no copies.
func (i *remoteImages) policy(ctx context.Context, tx uow.Tx) (RemoteMediaPolicy, error) {
	if i.s.d.Proxy.d.Blobs == nil {
		return RemoteMediaCacheNone, nil
	}
	return i.d.Policy(ctx, tx)
}

// received enqueues the jobs of the images of st, a remote status with the new revision rev.
func (i *remoteImages) received(ctx context.Context, tx uow.Tx, st content.Status, rev content.Revision) error {
	policy, err := i.policy(ctx, tx)
	if err != nil {
		return err
	}
	prefetched := map[string]bool{}
	if keepsAny(policy) {
		ok, err := i.statusReaches(ctx, tx, st.ID)
		if err != nil {
			return err
		}
		if ok {
			if prefetched, err = i.prefetch(ctx, tx, policy, st.AuthorAccountID, rev); err != nil {
				return err
			}
		}
	}
	files, err := i.attachments(ctx, tx, rev)
	if err != nil {
		return err
	}
	for _, m := range files {
		if needsProbe(m) && !prefetched[m.MediaID] {
			if err := i.s.d.Outbox.EnqueueTx(ctx, tx, probeRemoteImageJob(m.MediaID)); err != nil {
				return err
			}
		}
	}
	return nil
}

// repliesLinked enqueues the prefetches of the remote replies that waited for the new status of ev as
// their parent: the home timelines list a reply once its parent is known.
func (i *remoteImages) repliesLinked(ctx context.Context, tx uow.Tx, ev StatusCreated) error {
	if len(ev.LinkedReplies) == 0 {
		return nil
	}
	if policy, err := i.policy(ctx, tx); err != nil || !keepsAny(policy) {
		return err
	}
	replies, err := i.d.Statuses.ListLiveRepliesTo(ctx, tx, ev.Status.URI)
	if err != nil {
		return err
	}
	linked := map[string]bool{}
	for _, l := range ev.LinkedReplies {
		linked[l.StatusID] = true
	}
	for _, st := range replies {
		if st.IsLocal || !linked[st.ID] {
			continue
		}
		if err := i.reached(ctx, tx, RefOf(st), i.statusReaches); err != nil {
			return err
		}
	}
	return nil
}

// reached enqueues the prefetches of the images of st, a remote status stored before, when reaches
// says that it reaches a local account now. A status that is deleted has none.
func (i *remoteImages) reached(ctx context.Context, tx uow.Tx, st StatusRef, reaches func(context.Context, uow.Tx, string) (bool, error)) error {
	policy, err := i.policy(ctx, tx)
	if err != nil || !keepsAny(policy) {
		return err
	}
	if ok, err := reaches(ctx, tx, st.ID); err != nil || !ok {
		return err
	}
	head, err := i.d.Statuses.Head(ctx, tx, st.ID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	rev, err := i.d.Statuses.FindRevisionTx(ctx, tx, head.RevisionID)
	if err != nil {
		return err
	}
	_, err = i.prefetch(ctx, tx, policy, st.AuthorAccountID, rev)
	return err
}

// prefetch enqueues a JobPrefetchRemoteImage for each image of a post with the revision rev, and for its
// author's avatar, that policy keeps and that has no copy of its small variant that lasts. It
// returns the media files it did so for.
func (i *remoteImages) prefetch(ctx context.Context, tx uow.Tx, policy RemoteMediaPolicy, authorID string, rev content.Revision) (map[string]bool, error) {
	var ids []string
	avatar, err := i.d.Avatars.AvatarMediaIDTx(ctx, tx, authorID)
	if err != nil {
		return nil, err
	}
	if avatar != "" {
		ids = append(ids, avatar)
	}
	if policy == RemoteMediaCacheAll {
		files, err := i.attachments(ctx, tx, rev)
		if err != nil {
			return nil, err
		}
		for _, m := range files {
			switch {
			case m.DeclaredMediaType == content.MediaTypeImage:
				ids = append(ids, m.MediaID)
			case m.PosterMediaID != "":
				ids = append(ids, m.PosterMediaID)
			}
		}
	}
	out := map[string]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	images, err := i.s.d.Repository.ListRemoteMediaTx(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	now := i.s.d.Clock.Now()
	for _, m := range images {
		e, err := i.s.d.Repository.FindRemoteMediaCacheTx(ctx, tx, smallCacheURL(m, i.s.d.Proxy.d.Sizes))
		switch {
		case err == nil && now.Before(e.ExpiresAt):
			continue
		case err != nil && !errors.Is(err, ErrNotFound):
			return nil, err
		}
		if err := i.s.d.Outbox.EnqueueTx(ctx, tx, prefetchRemoteImageJob(m.MediaID)); err != nil {
			return nil, err
		}
		out[m.MediaID] = true
	}
	return out, nil
}

// attachments returns the remote media files that rev attaches.
func (i *remoteImages) attachments(ctx context.Context, tx uow.Tx, rev content.Revision) ([]content.RemoteMedia, error) {
	if len(rev.Attachments) == 0 {
		return nil, nil
	}
	ids := make([]string, len(rev.Attachments))
	for n, a := range rev.Attachments {
		ids[n] = a.MediaID
	}
	return i.s.d.Repository.ListRemoteMediaTx(ctx, tx, ids)
}

// keepsAny reports whether the media proxy keeps copies of some remote media under policy.
func keepsAny(policy RemoteMediaPolicy) bool {
	return policy == RemoteMediaCacheAll || policy == RemoteMediaCacheAvatars
}
