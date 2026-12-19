#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Tests scripts/release-notes.sh on git repositories in a temporary directory, made of this repository's files and of
# small fixtures; it changes no file of the repository.
#
#   scripts/release-notes-test.sh

# shellcheck disable=SC2016 # The expected texts hold Markdown's backticks, not commands.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
script="$root/scripts/release-notes.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# The fixtures' repositories ignore the configuration of whoever runs this.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com
export RELEASE_NOTES_TODAY=2026-06-01

failed=0
fail() {
  echo "FAIL: $*" >&2
  failed=1
}

# expect_has NAME TEXT WANT...: TEXT has each WANT.
expect_has() {
  local name="$1" text="$2" want
  shift 2
  for want in "$@"; do
    [[ "$text" == *"$want"* ]] || fail "$name: no '$want' in:"$'\n'"$text"
  done
}

# expect_not NAME TEXT UNWANTED...: TEXT has no UNWANTED.
expect_not() {
  local name="$1" text="$2" unwanted
  shift 2
  for unwanted in "$@"; do
    [[ "$text" != *"$unwanted"* ]] || fail "$name: '$unwanted' in:"$'\n'"$text"
  done
}

# section NAME TEXT prints the section of TEXT under the heading "## NAME".
section() {
  awk -v want="## $1" '/^## / { on = ($0 == want) } on' <<< "$2"
}

# commit SUBJECT commits everything in the current repository.
commit() {
  git add -A
  git commit -q --allow-empty -m "$1"
}

# GitHub, as the script reads it: the published releases are the tags vX.Y.Z of the repository, without those in
# $work/unpublished, and a pull request is $work/prs/<number> (its title, then its description).
mkdir "$work/bin" "$work/prs"
: > "$work/unpublished"
cat > "$work/bin/gh" << 'FAKE'
#!/usr/bin/env bash
set -euo pipefail
case "$1 $2 $*" in
  "release list "*) git tag -l 'v[0-9]*' | grep -v -e - | grep -vxF -f "$WORK/unpublished" || true ;;
  "pr view "*"--jq .title") head -n 1 "$WORK/prs/$3" ;;
  "pr view "*"--jq .body") tail -n +2 "$WORK/prs/$3" ;;
  "pr view "*) jq -n --argjson n "$3" --arg t "$(head -n 1 "$WORK/prs/$3")" --arg b "$(tail -n +2 "$WORK/prs/$3")" '{number: $n, title: $t, body: $b}' ;;
  *) echo "unexpected: gh $*" >&2 && exit 1 ;;
esac
FAKE
chmod +x "$work/bin/gh"
export WORK="$work" PATH="$work/bin:$PATH"

