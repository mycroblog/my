// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The schema is read from its SQL, in the subset that schema/ uses: CREATE TABLE and CREATE [UNIQUE] INDEX, with no
// name quoted. Anything else is an error, so that a change never goes unseen.

// column is a column of a table. rest is what follows its type, without its CHECKs.
type column struct {
	name, kind, rest string
	checked          bool
}

type table struct {
	module  string
	columns []column
	// checks are the CHECK expressions of the columns and of the table, by column, or "" for the table's.
	checks []check
	// constraints are the other constraints of the table, such as PRIMARY KEY (a, b), and options what follows its
	// closing parenthesis.
	constraints []string
	options     string
}

type check struct{ column, expr string }

type index struct{ table, text string }

type sqlSchema struct {
	tables  map[string]table
	indexes map[string]index
}

// dialects are the two files of each directory of schema/.
var dialects = []struct{ name, file string }{{"SQLite", "sqlite.sql"}, {"PostgreSQL", "postgres.sql"}}

// readSchema reads the schema of a dialect from the directories NN-module of dir/schema.
func readSchema(dir, file string) (sqlSchema, error) {
	s := sqlSchema{tables: map[string]table{}, indexes: map[string]index{}}
	files, err := filepath.Glob(filepath.Join(dir, "schema", "*", file))
	if err != nil {
		return s, err
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return s, err
		}
		module := filepath.Base(filepath.Dir(path))
		if _, name, ok := strings.Cut(module, "-"); ok {
			module = name
		}
		statements := splitTop(stripComments(string(data)), ';')
		for _, statement := range statements {
			if err := s.add(module, statement); err != nil {
				return s, fmt.Errorf("schema/%s/%s: %w", filepath.Base(filepath.Dir(path)), file, err)
			}
		}
	}
	return s, nil
}

var (
	createTable = regexp.MustCompile(`^CREATE TABLE ([a-z0-9_]+) ?\(`)
	createIndex = regexp.MustCompile(`^CREATE (?:UNIQUE )?INDEX ([a-z0-9_]+) (ON ([a-z0-9_]+) ?\(.*)$`)
	columnItem  = regexp.MustCompile(`^([a-z0-9_]+) (.+)$`)
	constraint  = regexp.MustCompile(`^(?:CONSTRAINT [a-z0-9_]+ )?(PRIMARY KEY|UNIQUE|CHECK|FOREIGN KEY|EXCLUDE)\b`)
	afterType   = regexp.MustCompile(`\b(?:NOT NULL|NULL|PRIMARY KEY|DEFAULT|UNIQUE|REFERENCES|GENERATED|COLLATE|CONSTRAINT|CHECK|AS)\b`)
	namedCheck  = regexp.MustCompile(`(?:CONSTRAINT [a-z0-9_]+ )?CHECK ?\(`)
)

func (s sqlSchema) add(module, statement string) error {
	if m := createIndex.FindStringSubmatch(statement); m != nil {
		s.indexes[m[1]] = index{table: m[3], text: statement}
		return nil
	}
	m := createTable.FindStringSubmatch(statement)
	if m == nil {
		return fmt.Errorf("not a CREATE TABLE or CREATE INDEX that scripts/release-notes.sh can read: %.80s", statement)
	}
	open := len(m[0]) - 1
	end := closing(statement, open)
	if end < 0 {
		return fmt.Errorf("the table %s has no end", m[1])
	}
	t := table{module: module, options: strings.TrimSpace(statement[end+1:])}
	for _, item := range splitTop(statement[open+1:end], ',') {
		isConstraint := constraint.MatchString(item)
		name := ""
		if !isConstraint {
			c := columnItem.FindStringSubmatch(item)
			if c == nil {
				return fmt.Errorf("the table %s has an item that is no column: %.80s", m[1], item)
			}
			name, item = c[1], c[2]
		}
		checks, rest := takeChecks(item)
		for _, expr := range checks {
			t.checks = append(t.checks, check{name, expr})
		}
		switch {
		case !isConstraint:
			col := column{name: name, kind: rest, checked: len(checks) > 0}
			if at := afterType.FindStringIndex(rest); at != nil {
				col.kind, col.rest = strings.TrimSpace(rest[:at[0]]), rest[at[0]:]
			}
			t.columns = append(t.columns, col)
		case rest != "":
			t.constraints = append(t.constraints, rest)
		}
	}
	s.tables[m[1]] = t
	return nil
}

