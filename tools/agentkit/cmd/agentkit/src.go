// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"os"

	"github.com/mycroblog/my/tools/agentkit/internal/grep"
	"github.com/mycroblog/my/tools/agentkit/internal/repo"
	"github.com/mycroblog/my/tools/agentkit/internal/sources"
)

const srcUsage = `usage: agentkit src list | fetch [<name>,...] | grep <name>[,<name>...] <pattern> [path ...] [grep flags]
       | show <name>:<path>[:<line>|:<from>-<to>]
The sources of ` + sources.File + `, each a copy at its pinned ref in the user cache (AGENTKIT_SOURCES overrides
the directory); grep and show fetch a missing copy first. Cite a line as <name>@<ref>:<path>:<line>.`

// runSrc searches and reads the local copies of the peers' code and the specifications.
func runSrc(r *repo.Repo, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", srcUsage)
	}
	set, err := sources.Load(r.Root, os.Getenv("AGENTKIT_SOURCES"))
	if err != nil {
		return err
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list":
		set.List(os.Stdout)
		return nil
	case "fetch":
		names := ""
		if len(rest) > 0 {
			names = rest[0]
		}
		srcs, err := set.Pick(names)
		if err != nil {
			return err
		}
		return set.Fetch(srcs, os.Stderr)
	case "grep":
		if len(rest) < 2 {
			return fmt.Errorf("%s", srcUsage)
		}
		srcs, err := set.Pick(rest[0])
		if err != nil {
			return err
		}
		o, err := grep.ParseArgs(rest[1:])
		if err != nil {
			return err
		}
		found, err := set.Grep(srcs, o, os.Stdout, os.Stderr)
		if err != nil {
			return err
		}
		if !found {
			return exitError{code: 1}
		}
		return nil
	case "show":
		if len(rest) == 0 {
			return fmt.Errorf("%s", srcUsage)
		}
		for _, ref := range rest {
			if err := set.Show(ref, os.Stdout, os.Stderr); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("unknown src command %q\n%s", sub, srcUsage)
}
