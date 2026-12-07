// SPDX-License-Identifier: AGPL-3.0-only

package federationtest

import (
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	appfederation "github.com/mycroblog/my/internal/app/federation"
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
}

func newInboxQueueEnv(t *testing.T, e *remoteInteractionEnv) *inboxQueueEnv {
	t.Helper()
	if e.ih.NewQueue == nil {
		t.Skip("the harness has no job queue")
	}
	q := e.ih.NewQueue(e.Clock, e.IDs)
	reg := &queue.JobHandlerRegistry{}
	e.processor.RegisterJobs(reg)
	return &inboxQueueEnv{remoteInteractionEnv: e, q: q, runner: queue.NewPullRunner(q, reg, queue.RunnerOptions{
		Clock: e.Clock, Retry: thirdPartyPolicy, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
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
func remoteKeepsTheKeyForTheActorsServer(t *testing.T, e *remoteInteractionEnv) {
	const alice = "https://remote.example/users/alice"
	reader := e.user(t, "reader")
	e.follow(t, reader, e.actor(t, alice))
	own, third := alice+"/notes/slow", "https://third.example/notes/slow"
	e.fetcher.errs[own], e.fetcher.errs[third] = timedOut(own), timedOut(third)
	for _, tc := range []struct {
		object    string
		unordered bool
	}{{own, false}, {third, true}} {
		uri := e.record(t, remoteAnnounce(t, alice+"/announces/"+testkit.NamedID(tc.object), alice, tc.object))
		j, err := appfederation.InboxJob(federation.ReceivedActivity{ActivityURI: uri, ActorURI: alice, Trust: federation.TrustSigned})
		if err != nil {
			t.Fatal(err)
		}
		res := e.processor.HandleJob(t.Context(), queue.Job{ID: testkit.NamedID(tc.object), Type: j.Type, Payload: j.Payload, OrderingKey: j.OrderingKey})
		if !res.IsRetry() || res.IsUnordered() != tc.unordered {
			t.Errorf("Announce of %s = retry %t, unordered %t; want a retry, unordered %t", tc.object, res.IsRetry(), res.IsUnordered(), tc.unordered)
		}
	}
}
