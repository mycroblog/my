// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// Jobs, schedule, and bounds of the link cards (ADR-0062).
const (
	// JobFetchLinkCard fetches the card of the URL that a status links; payload
	// fetchLinkCardPayload.
	JobFetchLinkCard = "content.fetch_link_card"
	// JobCleanupLinkCards deletes the cards that no status refers to and the images that no card
	// uses (FR-803); no payload.
	JobCleanupLinkCards = "content.purge_link_cards"
	// LinkCardCleanupInterval is the period of JobCleanupLinkCards.
	LinkCardCleanupInterval = 24 * time.Hour
	// LinkCardFailureTTL is how long a failed fetch of a URL is remembered, so that the URL is
	// not fetched again in the meantime.
	LinkCardFailureTTL = 24 * time.Hour
	// LinkCardFailureNamespace is the KeyValueStore namespace of that memory, keyed by the
	// SHA-256 of the URL.
	LinkCardFailureNamespace = "content.link_card_failure"
	// linkCardFailed and linkCardFailedRobots are the values of that memory: a failure of the
	// page, and a URL that robots.txt refused, which the operator's setting or a rule on the host
	// whose file refused it can overrule. That host, the URL's own or a redirect's, follows after
	// ":"; a value of v0.3.2 and before has none.
	linkCardFailed       = "1"
	linkCardFailedRobots = "robots"
	// LinkCardLockTTL bounds the lock that keeps two jobs from fetching one URL at once.
	LinkCardLockTTL = 60 * time.Second
	// LinkCardLockNamespace is the KeyValueStore namespace of that lock, keyed as the memory.
	LinkCardLockNamespace = "content.link_card_lock"
	// MaxRemoteLinkCardDelay is the most a remote status's fetch is delayed, so that the
	// servers that receive one status do not all fetch its URL at once.
	MaxRemoteLinkCardDelay = 60 * time.Second
	// LinkCardCreatorTimeout bounds resolving and verifying the fediverse:creator of a page.
	LinkCardCreatorTimeout = 10 * time.Second
	// linkCardCleanupBatch is the number of rows one step of the cleanup reads.
	linkCardCleanupBatch = 200
)

// LinkCardRepository is the persistence port of the link cards (link_cards, link_card_media,
// status_link_cards). The database adapters implement it and pass
// contenttest.LinkCardRepositoryContract. Methods that take a uow.Tx run inside that transaction;
// lookups that find nothing return an error wrapping ErrNotFound.
type LinkCardRepository interface {
	// UpsertStatusLinkCard sets the URL whose card a status shows.
	UpsertStatusLinkCard(ctx context.Context, tx uow.Tx, l content.StatusLinkCard) error
	// ListLinkCardStatusIDs returns the IDs of up to limit statuses that show the card of a URL,
	// newest first.
	ListLinkCardStatusIDs(ctx context.Context, url string, limit int) ([]string, error)
	// DeleteStatusLinkCard removes the card of a status; a status without one is not an error.
	DeleteStatusLinkCard(ctx context.Context, tx uow.Tx, statusID string) error
	// DeleteStatusLinkCardsOf is DeleteStatusLinkCard of each of statusIDs, with one statement.
	DeleteStatusLinkCardsOf(ctx context.Context, tx uow.Tx, statusIDs []string) error
	// DeleteAllStatusLinkCards empties status_link_cards, for its rebuild.
	DeleteAllStatusLinkCards(ctx context.Context, tx uow.Tx) error
	// StatusLinkCardURL returns the URL whose card a status shows.
	StatusLinkCardURL(ctx context.Context, statusID string) (string, error)
	// StatusLinkCardURLs, FindLinkCards, and FindLinkCardMedias return those of many statuses, URLs,
	// and media at once, by status ID, URL, and media ID, as the reads of one return them, with
	// one query each.
	StatusLinkCardURLs(ctx context.Context, statusIDs []string) (map[string]string, error)
	FindLinkCards(ctx context.Context, urls []string) (map[string]content.LinkCard, error)
	FindLinkCardMedias(ctx context.Context, mediaIDs []string) (map[string]content.LinkCardMedia, error)
	// FindLinkCard returns the card of a normalized URL.
	FindLinkCard(ctx context.Context, url string) (content.LinkCard, error)
	// FindLinkCardTx reads as FindLinkCard does, in tx.
	FindLinkCardTx(ctx context.Context, tx uow.Tx, url string) (content.LinkCard, error)
	// UpsertLinkCard records the card of its URL, replacing the one fetched before.
	UpsertLinkCard(ctx context.Context, tx uow.Tx, c content.LinkCard) error
	// DeleteLinkCard deletes the card of a URL, whichever statuses refer to it; a URL without one
	// is not an error.
	DeleteLinkCard(ctx context.Context, tx uow.Tx, url string) error
	// ListUnreferencedLinkCards returns up to limit cards fetched before fetchedBefore that no
	// status refers to, ordered by URL.
	ListUnreferencedLinkCards(ctx context.Context, fetchedBefore time.Time, limit int) ([]content.LinkCard, error)
	// DeleteUnreferencedLinkCard deletes the card of url if it was fetched at fetchedAt and no
	// status refers to it, and reports whether it deleted it.
	DeleteUnreferencedLinkCard(ctx context.Context, tx uow.Tx, url string, fetchedAt time.Time) (bool, error)
	// InsertLinkCardMedia inserts an image of link cards with its media file (origin remote,
	// no owner). It reports false, and inserts nothing, when an image with the same URL exists.
	InsertLinkCardMedia(ctx context.Context, tx uow.Tx, m content.LinkCardMedia, createdAt time.Time) (bool, error)
	// LinkCardMediaByURL returns the image of link cards with a remote URL.
	LinkCardMediaByURL(ctx context.Context, tx uow.Tx, remoteURL string) (content.LinkCardMedia, error)
	// FindLinkCardMedia returns the image of link cards with a media ID.
	FindLinkCardMedia(ctx context.Context, mediaID string) (content.LinkCardMedia, error)
	// ListUnreferencedLinkCardMedia returns the IDs of up to limit images that no card uses,
	// ordered by ID.
	ListUnreferencedLinkCardMedia(ctx context.Context, limit int) ([]string, error)
	// DeleteUnreferencedLinkCardMedia deletes an image with its media file if no card uses it,
	// and reports whether it deleted it.
	DeleteUnreferencedLinkCardMedia(ctx context.Context, tx uow.Tx, mediaID string) (bool, error)
}

