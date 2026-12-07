// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/pkg/testkit"
)

// InboxQueue is a job queue on the harness's database whose jobs a pull runner runs.
type InboxQueue interface {
	queue.JobQueue
	queue.Source
}

// thirdPartyPolicy is the retry policy of the inbox jobs of the case: with the jitter off, the
// wait after run n is a minute times 2^(n-1).
var thirdPartyPolicy = queue.RetryPolicy{MaxAttempts: 4, BaseDelay: time.Minute, MaxDelay: time.Hour, Jitter: -1}

// inboxQueueEnv runs the federation.inbox jobs of a remoteInteractionEnv through a real queue,
// with their ordering keys.
type inboxQueueEnv struct {
	*remoteInteractionEnv
	q      InboxQueue
	runner *queue.PullRunner
	// reports are the errors the runner reports to the operator (ADR-0103 §2).
	reports *inboxReports
}

// inboxReports keeps the error events a runner reports.
type inboxReports struct {
	mu     sync.Mutex
	events []kernel.ErrorEvent
}

func (r *inboxReports) Report(_ context.Context, ev kernel.ErrorEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
}

func (r *inboxReports) Recover(ctx context.Context, where string) {
	kernel.RecoverPanic(ctx, r, recover(), where)
}

func (r *inboxReports) taken() []kernel.ErrorEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	evs := r.events
	r.events = nil
	return evs
}

func newInboxQueueEnv(t *testing.T, e *remoteInteractionEnv) *inboxQueueEnv {
	t.Helper()
	if e.ih.NewQueue == nil {
		t.Skip("the harness has no job queue")
	}
	q := e.ih.NewQueue(e.Clock, e.IDs)
	reg := &queue.JobHandlerRegistry{}
	e.processor.RegisterJobs(reg)
	reports := &inboxReports{}
	return &inboxQueueEnv{remoteInteractionEnv: e, q: q, reports: reports, runner: queue.NewPullRunner(q, reg, queue.RunnerOptions{
		Clock: e.Clock, Retry: thirdPartyPolicy, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Errors: reports,
	})}
}

// receive records doc as signed by alice's server and enqueues its federation.inbox job.
func (qe *inboxQueueEnv) receive(t *testing.T, doc []byte) {
	t.Helper()
	env, err := federation.ReadEnvelope(doc, appfederation.CanonicalHost)
	if err != nil {
		t.Fatal(err)
	}
	uri := qe.record(t, doc)
	j, err := appfederation.InboxJob(federation.ReceivedActivity{ActivityURI: uri, ActorURI: env.Actor, Trust: federation.TrustSigned})
	if err != nil {
		t.Fatal(err)
	}
	if err := qe.q.Enqueue(t.Context(), j); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	qe.Clock.Advance(time.Millisecond) // the activities keep their order in the key
}

