#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Makes a release's notes (.claude/skills/release/notes.md says how the decider reviews them) for
# .github/workflows/release.yml, and checks the part of them that a pull request carries for ci.yml. Nothing in them is
# written at the release: what a change means to its readers is in the section "## Release notes" of its pull request's
# description, and the rest (Upgrading, Breaking changes, API changes, mykit, and mybot) comes from the repository's
# state at HEAD and at the previous release. tools/agentkit/cmd/releasenotes reads both. The commands need Go and gh, and
# change nothing. scripts/release-notes-test.sh tests them.
#
#   scripts/release-notes.sh draft VERSION [PREVIOUS]   Print the notes, without the container image. It fails, and names
#                                                       the pull requests, when one lacks the section it has to have.
#                                                       PREVIOUS is the tag to compare with, as release.yml's input of
#                                                       that name: pre-releases only.
#   scripts/release-notes.sh check PR                   Check the section of a pull request, as it is on GitHub now.
#
# The previous release is the latest patch of the same minor version, or the latest release of the one before
# (scripts/previous-minor.sh) for vX.Y.0. Only published releases count: a version that was tagged and never published
# announced nothing. RELEASE_NOTES_TODAY (YYYY-MM-DD) replaces today's date, which tells the Sunset dates that have
# passed. RELEASE_NOTES_BODY_LIMIT replaces GitHub's limit on a Release's body.
set -euo pipefail

scripts="$(cd "$(dirname "$0")" && pwd)"
root="$(dirname "$scripts")"

# The files that tools/agentkit/cmd/releasenotes reads, at each release, besides schema/*/*.sql.
FILES=(internal/platform/setup_dbupgrade.go internal/platform/config/retired.go docs/reference/configuration.md api/openapi.yaml)

work=""
trap '[ -z "$work" ] || rm -rf "$work"' EXIT

die() {
  echo "release-notes: $*" >&2
  exit 1
}

releasenotes() {
  (cd "$root/tools/agentkit" && GOWORK=off CGO_ENABLED=0 go run ./cmd/releasenotes "$@")
}

# extract REF DIR copies the FILES and the schema of REF that exist to DIR.
extract() {
  local file
  while IFS= read -r file; do
    mkdir -p "$2/$(dirname "$file")"
    git show "$1:$file" > "$2/$file"
  done < <(git ls-tree -r --name-only "$1" -- "${FILES[@]}" schema | grep -E '^schema/[^/]+/[a-z]+\.sql$|^[^s]' || true)
}

# merges PREVIOUS prints each commit of the first-parent line after PREVIOUS: <sha> TAB <the pull request that the merge
# queue merged with it, or 0>.
merges() {
  git log --first-parent --format='%H%x09%s' "$1..HEAD" |
    sed -E 's/\tMerge pull request #([0-9]+) .*/\t\1/; t; s/\t.*/\t0/'
}

# breaking_commits < MERGES prints each commit marked ! of the merges:
# <sha> TAB <subject> TAB <paths, by commas> TAB <pull request, or 0>.
breaking_commits() {
  local merge pr sha subject marked='^[a-z]+(\([^)]*\))?!: '
  while IFS=$'\t' read -r merge pr; do
    while IFS=$'\t' read -r sha subject; do
      if [[ "$subject" =~ $marked ]]; then
        printf '%s\t%s\t%s\t%s\n' "$sha" "${subject//$'\t'/ }" "$(git diff-tree --no-commit-id --name-only -r "$sha" | paste -sd ,)" "$pr"
      fi
    done < <(git log --no-merges --format='%h%x09%s' "$merge^1..$merge")
  done
}

# A Release's body takes at most 125,000 characters. The count is in bytes here, which are never fewer than characters.
BODY_LIMIT="${RELEASE_NOTES_BODY_LIMIT:-125000}"

cmd_draft() {
  [ $# -eq 1 ] || [ $# -eq 2 ] || die "usage: draft VERSION [PREVIOUS]"
  local version="$1" previous="${2:-}" published upgrade_from earlier="" core
  "$scripts/release-libraries.sh" npm-dist-tag "$version" > /dev/null
  if [ -n "$previous" ]; then
    [[ "$version" == *-* ]] || die "PREVIOUS is for pre-releases only: $version"
    if ! [[ "$previous" =~ ^v[0-9] ]] || ! git rev-parse -q --verify "refs/tags/$previous" > /dev/null; then
      die "PREVIOUS must be a release tag (v...): $previous"
    fi
    upgrade_from="$previous"
  else
    published="$(gh release list --exclude-drafts --exclude-pre-releases --limit 1000 --json tagName --jq '.[].tagName')"
    upgrade_from="$("$scripts/previous-minor.sh" "$version" <<< "$published")"
    core="${version%%-*}"
    # The releases of the same minor version before this one, newest first.
    earlier="$(grep -E "^${core%.*}\\.[0-9]+$" <<< "$published" |
      awk -F. -v patch="${core##*.}" '$3 + 0 < patch + 0' | sort -t. -k3,3nr | paste -sd ' ' || true)"
    previous="${earlier%% *}"
    previous="${previous:-$upgrade_from}"
    [ -n "$previous" ] || die "no published release before $version to compare with"
  fi

  work="$(mktemp -d)"
  mkdir -p "$work/old" "$work/new" "$work/shipped" "$work/out"
  extract HEAD "$work/new"
  extract "$previous" "$work/old"
  [ -z "$upgrade_from" ] || extract "$upgrade_from" "$work/shipped"
  merges "$previous" > "$work/merges"
  breaking_commits < "$work/merges" > "$work/commits"
  local pr
  while IFS= read -r pr; do
    gh pr view "$pr" --json number,title,body
  done < <(cut -f2 "$work/merges" | grep -vx 0 || true) > "$work/prs"

  releasenotes -version "$version" -previous "$previous" -upgrade-from "$upgrade_from" -earlier "$earlier" \
    -today "${RELEASE_NOTES_TODAY:-$(date -u +%F)}" -old "$work/old" -new "$work/new" -shipped "$work/shipped" \
    -commits "$work/commits" -prs "$work/prs" -out "$work/out"

  {
    printf 'These notes list what changed since [%s](https://github.com/mycroblog/my/releases/tag/%s).\n\n' "$previous" "$previous"
    cat "$work/out/prose.md" "$work/out/sections.md"
    "$scripts/release-libraries.sh" notes "$version" "$work/out/mykit.md" "$work/out/mybot.md"
    printf '\n**Full Changelog**: https://github.com/mycroblog/my/compare/%s...%s\n' "$previous" "$version"
  } > "$work/body.md"
  [ "$(wc -c < "$work/body.md")" -le "$BODY_LIMIT" ] || die "the notes are over the limit of $BODY_LIMIT bytes"
  cat "$work/body.md"
}

cmd_check() {
  [ $# -eq 1 ] || die "usage: check PR"
  local title
  title="$(gh pr view "$1" --json title --jq .title)"
  gh pr view "$1" --json body --jq .body | releasenotes check "$title"
}

[ $# -ge 1 ] || die "usage: $0 draft|check ..."
command="$1"
shift
case "$command" in
  draft) cmd_draft "$@" ;;
  check) cmd_check "$@" ;;
  *) die "unknown command: $command" ;;
esac
