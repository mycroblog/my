#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Prints the check contexts that the changes since BASE touch, one per line, including the contexts that
# depend on them. `scripts/task.sh check:changed` runs the matching `<context>:check` tasks, and scripts/ci-jobs.sh
# picks from them the jobs of .github/workflows/ci.yml.
#
#   scripts/changed-contexts.sh BASE          changes from the merge base of BASE and HEAD to the working tree,
#                                             plus untracked files (local use)
#   scripts/changed-contexts.sh --all         every context
#   scripts/changed-contexts.sh --files FILE  the paths listed in FILE, one per line (CI and tests)
#
# Contexts:
#   docs    what the documents say of the tree, which any change can make wrong: the context maps, which cover every
#           path, the names each document must mention, the links and the rules of the documents, Markdown lint,
#           the ADR numbers (docs:check)
#   go      the Go module, sqlc, and the Go tests                (go:check)
#   i18n    the catalogs and their generated accessors           (i18n:check)
#   api     the OpenAPI spec and the code generated from it      (api:check)
#   web     the Bun workspace: its packages under web/ and the workspace-wide checks (web:check); of its tests,
#           scripts/changed-web-packages.sh picks the packages a change reaches
#   docker  the Dockerfile and the deployments                   (docker:check, the Docker smoke test)
#   shell   the shell scripts, every tracked *.sh                (shell:check)
#   schema  the desired-state schema files                       (db:check-all)
#   agentkit tools/agentkit, a Go module of its own, and the server's go.sum, which bounds its dependencies (agentkit:check)
#   mykit   pkg/mykit and pkg/mybot, the client libraries, Go modules of their own, and their integration tests (mykit:check)
#   tofu the OpenTofu modules of deploy/opentofu          (tofu:check)
#   site    the documentation site web/docs and what it publishes: docs/operations, docs/reference, docs/guide,
#           docs/developers, docs/plugins, docs/README.md (its sidebar), and api/openapi.yaml
#           (site:check: the build of docs:site-build, the tsc, Oxlint, and knip of web/docs, and the check of its translations)
#   e2e     the E2E tests of web/e2e against the demo server (web:e2e, a job of its own rather than a part of `check`):
#           the workspace packages @my/app and @my/e2e depend on (is_e2e), and the server code the demo server builds
#   stories the tests in a browser on the built catalog of the Storybook host web/storybook (web:layout-test,
#           web:browser-test, a job of their own): the host and the workspace packages it depends on, whose stories it
#           composes (is_stories)
#
# A change to shared configuration (Taskfile.yml, .tool-versions, tools/go.mod, and ci.yml, which runs the
# checks, and the actions) selects every context, and so does any path no rule below knows; the tasks of one area
# (tasks/<area>.yml) select that area's contexts and those of the areas whose tasks call it; the other workflows select
# none but docs. Any path no rule knows selects every context: a new kind of file runs everything until a
# rule is added for it. A dependency update selects the contexts of its toolchain only (go.mod: go, mykit, and agentkit;
# bun.lock: the workspace's members, web, i18n, mykit, and site), so a Dependabot pull request runs the jobs that use
# the dependency.
set -euo pipefail

ALL=(docs go i18n api web docker shell schema agentkit mykit tofu site e2e stories)

root="$(cd "$(dirname "$0")/.." && pwd)"

usage() {
  echo "usage: scripts/changed-contexts.sh BASE | --all | --files FILE" >&2
  exit 2
}

[ "$#" -eq 1 ] || [ "$#" -eq 2 ] || usage
case "$1" in
  --all)
    printf '%s\n' "${ALL[@]}"
    exit 0
    ;;
  --files)
    [ "$#" -eq 2 ] || usage
    files="$(cat "$2")"
    ;;
  -*) usage ;;
  *)
    [ "$#" -eq 1 ] || usage
    base="$(git -C "$root" merge-base "$1" HEAD)"
    files="$(
      git -C "$root" diff --name-only "$base" --
      git -C "$root" ls-files --others --exclude-standard
    )"
    ;;
esac

