// SPDX-License-Identifier: AGPL-3.0-only

package identitytest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/pkg/testkit"
)

// linkedPage is the answer of a page that a profile links to.
type linkedPage struct {
	status      int
	contentType string
	body        string
	// redirect is where the page redirects before it answers.
	redirect string
	err      error
}

// linkedPages serves pages by URL and records the requests; an unknown URL is a 404.
type linkedPages struct {
	pages    map[string]linkedPage
	requests []string
}

func (p *linkedPages) Do(ctx context.Context, req *kernel.HTTPRequest) (*kernel.HTTPResponse, error) {
	p.requests = append(p.requests, req.URL)
	page, ok := p.pages[req.URL]
	if !ok {
		page = linkedPage{status: http.StatusNotFound}
	}
	at := req.URL
	if page.redirect != "" {
		if err := req.CheckRedirect(ctx, page.redirect); err != nil {
			return nil, err
		}
		at = page.redirect
	}
	if page.err != nil {
		return nil, page.err
	}
	if page.status == 0 {
		page.status = http.StatusOK
	}
	if page.contentType == "" {
		page.contentType = "text/html; charset=utf-8"
	}
	return &kernel.HTTPResponse{
		StatusCode: page.status, Header: http.Header{"Content-Type": {page.contentType}}, URL: at, Body: io.NopCloser(strings.NewReader(page.body)),
	}, nil
}

// linkEnv verifies the links of the profile of alice.
type linkEnv struct {
	e        *AccountEnv
	outbox   *testkit.RecordingOutbox
	enqueued *testkit.RecordingOutbox
	registry *queue.JobHandlerRegistry
	web      *linkedPages
	alice    string
}

// recordedJobs is a JobQueue that keeps its jobs in o.
type recordedJobs struct{ o *testkit.RecordingOutbox }

func (r recordedJobs) Enqueue(ctx context.Context, jobs ...queue.NewJob) error {
	return r.o.EnqueueTx(ctx, nil, jobs...)
}

func newLinkEnv(t *testing.T, e *AccountEnv) *linkEnv {
	t.Helper()
	l := &linkEnv{
		e: e, outbox: &testkit.RecordingOutbox{}, enqueued: &testkit.RecordingOutbox{}, registry: &queue.JobHandlerRegistry{},
		web: &linkedPages{pages: map[string]linkedPage{}}, alice: e.Register(t, "alice").AccountID,
	}
	v := appaccount.NewLinkVerifier(appaccount.LinkVerifierDeps{
		UnitOfWork: e.H.UnitOfWork, Repository: e.H.Accounts, Accounts: e.Accounts, HTTP: l.web, Clock: e.Clock, Logger: slog.New(slog.DiscardHandler),
		Outbox: l.outbox, Jobs: recordedJobs{l.enqueued}, ProfileHosts: []string{testkit.ContractHost}, LocalHosts: []string{testkit.ContractHost},
		FieldLink: appcontent.FieldLink, HasMeLink: appcontent.HasMeLink,
		Refused: func(_ context.Context, host string) (bool, error) { return host == "suspended.example", nil },
	})
	v.RegisterProjectors(e.Projectors)
	v.RegisterJobs(l.registry, queue.NewScheduler(recordedJobs{l.enqueued}, e.Clock, slog.New(slog.DiscardHandler)))
	return l
}

// save gives alice's profile one field for each of links.
func (l *linkEnv) save(t *testing.T, links ...string) {
	t.Helper()
	in := appaccount.ProfileInput{DisplayName: "Alice"}
	for _, u := range links {
		in.Fields = append(in.Fields, account.ProfileField{Name: "Site", ValueHTML: `<p><a href="` + u + `">site</a></p>`})
	}
	if _, err := l.e.Accounts.ReviseProfile(t.Context(), l.alice, in); err != nil {
		t.Fatal(err)
	}
}

