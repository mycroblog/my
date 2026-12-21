// SPDX-License-Identifier: AGPL-3.0-only

package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mycroblog/my/internal/adapter/db/schemaapply"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/pkg/testkit/pgtest"
	"github.com/mycroblog/my/schema"
)

// query returns the first column of the rows of sql on the database at url.
func query(t *testing.T, url, sql string) []string {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(ctx) }()
	rows, err := c.Query(ctx, sql)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// columns lists the tables and the columns of the public schema, "t" and "t.c".
func columns(t *testing.T, url string) []string {
	t.Helper()
	return query(t, url, `SELECT table_name::text FROM information_schema.tables WHERE table_schema = 'public'
		UNION ALL SELECT table_name || '.' || column_name FROM information_schema.columns WHERE table_schema = 'public'
		ORDER BY 1`)
}

// tempSchemas lists the temporary schemas of ApplySchema left in the database at url.
func tempSchemas(t *testing.T, url string) []string {
	t.Helper()
	return query(t, url, "SELECT nspname::text FROM pg_namespace WHERE nspname LIKE 'schemycro\\_%'")
}

func mustApply(t *testing.T, url, ddl string, opts schemaapply.Options) schemaapply.Result {
	t.Helper()
	r, err := applySchema(t.Context(), url, "", ddl, opts)
	if err != nil {
		t.Fatalf("applySchema: %v", err)
	}
	return r
}

// assertSynced checks that a dry run on the database at url, building the desired schema in the
// database of devURL, plans nothing: the apply left no difference from the PostgreSQL schema.
func assertSynced(t *testing.T, url, devURL string) {
	t.Helper()
	r, err := applySchema(t.Context(), url, devURL, schema.Postgres, schemaapply.Options{DryRun: true})
	if err != nil {
		t.Fatalf("applySchema -dry-run: %v", err)
	}
	if len(r.Statements) > 0 {
		t.Errorf("a dry run after the apply plans %q, want nothing", r.Statements)
	}
}

