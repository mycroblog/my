// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// draft is the generated text: the facts' sections, and what goes in each library's.
type draft struct {
	sections, mykit, mybot string
}

// doc links the page of a published document (docs/operations/database.md#upgrading) on the documentation site, at
// the version of the release: /vX.Y/ for a stable release, /next/ for a pre-release, which the site does not publish.
// The page path mirrors the document's path, as web/docs/src/published.ts and internal/platform/docsite map it.
func doc(version, path, title string) string {
	site := "next"
	if !strings.Contains(version, "-") {
		site = minorOf(version)
	}
	file, anchor, _ := strings.Cut(path, "#")
	url := "https://mycroblog.dev/" + site + "/" + strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(file, "docs/"), ".md")) + "/"
	if anchor != "" {
		url += "#" + anchor
	}
	return fmt.Sprintf("[%s](%s)", title, url)
}

func render(o options, old, cur facts, schema schemaChanges, api apiComparison, commits []commit) draft {
	var b strings.Builder
	upgrading(&b, o, old, cur, schema)
	breaking(&b, old, cur, schema, api, commits)
	apiChanges(&b, api)
	return draft{sections: b.String(), mykit: mykit(commits, api), mybot: mybot(commits)}
}

// minorOf is vX.Y of vX.Y.Z[-pre].
func minorOf(version string) string {
	core, _, _ := strings.Cut(version, "-")
	return core[:strings.LastIndexByte(core, '.')]
}

func upgrading(b *strings.Builder, o options, old, cur facts, schema schemaChanges) {
	known := map[string]bool{}
	for _, s := range old.steps {
		known[s.key] = true
	}
	var steps, projections, through, required []string
	for _, s := range cur.steps {
		if known[s.key] {
			continue
		}
		item := fmt.Sprintf("`%s`: %s", s.key, s.description)
		if !s.runs && len(s.projections) == 0 {
			item += " (only recorded: its contract has shipped, so there is nothing left to rewrite)"
		}
		steps = append(steps, item)
		for _, p := range s.projections {
			if !slices.Contains(projections, "`"+p+"`") {
				projections = append(projections, "`"+p+"`")
			}
		}
	}
	oldPrereqs := map[string]bool{}
	for _, p := range old.prereqs {
		oldPrereqs[p.key] = true
	}
	for _, p := range cur.prereqs {
		if !oldPrereqs[p.key] {
			through = append(through, fmt.Sprintf("`%s`: this release removes data that it carried over, so upgrade through `%s` first", p.key, p.via))
		}
	}
	for _, key := range sortedKeys(cur.settings) {
		if _, had := old.settings[key]; !had && cur.settings[key].required == "yes" {
			required = append(required, fmt.Sprintf("`%s`: a new required setting", key))
		}
	}

	fmt.Fprintf(b, "## Upgrading\n\nFollow %s. Run `my db upgrade -check` and `my db upgrade` even when this section lists no step; they then do nothing.\n\n",
		doc(o.version, "docs/operations/database.md#upgrading", "Upgrading"))
	list(b, "Schema changes that `my schema apply` makes", slices.Concat(schema.breaking, schema.added))
	list(b, "Data upgrade steps", steps)
	list(b, "Projections that `my db upgrade` rebuilds", projections)
	if o.upgradeFrom == "" {
		fmt.Fprintf(b, "**Upgrade from**: the same minor version (`%s.Z`).", minorOf(o.version))
	} else {
		fmt.Fprintf(b, "**Upgrade from**: the same minor version (`%s.Z`), or the latest patch release of the previous one (`%s`).",
			minorOf(o.version), o.upgradeFrom)
	}
	if len(o.earlier) > 0 {
		links := make([]string, len(o.earlier))
		for i, v := range o.earlier {
			links[i] = release(v)
		}
		fmt.Fprintf(b, " From a version before %s, what these notes list comes with this upgrade too: %s.", o.previous, strings.Join(links, ", "))
	}
	b.WriteString("\n\n")
	if len(through) > 0 {
		list(b, "Upgrade through", through)
	}
	list(b, "To do by hand", required)
	slow := slices.Clone(schema.slow)
	if len(steps) > 0 {
		slow = append(slow, "the data upgrade steps above, over the rows that they carry over or rebuild")
	}
	if len(slow) == 0 {
		b.WriteString("**What takes time**: None. Nothing here grows with the size of the database.\n\n")
	} else {
		list(b, "What takes time, in proportion to the rows", slow)
	}
}

