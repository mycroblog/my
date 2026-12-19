// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// This file has the link card of one URL fetched again because an administrator asks for it
// (ADR-0062 §6). The request only queues a job; where the refetch is stays in the KeyValueStore.

const (
	// JobRefetchLinkCard fetches the card of a URL that posts link again, as an administrator asked;
	// payload refetchLinkCardPayload.
	JobRefetchLinkCard = "content.refetch_link_card"
	// LinkCardRefetchAttempts is the number of runs of a JobRefetchLinkCard job. A robots.txt that
	// cannot be read takes one per LinkCardRobotsUnreachableTTL, so the administrator has the answer
	// within about two hours.
	LinkCardRefetchAttempts = 3
	// LinkCardRefetchTTL is how long where a refetch is stays known after its last change, and how
	// long the limits of the hosts may hold a refetch back before it fails.
	LinkCardRefetchTTL = 24 * time.Hour
	// LinkCardRefetchNamespace is the KeyValueStore namespace of where the refetch of a URL is, keyed
	// as the failure memory.
	LinkCardRefetchNamespace = "content.link_card_refetch"
	// MaxLinkCardRefetchStatuses is the most statuses, newest first, whose streams one refetch tells
	// of its card. The others show the card the next time they are read.
	MaxLinkCardRefetchStatuses = 100
	// linkCardRefetchClaimTTL bounds how long a request that died before it queued its job keeps
	// others from queueing one.
	linkCardRefetchClaimTTL = time.Minute
	// linkCardRefetchLockWait is how long a refetch waits for another fetch of its URL to end.
	linkCardRefetchLockWait = 5 * time.Second
)

// ErrLinkCardsDisabled reports a refetch asked for while the link_cards setting is off.
var ErrLinkCardsDisabled = errors.New("content: link cards are disabled")

// LinkCardRefetchState is where a refetch is.
type LinkCardRefetchState string

// States of a refetch. A waiting one is queued, running, or held back until its RetryAt.
const (
	LinkCardRefetchWaiting   LinkCardRefetchState = "waiting"
	LinkCardRefetchSucceeded LinkCardRefetchState = "succeeded"
	LinkCardRefetchFailed    LinkCardRefetchState = "failed"
)

// LinkCardRefetchFailure is why a fetch of a page made no card.
type LinkCardRefetchFailure string

const (
	// LinkCardRefetchUnreachable: the site could not be reached, or its address is refused.
	LinkCardRefetchUnreachable LinkCardRefetchFailure = "unreachable"
	// LinkCardRefetchHTTPStatus: the page answered with another status than 200.
	LinkCardRefetchHTTPStatus LinkCardRefetchFailure = "http_status"
	// LinkCardRefetchUnreadable: the answer is not an HTML page, or cannot be read.
	LinkCardRefetchUnreadable LinkCardRefetchFailure = "unreadable"
	// LinkCardRefetchNoTitle: neither the page nor its oEmbed answer gives a title.
	LinkCardRefetchNoTitle LinkCardRefetchFailure = "no_title"
	// LinkCardRefetchRobotsTxt: the robots.txt of a site on the way refuses the page.
	LinkCardRefetchRobotsTxt LinkCardRefetchFailure = "robots_txt"
	// LinkCardRefetchRobotsTxtUnreadable: that file could not be read.
	LinkCardRefetchRobotsTxtUnreadable LinkCardRefetchFailure = "robots_txt_unreadable"
	// LinkCardRefetchDomainRule: a rule of the crawler stops fetching from a host on the way.
	LinkCardRefetchDomainRule LinkCardRefetchFailure = "domain_rule"
	// LinkCardRefetchDomainSuspended: a host on the way is suspended.
	LinkCardRefetchDomainSuspended LinkCardRefetchFailure = "domain_suspended"
	// LinkCardRefetchHeldBack: the limits of a host held the fetch back until it was given up.
	LinkCardRefetchHeldBack LinkCardRefetchFailure = "held_back"
	// LinkCardRefetchInternal: the server could not finish the refetch, or had no more reason to:
	// link cards were disabled, or no post links the URL any more.
	LinkCardRefetchInternal LinkCardRefetchFailure = "internal"
)