func TestApplySchemaToAnEmptyDatabase(t *testing.T) {
	pgtest.RequireRealServer(t)
	url := pgtest.NewEmptyDatabase(t)
	r, err := ApplySchema(t.Context(), url, "", schema.Postgres, schemaapply.Options{})
	if err != nil {
		t.Fatalf("ApplySchema: %v", err)
	}
	if !r.Applied || len(r.Statements) == 0 || len(r.Drops) > 0 {
		t.Fatalf("ApplySchema on an empty database = %+v, want the statements applied with nothing dropped", r)
	}
	if got := query(t, url, "SELECT extname::text FROM pg_extension WHERE extname = 'pg_trgm'"); len(got) != 0 {
		t.Error("the schema needs no extension, but pg_trgm was created")
	}
	if got := tempSchemas(t, url); len(got) > 0 {
		t.Errorf("temporary schemas remain: %q", got)
	}
	assertSynced(t, url, pgtest.NewEmptyDatabase(t))
	db, err := Open(t.Context(), url, uow.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ready(t.Context(), schema.Tables(schema.Postgres)); err != nil {
		t.Errorf("Ready after the apply: %v", err)
	}

	again, err := ApplySchema(t.Context(), url, "", schema.Postgres, schemaapply.Options{})
	if err != nil {
		t.Fatalf("ApplySchema again: %v", err)
	}
	if again.Applied || len(again.Statements) > 0 {
		t.Errorf("ApplySchema on an applied database = %+v, want nothing to do", again)
	}
}

func TestApplySchemaWithADevDatabase(t *testing.T) {
	pgtest.RequireRealServer(t)
	url, devURL := pgtest.NewEmptyDatabase(t), pgtest.NewEmptyDatabase(t)
	r, err := ApplySchema(t.Context(), url, devURL, schema.Postgres, schemaapply.Options{})
	if err != nil || !r.Applied {
		t.Fatalf("ApplySchema with a dev database = %+v, %v; want it applied", r, err)
	}
	if got := tempSchemas(t, devURL); len(got) > 0 {
		t.Errorf("temporary schemas remain in the dev database: %q", got)
	}
	if got := tempSchemas(t, url); len(got) > 0 {
		t.Errorf("the target holds a temporary schema: %q", got)
	}
	if got := columns(t, devURL); len(got) > 0 {
		t.Errorf("the dev database's public schema holds %q", got)
	}
	again, err := ApplySchema(t.Context(), url, devURL, schema.Postgres, schemaapply.Options{})
	if err != nil || len(again.Statements) > 0 {
		t.Errorf("ApplySchema again = %+v, %v; want nothing to do", again, err)
	}
}

// A URL the server starts on must also apply the schema: PostgreSQL refuses a startup parameter
// it does not know, which is what pool_max_conns becomes unless it is taken out first.
func TestApplySchemaTakesTheParametersOfThePool(t *testing.T) {
	pgtest.RequireRealServer(t)
	url, devURL := pgtest.NewEmptyDatabase(t), pgtest.NewEmptyDatabase(t)
	t.Log(query(t, url, "SELECT version()"))
	const params = "pool_max_conns=4&pool_min_conns=1&pool_max_conn_lifetime=1h"
	r, err := ApplySchema(t.Context(), withParams(url, params), withParams(devURL, params), schema.Postgres, schemaapply.Options{})
	if err != nil || !r.Applied {
		t.Fatalf("ApplySchema = %+v, %v; want it applied", r, err)
	}
}

func TestOpenSQLRefusesAnInvalidPoolSetting(t *testing.T) {
	_, err := openSQL("postgres://my:secret@127.0.0.1/my?pool_max_conns=many", "database_url")
	if err == nil {
		t.Fatal("openSQL accepted what the server refuses")
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("the error quotes the password: %q", err)
	}
}

// withParams adds parameters to the query of a URL.
func withParams(url, params string) string {
	if strings.Contains(url, "?") {
		return url + "&" + params
	}
	return url + "?" + params
}

func TestApplySchemaAddsAColumn(t *testing.T) {
	pgtest.RequireRealServer(t)
	url := pgtest.NewEmptyDatabase(t)
	mustApply(t, url, schema.Postgres, schemaapply.Options{})
	table := schema.Tables(schema.Postgres)[0]
	r := mustApply(t, url, schema.Postgres+"\nALTER TABLE "+table+" ADD COLUMN probe_added text;\n", schemaapply.Options{})
	if !r.Applied || len(r.Drops) > 0 {
		t.Fatalf("applying an added column = %+v, want it applied with nothing dropped", r)
	}
	if !slices.Contains(columns(t, url), table+".probe_added") {
		t.Errorf("the column %s.probe_added is missing after the apply", table)
	}
}

func TestApplySchemaChangesTheExpressionOfACheck(t *testing.T) {
	pgtest.RequireRealServer(t)
	url := pgtest.NewEmptyDatabase(t)
	probe := func(values string) string {
		return schema.Postgres + "\nCREATE TABLE probe_kinds (kind text NOT NULL CONSTRAINT probe_kinds_kind_check CHECK (kind IN (" + values + ")));\n"
	}
	mustApply(t, url, probe("'a'"), schemaapply.Options{})
	r := mustApply(t, url, probe("'a', 'b'"), schemaapply.Options{})
	if !r.Applied || len(r.Drops) > 0 {
		t.Fatalf("applying a changed CHECK = %+v, want it applied with nothing dropped", r)
	}
	def := query(t, url, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'probe_kinds_kind_check'")
	if len(def) != 1 || !strings.Contains(def[0], "'b'") {
		t.Errorf("the CHECK after the apply = %q, want one that allows 'b'", def)
	}
	if again := mustApply(t, url, probe("'a', 'b'"), schemaapply.Options{}); len(again.Statements) > 0 {
		t.Errorf("ApplySchema after the change = %+v, want nothing to do", again)
	}
}

func TestApplySchemaRefusesDropsUnlessAllowed(t *testing.T) {
	pgtest.RequireRealServer(t)
	url := pgtest.NewEmptyDatabase(t)
	table := schema.Tables(schema.Postgres)[0]
	mustApply(t, url, schema.Postgres+"\nCREATE TABLE probe_extra (id bigint PRIMARY KEY);\nALTER TABLE "+table+" ADD COLUMN probe_extra text;\n", schemaapply.Options{})
	before := columns(t, url)

	r, err := ApplySchema(t.Context(), url, "", schema.Postgres, schemaapply.Options{})
	var de *schemaapply.DestructiveError
	if !errors.As(err, &de) {
		t.Fatalf("ApplySchema of drops without AllowDestructive: err = %v, want a DestructiveError", err)
	}
	if want := []string{"table probe_extra", "column " + table + ".probe_extra"}; !slices.Equal(slices.Sorted(slices.Values(de.Drops)), slices.Sorted(slices.Values(want))) {
		t.Errorf("Drops = %q, want %q", de.Drops, want)
	}
	if r.Applied {
		t.Error("Applied is true for a refused plan")
	}
	if after := columns(t, url); !slices.Equal(after, before) {
		t.Errorf("the refused apply changed the database:\nbefore %q\nafter  %q", before, after)
	}

	r, err = ApplySchema(t.Context(), url, "", schema.Postgres, schemaapply.Options{AllowDestructive: true})
	if err != nil || !r.Applied {
		t.Fatalf("ApplySchema with AllowDestructive = %+v, %v; want it applied", r, err)
	}
	after := columns(t, url)
	if slices.Contains(after, "probe_extra") || slices.Contains(after, table+".probe_extra") {
		t.Errorf("the dropped table and column remain: %q", after)
	}
}

func TestApplySchemaDryRunChangesNothing(t *testing.T) {
	pgtest.RequireRealServer(t)
	url := pgtest.NewEmptyDatabase(t)
	r, err := ApplySchema(t.Context(), url, "", schema.Postgres, schemaapply.Options{DryRun: true})
	if err != nil {
		t.Fatalf("ApplySchema dry run: %v", err)
	}
	if r.Applied || len(r.Statements) == 0 {
		t.Fatalf("dry run = %+v, want the plan's statements and nothing applied", r)
	}
	if got := columns(t, url); len(got) > 0 {
		t.Errorf("the dry run created %q", got)
	}
	if got := tempSchemas(t, url); len(got) > 0 {
		t.Errorf("temporary schemas remain: %q", got)
	}
}

func TestApplySchemaDropsTheTemporarySchemaOnFailure(t *testing.T) {
	pgtest.RequireRealServer(t)
	url := pgtest.NewEmptyDatabase(t)
	if _, err := applySchema(t.Context(), url, "", schema.Postgres+"\nCREATE TABLE probe_broken (id no_such_type);\n", schemaapply.Options{}); err == nil {
		t.Fatal("applySchema of a broken schema succeeded")
	}
	if got := tempSchemas(t, url); len(got) > 0 {
		t.Errorf("temporary schemas remain after the failure: %q", got)
	}
	if got := columns(t, url); len(got) > 0 {
		t.Errorf("the failed run created %q", got)
	}
}

func TestApplySchemaRollsBackAFailedPlan(t *testing.T) {
	pgtest.RequireRealServer(t)
	url := pgtest.NewEmptyDatabase(t)
	mustApply(t, url, schema.Postgres, schemaapply.Options{})
	table := schema.Tables(schema.Postgres)[0]
	ctx := context.WithoutCancel(t.Context())
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(ctx) }()
	// A row that a new NOT NULL column without a default cannot take, after the plan has added
	// the other column.
	if _, err := c.Exec(ctx, "CREATE TABLE zz_probe_rows (id bigint PRIMARY KEY); INSERT INTO zz_probe_rows VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	_, err = applySchema(t.Context(), url, "", schema.Postgres+
		"\nCREATE TABLE zz_probe_rows (id bigint PRIMARY KEY, v text NOT NULL);\nALTER TABLE "+table+" ADD COLUMN probe_added text;\n",
		schemaapply.Options{})
	if err == nil {
		t.Fatal("applySchema of a column that the rows cannot take succeeded")
	}
	if got := columns(t, url); slices.Contains(got, table+".probe_added") || slices.Contains(got, "zz_probe_rows.v") {
		t.Errorf("the failed apply left a part of the plan: %q", got)
	}
}

func TestApplySchemaConcurrently(t *testing.T) {
	pgtest.RequireRealServer(t)
	url := pgtest.NewEmptyDatabase(t)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = ApplySchema(t.Context(), url, "", schema.Postgres, schemaapply.Options{})
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("run %d: %v", i, err)
		}
	}
	r, err := ApplySchema(t.Context(), url, "", schema.Postgres, schemaapply.Options{DryRun: true})
	if err != nil || len(r.Statements) > 0 {
		t.Errorf("the plan after both runs = %+v, %v; want none", r, err)
	}
	if got := tempSchemas(t, url); len(got) > 0 {
		t.Errorf("temporary schemas remain: %q", got)
	}
}

