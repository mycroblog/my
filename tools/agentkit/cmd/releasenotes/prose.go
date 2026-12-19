// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/mycroblog/my/tools/agentkit/internal/relnotes"
)

// headings are the sections of the prose, by the reader that a line names (relnotes.Readers).
var headings = map[string]string{"users": "## Main changes", "operators": "## For operators", "api": "## For API and library users"}

type pullRequest struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

func readPRs(path string) ([]pullRequest, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var prs []pullRequest
	for dec := json.NewDecoder(f); ; {
		var pr pullRequest
		if err := dec.Decode(&pr); errors.Is(err, io.EOF) {
			return prs, nil
		} else if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		prs = append(prs, pr)
	}
}

// checkOne checks the section of one pull request, before its merge.
func checkOne(title string, body io.Reader) error {
	text, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	if _, problems := relnotes.Check(string(text), relnotes.Required(title)); len(problems) > 0 {
		return errors.New("the release notes in the description of this pull request:\n  " + strings.Join(problems, "\n  ") + "\nfix: " + relnotes.Format + ". Edit the description on GitHub, then run this job again.")
	}
	return nil
}

// writeProse puts the lines of the pull requests under their readers' headings. It also returns the commits marked !
// without those of a pull request whose section says None: they break nothing outside the repository.
func writeProse(prs []pullRequest, commits []commit, api apiComparison) (string, []commit, error) {
	prs = slices.Clone(prs)
	slices.SortFunc(prs, func(a, b pullRequest) int {
		return cmp.Or(cmp.Compare(relnotes.Rank(a.Title), relnotes.Rank(b.Title)), cmp.Compare(a.Number, b.Number))
	})
	var problems []string
	lines := map[string][]string{}
	silent := map[int]bool{}
	for _, pr := range prs {
		marked := slices.ContainsFunc(commits, func(c commit) bool { return c.pr == pr.Number })
		section, wrong := relnotes.Check(pr.Body, marked || relnotes.Required(pr.Title))
		for _, p := range wrong {
			problems = append(problems, fmt.Sprintf("#%d (%s): %s", pr.Number, pr.Title, p))
		}
		silent[pr.Number] = section.None != ""
		for _, l := range section.Lines {
			lines[l.Reader] = append(lines[l.Reader], fmt.Sprintf("- %s (#%d)", l.Text, pr.Number))
		}
	}
	for _, id := range api.against {
		if !slices.ContainsFunc(lines["api"], func(l string) bool { return strings.Contains(l, "`"+id+"`") }) {
			problems = append(problems, fmt.Sprintf("`%s` is removed without its deprecation period, which only a security fix allows: the `- api: ` line of its pull request must name it and say why", id))
		}
	}
	if len(problems) > 0 {
		return "", nil, errors.New("the descriptions of the merged pull requests need a fix:\n  " + strings.Join(problems, "\n  ") + "\nfix: edit them on GitHub and run this again; " + relnotes.Format)
	}
	var b strings.Builder
	for _, reader := range relnotes.Readers {
		b.WriteString(headings[reader] + "\n\n")
		if len(lines[reader]) == 0 {
			b.WriteString("None.\n\n")
			continue
		}
		b.WriteString(strings.Join(lines[reader], "\n") + "\n\n")
	}
	return b.String(), slices.DeleteFunc(slices.Clone(commits), func(c commit) bool { return silent[c.pr] }), nil
}
