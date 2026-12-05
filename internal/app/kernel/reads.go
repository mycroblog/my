// SPDX-License-Identifier: AGPL-3.0-only

package kernel

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
)

type readBudgetKey struct{}

// readBudget holds a slot for each read that may run beside the goroutine that asked for them.
type readBudget chan struct{}

// WithConcurrentReads returns a context whose Concurrently runs as many as n reads at once,
// counting the goroutine that calls it, so that one unit of work takes at most n connections of
// the database's pool however its reads nest. n of 1 or less leaves ctx as it is: its reads run in
// turn. A context that already has a budget keeps it, so that nested units share one.
func WithConcurrentReads(ctx context.Context, n int) context.Context {
	if n <= 1 {
		return ctx
	}
	if _, ok := ctx.Value(readBudgetKey{}).(readBudget); ok {
		return ctx
	}
	return context.WithValue(ctx, readBudgetKey{}, make(readBudget, n-1))
}

// Concurrently runs reads, each with a context derived from ctx, and returns the first error
// one of them returns; that error cancels the context of the others, and no read starts after
// it. Without a budget in ctx (WithConcurrentReads) the reads run in turn, in order, in the
// calling goroutine: so must reads that share one connection, such as those of a transaction.
// With one, each read runs in a goroutine of its own while the budget has a free slot, and in
// the calling goroutine otherwise, so that nested calls never wait for a slot. A panic of a read
// panics again in the calling goroutine, with the stack of the read, once the others have ended.
// name names the goroutines (ADR-0103 §5).
func Concurrently(ctx context.Context, name string, reads ...func(ctx context.Context) error) error {
	budget, ok := ctx.Value(readBudgetKey{}).(readBudget)
	if !ok || len(reads) < 2 {
		for _, read := range reads {
			if err := read(ctx); err != nil {
				return err
			}
		}
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		first    error
		panicked *readPanic
	)
	fail := func(err error, p *readPanic) {
		mu.Lock()
		defer mu.Unlock()
		if first == nil && panicked == nil {
			cancel()
		}
		if first == nil {
			first = err
		}
		if panicked == nil {
			panicked = p
		}
	}
	for _, read := range reads {
		if err := ctx.Err(); err != nil {
			fail(err, nil) // the first error when ctx ended from outside
			break
		}
		select {
		case budget <- struct{}{}:
			wg.Add(1)
			Go(ctx, name, nil, func(ctx context.Context) {
				defer wg.Done()
				defer func() { <-budget }()
				defer func() {
					if p := recover(); p != nil {
						fail(nil, &readPanic{value: p, stack: debug.Stack()})
					}
				}()
				if err := read(ctx); err != nil {
					fail(err, nil)
				}
			})
		default:
			if err := read(ctx); err != nil {
				fail(err, nil)
			}
		}
	}
	wg.Wait()
	if panicked != nil {
		panic(panicked)
	}
	return first
}

// readPanic is the panic of a read that Concurrently ran in a goroutine, raised again in the
// goroutine that called it.
type readPanic struct {
	value any
	stack []byte
}

func (p *readPanic) Error() string { return fmt.Sprintf("%v\n\n%s", p.value, p.stack) }
