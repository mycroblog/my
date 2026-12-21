// SPDX-License-Identifier: AGPL-3.0-only

// Package schemaapply is what the SQLite and PostgreSQL adapters share to apply the embedded
// desired-state schema with schemycro (`my schema apply`, ADR-0023 §10): the plan, and the refusal
// of destructive changes. The dialect packages stay in the adapters, so that the build tags
// no_sqlite and no_postgres leave them out.
//
// A change counts as destructive by its kind (schemycro's Change.Destructive: a dropped table,
// column or attribute, a virtual table dropped or created again), never by the SQL of the plan:
// SQLite rebuilds a table with DROP TABLE without losing any row.
package schemaapply

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/mycroblog/schemycro"
)

// Options are the flags of `my schema apply`.
type Options struct {
	// DryRun plans the changes and applies none.
	DryRun bool
	// AllowDestructive applies a plan that drops a table or a column.
	AllowDestructive bool
}

// Result is what one run planned and did.
type Result struct {
	// Statements are the SQL statements of the plan's transaction, in order; none when the
	// database matches the schema.
	Statements []string
	// AfterCommit are the statements of an online plan of PostgreSQL that run one by one after
	// the transaction commits, without blocking the tables they change: the validation of a check,
	// an index built concurrently. A failure among them leaves what ran before it, and the next
	// run finishes the rest.
	AfterCommit []string
	// Drops name what the plan drops ("table t", "column t.c"), in the order of the changes.
	Drops []string
	// Applied reports whether the statements ran (and committed).
	Applied bool
}

// DestructiveError is the refusal of a plan that drops something without
// Options.AllowDestructive. Nothing ran.
type DestructiveError struct {
	Drops []string
}

func (e *DestructiveError) Error() string {
	return "the plan drops " + strings.Join(e.Drops, ", ")
}

// Drops names what the destructive changes of changes (Change.Destructive) lose: tables, the
// columns of the tables that remain, attributes of composite types, and virtual tables dropped
// or created again. A destructive kind it does not name is described by Change.String.
func Drops(changes []schemycro.Change) []string {
	var out []string
	for _, c := range changes {
		if !c.Destructive() {
			continue
		}
		switch c.Kind {
		case schemycro.DropTable:
			out = append(out, "table "+c.Table)
		case schemycro.DropColumn:
			out = append(out, "column "+c.Table+"."+c.Object)
		case schemycro.DropTypeAttribute:
			out = append(out, "attribute "+c.Table+"."+c.Object)
		case schemycro.DropVirtualTable, schemycro.ChangeVirtualTable:
			out = append(out, "virtual table "+c.Table)
		default:
			out = append(out, c.String())
		}
	}
	return out
}

// Run inspects the database of conn with d, plans the changes that bring it to desired, and,
// unless there are none, opts.DryRun is set, or the plan is destructive without
// opts.AllowDestructive, applies them on conn: in one transaction, and for an online plan the
// statements after it.
func Run(ctx context.Context, d schemycro.Dialect, conn *sql.Conn, desired *schemycro.Schema, opts Options) (Result, error) {
	current, err := d.Inspect(ctx, conn)
	if err != nil {
		return Result{}, fmt.Errorf("inspect: %w", err)
	}
	plan, err := d.Plan(current, desired)
	if err != nil {
		return Result{}, fmt.Errorf("plan: %w", err)
	}
	if len(plan.Statements)+len(plan.AfterCommit) == 0 {
		return Result{}, nil
	}
	r := Result{Statements: plan.Statements, AfterCommit: plan.AfterCommit, Drops: Drops(plan.Changes)}
	if opts.DryRun {
		return r, nil
	}
	if len(r.Drops) > 0 && !opts.AllowDestructive {
		return r, &DestructiveError{Drops: r.Drops}
	}
	if err := d.Apply(ctx, conn, plan); err != nil {
		return r, fmt.Errorf("apply: %w", err)
	}
	r.Applied = true
	return r, nil
}
