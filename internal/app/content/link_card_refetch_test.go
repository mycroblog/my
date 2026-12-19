// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	domain "github.com/mycroblog/my/internal/domain/content"
)

const refetchAdmin = "user:admin"

// refetchEnv is a robotsCardsEnv whose LinkCards has what a refetch needs besides: a transaction
// that keeps its events, an outbox on a queue in memory, and the statuses whose streams are told.
type refetchEnv struct {
	*robotsCardsEnv
	source  *burstSource
	runner  *queue.PullRunner
	logs    *bytes.Buffer
	mu      sync.Mutex
	off     bool
	queued  int
	events  []content.LinkCardRefetchQueued
	changed []string
}

// refetchTx keeps the events and the jobs of a transaction until it commits.
type refetchTx struct {
	events []uow.Event
	jobs   []queue.NewJob
}

func (tx *refetchTx) Emit(_ context.Context, e uow.Event) error {
	tx.events = append(tx.events, e)
	return nil
}

type refetchUOW struct{ e *refetchEnv }

func (u refetchUOW) Tx(_ context.Context, fn func(uow.Tx) error) error {
	tx := &refetchTx{}
	if err := fn(tx); err != nil {
		return err
	}
	u.e.commit(tx)
	return nil
}

func (u refetchUOW) Read(_ context.Context, fn func(uow.Tx) error) error { return fn(&refetchTx{}) }

func (e *refetchEnv) commit(tx *refetchTx) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, ev := range tx.events {
		if q, ok := ev.(content.LinkCardRefetchQueued); ok {
			e.events = append(e.events, q)
		}
	}
	for _, j := range tx.jobs {
		if j.IdempotencyKey != "" && slices.ContainsFunc(e.source.jobs, func(q *queue.Job) bool { return q.IdempotencyKey == j.IdempotencyKey }) {
			continue
		}
		runAt := j.RunAt
		if runAt.IsZero() {
			runAt = e.clock.Now()
		}
		e.queued++
		e.source.jobs = append(e.source.jobs, &queue.Job{
			ID: fmt.Sprintf("job:%d", e.queued), Type: j.Type, Payload: j.Payload, IdempotencyKey: j.IdempotencyKey, RunAt: runAt,
		})
	}
}

// refetchOutbox records the jobs in their transaction.
type refetchOutbox struct{}

func (refetchOutbox) EnqueueTx(_ context.Context, tx uow.Tx, jobs ...queue.NewJob) error {
	t, ok := tx.(*refetchTx)
	if !ok {
		return errors.New("EnqueueTx outside of a transaction")
	}
	t.jobs = append(t.jobs, jobs...)
	return nil
}

// refetchStatuses knows every status by its ID.
type refetchStatuses struct{ content.Repository }

func (refetchStatuses) FindStatus(_ context.Context, id string) (domain.Status, error) {
	return domain.Status{ID: id}, nil
}

func (refetchStatuses) FindLiveStatus(_ context.Context, id string) (domain.Status, error) {
	return domain.Status{ID: id}, nil
}

func (refetchStatuses) FindStatuses(_ context.Context, ids []string) (map[string]domain.Status, error) {
	out := map[string]domain.Status{}
	for _, id := range ids {
		out[id] = domain.Status{ID: id}
	}
	return out, nil
}

func newRefetchEnv(t *testing.T) *refetchEnv {
	t.Helper()
	e := &refetchEnv{robotsCardsEnv: newRobotsCardsEnv(t), source: &burstSource{}, logs: &bytes.Buffer{}}
	e.domain.suspended = map[string]bool{}
	proxy, err := content.NewMediaProxy(content.ProxyDeps{Keys: [][]byte{[]byte(strings.Repeat("k", 32))}, BaseURL: "https://example.test", Clock: e.clock})
	if err != nil {
		t.Fatal(err)
	}
	// What an operator sees: everything above the debug level.
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	e.cards = content.NewLinkCards(content.LinkCardsDeps{
		UnitOfWork: refetchUOW{e}, Repository: e.repo, Statuses: refetchStatuses{}, Outbox: refetchOutbox{},
		HTTP: e.web, KV: e.kv, Domains: e.domain, Clock: e.clock, Proxy: proxy,
		Logger: logger, Meter: e.meter, Processor: e.images, IDs: &robotsIDs{},
		IgnoreRobotsTxt: func(context.Context) (bool, error) { return e.ignore, nil },
		Enabled:         func(context.Context) (bool, error) { return !e.off, nil },
		Changed: func(st content.StatusRef) {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.changed = append(e.changed, st.ID)
		},
	})
	reg := &queue.JobHandlerRegistry{}
	e.cards.RegisterJobs(reg, queue.NewScheduler(nil, e.clock, logger))
	e.runner = queue.NewPullRunner(e.source, reg, queue.RunnerOptions{Clock: e.clock, Logger: logger, Errors: &reporter{}})
	return e
}

