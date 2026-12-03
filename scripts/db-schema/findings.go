// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"regexp"
	"strings"

	"github.com/mycroblog/schemycro"
)

// additive are the kinds of change of class A of ADR-0023 §5: they neither lose data nor fail on
// existing rows. A CHECK is additive only on new columns or when it relaxes a list of values
// (checkFinding).
var additive = map[schemycro.ChangeKind]bool{
	schemycro.AddTable:            true,
	schemycro.AddColumn:           true,
	schemycro.AddIndex:            true,
	schemycro.DropIndex:           true,
	schemycro.ChangeIndex:         true,
	schemycro.DropColumnNotNull:   true,
	schemycro.ChangeColumnDefault: true,
	schemycro.DropPrimaryKey:      true,
	schemycro.DropUnique:          true,
	schemycro.DropCheck:           true,
	schemycro.DropForeignKey:      true,
}

// Findings lists the changes, planned on the base schema, that are not additive (ADR-0023 §6).
func Findings(base *schemycro.Schema, changes []schemycro.Change) []string {
	var out []string
	for _, c := range changes {
		switch {
		case additive[c.Kind]:
		case c.Kind == schemycro.AddCheck || c.Kind == schemycro.ChangeCheck:
			if !checkIsAdditive(base.Table(c.Table), c.To) {
				out = append(out, c.String())
			}
		default:
			out = append(out, c.String())
		}
	}
	return out
}

var word = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// checkIsAdditive reports whether the CHECK def, new to the base table t or changed in it, holds
// for every existing row: it names no column of the base table, or it lets a column take the
// values a CHECK of the base table lets it take and more.
func checkIsAdditive(t *schemycro.Table, def string) bool {
	if t == nil {
		return true
	}
	names := false
	for _, w := range word.FindAllString(def, -1) {
		if t.Column(w) != nil {
			names = true
			break
		}
	}
	if !names {
		return true
	}
	col, values, ok := inList(def)
	if !ok {
		return false
	}
	for _, k := range t.Constraints {
		if k.Kind != schemycro.Check {
			continue
		}
		bcol, bvalues, ok := inList(k.Def)
		if ok && bcol == col && subset(bvalues, values) {
			return true
		}
	}
	return false
}

var (
	casts   = regexp.MustCompile(`::[a-z ]+`)
	spaces  = regexp.MustCompile(`\s+`)
	inExpr  = regexp.MustCompile(`(?i)^([A-Za-z_][A-Za-z0-9_]*) in \((.*)\)$`)
	anyExpr = regexp.MustCompile(`(?i)^([A-Za-z_][A-Za-z0-9_]*) = any \(array\[(.*)\]\)$`)
	eqExpr  = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*) = ('[^']*')$`)
)

// inList reads a CHECK that a column is one of a list of values, as SQLite keeps it
// ("CHECK (kind IN ('a', 'b'))") and as PostgreSQL prints it
// ("CHECK ((kind = ANY (ARRAY['a'::text, 'b'::text])))", or "CHECK ((kind = 'a'::text))" for one
// value), into the column and the values.
func inList(def string) (col string, values []string, ok bool) {
	e := strings.TrimSpace(spaces.ReplaceAllString(def, " "))
	if len(e) >= 5 && strings.EqualFold(e[:5], "check") {
		e = strings.TrimSpace(e[5:])
	}
	e = casts.ReplaceAllString(e, "")
	e = strings.ReplaceAll(strings.ReplaceAll(e, "( ", "("), " )", ")")
	for strings.HasPrefix(e, "(") && strings.HasSuffix(e, ")") && balanced(e[1:len(e)-1]) {
		e = strings.TrimSpace(e[1 : len(e)-1])
	}
	var list string
	if m := inExpr.FindStringSubmatch(e); m != nil {
		col, list = m[1], m[2]
	} else if m := anyExpr.FindStringSubmatch(e); m != nil {
		col, list = m[1], m[2]
	} else if m := eqExpr.FindStringSubmatch(e); m != nil {
		col, list = m[1], m[2]
	} else {
		return "", nil, false
	}
	for _, v := range strings.Split(list, ",") {
		values = append(values, strings.TrimSpace(v))
	}
	return col, values, true
}

// balanced reports whether the parentheses of s pair up.
func balanced(s string) bool {
	depth := 0
	for _, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			if depth--; depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func subset(a, b []string) bool {
	for _, v := range a {
		found := false
		for _, w := range b {
			if v == w {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