// A value added to a CHECK, and an index, change a table that holds rows without blocking its
// writes: the check is added NOT VALID and validated after the commit, and the index is built
// concurrently. A plan that may drop something keeps to one transaction.
func TestApplySchemaOnline(t *testing.T) {
	pgtest.RequireRealServer(t)
	url := pgtest.NewEmptyDatabase(t)
	const before = "CREATE TABLE probe_online (k text NOT NULL CHECK (k IN ('a')));\n"
	mustApply(t, url, before, schemaapply.Options{})
	query(t, url, "INSERT INTO probe_online (k) SELECT 'a' FROM generate_series(1, 100)")

	const after = "CREATE TABLE probe_online (k text NOT NULL CHECK (k IN ('a', 'b')));\nCREATE INDEX probe_online_k ON probe_online (k);\n"
	r := mustApply(t, url, after, schemaapply.Options{})
	if !r.Applied {
		t.Fatalf("the online plan = %+v, want it applied", r)
	}
	if !slices.ContainsFunc(r.Statements, func(s string) bool { return strings.HasSuffix(s, "NOT VALID") }) {
		t.Errorf("the transaction does not add the check NOT VALID: %q", r.Statements)
	}
	for _, want := range []string{"VALIDATE CONSTRAINT", "CREATE INDEX CONCURRENTLY"} {
		if !slices.ContainsFunc(r.AfterCommit, func(s string) bool { return strings.Contains(s, want) }) {
			t.Errorf("nothing after the commit has %q: %q", want, r.AfterCommit)
		}
	}
	if got := query(t, url, "SELECT convalidated::text FROM pg_constraint WHERE conrelid = 'probe_online'::regclass AND contype = 'c'"); !slices.Equal(got, []string{"true"}) {
		t.Errorf("the check is validated: %q, want [true]", got)
	}
	if got := query(t, url, "SELECT indisvalid::text FROM pg_index WHERE indexrelid = 'probe_online_k'::regclass"); !slices.Equal(got, []string{"true"}) {
		t.Errorf("the index is valid: %q, want [true]", got)
	}
	if again := mustApply(t, url, after, schemaapply.Options{}); len(again.Statements)+len(again.AfterCommit) > 0 {
		t.Errorf("ApplySchema again = %+v, want nothing to do", again)
	}

	const wider = "CREATE TABLE probe_online (k text NOT NULL CHECK (k IN ('a', 'b', 'c')));\nCREATE INDEX probe_online_k ON probe_online (k);\n"
	r = mustApply(t, url, wider, schemaapply.Options{AllowDestructive: true})
	if !r.Applied || len(r.AfterCommit) > 0 || slices.ContainsFunc(r.Statements, func(s string) bool { return strings.Contains(s, "NOT VALID") }) {
		t.Errorf("with -allow-destructive = %+v, want one transaction", r)
	}
}
