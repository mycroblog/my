// SPDX-License-Identifier: AGPL-3.0-only

// Package sources keeps local copies of the primary sources agents research: the other servers' code at the tags
// my is tested against, and the specifications. Each source is a shallow clone at a pinned ref in the user's cache,
// shared by every worktree, searched with agentkit's grep, and cited as <name>@<ref>:<path>:<line>.
package sources

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/mycroblog/my/tools/agentkit/internal/grep"
	"github.com/mycroblog/my/tools/agentkit/internal/repo"
)

// File is the list of sources, from the repository root.
const File = ".claude/sources.yaml"

// Source is one repository at one ref.
type Source struct {
	Name string   `yaml:"name"`
	URL  string   `yaml:"url"`
	Ref  string   `yaml:"ref"`   // a tag, or a commit for a repository without releases
	Skip []string `yaml:"skip"`  // directories left out of the checkout (vendored code, built assets)
	Test []string `yaml:"tests"` // globs of its tests and fixtures, which grep shows only with --tests
	Note string   `yaml:"note"`  // what it holds, for list
}

// ID is how a line cites the source: <name>@<ref>, with a commit cut to 12 characters.
func (s Source) ID() string {
	ref := s.Ref
	if isCommit(ref) {
		ref = ref[:12]
	}
	return s.Name + "@" + ref
}

func isCommit(ref string) bool {
	if len(ref) != 40 {
		return false
	}
	for _, c := range ref {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

// Set is the sources and the directory that holds their copies.
type Set struct {
	Sources []Source
	Dir     string
}

// Load reads the list of the repository at root. The copies live in dir; empty means
// <user cache>/mycroblog/sources.
func Load(root, dir string) (*Set, error) {
	b, err := os.ReadFile(filepath.Join(root, File))
	if err != nil {
		return nil, err
	}
	var f struct {
		Sources []Source `yaml:"sources"`
	}
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	seen := map[string]bool{}
	for _, s := range f.Sources {
		switch {
		case s.Name == "" || s.URL == "" || s.Ref == "":
			return nil, fmt.Errorf("%s: a source needs name, url and ref: %+v", File, s)
		case strings.ContainsAny(s.Name, "@/,: "):
			return nil, fmt.Errorf("%s: name %q has one of @/,: or a space", File, s.Name)
		case seen[s.Name]:
			return nil, fmt.Errorf("%s: %q is listed twice", File, s.Name)
		}
		seen[s.Name] = true
	}
	if dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(cache, "mycroblog", "sources")
	}
	return &Set{Sources: f.Sources, Dir: dir}, nil
}

// Path is the directory of the copy of s.
func (set *Set) Path(s Source) string { return filepath.Join(set.Dir, s.ID()) }

func (set *Set) present(s Source) bool {
	_, err := os.Stat(filepath.Join(set.Path(s), ".git"))
	return err == nil
}

// Pick resolves a comma-separated list of names; "all" or nothing is every source.
func (set *Set) Pick(names string) ([]Source, error) {
	if names == "" || names == "all" {
		return set.Sources, nil
	}
	var out []Source
	for _, n := range strings.Split(names, ",") {
		n, _, _ = strings.Cut(n, "@")
		found := false
		for _, s := range set.Sources {
			if s.Name == n {
				out, found = append(out, s), true
			}
		}
		if !found {
			return nil, fmt.Errorf("no source %q in %s (agentkit src list)", n, File)
		}
	}
	return out, nil
}

// List prints each source, its ref, and whether its copy is here.
func (set *Set) List(w io.Writer) {
	width := 0
	for _, s := range set.Sources {
		width = max(width, len(s.ID()))
	}
	for _, s := range set.Sources {
		state := "not fetched (agentkit src fetch " + s.Name + ")"
		if set.present(s) {
			state = set.Path(s)
		}
		fmt.Fprintf(w, "%-*s  %s\n  %s\n", width, s.ID(), s.Note, state)
	}
}

// Fetch makes the copy of each source that is not here, and removes the copies of the refs no longer listed.
// log receives one line per source.
func (set *Set) Fetch(srcs []Source, log io.Writer) error {
	if err := os.MkdirAll(set.Dir, 0o750); err != nil {
		return err
	}
	var errs []error
	for _, s := range srcs {
		if set.present(s) {
			fmt.Fprintf(log, "%s: here\n", s.ID())
		} else {
			fmt.Fprintf(log, "%s: fetching %s\n", s.ID(), s.URL)
			if err := set.clone(s); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", s.ID(), err))
				continue
			}
		}
		old, _ := filepath.Glob(filepath.Join(set.Dir, s.Name+"@*"))
		for _, o := range old {
			if o != set.Path(s) {
				fmt.Fprintf(log, "%s: removing %s\n", s.ID(), filepath.Base(o))
				if err := os.RemoveAll(o); err != nil {
					errs = append(errs, err)
				}
			}
		}
	}
	return errors.Join(errs...)
}