// release links the notes of a release.
func release(version string) string {
	return fmt.Sprintf("[%s](https://github.com/mycroblog/my/releases/tag/%s)", version, version)
}

func breaking(b *strings.Builder, old, cur facts, schema schemaChanges, api apiComparison, commits []commit) {
	settings := settingChanges(old, cur)
	client := slices.Concat(api.removedOperations, api.removedFields, api.removedScopes, api.changedFields)

	b.WriteString("## Breaking changes\n\n")
	if len(settings)+len(client)+len(schema.breaking)+len(commits) == 0 {
		b.WriteString("None.\n\n")
		return
	}
	list(b, "Settings", settings)
	list(b, "Client API", client)
	list(b, "Schema contract", schema.breaking)
	commitsByArea(b, commits)
}

func settingChanges(old, cur facts) []string {
	var items []string
	known := map[string]bool{}
	for _, r := range old.retired {
		known[r.key] = true
	}
	retired := map[string]bool{}
	for _, r := range cur.retired {
		retired[r.key] = true
		switch {
		case known[r.key]:
		case r.renamedTo != "":
			items = append(items, fmt.Sprintf("`%s` was renamed to `%s`; the server refuses to start with the old key", r.key, r.renamedTo))
		default:
			items = append(items, fmt.Sprintf("`%s` was removed: %s; the server refuses to start with it", r.key, r.removed))
		}
	}
	for _, key := range sortedKeys(old.settings) {
		before := old.settings[key]
		after, kept := cur.settings[key]
		if !kept {
			if !retired[key] {
				items = append(items, fmt.Sprintf("`%s` is gone without an entry in the renamed and removed settings", key))
			}
			continue
		}
		if before.defaultValue != after.defaultValue {
			items = append(items, fmt.Sprintf("`%s`: the default changed from %s to %s", key, before.defaultValue, after.defaultValue))
		}
		if before.required != after.required {
			items = append(items, fmt.Sprintf("`%s`: required changed from %s to %s", key, before.required, after.required))
		}
	}
	return items
}

func commitsByArea(b *strings.Builder, commits []commit) {
	if len(commits) == 0 {
		b.WriteString("**Commits marked `!`**: None.\n\n")
		return
	}
	byArea := map[string][]string{}
	for _, c := range commits {
		for _, area := range c.areas() {
			byArea[area] = append(byArea[area], c.item())
		}
	}
	b.WriteString("**Commits marked `!`**, by area:\n\n")
	for _, area := range sortedKeys(byArea) {
		fmt.Fprintf(b, "- %s\n", area)
		for _, item := range capped(byArea[area]) {
			fmt.Fprintf(b, "  - %s\n", item)
		}
	}
	b.WriteString("\n")
}

// apiComparison is the difference of api/openapi.yaml, as list items.
type apiComparison struct {
	addedOperations, addedFields, addedScopes       []string
	deprecated, removable, keptDeprecated           []string
	removedOperations, removedFields, removedScopes []string
	changedFields                                   []string
	// The bare labels of the operations, for the section of the generated client.
	libraryDeprecated, libraryRemoved []string
	// against are the ids of the operations removed without the deprecation period, which a line of a pull request has
	// to explain.
	against []string
}