// LinkCardDomains reads what bears on link cards by domain (ADR-0062 §7): the domain actions and
// the rules of the crawler. The platform adapts *moderation.FederationPolicy and the rules of the
// instance module, canonicalizing the hosts.
type LinkCardDomains interface {
	// FederationSuspended reports whether a host, or one of its parents, is suspended.
	FederationSuspended(ctx context.Context, host string) (bool, error)
	// RejectsMedia reports whether the media of a host, or of one of its parents, are rejected.
	RejectsMedia(ctx context.Context, host string) (bool, error)
	// FetchStopped reports whether a rule of the crawler on a host, or on one of its parents,
	// stops fetching from it.
	FetchStopped(ctx context.Context, host string) (bool, error)
	// ImagesStopped reports whether a rule of the crawler on a host, or on one of its parents,
	// stops fetching images from it: either mode of a rule does.
	ImagesStopped(ctx context.Context, host string) (bool, error)
	// RobotsTxtIgnored reports whether a rule of the crawler on a host, or on one of its parents,
	// fetches from it without its robots.txt.
	RobotsTxtIgnored(ctx context.Context, host string) (bool, error)
}

// HostRule is what LinkCardDomains reports of one host to the cards that are shown.
type HostRule struct {
	Suspended, RejectsMedia, FetchStopped, ImagesStopped bool
}

// hostRuleBatch is a LinkCardDomains that answers about many hosts at once, as the composition
// root's does.
type hostRuleBatch interface {
	// HostRules returns the rule of each of hosts, by host, as the reads of LinkCardDomains that
	// HostRule holds answer for each.
	HostRules(ctx context.Context, hosts []string) (map[string]HostRule, error)
}

// LinkCardCreators verifies the fediverse:creator of a page (ADR-0062 §5). The federation
// module's RemoteActors implements it.
type LinkCardCreators interface {
	// VerifyCreator resolves handle ("@user@domain"), a remote one with WebFinger, and returns its account
	// when the actor's attributionDomains hold host or one of its parents; "" with a nil error
	// when the handle cannot be resolved or does not verify. It does network I/O for a remote handle.
	VerifyCreator(ctx context.Context, handle, host string) (string, error)
}

// LinkCardAccounts reads the accounts of verified creators. *appaccount.Service implements it.
type LinkCardAccounts interface {
	FindByID(ctx context.Context, id string) (appaccount.Actor, error)
}

// LinkCardsDeps are the ports and settings LinkCards uses.
type LinkCardsDeps struct {
	UnitOfWork uow.UnitOfWork
	Repository LinkCardRepository
	// Statuses reads the heads of statuses in the projectors, and the restrictions of their
	// authors.
	Statuses Repository
	// Outbox enqueues the fetches inside the transactions of the statuses.
	Outbox queue.Outbox
	// HTTP fetches the pages and images through the SSRF guard (ADR-0019 §1).
	HTTP kernel.HTTPClient
	KV   kernel.KeyValueStore
	// Processor checks the images and reads their size and blurhash.
	Processor media.Processor
	// Proxy signs the URLs of the images, which clients load through it.
	Proxy    *MediaProxy
	Domains  LinkCardDomains
	Accounts LinkCardAccounts
	// Creators verifies the fediverse:creator of pages; nil records none.
	Creators LinkCardCreators
	// Enabled returns the link_cards instance setting; nil means enabled.
	Enabled func(ctx context.Context) (bool, error)
	// IgnoreRobotsTxt returns the link_cards_ignore_robots_txt instance setting; nil means that
	// robots.txt is obeyed.
	IgnoreRobotsTxt func(ctx context.Context) (bool, error)
	// Language returns the Accept-Language of the fetches: the instance's default locale.
	Language func(ctx context.Context) (string, error)
	// LocalHosts are the hosts of this instance, whose URLs get no card.
	LocalHosts []string
	// RemoteDelay returns the delay of a remote status's fetch; nil picks one at random up to
	// MaxRemoteLinkCardDelay.
	RemoteDelay func() time.Duration
	Clock       kernel.Clock
	IDs         kernel.IDGenerator
	Logger      *slog.Logger
	// Changed is told of a status whose card changed after the fetch of the card committed (the
	// streams send the status again); nil tells nothing.
	Changed func(st StatusRef)
	// Meter records my.link_card.host_pauses; nil records nothing.
	Meter kernel.Meter
}

// LinkCards fetches, keeps, and presents the cards of the links in statuses (ADR-0062): a
// projector chooses the URL of each status from its current revision and enqueues the fetch;
// the job reads the head of the page through the SSRF-guarded HTTPClient and records the card,
// shared by every status that links the URL, with its image checked once; the reader presents
// the card with its image through the media proxy.
type LinkCards struct {
	d          LinkCardsDeps
	hostPauses kernel.Counter
}

// NewLinkCards returns LinkCards on d.
func NewLinkCards(d LinkCardsDeps) *LinkCards {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.RemoteDelay == nil {
		d.RemoteDelay = func() time.Duration {
			return rand.N(MaxRemoteLinkCardDelay + time.Second) //nolint:gosec // spreading fetches needs no cryptographic randomness
		}
	}
	return &LinkCards{d: d, hostPauses: kernel.MeterOrNop(d.Meter).Counter(LinkCardHostPauses)}
}

// fetchLinkCardPayload is the payload of JobFetchLinkCard.
type fetchLinkCardPayload struct {
	StatusID string `json:"status_id"`
}

// fetchLinkCardJob returns the JobFetchLinkCard of a status, to run at runAt, zero for now.
func fetchLinkCardJob(statusID string, runAt time.Time) (queue.NewJob, error) {
	payload, err := json.Marshal(fetchLinkCardPayload{StatusID: statusID})
	if err != nil {
		return queue.NewJob{}, err
	}
	return queue.NewJob{Type: JobFetchLinkCard, Payload: payload, IdempotencyKey: "link_card:" + statusID, RunAt: runAt}, nil
}

