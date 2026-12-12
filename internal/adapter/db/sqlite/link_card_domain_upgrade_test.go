// SPDX-License-Identifier: AGPL-3.0-only

package sqlite

import (
	"database/sql"
	"regexp"
	"testing"

	"github.com/mycroblog/my/internal/adapter/db/schemaapply"
	"github.com/mycroblog/my/schema"
)

// TestUpgradeKeepsLinkCardDomainRules applies the schema to a database whose CHECKs do not know
// ignore_robots_txt yet: the rules it holds stay as they are, and the mode is accepted.
func TestUpgradeKeepsLinkCardDomainRules(t *testing.T) {
	t.Parallel()
	old := schema.SQLite
	for _, value := range []string{"ignore_robots_txt", "link_card_domain_robots_ignored"} {
		without := regexp.MustCompile(`,\s*'`+value+`'`).ReplaceAllString(old, "")
		if without == old {
			t.Fatalf("no CHECK of the schema lists %s after another value", value)
		}
		old = without
	}
	path := newEmptyFile(t)
	mustApply(t, path, old, schemaapply.Options{})
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	insert := func(domain, mode string) error {
		_, err := db.ExecContext(t.Context(), "INSERT INTO link_card_domain_rules (domain, mode, note, updated_at) VALUES (?, ?, 'kept', 7)", domain, mode)
		return err
	}
	if err := insert("early.example", "ignore_robots_txt"); err == nil {
		t.Fatal("the old CHECK accepts the mode")
	}
	for domain, mode := range map[string]string{"a.example": "no_fetch", "b.example": "no_images"} {
		if err := insert(domain, mode); err != nil {
			t.Fatal(err)
		}
	}

	if r := mustApply(t, path, schema.SQLite, schemaapply.Options{}); !r.Applied || len(r.Drops) > 0 {
		t.Fatalf("the upgrade = %+v, want it applied with nothing dropped", r)
	}
	assertSynced(t, path)
	var kept int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM link_card_domain_rules WHERE note = 'kept' AND updated_at = 7
		AND ((domain = 'a.example' AND mode = 'no_fetch') OR (domain = 'b.example' AND mode = 'no_images'))`).Scan(&kept); err != nil || kept != 2 {
		t.Errorf("rules as they were = %d, %v; want 2", kept, err)
	}
	if err := insert("c.example", "ignore_robots_txt"); err != nil {
		t.Errorf("inserting the mode after the upgrade: %v", err)
	}
}
