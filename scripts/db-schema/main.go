// SPDX-License-Identifier: AGPL-3.0-only

// Command db-schema checks and resets development databases with schemycro (ADR-0023 §2, §6), for
// the tasks of tasks/db.yml:
//
//	go run ./scripts/db-schema lint -dialect sqlite|postgres [-dev-url URL] -base-dir DIR -target-dir DIR [-allow-destructive]
//	go run ./scripts/db-schema clean -dialect sqlite|postgres -url URL
//
// lint compares the schema of the .sql files of base-dir with the one of target-dir, both read in
// name order. It applies the base to a scratch database (in memory on SQLite; a schema of its own,
// dropped at the end, in the database of dev-url on PostgreSQL), plans and applies the target on
// top of it, and checks that nothing is left to apply. It fails when the change does not apply, or
// when it is not additive (class A of ADR-0023 §5) unless -allow-destructive is given.
//
// clean drops every table of the database of url: the file on SQLite, the tables of the current
// schema on PostgreSQL.
//
// Exit status: 0 on success, 1 when the change is refused or does not apply, 2 on a usage error.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/mycroblog/schemycro"
	schemycropg "github.com/mycroblog/schemycro/postgres"
	schemycrosqlite "github.com/mycroblog/schemycro/sqlite"
	_ "modernc.org/sqlite"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: db-schema lint|clean [flags]")
		return 2
	}
	fs := flag.NewFlagSet("db-schema "+args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	dialect := fs.String("dialect", "", "sqlite or postgres")
	switch args[0] {
	case "lint":
		devURL := fs.String("dev-url", "", "PostgreSQL: a database where the lint may create a schema")
		baseDir := fs.String("base-dir", "", "the .sql files of the base schema")
		targetDir := fs.String("target-dir", "", "the .sql files of the schema to check")
		allow := fs.Bool("allow-destructive", false, "report a change that is not additive without failing on it")
		if err := fs.Parse(args[1:]); err != nil || *baseDir == "" || *targetDir == "" || !validDialect(*dialect) ||
			(*dialect == "postgres" && *devURL == "") {
			_, _ = fmt.Fprintln(stderr, "usage: db-schema lint -dialect sqlite|postgres [-dev-url URL] -base-dir DIR -target-dir DIR [-allow-destructive]")
			return 2
		}
		return lint(ctx, *dialect, *devURL, *baseDir, *targetDir, *allow, stdout, stderr)
	case "clean":
		url := fs.String("url", "", "the database to clean")
		if err := fs.Parse(args[1:]); err != nil || *url == "" || !validDialect(*dialect) {
			_, _ = fmt.Fprintln(stderr, "usage: db-schema clean -dialect sqlite|postgres -url URL")
			return 2
		}
		if err := clean(ctx, *dialect, *url); err != nil {
			_, _ = fmt.Fprintf(stderr, "db-schema clean: %v\n", err)
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "db-schema: unknown subcommand %q; want lint or clean\n", args[0])
		return 2
	}
}

func validDialect(d string) bool { return d == "sqlite" || d == "postgres" }

// readDDL concatenates the .sql files of dir in name order.
func readDDL(dir string) (string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return "", err
	}
	slices.Sort(files)
	var b strings.Builder
	for _, f := range files {
		data, err := os.ReadFile(f) //nolint:gosec // G304: a schema file the task names
		if err != nil {
			return "", err
		}
		b.Write(data)
		b.WriteString("\n")
	}
	return b.String(), nil
}

// scratch is a database to apply the base to: d works on its tables through conn.
type scratch struct {
	d     schemycro.Dialect
	conn  *sql.Conn
	close func()
}