// RegisterProjectors registers the projector of status_link_cards (ADR-0062 §1, §6): the URL
// chosen from the current revision of each status that is not deleted. When the card of the URL
// is missing or stale, it enqueues JobFetchLinkCard, delayed for a remote status. Register it
// after RegisterProjectors, which moves the heads. A post of the board of an event, which never
// leaves its event, has no card: no fetch tells a remote server of its link (ADR-0161 §17).
func (l *LinkCards) RegisterProjectors(r *uow.Projectors) {
	r.Register(EventStatusCreated, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(StatusCreated)
		return l.project(ctx, tx, ev.Status, ev.Revision, true)
	})
	r.Register(EventStatusRevised, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		ev := e.(StatusRevised)
		head, err := l.d.Statuses.Head(ctx, tx, ev.Revision.StatusID)
		switch {
		case errors.Is(err, ErrNotFound):
			return nil // deleted
		case err != nil:
			return err
		case head.RevisionID != ev.Revision.ID:
			return nil // an older revision that arrived late
		}
		return l.project(ctx, tx, ev.Status, ev.Revision, false)
	})
	r.Register(EventStatusDeleted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return l.d.Repository.DeleteStatusLinkCard(ctx, tx, e.(StatusDeleted).Status.ID)
	})
	r.Register(EventStatusesDeleted, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		return l.d.Repository.DeleteStatusLinkCardsOf(ctx, tx, deletedIDs(e.(StatusesDeleted).Deletions))
	})
}