// LinkCardRefetch is the last refetch asked of a URL.
type LinkCardRefetch struct {
	State       LinkCardRefetchState `json:"state"`
	RequestedAt time.Time            `json:"requested_at"`
	// FinishedAt is when it ended, nil while it waits.
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	// RetryAt is when a waiting one that was held back runs again, nil otherwise.
	RetryAt *time.Time `json:"retry_at,omitempty"`
	// Failure is why a failed one failed, and HTTPStatus the status of LinkCardRefetchHTTPStatus.
	Failure    LinkCardRefetchFailure `json:"failure,omitempty"`
	HTTPStatus int                    `json:"http_status,omitempty"`
}

// LinkCardRecord is what the server keeps of the link card of a URL.
type LinkCardRecord struct {
	// URL is the normalized URL.
	URL string
	// Card is the card as a post shows it, nil for none.
	Card *LinkCardView
	// Refetch is the last refetch asked of the URL, nil for none within LinkCardRefetchTTL.
	Refetch *LinkCardRefetch
}

// EventLinkCardRefetchQueued is the event type of LinkCardRefetchQueued.
const EventLinkCardRefetchQueued = "content.link_card_refetch_queued"

// LinkCardRefetchQueued is emitted, in the transaction that queues the job, when an administrator asks
// for the refetch of a link card. The moderation module writes its audit log entry from it.
type LinkCardRefetchQueued struct {
	// AuditID is the ID of the audit log entry, generated before the transaction so that a
	// retry writes the same entry.
	AuditID string
	// URL is the normalized URL.
	URL string
	// ByUserID is the administrator.
	ByUserID string
	At       time.Time
}

// EventType implements uow.Event.
func (LinkCardRefetchQueued) EventType() string { return EventLinkCardRefetchQueued }

// refetchLinkCardPayload is the payload of JobRefetchLinkCard: the request (its audit log entry), the
// normalized URL, and when it was asked for.
type refetchLinkCardPayload struct {
	Request     string    `json:"request"`
	URL         string    `json:"url"`
	RequestedAt time.Time `json:"requested_at"`
}

// linkCardRefetchEntry is what the store keeps of a refetch.
type linkCardRefetchEntry struct {
	LinkCardRefetch
	// Request is that of the payload of the job.
	Request string `json:"request"`
	// Started says that the job dropped the page that a fetch before it had kept, so that a page kept
	// now is a current one.
	Started bool `json:"started,omitempty"`
}

// LinkCardOf returns what is kept of the link card of a URL as a post links it. It fails with
// ErrNotFound for a URL whose card no stored post that is not deleted shows.
func (l *LinkCards) LinkCardOf(ctx context.Context, rawURL string) (LinkCardRecord, error) {
	u, _, err := l.linkedURL(ctx, rawURL, 1)
	if err != nil {
		return LinkCardRecord{}, err
	}
	return l.record(ctx, u)
}

// Refetch queues a fetch of the card of a URL as a post links it, whatever the age of the card and
// whether the URL failed before, and returns what is kept of it then. byUserID is the administrator. A
// URL whose refetch waits is returned as it is. It fails with ErrLinkCardsDisabled while link cards are
// off, and with ErrNotFound as LinkCardOf does.
func (l *LinkCards) Refetch(ctx context.Context, rawURL, byUserID string) (LinkCardRecord, error) {
	if on, err := l.enabled(ctx); err != nil {
		return LinkCardRecord{}, err
	} else if !on {
		return LinkCardRecord{}, ErrLinkCardsDisabled
	}
	u, _, err := l.linkedURL(ctx, rawURL, 1)
	if err != nil {
		return LinkCardRecord{}, err
	}
	if err := l.queueRefetch(ctx, u, byUserID); err != nil {
		return LinkCardRecord{}, err
	}
	return l.record(ctx, u)
}