// run runs a job at attempt.
func (l *linkEnv) run(t *testing.T, j queue.NewJob, attempt int) queue.Result {
	t.Helper()
	h, _, ok := l.registry.Lookup(j.Type)
	if !ok {
		t.Fatalf("no handler of %s", j.Type)
	}
	payload := j.Payload
	if payload == nil {
		payload = json.RawMessage("null")
	}
	return h(t.Context(), queue.Job{ID: "job", Type: j.Type, Payload: payload, Attempt: attempt})
}

// check runs the one job that saving the profile enqueued.
func (l *linkEnv) check(t *testing.T) {
	t.Helper()
	jobs := l.outbox.Take()
	if len(jobs) != 1 {
		t.Fatalf("jobs = %+v, want one", jobs)
	}
	if r := l.run(t, jobs[0], 1); !r.IsDone() {
		t.Fatalf("verify = %+v, want done", r)
	}
}

// verified returns the verified links of alice, in order.
func (l *linkEnv) verified(t *testing.T) []string {
	t.Helper()
	got, err := l.e.Accounts.VerifiedLinks(t.Context(), nil, []string{l.alice})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for u := range got[l.alice] {
		out = append(out, u)
	}
	slices.Sort(out)
	return out
}

func (l *linkEnv) want(t *testing.T, step string, links ...string) {
	t.Helper()
	if got := l.verified(t); !slices.Equal(got, links) {
		t.Errorf("%s: verified links = %q, want %q", step, got, links)
	}
}

const meLink = `<p>Hi<a class="x" rel="noopener ME" href="https://` + testkit.ContractHost + `/@Alice/">me</a>`

