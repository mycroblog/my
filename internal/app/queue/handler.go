// SPDX-License-Identifier: AGPL-3.0-only

package queue

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"
)

// Handler runs one job. It is a plain application function: it must be idempotent (delivery
// is at-least-once) and it reports its outcome as a Result instead of an error, so that the
// same handler works under every runner (pull loop or push receiver).
//
// ctx ends when the job's lease is about to expire or the runner stops; a handler that sees
// ctx end should return Retry.
type Handler func(ctx context.Context, j Job) Result

type outcome int

const (
	outcomeDone outcome = iota + 1
	outcomeRetry
	outcomeFail
	outcomePostpone
)

// Result is a handler's outcome: Done, Retry, Postpone, or Fail. The zero Result is not valid; a runner
// treats it like Retry(0, nil).
type Result struct {
	outcome outcome
	after   time.Duration
	// noSooner is the least delay of a Retry (NoSooner).
	noSooner time.Duration
	err      error
	// remote marks a failure that a remote server causes (RetryRemote).
	remote bool
	// unordered takes the job out of its ordering key (Unordered).
	unordered bool
}

// NoSoonerSpread is the most that Delay adds to the wait of NoSooner.
const NoSoonerSpread = time.Minute

// Done reports that the job finished; the runner removes it.
func Done() Result { return Result{outcome: outcomeDone} }

// Retry asks for another attempt after the given delay, or after the retry policy's backoff
// when after <= 0. cause, which may be nil, is recorded as the job's last error. Once the
// policy's attempts are used up, the job becomes a dead job instead.
func Retry(after time.Duration, cause error) Result {
	return Result{outcome: outcomeRetry, after: after, err: cause}
}

// RetryRemote is Retry for a failure that a remote server causes, such as a delivery that the
// inbox refused for now: once the attempts are used up, the dead job is not reported as an
// error to the operator (ADR-0103 §2), since nothing here is broken.
func RetryRemote(after time.Duration, cause error) Result {
	return Result{outcome: outcomeRetry, after: after, err: cause, remote: true}
}

// Postpone runs the job again after the delay, as if this run had not happened: the attempt is
// given back and the job's last error stays, so it never counts toward becoming a dead job. It is
// for a job that nothing went wrong with and that did no work, such as one waiting for its turn at
// a shared limit. Such a job can wait indefinitely, so what it waits for must end by itself.
func Postpone(after time.Duration) Result {
	return Result{outcome: outcomePostpone, after: after}
}

// Unordered returns the Retry r that also takes the job out of its ordering key: the later jobs
// of the key no longer wait for it, and it runs again as a job without a key, keeping its attempt
// count and backoff. It is for a job that waits on something its key's later jobs do not need,
// such as a third server that does not answer; those jobs may then run before it. On another
// Result it changes nothing.
func (r Result) Unordered() Result {
	r.unordered = r.IsRetry()
	return r
}

// NoSooner returns the Retry r that waits for at least d, however short its delay or its backoff
// is. It is for a job that cannot succeed before then. On another Result it changes nothing.
func (r Result) NoSooner(d time.Duration) Result {
	if r.IsRetry() {
		r.noSooner = d
	}
	return r
}

// Fail reports that the job can never succeed; the runner moves it to the dead jobs at once.
func Fail(cause error) Result { return Result{outcome: outcomeFail, err: cause} }

// IsDone reports whether r is Done.
func (r Result) IsDone() bool { return r.outcome == outcomeDone }

// IsFail reports whether r is Fail.
func (r Result) IsFail() bool { return r.outcome == outcomeFail }

// IsPostponed reports whether r is a Postpone.
func (r Result) IsPostponed() bool { return r.outcome == outcomePostpone }

// IsRetry reports whether r asks for another attempt (Retry, or the invalid zero Result).
func (r Result) IsRetry() bool { return !r.IsDone() && !r.IsFail() && !r.IsPostponed() }

// After returns the delay a Retry or a Postpone asked for; for a Retry, zero or less means the
// policy's backoff.
func (r Result) After() time.Duration { return r.after }

// Delay returns the wait of the Retry r after the failed run number attempt under policy: After or
// the policy's backoff, or the wait of NoSooner when that is longer. The latter gets up to
// NoSoonerSpread on top at random, since many jobs can wait for the same moment.
func (r Result) Delay(policy RetryPolicy, attempt int, random func() float64) time.Duration {
	d := r.after
	if d <= 0 {
		d = policy.Backoff(attempt, random)
	}
	if d >= r.noSooner {
		return d
	}
	return r.noSooner + time.Duration(random()*float64(NoSoonerSpread))
}

// Err returns the cause given to Retry or Fail.
func (r Result) Err() error { return r.err }

// IsRemote reports whether r is a RetryRemote.
func (r Result) IsRemote() bool { return r.remote }

// IsUnordered reports whether r is a Retry that takes the job out of its ordering key (Unordered).
func (r Result) IsUnordered() bool { return r.unordered }

// jobIDKey is the context key of the ID of the job a handler runs.
type jobIDKey struct{}

// RunningJobID returns the ID of the job whose handler ctx belongs to, "" outside a handler.
func RunningJobID(ctx context.Context) string {
	id, _ := ctx.Value(jobIDKey{}).(string)
	return id
}

// JobHandlerRegistry maps job types to handlers and their retry policies. The zero value is
// empty and ready to use. It is safe for concurrent use; register every handler at startup,
// before the runners start.
type JobHandlerRegistry struct {
	mu     sync.RWMutex
	byType map[string]registration
}

type registration struct {
	handler Handler
	policy  RetryPolicy
}

// Register sets the handler of jobType, using the runner's default retry policy. It panics
// when jobType is empty or already registered.
func (r *JobHandlerRegistry) Register(jobType string, h Handler) {
	r.RegisterWithPolicy(jobType, h, RetryPolicy{})
}

// RegisterWithPolicy sets the handler of jobType with its own retry policy; zero fields of
// policy take the runner's defaults. It panics when jobType is empty or already registered.
func (r *JobHandlerRegistry) RegisterWithPolicy(jobType string, h Handler, policy RetryPolicy) {
	if jobType == "" || h == nil {
		panic("queue: Register needs a job type and a handler")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.byType[jobType]; dup {
		panic(fmt.Sprintf("queue: handler for %q registered twice", jobType))
	}
	if r.byType == nil {
		r.byType = make(map[string]registration)
	}
	r.byType[jobType] = registration{handler: h, policy: policy}
}

// Types returns the registered job types, sorted.
func (r *JobHandlerRegistry) Types() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Sorted(maps.Keys(r.byType))
}

// Lookup returns the handler and retry policy registered for jobType.
func (r *JobHandlerRegistry) Lookup(jobType string) (Handler, RetryPolicy, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	reg, ok := r.byType[jobType]
	return reg.handler, reg.policy, ok
}