// compareAPI compares a release with the previous one. An operation may go only when a release of an earlier minor
// version shipped it as deprecated: shipped is the API of the latest one, the release upgradeFrom.
func compareAPI(old, cur, shipped apiSpec, today, upgradeFrom string) apiComparison {
	var c apiComparison
	compareOperations(&c, old, cur, shipped, today, upgradeFrom)
	addedAndRemoved(cur.schemas, old.schemas, func(name string) {
		c.addedFields = append(c.addedFields, fmt.Sprintf("schema `%s`", name))
	}, func(name string) {
		c.removedFields = append(c.removedFields, fmt.Sprintf("schema `%s`", name))
	})
	for _, field := range sortedKeys(cur.fields) {
		before, had := old.fields[field]
		schema, _, _ := strings.Cut(field, ".")
		switch {
		case !old.schemas[schema]: // A new schema is listed as a whole.
		case !had:
			c.addedFields = append(c.addedFields, "`"+field+"`")
		case before != cur.fields[field]:
			c.changedFields = append(c.changedFields, fmt.Sprintf("`%s`: %s, was %s", field, cur.fields[field], before))
		}
	}
	for _, field := range sortedKeys(old.fields) {
		schema, _, _ := strings.Cut(field, ".")
		if _, kept := cur.fields[field]; !kept && cur.schemas[schema] {
			c.removedFields = append(c.removedFields, "`"+field+"`")
		}
	}
	addedAndRemoved(cur.scopes, old.scopes, func(scope string) {
		c.addedScopes = append(c.addedScopes, "`"+scope+"`")
	}, func(scope string) {
		c.removedScopes = append(c.removedScopes, "scope `"+scope+"`")
	})
	return c
}

func compareOperations(c *apiComparison, old, cur, shipped apiSpec, today, upgradeFrom string) {
	for _, op := range sortedOperations(cur.operations) {
		before, had := old.operations[op.key()]
		if !had {
			c.addedOperations = append(c.addedOperations, op.label())
		} else {
			for _, p := range op.params {
				if !slices.Contains(before.params, p) {
					c.addedFields = append(c.addedFields, fmt.Sprintf("`%s`: parameter `%s`", op.id, p))
				}
			}
			for _, p := range before.params {
				if !slices.Contains(op.params, p) {
					c.removedFields = append(c.removedFields, fmt.Sprintf("`%s`: parameter `%s`", op.id, p))
				}
			}
		}
		switch {
		case !op.deprecated:
		case !had || !before.deprecated:
			c.deprecated = append(c.deprecated, deprecationItem(op))
			c.libraryDeprecated = append(c.libraryDeprecated, op.label())
		case sunsetPassed(op.sunset, today) && shipped.operations[op.key()].deprecated:
			c.removable = append(c.removable, fmt.Sprintf("%s: its Sunset %s has passed", op.label(), op.sunset))
		default:
			c.keptDeprecated = append(c.keptDeprecated, fmt.Sprintf("%s: until its Sunset %s", op.label(), op.sunset))
		}
	}
	for _, op := range sortedOperations(old.operations) {
		if _, kept := cur.operations[op.key()]; kept {
			continue
		}
		item := op.label()
		switch {
		case !shipped.operations[op.key()].deprecated:
			item += fmt.Sprintf(": **not deprecated in %s**", cmp.Or(upgradeFrom, "an earlier minor version"))
			c.against = append(c.against, op.id)
		case !sunsetPassed(op.sunset, today):
			item += fmt.Sprintf(": **before its Sunset %s**", op.sunset)
			c.against = append(c.against, op.id)
		}
		c.removedOperations = append(c.removedOperations, item)
		c.libraryRemoved = append(c.libraryRemoved, op.label())
	}
}

// addedAndRemoved calls added for the keys only in cur and removed for those only in old, sorted.
func addedAndRemoved(cur, old map[string]bool, added, removed func(string)) {
	for _, key := range sortedKeys(cur) {
		if !old[key] {
			added(key)
		}
	}
	for _, key := range sortedKeys(old) {
		if !cur[key] {
			removed(key)
		}
	}
}