# workspace_dirs NAME... prints the directories of the workspace packages NAME and of every workspace package they
# depend on, directly or not: the Bun workspace's dependency graph, read from the members' package.json (`workspace:`
# versions of dependencies, devDependencies, and peerDependencies).
workspace_dirs() {
  local -A dir_of=() seen=()
  local pattern f name dep queue=("$@")
  for pattern in $(jq -r '.workspaces[]' "$root/package.json"); do
    for f in "$root"/$pattern/package.json; do
      [ -f "$f" ] || continue
      name="$(jq -r .name "$f")"
      f="${f#"$root"/}"
      dir_of[$name]="${f%/package.json}"
    done
  done
  while [ "${#queue[@]}" -gt 0 ]; do
    name="${queue[0]}"
    queue=("${queue[@]:1}")
    [ -n "${seen[$name]:-}" ] && continue
    seen[$name]=1
    echo "${dir_of[$name]}"
    for dep in $(jq -r '[.dependencies, .devDependencies, .peerDependencies] | map(select(. != null) | to_entries[]
      | select(.value | startswith("workspace:")) | .key) | .[]' "$root/${dir_of[$name]}/package.json"); do
      queue+=("$dep")
    done
  done
}
# What the E2E tests run: @my/app, the client the server embeds, and @my/e2e, the tests, the scenario and the demo
# server. What the catalog's tests run: @my/storybook, the host, which depends on each package whose stories it composes.
mapfile -t E2E_DIRS < <(workspace_dirs "@my/app" "@my/e2e")
mapfile -t STORIES_DIRS < <(workspace_dirs "@my/storybook")