// stripComments removes the comments from -- to the end of the line, and makes every run of blanks one space, both
// outside string literals.
func stripComments(sql string) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case strings.HasPrefix(sql[i:], "--"):
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			c = ' '
		case c == '\n' || c == '\t' || c == '\r':
			c = ' '
		}
		if c == ' ' && !quoted && strings.HasSuffix(b.String(), " ") {
			continue
		}
		b.WriteByte(c)
	}
	return strings.ReplaceAll(strings.ReplaceAll(b.String(), "( ", "("), " )", ")")
}

// splitTop splits at sep outside parentheses and string literals, and drops the empty parts.
func splitTop(text string, sep byte) []string {
	var parts []string
	depth, start, quoted := 0, 0, false
	for i := 0; i <= len(text); i++ {
		if i < len(text) {
			switch c := text[i]; {
			case c == '\'':
				quoted = !quoted
			case quoted:
			case c == '(':
				depth++
			case c == ')':
				depth--
			}
			if quoted || depth > 0 || text[i] != sep {
				continue
			}
		}
		if part := strings.TrimSpace(text[start:i]); part != "" {
			parts = append(parts, part)
		}
		start = i + 1
	}
	return parts
}

// closing is the index of the parenthesis that closes the one at open, or -1.
func closing(text string, open int) int {
	depth, quoted := 0, false
	for i := open; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// takeChecks returns the CHECK expressions of a column or a constraint, and what is left without them.
func takeChecks(item string) (checks []string, rest string) {
	for {
		at := namedCheck.FindStringIndex(item)
		if at == nil {
			return checks, strings.Join(strings.Fields(item), " ")
		}
		end := closing(item, at[1]-1)
		if end < 0 {
			return checks, item
		}
		checks = append(checks, item[at[1]:end])
		item = item[:at[0]] + item[end+1:]
	}
}

// schemaChanges is what `my schema apply` does to a database of the previous release.
type schemaChanges struct {
	// added only adds; breaking removes or narrows something; slow are the tables whose rows take time, and why.
	added, breaking, slow []string
}

// compareSchemas compares the two releases in each dialect. A change that only one dialect has is marked with it.
func compareSchemas(oldDir, newDir string) (schemaChanges, error) {
	var all schemaChanges
	perDialect := make([]schemaChanges, len(dialects))
	for i, d := range dialects {
		old, err := readSchema(oldDir, d.file)
		if err != nil {
			return all, err
		}
		cur, err := readSchema(newDir, d.file)
		if err != nil {
			return all, err
		}
		if len(cur.tables) == 0 {
			return all, fmt.Errorf("schema/*/%s: no table", d.file)
		}
		perDialect[i] = diffSchemas(old, cur)
	}
	merge := func(pick func(schemaChanges) []string) []string {
		var items []string
		for i := range perDialect {
			for _, item := range pick(perDialect[i]) {
				if other := pick(perDialect[1-i]); !slices.Contains(other, item) {
					items = append(items, item+" (on "+dialects[i].name+")")
				} else if i == 0 {
					items = append(items, item)
				}
			}
		}
		return items
	}
	all.added = merge(func(c schemaChanges) []string { return c.added })
	all.breaking = merge(func(c schemaChanges) []string { return c.breaking })
	all.slow = merge(func(c schemaChanges) []string { return c.slow })
	return all, nil
}

func diffSchemas(old, cur sqlSchema) schemaChanges {
	var d schemaChanges
	add := func(to *[]string, format string, args ...any) { *to = append(*to, fmt.Sprintf(format, args...)) }
	for _, name := range sortedKeys(cur.tables) {
		after := cur.tables[name]
		before, had := old.tables[name]
		if !had {
			add(&d.added, "table `%s` (%s)", name, after.module)
			continue
		}
		rewritten := false
		breaking := func(format string, args ...any) {
			add(&d.breaking, format, args...)
			rewritten = true
		}
		known := map[string]column{}
		for _, c := range before.columns {
			known[c.name] = c
		}
		fresh := map[string]bool{}
		for _, c := range after.columns {
			was, kept := known[c.name]
			delete(known, c.name)
			switch {
			case !kept:
				fresh[c.name] = true
				add(&d.added, "column `%s.%s` (%s)", name, c.name, after.module)
				rewritten = rewritten || c.checked
			case was.kind != c.kind:
				breaking("`%s.%s` is now `%s`, was `%s`", name, c.name, c.kind, was.kind)
			case was.rest != c.rest:
				breaking("`%s.%s` is now %s, was %s", name, c.name, codeOr(c.rest), codeOr(was.rest))
			}
		}
		for _, gone := range sortedKeys(known) {
			breaking("column `%s.%s` is removed, with its data", name, gone)
		}
		for _, change := range diffChecks(before.checks, after.checks, fresh) {
			rewritten = true
			if change.narrows {
				breaking("`%s` %s", name, change.text)
			} else {
				add(&d.added, "`%s` %s", name, change.text)
			}
		}
		for _, c := range without(after.constraints, before.constraints) {
			breaking("`%s` has the new constraint `%s`", name, c)
		}
		for _, c := range without(before.constraints, after.constraints) {
			breaking("`%s` no longer has the constraint `%s`", name, c)
		}
		if before.options != after.options {
			breaking("`%s` is now created with %s, was %s", name, codeOr(after.options), codeOr(before.options))
		}
		if rewritten {
			add(&d.slow, "`%s`: SQLite may rewrite the table, and PostgreSQL reads every row, without blocking writes unless the column changes type", name)
		}
	}
	for _, name := range sortedKeys(old.tables) {
		if _, kept := cur.tables[name]; !kept {
			add(&d.breaking, "table `%s` is removed, with its data", name)
		}
	}
	for _, name := range sortedKeys(cur.indexes) {
		after := cur.indexes[name]
		if _, had := old.tables[after.table]; !had {
			continue // Part of a new table.
		}
		before, had := old.indexes[name]
		if had && before.text == after.text {
			continue
		}
		what := "index `" + name + "` on `" + after.table + "`"
		switch unique := strings.HasPrefix(after.text, "CREATE UNIQUE"); {
		case unique && (!had || !strings.HasPrefix(before.text, "CREATE UNIQUE") || before.text != after.text):
			// Rows that the previous release allowed may be refused now.
			add(&d.breaking, "unique %s is new or changed", what)
		case had:
			add(&d.added, "%s is built again", what)
		default:
			add(&d.added, "%s", what)
		}
		add(&d.slow, "`%s`: the index `%s` is built (on PostgreSQL, without blocking writes)", after.table, name)
	}
	for _, name := range sortedKeys(old.indexes) {
		_, tableKept := cur.tables[old.indexes[name].table]
		if _, kept := cur.indexes[name]; !kept && tableKept {
			add(&d.added, "index `%s` on `%s` is removed, with no data", name, old.indexes[name].table)
		}
	}
	return d
}

func codeOr(text string) string {
	if text == "" {
		return "nothing more"
	}
	return "`" + text + "`"
}

// without lists the items of a that are not in b.
func without(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(s string) bool { return slices.Contains(b, s) })
}