// keep records a card of u that was fetched just now.
func (e *refetchEnv) keep(u string) {
	e.repo.cards[u] = domain.LinkCard{URL: u, CardURL: u, Title: "Kept", FetchedAt: e.clock.Now()}
}

// refetch asks for the refetch of u, which must be accepted and wait.
func (e *refetchEnv) refetch(u string) content.LinkCardRecord {
	e.t.Helper()
	rec, err := e.cards.Refetch(e.t.Context(), u, refetchAdmin)
	if err != nil {
		e.t.Fatalf("Refetch(%s) = %v", u, err)
	}
	if rec.Refetch == nil || rec.Refetch.State != content.LinkCardRefetchWaiting {
		e.t.Fatalf("Refetch(%s) = %+v, want it waiting", u, rec.Refetch)
	}
	return rec
}

// drain runs the jobs that are due.
func (e *refetchEnv) drain() {
	e.t.Helper()
	if _, err := e.runner.Drain(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
}

// finish runs the jobs until none is left, moving the clock to each next one.
func (e *refetchEnv) finish() {
	e.t.Helper()
	for range 1000 {
		e.drain()
		if len(e.source.jobs) == 0 {
			if len(e.source.dead) != 0 {
				e.t.Errorf("%d dead jobs", len(e.source.dead))
			}
			return
		}
		next := slices.MinFunc(e.source.jobs, func(a, b *queue.Job) int { return a.RunAt.Compare(b.RunAt) })
		e.clock.Advance(max(next.RunAt.Sub(e.clock.Now()), 0))
	}
	e.t.Fatal("the jobs do not end")
}

// state returns where the last refetch of u is, nil for none.
func (e *refetchEnv) state(u string) *content.LinkCardRefetch {
	e.t.Helper()
	rec, err := e.cards.LinkCardOf(e.t.Context(), u)
	if err != nil {
		e.t.Fatalf("LinkCardOf(%s) = %v", u, err)
	}
	return rec.Refetch
}

// wantTitle checks the title of the card that is stored of u.
func (e *refetchEnv) wantTitle(u, title string) {
	e.t.Helper()
	if c, ok := e.repo.card(u); !ok || c.Title != title {
		e.t.Errorf("card of %s = %+v, %v; want title %q", u, c, ok, title)
	}
}

func (e *refetchEnv) wantSucceeded(u string) {
	e.t.Helper()
	r := e.state(u)
	if r == nil || r.State != content.LinkCardRefetchSucceeded || r.FinishedAt == nil || r.RetryAt != nil || r.Failure != "" || r.HTTPStatus != 0 {
		e.t.Errorf("refetch = %+v, want it succeeded", r)
	}
}

func (e *refetchEnv) wantFailed(u string, failure content.LinkCardRefetchFailure, status int) {
	e.t.Helper()
	r := e.state(u)
	if r == nil || r.State != content.LinkCardRefetchFailed || r.Failure != failure || r.HTTPStatus != status || r.FinishedAt == nil || r.RetryAt != nil {
		e.t.Errorf("refetch = %+v, want it failed for %s (%d)", r, failure, status)
	}
}

// wantWaitingUntil checks a refetch that was held back until at.
func (e *refetchEnv) wantWaitingUntil(u string, at time.Time) {
	e.t.Helper()
	r := e.state(u)
	if r == nil || r.State != content.LinkCardRefetchWaiting || r.RetryAt == nil || !r.RetryAt.Equal(at) || r.FinishedAt != nil || r.Failure != "" {
		e.t.Fatalf("refetch = %+v, want it waiting until %v", r, at)
	}
}

// TestLinkCardRefetchOfAFreshCard checks a refetch from the request to the new card: a card fetched
// just now is fetched again, and the streams of the posts that link the URL are told.
func TestLinkCardRefetchOfAFreshCard(t *testing.T) {
	t.Parallel()
	e := newRefetchEnv(t)
	e.repo.setLink("s1", robotsPage)
	e.repo.setLink("s2", robotsPage)
	e.repo.setLink("s3", robotsOrigin+"/other")
	e.page(robotsPage, "New", "")
	e.keep(robotsPage)
	asked := e.clock.Now()

	rec := e.refetch(robotsPage)
	if rec.URL != robotsPage || rec.Card == nil || rec.Card.Card.Title != "Kept" || !rec.Refetch.RequestedAt.Equal(asked) || rec.Refetch.FinishedAt != nil || rec.Refetch.RetryAt != nil {
		t.Errorf("record = %+v with refetch %+v", rec, rec.Refetch)
	}
	if len(e.web.hits()) != 0 {
		t.Errorf("requests before the job: %v", e.web.hits())
	}
	if len(e.events) != 1 || e.events[0].URL != robotsPage || e.events[0].ByUserID != refetchAdmin || e.events[0].AuditID == "" || !e.events[0].At.Equal(asked) {
		t.Errorf("events = %+v", e.events)
	}
	if len(e.source.jobs) != 1 || e.source.jobs[0].Type != content.JobRefetchLinkCard {
		t.Fatalf("jobs = %+v", e.source.jobs)
	}

	e.clock.Advance(5 * time.Second)
	e.finish()
	e.wantSucceeded(robotsPage)
	e.wantTitle(robotsPage, "New")
	got, err := e.cards.LinkCardOf(t.Context(), robotsPage)
	if err != nil || got.Card == nil || got.Card.Card.Title != "New" || !got.Refetch.RequestedAt.Equal(asked) || !got.Refetch.FinishedAt.Equal(asked.Add(5*time.Second)) {
		t.Errorf("LinkCardOf = %+v, %v", got, err)
	}
	slices.Sort(e.changed)
	if !slices.Equal(e.changed, []string{"s1", "s2"}) {
		t.Errorf("told the streams of %v, want s1 and s2", e.changed)
	}
	if e.web.count(robotsPage) != 1 {
		t.Errorf("requests = %v", e.web.hits())
	}
}

// TestLinkCardRefetchOfAFailedURL checks a URL that failed within 24 hours: the memory does not stop
// the refetch, and is gone after a success.
func TestLinkCardRefetchOfAFailedURL(t *testing.T) {
	t.Parallel()
	for name, broken := range map[string]func(e *refetchEnv){
		"the page":   func(e *refetchEnv) { e.web.pages[robotsPage] = robotsResponse{status: http.StatusNotFound} },
		"robots.txt": func(e *refetchEnv) { e.robots(robotsOrigin, robotsDisallowAll) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRefetchEnv(t)
			e.page(robotsPage, "Page", "")
			broken(e)
			e.fetch(robotsPage)
			if e.kv.ttl(content.LinkCardFailureNamespace, "") != content.LinkCardFailureTTL {
				t.Fatal("the failure is not remembered")
			}
			// The site is repaired, and the rules kept of its robots.txt are gone.
			e.page(robotsPage, "Back", "")
			e.robots(robotsOrigin, "")
			if err := e.kv.Delete(t.Context(), content.LinkCardRobotsNamespace, robotsOrigin); err != nil {
				t.Fatal(err)
			}
			e.clock.Advance(time.Hour)
			before := e.web.count(robotsPage)
			e.fetch(robotsPage)
			if e.web.count(robotsPage) != before {
				t.Fatal("a normal fetch ignored the memory")
			}
			e.refetch(robotsPage)
			e.finish()
			e.wantSucceeded(robotsPage)
			e.wantTitle(robotsPage, "Back")
			e.wantNoFailureMemory()
		})
	}
}