func deprecationItem(op operation) string {
	item := fmt.Sprintf("%s: Deprecation %s, Sunset %s", op.label(), op.deprecation, op.sunset)
	if description := strings.Join(strings.Fields(op.description), " "); description != "" {
		item += ". " + description
	}
	return item
}

// sunsetPassed compares dates as YYYY-MM-DD; an operation without a date has none that passed.
func sunsetPassed(sunset, today string) bool { return sunset != "" && sunset < today }

func apiChanges(b *strings.Builder, c apiComparison) {
	b.WriteString("## API changes\n\n")
	removed := slices.Concat(c.removedOperations, c.removedFields, c.removedScopes)
	all := slices.Concat(c.addedOperations, c.addedFields, c.addedScopes, c.deprecated, removed, c.changedFields, c.removable, c.keptDeprecated)
	if len(all) == 0 {
		b.WriteString("None.\n\n")
	} else {
		list(b, "Added operations", c.addedOperations)
		list(b, "Added fields", c.addedFields)
		list(b, "Added scopes", c.addedScopes)
		list(b, "Deprecated in this release", c.deprecated)
		list(b, "Removed", removed)
		list(b, "Changed", c.changedFields)
		list(b, "May be removed in this release (deprecated in an earlier release, Sunset passed)", c.removable)
		list(b, "Deprecated earlier and kept", c.keptDeprecated)
	}
}

// mykit is the text of the library's section: the generated client has the operations and types of the API changes.
func mykit(commits []commit, api apiComparison) string {
	var b strings.Builder
	marked := touching("mykit", commits)
	types := slices.Concat(api.addedFields, api.addedScopes, api.removedFields, api.removedScopes, api.changedFields)
	if len(marked)+len(types)+len(api.addedOperations)+len(api.libraryDeprecated)+len(api.libraryRemoved) == 0 {
		return "None.\n"
	}
	for _, l := range []struct {
		title string
		items []string
	}{
		{"Commits marked `!`", marked},
		{"Added to the generated client", api.addedOperations},
		{"Deprecated in the generated client", api.libraryDeprecated},
		{"Removed from the generated client", api.libraryRemoved},
	} {
		if len(l.items) > 0 {
			list(&b, l.title, l.items)
		}
	}
	if len(types) > 0 {
		b.WriteString("Its types change as the fields, schemas and scopes of [API changes](#api-changes) do.\n\n")
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// mybot is the text of its section. It is written by hand throughout, so only its commits tell what breaks.
func mybot(commits []commit) string {
	marked := touching("mybot", commits)
	if len(marked) == 0 {
		return "No breaking change.\n"
	}
	var b strings.Builder
	list(&b, "Commits marked `!`", marked)
	return strings.TrimSpace(b.String()) + "\n"
}

func touching(library string, commits []commit) []string {
	var items []string
	for _, c := range commits {
		if c.touches(library) {
			items = append(items, c.item())
		}
	}
	return items
}

// list writes a bold title and its items, or says None.
func list(b *strings.Builder, title string, items []string) {
	if len(items) == 0 {
		fmt.Fprintf(b, "**%s**: None.\n\n", title)
		return
	}
	fmt.Fprintf(b, "**%s**:\n\n", title)
	for _, item := range capped(items) {
		fmt.Fprintf(b, "- %s\n", item)
	}
	b.WriteString("\n")
}

func capped(items []string) []string {
	if len(items) <= maxItems {
		return items
	}
	return append(slices.Clone(items[:maxItems]), "... and "+strconv.Itoa(len(items)-maxItems)+" more")
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

func sortedOperations(m map[string]operation) []operation {
	ops := make([]operation, 0, len(m))
	for _, key := range sortedKeys(m) {
		ops = append(ops, m[key])
	}
	return ops
}
