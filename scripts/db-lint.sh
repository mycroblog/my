#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Fails when the desired-state schema of one dialect cannot upgrade a database of a base schema without losing or
# rewriting data (ADR-0023 §6): `scripts/task.sh db:lint BASE=<ref> DB_DIALECT=sqlite|postgres` runs it.
#
#   scripts/db-lint.sh [options]
#     --dialect sqlite|postgres  the dialect (required)
#     --dev-url URL              PostgreSQL: a database where the lint may create a schema (required for postgres)
#     --base REF                 compare with the dialect's schema at the merge base of REF and HEAD (default: origin/main)
#     --base-dir DIR             compare with the schema files in DIR instead (tests)
#     --target-dir DIR           the schema files to check (default: the dialect's schema of the working tree)
#     --allow-destructive        report destructive changes but do not fail on them; the target must still apply
#
# It copies the base and the target into temporary directories (scripts/schema-files.sh) and runs
# `go run ./scripts/db-schema lint` on them, which applies the base to a scratch database, plans and applies the target on top
# of it with schemycro, and classifies the changes (ADR-0023 §6). No migration file is left in the repository. A change
# is destructive when it is not class A of ADR-0023 §5: a dropped table or column (a renamed column is a drop and an
# add), a changed type, NOT NULL on an existing column or a new one without DEFAULT, a new unique index or constraint,
# a CHECK on existing columns that does not only widen a list of values, and the like.
#
# Exit status: 0 when the change is additive (or destructive with --allow-destructive), 1 when it is destructive or
# the target does not apply on top of the base, 2 on a usage error.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"

usage() {
  sed -n '7,14p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

dialect="" dev_url="" base="origin/main" base_dir="" target_dir="" allow=0
while [ "$#" -gt 0 ]; do
  case "$1" in
    --dialect) dialect="${2:-}" && shift ;;
    --dev-url) dev_url="${2:-}" && shift ;;
    --base) base="${2:-}" && shift ;;
    --base-dir) base_dir="${2:-}" && shift ;;
    --target-dir) target_dir="${2:-}" && shift ;;
    --allow-destructive) allow=1 ;;
    *) usage ;;
  esac
  shift
done
case "$dialect" in sqlite | postgres) ;; *) usage ;; esac
[ "$dialect" = sqlite ] || [ -n "$dev_url" ] || usage

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/base" "$work/target" "$work/tree"

# The base: the files of DIR, or the dialect's schema at the commit BASE (scripts/schema-files.sh; none when the commit
# has no schema).
if [ -n "$base_dir" ]; then
  cp "$base_dir"/*.sql "$work/base/"
  label="$base_dir"
else
  # The merge base of BASE and HEAD, so that a change merged into BASE after the branch started is not read as this
  # branch undoing it. A shallow clone without the history (the merge queue's) compares with BASE itself.
  ref="$base"
  base="$(git -C "$root" merge-base "$base" HEAD 2> /dev/null || echo "$base")"
  if git -C "$root" cat-file -e "$base:schema" 2> /dev/null; then
    git -C "$root" archive --format=tar "$base" schema | tar -x -C "$work/tree"
    "$root/scripts/schema-files.sh" "$dialect" "$work/base" "$work/tree"
  fi
  label="$ref (merge base $(git -C "$root" rev-parse --short "$base^{commit}"))"
fi
if [ -n "$target_dir" ]; then
  cp "$target_dir"/*.sql "$work/target/"
else
  "$root/scripts/schema-files.sh" "$dialect" "$work/target"
  target_dir="the working tree"
fi
echo "db:lint ($dialect): $label -> $target_dir"

args=(lint -dialect "$dialect" -base-dir "$work/base" -target-dir "$work/target")
if [ "$dialect" = postgres ]; then args+=(-dev-url "$dev_url"); fi
if [ "$allow" = 1 ]; then args+=(-allow-destructive); fi
status=0
(cd "$root" && go run ./scripts/db-schema "${args[@]}") || status=$?
exit "$status"