// TestLinkCardRefetchOfAnUnlinkedURL checks that only the link of a post is accepted, as a post
// writes it, and that any other URL is refused without a request, a job, or an audit entry.
func TestLinkCardRefetchOfAnUnlinkedURL(t *testing.T) {
	t.Parallel()
	const linked = robotsOrigin + "/a?b=1&c=2"
	e := newRefetchEnv(t)
	e.repo.setLink("s", linked)
	e.page(linked, "Page", "")
	e.keep(robotsOrigin + "/card-of-no-post")
	for _, u := range []string{
		robotsOrigin + "/b", robotsOrigin + "/a", robotsOrigin + "/a?c=2&b=1", robotsOrigin + "/a?b=1&c=2&d=3",
		"http://site.example/a?b=1&c=2", robotsOrigin + "/card-of-no-post",
		"https://127.0.0.1/", "ftp://site.example/a", "javascript:alert(1)", "site.example/a", "", "%",
	} {
		if rec, err := e.cards.LinkCardOf(t.Context(), u); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("LinkCardOf(%q) = %+v, %v; want ErrNotFound", u, rec, err)
		}
		if rec, err := e.cards.Refetch(t.Context(), u, refetchAdmin); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("Refetch(%q) = %+v, %v; want ErrNotFound", u, rec, err)
		}
	}
	if len(e.web.hits()) != 0 || len(e.events) != 0 || len(e.source.jobs) != 0 {
		t.Errorf("requests %v, events %v, %d jobs; want none", e.web.hits(), e.events, len(e.source.jobs))
	}
	// The URL is normalized as the links of posts are.
	if rec := e.refetch("HTTPS://SITE.example:443/a?b=1&c=2#top"); rec.URL != linked {
		t.Errorf("URL = %q, want %q", rec.URL, linked)
	}
	e.finish()
	e.wantSucceeded(linked)
}

