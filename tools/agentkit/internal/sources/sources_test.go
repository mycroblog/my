// SPDX-License-Identifier: AGPL-3.0-only

package sources

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mycroblog/my/tools/agentkit/internal/grep"
)

// upstream makes a repository that stands for a peer: v1 and then v2 of its files, each tagged.
func upstream(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(files map[string]string) {
		t.Helper()
		for p, body := range files {
			full := filepath.Join(dir, p)
			if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	git("init", "-q")
	write(map[string]string{
		"lib/article.ex":        "defmodule Article do\n  # reads an Article\n  def type, do: \"Article\"\nend\n",
		"test/article_test.exs": "test \"Article\" do\nend\n",
		"vendor/dep/article.go": "package dep // Article\n",
		"long.txt":              strings.Repeat("line\n", 300),
	})
	git("add", "-A")
	git("commit", "-q", "-m", "v1")
	git("tag", "v1")
	write(map[string]string{"lib/article.ex": "defmodule Article do\n  def type, do: \"Page\"\nend\n"})
	git("commit", "-q", "-am", "v2")
	git("tag", "v2")
	return dir
}

func load(t *testing.T, list, cache string) *Set {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".claude"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, File), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	set, err := Load(root, cache)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func peer(url, ref string) string {
	return "sources:\n  - name: peer\n    url: " + url + "\n    ref: " + ref + "\n    skip: [vendor]\n    tests: [\"test/**\"]\n"
}

func search(t *testing.T, set *Set, args ...string) (string, bool) {
	t.Helper()
	o, err := grep.ParseArgs(args)
	if err != nil {
		t.Fatal(err)
	}
	var out, log bytes.Buffer
	found, err := set.Grep(set.Sources, o, &out, &log)
	if err != nil {
		t.Fatalf("Grep: %v (%s)", err, log.String())
	}
	return out.String(), found
}

// A search fetches the copy at the pinned tag once, then reads it without the network, and says how to cite.
func TestGrepReadsThePinnedTagOffline(t *testing.T) {
	up := upstream(t)
	cache := t.TempDir()
	set := load(t, peer("file://"+up, "v1"), cache)

	out, found := search(t, set, "Article", "-F")
	if !found {
		t.Fatalf("no match:\n%s", out)
	}
	for _, want := range []string{"== peer@v1 (cite as peer@v1:<path>:<line>)", "lib/article.ex", `3: def type, do: "Article"`, "1 more in 1 test files (--tests)"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "vendor/") {
		t.Errorf("a skipped directory was searched:\n%s", out)
	}

	// The upstream is gone: the copy answers alone.
	if err := os.RemoveAll(up); err != nil {
		t.Fatal(err)
	}
	if out, found := search(t, set, "reads an Article"); !found {
		t.Fatalf("the copy did not answer offline:\n%s", out)
	}
}

// A new ref replaces the copy of the old one, so that a line citing the old ref is checked again.
func TestFetchReplacesTheCopyOfAnOldRef(t *testing.T) {
	up := upstream(t)
	cache := t.TempDir()
	var log bytes.Buffer
	old := load(t, peer("file://"+up, "v1"), cache)
	if err := old.Fetch(old.Sources, &log); err != nil {
		t.Fatal(err)
	}
	set := load(t, peer("file://"+up, "v2"), cache)
	if err := set.Fetch(set.Sources, &log); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "peer@v2" {
		t.Errorf("cache holds %v, want only peer@v2 (log: %s)", entries, log.String())
	}
	if out, found := search(t, set, `"Page"`); !found {
		t.Errorf("v2 not searched:\n%s", out)
	}
	var out bytes.Buffer
	err = set.Show("peer@v1:lib/article.ex:3", &out, &log)
	if err == nil || !strings.Contains(err.Error(), "pinned at peer@v2") {
		t.Errorf("Show of an old ref = %v, want a refusal naming peer@v2", err)
	}
}

func TestShow(t *testing.T) {
	up := upstream(t)
	set := load(t, peer("file://"+up, "v1"), t.TempDir())
	cases := []struct {
		ref       string
		want, not []string
	}{
		{"peer:lib/article.ex:2-3", []string{"== peer@v1:lib/article.ex", "     2    # reads an Article", "     3    def type"}, []string{"     1  "}},
		{"peer@v1:lib/article.ex:3", []string{"     1  defmodule", "     4  end"}, nil},
		{"peer:long.txt", []string{"   200  line", "note: 200 of 300 lines; ask for a range: peer:long.txt:201-300"}, []string{"   201  "}},
		{"peer:../../etc/passwd", nil, nil},
	}
	for _, c := range cases {
		var out, log bytes.Buffer
		err := set.Show(c.ref, &out, &log)
		if c.want == nil {
			if err == nil {
				t.Errorf("Show(%q) printed %q, want an error", c.ref, out.String())
			}
			continue
		}
		if err != nil {
			t.Errorf("Show(%q): %v", c.ref, err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("Show(%q) lacks %q:\n%s", c.ref, w, out.String())
			}
		}
		for _, n := range c.not {
			if strings.Contains(out.String(), n) {
				t.Errorf("Show(%q) has %q:\n%s", c.ref, n, out.String())
			}
		}
	}
}

func TestLoadRefusesABadList(t *testing.T) {
	for name, list := range map[string]string{
		"no ref":   "sources:\n  - name: a\n    url: u\n",
		"twice":    "sources:\n  - {name: a, url: u, ref: r}\n  - {name: a, url: u, ref: r}\n",
		"bad name": "sources:\n  - {name: a@b, url: u, ref: r}\n",
	} {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".claude"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, File), []byte(list), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(root, t.TempDir()); err == nil {
			t.Errorf("%s: Load accepted %q", name, list)
		}
	}
}

func TestIDCutsACommit(t *testing.T) {
	s := Source{Name: "fep", Ref: "7ba1ec7159208520a74f063ce74a977fd0682171"}
	if got := s.ID(); got != "fep@7ba1ec715920" {
		t.Errorf("ID() = %q", got)
	}
}

// The list of the repository is valid.
func TestTheRepositoryList(t *testing.T) {
	set, err := Load(filepath.Join("..", "..", "..", ".."), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Sources) == 0 {
		t.Fatal("no source")
	}
}
