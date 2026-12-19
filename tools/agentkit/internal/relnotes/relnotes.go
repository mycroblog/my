// SPDX-License-Identifier: AGPL-3.0-only

// Package relnotes reads the section "## Release notes" of a pull request's description, which the release notes are
// made of. `agentkit pr open` and CI check it before the merge, and cmd/releasenotes again before a release, as a
// description can change after the merge. Each line names its reader:
//
//	## Release notes
//
//	- users: **Link cards.** A card can be fetched again.
//	- operators: ...
//	- api: ...
//
// or, when the change means nothing to any of them, the whole section is `None: <reason>`.
package relnotes

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Heading opens the section.
const Heading = "## Release notes"

// Format says how to write the section, for whoever shows the problems of Check.
const Format = "under `" + Heading + "`, write what the change means to each reader that it touches, one line each: `- users: ...`, `- operators: ...` or `- api: ...`; or `None: <reason>` when it touches none"

// Readers are the readers a line may name, in the order of the notes.
var Readers = []string{"users", "operators", "api"}

// maxText bounds a line: the notes are a list to skim, and a Release's body has a limit.
const maxText = 1_000

// Line is what a change means to one reader.
type Line struct{ Reader, Text string }

// Section is what a description says. None is the reason of a section without lines.
type Section struct {
	Lines []Line
	None  string
}

var title = regexp.MustCompile(`^([a-z]+)(?:\([^)]*\))?(!)?: `)

// Required tells whether a pull request of this title needs the section: feat, fix, perf, anything marked !, and a
// title that is no Conventional Commit, whose type nobody can tell.
func Required(t string) bool {
	m := title.FindStringSubmatch(t)
	return m == nil || m[2] != "" || slices.Contains([]string{"feat", "fix", "perf"}, m[1])
}

// Rank orders the changes of a section: the breaking ones, then feat, fix, perf, and the rest.
func Rank(t string) int {
	m := title.FindStringSubmatch(t)
	switch {
	case m == nil:
		return 4
	case m[2] != "":
		return 0
	}
	if i := slices.Index([]string{"feat", "fix", "perf"}, m[1]); i >= 0 {
		return i + 1
	}
	return 4
}

// Check returns the section of a description, and what is wrong with it: a required section that is missing, or one
// that cannot be read.
func Check(body string, required bool) (Section, []string) {
	text, found := Extract(body)
	if !found || strings.TrimSpace(text) == "" {
		if required {
			return Section{}, []string{"no text under `" + Heading + "`"}
		}
		return Section{}, nil
	}
	return parse(text)
}

var comment = regexp.MustCompile(`(?s)<!--.*?-->`)

// Extract returns the text under the heading, without HTML comments, up to the next heading of level one or two. A
// heading inside a code fence is none.
func Extract(body string) (string, bool) {
	var b strings.Builder
	fenced, in, found := false, false, false
	for line := range strings.SplitSeq(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		} else if !fenced && (strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ")) {
			if in {
				break
			}
			in = strings.EqualFold(strings.TrimSpace(line), Heading)
			found = found || in
			continue
		}
		if in {
			b.WriteString(line + "\n")
		}
	}
	return strings.TrimSpace(comment.ReplaceAllString(b.String(), "")), found
}

var (
	item = regexp.MustCompile(`^[-*] +([A-Za-z]+): *(.*)$`)
	none = regexp.MustCompile(`(?s)^None: *(\S.*)$`)
)

func parse(text string) (Section, []string) {
	if m := none.FindStringSubmatch(text); m != nil {
		return Section{None: strings.Join(strings.Fields(m[1]), " ")}, nil
	}
	if strings.HasPrefix(text, "None") {
		return Section{}, []string{"`None` needs its reason: `None: <reason>`"}
	}
	var s Section
	var problems []string
	for line := range strings.SplitSeq(text, "\n") {
		switch m := item.FindStringSubmatch(line); {
		case strings.TrimSpace(line) == "":
		case m != nil && slices.Contains(Readers, m[1]):
			s.Lines = append(s.Lines, Line{Reader: m[1], Text: strings.TrimSpace(m[2])})
		case m == nil && len(s.Lines) > 0 && strings.HasPrefix(line, "  "):
			last := &s.Lines[len(s.Lines)-1]
			last.Text = strings.TrimSpace(last.Text + " " + strings.TrimSpace(line))
		default:
			problems = append(problems, fmt.Sprintf("%q is no `- users: ...`, `- operators: ...` or `- api: ...`, nor the indented rest of one", clip(line)))
		}
	}
	for _, l := range s.Lines {
		for _, p := range checkText(l.Text) {
			problems = append(problems, fmt.Sprintf("the line `%s: %s` %s", l.Reader, clip(l.Text), p))
		}
	}
	return s, problems
}

func clip(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "..."
	}
	return s
}

// hosts are where a line may link: the repository and the documentation site.
var hosts = []string{"https://github.com/mycroblog/my/", "https://mycroblog.dev/"}

var (
	inlineCode = regexp.MustCompile("`[^`]*`")
	anyURL     = regexp.MustCompile(`(?i)(?:\b[a-z][a-z0-9+.-]*://|\bwww\.|//)[^\s)>\]]*`)
	linkTarget = regexp.MustCompile(`\]\(\s*([^)\s]*)`)
	html       = regexp.MustCompile(`<[a-zA-Z!/?]`)
	mention    = regexp.MustCompile(`(?:^|[^\w/.-])@[a-zA-Z0-9]`)
)

// checkText keeps a line to plain text: the author of a pull request can edit its description after the merge, and
// the documentation site shows the notes. Text in backticks shows as written, so it is not looked at.
func checkText(text string) []string {
	var problems []string
	if text == "" {
		return []string{"is empty"}
	}
	if len(text) > maxText {
		problems = append(problems, fmt.Sprintf("has %d bytes, over the limit of %d", len(text), maxText))
	}
	plain := inlineCode.ReplaceAllString(text, "")
	if strings.Contains(plain, "`") {
		problems = append(problems, "has a backtick without its pair")
	}
	if strings.Contains(plain, "![") {
		problems = append(problems, "has an image")
	}
	if html.MatchString(plain) {
		problems = append(problems, "has HTML outside backticks")
	}
	if mention.MatchString(plain) {
		problems = append(problems, "has an @mention outside backticks")
	}
	outside := func(url string) bool {
		return !slices.ContainsFunc(hosts, func(h string) bool { return strings.HasPrefix(url, h) })
	}
	links := anyURL.FindAllString(plain, -1)
	for _, m := range linkTarget.FindAllStringSubmatch(plain, -1) {
		links = append(links, m[1]) // a relative target too: it would resolve against wherever the notes are shown
	}
	if slices.ContainsFunc(links, outside) {
		problems = append(problems, "links outside "+strings.Join(hosts, " and "))
	}
	return problems
}