// TestLinkCardRefetchWhileDisabled checks the setting, which is read before anything about the URL.
func TestLinkCardRefetchWhileDisabled(t *testing.T) {
	t.Parallel()
	e := newRefetchEnv(t)
	e.off = true
	e.repo.setLink("s", robotsPage)
	for _, u := range []string{robotsPage, robotsOrigin + "/of-no-post"} {
		if _, err := e.cards.Refetch(t.Context(), u, refetchAdmin); !errors.Is(err, content.ErrLinkCardsDisabled) {
			t.Errorf("Refetch(%s) = %v, want ErrLinkCardsDisabled", u, err)
		}
	}
	if len(e.events) != 0 || len(e.source.jobs) != 0 {
		t.Errorf("events %v, %d jobs", e.events, len(e.source.jobs))
	}
}

// TestLinkCardRefetchWithNothingToDo checks a refetch that has no reason any more when it runs: it
// requests nothing and ends as internal.
func TestLinkCardRefetchWithNothingToDo(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]struct{ before, after func(e *refetchEnv) }{
		"link cards are off": {func(e *refetchEnv) { e.off = true }, func(e *refetchEnv) { e.off = false }},
		"no post links the URL": {
			func(e *refetchEnv) { e.repo.setLink("s", robotsOrigin+"/b") },
			func(e *refetchEnv) { e.repo.setLink("s", robotsPage) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRefetchEnv(t)
			e.repo.setLink("s", robotsPage)
			e.page(robotsPage, "New", "")
			e.keep(robotsPage)
			e.refetch(robotsPage)
			change.before(e)
			e.finish()
			change.after(e)
			e.wantFailed(robotsPage, content.LinkCardRefetchInternal, 0)
			e.wantTitle(robotsPage, "Kept")
			if len(e.web.hits()) != 0 {
				t.Errorf("requests = %v", e.web.hits())
			}
		})
	}
}

