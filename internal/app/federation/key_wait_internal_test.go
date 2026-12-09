// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
)

// The keys of a GET are resolved without waiting for an unknown key's actor, or within
// GETKeyResolveTimeout, while the inbox keeps its KeyResolveTimeout (ADR-0006 §4).

const (
	waitKeyID = keyActorURI + "#main-key"
	// waitLong is a timeout no test may reach: a test that waits for it fails on elapsed time.
	waitLong = 10 * time.Second
	// waitBound is how long an answer that does not wait may take, well under every timeout
	// the tests set to waitLong.
	waitBound = 2 * time.Second
)

// neverAnswers is the wait of keyActorNet for a remote that never answers.
func neverAnswers(r *http.Request) { <-r.Context().Done() }

// recordingJobs records the jobs enqueued.
type recordingJobs struct {
	mu   sync.Mutex
	jobs []queue.NewJob
}

func (j *recordingJobs) Enqueue(_ context.Context, jobs ...queue.NewJob) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.jobs = append(j.jobs, jobs...)
	return nil
}

// refreshes returns the JobRefreshActor jobs enqueued.
func (j *recordingJobs) refreshes() []queue.NewJob {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []queue.NewJob
	for _, job := range j.jobs {
		if job.Type == JobRefreshActor {
			out = append(out, job)
		}
	}
	return out
}

// waitResolver is keyResolver with the jobs recorded and both timeouts set.
func waitResolver(t *testing.T, n *redirectNet, accounts RemoteAccounts, jobs *recordingJobs, inbox, get time.Duration) *RemoteActors {
	t.Helper()
	return &RemoteActors{d: RemoteActorsDeps{
		UnitOfWork: keyUnitOfWork{}, Accounts: accounts, Instances: keyInstances{},
		Fetcher: testFetcher(t, n), HTTP: n, Jobs: jobs, Clock: fixedClock{},
		Logger:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		KeyResolveTimeout: inbox, GETKeyResolveTimeout: get,
	}}
}

// refreshHandler returns the handler of JobRefreshActor that r registers.
func refreshHandler(t *testing.T, r *RemoteActors, jobs *recordingJobs) queue.Handler {
	t.Helper()
	reg := &queue.JobHandlerRegistry{}
	r.RegisterJobs(reg, queue.NewScheduler(jobs, fixedClock{}, slog.New(slog.NewTextHandler(io.Discard, nil))))
	h, _, ok := reg.Lookup(JobRefreshActor)
	if !ok {
		t.Fatalf("RegisterJobs registers no %s handler", JobRefreshActor)
	}
	return h
}

// queuedRefresh is a JobRefreshActor job with payload, as the queue hands it out.
func queuedRefresh(payload string) queue.Job {
	return queue.Job{ID: "0192f3b0-0000-7000-8000-0000000000f1", Type: JobRefreshActor, Payload: json.RawMessage(payload), Attempt: 1}
}

// remoteRequests counts the requests sent to remote.example.
func remoteRequests(n *redirectNet) int {
	c := 0
	for _, s := range n.seen() {
		if strings.Contains(s, "://remote.example/") {
			c++
		}
	}
	return c
}

// checkRefreshJob checks that the jobs are refreshes of the owner of waitKeyID, with one
// idempotency key, so that the queue keeps one of them.
func checkRefreshJob(t *testing.T, jobs []queue.NewJob) {
	t.Helper()
	if len(jobs) == 0 {
		t.Fatalf("no %s job enqueued", JobRefreshActor)
	}
	for _, job := range jobs {
		var p map[string]any
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			t.Fatalf("payload %s: %v", job.Payload, err)
		}
		if len(p) != 1 || p["key_id"] != waitKeyID {
			t.Errorf("payload = %s, want {\"key_id\": %q}", job.Payload, waitKeyID)
		}
		if job.IdempotencyKey != "refresh_actor:"+keyActorURI {
			t.Errorf("idempotency key = %q, want %q", job.IdempotencyKey, "refresh_actor:"+keyActorURI)
		}
	}
}

