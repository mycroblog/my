// SPDX-License-Identifier: AGPL-3.0-only

package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	schemycropg "github.com/mycroblog/schemycro/postgres"

	"github.com/mycroblog/my/internal/adapter/db/schemaapply"
	schemaddl "github.com/mycroblog/my/schema/ddl"
)

// lockTimeout bounds how long each statement of an online plan waits for the lock of its table:
// longer, it fails, and running `my schema apply` again finishes the plan. A statement waiting
// for an ACCESS EXCLUSIVE lock holds up every query of the table queued behind it.
const lockTimeout = 10 * time.Second

// schemaApplyLock is the key of the session-scoped advisory lock that ApplySchema holds, so
// that runs against one database take turns.
const schemaApplyLock = "my schema apply"

// ApplySchema brings the PostgreSQL database of url (the database_url setting) to the desired
// schema desired (the embedded schema.Postgres) with schemycro (ADR-0023 §10). Holding a
// session-scoped advisory lock, it runs the bootstrap SQL (schema.PostgresBootstrap), builds the
// schema in a scratch schema that schemycro creates and drops (in the database of devURL when it
// is not empty, else in the target database), inspects the target's current schema, plans the
// difference, and applies it. The plan is online (ADR-0023 §10): it changes the tables in one
// transaction without reading their rows, and then validates the checks and builds the indexes
// without blocking writes. With opts.AllowDestructive it runs in one transaction alone, as a
// plan that loses data must be all or nothing. A database that matches the schema is left
// unchanged.
func ApplySchema(ctx context.Context, url, devURL, desired string, opts schemaapply.Options) (schemaapply.Result, error) {
	r, err := applySchema(ctx, url, devURL, desired, opts)
	if err != nil {
		return r, fmt.Errorf("postgres: schema apply: %w", err)
	}
	return r, nil
}

// applySchema is ApplySchema with the desired schema ddl.
func applySchema(ctx context.Context, url, devURL, ddl string, opts schemaapply.Options) (schemaapply.Result, error) {
	db, err := openSQL(url, "database_url")
	if err != nil {
		return schemaapply.Result{}, err
	}
	defer func() { _ = db.Close() }()
	conn, err := db.Conn(ctx)
	if err != nil {
		return schemaapply.Result{}, err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtextextended($1, 0))", schemaApplyLock); err != nil {
		return schemaapply.Result{}, fmt.Errorf("lock: %w", err)
	}
	defer func() {
		_, _ = conn.ExecContext(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtextextended($1, 0))", schemaApplyLock)
	}()
	if _, err := conn.ExecContext(ctx, schemaddl.PostgresBootstrap); err != nil {
		return schemaapply.Result{}, fmt.Errorf("bootstrap: %w", err)
	}
	var target string
	if err := conn.QueryRowContext(ctx, "SELECT current_schema()").Scan(&target); err != nil {
		return schemaapply.Result{}, fmt.Errorf("current schema: %w", err)
	}

	dev := conn
	if devURL != "" {
		devDB, err := openSQL(devURL, "database_dev_url")
		if err != nil {
			return schemaapply.Result{}, err
		}
		defer func() { _ = devDB.Close() }()
		if dev, err = devDB.Conn(ctx); err != nil {
			return schemaapply.Result{}, fmt.Errorf("dev database: %w", err)
		}
		defer func() { _ = dev.Close() }()
		if _, err := dev.ExecContext(ctx, schemaddl.PostgresBootstrap); err != nil {
			return schemaapply.Result{}, fmt.Errorf("bootstrap the dev database: %w", err)
		}
	}
	var options []schemycropg.Option
	if !opts.AllowDestructive {
		options = append(options, schemycropg.Online(lockTimeout))
	}
	d := schemycropg.New(target, options...)
	desired, err := d.Desired(ctx, dev, ddl)
	if err != nil {
		return schemaapply.Result{}, fmt.Errorf("the embedded schema: %w", err)
	}
	return schemaapply.Run(ctx, d, conn, desired, opts)
}

// openSQL opens a database/sql pool on the connection string of the setting key. It parses it as
// Open does, so that it accepts whatever the server accepts: pgx.ParseConfig alone would send the
// pool_* parameters to PostgreSQL as startup parameters, which PostgreSQL refuses.
func openSQL(url, key string) (*sql.DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// The error may quote the URL, which can hold a password; keep only its kind.
		return nil, fmt.Errorf("%s is not a valid connection string", key)
	}
	return stdlib.OpenDB(*cfg.ConnConfig), nil
}