// TestLinkCardRefetchFailures checks the reason of each failure, at the URL and at a redirect, and
// that the card stays except where robots.txt refuses the page.
func TestLinkCardRefetchFailures(t *testing.T) {
	t.Parallel()
	html := func(status int) robotsResponse { return robotsResponse{status: status, contentType: "text/html"} }
	for _, at := range []struct{ name, origin, host, page string }{
		{"the URL", robotsOrigin, "site.example", robotsPage},
		{"a redirect", "https://elsewhere.example", "elsewhere.example", "https://elsewhere.example/page"},
	} {
		answer := func(r robotsResponse) func(e *refetchEnv) {
			return func(e *refetchEnv) { e.web.pages[at.page] = r }
		}
		for _, tc := range []struct {
			name    string
			arrange func(e *refetchEnv)
			want    content.LinkCardRefetchFailure
			status  int
			// requested is whether the page itself is asked; removed whether the card goes.
			requested, removed bool
		}{
			{"a network error", answer(robotsResponse{err: errors.New("connection reset")}), content.LinkCardRefetchUnreachable, 0, true, false},
			{"a timeout", answer(robotsResponse{err: context.DeadlineExceeded}), content.LinkCardRefetchUnreachable, 0, true, false},
			{"a forbidden address", answer(robotsResponse{err: fmt.Errorf("dial: %w", kernel.ErrForbiddenDestination)}), content.LinkCardRefetchUnreachable, 0, true, false},
			{"403", answer(html(http.StatusForbidden)), content.LinkCardRefetchHTTPStatus, 403, true, false},
			{"404", answer(html(http.StatusNotFound)), content.LinkCardRefetchHTTPStatus, 404, true, false},
			{"500", answer(html(http.StatusInternalServerError)), content.LinkCardRefetchHTTPStatus, 500, true, false},
			{"204", answer(html(http.StatusNoContent)), content.LinkCardRefetchHTTPStatus, 204, true, false},
			{"a PDF", answer(robotsResponse{status: 200, contentType: "application/pdf", body: "%PDF"}), content.LinkCardRefetchUnreadable, 0, true, false},
			{"no title", answer(robotsResponse{status: 200, contentType: "text/html", body: "<head></head>"}), content.LinkCardRefetchNoTitle, 0, true, false},
			{"robots.txt", func(e *refetchEnv) { e.robots(at.origin, robotsDisallowAll) }, content.LinkCardRefetchRobotsTxt, 0, false, true},
			{"an unreadable robots.txt", func(e *refetchEnv) {
				e.web.pages[at.origin+"/robots.txt"] = robotsResponse{status: http.StatusInternalServerError}
			}, content.LinkCardRefetchRobotsTxtUnreadable, 0, false, false},
			{"a rule", func(e *refetchEnv) { e.domain.refused[at.host] = true }, content.LinkCardRefetchDomainRule, 0, false, false},
			{"a suspended domain", func(e *refetchEnv) { e.domain.suspended[at.host] = true }, content.LinkCardRefetchDomainSuspended, 0, false, false},
		} {
			t.Run(tc.name+" at "+at.name, func(t *testing.T) {
				t.Parallel()
				e := newRefetchEnv(t)
				e.repo.setLink("s", robotsPage)
				e.keep(robotsPage)
				e.page(at.page, "New", "")
				if at.page != robotsPage {
					e.web.redirects[robotsPage] = at.page
				}
				tc.arrange(e)
				e.refetch(robotsPage)
				e.finish()
				e.wantFailed(robotsPage, tc.want, tc.status)
				if got := e.web.count(at.page) > 0; got != tc.requested {
					t.Errorf("requested the page = %v, want %v", got, tc.requested)
				}
				if !tc.removed {
					e.wantTitle(robotsPage, "Kept")
					return
				}
				if c, ok := e.repo.card(robotsPage); ok {
					t.Errorf("card = %+v, want it removed", c)
				}
				if !slices.Equal(e.changed, []string{"s"}) {
					t.Errorf("told the streams of %v, want s, which lost its card", e.changed)
				}
			})
		}
	}
}

// TestLinkCardRefetchOfAnUnreadableRobotsTxt checks the runs of a refetch whose robots.txt cannot be
// read: it says when it tries again, makes LinkCardRefetchAttempts runs, and succeeds when the file
// is back in time.
func TestLinkCardRefetchOfAnUnreadableRobotsTxt(t *testing.T) {
	t.Parallel()
	for _, back := range []bool{true, false} {
		t.Run(fmt.Sprintf("the file comes back: %v", back), func(t *testing.T) {
			t.Parallel()
			e := newRefetchEnv(t)
			e.repo.setLink("s", robotsPage)
			e.keep(robotsPage)
			e.page(robotsPage, "New", "")
			e.web.pages[robotsFile] = robotsResponse{status: http.StatusInternalServerError}
			e.refetch(robotsPage)
			for range content.LinkCardRefetchAttempts - 1 {
				e.drain()
				e.wantWaitingUntil(robotsPage, e.clock.Now().Add(content.LinkCardRobotsUnreachableTTL))
				e.clock.Advance(content.LinkCardRobotsUnreachableTTL)
			}
			if back {
				e.robots(robotsOrigin, "")
			}
			e.finish()
			if back {
				e.wantSucceeded(robotsPage)
				e.wantTitle(robotsPage, "New")
				return
			}
			e.wantFailed(robotsPage, content.LinkCardRefetchRobotsTxtUnreadable, 0)
			e.wantTitle(robotsPage, "Kept")
			if n := e.web.count(robotsFile); n != content.LinkCardRefetchAttempts {
				t.Errorf("asked robots.txt %d times, want %d", n, content.LinkCardRefetchAttempts)
			}
		})
	}
}