// newScratch runs baseDDL on a new scratch database and returns it with a function that builds
// the desired schema of a DDL with the same dialect.
func newScratch(ctx context.Context, dialect, devURL, baseDDL string) (*scratch, func(string) (*schemycro.Schema, error), error) {
	suffix := make([]byte, 8)
	_, _ = rand.Read(suffix)
	id := hex.EncodeToString(suffix)
	if dialect == "sqlite" {
		d := schemycrosqlite.New()
		base, err := memoryConn(ctx, "dblint-base-"+id)
		if err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(baseDDL) != "" {
			if _, err := base.conn.ExecContext(ctx, baseDDL); err != nil {
				base.close()
				return nil, nil, fmt.Errorf("the base schema: %w", err)
			}
		}
		desired := func(ddl string) (*schemycro.Schema, error) {
			dev, err := memoryConn(ctx, "dblint-target-"+id)
			if err != nil {
				return nil, err
			}
			defer dev.close()
			return d.Desired(ctx, dev.conn, ddl)
		}
		return &scratch{d: d, conn: base.conn, close: base.close}, desired, nil
	}
	db, err := sql.Open("pgx", devURL)
	if err != nil {
		return nil, nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	name := "db_lint_" + id
	closeAll := func() {
		_, _ = conn.ExecContext(context.WithoutCancel(ctx), `DROP SCHEMA IF EXISTS "`+name+`" CASCADE`)
		_ = conn.Close()
		_ = db.Close()
	}
	if _, err := conn.ExecContext(ctx, `CREATE SCHEMA "`+name+`"; SET search_path TO "`+name+`", public`); err != nil {
		closeAll()
		return nil, nil, err
	}
	if strings.TrimSpace(baseDDL) != "" {
		if _, err := conn.ExecContext(ctx, baseDDL); err != nil {
			closeAll()
			return nil, nil, fmt.Errorf("the base schema: %w", err)
		}
	}
	d := schemycropg.New(name)
	desired := func(ddl string) (*schemycro.Schema, error) { return d.Desired(ctx, conn, ddl) }
	return &scratch{d: d, conn: conn, close: closeAll}, desired, nil
}

// memoryConn opens a new in-memory SQLite database on one connection.
func memoryConn(ctx context.Context, name string) (*scratch, error) {
	db, err := sql.Open("sqlite", "file:"+name+"?mode=memory")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &scratch{conn: conn, close: func() { _ = conn.Close(); _ = db.Close() }}, nil
}

func lint(ctx context.Context, dialect, devURL, baseDir, targetDir string, allow bool, stdout, stderr io.Writer) int {
	baseDDL, err := readDDL(baseDir)
	if err == nil {
		var targetDDL string
		if targetDDL, err = readDDL(targetDir); err == nil {
			return lintDDL(ctx, dialect, devURL, baseDDL, targetDDL, allow, stdout, stderr)
		}
	}
	_, _ = fmt.Fprintf(stderr, "db:lint (%s): %v\n", dialect, err)
	return 1
}

func lintDDL(ctx context.Context, dialect, devURL, baseDDL, targetDDL string, allow bool, stdout, stderr io.Writer) int {
	fail := func(what string, err error) int {
		_, _ = fmt.Fprintf(stderr, "db:lint (%s): %s:\n  %v\n", dialect, what, err)
		return 1
	}
	s, desired, err := newScratch(ctx, dialect, devURL, baseDDL)
	if err != nil {
		return fail("the base schema does not apply", err)
	}
	defer s.close()
	base, err := s.d.Inspect(ctx, s.conn)
	if err != nil {
		return fail("inspect the base", err)
	}
	target, err := desired(targetDDL)
	if err != nil {
		return fail("the schema does not apply on an empty database", err)
	}
	plan, err := s.d.Plan(base, target)
	if err != nil {
		return fail("the change does not apply on top of the base", err)
	}
	if len(plan.Changes) == 0 {
		_, _ = fmt.Fprintf(stdout, "db:lint (%s): no schema change\n", dialect)
		return 0
	}
	_, _ = fmt.Fprintln(stdout, "--- the change, as planned on an existing database:")
	for _, st := range plan.Statements {
		_, _ = fmt.Fprintf(stdout, "%s;\n", st)
	}
	if err := s.d.Apply(ctx, s.conn, plan); err != nil {
		return fail("the change does not apply on top of the base", err)
	}
	after, err := s.d.Inspect(ctx, s.conn)
	if err != nil {
		return fail("inspect after the change", err)
	}
	if left := s.d.Diff(after, target); len(left) > 0 {
		return fail("the change does not apply on top of the base: a difference is left", errors.New(changeList(left)))
	}
	findings := Findings(base, plan.Changes)
	if len(findings) == 0 {
		_, _ = fmt.Fprintf(stdout, "db:lint (%s): the change is additive\n", dialect)
		return 0
	}
	_, _ = fmt.Fprintln(stdout, "--- changes that are not additive:")
	for _, f := range findings {
		_, _ = fmt.Fprintf(stdout, "  %s\n", f)
	}
	if allow {
		_, _ = fmt.Fprintf(stdout, "db:lint (%s): changes that are not additive allowed (-allow-destructive); the change applies on top of the base\n", dialect)
		return 0
	}
	_, _ = fmt.Fprint(stderr, `db:lint: the change can lose or rewrite data of an existing database. Split it into expand and contract
(schema/README.md#changing-the-schema); a change to a projection or a contract needs the decider's approval,
the allow:db-destructive label on the pull request.
`)
	return 1
}

func changeList(changes []schemycro.Change) string {
	out := make([]string, len(changes))
	for i, c := range changes {
		out[i] = c.String()
	}
	return strings.Join(out, "; ")
}

// clean drops every table of the database of url.
func clean(ctx context.Context, dialect, url string) error {
	if dialect == "sqlite" {
		path := strings.TrimPrefix(url, "sqlite://")
		if i := strings.IndexByte(path, '?'); i >= 0 {
			path = path[:i]
		}
		for _, p := range []string{path, path + "-wal", path + "-shm", path + "-journal"} {
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) { //nolint:gosec // G703: the database file of the developer's DB_URL
				return err
			}
		}
		return nil
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(ctx, `SELECT quote_ident(tablename) FROM pg_tables WHERE schemaname = current_schema()`)
	if err != nil {
		return err
	}
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			_ = rows.Close()
			return err
		}
		tables = append(tables, t)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if len(tables) == 0 {
		return nil
	}
	_, err = db.ExecContext(ctx, "DROP TABLE IF EXISTS "+strings.Join(tables, ", ")+" CASCADE")
	return err
}
