// SPDX-License-Identifier: AGPL-3.0-only

package schemaapply

import (
	"slices"
	"testing"

	"github.com/mycroblog/schemycro"
)

func TestDropsNamesWhatDestructiveChangesLose(t *testing.T) {
	changes := []schemycro.Change{
		{Kind: schemycro.AddTable, Table: "posts"},
		{Kind: schemycro.DropTable, Table: "old"},
		{Kind: schemycro.AddColumn, Table: "users", Object: "bio"},
		{Kind: schemycro.DropColumn, Table: "users", Object: "nickname"},
		{Kind: schemycro.DropIndex, Table: "users", Object: "users_nickname"},
		{Kind: schemycro.ChangeColumnType, Table: "follows", Object: "note", From: "text", To: "varchar(10)"},
		{Kind: schemycro.DropTypeAttribute, Table: "point", Object: "z"},
		{Kind: schemycro.AddVirtualTable, Table: "tags_fts"},
		{Kind: schemycro.DropVirtualTable, Table: "notes_fts"},
		{Kind: schemycro.ChangeVirtualTable, Table: "posts_fts"},
	}
	want := []string{"table old", "column users.nickname", "attribute point.z", "virtual table notes_fts", "virtual table posts_fts"}
	if got := Drops(changes); !slices.Equal(got, want) {
		t.Errorf("Drops = %q, want %q", got, want)
	}
	if got := Drops([]schemycro.Change{{Kind: schemycro.AddTable, Table: "users"}}); len(got) > 0 {
		t.Errorf("Drops of an added table = %q, want none", got)
	}
}
