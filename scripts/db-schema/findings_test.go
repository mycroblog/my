// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"slices"
	"testing"

	"github.com/mycroblog/schemycro"
)

func TestInListReadsBothDialects(t *testing.T) {
	for _, tc := range []struct {
		def, col string
		values   []string
	}{
		{"CHECK (scope IN ('local', 'remote'))", "scope", []string{"'local'", "'remote'"}},
		{"check (scope in (\n    'local', 'remote',\n    'both'\n  ))", "scope", []string{"'local'", "'remote'", "'both'"}},
		{"CHECK ((scope = ANY (ARRAY['local'::text, 'remote'::text])))", "scope", []string{"'local'", "'remote'"}},
		{"CHECK ((scope = 'local'::text))", "scope", []string{"'local'"}},
	} {
		col, values, ok := inList(tc.def)
		if !ok || col != tc.col || !slices.Equal(values, tc.values) {
			t.Errorf("inList(%q) = %q, %q, %v; want %q, %q", tc.def, col, values, ok, tc.col, tc.values)
		}
	}
	for _, def := range []string{"CHECK (rating BETWEEN 1 AND 5)", "CHECK (((rating >= 1) AND (rating <= 5)))", "CHECK ((a) OR (b IN ('x')))"} {
		if col, values, ok := inList(def); ok {
			t.Errorf("inList(%q) = %q, %q; want no list", def, col, values)
		}
	}
}

func TestFindingsKeepsWhatIsNotAdditive(t *testing.T) {
	base := &schemycro.Schema{Tables: []*schemycro.Table{{
		Name:    "tags",
		Columns: []*schemycro.Column{{Name: "id"}, {Name: "scope"}},
		Constraints: []*schemycro.Constraint{
			{Name: "tags_scope_check", Kind: schemycro.Check, Def: "CHECK ((scope = ANY (ARRAY['local'::text, 'remote'::text])))"},
		},
	}}}
	widen := "CHECK ((scope = ANY (ARRAY['local'::text, 'remote'::text, 'both'::text])))"
	narrow := "CHECK ((scope = 'local'::text))"
	changes := []schemycro.Change{
		{Kind: schemycro.AddTable, Table: "notes"},
		{Kind: schemycro.AddColumn, Table: "tags", Object: "label"},
		{Kind: schemycro.AddCheck, Table: "tags", Object: "tags_label_check", To: "CHECK ((label <> ''::text))"},
		{Kind: schemycro.ChangeCheck, Table: "tags", Object: "tags_scope_check", To: widen},
		{Kind: schemycro.DropIndex, Table: "tags", Object: "tags_scope"},
		{Kind: schemycro.ChangeCheck, Table: "tags", Object: "tags_scope_check", To: narrow},
		{Kind: schemycro.AddCheck, Table: "tags", Object: "tags_id_check", To: "CHECK ((id IS NOT NULL))"},
		{Kind: schemycro.DropColumn, Table: "tags", Object: "scope"},
		{Kind: schemycro.AddUniqueIndex, Table: "tags", Object: "tags_scope"},
		{Kind: schemycro.AddForeignKey, Table: "tags", Object: "tags_owner_fkey"},
	}
	got := Findings(base, changes)
	want := []string{
		changes[5].String(), changes[6].String(), changes[7].String(), changes[8].String(), changes[9].String(),
	}
	if !slices.Equal(got, want) {
		t.Errorf("Findings =\n%q\nwant\n%q", got, want)
	}
}
