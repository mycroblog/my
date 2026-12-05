// SPDX-License-Identifier: AGPL-3.0-only

package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
)

// readsInFlight returns n reads that each hold their slot for a second of the bubble's time, and
// a function that tells the most of them in flight at once and the order in which they started.
func readsInFlight(n int) (reads []func(context.Context) error, result func() (most int, order string)) {
	var (
		mu       sync.Mutex
		now, top int
		started  []int
	)
	for i := range n {
		reads = append(reads, func(ctx context.Context) error {
			mu.Lock()
			now++
			top = max(top, now)
			started = append(started, i)
			mu.Unlock()
			defer func() {
				mu.Lock()
				now--
				mu.Unlock()
			}()
			select {
			case <-time.After(time.Second):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}
	return reads, func() (int, string) {
		mu.Lock()
		defer mu.Unlock()
		return top, fmt.Sprint(started)
	}
}

// TestReadTogetherOnThePoolRunsWithinTheBudget: on the pool, the reads run at once as far as the
// budget of the context allows, and in turn without one.
func TestReadTogetherOnThePoolRunsWithinTheBudget(t *testing.T) {
	db := newTestDB(t, uow.Options{})
	synctest.Test(t, func(t *testing.T) {
		reads, result := readsInFlight(6)
		if err := db.ReadTogether(kernel.WithConcurrentReads(t.Context(), 3), "test", reads...); err != nil {
			t.Fatalf("ReadTogether = %v", err)
		}
		if most, _ := result(); most < 2 || most > 3 {
			t.Errorf("reads in flight at most %d with a budget of 3, want 2 or 3", most)
		}

		reads, result = readsInFlight(4)
		if err := db.ReadTogether(t.Context(), "test", reads...); err != nil {
			t.Fatalf("ReadTogether without a budget = %v", err)
		}
		if most, order := result(); most != 1 || order != "[0 1 2 3]" {
			t.Errorf("without a budget: in flight at most %d, started %s; want 1, in order", most, order)
		}
	})
}

// TestReadTogetherInATransactionRunsInTurn: the reads of a copy that In made run in turn, in
// order, even when the context carries a budget: the transaction's one connection runs one
// statement at a time.
func TestReadTogetherInATransactionRunsInTurn(t *testing.T) {
	db := newTestDB(t, uow.Options{})
	err := db.Tx(t.Context(), func(tx uow.Tx) error {
		in, err := db.In(tx)
		if err != nil {
			return err
		}
		synctest.Test(t, func(t *testing.T) {
			reads, result := readsInFlight(5)
			if err := in.ReadTogether(kernel.WithConcurrentReads(t.Context(), 4), "test", reads...); err != nil {
				t.Fatalf("ReadTogether = %v", err)
			}
			if most, order := result(); most != 1 || order != "[0 1 2 3 4]" {
				t.Errorf("in a transaction: in flight at most %d, started %s; want 1, in order", most, order)
			}

			boom := errors.New("boom")
			var after bool
			err := in.ReadTogether(kernel.WithConcurrentReads(t.Context(), 4), "test",
				func(context.Context) error { return boom },
				func(context.Context) error { after = true; return nil },
			)
			if !errors.Is(err, boom) || after {
				t.Errorf("in a transaction: ReadTogether = %v, read after the error %v; want boom and no read after it", err, after)
			}
		})
		return nil
	})
	if err != nil {
		t.Fatalf("Tx = %v", err)
	}
}