// Under KeyWaitNone a key that is not stored fails at once with ErrPublicKeyNotStored, and its
// remote is not asked.
func TestResolvePublicKeyWaitingNoneDoesNotFetch(t *testing.T) {
	n := keyActorNet(t, neverAnswers)
	r := waitResolver(t, n, &keyAccounts{}, &recordingJobs{}, waitLong, waitLong)
	start := time.Now()
	_, err := r.ResolvePublicKeyWaiting(t.Context(), waitKeyID, false, KeyWaitNone)
	if elapsed := time.Since(start); elapsed > waitBound {
		t.Errorf("ResolvePublicKeyWaiting(KeyWaitNone) took %v, want no wait", elapsed)
	}
	if !errors.Is(err, ErrPublicKeyNotStored) || !errors.Is(err, ErrPublicKeyNotFound) {
		t.Errorf("ResolvePublicKeyWaiting(KeyWaitNone) = %v, want ErrPublicKeyNotStored wrapping ErrPublicKeyNotFound", err)
	}
	if c := remoteRequests(n); c != 0 {
		t.Errorf("%d requests to the remote, want none", c)
	}
}

// ResolvePublicKeyLater enqueues one refresh of the key's owner per key: every request signed
// with the key enqueues the job under one idempotency key.
func TestResolvePublicKeyLaterEnqueuesARefresh(t *testing.T) {
	jobs := &recordingJobs{}
	r := waitResolver(t, keyActorNet(t, neverAnswers), &keyAccounts{}, jobs, waitLong, waitLong)
	for range 2 {
		if err := r.ResolvePublicKeyLater(t.Context(), waitKeyID); err != nil {
			t.Fatalf("ResolvePublicKeyLater() = %v", err)
		}
	}
	checkRefreshJob(t, jobs.refreshes())

	t.Run("canonical key ID", func(t *testing.T) {
		jobs := &recordingJobs{}
		r := waitResolver(t, keyActorNet(t, neverAnswers), &keyAccounts{}, jobs, waitLong, waitLong)
		if err := r.ResolvePublicKeyLater(t.Context(), "https://Remote.Example/users/alice#main-key"); err != nil {
			t.Fatalf("ResolvePublicKeyLater() = %v", err)
		}
		checkRefreshJob(t, jobs.refreshes())
	})
}

// After the refresh job runs, the key that was not stored resolves without waiting: a later
// request signed with it is verified.
func TestRefreshActorJobStoresTheKey(t *testing.T) {
	n := keyActorNet(t, func(*http.Request) {})
	jobs := &recordingJobs{}
	r := waitResolver(t, n, &keyAccounts{}, jobs, waitLong, waitLong)
	if _, err := r.ResolvePublicKeyWaiting(t.Context(), waitKeyID, false, KeyWaitNone); !errors.Is(err, ErrPublicKeyNotStored) {
		t.Fatalf("before the job: ResolvePublicKeyWaiting(KeyWaitNone) = %v, want ErrPublicKeyNotStored", err)
	}
	if err := r.ResolvePublicKeyLater(t.Context(), waitKeyID); err != nil {
		t.Fatalf("ResolvePublicKeyLater() = %v", err)
	}
	enqueued := jobs.refreshes()
	checkRefreshJob(t, enqueued)

	h := refreshHandler(t, r, jobs)
	if res := h(t.Context(), queuedRefresh(string(enqueued[0].Payload))); !res.IsDone() {
		t.Fatalf("job = %+v (%v), want done", res, res.Err())
	}
	key, err := r.ResolvePublicKeyWaiting(t.Context(), waitKeyID, false, KeyWaitNone)
	if err != nil || key.Owner != keyActorURI || key.KeyID != waitKeyID || key.Key == nil {
		t.Errorf("after the job: ResolvePublicKeyWaiting(KeyWaitNone) = %+v, %v; want alice's main key", key, err)
	}
}

// failingAccounts fails to store as a database that is down; currentKey makes CurrentKey fail
// too.
type failingAccounts struct {
	*keyAccounts
	currentKey bool
}

var errDatabaseDown = errors.New("database is down")

func (a failingAccounts) CurrentKey(ctx context.Context, keyID string) (appaccount.Key, error) {
	if a.currentKey {
		return appaccount.Key{}, errDatabaseDown
	}
	return a.keyAccounts.CurrentKey(ctx, keyID)
}

func (a failingAccounts) UpsertRemoteActor(context.Context, uow.Tx, appaccount.RemoteActorInput) (appaccount.Account, error) {
	return appaccount.Account{}, errDatabaseDown
}