// RebuildStatusLinkCards empties status_link_cards and derives it again, in one transaction of u,
// as the projectors left it: the URL chosen from the current revision of each status that is not
// deleted and is no board post. It enqueues no fetch; the cards stay as they are.
func (l *LinkCards) RebuildStatusLinkCards(ctx context.Context, u uow.UnitOfWork) error {
	err := u.Tx(ctx, func(tx uow.Tx) error {
		if err := l.d.Repository.DeleteAllStatusLinkCards(ctx, tx); err != nil {
			return err
		}
		posts, err := l.d.Statuses.ListCurrentPosts(ctx, tx)
		if err != nil {
			return err
		}
		boardIDs, err := l.d.Statuses.ListBoardStatusIDs(ctx, tx)
		if err != nil {
			return err
		}
		for _, p := range posts {
			if _, board := slices.BinarySearch(boardIDs, p.Status.ID); board {
				continue
			}
			u := LinkCardURL(p.Revision, l.d.LocalHosts)
			if u == "" {
				continue
			}
			if err := l.d.Repository.UpsertStatusLinkCard(ctx, tx, content.StatusLinkCard{StatusID: p.Status.ID, URL: u}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("rebuild status_link_cards: %w", err)
	}
	return nil
}

// deletedIDs returns the IDs of the statuses of ds.
func deletedIDs(ds []StatusDeleted) []string {
	ids := make([]string, len(ds))
	for i, d := range ds {
		ids[i] = d.Status.ID
	}
	return ids
}

// project makes the card of st the URL chosen from its current revision rev; created says st is
// new, and has no card to take away.
func (l *LinkCards) project(ctx context.Context, tx uow.Tx, st content.Status, rev content.Revision, created bool) error {
	u := LinkCardURL(rev, l.d.LocalHosts)
	if u == "" {
		if created {
			return nil
		}
		return l.d.Repository.DeleteStatusLinkCard(ctx, tx, st.ID)
	}
	if err := l.d.Repository.UpsertStatusLinkCard(ctx, tx, content.StatusLinkCard{StatusID: st.ID, URL: u}); err != nil {
		return err
	}
	switch c, err := l.d.Repository.FindLinkCardTx(ctx, tx, u); {
	case err == nil && !c.Stale(l.d.Clock.Now()):
		return nil
	case err != nil && !errors.Is(err, ErrNotFound):
		return err
	}
	var runAt time.Time
	if !st.IsLocal {
		runAt = l.d.Clock.Now().Add(l.d.RemoteDelay())
	}
	job, err := fetchLinkCardJob(st.ID, runAt)
	if err != nil {
		return err
	}
	return l.d.Outbox.EnqueueTx(ctx, tx, job)
}

// LinkCardFetchAttempts is the number of runs of a JobFetchLinkCard job whose robots.txt or image
// cannot be fetched. After the last the job ends without the card or its image, instead of becoming
// a dead job: the site does not let them be fetched now, and nothing here is broken. A failure of the
// stores and the wait for another job's lock are retried by the default policy.
const LinkCardFetchAttempts = 3

// RegisterJobs registers the fetch and the cleanup of the link cards on reg, and the daily
// schedule of the cleanup on sched.
func (l *LinkCards) RegisterJobs(reg *queue.JobHandlerRegistry, sched *queue.Scheduler) {
	reg.Register(JobFetchLinkCard, func(ctx context.Context, j queue.Job) queue.Result {
		var p fetchLinkCardPayload
		if err := json.Unmarshal(j.Payload, &p); err != nil || p.StatusID == "" {
			return queue.Fail(fmt.Errorf("link card payload: %q", j.Payload))
		}
		retry, err := l.Fetch(ctx, p.StatusID)
		var postponed *LinkCardPostponed
		var image *LinkCardImageRetry
		switch {
		case errors.As(err, &postponed):
			return queue.Postpone(postponed.After)
		case errors.Is(err, ErrLinkCardRetryLater) && j.Attempt >= LinkCardFetchAttempts:
			l.d.Logger.InfoContext(ctx, "no link card: robots.txt cannot be read", slog.String("status_id", p.StatusID),
				slog.Int("attempts", j.Attempt), slog.Any("error", err))
			return queue.Done()
		case errors.Is(err, ErrLinkCardRetryLater):
			return queue.RetryRemote(LinkCardRobotsUnreachableTTL, err)
		case errors.As(err, &image) && j.Attempt >= LinkCardFetchAttempts:
			l.d.Logger.InfoContext(ctx, "link card without its image", slog.String("status_id", p.StatusID),
				slog.Int("attempts", j.Attempt), slog.Any("error", err))
			return queue.Done()
		case errors.As(err, &image):
			return queue.RetryRemote(image.After, err)
		case err != nil:
			return queue.Retry(0, err)
		case retry:
			return queue.Retry(LinkCardLockTTL, nil)
		}
		return queue.Done()
	})
	reg.RegisterWithPolicy(JobRefetchLinkCard, l.handleRefetch, queue.RetryPolicy{MaxAttempts: LinkCardRefetchAttempts})
	reg.Register(JobCleanupLinkCards, func(ctx context.Context, _ queue.Job) queue.Result {
		if _, err := l.Cleanup(ctx); err != nil {
			return queue.Retry(0, err)
		}
		return queue.Done()
	})
	sched.Add(queue.Schedule{Name: JobCleanupLinkCards, Every: LinkCardCleanupInterval, Job: queue.NewJob{Type: JobCleanupLinkCards}})
}

func (l *LinkCards) enabled(ctx context.Context) (bool, error) {
	if l.d.Enabled == nil {
		return true, nil
	}
	return l.d.Enabled(ctx)
}

// linkCardKey is the key of a URL in the failure memory and the lock, and in that of the media proxy.
func linkCardKey(u string) string {
	sum := sha256.Sum256([]byte(u))
	return hex.EncodeToString(sum[:])
}

// LinkCardImageRetryDelays are the waits before the retries of an image that could not be fetched for
// a passing reason: a connection that failed, a timeout, or an answer of 5xx other than the 503,
// which pauses its host. After the last, the card stays without its image until its refetch.
var LinkCardImageRetryDelays = []time.Duration{time.Minute, 10 * time.Minute}

// LinkCardImageRetry reports a card that was published without its image, whose job fetches the image
// alone After later. It wraps why the image could not be fetched.
type LinkCardImageRetry struct {
	After time.Duration
	Err   error
}

func (r *LinkCardImageRetry) Error() string {
	return fmt.Sprintf("content: link card published without its image: %v", r.Err)
}

func (r *LinkCardImageRetry) Unwrap() error { return r.Err }

// errLinkCardImagePassing reports an image that could not be fetched for a passing reason.
var errLinkCardImagePassing = errors.New("content: link card image cannot be fetched now")

// errLinkCardUnusable reports a page that makes no card or cannot be fetched; the URL is
// remembered as failed.
var errLinkCardUnusable = errors.New("content: no link card")

// linkCardUnusableError is the errLinkCardUnusable of a page that was asked for, with why it makes
// no card. Status is that of the answer for LinkCardRefetchHTTPStatus.
type linkCardUnusableError struct {
	Failure LinkCardRefetchFailure
	Status  int
	Err     error
}

func (e *linkCardUnusableError) Error() string {
	return errLinkCardUnusable.Error() + ": " + e.Err.Error()
}

func (e *linkCardUnusableError) Unwrap() []error { return []error{errLinkCardUnusable, e.Err} }

// errLinkCardRefused reports a page, or a redirect, on a host that nothing is fetched from. It is not
// remembered, so that the URL can be fetched as soon as the rule is gone.
var errLinkCardRefused = errors.New("content: link card host refused")

// linkCardRefusedError is the errLinkCardRefused of URL, the hop whose host is refused.
type linkCardRefusedError struct{ URL string }

func (e *linkCardRefusedError) Error() string { return errLinkCardRefused.Error() + ": " + e.URL }

func (e *linkCardRefusedError) Unwrap() error { return errLinkCardRefused }

// errLinkCardLocked reports a URL that another job is fetching.
var errLinkCardLocked = errors.New("content: link card is being fetched")

// fetchRefused reports whether nothing is fetched from a host and its cards are hidden: it is
// suspended, or a rule of the crawler stops fetching from it.
func (l *LinkCards) fetchRefused(ctx context.Context, host string) (bool, error) {
	if suspended, err := l.d.Domains.FederationSuspended(ctx, host); err != nil || suspended {
		return suspended, err
	}
	return l.d.Domains.FetchStopped(ctx, host)
}

// imageRefused reports whether no image is fetched from a host and the cards that touch it have
// no image: its media are rejected, or a rule of the crawler stops fetching images from it.
func (l *LinkCards) imageRefused(ctx context.Context, host string) (bool, error) {
	if rejected, err := l.d.Domains.RejectsMedia(ctx, host); err != nil || rejected {
		return rejected, err
	}
	return l.d.Domains.ImagesStopped(ctx, host)
}

// checkHostRefused ends a fetch at a host that refused reports, with an error wrapping
// errLinkCardRefused.
func checkHostRefused(ctx context.Context, url string, refused func(ctx context.Context, host string) (bool, error)) error {
	switch stop, err := refused(ctx, content.LinkHost(url)); {
	case err != nil:
		return err
	case stop:
		return &linkCardRefusedError{URL: url}
	}
	return nil
}

// checkRedirectHost returns the HTTPRequest.CheckRedirect that ends a fetch at a redirect to a
// host that refused reports, with an error wrapping errLinkCardRefused, and takes the hop's host
// into hold, with the error of enter.
func (l *LinkCards) checkRedirectHost(hold *linkCardHostHold, refused func(ctx context.Context, host string) (bool, error)) func(ctx context.Context, url string) error {
	return func(ctx context.Context, url string) error {
		if err := checkHostRefused(ctx, url, refused); err != nil {
			return err
		}
		return hold.enter(ctx, content.LinkHost(url))
	}
}

// checkRedirect is checkRedirectHost for the fetches of a page and an image, which also stop at
// a redirect to a URL that its origin's robots.txt refuses, before requesting it, with the error
// of checkRobots. The last hop is the final URL, so no response comes from a refused URL.
func (l *LinkCards) checkRedirect(hold *linkCardHostHold, refused func(ctx context.Context, host string) (bool, error)) func(ctx context.Context, url string) error {
	return func(ctx context.Context, url string) error {
		if err := checkHostRefused(ctx, url, refused); err != nil {
			return err
		}
		if err := l.checkRobots(ctx, hold, url); err != nil {
			return err
		}
		return hold.enter(ctx, content.LinkHost(url))
	}
}

// Fetch fetches the card of the URL that a status links, unless the card is fresh, the URL
// failed within LinkCardFailureTTL, its host is suspended or a rule of the crawler stops fetching
// from it, or link cards are disabled. A fetch skipped for its host writes no failure memory, so
// that the next status that links the URL gets a card as soon as the action or the rule is gone.
// A robots.txt that cannot be read fails with an error wrapping ErrLinkCardRetryLater and leaves
// everything as it is. A URL that robots.txt refuses is remembered as a failure, and loses the card it has when the
// file says so, but not when the file only could not be read (ADR-0062 §12).
// A fetch that a host's limits hold back, or that the host answered with a 429 or a 503, fails with
// a *LinkCardPostponed and leaves everything as it is, except that a card that waits for its image
// keeps the page already read (linkCardPending).
// A card whose image could not be fetched for a passing reason is recorded without it, and fails with
// a *LinkCardImageRetry while LinkCardImageRetryDelays last; the job of the same status then fetches
// the image alone.
// It reports retry when another job is fetching the URL. Failures of the page are remembered and
// are not errors; any other error is a failure of the stores.
// A fetch that records the card, finds it fresh (another status's fetch recorded it since this
// one was enqueued), or removes it as robots.txt says, tells Changed of the status.
func (l *LinkCards) Fetch(ctx context.Context, statusID string) (retry bool, err error) {
	if on, err := l.enabled(ctx); err != nil || !on {
		return false, err
	}
	u, err := l.d.Repository.StatusLinkCardURL(ctx, statusID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	published := false // a fresh card that waits for its image
	switch c, err := l.d.Repository.FindLinkCard(ctx, u); {
	case err == nil && !c.Stale(l.d.Clock.Now()):
		if c.ImageMediaID == "" {
			page, kept, err := l.keptPage(ctx, u)
			if err != nil {
				return false, err
			}
			published = kept && page.ImageStatusID == statusID
		}
		if !published {
			l.changed(ctx, statusID)
			return false, nil
		}
	case err != nil && !errors.Is(err, ErrNotFound):
		return false, err
	}
	key := linkCardKey(u)
	switch failure, err := l.d.KV.Get(ctx, LinkCardFailureNamespace, key); {
	case err == nil:
		// With robots.txt ignored, what it refused before is no reason to wait.
		kind, host, named := strings.Cut(string(failure), ":")
		if kind != linkCardFailedRobots {
			return false, nil
		}
		if !named {
			host = content.LinkHost(u)
		}
		if ignore, err := l.ignoresRobots(ctx, host); err != nil || !ignore {
			return false, err
		}
	case !errors.Is(err, kernel.ErrKeyNotFound):
		return false, fmt.Errorf("read link card failure memory: %w", err)
	}
	err = l.fetchURL(ctx, u, linkCardFetch{
		statusID: statusID, published: published, changed: func(ctx context.Context) { l.changed(ctx, statusID) },
	})
	switch {
	case errors.Is(err, ErrLinkCardRetryLater):
		return false, err
	case errors.Is(err, errLinkCardLocked):
		return true, nil
	case errors.Is(err, errLinkCardRefused), errors.Is(err, errLinkCardUnusable):
		return false, nil
	}
	return false, err
}

// linkCardFetch is what a fetch of a URL is for.
type linkCardFetch struct {
	// statusID is the status whose job fetches the image again when it fails for a passing reason.
	statusID string
	// published says that the card is shown and that only its image is asked for.
	published bool
	// prepare, when not nil, runs once no other job fetches the URL; its error ends the fetch.
	prepare func(ctx context.Context) error
	// changed tells the streams that the card was recorded or removed.
	changed func(ctx context.Context)
}

// fetchURL fetches the card of u and records it, whatever the card and the failure memory hold, for
// Fetch, which looks at them first, and for a refetch. It fails with errLinkCardRefused for a host that
// nothing is fetched from, errLinkCardLocked while another job fetches u, errLinkCardUnusable for
// a page that makes no card, which it remembers, and the *LinkCardPostponed, the
// ErrLinkCardRetryLater, and the *LinkCardImageRetry of Fetch. Any other error is a failure of the
// stores or the end of ctx.
func (l *LinkCards) fetchURL(ctx context.Context, u string, f linkCardFetch) error {
	if err := checkHostRefused(ctx, u, l.fetchRefused); err != nil {
		return err
	}
	key := linkCardKey(u)
	n, err := l.d.KV.IncrBy(ctx, LinkCardLockNamespace, key, 1, LinkCardLockTTL)
	if err != nil {
		return fmt.Errorf("lock link card: %w", err)
	}
	if n > 1 {
		return errLinkCardLocked
	}
	defer func() {
		if derr := l.d.KV.Delete(context.WithoutCancel(ctx), LinkCardLockNamespace, key); derr != nil {
			l.d.Logger.WarnContext(ctx, "unlock link card", slog.String("url", u), slog.Any("error", derr))
		}
	}()
	if f.prepare != nil {
		if err := f.prepare(ctx); err != nil {
			return err
		}
	}
	card, imageRetry, err := l.fetchCard(ctx, u, f.statusID)
	var postponed *LinkCardPostponed
	if errors.As(err, &postponed) {
		l.d.Logger.DebugContext(ctx, "link card fetch postponed", slog.String("url", u), slog.String("host", postponed.Host), slog.Duration("after", postponed.After))
		return err
	}
	if errors.Is(err, errLinkCardRefused) {
		l.d.Logger.DebugContext(ctx, "link card redirected to a refused host", slog.String("url", u), slog.Any("error", err))
		return err
	}
	if errors.Is(err, errLinkCardUnusable) {
		l.d.Logger.DebugContext(ctx, "no link card", slog.String("url", u), slog.Any("error", err))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, errRobotsAssumed) {
			return fmt.Errorf("%w: %s: %w", ErrLinkCardRetryLater, u, err)
		}
		failure := linkCardFailed
		var disallowed *robotsDisallowedError
		if errors.As(err, &disallowed) {
			failure = linkCardFailedRobots + ":" + content.LinkHost(disallowed.URL)
			if err := l.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return l.d.Repository.DeleteLinkCard(ctx, tx, u) }); err != nil {
				return err
			}
			f.changed(ctx)
		}
		if err := l.d.KV.Set(ctx, LinkCardFailureNamespace, key, []byte(failure), LinkCardFailureTTL); err != nil {
			return fmt.Errorf("write link card failure memory: %w", err)
		}
		return err
	}
	if err != nil {
		return err
	}
	if !f.published || card.ImageMediaID != "" {
		if err := l.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return l.d.Repository.UpsertLinkCard(ctx, tx, card) }); err != nil {
			return err
		}
		f.changed(ctx)
	}
	if imageRetry != nil {
		return imageRetry
	}
	return nil
}

