#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Measures the UX of the web client in the lab (ADR-0167 §4; `scripts/task.sh web:e2e-ux`, which builds the test
# build of bin/my first): the scenarios of web/e2e/ux on the working tree's build, and, with UX_BASE, on the build of
# that commit too, made in a worktree of its own on the same machine. The two take turns in UX_ROUNDS rounds, the
# base first in the odd ones and last in the even ones, each running every scenario UX_REPEAT times a round, so that
# the machine's speed, and its drift during the run, moves both alike. Then web/e2e/ux/compare.ts writes the report,
# .tmp/ux/report.md and report.json, judging the commit against the base. Without UX_BASE, or when the base does not
# build, one round of three runs is judged by the thresholds alone.
#
#   scripts/ux-lab.sh [Playwright's arguments]
#
# Environment:
#   UX_BASE     a commit or ref to compare with (fetched from origin when it is not here); empty: none
#   UX_ROUNDS   the rounds with a base (4)
#   UX_REPEAT   the runs of each scenario a side and a round with a base (2)
# It exits non-zero when a scenario failed on the commit's side, after it wrote the report.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"
out=.tmp/ux
sides="$root/$out/sides"
base_src="$root/$out/base-src"
rm -rf "$sides"
mkdir -p "$sides"

base_commit=""
if [ -n "${UX_BASE:-}" ]; then
  if ! base_commit="$(git rev-parse --verify --quiet "${UX_BASE}^{commit}")"; then
    git fetch --no-tags --depth 1 origin "$UX_BASE"
    base_commit="$(git rev-parse FETCH_HEAD)"
  fi
  cleanup() { git worktree remove --force "$base_src" > /dev/null 2>&1 || rm -rf "$base_src"; }
  cleanup
  trap cleanup EXIT
  git worktree add --detach "$base_src" "$base_commit" > /dev/null
  if ! (cd "$base_src" && scripts/task.sh web:install && scripts/task.sh go:bin GO_TAGS=e2e_fakes); then
    echo "ux-lab: the base $base_commit does not build: the commit is judged by the thresholds alone" >&2
    base_commit=""
  fi
fi

failed=0
# run_side SIDE ROUND REPEAT [Playwright's arguments]: one Playwright run of the lab on SIDE's build.
run_side() {
  local side="$1" round="$2" repeat="$3"
  shift 3
  local env=("UX_SIDE_FILE=$sides/$side-$round.json")
  if [ "$side" = base ]; then
    env+=("E2E_MY_BIN=$base_src/bin/my" "UX_BUILD_DIR=$base_src/internal/interface/web/dist" "UX_COMMIT=$base_commit")
  fi
  echo "ux-lab: round $round, the $side" >&2
  if ! (cd web/e2e && env "${env[@]}" bun --bun playwright test -c ux/playwright.config.ts --repeat-each "$repeat" "$@"); then
    if [ "$side" = head ]; then failed=1; fi
  fi
}

if [ -z "$base_commit" ]; then
  run_side head 1 3 "$@"
else
  rounds="${UX_ROUNDS:-4}"
  repeat="${UX_REPEAT:-2}"
  for round in $(seq 1 "$rounds"); do
    if [ $((round % 2)) -eq 1 ]; then order=(base head); else order=(head base); fi
    for side in "${order[@]}"; do run_side "$side" "$round" "$repeat" "$@"; done
  done
fi

(cd web/e2e && bun --bun ux/compare.ts "$sides")
exit "$failed"