// TestLinkCardRefetchHeldBack checks the limits per host: a refetch that they hold back requests
// nothing, says when it tries again, and then succeeds.
func TestLinkCardRefetchHeldBack(t *testing.T) {
	t.Parallel()
	const moved = hostB + "/moved"
	for _, tc := range []struct {
		name string
		// other is the page that was just fetched from the host of target.
		other, target string
	}{
		{"the interval of the host", hostANext, hostAFirst},
		{"the interval of a redirect's host", hostBPage, moved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newRefetchEnv(t)
			e.page(tc.other, "Other", "")
			e.page(tc.target, "New", "")
			if tc.target != hostAFirst {
				e.web.redirects[hostAFirst] = tc.target
			}
			e.repo.setLink("s", hostAFirst)
			e.keep(hostAFirst)
			if e.try(tc.other) != nil {
				t.Fatal("postponed")
			}
			e.refetch(hostAFirst)
			e.drain()
			e.wantWaitingUntil(hostAFirst, e.clock.Now().Add(content.LinkCardHostInterval))
			if e.web.count(tc.target) != 0 {
				t.Error("requested the page inside the interval")
			}
			// A second request while it is held back is the same refetch.
			e.refetch(hostAFirst)
			if len(e.events) != 1 || len(e.source.jobs) != 1 {
				t.Errorf("%d audit entries and %d jobs, want one of each", len(e.events), len(e.source.jobs))
			}
			e.finish()
			e.wantSucceeded(hostAFirst)
			e.wantTitle(hostAFirst, "New")
		})
	}
	t.Run("a page that answers 429 once", func(t *testing.T) {
		t.Parallel()
		e := newRefetchEnv(t)
		e.repo.setLink("s", hostAFirst)
		e.keep(hostAFirst)
		e.throttle(hostAFirst, http.StatusTooManyRequests, "120")
		e.refetch(hostAFirst)
		e.drain()
		e.wantWaitingUntil(hostAFirst, e.clock.Now().Add(2*time.Minute))
		e.wantTitle(hostAFirst, "Kept")
		e.page(hostAFirst, "New", "")
		e.finish()
		e.wantSucceeded(hostAFirst)
		e.wantTitle(hostAFirst, "New")
	})
}

// TestLinkCardRefetchHeldBackToTheEnd checks a refetch that the limits of the host never let
// through: it fails, and the card stays.
func TestLinkCardRefetchHeldBackToTheEnd(t *testing.T) {
	t.Parallel()
	t.Run("another fetch holds the host", func(t *testing.T) {
		t.Parallel()
		e := newRefetchEnv(t)
		e.repo.setLink("s", hostAFirst)
		e.keep(hostAFirst)
		e.page(hostAFirst, "New", "")
		if err := e.kv.Set(t.Context(), content.LinkCardHostLockNamespace, "a.example", []byte("other"), 100*content.LinkCardRefetchTTL); err != nil {
			t.Fatal(err)
		}
		e.refetch(hostAFirst)
		for at := time.Duration(0); at < content.LinkCardRefetchTTL; at += time.Hour {
			e.drain()
			if r := e.state(hostAFirst); r == nil || r.State != content.LinkCardRefetchWaiting || r.RetryAt == nil || !r.RetryAt.After(e.clock.Now()) {
				t.Fatalf("refetch after %v = %+v, want it waiting with the next try", at, r)
			}
			e.clock.Advance(time.Hour)
		}
		e.finish()
		e.wantFailed(hostAFirst, content.LinkCardRefetchHeldBack, 0)
		e.wantTitle(hostAFirst, "Kept")
		if len(e.web.hits()) != 0 {
			t.Errorf("requests = %v", e.web.hits())
		}
	})
	t.Run("the page always answers 429", func(t *testing.T) {
		t.Parallel()
		e := newRefetchEnv(t)
		e.repo.setLink("s", hostAFirst)
		e.keep(hostAFirst)
		e.throttle(hostAFirst, http.StatusTooManyRequests, "10")
		e.refetch(hostAFirst)
		e.finish()
		e.wantFailed(hostAFirst, content.LinkCardRefetchHeldBack, 0)
		e.wantTitle(hostAFirst, "Kept")
		if got := e.web.count(hostAFirst); got != content.LinkCardThrottleTries {
			t.Errorf("%d requests, want %d", got, content.LinkCardThrottleTries)
		}
	})
}