// changed tells Changed of the status statusID, unless it is gone; a failed read tells nothing,
// as the streams are best effort.
func (l *LinkCards) changed(ctx context.Context, statusID string) {
	if l.d.Changed == nil {
		return
	}
	st, err := l.d.Statuses.FindLiveStatus(ctx, statusID)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			l.d.Logger.WarnContext(ctx, "read the status of a link card", slog.String("status_id", statusID), slog.Any("error", err))
		}
		return
	}
	l.d.Changed(RefOf(st))
}

// fetchCard returns the card of u: it reads the page, or the page that a waiting fetch kept, asks for
// the oEmbed answer that fills what the page lacks, and fetches the image. A page that makes no card
// fails with errLinkCardUnusable, and a URL that robots.txt refuses with the error of checkRobots,
// which wraps it. A fetch postponed after the page keeps it, so that the job does not request it
// again. The *LinkCardImageRetry is that of a card to publish without its image, whose page is kept
// for the job of statusID.
func (l *LinkCards) fetchCard(ctx context.Context, u, statusID string) (content.LinkCard, *LinkCardImageRetry, error) {
	fail := func(err error) (content.LinkCard, *LinkCardImageRetry, error) { return content.LinkCard{}, nil, err }
	page, kept, err := l.keptPage(ctx, u)
	if err != nil {
		return fail(err)
	}
	if !kept {
		if page, err = l.fetchPage(ctx, u); err != nil {
			return fail(err)
		}
	}
	var postponed *LinkCardPostponed
	if page.OEmbed != "" {
		if err := l.fillFromOEmbed(ctx, &page); err != nil {
			if errors.As(err, &postponed) {
				l.keepPage(ctx, u, page)
			}
			return fail(err)
		}
	}
	if page.Card.Title == "" {
		if kept {
			l.dropPage(ctx, u)
		}
		return fail(&linkCardUnusableError{
			Failure: cmp.Or(page.FailureReason, LinkCardRefetchNoTitle), Status: page.FailureStatus,
			Err: fmt.Errorf("no title from oEmbed either: %s", page.Failure),
		})
	}
	card := page.Card
	var retry *LinkCardImageRetry
	if page.ImageURL != "" {
		hosts := uniqueHosts(u, page.FinalURL, card.CardURL, page.ImageURL)
		card.ImageMediaID, err = l.image(ctx, hosts, page.ImageURL, page.ImageAlt)
		switch {
		case errors.As(err, &postponed):
			l.keepPage(ctx, u, page)
			return fail(err)
		case errors.Is(err, errLinkCardImagePassing):
			if page.ImageRetries < len(LinkCardImageRetryDelays) {
				retry = &LinkCardImageRetry{After: LinkCardImageRetryDelays[page.ImageRetries], Err: err}
			} else {
				l.d.Logger.InfoContext(ctx, "link card without its image", slog.String("status_id", statusID),
					slog.Int("attempts", page.ImageRetries+1), slog.Any("error", err))
			}
		case err != nil:
			return fail(err)
		}
	}
	if page.Creator != "" && l.d.Creators != nil {
		cctx, cancel := context.WithTimeout(ctx, LinkCardCreatorTimeout)
		id, err := l.d.Creators.VerifyCreator(cctx, page.Creator, content.LinkHost(card.CardURL))
		cancel()
		if err != nil {
			l.d.Logger.WarnContext(ctx, "verify link card creator", slog.String("url", u), slog.Any("error", err))
		}
		card.CreatorAccountID = id
	}
	switch {
	case retry != nil:
		page.Card, page.Creator, page.ImageStatusID = card, "", statusID
		page.ImageRetries++
		l.keepPage(ctx, u, page)
	case kept:
		l.dropPage(ctx, u)
	}
	return card, retry, nil
}