// TestRefreshActorJob checks the outcomes of the job: nothing to do for a stored key, no retry
// for a remote that fails, a retry for a store that fails, and a failure for a payload that
// names no key or two things.
func TestRefreshActorJob(t *testing.T) {
	payload := `{"key_id":"` + waitKeyID + `"}`

	t.Run("stored key", func(t *testing.T) {
		n := keyActorNet(t, func(*http.Request) {})
		jobs := &recordingJobs{}
		r := waitResolver(t, n, &keyAccounts{}, jobs, waitLong, waitLong)
		h := refreshHandler(t, r, jobs)
		if res := h(t.Context(), queuedRefresh(payload)); !res.IsDone() {
			t.Fatalf("first job = %v, want done", res.Err())
		}
		before := remoteRequests(n)
		if res := h(t.Context(), queuedRefresh(payload)); !res.IsDone() {
			t.Errorf("second job = %v, want done", res.Err())
		}
		if after := remoteRequests(n); after != before {
			t.Errorf("the job for a stored key sent %d requests to the remote, want none", after-before)
		}
	})

	for name, status := range map[string]int{"remote 404": http.StatusNotFound, "remote 500": http.StatusInternalServerError} {
		t.Run(name, func(t *testing.T) {
			n := newRedirectNet()
			n.handle("remote.example", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
			jobs := &recordingJobs{}
			r := waitResolver(t, n, &keyAccounts{}, jobs, waitLong, waitLong)
			res := refreshHandler(t, r, jobs)(t.Context(), queuedRefresh(payload))
			if res.IsRetry() || res.IsPostponed() {
				t.Errorf("job = retry %v, postponed %v (%v); want it ended", res.IsRetry(), res.IsPostponed(), res.Err())
			}
		})
	}

	for name, accounts := range map[string]failingAccounts{
		"store fails":       {keyAccounts: &keyAccounts{}},
		"current key fails": {keyAccounts: &keyAccounts{}, currentKey: true},
	} {
		t.Run(name, func(t *testing.T) {
			jobs := &recordingJobs{}
			r := waitResolver(t, keyActorNet(t, func(*http.Request) {}), accounts, jobs, waitLong, waitLong)
			if res := refreshHandler(t, r, jobs)(t.Context(), queuedRefresh(payload)); !res.IsRetry() {
				t.Errorf("job = done %v, fail %v (%v); want a retry", res.IsDone(), res.IsFail(), res.Err())
			}
		})
	}

	for name, p := range map[string]string{
		"both":    `{"account_id":"remote-1","key_id":"` + waitKeyID + `"}`,
		"neither": `{}`,
	} {
		t.Run("payload with "+name, func(t *testing.T) {
			jobs := &recordingJobs{}
			r := waitResolver(t, keyActorNet(t, func(*http.Request) {}), &keyAccounts{}, jobs, waitLong, waitLong)
			if res := refreshHandler(t, r, jobs)(t.Context(), queuedRefresh(p)); !res.IsFail() {
				t.Errorf("job = done %v, retry %v (%v); want a failure", res.IsDone(), res.IsRetry(), res.Err())
			}
		})
	}
}

// Under KeyWaitGET the fetch gives up after GETKeyResolveTimeout, not KeyResolveTimeout, and
// the owner is fetched later by a job.
func TestResolvePublicKeyWaitingGETGivesUp(t *testing.T) {
	jobs := &recordingJobs{}
	r := waitResolver(t, keyActorNet(t, neverAnswers), &keyAccounts{}, jobs, waitLong, 50*time.Millisecond)
	start := time.Now()
	_, err := r.ResolvePublicKeyWaiting(t.Context(), waitKeyID, false, KeyWaitGET)
	if elapsed := time.Since(start); elapsed > waitBound {
		t.Errorf("ResolvePublicKeyWaiting(KeyWaitGET) took %v, want about the GET timeout", elapsed)
	}
	if err == nil {
		t.Fatal("ResolvePublicKeyWaiting(KeyWaitGET) of a remote that never answers succeeded")
	}
	checkRefreshJob(t, jobs.refreshes())
}

// The inbox's wait is unchanged: KeyResolveTimeout, then ErrPublicKeyUnavailable (503).
func TestResolvePublicKeyWaitingInboxIsUnchanged(t *testing.T) {
	n := keyActorNet(t, neverAnswers)
	r := waitResolver(t, n, &keyAccounts{}, &recordingJobs{}, 50*time.Millisecond, waitLong)
	start := time.Now()
	_, err := r.ResolvePublicKeyWaiting(t.Context(), waitKeyID, false, KeyWaitInbox)
	if elapsed := time.Since(start); elapsed > waitBound {
		t.Errorf("ResolvePublicKeyWaiting(KeyWaitInbox) took %v, want about the inbox timeout", elapsed)
	}
	if !errors.Is(err, ErrPublicKeyUnavailable) {
		t.Errorf("ResolvePublicKeyWaiting(KeyWaitInbox) = %v, want ErrPublicKeyUnavailable", err)
	}
	if remoteRequests(n) == 0 {
		t.Error("the inbox did not fetch the key's actor")
	}
}

// waitVerifier accepts every draft-cavage signature whose keyId is in the Signature header.
type waitVerifier struct{}

func (waitVerifier) Parse(r *SignedRequest) (*Signature, error) {
	keyID := r.Header.Get("Signature")
	if keyID == "" {
		return nil, ErrNoSignature
	}
	return &Signature{
		Scheme: SchemeCavage, KeyID: keyID, Algorithm: "rsa-sha256",
		Components: []string{"(request-target)", "host", "date"},
	}, nil
}

func (waitVerifier) Verify(*SignedRequest, *Signature, VerifyOptions) error { return nil }

// waitRequest is a GET signed with keyID ("" for none), dated now by fixedClock.
func waitRequest(t *testing.T, keyID string) *SignedRequest {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://internal/ap/objects/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Date", fixedClock{}.Now().Format(http.TimeFormat))
	if keyID != "" {
		r.Header.Set("Signature", keyID)
	}
	return NewSignedRequest(&url.URL{Scheme: "https", Host: "social.example"}, r, nil)
}

// TestVerifyWaiting checks the signature policy: a key that is not stored is a refusal at once
// under KeyWaitNone, and still a 503 after KeyResolveTimeout for the inbox.
func TestVerifyWaiting(t *testing.T) {
	t.Run("none", func(t *testing.T) {
		n := keyActorNet(t, neverAnswers)
		sv := NewSignatureVerifier(waitVerifier{}, waitResolver(t, n, &keyAccounts{}, &recordingJobs{}, waitLong, waitLong), emptyKV{}, fixedClock{})
		r := waitRequest(t, waitKeyID)
		sig, err := sv.Parse(r)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		_, refused, err := sv.VerifyWaiting(t.Context(), r, sig, KeyWaitNone)
		if elapsed := time.Since(start); elapsed > waitBound {
			t.Errorf("VerifyWaiting(KeyWaitNone) took %v, want no wait", elapsed)
		}
		if err != nil || refused == nil || refused.Status != http.StatusUnauthorized || !errors.Is(refused, ErrPublicKeyNotStored) {
			t.Errorf("VerifyWaiting(KeyWaitNone) = %v, %v; want a 401 wrapping ErrPublicKeyNotStored", refused, err)
		}
	})

	t.Run("inbox", func(t *testing.T) {
		n := keyActorNet(t, neverAnswers)
		sv := NewSignatureVerifier(waitVerifier{}, waitResolver(t, n, &keyAccounts{}, &recordingJobs{}, 50*time.Millisecond, waitLong), emptyKV{}, fixedClock{})
		r := waitRequest(t, waitKeyID)
		sig, err := sv.Parse(r)
		if err != nil {
			t.Fatal(err)
		}
		_, refused, err := sv.Verify(t.Context(), r, sig)
		if err != nil || refused == nil || refused.Status != http.StatusServiceUnavailable {
			t.Errorf("Verify() = %v, %v; want a 503", refused, err)
		}
	})

	t.Run("resolve later", func(t *testing.T) {
		jobs := &recordingJobs{}
		sv := NewSignatureVerifier(waitVerifier{}, waitResolver(t, keyActorNet(t, neverAnswers), &keyAccounts{}, jobs, waitLong, waitLong), emptyKV{}, fixedClock{})
		if err := sv.ResolveLater(t.Context(), waitKeyID); err != nil {
			t.Fatalf("ResolveLater() = %v", err)
		}
		checkRefreshJob(t, jobs.refreshes())
	})
}

// waitAccounts finds the remote actor that keyAccounts stored by its URI, for Objects.
type waitAccounts struct{ *keyAccounts }

func (a waitAccounts) FindByURI(ctx context.Context, uri string) (appaccount.Actor, error) {
	a.mu.Lock()
	actor := a.actor
	a.mu.Unlock()
	if actor == nil || actor.URI != uri {
		return appaccount.Actor{}, appaccount.ErrNotFound
	}
	return a.FindByID(ctx, actor.ID)
}

func (a waitAccounts) AnyOnDomain(context.Context, string, []string) (bool, error) {
	return false, nil
}

// waitObjects is an Objects on social.example whose keys r resolves.
func waitObjects(r *RemoteActors, accounts *keyAccounts) *Objects {
	return NewObjects(ObjectsDeps{
		Accounts:   waitAccounts{accounts},
		Signatures: NewSignatureVerifier(waitVerifier{}, r, emptyKV{}, fixedClock{}),
		Host:       "social.example",
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

// TestObjectsKeyWait checks the requester of a GET signed with a key that is not stored: anonymous
// at once with the key pending (AuthenticateStored), fetched after the answer (ResolveKeyLater)
// or within GETKeyResolveTimeout (AwaitKey), and verified once the job stored it.
func TestObjectsKeyWait(t *testing.T) {
	t.Run("stored keys only", func(t *testing.T) {
		n := keyActorNet(t, neverAnswers)
		accounts := &keyAccounts{}
		jobs := &recordingJobs{}
		o := waitObjects(waitResolver(t, n, accounts, jobs, waitLong, waitLong), accounts)
		start := time.Now()
		got, err := o.AuthenticateStored(t.Context(), waitRequest(t, waitKeyID))
		if elapsed := time.Since(start); elapsed > waitBound {
			t.Errorf("AuthenticateStored took %v, want no wait", elapsed)
		}
		if err != nil || !got.Requester.Anonymous() || got.PendingKeyID != waitKeyID || !got.KeyPending() {
			t.Fatalf("AuthenticateStored = %+v, %v; want anonymous with %s pending", got, err, waitKeyID)
		}
		if c := remoteRequests(n); c != 0 {
			t.Errorf("%d requests to the remote, want none", c)
		}
		o.ResolveKeyLater(t.Context(), got.PendingKeyID)
		checkRefreshJob(t, jobs.refreshes())
	})

	t.Run("verified after the job", func(t *testing.T) {
		n := keyActorNet(t, func(*http.Request) {})
		accounts := &keyAccounts{}
		jobs := &recordingJobs{}
		r := waitResolver(t, n, accounts, jobs, waitLong, waitLong)
		o := waitObjects(r, accounts)
		got, err := o.AuthenticateStored(t.Context(), waitRequest(t, waitKeyID))
		if err != nil || !got.KeyPending() {
			t.Fatalf("first AuthenticateStored = %+v, %v; want the key pending", got, err)
		}
		o.ResolveKeyLater(t.Context(), got.PendingKeyID)
		enqueued := jobs.refreshes()
		checkRefreshJob(t, enqueued)
		if res := refreshHandler(t, r, jobs)(t.Context(), queuedRefresh(string(enqueued[0].Payload))); !res.IsDone() {
			t.Fatalf("job = %v, want done", res.Err())
		}
		got, err = o.AuthenticateStored(t.Context(), waitRequest(t, waitKeyID))
		if err != nil || got.KeyPending() || got.Requester.Domain != "remote.example" {
			t.Errorf("AuthenticateStored after the job = %+v, %v; want remote.example verified", got, err)
		}
	})

	t.Run("await gives up", func(t *testing.T) {
		accounts := &keyAccounts{}
		jobs := &recordingJobs{}
		o := waitObjects(waitResolver(t, keyActorNet(t, neverAnswers), accounts, jobs, waitLong, 50*time.Millisecond), accounts)
		start := time.Now()
		got, err := o.AwaitKey(t.Context(), waitRequest(t, waitKeyID))
		if elapsed := time.Since(start); elapsed > waitBound {
			t.Errorf("AwaitKey took %v, want about the GET timeout", elapsed)
		}
		if err != nil || !got.Anonymous() {
			t.Errorf("AwaitKey = %+v, %v; want anonymous", got, err)
		}
		checkRefreshJob(t, jobs.refreshes())
	})

	t.Run("await resolves", func(t *testing.T) {
		accounts := &keyAccounts{}
		o := waitObjects(waitResolver(t, keyActorNet(t, func(*http.Request) {}), accounts, &recordingJobs{}, waitLong, waitLong), accounts)
		got, err := o.AwaitKey(t.Context(), waitRequest(t, waitKeyID))
		if err != nil || got.Domain != "remote.example" {
			t.Errorf("AwaitKey = %+v, %v; want remote.example", got, err)
		}
	})

	t.Run("this server's key", func(t *testing.T) {
		n := keyActorNet(t, neverAnswers)
		accounts := &keyAccounts{}
		o := waitObjects(waitResolver(t, n, accounts, &recordingJobs{}, waitLong, waitLong), accounts)
		got, err := o.AuthenticateStored(t.Context(), waitRequest(t, "https://social.example/ap/actors/x#main-key"))
		if err != nil || !got.Requester.Anonymous() || got.KeyPending() {
			t.Errorf("AuthenticateStored = %+v, %v; want anonymous with no key pending", got, err)
		}
	})
}
