#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Build the interactive map of the database's tables (SKILL.md) from this checkout, and try it in a browser.
#
#   map.sh [build|check]    build: write the page; check: open the page built last in Chromium; neither: both
#
# Everything goes to .tmp/table-map/: index.html (the page, one self-contained file), analysis.json (what the Go code
# writes, for a REVIEW line), and the check's screenshots.
#
# Exit status: 0 done; 3 the page is built, and checked, but REVIEW lines are left; anything else failed.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(git -C "$here" rev-parse --show-toplevel)"
out="$root/.tmp/table-map"
mkdir -p "$out"

build() {
  local rev status=0
  rev="$(git -C "$root" log -1 --format='%cs の %h')"
  if [ -n "$(git -C "$root" status --porcelain -- schema internal)" ]; then rev="$rev と未コミットの変更"; fi
  python3 -B "$here/build.py" tables "$root" > "$out/names.json"
  (cd "$root/tools/agentkit" && GOWORK=off go run ./cmd/tablemap "$root" < "$out/names.json") > "$out/analysis.json"
  python3 -B "$here/build.py" page "$root" "$out/analysis.json" "$rev" "$out/index.html" || status=$?
  if [ "$status" = 0 ] || [ "$status" = 3 ]; then echo "page: $out/index.html"; fi
  return "$status"
}

check() {
  if [ ! -d "$root/node_modules/playwright" ]; then "$root/scripts/task.sh" web:install; fi
  (cd "$root/web/e2e" && bun "$here/check.mjs" "$out")
}

status=0
case "${1:-all}" in
  build) build || status=$? ;;
  check) check ;;
  all)
    build || status=$?
    if [ "$status" = 0 ] || [ "$status" = 3 ]; then check; fi
    ;;
  *) sed -n '6p' "$0" | sed 's/^# *//' >&2 && exit 2 ;;
esac
exit "$status"