# is_e2e PATH: whether the path changes what the E2E tests run: a package of E2E_DIRS, the lockfile that pins their
# dependencies, or the server that the demo server builds from (its Go code, module, spec, schema, and queries).
is_e2e() {
  local dir
  case "$1" in
    context-map.yaml | */context-map.yaml | AGENTS.md | */AGENTS.md) return 1 ;;
    internal/* | cmd/* | api/* | schema/* | queries/* | go.mod | go.sum | bun.lock) return 0 ;;
  esac
  for dir in "${E2E_DIRS[@]}"; do
    case "$1" in "$dir"/*) return 0 ;; esac
  done
  return 1
}

# is_stories PATH: whether the path changes what the catalog's tests run: a package of STORIES_DIRS, or the lockfile that
# pins their dependencies.
is_stories() {
  local dir
  case "$1" in
    context-map.yaml | */context-map.yaml | AGENTS.md | */AGENTS.md) return 1 ;;
    bun.lock) return 0 ;;
  esac
  for dir in "${STORIES_DIRS[@]}"; do
    case "$1" in "$dir"/*) return 0 ;; esac
  done
  return 1
}

declare -A selected=()
select_contexts() {
  local c
  for c in "$@"; do
    selected[$c]=1
  done
}

# task_area_contexts AREA prints the contexts that run the tasks of tasks/AREA.yml.
task_area_contexts() {
  case "$1" in
    db) echo schema ;;
    docs) echo docs site ;;
    # The emoji tables and fonts are generated by hand; the go and web contexts check the generated files.
    emoji) ;;
    agentkit | api | docker | go | i18n | mykit | shell | tofu) echo "$1" ;;
    # web:e2e, web:demo, web:stories and the tests on the built catalog live with the workspace's tasks.
    web) echo web e2e stories ;;
    # The previews and golden files of the emails, which go test reads.
    mail) echo go ;;
    *) echo "${ALL[@]}" ;;
  esac
}

# select_task_area AREA selects the contexts of the tasks of tasks/AREA.yml and of every other area whose tasks call
# one of them (`:AREA:<task>`).
select_task_area() {
  local area="$1" f
  # shellcheck disable=SC2046 # one word per context
  select_contexts $(task_area_contexts "$area")
  for f in "$root"/tasks/*.yml; do
    [ "$(basename "$f" .yml)" = "$area" ] && continue
    if grep -qE ":$area:[a-z]" "$f"; then
      # shellcheck disable=SC2046
      select_contexts $(task_area_contexts "$(basename "$f" .yml)")
    fi
  done
}

# classify PATH selects the contexts of one changed path. Rules add up: web/docs/README.md is docs and site.
classify() {
  local path="$1" known=0
  # The context maps must cover every path, and the documents name what the code has and link to its files, so any
  # change can break the checks of the documents.
  select_contexts docs
  if is_e2e "$path"; then
    select_contexts e2e
  fi
  if is_stories "$path"; then
    select_contexts stories
  fi
  # Every shell script, wherever it is: shell:lint reads every tracked *.sh.
  case "$path" in
    *.sh) select_contexts shell ;;
  esac
  case "$path" in
    # A map file, which `agentkit map check` alone reads, and an agents' instruction file, which agents and agentkit read
    # and no build or test of its directory: the documents' checks alone.
    context-map.yaml | */context-map.yaml | AGENTS.md | */AGENTS.md)
      return
      ;;
    # Shared configuration, which every check runs through: the task runner and its tasks, the tool versions (go-task,
    # sqlc, oapi-codegen, and go-licenses are pinned in tools/go.mod), and the workflows. Everything.
    Taskfile.yml | scripts/task.sh | .tool-versions | .github/workflows/ci.yml | \
      .github/actions/* | scripts/changed-contexts.sh | scripts/ci-jobs.sh | tools/go.mod | tools/go.sum)
      select_contexts "${ALL[@]}"
      return
      ;;
    # The tasks of one area: its contexts, and those of the areas whose tasks call one of its tasks (`:web:build`).
    tasks/*.yml)
      select_task_area "$(basename "$path" .yml)"
      return
      ;;
    # The image the browser tests run in, and what names and builds it.
    .github/images/* | scripts/browser-image.sh)
      select_contexts shell e2e stories
      return
      ;;
    # The other workflows (the slow suite, the Nightly, the release, the previews, the deploys) run no check of a pull
    # request or a merge group.
    .github/workflows/*)
      return
      ;;
    # The dependencies of one toolchain: the contexts that build with them.
    # pkg/mykit/integration and pkg/mybot/integration resolve the server's dependencies, so a bump leaves them untidy.
    # agentkit:deps-check holds tools/agentkit to the module versions of the server's go.sum.
    go.mod | go.sum)
      select_contexts go mykit agentkit
      return
      ;;
    # The workspace of Dependabot's Go updates: go:mod-check reads it, and it names modules of these contexts.
    go.work)
      select_contexts go mykit agentkit
      return
      ;;
    # The indentation and line endings of bun fmt, which web:fmt-check reads for every TS package.
    .editorconfig)
      select_contexts web
      return
      ;;
    # The configuration of the workspace, which every member installs, type-checks, and lints with.
    bun.lock | bunfig.toml | package.json | tsconfig.base.json | .oxlintrc.json | knip.json)
      select_contexts web i18n mykit site
      return
      ;;
    # The bundle of the spec, which the documentation site publishes too (ADR-0150 §5).
    api/openapi.yaml)
      select_contexts api site
      return
      ;;
    # The spec; its dependents (go, web) are added below.
    api/*)
      select_contexts api
      return
      ;;
    # buf, and the Go code of the plugin protocol that api:check keeps fresh.
    tools/buf/* | internal/adapter/plugin/gen/*)
      select_contexts api go
      return
      ;;
    # The npm license check, which the web and mykit contexts run on the workspace too.
    tools/i18n/src/licenses.ts)
      select_contexts i18n web mykit
      return
      ;;
    # The catalogs and their tools: the Go accessors (go, added below as i18n's dependent).
    locales/* | tools/i18n/*)
      select_contexts i18n
      return
      ;;
    # The catalogs of the web packages and @my/i18n, which compiles them for the packages that read them.
    web/*/locales/* | web/i18n/*)
      select_contexts i18n web
      return
      ;;
    # The copy role's knowledge: its word decisions are rules of the copy lint, and its shape a documentation rule.
    .claude/knowledge/copy/*)
      select_contexts i18n
      return
      ;;
  esac
  case "$path" in
    # A Go module of its own: its Go files are not the go context's, and its documents are checked as every other.
    tools/agentkit/*.md)
      return
      ;;
    tools/agentkit/*)
      select_contexts agentkit
      return
      ;;
    scripts/agentkit*.sh)
      select_contexts shell agentkit
      return
      ;;
    # Not the docker context, which deploy/* selects below: no image or Compose file is involved.
    deploy/opentofu/*.md)
      select_contexts tofu
      return
      ;;
    deploy/opentofu/*.sh)
      select_contexts shell tofu
      return
      ;;
    deploy/opentofu/*)
      select_contexts tofu
      return
      ;;
    # pkg/mykit is a Go module of its own too (ADR-0093). Its generated client comes from the spec, and the license
    # scope check of the api context reads its SPDX headers, which mykit:check runs as well.
    pkg/mykit/*.md | pkg/mybot/*.md)
      return
      ;;
    # pkg/mybot, a Go module of its own on top of pkg/mykit (ADR-0093), is checked by the mykit context too.
    pkg/mykit/* | pkg/mybot/*)
      select_contexts mykit
      return
      ;;
  esac
  case "$path" in
    *.md | .markdownlint-cli2.jsonc | docs/* | scripts/adr-new.sh | scripts/adr-numbers.sh)
      known=1
      ;;
  esac
  case "$path" in
    # The documentation site (ADR-0150 §7): its package and the documents it copies in and builds. site:check runs its
    # tsc, Oxlint, and knip.
    web/docs/* | docs/operations/* | docs/reference/* | docs/guide/* | docs/developers/* | docs/plugins/* | docs/README.md)
      select_contexts site
      known=1
      ;;
  esac
  case "$path" in
    # go test fails when the generated configuration or command reference is stale (go:config-docs, go:cli-docs).
    *.go | cmd/* | internal/* | pkg/* | queries/* | sqlc.yaml | .golangci.yml | scripts/sqlc.sh | scripts/go-fakes.sh | scripts/go-shard.sh | scripts/go-work-check.sh | scripts/stable-mtime.py | \
      scripts/go-test-sleep.sh | scripts/go-test-sleep.baseline | docs/reference/configuration.md | docs/reference/cli.md)
      select_contexts go
      known=1
      ;;
  esac
  case "$path" in
    # web:test fails when the Go list generated from web/design-tokens is stale, and a test of web/app-features reads
    # the vectors of the text rules it shares with the server.
    internal/domain/instance/theme_tokens.gen.go | pkg/testkit/fixtures/text/tokens.json)
      select_contexts web
      known=1
      ;;
  esac
  case "$path" in
    schema/* | scripts/db-schema/* | scripts/db-lint.sh | scripts/db-lint-test.sh)
      select_contexts schema go
      known=1
      ;;
  esac
  case "$path" in
    internal/i18n/*)
      select_contexts i18n
      known=1
      ;;
  esac
  case "$path" in
    internal/interface/clientapi/* | scripts/generate.sh | scripts/api-spec-check.sh | scripts/license-scope-check.sh)
      select_contexts api
      known=1
      ;;
  esac
  case "$path" in
    # The server that the integration tests of pkg/mykit and pkg/mybot run (pkg/*/integration); the spec and the client API select
    # mykit through api.
    scripts/mykit-mod-check.sh | internal/platform/platformtest/*)
      select_contexts mykit
      known=1
      ;;
  esac
  case "$path" in
    # The other packages of the workspace under web/, the script that renders the brand icons of web/brand, and the
    # one that picks the packages web:test runs.
    web/docs/*) ;;
    # The brand assets, which the server image embeds.
    web/brand/*)
      select_contexts web docker
      known=1
      ;;
    web/* | scripts/web-icons.sh | scripts/changed-web-packages.sh)
      select_contexts web
      known=1
      ;;
  esac
  case "$path" in
    Dockerfile | .dockerignore | compose.yaml | deploy/* | test/upgrade-test/* | test/federation-live/* | scripts/docker-smoke.sh | scripts/web-sign-in.sh | scripts/upgrade-test.sh | scripts/federation-live.sh)
      select_contexts docker
      known=1
      ;;
  esac
  case "$path" in
    scripts/*.sh | scripts/announce-release.cjs)
      select_contexts shell
      known=1
      ;;
  esac
  case "$path" in
    # tofu:env-check reads the configuration reference and names the guides, and tofu-workers-check.sh keeps the lists of
    # modules/workers in step with the server's job types and the table of what stays together. A change to the
    # configuration schema changes the reference and the settings list (under deploy/opentofu), so tofu:coverage runs.
    scripts/tofu-* | docs/reference/configuration.md | docs/operations/deploy-opentofu.md | docs/operations/deploy-google-cloud.md | docs/operations/deploy-aws.md | docs/operations/billing-import.md | internal/platform/job_types.go | docs/operations/running.md)
      select_contexts tofu
      known=1
      ;;
  esac
  case "$path" in
    # Files no check reads.
    LICENSE | .gitignore | .git-blame-ignore-revs | .claude/* | .github/*)
      known=1
      ;;
  esac
  if [ "$known" -eq 0 ]; then
    select_contexts "${ALL[@]}"
  fi
}

while IFS= read -r path; do
  [ -n "$path" ] && classify "$path"
done <<< "$files"

# Dependents: the API code is generated into Go and pkg/mykit, and the Go i18n accessors are Go.
[ -n "${selected[api]:-}" ] && select_contexts go mykit
[ -n "${selected[i18n]:-}" ] && select_contexts go

for c in "${ALL[@]}"; do
  if [ -n "${selected[$c]:-}" ]; then
    echo "$c"
  fi
done