# pr NUMBER TITLE [LINE...] writes the pull request, with the lines as its section.
pr() {
  local number="$1" title="$2"
  shift 2
  {
    printf '%s\n## Summary\n\nFor developers.\n\n' "$title"
    if [ $# -gt 0 ]; then printf '## Release notes\n\n'; fi
    printf '%s\n' "$@"
    printf '\n## Changes\n\n- x\n'
  } > "$work/prs/$number"
}

# land NUMBER merges the commits since the last merge as the merge queue does: the main line gets only a merge commit.
land() {
  local tip
  tip="$(git rev-parse HEAD)"
  git reset -q --hard "$main"
  git merge -q --no-ff -m "Merge pull request #$1 from mycroblog/topic" "$tip"
  main="$(git rev-parse HEAD)"
}

draft() {
  "$script" draft "$@"
}

copy_real_files() {
  local file
  for file in internal/platform/setup_dbupgrade.go internal/platform/config/retired.go docs/reference/configuration.md api/openapi.yaml; do
    mkdir -p "$(dirname "$file")"
    cp "$root/$file" "$file"
  done
  mkdir schema
  for file in "$root"/schema/[0-9]*-*/; do
    mkdir "schema/$(basename "$file")"
    cp "$file"*.sql "schema/$(basename "$file")/"
  done
}

# --- This repository's files: a release with nothing to tell. These fail when a file moves or takes a form the script
# cannot read, which would otherwise read as "None" in a release's notes.
mkdir "$work/real"
cd "$work/real"
git init -q
copy_real_files
commit "feat!: everything so far"
git tag v0.0.0-test.1
git tag pkg/mykit/v0.0.0-test.1
git tag v0.1.0-rc.1
if draft v0.1.0 > "$work/out" 2>&1; then fail "no release to compare with: want an error"; fi
expect_has "no release to compare with" "$(cat "$work/out")" "no published release before v0.1.0"

git tag v0.1.0
commit "fix: something small"
same="$(draft v0.2.0)"
expect_has "nothing changed" "$same" "what changed since [v0.1.0](https://github.com/mycroblog/my/releases/tag/v0.1.0)" "**Data upgrade steps**: None."\
  "**Schema changes that \`my schema apply\` makes**: None." "**What takes time**: None."\
  "**To do by hand**: None."
expect_has "nothing breaks" "$(section "Breaking changes" "$same")" $'## Breaking changes\n\nNone.'
expect_has "no API change" "$(section "API changes" "$same")" $'## API changes\n\nNone.'
expect_has "no mykit change" "$(section mykit "$same")" $'with provenance)\n\nNone.'
expect_has "no mybot change" "$(section mybot "$same")" $'\nNo breaking change.\n'
expect_not "nothing is left to write by hand" "$same" "<!--"

# --- Fixtures with a change of every kind.
mkdir "$work/fixture"
cd "$work/fixture"
git init -q
mkdir -p internal/platform/config docs/reference api schema/10-t pkg/mykit/ts/src pkg/mybot

upgrades() {
  cat > internal/platform/setup_dbupgrade.go << EOF
package platform

func (a *App) dataUpgrades() DataUpgrades {
	return DataUpgrades{$1}
}
EOF
}

retired() {
  cat > internal/platform/config/retired.go << EOF
package config

var retiredKeys$1
EOF
}

upgrades ""
retired " []retiredKey"
cat > docs/reference/configuration.md << 'EOF'
| Key | Environment variable | Default | Required | Secret |
| --- | --- | --- | --- | --- |
| [`listen`](#listen) | `MY_LISTEN` | `:8080` | no | no |
| [`old_host`](#old_host) | `MY_OLD_HOST` | none | no | no |
| [`gone`](#gone) | `MY_GONE` | none | no | no |
| [`vanished`](#vanished) | `MY_VANISHED` | none | no | no |
| [`token`](#token) | `MY_TOKEN` | none | no | yes |
EOF
cat > api/openapi.yaml << 'EOF'
openapi: 3.1.0
paths:
  /things:
    get:
      operationId: listThings
      parameters:
        - $ref: '#/components/parameters/Limit'
        - name: old
          in: query
    post:
      operationId: createThing
  /due:
    get:
      operationId: getDue
      deprecated: true
      x-sunset: {deprecated: 2026-01-01, sunset: 2026-05-01}
  /future:
    get:
      operationId: getFuture
      deprecated: true
      x-sunset: {deprecated: "2026-01-01", sunset: "2027-01-01"}
  /removed-ok:
    get:
      operationId: getRemovedOk
      deprecated: true
      x-sunset: {deprecated: 2026-01-01, sunset: 2026-05-01}
  /removed-early:
    get:
      operationId: getRemovedEarly
      deprecated: true
      x-sunset: {deprecated: 2026-01-01, sunset: 2027-01-01}
  /removed-bad:
    get:
      operationId: getRemovedBad
  /soon:
    get:
      operationId: getSoon
components:
  parameters:
    Limit:
      name: limit
      in: query
  securitySchemes:
    oauth2:
      type: oauth2
      flows:
        authorizationCode:
          scopes:
            read: Read.
            old:scope: Old.
  schemas:
    Thing:
      type: object
      required: [id]
      properties:
        id: {type: string}
        count: {type: integer}
        dropped: {type: string}
        nested:
          type: object
          properties:
            inner: {type: string}
    Gone:
      type: object
      properties:
        x: {type: string}
EOF
cat > schema/10-t/postgres.sql << 'EOF'
-- A comment; with a semicolon, and 'a quote.
CREATE TABLE t (
  id int NOT NULL PRIMARY KEY, -- the key
  kind text NOT NULL CHECK (kind IN ('a', 'b;(')),
  old text,
  state text,
  size int CHECK (size > 0)
);
CREATE INDEX t_kind ON t (kind);
CREATE INDEX t_state ON t (state);
CREATE TABLE gone (id int);
CREATE INDEX gone_id ON gone (id);
EOF
sed 's/int/INTEGER/; s/text/TEXT/; s/^);/) STRICT;/; s/(id INTEGER);/(id INTEGER) STRICT;/' schema/10-t/postgres.sql > schema/10-t/sqlite.sql
echo "# docs" > schema/README.md
commit "chore: start"
main="$(git rev-parse HEAD)"
git tag v0.1.0
commit "fix: a patch"
git tag v0.1.1
git tag pkg/mykit/v0.1.1
git tag pkg/mybot/v0.1.1

# A pre-release is never the previous release.
git tag v0.1.10-rc.1

# Everything below changes after v0.1.1.
upgrades '
		Steps: []dbupgrade.Step{
			{Key: "0001_new", Description: "Carries the " + "old rows over.", Run: runNew, Projections: []string{"counts", "feeds"}},
			{Key: "0002_contracted", Description: "Done before.", Run: nil},
			{Key: "0003_rebuilt", Description: "Rebuilds the counts.", Projections: []string{"counts"}},
		},
		Prerequisites: []dbupgrade.Prerequisite{{Key: "0000_old", Via: "v0.1.1"}},
	'
retired ' = []retiredKey{
	{key: "old_host", renamedTo: "host"},
	{key: "gone", removed: "the server always does this"},
}'
cat > docs/reference/configuration.md << 'EOF'
| Key | Environment variable | Default | Required | Secret |
| --- | --- | --- | --- | --- |
| [`listen`](#listen) | `MY_LISTEN` | `:9090` | no | no |
| [`host`](#host) | `MY_HOST` | none | yes | no |
| [`new_optional`](#new_optional) | `MY_NEW_OPTIONAL` | none | no | no |
| [`token`](#token) | `MY_TOKEN` | none | when `x = y` | yes |
EOF
cat > api/openapi.yaml << 'EOF'
openapi: 3.1.0
paths:
  /things:
    get:
      operationId: listThings
      parameters:
        - $ref: '#/components/parameters/Limit'
        - name: fresh
          in: query
    post:
      operationId: createThing
      deprecated: true
      x-sunset: {deprecated: 2026-05-20, sunset: 2026-05-25}
      description: |
        Use putThing
        instead.
  /due:
    get:
      operationId: getDue
      deprecated: true
      x-sunset: {deprecated: 2026-01-01, sunset: 2026-05-01}
  /future:
    get:
      operationId: getFuture
      deprecated: true
      x-sunset: {deprecated: "2026-01-01", sunset: "2027-01-01"}
  /added:
    put:
      operationId: putThing
  /soon:
    get:
      operationId: getSoon
components:
  parameters:
    Limit:
      name: limit
      in: query
  securitySchemes:
    oauth2:
      type: oauth2
      flows:
        authorizationCode:
          scopes:
            read: Read.
            new:scope: New.
  schemas:
    Thing:
      type: object
      required: [id, count]
      properties:
        id: {type: integer}
        count: {type: integer}
        added: {type: string}
        nested:
          type: object
          properties:
            inner: {type: string}
            more: {type: string}
    Fresh:
      type: object
      properties:
        x: {type: string}
EOF
commit "feat(api)!: reshape the things"
land 12
pr 12 "feat(api)!: reshape the things" "- api: \`getRemovedBad\` goes at once, for security; so does \`getRemovedEarly\`." "- users: **Things.** They have" "  a new shape."
cat > schema/10-t/postgres.sql << 'EOF'
CREATE TABLE t (
  id bigint NOT NULL PRIMARY KEY,
  kind text NOT NULL CHECK (kind IN ('a', 'b;(', 'c')),
  state text,
  size int CHECK (size > 1),
  fresh text,
  fresh_kind text CHECK (fresh_kind IN ('x'))
);
CREATE INDEX t_kind ON t (kind, id);
CREATE UNIQUE INDEX t_fresh ON t (fresh);
CREATE INDEX t_size ON t (size);
CREATE TABLE u (id int);
CREATE INDEX u_id ON u (id);
EOF
sed 's/bigint/INTEGER/; s/int/INTEGER/; s/text/TEXT/; s/^);/) STRICT;/; s/(id INTEGER);/(id INTEGER) STRICT;/' schema/10-t/postgres.sql > schema/10-t/sqlite.sql
echo "# changed docs" > schema/README.md
commit "feat(db,api)!: widen the id"
land 11
pr 11 "feat(db,api)!: widen the id" "- operators: The ids are wider."
echo "// x" > pkg/mykit/client.go
commit "refactor!: change the retries"
echo "// x" > pkg/mybot/bot.go
commit "fix(mybot)!: rename a handler"
echo "// x" > pkg/mykit/api.gen.go
echo "// x" > pkg/mykit/ts/src/schema.gen.ts
echo "// x" > pkg/mykit/client_test.go
commit "feat(web)!: only generated client and tests"
commit "feat(voice): not breaking"
commit "fix!no colon, so not marked"
git merge -q --no-ff -m "feat!: a merge is not a change of its own" "$(git commit-tree "HEAD^{tree}" -p HEAD -m "docs: side")"
land 10
pr 10 "fix: several things" "- users: A fix, at https://mycroblog.dev/latest/." "- api: The retries change."
commit "ci!: for this repository alone"
land 13
pr 13 "ci: a thing" "None: only the workflows change."
commit "docs: a page"
land 14
pr 14 "docs: a page"

notes="$(draft v0.2.0)"
expect_has "the comparison" "$notes" "what changed since [v0.1.1]" "compare/v0.1.1...v0.2.0"
expect_not "nothing is left to write by hand" "$notes" "<!--"

# The lines of the pull requests: the breaking ones first, then by type, and none of those without a line.
expect_has "main changes" "$(section "Main changes" "$notes")" \
  $'## Main changes\n\n- **Things.** They have a new shape. (#12)\n- A fix, at https://mycroblog.dev/latest/. (#10)'
expect_has "for operators" "$(section "For operators" "$notes")" $'\n- The ids are wider. (#11)'
expect_has "for API users" "$(section "For API and library users" "$notes")" "for security" $'\n- The retries change. (#10)'
expect_not "what touches no reader" "$notes" "#13" "#14" "for this repository alone" "For developers"

upgrading="$(section Upgrading "$notes")"
expect_has "upgrading" "$upgrading" \
  '`0001_new`: Carries the old rows over.' '`0002_contracted`: Done before. (only recorded' \
  '`0003_rebuilt`: Rebuilds the counts.' \
  '`counts`' '`feeds`' 'latest patch release of the previous one (`v0.1.1`)' \
  '`0000_old`: this release removes data that it carried over, so upgrade through `v0.1.1` first' \
  '`host`: a new required setting' \
  'table `u` (t)' 'column `t.fresh` (t)' '`t` accepts `c` in `kind`' 'index `t_size` on `t`' 'index `t_kind` on `t` is built again' \
  'index `t_state` on `t` is removed' 'What takes time' '`t`: SQLite may rewrite' 'the data upgrade steps above'
expect_not "upgrading: what a new or a removed table holds" "$upgrading" "u_id" "gone_id" '`x`'
expect_not "upgrading: an optional setting needs nothing" "$upgrading" "new_optional"
expect_not "upgrading: a step that only rebuilds a projection has work to do" "$upgrading" '`0003_rebuilt`: Rebuilds the counts. (only'
[ "$(grep -c '`counts`' <<< "$upgrading")" = 1 ] || fail "a projection is listed once: $upgrading"

broken="$(section "Breaking changes" "$notes")"
expect_has "settings" "$broken" \
  '`old_host` was renamed to `host`' '`gone` was removed: the server always does this' \
  '`vanished` is gone without an entry' '`listen`: the default changed from `:8080` to `:9090`' \
  '`token`: required changed from no to when `x = y`'
expect_has "client API" "$broken" '`getRemovedBad`' '`Thing.dropped`' '`Thing.id`: integer, required, was string, required' 'scope `old:scope`'
expect_has "schema" "$broken" '`t.id` is now `bigint`, was `int` (on PostgreSQL)' 'column `t.old` is removed, with its data' \
  'table `gone` is removed' 'has the new `CHECK (size > 1)`' 'unique index `t_fresh` on `t` is new'
expect_not "what only adds breaks nothing" "$broken" "accepts" "t_size" '`u`' "(on SQLite)"
expect_has "commits by area" "$broken" \
  $'- api\n' $'- db\n' $'- general\n' $'- mybot\n' $'- web\n' "feat(api)!: reshape the things" \
  "feat(db,api)!: widen the id (#11)" "refactor!: change the retries (#10)"
expect_not "unmarked commits" "$broken" "not breaking" "no colon" "a merge is not" "docs: side" "chore: start"

api="$(section "API changes" "$notes")"
expect_has "added" "$api" '`putThing` (`PUT /added`)' '`listThings`: parameter `fresh`' 'schema `Fresh`' \
  '`Thing.added`' '`Thing.nested.more`' '`new:scope`'
expect_not "a new schema is listed as a whole" "$api" 'Fresh.x'
expect_has "deprecated" "$api" \
  '`createThing` (`POST /things`): Deprecation 2026-05-20, Sunset 2026-05-25. Use putThing instead.'
expect_has "removed" "$api" \
  '`getRemovedOk` (`GET /removed-ok`)' \
  '`getRemovedEarly` (`GET /removed-early`): **before its Sunset 2027-01-01' \
  '`getRemovedBad` (`GET /removed-bad`): **not deprecated in v0.1.1' \
  '`listThings`: parameter `old`' 'schema `Gone`' '`Thing.dropped`'
expect_has "changed" "$api" '`Thing.count`: integer, required, was integer'
expect_has "removable" "$(grep -A3 'May be removed' <<< "$api")" '`getDue` (`GET /due`): its Sunset 2026-05-01 has passed'
expect_not "not removable: deprecated in this release, whatever the Sunset" "$(grep -A3 'May be removed' <<< "$api")" "createThing"
expect_has "kept" "$(grep -A3 'Deprecated earlier and kept' <<< "$api")" '`getFuture` (`GET /future`): until its Sunset 2027-01-01'
expect_not "the Sunset of a future operation" "$(grep -A2 'May be removed' <<< "$api")" "getFuture"

mykit="$(section mykit "$notes")"
expect_has "mykit" "$mykit" "go get github.com/mycroblog/my/pkg/mykit@v0.2.0" "refactor!: change the retries" \
  "Deprecated in the generated client" '`createThing`' "Removed from the generated client" '`getRemovedBad`' "Added to the generated client" '`putThing`'
expect_not "mykit: generated files and tests are no hand-written change" "$mykit" "only generated client"
mybot="$(section mybot "$notes")"
expect_has "mybot" "$mybot" "go get github.com/mycroblog/my/pkg/mybot@v0.2.0" "fix(mybot)!: rename a handler"
expect_not "mybot: other commits and operations" "$mybot" "change the retries" "createThing"

# A pull request without what it needs stops the notes, and all of them are named.
stops() {
  local name="$1"
  shift
  if draft v0.2.0 > "$work/out" 2> "$work/err"; then fail "$name: want an error"; fi
  [ ! -s "$work/out" ] || fail "$name: want no notes"
  expect_has "$name" "$(cat "$work/err")" "$@"
}
cp -r "$work/prs" "$work/prs.ok"
pr 10 "fix: several things"
pr 11 "chore: a commit marked ! needs the text whatever the title"
pr 14 "docs: a page" "- users: hello @someone"
stops "missing and malformed" "#10 (fix: several things): no text" "#11 (chore" "#14 (docs: a page)" "@mention" "fix: edit them"
cp "$work/prs.ok"/* "$work/prs/"
pr 12 "feat(api)!: reshape the things" "- api: A new shape."
stops "a removal that no line explains" '`getRemovedBad` is removed without its deprecation period' '`getRemovedEarly`'
cp "$work/prs.ok"/* "$work/prs/"

# The check of one pull request.
"$script" check 10 || fail "check: a good description fails"
"$script" check 14 || fail "check: a docs change needs no text"
pr 20 "feat: a thing"
if "$script" check 20 2> "$work/err"; then fail "check: a missing section passes"; fi
expect_has "check" "$(cat "$work/err")" "no text under" "- operators: ..." "run this job again"

# The previous release: the patch before, then the latest one of the minor version before; only a published one.
git tag v0.2.0
git tag v0.2.1
git tag v0.2.2
echo v0.2.1 > "$work/unpublished"
patch="$(draft v0.2.3)"
expect_has "a patch" "$patch" "since [v0.2.2]" 'or the latest patch release of the previous one (`v0.1.1`). From a version before v0.2.2' \
  "[v0.2.2](https://github.com/mycroblog/my/releases/tag/v0.2.2), [v0.2.0](https://github.com/mycroblog/my/releases/tag/v0.2.0)."
expect_not "a patch skips a version that was never published" "$patch" "v0.2.1"
expect_has "a patch keeps the deprecation period of the minor version" "$(grep -A4 'Deprecated earlier and kept' <<< "$patch")" '`createThing`'
git tag v0.2.10
expect_has "the numeric order" "$(draft v0.2.11)" "since [v0.2.10]"
expect_has "a patch again" "$(draft v0.2.2)" "since [v0.2.0]"
expect_has "a pre-release of the next minor version" "$(draft v0.3.0-rc.1)" "since [v0.2.10]"
git tag -d v0.2.0 v0.2.1 v0.2.2 v0.2.10 v0.1.1 > /dev/null
# No earlier minor version shipped anything as deprecated, so every removal needs its reason.
sed -i 's/`getRemovedBad` goes/`getRemovedOk` and &/' "$work/prs/12"
expect_has "a patch of the first minor version" "$(draft v0.1.2)" "since [v0.1.0]" 'the same minor version (`v0.1.Z`).'
expect_has "PREVIOUS names the tag" "$(draft v0.0.0-test.2 v0.1.0)" "since [v0.1.0]"
if draft v0.2.0 v0.1.0 > /dev/null 2>&1; then fail "PREVIOUS on a release: want an error"; fi
if draft v0.2.0-rc.1 v9.9.9 > /dev/null 2>&1; then fail "PREVIOUS that is no tag: want an error"; fi
if draft v0.2.0-rc.1 pkg/mykit/v0.1.1 > /dev/null 2>&1; then fail "PREVIOUS that is a library's tag: want an error"; fi
if draft 0.2.0 > /dev/null 2>&1; then fail "a bad version: want an error"; fi
if "$script" publish v0.2.0 > /dev/null 2>&1; then fail "an unknown command: want an error"; fi

# A source the script cannot read fails instead of saying "None".
upgrades 'Steps: registeredSteps()'
commit "chore: steps elsewhere"
if draft v0.3.0 > /dev/null 2>&1; then fail "steps that are not literals: want an error"; fi
upgrades 'Steps: []dbupgrade.Step{{Key: stepKey}}'
commit "chore: a key elsewhere"
if draft v0.3.0 > /dev/null 2>&1; then fail "a key that is not a literal: want an error"; fi
git rm -q internal/platform/setup_dbupgrade.go
commit "chore: move the steps"
if draft v0.3.0 > /dev/null 2>&1; then fail "a moved file: want an error"; fi

# The schema in a form that is not read, and a limit on the whole.
cd "$work/real"
if RELEASE_NOTES_BODY_LIMIT=10 "$script" draft v0.2.0 > /dev/null 2>&1; then fail "over the limit: want an error"; fi
echo "ALTER TABLE x ADD y int;" >> schema/01-identity/postgres.sql
commit "chore: another form"
if draft v0.2.0 > "$work/out" 2>&1; then fail "a schema that is not read: want an error"; fi
expect_has "a schema that is not read" "$(cat "$work/out")" "schema/01-identity/postgres.sql: not a CREATE TABLE"

if [ "$failed" -ne 0 ]; then
  exit 1
fi
echo "release-notes: ok"
