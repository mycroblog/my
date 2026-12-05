// SPDX-License-Identifier: AGPL-3.0-only

package kernel_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
)

// inFlight counts the reads that run at once and the most that ran together.
type inFlight struct {
	mu       sync.Mutex
	now, max int
	ran      []int
}

// read returns a read that holds its slot for a second of the bubble's time, so that every read
// that runs at the same time is in flight together, and records that read i ran.
func (f *inFlight) read(i int) func(context.Context) error {
	return func(ctx context.Context) error {
		f.mu.Lock()
		f.now++
		f.max = max(f.max, f.now)
		f.ran = append(f.ran, i)
		f.mu.Unlock()
		defer func() {
			f.mu.Lock()
			f.now--
			f.mu.Unlock()
		}()
		select {
		case <-time.After(time.Second):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (f *inFlight) reads(n int) []func(context.Context) error {
	out := make([]func(context.Context) error, n)
	for i := range out {
		out[i] = f.read(i)
	}
	return out
}

func (f *inFlight) result() (most int, ran []int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.max, append([]int(nil), f.ran...)
}

// TestWithConcurrentReadsOfOneOrLessLeavesTheContext: a budget of 1 or less is no budget.
func TestWithConcurrentReadsOfOneOrLessLeavesTheContext(t *testing.T) {
	ctx := t.Context()
	for _, n := range []int{-1, 0, 1} {
		if got := kernel.WithConcurrentReads(ctx, n); got != ctx {
			t.Errorf("WithConcurrentReads(ctx, %d) = a new context, want ctx", n)
		}
	}
}

// TestConcurrentlyWithoutABudgetRunsInTurn: without a budget the reads run one after another, in
// order, in the calling goroutine, and the first error stops the ones after it.
func TestConcurrentlyWithoutABudgetRunsInTurn(t *testing.T) {
	for _, tc := range []struct {
		name string
		ctx  func(context.Context) context.Context
	}{
		{"no budget", func(ctx context.Context) context.Context { return ctx }},
		{"a budget of 1", func(ctx context.Context) context.Context { return kernel.WithConcurrentReads(ctx, 1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &inFlight{}
				if err := kernel.Concurrently(tc.ctx(t.Context()), "test", f.reads(5)...); err != nil {
					t.Fatalf("Concurrently = %v", err)
				}
				if most, ran := f.result(); most != 1 || fmt.Sprint(ran) != "[0 1 2 3 4]" {
					t.Errorf("reads in flight at most %d, in the order %v; want 1, in order", most, ran)
				}
			})
		})
	}

	t.Run("in the calling goroutine", func(t *testing.T) {
		// A read in another goroutine would race with the caller's writes, which -race reports.
		var seen []int
		reads := make([]func(context.Context) error, 3)
		for i := range reads {
			reads[i] = func(context.Context) error { seen = append(seen, i); return nil }
		}
		if err := kernel.Concurrently(t.Context(), "test", reads...); err != nil {
			t.Fatalf("Concurrently = %v", err)
		}
		seen = append(seen, -1)
		if fmt.Sprint(seen) != "[0 1 2 -1]" {
			t.Errorf("ran %v, want [0 1 2 -1]", seen)
		}
	})

	t.Run("the first error stops the rest", func(t *testing.T) {
		boom := errors.New("boom")
		var ran []string
		err := kernel.Concurrently(t.Context(), "test",
			func(context.Context) error { ran = append(ran, "a"); return nil },
			func(context.Context) error { ran = append(ran, "b"); return boom },
			func(context.Context) error { ran = append(ran, "c"); return nil },
		)
		if !errors.Is(err, boom) || fmt.Sprint(ran) != "[a b]" {
			t.Errorf("Concurrently = %v after %v; want boom after [a b]", err, ran)
		}
	})
}

// TestConcurrentlyRunsWithinTheBudget: with a budget of n the reads overlap, never more than n
// of them at once, and all of them run.
func TestConcurrentlyRunsWithinTheBudget(t *testing.T) {
	for _, n := range []int{2, 3, 8} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &inFlight{}
				ctx := kernel.WithConcurrentReads(t.Context(), n)
				if err := kernel.Concurrently(ctx, "test", f.reads(10)...); err != nil {
					t.Fatalf("Concurrently = %v", err)
				}
				most, ran := f.result()
				if most < 2 || most > n {
					t.Errorf("reads in flight at most %d, want between 2 and %d", most, n)
				}
				if len(ran) != 10 {
					t.Errorf("ran %v, want the 10 reads", ran)
				}
			})
		})
	}
}