// fetchPage requests the page of u, with its robots.txt when that is not kept, as one fetch of its
// hosts, and returns what the card takes from it, with the oEmbed answer to ask for when it lacks a
// title or an image. A page that fails comes without an error when an oEmbed answer may still make its
// card, unless a refused destination, a rule, robots.txt, or the limits of a host stopped it.
func (l *LinkCards) fetchPage(ctx context.Context, u string) (linkCardPending, error) {
	hold := l.newHostHold()
	defer hold.leave(ctx)
	if err := l.checkRobots(ctx, hold, u); err != nil {
		return linkCardPending{}, err
	}
	if err := hold.enter(ctx, content.LinkHost(u)); err != nil {
		return linkCardPending{}, err
	}
	var stopped error
	resp, err := l.d.HTTP.Do(ctx, &kernel.HTTPRequest{
		URL: u, Purpose: kernel.HTTPPurposeHTML, Agent: kernel.HTTPAgentLinkCard, Header: l.fetchHeader(ctx, "text/html, application/xhtml+xml"),
		CheckRedirect: recordStop(&stopped, l.checkRedirect(hold, l.fetchRefused)),
	})
	var postponed *LinkCardPostponed
	if errors.Is(err, errLinkCardRefused) || errors.As(err, &postponed) {
		return linkCardPending{}, err
	}
	if err != nil {
		failure := &linkCardUnusableError{Failure: LinkCardRefetchUnreachable, Err: fmt.Errorf("fetch %s: %w", u, err)}
		if stopped != nil || ctx.Err() != nil || errors.Is(err, kernel.ErrForbiddenDestination) || errors.Is(err, kernel.ErrInvalidHTTPRequest) {
			return linkCardPending{}, failure
		}
		return l.pendingPage(u, u, parsedPage{}, failure)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := hold.throttled(ctx, u, resp); err != nil {
		return linkCardPending{}, err
	}
	ct := resp.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(ct)
	if resp.StatusCode != http.StatusOK || (mt != "text/html" && mt != "application/xhtml+xml") {
		failure := &linkCardUnusableError{Failure: LinkCardRefetchUnreadable, Err: fmt.Errorf("%s answered %d %q", u, resp.StatusCode, ct)}
		if hostPauseStatus(resp.StatusCode) {
			failure.Failure = LinkCardRefetchHeldBack
			return linkCardPending{}, failure
		}
		if resp.StatusCode != http.StatusOK {
			failure.Failure, failure.Status = LinkCardRefetchHTTPStatus, resp.StatusCode
		}
		var page parsedPage
		page.applyRobots(resp.Header.Values("X-Robots-Tag"))
		return l.pendingPage(u, resp.URL, page, failure)
	}
	page, err := parsePage(resp.Body, ct, resp.URL)
	var failure *linkCardUnusableError
	switch {
	case errors.Is(err, ErrNoLinkCard):
		failure = &linkCardUnusableError{Failure: LinkCardRefetchNoTitle, Err: err}
	case err != nil:
		failure = &linkCardUnusableError{Failure: LinkCardRefetchUnreadable, Err: err}
	}
	page.applyRobots(resp.Header.Values("X-Robots-Tag"))
	if page.oembed == "" {
		page.oembed = oembedFromLinkHeader(resp.Header.Values("Link"), resp.URL)
	}
	return l.pendingPage(u, resp.URL, page, failure)
}

// pendingPage returns what the card of u takes from page, read at finalURL, with the oEmbed answer to
// ask for: the one that the page names, or that of the bundled registry. failure is why the page makes
// no card, nil when it does; it is returned when there is no answer to ask for.
func (l *LinkCards) pendingPage(u, finalURL string, page parsedPage, failure *linkCardUnusableError) (linkCardPending, error) {
	out := linkCardPending{
		Card: content.LinkCard{
			URL: u, CardURL: page.URL, Title: page.Title, Description: page.Description, SiteName: page.SiteName,
			AuthorName: page.AuthorName, PublishedAt: page.PublishedAt, Language: page.Language, FetchedAt: l.d.Clock.Now(),
		},
		FinalURL: finalURL, ImageURL: page.ImageURL, ImageAlt: page.ImageAlt, Creator: page.Creator,
		WeakTitle: page.weakTitle, WeakSiteName: page.weakSiteName, NoImage: page.noImage, NoSnippet: page.noSnippet,
	}
	if out.Card.CardURL == "" {
		out.Card.CardURL = finalURL
	}
	if out.Card.SiteName == "" {
		out.Card.SiteName, out.WeakSiteName = clip(content.LinkHost(finalURL), content.MaxLinkCardSiteName), true
	}
	if failure != nil {
		out.WeakTitle, out.Failure, out.FailureReason, out.FailureStatus = true, failure.Error(), failure.Failure, failure.Status
	}
	if out.WeakTitle || (out.ImageURL == "" && !out.NoImage) {
		out.OEmbed = page.oembed
		if out.OEmbed == "" {
			out.OEmbed, _ = content.OEmbedRequestURL(u, finalURL)
		}
	}
	if out.OEmbed == "" && failure != nil {
		return linkCardPending{}, failure
	}
	return out, nil
}

// fetchHeader returns the headers of a fetch that accepts accept, in the instance's language.
func (l *LinkCards) fetchHeader(ctx context.Context, accept string) http.Header {
	header := http.Header{"Accept": {accept}}
	if l.d.Language != nil {
		if lang, err := l.d.Language(ctx); err == nil && lang != "" {
			header.Set("Accept-Language", lang)
		}
	}
	return header
}

// recordStop returns check, a HTTPRequest.CheckRedirect, which also records in stopped the error that
// it ended the request with, to tell it from a failure of the network.
func recordStop(stopped *error, check func(ctx context.Context, url string) error) func(ctx context.Context, url string) error {
	return func(ctx context.Context, url string) error {
		err := check(ctx, url)
		if err != nil {
			*stopped = err
		}
		return err
	}
}

// image returns the media file of the image at imageURL of a card that touches hosts: the one
// recorded for the URL before, or the image fetched once, checked, and recorded with its size
// and blurhash. It returns "" when no image is fetched from one of the hosts, robots.txt refuses
// its URL, or the image cannot be used, so that the card has no image (ADR-0062 §3, §7, ADR-0062 §12).
// A fetch that the limits of a host hold back fails with a *LinkCardPostponed, and one that failed
// for a passing reason with errLinkCardImagePassing.
func (l *LinkCards) image(ctx context.Context, hosts []string, imageURL, alt string) (string, error) {
	for _, host := range hosts {
		if refused, err := l.imageRefused(ctx, host); err != nil || refused {
			return "", err
		}
	}
	hold := l.newHostHold()
	defer hold.leave(ctx)
	unreadable := false
	switch err := l.checkRobots(ctx, hold, imageURL); {
	case errors.Is(err, errRobotsDisallowed), errors.Is(err, errRobotsForbidden):
		return "", nil
	case errors.Is(err, errRobotsAssumed):
		// A file that cannot be read now takes no image away: one recorded earlier was allowed.
		// It only keeps a new one from being requested.
		unreadable = true
	case err != nil:
		return "", err
	}
	var existing content.LinkCardMedia
	err := l.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		var err error
		existing, err = l.d.Repository.LinkCardMediaByURL(ctx, tx, imageURL)
		return err
	})
	switch {
	case err == nil:
		return existing.MediaID, nil
	case !errors.Is(err, ErrNotFound):
		return "", err
	}
	if unreadable {
		return "", nil
	}
	m, ok, err := l.probeImage(ctx, hold, imageURL)
	if err != nil || !ok {
		return "", err
	}
	m.MediaID, m.Description = l.d.IDs.NewID(), alt
	err = l.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		inserted, err := l.d.Repository.InsertLinkCardMedia(ctx, tx, m, l.d.Clock.Now())
		if err != nil || inserted {
			return err
		}
		// Another job recorded the same URL meanwhile: use its file.
		existing, err = l.d.Repository.LinkCardMediaByURL(ctx, tx, imageURL)
		m.MediaID = existing.MediaID
		return err
	})
	if err != nil {
		return "", err
	}
	return m.MediaID, nil
}