// queueRefetch queues the refetch of u, unless one waits. It claims the entry of the store before the
// transaction, so that two requests queue one job, and only for linkCardRefetchClaimTTL, so that a
// process that dies in between blocks no one for long.
func (l *LinkCards) queueRefetch(ctx context.Context, u, byUserID string) error {
	key := linkCardKey(u)
	old, last, err := l.refetchEntry(ctx, key)
	if err != nil || (last != nil && last.State == LinkCardRefetchWaiting) {
		return err
	}
	now := kernel.Normalize(l.d.Clock.Now())
	id := l.d.IDs.NewID()
	claim, err := json.Marshal(linkCardRefetchEntry{Request: id, LinkCardRefetch: LinkCardRefetch{State: LinkCardRefetchWaiting, RequestedAt: now}})
	if err != nil {
		return err
	}
	payload, err := json.Marshal(refetchLinkCardPayload{Request: id, URL: u, RequestedAt: now})
	if err != nil {
		return err
	}
	switch claimed, err := l.d.KV.CompareAndSwap(ctx, LinkCardRefetchNamespace, key, old, claim, linkCardRefetchClaimTTL); {
	case err != nil:
		return fmt.Errorf("claim link card refetch: %w", err)
	case !claimed:
		return nil // another request queues it
	}
	err = l.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := tx.Emit(ctx, LinkCardRefetchQueued{AuditID: id, URL: u, ByUserID: byUserID, At: now}); err != nil {
			return err
		}
		return l.d.Outbox.EnqueueTx(ctx, tx, queue.NewJob{Type: JobRefetchLinkCard, Payload: payload, IdempotencyKey: "refetch_link_card:" + id})
	})
	// The job may have changed the entry already, and then nothing is swapped.
	next := claim
	if err != nil {
		next = old
	}
	if _, kerr := l.d.KV.CompareAndSwap(context.WithoutCancel(ctx), LinkCardRefetchNamespace, key, claim, next, LinkCardRefetchTTL); kerr != nil {
		l.d.Logger.WarnContext(ctx, "keep link card refetch", slog.Any("error", kerr))
	}
	if err != nil {
		return fmt.Errorf("queue link card refetch: %w", err)
	}
	return nil
}

// linkedURL returns rawURL normalized as the links of posts are, with up to limit statuses that show
// its card, newest first. It fails with ErrNotFound when there is none.
func (l *LinkCards) linkedURL(ctx context.Context, rawURL string, limit int) (string, []string, error) {
	u, ok := content.NormalizeLinkURL(rawURL)
	if !ok {
		return "", nil, fmt.Errorf("%w: link card of %q", ErrNotFound, rawURL)
	}
	ids, err := l.d.Repository.ListLinkCardStatusIDs(ctx, u, limit)
	if err != nil {
		return "", nil, err
	}
	if len(ids) == 0 {
		return "", nil, fmt.Errorf("%w: no status links %q", ErrNotFound, u)
	}
	return u, ids, nil
}

// record returns what is kept of the link card of the normalized URL u.
func (l *LinkCards) record(ctx context.Context, u string) (LinkCardRecord, error) {
	out := LinkCardRecord{URL: u}
	_, entry, err := l.refetchEntry(ctx, linkCardKey(u))
	if err != nil {
		return LinkCardRecord{}, err
	}
	if entry != nil {
		out.Refetch = &entry.LinkCardRefetch
	}
	// The card is read after the refetch, so that one that succeeded comes with its card.
	on, err := l.enabled(ctx)
	if err != nil || !on {
		return out, err
	}
	out.Card, err = l.viewURL(ctx, u)
	return out, err
}

// refetchEntry returns the entry of a refetch, raw and read, nil for none. One that cannot be read
// counts as none, with its raw value.
func (l *LinkCards) refetchEntry(ctx context.Context, key string) ([]byte, *linkCardRefetchEntry, error) {
	raw, err := l.d.KV.Get(ctx, LinkCardRefetchNamespace, key)
	if errors.Is(err, kernel.ErrKeyNotFound) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read link card refetch: %w", err)
	}
	var e linkCardRefetchEntry
	if json.Unmarshal(raw, &e) != nil {
		return raw, nil, nil
	}
	return raw, &e, nil
}