// TestLinkCardRefetchAskedAgain checks that a refetch that waits takes a second request, one at the
// same time included, and that one after its end is another.
func TestLinkCardRefetchAskedAgain(t *testing.T) {
	t.Parallel()
	e := newRefetchEnv(t)
	e.repo.setLink("s", robotsPage)
	e.web.pages[robotsPage] = robotsResponse{status: http.StatusNotFound}
	asked := e.clock.Now()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if rec, err := e.cards.Refetch(context.Background(), robotsPage, refetchAdmin); err != nil || rec.Refetch == nil || rec.Refetch.State != content.LinkCardRefetchWaiting {
				t.Errorf("Refetch = %+v, %v", rec, err)
			}
		})
	}
	wg.Wait()
	e.clock.Advance(time.Second)
	if rec := e.refetch(robotsPage); !rec.Refetch.RequestedAt.Equal(asked) {
		t.Errorf("asked at %v, want the first request's %v", rec.Refetch.RequestedAt, asked)
	}
	if len(e.events) != 1 || len(e.source.jobs) != 1 {
		t.Errorf("%d audit entries and %d jobs, want one of each", len(e.events), len(e.source.jobs))
	}
	e.finish()
	e.wantFailed(robotsPage, content.LinkCardRefetchHTTPStatus, http.StatusNotFound)

	e.page(robotsPage, "New", "")
	e.clock.Advance(time.Second)
	again := e.clock.Now()
	if rec := e.refetch(robotsPage); !rec.Refetch.RequestedAt.Equal(again) || rec.Refetch.Failure != "" || rec.Refetch.HTTPStatus != 0 || rec.Refetch.FinishedAt != nil {
		t.Errorf("asked after the end = %+v", rec.Refetch)
	}
	if len(e.events) != 2 || len(e.source.jobs) != 1 {
		t.Errorf("%d audit entries and %d waiting jobs, want 2 and 1", len(e.events), len(e.source.jobs))
	}
	e.finish()
	e.wantSucceeded(robotsPage)
	if n := e.web.count(robotsPage); n != 2 {
		t.Errorf("the page was requested %d times, want 2", n)
	}
}

// TestLinkCardRefetchReadsThePageAgain checks that a refetch does not make its card from the page
// that a waiting normal fetch kept, and that the normal fetch then leaves the new card.
func TestLinkCardRefetchReadsThePageAgain(t *testing.T) {
	t.Parallel()
	e := newRefetchEnv(t)
	e.page(hostAFirst, "Old", hostBImage)
	e.throttle(hostBImage, http.StatusTooManyRequests, "45")
	e.wantPostponed(hostAFirst, "b.example", 45*time.Second)
	if e.kv.ttl(content.LinkCardPendingNamespace, "") == 0 {
		t.Fatal("the normal fetch kept no page")
	}
	e.page(hostAFirst, "New", "")
	e.clock.Advance(45 * time.Second)
	e.refetch(hostAFirst)
	e.finish()
	e.wantSucceeded(hostAFirst)
	e.wantTitle(hostAFirst, "New")
	if n := e.web.count(hostAFirst); n != 2 {
		t.Errorf("the page was requested %d times, want 2", n)
	}
	e.clock.Advance(time.Minute)
	if e.try(hostAFirst) != nil {
		t.Error("the normal fetch was postponed")
	}
	e.wantTitle(hostAFirst, "New")
	if n := e.web.count(hostAFirst); n != 2 {
		t.Errorf("the normal fetch requested the page of a fresh card: %d requests", n)
	}
}