// accountVerifiesLinks checks the verification of the links of a local profile: which pages verify a
// link, that the mark goes with the link and with the page's link back, that a passing failure keeps
// it for a while, and the periodic checks.
func accountVerifiesLinks(t *testing.T, e *AccountEnv) {
	l := newLinkEnv(t, e)
	const site = "https://alice.example/about"
	actor, err := e.Accounts.FindByID(t.Context(), l.alice)
	if err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		link string
		page linkedPage
		want bool
	}{
		"a link":                      {site, linkedPage{body: meLink}, true},
		"a link element":              {site, linkedPage{body: `<head><link rel="me" href="https://` + testkit.ContractHost + `/@alice">`}, true},
		"the ActivityPub id":          {site, linkedPage{body: `<a rel=me href="` + actor.Account.URI + `">`}, true},
		"with the server's domain":    {site, linkedPage{body: `<a rel=me href="https://` + testkit.ContractHost + `/@alice@` + testkit.ContractHost + `">`}, true},
		"a redirect within the site":  {site, linkedPage{body: meLink, redirect: "https://www.alice.example/me"}, true},
		"a redirect to another site":  {site, linkedPage{body: meLink, redirect: "https://evil.example/"}, false},
		"without rel=me":              {site, linkedPage{body: strings.ReplaceAll(meLink, "ME", "")}, false},
		"a link in a comment":         {site, linkedPage{body: "<!--" + meLink + "-->"}, false},
		"someone else's profile":      {site, linkedPage{body: `<a rel=me href="https://` + testkit.ContractHost + `/@alice2">`}, false},
		"another server's profile":    {site, linkedPage{body: `<a rel=me href="https://other.example/@alice">`}, false},
		"no HTML":                     {site, linkedPage{body: meLink, contentType: "text/plain"}, false},
		"a page that is not there":    {site, linkedPage{body: meLink, status: http.StatusNotFound}, false},
		"a host that is suspended":    {"https://suspended.example/", linkedPage{body: meLink}, false},
		"a destination that is local": {site, linkedPage{err: kernel.ErrForbiddenDestination}, false},
	} {
		e.Clock.Advance(time.Hour)
		l.web.pages = map[string]linkedPage{tc.link: tc.page}
		l.save(t, tc.link)
		l.check(t)
		if tc.want {
			l.want(t, name, tc.link)
		} else {
			l.want(t, name)
		}
		// Without the link, nothing is verified and nothing is checked.
		l.save(t)
		l.want(t, name+", removed")
		if jobs := l.outbox.Take(); len(jobs) != 0 {
			t.Errorf("%s: jobs of a profile without links = %+v", name, jobs)
		}
	}

	// The pages of this server and http links are not checked.
	l.save(t, "https://"+testkit.ContractHost+"/@alice", "http://alice.example")
	if jobs := l.outbox.Take(); len(jobs) != 0 {
		t.Errorf("jobs for links that are not checked = %+v", jobs)
	}

	// An unverified link is checked again when the profile is saved, but not within a minute.
	l.web.pages = map[string]linkedPage{site: {body: "nothing"}}
	l.save(t, site)
	l.check(t)
	l.web.pages[site] = linkedPage{body: meLink}
	l.save(t, site)
	again := l.outbox.Take()[0]
	if r := l.run(t, again, 1); !r.IsPostponed() || r.After() > appaccount.LinkCheckSpacing {
		t.Errorf("a check within a minute = %+v, want it postponed", r)
	}
	e.Clock.Advance(appaccount.LinkCheckSpacing)
	if r := l.run(t, again, 1); !r.IsDone() {
		t.Errorf("the check after a minute = %+v", r)
	}
	l.want(t, "saved again", site)

	// A job of an older revision leaves the check to that of the newest.
	l.save(t, site, "https://new.example")
	old := l.outbox.Take()[0]
	l.save(t, site)
	l.web.requests = nil
	if r := l.run(t, old, 1); !r.IsDone() || len(l.web.requests) != 0 {
		t.Errorf("the job of an older revision = %+v with requests %q, want none", r, l.web.requests)
	}
	l.outbox.Take()

	recheck := func(wantJobs int) []queue.NewJob {
		t.Helper()
		if r := l.run(t, queue.NewJob{Type: appaccount.JobRecheckLinks}, 1); !r.IsDone() {
			t.Fatalf("recheck = %+v", r)
		}
		jobs := l.enqueued.Take()
		if len(jobs) != wantJobs {
			t.Fatalf("recheck enqueued %+v, want %d jobs", jobs, wantJobs)
		}
		return jobs
	}
	recheck(0)
	e.Clock.Advance(appaccount.LinkRecheckAge)

	// A page that cannot be read for now is tried again, and its link stays verified until the grace ends.
	for _, page := range []linkedPage{{status: http.StatusBadGateway}, {status: http.StatusTooManyRequests}, {err: errors.New("connection reset")}} {
		l.web.pages[site] = page
		job := recheck(1)[0]
		if r := l.run(t, job, 1); !r.IsRetry() || !r.IsRemote() {
			t.Errorf("a passing failure %+v = %+v, want a retry", page, r)
		}
		if r := l.run(t, job, appaccount.LinkCheckAttempts); !r.IsDone() {
			t.Errorf("the last try of %+v = %+v, want done", page, r)
		}
		l.want(t, "a passing failure", site)
	}
	e.Clock.Advance(appaccount.LinkVerificationGrace)
	if r := l.run(t, recheck(1)[0], appaccount.LinkCheckAttempts); !r.IsDone() {
		t.Errorf("the last try after the grace = %+v", r)
	}
	l.want(t, "after the grace")

	// A page that links back again is verified, and loses the mark once it does not.
	e.Clock.Advance(appaccount.LinkRecheckAge)
	l.web.pages[site] = linkedPage{body: meLink}
	l.run(t, recheck(1)[0], 1)
	l.want(t, "links back again", site)
	e.Clock.Advance(appaccount.LinkRecheckAge)
	l.web.pages[site] = linkedPage{body: "moved"}
	l.run(t, recheck(1)[0], 1)
	l.want(t, "no longer links back")

	// An empty page links to nothing.
	e.Clock.Advance(appaccount.LinkRecheckAge)
	l.web.pages[site] = linkedPage{body: meLink}
	l.run(t, recheck(1)[0], 1)
	e.Clock.Advance(appaccount.LinkRecheckAge)
	l.web.pages[site] = linkedPage{}
	if r := l.run(t, recheck(1)[0], 1); !r.IsDone() {
		t.Errorf("the check of an empty page = %+v, want done", r)
	}
	l.want(t, "an empty page")
}