// keepRefetch writes the entry of the refetch of u, also when ctx ended the job.
func (l *LinkCards) keepRefetch(ctx context.Context, u string, e linkCardRefetchEntry) error {
	raw, err := json.Marshal(e)
	if err == nil {
		err = l.d.KV.Set(context.WithoutCancel(ctx), LinkCardRefetchNamespace, linkCardKey(u), raw, LinkCardRefetchTTL)
	}
	if err != nil {
		return fmt.Errorf("write link card refetch: %w", err)
	}
	return nil
}

// handleRefetch is the queue.Handler of JobRefetchLinkCard. A refetch that ended, or that a later one
// took the place of, is not run again.
func (l *LinkCards) handleRefetch(ctx context.Context, j queue.Job) queue.Result {
	var p refetchLinkCardPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.URL == "" || p.Request == "" {
		return queue.Fail(fmt.Errorf("link card refetch payload: %q", j.Payload))
	}
	_, kept, err := l.refetchEntry(ctx, linkCardKey(p.URL))
	if err != nil {
		return queue.Retry(0, err)
	}
	e := linkCardRefetchEntry{Request: p.Request, LinkCardRefetch: LinkCardRefetch{State: LinkCardRefetchWaiting, RequestedAt: p.RequestedAt}}
	if kept != nil {
		if kept.Request != p.Request || kept.State != LinkCardRefetchWaiting {
			return queue.Done()
		}
		e = *kept
	}
	e.RetryAt = nil

	finish := func(state LinkCardRefetchState, failure LinkCardRefetchFailure, status int) error {
		now := kernel.Normalize(l.d.Clock.Now())
		e.State, e.FinishedAt, e.Failure, e.HTTPStatus = state, &now, failure, status
		return l.keepRefetch(ctx, p.URL, e)
	}
	// wait records that the job comes back after later. Losing that costs the page a second request.
	wait := func(after time.Duration) {
		at := kernel.Normalize(l.d.Clock.Now().Add(after))
		e.RetryAt = &at
		if err := l.keepRefetch(ctx, p.URL, e); err != nil {
			l.d.Logger.WarnContext(ctx, "keep link card refetch", slog.Any("error", err))
		}
	}

	err = l.refetch(ctx, p.URL, &e)
	var postponed *LinkCardPostponed
	last := j.Attempt >= LinkCardRefetchAttempts
	switch {
	case err == nil:
		if err := finish(LinkCardRefetchSucceeded, "", 0); err != nil {
			return queue.Retry(0, err)
		}
		return queue.Done()
	case errors.Is(err, errLinkCardLocked):
		return queue.Postpone(linkCardRefetchLockWait)
	case errors.As(err, &postponed) && l.d.Clock.Now().Add(postponed.After).Before(e.RequestedAt.Add(LinkCardRefetchTTL)):
		wait(postponed.After)
		return queue.Postpone(postponed.After)
	case errors.Is(err, ErrLinkCardRetryLater) && !last:
		wait(LinkCardRobotsUnreachableTTL)
		return queue.RetryRemote(LinkCardRobotsUnreachableTTL, err)
	}
	failure, status, ferr := l.refetchFailure(ctx, err)
	if ferr != nil {
		err, failure = ferr, LinkCardRefetchInternal
	}
	if failure == LinkCardRefetchInternal && !errors.Is(err, errLinkCardRefetchMoot) {
		// The job becomes a dead job at its last run, where the operator finds the error.
		if last {
			if kerr := finish(LinkCardRefetchFailed, failure, 0); kerr != nil {
				err = errors.Join(err, kerr)
			}
		}
		return queue.Retry(0, err)
	}
	// The page of the administrator has the reason; the URL may hold a secret, so it stays out of the log.
	l.d.Logger.DebugContext(ctx, "link card not refetched", slog.String("url", p.URL), slog.String("failure", string(failure)), slog.Any("error", err))
	if err := finish(LinkCardRefetchFailed, failure, status); err != nil {
		return queue.Retry(0, err)
	}
	return queue.Done()
}