// probeImage fetches an image, checks its format against the allow list of ADR-0019 §8 (SVG
// and anything else is refused) and its size against the limits, and reads its size and
// blurhash. It reports false for an image that cannot be used. The only errors are a
// *LinkCardPostponed, errLinkCardImagePassing, a failure of the stores, and the end of ctx.
func (l *LinkCards) probeImage(ctx context.Context, hold *linkCardHostHold, imageURL string) (content.LinkCardMedia, bool, error) {
	fail := func(why string, err error) (content.LinkCardMedia, bool, error) {
		l.d.Logger.DebugContext(ctx, "link card image not used", slog.String("url", imageURL), slog.String("why", why), slog.Any("error", err))
		return content.LinkCardMedia{}, false, nil
	}
	passing := func(why error) (content.LinkCardMedia, bool, error) {
		if ctx.Err() != nil {
			return content.LinkCardMedia{}, false, ctx.Err()
		}
		return content.LinkCardMedia{}, false, fmt.Errorf("%w: %s: %w", errLinkCardImagePassing, imageURL, why)
	}
	if err := hold.enter(ctx, content.LinkHost(imageURL)); err != nil {
		return content.LinkCardMedia{}, false, err
	}
	var stopped error
	resp, err := l.d.HTTP.Do(ctx, &kernel.HTTPRequest{
		URL: imageURL, Purpose: kernel.HTTPPurposeImage, Agent: kernel.HTTPAgentLinkCard, Header: http.Header{"Accept": {"image/*"}},
		CheckRedirect: recordStop(&stopped, l.checkRedirect(hold, l.imageRefused)),
	})
	var postponed *LinkCardPostponed
	if errors.As(err, &postponed) {
		return content.LinkCardMedia{}, false, err
	}
	switch {
	case err == nil:
	case stopped != nil, errors.Is(err, kernel.ErrForbiddenDestination), errors.Is(err, kernel.ErrTooManyRedirects),
		errors.Is(err, kernel.ErrResponseTooLarge), errors.Is(err, kernel.ErrInvalidHTTPRequest):
		return fail("fetch", err)
	default:
		return passing(err)
	}
	if err := hold.throttled(ctx, imageURL, resp); err != nil {
		_ = resp.Body.Close()
		return content.LinkCardMedia{}, false, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		// A host that answered 503 as often as it may has had its retries.
		if resp.StatusCode >= http.StatusInternalServerError && !hostPauseStatus(resp.StatusCode) {
			return passing(fmt.Errorf("status %d", resp.StatusCode))
		}
		return fail(fmt.Sprintf("status %d", resp.StatusCode), nil)
	}
	data, err := resp.ReadAll()
	hold.leave(ctx) // the request is over: what follows takes no part of the host's turn
	if errors.Is(err, kernel.ErrResponseTooLarge) {
		return fail("read", err)
	}
	if err != nil {
		return passing(err)
	}
	contentType, kind := content.SniffRemoteMedia(data[:min(len(data), content.SniffHeadLength)])
	if kind != content.MediaTypeImage || media.Sniff(data) == "" {
		return fail("format "+contentType, nil)
	}
	out, err := l.d.Processor.Process(ctx, bytes.Clone(data), media.Limits{}, media.Sizes{}, media.Request{Purpose: media.PurposeAttachment})
	if err != nil {
		return fail("process", err)
	}
	return content.LinkCardMedia{
		RemoteURL: imageURL, ContentType: contentType, Width: out.Width, Height: out.Height, Blurhash: out.Blurhash,
	}, true, nil
}

