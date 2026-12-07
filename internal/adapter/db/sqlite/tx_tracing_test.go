// SPDX-License-Identifier: AGPL-3.0-only

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/db/sqlite/accountgen"

	"github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/pkg/testkit"
)

const txSpan = "my.db.transaction"

// childNames returns the names of the spans whose parent is the span parentID, in the order
// they started.
func childNames(tr *testkit.Tracer, parentID string) []string {
	var names []string
	for _, s := range tr.Spans() {
		if s.ParentID == parentID {
			names = append(names, s.Name)
		}
	}
	return names
}

// wantAttempts checks that tr holds one transaction span per element of want, each a root with
// exactly the children named there, and that every span ended. It returns the transaction spans.
func wantAttempts(t *testing.T, tr *testkit.Tracer, want ...[]string) []testkit.RecordedSpan {
	t.Helper()
	txs := tr.Named(txSpan)
	if len(txs) != len(want) {
		t.Fatalf("%d transaction spans, want %d: %+v", len(txs), len(want), tr.Spans())
	}
	for i, w := range want {
		s := txs[i]
		if s.ParentID != "" {
			t.Errorf("attempt %d has parent %q, want a root (the caller holds no span)", i+1, s.ParentID)
		}
		if got := childNames(tr, s.SpanID); !slices.Equal(got, w) {
			t.Errorf("children of attempt %d = %q, want %q", i+1, got, w)
		}
	}
	for _, s := range tr.Spans() {
		if !s.Ended {
			t.Errorf("span %s did not end", s.Name)
		}
	}
	if err := tr.Err(); err != nil {
		t.Error(err)
	}
	return txs
}

func newTracedDB(t *testing.T, opts uow.Options) (*DB, *testkit.Tracer) {
	t.Helper()
	db, _ := newTestDB(t, "", opts)
	tr := testkit.NewTracer()
	db.SetTracer(tr)
	return db, tr
}

// TestTracingParentsTheStatementsOfATxOnItsAttempt checks that the queries of a Tx, run on a
// context without the attempt's span, and its BEGIN and COMMIT are children of the attempt's span
// (#3877).
func TestTracingParentsTheStatementsOfATxOnItsAttempt(t *testing.T) {
	t.Parallel()
	db, tr := newTracedDB(t, uow.Options{})
	ctx := context.Background()
	if err := db.Tx(ctx, func(tx uow.Tx) error {
		q, err := probeQueries(db, tx)
		if err != nil {
			return err
		}
		return insertProbe(ctx, q, testkit.NamedID("alice"))
	}); err != nil {
		t.Fatal(err)
	}
	txs := wantAttempts(t, tr, []string{"BEGIN", "InsertUser", "COMMIT"})
	if txs[0].ErrorType != "" {
		t.Errorf("error type = %q, want none", txs[0].ErrorType)
	}
}