// TestConcurrentlyKeepsAnExistingBudget: a context that has a budget keeps it, so a larger one
// further in does not widen it.
func TestConcurrentlyKeepsAnExistingBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &inFlight{}
		ctx := kernel.WithConcurrentReads(kernel.WithConcurrentReads(t.Context(), 2), 8)
		if err := kernel.Concurrently(ctx, "test", f.reads(6)...); err != nil {
			t.Fatalf("Concurrently = %v", err)
		}
		if most, _ := f.result(); most != 2 {
			t.Errorf("reads in flight at most %d, want the outer budget of 2", most)
		}
	})
}

// TestConcurrentlyNestedSharesTheBudget: nested calls share the budget of the page and finish:
// a nested call never waits for a slot that its caller holds.
func TestConcurrentlyNestedSharesTheBudget(t *testing.T) {
	for _, n := range []int{2, 3} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := &inFlight{}
				ctx := kernel.WithConcurrentReads(t.Context(), n)
				outer := make([]func(context.Context) error, 4)
				for i := range outer {
					outer[i] = func(ctx context.Context) error {
						return kernel.Concurrently(ctx, "inner", f.reads(4)...)
					}
				}
				if err := kernel.Concurrently(ctx, "outer", outer...); err != nil {
					t.Fatalf("Concurrently = %v", err)
				}
				most, ran := f.result()
				if most > n || len(ran) != 16 {
					t.Errorf("reads in flight at most %d, %d ran; want at most %d, all 16", most, len(ran), n)
				}
			})
		})
	}
}

// TestConcurrentlyCancelsTheOthersOnAnError: the first error cancels the context of the reads
// still running and is the one returned.
func TestConcurrentlyCancelsTheOthersOnAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		boom := errors.New("boom")
		start := time.Now()
		var (
			mu       sync.Mutex
			canceled int
		)
		wait := func(ctx context.Context) error {
			select {
			case <-time.After(time.Hour):
				return nil
			case <-ctx.Done():
				mu.Lock()
				canceled++
				mu.Unlock()
				return ctx.Err()
			}
		}
		fail := func(context.Context) error {
			<-time.After(time.Second)
			return boom
		}
		ctx := kernel.WithConcurrentReads(t.Context(), 3)
		err := kernel.Concurrently(ctx, "test", wait, wait, fail)
		if !errors.Is(err, boom) {
			t.Errorf("Concurrently = %v, want boom", err)
		}
		if took := time.Since(start); took >= time.Hour {
			t.Errorf("Concurrently took %v, want the error to cancel the reads waiting an hour", took)
		}
		mu.Lock()
		defer mu.Unlock()
		if canceled != 2 {
			t.Errorf("%d reads saw their context canceled, want 2", canceled)
		}
	})
}

// TestConcurrentlyPanicsInTheCaller: a panic of a read, inline or in a goroutine of its own,
// panics again in the goroutine that called Concurrently.
func TestConcurrentlyPanicsInTheCaller(t *testing.T) {
	for _, at := range []int{0, 1, 2} {
		t.Run(fmt.Sprint(at), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				reads := make([]func(context.Context) error, 3)
				for i := range reads {
					reads[i] = func(context.Context) error {
						<-time.After(time.Second)
						if i == at {
							panic("read panicked")
						}
						return nil
					}
				}
				var recovered any
				func() {
					defer func() { recovered = recover() }()
					_ = kernel.Concurrently(kernel.WithConcurrentReads(t.Context(), 3), "test", reads...)
				}()
				if recovered == nil || !strings.Contains(fmt.Sprint(recovered), "read panicked") {
					t.Errorf("recovered %v, want the read's panic", recovered)
				}
			})
		})
	}
}