// TestLinkCardRefetchImageLater checks an image that fails for a passing reason: the refetch has
// succeeded with the card without it, and the image comes with a later run.
func TestLinkCardRefetchImageLater(t *testing.T) {
	t.Parallel()
	for name, r := range passingImageFailures() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRefetchEnv(t)
			e.repo.setLink("s", hostAFirst)
			e.keep(hostAFirst)
			e.page(hostAFirst, "New", hostBImage)
			e.web.pages[hostBImage] = r
			e.refetch(hostAFirst)
			e.drain()
			e.wantSucceeded(hostAFirst)
			e.wantCard(hostAFirst, "New", "", false)
			if len(e.source.jobs) == 0 {
				t.Fatal("no job is left for the image")
			}
			e.png(hostBImage)
			e.finish()
			e.wantSucceeded(hostAFirst)
			e.wantCard(hostAFirst, "New", "", true)
		})
	}
}

// TestLinkCardRefetchIsForgotten checks that where a refetch was is known for LinkCardRefetchTTL
// after its end.
func TestLinkCardRefetchIsForgotten(t *testing.T) {
	t.Parallel()
	e := newRefetchEnv(t)
	e.repo.setLink("s", robotsPage)
	e.page(robotsPage, "New", "")
	e.refetch(robotsPage)
	e.finish()
	e.clock.Advance(content.LinkCardRefetchTTL - time.Millisecond)
	e.wantSucceeded(robotsPage)
	e.clock.Advance(time.Millisecond)
	rec, err := e.cards.LinkCardOf(t.Context(), robotsPage)
	if err != nil || rec.Refetch != nil || rec.Card == nil || rec.Card.Card.Title != "New" {
		t.Errorf("LinkCardOf after a day = %+v, %v; want the card alone", rec, err)
	}
}

// TestLinkCardRefetchTellsTheNewestStatuses checks the bound on the streams told of one refetch.
func TestLinkCardRefetchTellsTheNewestStatuses(t *testing.T) {
	t.Parallel()
	e := newRefetchEnv(t)
	var want []string
	for i := range content.MaxLinkCardRefetchStatuses + 20 {
		id := fmt.Sprintf("s%04d", i)
		e.repo.setLink(id, robotsPage)
		if i >= 20 {
			want = append(want, id)
		}
	}
	e.page(robotsPage, "New", "")
	e.refetch(robotsPage)
	e.finish()
	slices.Sort(e.changed)
	if !slices.Equal(e.changed, want) {
		t.Errorf("told %d statuses %v, want the newest %d", len(e.changed), e.changed, len(want))
	}
}

// TestLinkCardRefetchKeepsTheURLOutOfTheLogs checks that a URL, which may hold a secret in its query,
// is in no line of the operator's log. It leaves out a robots.txt that cannot be read, which the log
// names with the URL for every fetch of a card, a refetch or not.
func TestLinkCardRefetchKeepsTheURLOutOfTheLogs(t *testing.T) {
	t.Parallel()
	const secret = "s3cret"
	const u = robotsOrigin + "/a?token=" + secret
	for name, arrange := range map[string]func(e *refetchEnv){
		"success":            func(*refetchEnv) {},
		"a status":           func(e *refetchEnv) { e.web.pages[u] = robotsResponse{status: http.StatusNotFound} },
		"a throttled page":   func(e *refetchEnv) { e.throttle(u, http.StatusTooManyRequests, "10") },
		"robots.txt":         func(e *refetchEnv) { e.robots(robotsOrigin, robotsDisallowAll) },
		"a suspended domain": func(e *refetchEnv) { e.domain.suspended["site.example"] = true },
		"a store that fails": func(e *refetchEnv) { e.kv.setGetErr(content.LinkCardRobotsNamespace, errors.New("store down")) },
		"a network error": func(e *refetchEnv) {
			e.web.pages[u] = robotsResponse{err: fmt.Errorf("Get %q: connection reset", u)}
		},
		"an image that fails": func(e *refetchEnv) {
			e.page(u, "New", hostBImage)
			e.web.pages[hostBImage] = robotsResponse{status: http.StatusInternalServerError}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRefetchEnv(t)
			e.repo.setLink("s", u)
			e.page(u, "New", "")
			arrange(e)
			e.refetch(u)
			for range 20 { // a store that stays down may bury the job, which finish refuses
				e.drain()
				e.clock.Advance(time.Hour)
			}
			if r := e.state(u); r == nil || r.State == content.LinkCardRefetchWaiting {
				t.Errorf("refetch = %+v, want it ended", r)
			}
			if strings.Contains(e.logs.String(), secret) {
				t.Errorf("the log has the query of the URL:\n%s", e.logs)
			}
		})
	}
}