// clone fetches the one commit of the ref into a temporary directory and moves it into place, so that an
// interrupted fetch leaves nothing that looks fetched.
func (set *Set) clone(s Source) error {
	tmp, err := os.MkdirTemp(set.Dir, ".fetch-"+s.Name+"-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	steps := [][]string{{"init", "-q"}}
	if len(s.Skip) > 0 {
		patterns := []string{"/*"}
		for _, d := range s.Skip {
			patterns = append(patterns, "!/"+strings.Trim(d, "/")+"/")
		}
		steps = append(steps, append([]string{"sparse-checkout", "set", "--no-cone"}, patterns...))
	}
	steps = append(steps,
		[]string{"fetch", "-q", "--depth", "1", "--filter=blob:none", s.URL, s.Ref},
		[]string{"-c", "advice.detachedHead=false", "checkout", "-q", "FETCH_HEAD"})
	for _, args := range steps {
		if _, err := repo.Git(tmp, args...); err != nil {
			return err
		}
	}
	return os.Rename(tmp, set.Path(s))
}

// ready fetches s when its copy is not here yet.
func (set *Set) ready(s Source, log io.Writer) error {
	if set.present(s) {
		return nil
	}
	return set.Fetch([]Source{s}, log)
}

// Grep runs agentkit grep over the copy of each source, under a line that says how to cite a match.
func (set *Set) Grep(srcs []Source, o grep.Options, w, log io.Writer) (bool, error) {
	matched := false
	for _, s := range srcs {
		if err := set.ready(s, log); err != nil {
			return matched, err
		}
		dir := set.Path(s)
		o.TestGlobs = s.Test
		fmt.Fprintf(w, "== %s (cite as %s:<path>:<line>)\n", s.ID(), s.ID())
		found, err := grep.Run(&repo.Repo{Root: dir, Common: filepath.Join(dir, ".git")}, dir, o, w)
		if err != nil {
			return matched, err
		}
		matched = matched || found
	}
	return matched, nil
}

// showLines is the most lines Show prints of a file given without a range.
const showLines = 200

// Show prints the lines of a ref <name>[@<ref>]:<path>[:<from>[-<to>]], numbered. A ref other than the listed
// one is refused: the copy holds the listed ref only.
func (set *Set) Show(ref string, w, log io.Writer) error {
	name, rest, ok := strings.Cut(ref, ":")
	if !ok {
		return fmt.Errorf("usage: agentkit src show <name>:<path>[:<from>-<to>]")
	}
	srcs, err := set.Pick(name)
	if err != nil {
		return err
	}
	s := srcs[0]
	if _, at, ok := strings.Cut(name, "@"); ok && s.Name+"@"+at != s.ID() {
		return fmt.Errorf("%s is pinned at %s, not %s: check the cited line again at %s", s.Name, s.ID(), name, s.ID())
	}
	p, from, to := rest, 1, 0
	if i := strings.LastIndexByte(rest, ':'); i >= 0 {
		if f, t, ok := lineRange(rest[i+1:]); ok {
			p, from, to = rest[:i], f, t
		}
	}
	if err := set.ready(s, log); err != nil {
		return err
	}
	clean := path.Clean("/" + filepath.ToSlash(p))[1:]
	f, err := os.Open(filepath.Join(set.Path(s), filepath.FromSlash(clean)))
	if err != nil {
		return fmt.Errorf("%s: no file %s (agentkit src grep %s -l <pattern>)", s.ID(), clean, s.Name)
	}
	defer func() { _ = f.Close() }()
	limit := to
	if to == 0 {
		limit = from + showLines - 1
	}
	fmt.Fprintf(w, "== %s:%s\n", s.ID(), clean)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	n := 0
	for sc.Scan() {
		n++
		if n >= from && n <= limit {
			fmt.Fprintf(w, "%6d  %s\n", n, sc.Text())
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if to == 0 && n > limit {
		fmt.Fprintf(w, "note: %d of %d lines; ask for a range: %s:%s:%d-%d\n", limit-from+1, n, s.Name, clean, limit+1, min(n, limit+showLines))
	}
	return nil
}

// around is the lines Show prints on each side of a single cited line.
const around = 20

// lineRange reads <from>-<to>, <from>- (to the end, at most showLines), or <line>, which stands for the lines
// around it.
func lineRange(s string) (from, to int, ok bool) {
	a, b, dash := strings.Cut(s, "-")
	from, err := strconv.Atoi(a)
	if err != nil || from < 1 {
		return 0, 0, false
	}
	if !dash {
		return max(1, from-around), from + around, true
	}
	if b == "" {
		return from, 0, true
	}
	to, err = strconv.Atoi(b)
	if err != nil || to < from {
		return 0, 0, false
	}
	return from, to, true
}