// errLinkCardRefetchMoot reports a refetch that has nothing to do by the time it runs.
var errLinkCardRefetchMoot = errors.New("content: link card refetch has nothing to do")

// refetch fetches the card of u for the refetch e, with the errors of fetchURL other than the
// *LinkCardImageRetry, and errLinkCardRefetchMoot. An image that could not be fetched for a passing
// reason is left to a JobFetchLinkCard of the newest status that links u.
func (l *LinkCards) refetch(ctx context.Context, u string, e *linkCardRefetchEntry) error {
	if on, err := l.enabled(ctx); err != nil {
		return err
	} else if !on {
		return fmt.Errorf("%w: %w", errLinkCardRefetchMoot, ErrLinkCardsDisabled)
	}
	_, ids, err := l.linkedURL(ctx, u, MaxLinkCardRefetchStatuses)
	if errors.Is(err, ErrNotFound) {
		return fmt.Errorf("%w: %w", errLinkCardRefetchMoot, err)
	}
	if err != nil {
		return err
	}
	err = l.fetchURL(ctx, u, linkCardFetch{
		statusID: ids[0],
		prepare: func(ctx context.Context) error {
			if e.Started {
				return nil
			}
			if err := l.d.KV.Delete(ctx, LinkCardPendingNamespace, linkCardKey(u)); err != nil {
				return fmt.Errorf("drop link card pending page: %w", err)
			}
			e.Started = true
			return nil
		},
		changed: func(ctx context.Context) { l.changedAll(ctx, ids) },
	})
	var image *LinkCardImageRetry
	if err != nil && !errors.As(err, &image) {
		return err
	}
	if err := l.d.KV.Delete(ctx, LinkCardFailureNamespace, linkCardKey(u)); err != nil {
		return fmt.Errorf("clear link card failure memory: %w", err)
	}
	if image == nil {
		return nil
	}
	job, err := fetchLinkCardJob(ids[0], l.d.Clock.Now().Add(image.After))
	if err == nil {
		err = l.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return l.d.Outbox.EnqueueTx(ctx, tx, job) })
	}
	if err != nil {
		// The card is recorded; only its image waits for the next fetch.
		l.d.Logger.WarnContext(ctx, "queue the image of a link card", slog.Any("error", err))
	}
	return nil
}

// changedAll is changed of each of statusIDs.
func (l *LinkCards) changedAll(ctx context.Context, statusIDs []string) {
	if l.d.Changed == nil {
		return
	}
	sts, err := l.d.Statuses.FindStatuses(ctx, statusIDs)
	if err != nil {
		l.d.Logger.WarnContext(ctx, "read the statuses of a link card", slog.Any("error", err))
		return
	}
	for _, id := range statusIDs {
		if st, ok := sts[id]; ok {
			l.d.Changed(RefOf(st))
		}
	}
}

// refetchFailure returns what err of a refetch means to the administrator, with the status of
// LinkCardRefetchHTTPStatus. Its own error is a failure of the stores.
func (l *LinkCards) refetchFailure(ctx context.Context, err error) (LinkCardRefetchFailure, int, error) {
	var postponed *LinkCardPostponed
	var refused *linkCardRefusedError
	var unusable *linkCardUnusableError
	switch {
	case errors.As(err, &postponed):
		return LinkCardRefetchHeldBack, 0, nil
	case errors.As(err, &refused):
		suspended, err := l.d.Domains.FederationSuspended(ctx, content.LinkHost(refused.URL))
		if suspended {
			return LinkCardRefetchDomainSuspended, 0, err
		}
		return LinkCardRefetchDomainRule, 0, err
	case errors.Is(err, errRobotsDisallowed):
		return LinkCardRefetchRobotsTxt, 0, nil
	case errors.Is(err, errRobotsAssumed):
		return LinkCardRefetchRobotsTxtUnreadable, 0, nil
	case errors.Is(err, errRobotsForbidden):
		return LinkCardRefetchUnreachable, 0, nil
	case errors.As(err, &unusable):
		return unusable.Failure, unusable.Status, nil
	}
	return LinkCardRefetchInternal, 0, nil
}
