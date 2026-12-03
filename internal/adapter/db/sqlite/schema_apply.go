// SPDX-License-Identifier: AGPL-3.0-only

package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mycroblog/schemycro"
	schemycrosqlite "github.com/mycroblog/schemycro/sqlite"

	"github.com/mycroblog/my/internal/adapter/db/schemaapply"
)

// devDSN is the dev database of ApplySchema: in memory, a new one for each connection.
const devDSN = "file:my_schema_apply_dev?mode=memory"

// ApplySchema brings the SQLite database of dsn (the database_url setting, in the form Open
// takes) to the desired schema ddl (the embedded schema.SQLite) with schemycro: it executes the
// schema on an in-memory dev database, inspects both, plans the difference, and applies it in one
// transaction (ADR-0023 §10). The transaction runs with the foreign keys unenforced, so that a
// table can be rebuilt, and is rolled back when it adds a foreign key violation. A database that
// matches the schema is left unchanged. The file is created if it does not exist.
func ApplySchema(ctx context.Context, dsn, ddl string, opts schemaapply.Options) (schemaapply.Result, error) {
	r, err := applySchema(ctx, dsn, ddl, opts)
	if err != nil {
		return r, fmt.Errorf("sqlite: schema apply: %w", err)
	}
	return r, nil
}

func applySchema(ctx context.Context, dsn, ddl string, opts schemaapply.Options) (schemaapply.Result, error) {
	d := schemycrosqlite.New()
	desired, err := desiredSchema(ctx, d, ddl)
	if err != nil {
		return schemaapply.Result{}, fmt.Errorf("the desired schema: %w", err)
	}
	name, err := normalizeDSN(dsn)
	if err != nil {
		return schemaapply.Result{}, err
	}
	db, err := sql.Open("sqlite", name)
	if err != nil {
		return schemaapply.Result{}, err
	}
	defer func() { _ = db.Close() }()
	// Apply turns the foreign_keys pragma off on its connection and then begins the
	// transaction: no other connection may write meanwhile.
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return schemaapply.Result{}, err
	}
	defer func() { _ = conn.Close() }()
	return schemaapply.Run(ctx, d, conn, desired, opts)
}

// desiredSchema executes ddl on a new in-memory database and inspects it.
func desiredSchema(ctx context.Context, d *schemycrosqlite.Dialect, ddl string) (*schemycro.Schema, error) {
	dev, err := sql.Open("sqlite", devDSN)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dev.Close() }()
	// Each connection to devDSN is a database of its own.
	dev.SetMaxOpenConns(1)
	conn, err := dev.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	return d.Desired(ctx, conn, ddl)
}
