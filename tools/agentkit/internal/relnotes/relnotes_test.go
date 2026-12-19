// SPDX-License-Identifier: AGPL-3.0-only

package relnotes

import (
	"reflect"
	"strings"
	"testing"
)

func TestRequired(t *testing.T) {
	for title, want := range map[string]bool{
		"feat(web): a thing": true, "fix: a thing": true, "perf(db): a thing": true, "refactor!: a thing": true,
		"docs: a thing": false, "build(deps): Bump x": false, "chore(deploy): a thing": false,
		`Revert "feat: a thing"`: true,
	} {
		if got := Required(title); got != want {
			t.Errorf("Required(%q) = %v, want %v", title, got, want)
		}
	}
}

func TestCheckReadsTheLines(t *testing.T) {
	body := "## Summary\n\n```md\n## Release notes\n\n- users: an example\n```\n\n## Release notes\r\n\r\n<!-- a hint -->\r\n- users: **Cards.** One,\r\n  on two lines.\r\n- api: Adds `get<T>` by `@me`.\r\n\r\n## Changes\n\n- users: not this\n"
	s, problems := Check(body, true)
	want := []Line{{"users", "**Cards.** One, on two lines."}, {"api", "Adds `get<T>` by `@me`."}}
	if len(problems) > 0 || !reflect.DeepEqual(s.Lines, want) {
		t.Errorf("got %q, %q; want %q", s.Lines, problems, want)
	}
	if s, problems := Check("## Release notes\n\nNone: only the Nightly\nchanges.\n", true); len(problems) > 0 || s.None != "only the Nightly changes." {
		t.Errorf("None: got %+v, %q", s, problems)
	}
	for _, body := range []string{"", "## Summary\n\nx\n", "## Release notes\n\n<!-- only the hint -->\n"} {
		if _, problems := Check(body, false); len(problems) > 0 {
			t.Errorf("optional %q: %q", body, problems)
		}
		if _, problems := Check(body, true); len(problems) != 1 {
			t.Errorf("required %q: want one problem, got %q", body, problems)
		}
	}
}

func TestCheckRefuses(t *testing.T) {
	for text, want := range map[string]string{
		"None":                                  "needs its reason",
		"None:":                                 "needs its reason",
		"A sentence.":                           "is no `- users",
		"- everyone: hello":                     "is no `- users",
		"- users:":                              "is empty",
		"- users: hello @someone":               "@mention",
		"- users: <b>hello</b>":                 "HTML",
		"- users: ![x](https://mycroblog.dev/)": "an image",
		"- users: [x](https://example.com/)":    "links outside",
		"- users: [x](/relative)":               "links outside",
		"- users: https://mycroblog.dev.evil/":  "links outside",
		"- users: an open ` tick":               "without its pair",
		"- users: " + strings.Repeat("a", 1001): "over the limit",
	} {
		// Optional or not, what is written must be readable.
		_, problems := Check("## Release notes\n\n"+text+"\n", false)
		if !strings.Contains(strings.Join(problems, "\n"), want) {
			t.Errorf("%q: want %q, got %q", text, want, problems)
		}
	}
	if _, problems := Check("## Release notes\n\n- operators: [Upgrading](https://mycroblog.dev/v0.4/operations/database/) and #4146.\n", true); len(problems) > 0 {
		t.Errorf("a link to the site: %q", problems)
	}
}