// drain runs the due jobs.
func (qe *inboxQueueEnv) drain(t *testing.T) {
	t.Helper()
	if _, err := qe.runner.Drain(t.Context()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
}

// timedOut is the error of a fetch of uri that timed out.
func timedOut(uri string) error {
	return &appfederation.FetchError{
		URI: federation.IRI(uri), Err: fmt.Errorf("%w: %s: http2: timeout awaiting response headers", appfederation.ErrFetchFailed, uri),
	}
}

// remoteRetriesThirdServersApart is the reproduction of a stalled inbox: an activity of alice
// whose boosted post lives on a third server that does not answer is retried outside alice's
// ordering key, so that her later activities run at once; its retry fetches again and takes the
// post in once the server answers; and an Undo that ran while it waited drops it.
func remoteRetriesThirdServersApart(t *testing.T, e *remoteInteractionEnv) {
	qe := newInboxQueueEnv(t, e)
	const (
		alice = "https://remote.example/users/alice"
		carol = "https://third.example/users/carol"
	)
	reader := e.user(t, "reader")
	aliceID := e.actor(t, alice)
	e.actor(t, carol)
	e.follow(t, reader, aliceID)
	published := remoteNow.Add(-time.Hour)

	slow := carol + "/notes/slow"
	e.fetcher.errs[slow] = timedOut(slow)
	qe.receive(t, remoteAnnounce(t, alice+"/announces/slow", alice, slow))
	own := alice + "/notes/own"
	qe.receive(t, remoteAnnounce(t, alice+"/announces/own", alice, remoteNote(own, alice, published, nil)))
	qe.drain(t)
	// The later Announce did not wait for the third server.
	if _, ok := e.liveBoost(t, aliceID, e.post(t, own).Status.ID); !ok {
		t.Fatal("alice's later Announce waits behind the one of a third server's post")
	}
	if e.stored(t, slow) {
		t.Fatalf("%s stored although its server timed out", slow)
	}

	// The third server answers again: the retry fetches the post and boosts it.
	delete(e.fetcher.errs, slow)
	e.fetcher.serve(t, slow, remoteNote(slow, carol, published, nil))
	before := len(e.fetcher.fetched)
	e.Clock.Advance(thirdPartyPolicy.Backoff(1, nil))
	qe.drain(t)
	if len(e.fetcher.fetched) == before {
		t.Fatal("the retry did not fetch the post again")
	}
	if !e.stored(t, slow) {
		t.Fatalf("%s not stored after the retry", slow)
	}
	if _, ok := e.liveBoost(t, aliceID, e.post(t, slow).Status.ID); !ok {
		t.Fatal("the boost of the third server's post is missing after the retry")
	}

	// An Undo of a waiting Announce runs first and leaves the tombstone that drops it.
	undone := carol + "/notes/undone"
	e.fetcher.errs[undone] = timedOut(undone)
	qe.receive(t, remoteAnnounce(t, alice+"/announces/undone", alice, undone))
	qe.receive(t, inboxActivity(t, map[string]any{
		"id": alice + "/announces/undone#undo", "type": "Undo", "actor": alice, "object": alice + "/announces/undone",
	}))
	qe.drain(t)
	delete(e.fetcher.errs, undone)
	e.fetcher.serve(t, undone, remoteNote(undone, carol, published, nil))
	e.Clock.Advance(thirdPartyPolicy.Backoff(1, nil))
	qe.drain(t)
	if e.stored(t, undone) {
		if _, ok := e.liveBoost(t, aliceID, e.post(t, undone).Status.ID); ok {
			t.Fatal("an Announce that its Undo took back while it waited was boosted")
		}
	}
	if d, ok := qe.q.(queue.DeadJobs); ok {
		if dead, err := d.ListDeadJobs(t.Context(), "", queue.DeadJobPosition{}, 10); err != nil || len(dead) != 0 {
			t.Fatalf("dead jobs = %+v, %v; want none", dead, err)
		}
	}
}

// remoteKeepsTheKeyForTheActorsServer checks that a failure of the actor's own server keeps the
// job in the actor's ordering key: its later activities wait, as they would fail the same way.
// Both failures are remote (queue.RetryRemote), a failure of anything else is not.
func remoteKeepsTheKeyForTheActorsServer(t *testing.T, e *remoteInteractionEnv) {
	const alice = "https://remote.example/users/alice"
	reader := e.user(t, "reader")
	e.follow(t, reader, e.actor(t, alice))
	for _, tc := range []struct {
		name, object      string
		err               error
		unordered, remote bool
	}{
		{"own server timed out", alice + "/notes/slow", nil, false, true},
		{"own server unavailable", alice + "/notes/down", unavailable(alice + "/notes/down"), false, true},
		{"third server timed out", "https://third.example/notes/slow", nil, true, true},
		{"third server answered 503", "https://third.example/notes/busy", answered503("https://third.example/notes/busy"), true, true},
		{"third server unavailable", "https://third.example/notes/down", unavailable("https://third.example/notes/down"), true, true},
		{"not a fetch failure", "https://third.example/notes/broken", errors.New("broken"), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.err
			if err == nil {
				err = timedOut(tc.object)
			}
			e.fetcher.errs[tc.object] = err
			uri := e.record(t, remoteAnnounce(t, alice+"/announces/"+testkit.NamedID(tc.object), alice, tc.object))
			j, err := appfederation.InboxJob(federation.ReceivedActivity{ActivityURI: uri, ActorURI: alice, Trust: federation.TrustSigned})
			if err != nil {
				t.Fatal(err)
			}
			res := e.processor.HandleJob(t.Context(), queue.Job{ID: testkit.NamedID(tc.object), Type: j.Type, Payload: j.Payload, OrderingKey: j.OrderingKey})
			if !res.IsRetry() || res.IsUnordered() != tc.unordered || res.IsRemote() != tc.remote {
				t.Errorf("Announce of %s = retry %t, unordered %t, remote %t (%v); want a retry, unordered %t, remote %t",
					tc.object, res.IsRetry(), res.IsUnordered(), res.IsRemote(), res.Err(), tc.unordered, tc.remote)
			}
		})
	}
}