// TestTracingParentsTheRollbackOfAFailedTxOnItsAttempt checks that the ROLLBACK of a Tx whose
// function fails is a child of the attempt's span, with the queries before it (#3877).
func TestTracingParentsTheRollbackOfAFailedTxOnItsAttempt(t *testing.T) {
	t.Parallel()
	db, tr := newTracedDB(t, uow.Options{})
	ctx := context.Background()
	boom := errors.New("boom")
	err := db.Tx(ctx, func(tx uow.Tx) error {
		q, err := probeQueries(db, tx)
		if err != nil {
			return err
		}
		if err := insertProbe(ctx, q, testkit.NamedID("alice")); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Tx = %v, want %v", err, boom)
	}
	wantAttempts(t, tr, []string{"BEGIN", "InsertUser", "ROLLBACK"})
}

// TestTracingParentsTheStatementsOfAReadOnItsAttempt checks the same of Read, which ends with a
// ROLLBACK (#3877).
func TestTracingParentsTheStatementsOfAReadOnItsAttempt(t *testing.T) {
	t.Parallel()
	db, tr := newTracedDB(t, uow.Options{})
	ctx := context.Background()
	if err := db.Read(ctx, func(tx uow.Tx) error {
		q, err := db.QueryTx(tx)
		if err != nil {
			return err
		}
		_, err = accountgen.New(q).CountLocalAccounts(ctx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	wantAttempts(t, tr, []string{"BEGIN", "CountLocalAccounts", "ROLLBACK"})
}

// TestTracingKeepsASpanPerRetriedAttempt checks that every attempt of a retried Tx has a span of
// its own, with its own queries and the statement that ended it (#3877).
func TestTracingKeepsASpanPerRetriedAttempt(t *testing.T) {
	t.Parallel()
	db, tr := newTracedDB(t, uow.Options{Retry: uow.RetryPolicy{BaseDelay: time.Nanosecond, MaxDelay: time.Nanosecond}})
	ctx := context.Background()
	attempts := 0
	if err := db.Tx(ctx, func(tx uow.Tx) error {
		attempts++
		q, err := probeQueries(db, tx)
		if err != nil {
			return err
		}
		if err := insertProbe(ctx, q, testkit.NamedID("alice")); err != nil {
			return err
		}
		if attempts == 1 {
			return uow.MarkRetryable(errors.New("conflict"))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	txs := wantAttempts(t, tr,
		[]string{"BEGIN", "InsertUser", "ROLLBACK"},
		[]string{"BEGIN", "InsertUser", "COMMIT"},
	)
	if txs[0].SpanID == txs[1].SpanID {
		t.Errorf("both attempts have span %s", txs[0].SpanID)
	}
	if txs[0].ErrorType == "" || txs[1].ErrorType != "" {
		t.Errorf("error types = %q, %q, want the failed attempt marked and the committed one not", txs[0].ErrorType, txs[1].ErrorType)
	}
}

// TestTracingEndsATransactionThatFindsNothingWithoutAnError checks that a Tx or Read whose
// function returns a module's not found, or no rows, ends its span without an error type, and
// that any other error still marks it (#3878).
func TestTracingEndsATransactionThatFindsNothingWithoutAnError(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"account not found", fmt.Errorf("lookup: %w", account.ErrNotFound), ""},
		{"content not found", content.ErrNotFound, ""},
		{"no rows", fmt.Errorf("lookup: %w", sql.ErrNoRows), ""},
		{"other error", errors.New("boom"), "_OTHER"},
	} {
		for _, run := range []struct {
			name string
			fn   func(*DB, context.Context, func(uow.Tx) error) error
		}{
			{"Tx", (*DB).Tx},
			{"Read", (*DB).Read},
		} {
			t.Run(run.name+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				db, tr := newTracedDB(t, uow.Options{})
				err := run.fn(db, context.Background(), func(uow.Tx) error { return tc.err })
				if !errors.Is(err, tc.err) {
					t.Fatalf("%s = %v, want %v", run.name, err, tc.err)
				}
				txs := tr.Named(txSpan)
				if len(txs) != 1 || !txs[0].Ended || txs[0].ErrorType != tc.want {
					t.Errorf("transaction spans = %+v, want one ended with error type %q", txs, tc.want)
				}
			})
		}
	}
}

// TestTracingMarksATransactionWhoseCommitFails checks that a Tx whose COMMIT fails ends its span
// with an error type, that the COMMIT is a child of the attempt's span, and that no ROLLBACK
// follows it (#3877, #3878). A deferred foreign key that the transaction violates fails the
// COMMIT; the table it creates goes with the transaction.
func TestTracingMarksATransactionWhoseCommitFails(t *testing.T) {
	t.Parallel()
	db, tr := newTracedDB(t, uow.Options{})
	ctx := context.Background()
	err := db.Tx(ctx, func(tx uow.Tx) error {
		q, err := db.QueryTx(tx)
		if err != nil {
			return err
		}
		for _, stmt := range []string{
			"CREATE TABLE probe_parent (id INTEGER PRIMARY KEY)",
			"CREATE TABLE probe_child (parent INTEGER REFERENCES probe_parent (id) DEFERRABLE INITIALLY DEFERRED)",
			"INSERT INTO probe_child (parent) VALUES (1)",
		} {
			if _, err := q.ExecContext(ctx, stmt); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		t.Fatal("Tx = nil, want the failed commit")
	}
	txs := tr.Named(txSpan)
	if len(txs) != 1 || !txs[0].Ended || txs[0].ErrorType == "" {
		t.Fatalf("transaction spans = %+v, want one ended with an error type", txs)
	}
	children := childNames(tr, txs[0].SpanID)
	if len(children) == 0 || children[0] != "BEGIN" || children[len(children)-1] != "COMMIT" {
		t.Errorf("children of the attempt = %q, want BEGIN first and the failed COMMIT last", children)
	}
	if spans := tr.Named("ROLLBACK"); len(spans) != 0 {
		t.Errorf("ROLLBACK spans = %+v, want none after a failed COMMIT", spans)
	}
}