type checkChange struct {
	text    string
	narrows bool
}

var (
	literal  = regexp.MustCompile(`'(?:[^']|'')*'`)
	literals = regexp.MustCompile(`'\?'(?:, ?'\?')*`)
)

// shape is a CHECK without the values of its lists, which tells a list that grew from another CHECK.
func (c check) shape() check {
	return check{c.column, literals.ReplaceAllString(literal.ReplaceAllString(c.expr, "'?'"), "'?'")}
}

// diffChecks compares the CHECKs of a table, without those of its new columns. One that accepts more values only adds.
func diffChecks(old, cur []check, fresh map[string]bool) []checkChange {
	gone := slices.DeleteFunc(slices.Clone(old), func(c check) bool { return slices.Contains(cur, c) })
	var changes []checkChange
	for _, c := range cur {
		if fresh[c.column] || slices.Contains(old, c) {
			continue
		}
		i := slices.IndexFunc(gone, func(o check) bool { return o.shape() == c.shape() })
		if i < 0 {
			changes = append(changes, checkChange{"has the new `CHECK (" + c.expr + ")`", true})
			continue
		}
		before, after := literal.FindAllString(gone[i].expr, -1), literal.FindAllString(c.expr, -1)
		gone = slices.Delete(gone, i, i+1)
		subject := c.column
		if subject == "" {
			subject, _, _ = strings.Cut(c.expr, " ")
		}
		if more := without(after, before); len(more) > 0 {
			changes = append(changes, checkChange{"accepts " + values(more) + " in `" + subject + "`", false})
		}
		if fewer := without(before, after); len(fewer) > 0 {
			changes = append(changes, checkChange{"no longer accepts " + values(fewer) + " in `" + subject + "`", true})
		}
	}
	for _, c := range gone {
		changes = append(changes, checkChange{"no longer has the `CHECK (" + c.expr + ")`", false})
	}
	return changes
}

func values(quoted []string) string {
	named := make([]string, len(quoted))
	for i, q := range quoted {
		named[i] = "`" + strings.Trim(q, "'") + "`"
	}
	return strings.Join(named, ", ")
}
