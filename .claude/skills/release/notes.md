# Review the release notes

A program makes the whole draft (`scripts/release-notes.sh`). "Main changes", "For operators" and "For API and library
users" are the lines that the authors of the pull requests wrote under `## Release notes`; a program checked only their
form, and a description can be edited after the merge. The rest comes from the repository. Correct a line in its pull
request when the release is not tagged yet, and in the draft afterwards. Check that:

- Each line is true, is written for its reader, and says what to do when there is something to do. Two pull requests
  about one thing may become one line.
- What **Upgrading**, **Breaking changes** and **API changes** list has its explanation in a line above when an operator
  or a client has to act on it: a removed setting, a data upgrade step, a removed operation.
- A removal of data names the release that carried the data over: operators must have upgraded through it. Check it with
  the new release's `my schema apply -dry-run` on a database of the previous release.
- An operation marked in bold under **Removed** breaks the deprecation period (ADR-0090 §8), which only a security fix
  may do. A new deprecation's Sunset falls after the next planned minor release.
- ActivityPub formats and federated identifiers never change in a release; never list them as broken.