// remoteBuriesRemoteFailuresUnreported runs inbox jobs that fail until their attempts run out:
// each one is buried, but only a failure that no remote server caused is reported to the
// operator (ADR-0103 §2).
func remoteBuriesRemoteFailuresUnreported(t *testing.T, e *remoteInteractionEnv) {
	qe := newInboxQueueEnv(t, e)
	dead, ok := qe.q.(queue.DeadJobs)
	if !ok {
		t.Skip("the harness's queue keeps no dead jobs")
	}
	const alice = "https://remote.example/users/alice"
	reader := e.user(t, "reader")
	e.follow(t, reader, e.actor(t, alice))
	buried := func(t *testing.T) int {
		t.Helper()
		jobs, err := dead.ListDeadJobs(t.Context(), appfederation.JobInbox, queue.DeadJobPosition{}, 100)
		if err != nil {
			t.Fatalf("ListDeadJobs: %v", err)
		}
		return len(jobs)
	}
	for _, tc := range []struct {
		name, object string
		err          error
		reported     bool
	}{
		{"third server answered 503", "https://third.example/notes/busy", answered503("https://third.example/notes/busy"), false},
		{"third server unavailable", "https://third.example/notes/down", unavailable("https://third.example/notes/down"), false},
		{"own server timed out", alice + "/notes/slow", timedOut(alice + "/notes/slow"), false},
		{"own server unavailable", alice + "/notes/down", unavailable(alice + "/notes/down"), false},
		{"not a fetch failure", "https://third.example/notes/broken", errors.New("broken"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := buried(t)
			qe.reports.taken()
			e.fetcher.errs[tc.object] = tc.err
			qe.receive(t, remoteAnnounce(t, alice+"/announces/"+testkit.NamedID(tc.object), alice, tc.object))
			for range thirdPartyPolicy.MaxAttempts {
				qe.drain(t)
				e.Clock.Advance(thirdPartyPolicy.MaxDelay)
			}
			if got := buried(t); got != before+1 {
				t.Errorf("dead inbox jobs = %d, want %d: the job is not buried", got, before+1)
			}
			evs := qe.reports.taken()
			if !tc.reported {
				if len(evs) != 0 {
					t.Errorf("reports = %+v, want none for a failure of a remote server", evs)
				}
				return
			}
			if len(evs) != 1 || evs[0].Where != appfederation.JobInbox {
				t.Errorf("reports = %+v, want one at %s", evs, appfederation.JobInbox)
			}
		})
	}
}

// answered503 is the error of a fetch of uri whose server answered 503.
func answered503(uri string) error {
	return &appfederation.FetchError{
		URI: federation.IRI(uri), Err: fmt.Errorf("%w: %s answered 503", appfederation.ErrFetchFailed, uri),
	}
}

// unavailable is the error of a fetch of uri from a server marked unavailable.
func unavailable(uri string) error {
	return &appfederation.FetchError{
		URI: federation.IRI(uri), Err: fmt.Errorf("%w: %s", appfederation.ErrFetchUnavailable, federation.IRI(uri).Host()),
	}
}