// CleanupResult counts what one Cleanup deleted.
type CleanupResult struct {
	Cards, Images int
}

// Cleanup deletes the cards that no status refers to and that were fetched
// content.LinkCardRefetchAfter ago, then the images that no card uses (ADR-0062 §6, FR-803),
// in short transactions.
func (l *LinkCards) Cleanup(ctx context.Context) (CleanupResult, error) {
	var res CleanupResult
	before := l.d.Clock.Now().Add(-content.LinkCardRefetchAfter)
	for {
		cards, err := l.d.Repository.ListUnreferencedLinkCards(ctx, before, linkCardCleanupBatch)
		if err != nil {
			return res, err
		}
		for _, c := range cards {
			var deleted bool
			if err := l.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
				var err error
				deleted, err = l.d.Repository.DeleteUnreferencedLinkCard(ctx, tx, c.URL, c.FetchedAt)
				return err
			}); err != nil {
				return res, err
			}
			if deleted {
				res.Cards++
			}
		}
		if len(cards) < linkCardCleanupBatch {
			break
		}
	}
	for {
		ids, err := l.d.Repository.ListUnreferencedLinkCardMedia(ctx, linkCardCleanupBatch)
		if err != nil {
			return res, err
		}
		for _, id := range ids {
			var deleted bool
			if err := l.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
				var err error
				deleted, err = l.d.Repository.DeleteUnreferencedLinkCardMedia(ctx, tx, id)
				return err
			}); err != nil {
				return res, err
			}
			if deleted {
				res.Images++
			}
		}
		if len(ids) < linkCardCleanupBatch {
			break
		}
	}
	return res, nil
}

// LinkCardView is the card of a status as clients show it (ADR-0062 §8).
type LinkCardView struct {
	Card content.LinkCard
	// Image is the image through the media proxy, nil for none.
	Image *LinkCardImage
	// Author is the verified creator's account, nil for none.
	Author *appaccount.Actor
}

// LinkCardImage is the image of a card: the media proxy's small variant.
type LinkCardImage struct {
	URL           string
	Width, Height int
	Blurhash      string
	Description   string
}

// View returns the card that rev, the current revision of st, shows, or nil for none: link
// cards are disabled, the revision has attachments or a poll, the card is not fetched yet, or
// nothing is fetched from the card's host. The image is left out when no image is fetched from
// the card's or the image's host. These apply when reading, so a change of a domain action or a
// rule of the crawler shows on the cards already kept at once, and is undone when it goes.
func (l *LinkCards) View(ctx context.Context, st content.Status, rev content.Revision) (*LinkCardView, error) {
	if len(rev.Attachments) > 0 || rev.Poll != nil {
		return nil, nil
	}
	if on, err := l.enabled(ctx); err != nil || !on {
		return nil, err
	}
	u, err := l.d.Repository.StatusLinkCardURL(ctx, st.ID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return l.viewURL(ctx, u)
}

// viewURL returns the card that the statuses that link u show, as View does, but whatever the
// link_cards setting.
func (l *LinkCards) viewURL(ctx context.Context, u string) (*LinkCardView, error) {
	c, err := l.d.Repository.FindLinkCard(ctx, u)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, host := range uniqueHosts(c.URL, c.CardURL) {
		if refused, err := l.fetchRefused(ctx, host); err != nil || refused {
			return nil, err
		}
	}
	out := &LinkCardView{Card: c}
	if c.ImageMediaID != "" && l.d.Proxy != nil {
		img, err := l.cardImage(ctx, c)
		if err != nil {
			return nil, err
		}
		out.Image = img
	}
	if c.CreatorAccountID != "" && l.d.Accounts != nil {
		a, err := l.d.Accounts.FindByID(ctx, c.CreatorAccountID)
		switch {
		case err == nil:
			out.Author = &a
		case !errors.Is(err, appaccount.ErrNotFound):
			return nil, err
		}
	}
	return out, nil
}

// cardImage returns the image of c through the media proxy, nil when it is missing or no image
// is fetched from one of its hosts.
func (l *LinkCards) cardImage(ctx context.Context, c content.LinkCard) (*LinkCardImage, error) {
	m, err := l.d.Repository.FindLinkCardMedia(ctx, c.ImageMediaID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, host := range uniqueHosts(c.URL, c.CardURL, m.RemoteURL) {
		if refused, err := l.imageRefused(ctx, host); err != nil || refused {
			return nil, err
		}
	}
	return &LinkCardImage{
		URL: l.d.Proxy.URL(m.MediaID, ProxySmall), Width: m.Width, Height: m.Height, Blurhash: m.Blurhash,
		Description: m.Description,
	}, nil
}

// uniqueHosts returns the distinct hosts of urls.
func uniqueHosts(urls ...string) []string {
	var out []string
	for _, u := range urls {
		if h := content.LinkHost(u); h != "" && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}
