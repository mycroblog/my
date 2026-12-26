#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Tests deploy/opentofu/migrate.sh, deploy/opentofu/console.sh, scripts/tofu-examples.sh, scripts/tofu-env-check.sh,
# scripts/tofu-backend-fields-check.sh, scripts/tofu-workers-check.sh, and scripts/tofu-coverage.sh, the first ones against a gcloud
# and an aws that record their calls: the order of the steps, stopping at a failure, and passing on an exit code. It shows
# nothing about Google Cloud or AWS themselves.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
failures=0

fail() {
  echo "FAIL: $1" >&2
  failures=$((failures + 1))
}

mkdir "$tmp/bin"
cat > "$tmp/bin/gcloud" << 'EOF'
#!/usr/bin/env bash
# Records the call, fails when it contains $FAIL_ON, and answers the few reads the scripts make.
echo "$*" >> "$CALLS"
if [ -n "${FAIL_ON:-}" ]; then
  case "$*" in *"$FAIL_ON"*) exit "${FAIL_CODE:-1}" ;; esac
fi
case "$*" in
  "run services describe"*) echo "${SERVICE_IMAGE:-image:new}" ;;
  "run services list"*) echo "${WORKER_SERVICES:-}" ;;
  "run jobs describe"*) echo "${JOB_IMAGE:-image:new}" ;;
  # The executions, as JSON: exec-0 still running for the first $RUNNING_POLLS reads, then ended, beside exec-9 that ended.
  "run jobs executions list"*"completionTime"*)
    polls="$(cat "$CALLS.polls" 2> /dev/null || echo 0)"
    if [ "$polls" -lt "${RUNNING_POLLS:-0}" ]; then
      echo '[{"metadata":{"name":"exec-0"}},{"metadata":{"name":"exec-9"},"status":{"completionTime":"2026-01-01T00:00:00Z"}}]'
    else
      echo '[{"metadata":{"name":"exec-0"},"status":{"completionTime":"2026-01-01T00:01:00Z"}},{"metadata":{"name":"exec-9"},"status":{"completionTime":"2026-01-01T00:00:00Z"}}]'
    fi
    echo "$((polls + 1))" > "$CALLS.polls"
    ;;
  "run jobs executions list"*) echo "${EXECUTION-exec-1}" ;;
  "run jobs executions tasks list"*) echo "${TASK_EXIT_CODE:-}" ;;
  "logging read"*) echo "${LOG_ENTRIES:-[]}" ;;
esac
exit 0
EOF
chmod +x "$tmp/bin/gcloud"
cat > "$tmp/bin/aws" << 'EOF'
#!/usr/bin/env bash
# Records the call, fails when it contains $FAIL_ON, and answers the few reads the scripts make.
echo "$*" >> "$CALLS"
if [ -n "${FAIL_ON:-}" ]; then
  case "$*" in *"$FAIL_ON"*) exit "${FAIL_CODE:-1}" ;; esac
fi
case "$*" in
  "sts get-caller-identity"*) echo "${CALLER_ACCOUNT:-1}" ;;
  # The tasks of the migration still running: two for the first $RUNNING_POLLS reads, then none, which the CLI prints as None.
  "ecs list-tasks"*"--desired-status RUNNING"*)
    polls="$(cat "$CALLS.polls" 2> /dev/null || echo 0)"
    if [ "$polls" -lt "${RUNNING_POLLS:-0}" ]; then
      printf 'arn:aws:ecs:r:1:task/my/t0\tarn:aws:ecs:r:1:task/my/t1\n'
    else
      echo None
    fi
    echo "$((polls + 1))" > "$CALLS.polls"
    ;;
  "ecs describe-services"*"taskDefinition"*) echo "arn:service:7" ;;
  "ecs describe-task-definition"*"--include TAGS"*)
    echo '{"taskDefinition":{"family":"f","revision":7,"status":"ACTIVE","taskDefinitionArn":"arn:old","containerDefinitions":[{"name":"my","image":"image:old","environment":[{"name":"MY_HOST","value":"h"}]}]},"tags":[]}'
    ;;
  "ecs describe-task-definition --task-definition arn:service:7"*) echo "${SERVICE_IMAGE:-image:new}" ;;
  "ecs describe-task-definition"*) echo "${JOB_IMAGE:-image:new}" ;;
  "ecs register-task-definition"*) echo "arn:new" ;;
  "ecs run-task"*)
    echo "attempts=${AWS_MAX_ATTEMPTS:-}" >> "$CALLS"
    default_started='{"tasks":[{"taskArn":"arn:aws:ecs:r:1:task/my/abc"}],"failures":[]}'
    echo "${STARTED:-$default_started}"
    ;;
  "ecs describe-tasks"*)
    default_task='{"lastStatus":"STOPPED","containers":[{"name":"my","exitCode":0}]}'
    echo "${TASK:-$default_task}"
    ;;
  "logs filter-log-events"*) echo "${ECS_LOG:-[\"ok\"]}" ;;
esac
exit 0
EOF
chmod +x "$tmp/bin/aws"
export PATH="$tmp/bin:$PATH" CALLS="$tmp/calls" CONSOLE_LOG_WAIT_SECONDS=0 CONSOLE_POLL_SECONDS=0 MIGRATE_POLL_SECONDS=0

CONSOLE='{"platform":"gcp-cloud-run","project":"p","region":"r","job":"my-console","service":"my"}'

console() {
  : > "$CALLS"
  local code=0
  "$root/deploy/opentofu/console.sh" "$@" <<< "$CONSOLE" > "$tmp/out" 2> "$tmp/err" || code=$?
  return "$code"
}

# console: the arguments survive commas, the output comes back, and so does success.
LOG_ENTRIES='[{"textPayload":"a link"},{"jsonPayload":{"msg":"x"}}]' console admin create -email 'a,b@example.com' || fail "console failed"
grep -qF -- '--args=^@@@^admin@@@create@@@-email@@@a,b@example.com' "$CALLS" || fail "console args: $(cat "$CALLS")"
grep -qx 'a link' "$tmp/out" || fail "console did not print the text output: $(cat "$tmp/out")"
grep -qxF '{"msg":"x"}' "$tmp/out" || fail "console did not print the JSON output: $(cat "$tmp/out")"
grep -q 'execution_name\\*"="exec-1"\|execution_name"="exec-1"' "$CALLS" || fail "console read other logs: $(cat "$CALLS")"
if grep -q 'run jobs update' "$CALLS"; then fail "console updated a job that has the service's image"; fi

# console: the job follows the service's image.
JOB_IMAGE=image:old console version || fail "console failed"
grep -q 'run jobs update my-console .*--image=image:new' "$CALLS" || fail "console left the job on another image"

# console: the command's exit code.
code=0
FAIL_ON='run jobs execute' TASK_EXIT_CODE=3 LOG_ENTRIES='[{"textPayload":"no"}]' console version || code=$?
[ "$code" = 3 ] || fail "console exited $code, want the command's 3"
code=0
FAIL_ON='run jobs execute' console version || code=$?
[ "$code" = 1 ] || fail "console exited $code without an exit code of the task, want 1"
code=0
FAIL_ON='run jobs execute' EXECUTION='' console version || code=$?
[ "$code" = 1 ] || fail "console exited $code with no execution, want 1"

# console: refusals.
code=0
"$root/deploy/opentofu/console.sh" version <<< 'null' > /dev/null 2>&1 || code=$?
[ "$code" = 1 ] || fail "console with the console off exited $code"
code=0
"$root/deploy/opentofu/console.sh" version <<< '{"platform":"elsewhere"}' > /dev/null 2>&1 || code=$?
[ "$code" = 1 ] || fail "console on an unknown platform exited $code"
code=0
"$root/deploy/opentofu/console.sh" <<< "$CONSOLE" > /dev/null 2>&1 || code=$?
[ "$code" = 2 ] || fail "console without a command exited $code"

# migrate: what an apply runs before the services move. The migration job already has the new image.
MIGRATION='{"platform":"gcp-cloud-run","project":"p","region":"r","job":"my-migrate"}'

migrate() {
  : > "$CALLS"
  rm -f "$CALLS.polls"
  local code=0
  "$root/deploy/opentofu/migrate.sh" "$@" <<< "$MIGRATION" > "$tmp/out" 2>&1 || code=$?
  return "$code"
}

# migrate: my upgrade as one execution of the job, which keeps its image, and no service is read or touched.
migrate --version 0.2.0 --allow-destructive-for '' || fail "migrate failed: $(cat "$tmp/out")"
grep -qxF -- 'run jobs execute my-migrate --project=p --region=r --args=^@@@^upgrade --wait --quiet' "$CALLS" || fail "migrate did not run my upgrade: $(cat "$CALLS")"
if grep -q 'run jobs update\|run services' "$CALLS"; then fail "migrate changed the job's image or read a service: $(cat "$CALLS")"; fi
grep -qxF 'run jobs executions list --job=my-migrate --project=p --region=r --format=json(metadata.name,status.completionTime)' "$CALLS" || fail "migrate did not look for a running execution: $(cat "$CALLS")"
if grep -q -- '--filter' "$CALLS"; then fail "migrate filtered the executions in gcloud, which refuses a filter on a timestamp: $(cat "$CALLS")"; fi

# migrate: it waits for an execution that an interrupted apply left running, and only then starts its own.
RUNNING_POLLS=2 migrate --version 0.2.0 || fail "migrate failed after waiting: $(cat "$tmp/out")"
[ "$(grep -c 'completionTime' "$CALLS")" = 3 ] || fail "migrate did not wait until no execution ran: $(cat "$CALLS")"
first_execute="$(grep -n 'run jobs execute ' "$CALLS" | head -n 1 | cut -d: -f1)"
last_wait="$(grep -n 'completionTime' "$CALLS" | tail -n 1 | cut -d: -f1)"
[ "$last_wait" -lt "$first_execute" ] || fail "migrate started an execution while another ran: $(cat "$CALLS")"
grep -q 'waiting for exec-0 of my-migrate' "$tmp/out" || fail "migrate did not say what it waits for: $(cat "$tmp/out")"
if grep -q 'exec-9' "$tmp/out"; then fail "migrate waited for an execution that had ended: $(cat "$tmp/out")"; fi
if FAIL_ON='completionTime' migrate --version 0.2.0; then fail "migrate went on although it could not see the running executions"; fi
if grep -q 'run jobs execute ' "$CALLS"; then fail "migrate started an execution without knowing what runs"; fi

# migrate: -allow-destructive only for the version that upgrade.allow_destructive_for names.
migrate --version 0.3.0 --allow-destructive-for 0.3.0 || fail "migrate failed: $(cat "$tmp/out")"
grep -qF -- '--args=^@@@^upgrade@@@-allow-destructive ' "$CALLS" || fail "migrate did not pass -allow-destructive for the named version: $(cat "$CALLS")"
for args in '--version 0.4.0 --allow-destructive-for 0.3.0' '--version 0.3.0' '--allow-destructive-for 0.3.0'; do
  # shellcheck disable=SC2086 # the words of $args are the arguments
  migrate $args || fail "migrate $args failed: $(cat "$tmp/out")"
  if grep -q -- '-allow-destructive' "$CALLS"; then fail "migrate $args passed -allow-destructive: $(cat "$CALLS")"; fi
done

# migrate: a failed execution fails it, with the command's exit code, so that the apply stops before the services.
code=0
FAIL_ON='run jobs execute' TASK_EXIT_CODE=3 migrate --version 0.2.0 || code=$?
[ "$code" = 3 ] || fail "migrate exited $code on a failed migration, want the command's 3"
grep -q 'apply again with the same version' "$tmp/out" || fail "migrate did not say what to do: $(cat "$tmp/out")"
code=0
FAIL_ON='run jobs execute' migrate --version 0.2.0 || code=$?
[ "$code" = 1 ] || fail "migrate exited $code on an execution with no exit code, want 1"

# migrate: refusals.
code=0
"$root/deploy/opentofu/migrate.sh" --version 0.2.0 <<< '{"platform":"elsewhere"}' > /dev/null 2>&1 || code=$?
[ "$code" = 1 ] || fail "migrate on an unknown platform exited $code"
code=0
"$root/deploy/opentofu/migrate.sh" --image i <<< "$MIGRATION" > /dev/null 2>&1 || code=$?
[ "$code" = 2 ] || fail "migrate with an unknown option exited $code"

# console on ECS: a one-off task with the command as its override, its exit code, and its output from the logs.
ECS_CONSOLE='{"platform":"aws-ecs","region":"r","cluster":"my","task_definition":"my-console","container":"my","service":"my","network":"{\"awsvpcConfiguration\":{\"subnets\":[\"s\"]}}","log_group":"/ecs/my","log_prefix":"console"}'

ecs_console() {
  : > "$CALLS"
  local code=0
  "$root/deploy/opentofu/console.sh" "$@" <<< "$ECS_CONSOLE" > "$tmp/out" 2> "$tmp/err" || code=$?
  return "$code"
}

ecs_console admin create -email 'a,b "c"@example.com' || fail "ecs console failed: $(cat "$tmp/err")"
grep -qF -- '"command":["admin","create","-email","a,b \"c\"@example.com"]' "$CALLS" || fail "ecs console args: $(cat "$CALLS")"
grep -q 'ecs run-task --cluster my --task-definition my-console .*--launch-type FARGATE .*--network-configuration {"awsvpcConfiguration"' "$CALLS" || fail "ecs console did not start the task: $(cat "$CALLS")"
grep -qx 'attempts=1' "$CALLS" || fail "ecs console may run a command twice: $(cat "$CALLS")"
grep -q 'logs filter-log-events --log-group-name /ecs/my --log-stream-names console/my/abc' "$CALLS" || fail "ecs console read the wrong log stream: $(cat "$CALLS")"
grep -qx 'ok' "$tmp/out" || fail "ecs console did not print the output: $(cat "$tmp/out")"
if grep -q 'register-task-definition' "$CALLS"; then fail "ecs console registered a revision that has the service's image"; fi
JOB_IMAGE=image:old ecs_console version || fail "ecs console failed"
grep -q 'register-task-definition .*"image":"image:new"' "$CALLS" || fail "ecs console left the family on another image: $(cat "$CALLS")"
grep -q 'register-task-definition .*"taskDefinitionArn"\|register-task-definition .*"revision"' "$CALLS" && fail "ecs console sent fields that ECS sets itself: $(cat "$CALLS")"
code=0
TASK='{"lastStatus":"STOPPED","containers":[{"name":"my","exitCode":3}]}' ecs_console version || code=$?
[ "$code" = 3 ] || fail "ecs console exited $code, want the command's 3"
grep -qx 'ok' "$tmp/out" || fail "ecs console hid the output of a failure"
code=0
TASK='{"lastStatus":"STOPPED","stoppedReason":"CannotPullContainerError","containers":[{"name":"my"}]}' ecs_console version || code=$?
[ "$code" = 1 ] || fail "ecs console exited $code on a task with no exit code, want 1"
grep -q 'CannotPullContainerError' "$tmp/err" || fail "ecs console did not say why: $(cat "$tmp/err")"
code=0
STARTED='{"tasks":[],"failures":[{"reason":"MISSING"}]}' ecs_console version || code=$?
[ "$code" = 1 ] || fail "ecs console exited $code on a task that did not start, want 1"
grep -q 'MISSING' "$tmp/err" || fail "ecs console did not say why the task did not start: $(cat "$tmp/err")"

# migrate on ECS: my upgrade as one task of the revision that the apply made, which keeps its image, and no service is read.
ECS_MIGRATION='{"platform":"aws-ecs","region":"r","cluster":"my","task_definition":"arn:aws:ecs:r:1:task-definition/my-migrate:4","container":"my","network":"{\"awsvpcConfiguration\":{\"subnets\":[\"s\"]}}","log_group":"/ecs/my","log_prefix":"migrate"}'

ecs_migrate() {
  : > "$CALLS"
  rm -f "$CALLS.polls"
  local code=0
  "$root/deploy/opentofu/migrate.sh" "$@" <<< "$ECS_MIGRATION" > "$tmp/out" 2>&1 || code=$?
  return "$code"
}

ecs_migrate --version 0.2.0 --allow-destructive-for '' || fail "ecs migrate failed: $(cat "$tmp/out")"
grep -qF -- 'ecs run-task --cluster my --task-definition arn:aws:ecs:r:1:task-definition/my-migrate:4 ' "$CALLS" || fail "ecs migrate did not run the revision of the apply: $(cat "$CALLS")"
grep -qF -- '"command":["upgrade"]' "$CALLS" || fail "ecs migrate did not run my upgrade: $(cat "$CALLS")"
if grep -q 'register-task-definition\|describe-services' "$CALLS"; then fail "ecs migrate changed the image or read a service: $(cat "$CALLS")"; fi
grep -qx 'ecs list-tasks --cluster my --family my-migrate --desired-status RUNNING --region r --query taskArns\[\] --output text' "$CALLS" || fail "ecs migrate did not look for a running task of the family: $(cat "$CALLS")"

# migrate on ECS: it waits for the tasks that an interrupted apply left running, and only then starts its own.
RUNNING_POLLS=2 ecs_migrate --version 0.2.0 || fail "ecs migrate failed after waiting: $(cat "$tmp/out")"
[ "$(grep -c '^ecs list-tasks' "$CALLS")" = 3 ] || fail "ecs migrate did not wait until no task ran: $(cat "$CALLS")"
first_run="$(grep -n '^ecs run-task' "$CALLS" | head -n 1 | cut -d: -f1)"
last_wait="$(grep -n '^ecs list-tasks' "$CALLS" | tail -n 1 | cut -d: -f1)"
[ "$last_wait" -lt "$first_run" ] || fail "ecs migrate started a task while another ran: $(cat "$CALLS")"
grep -q 'waiting for t0 t1 of my-migrate' "$tmp/out" || fail "ecs migrate did not say what it waits for: $(cat "$tmp/out")"
if FAIL_ON='ecs list-tasks' ecs_migrate --version 0.2.0; then fail "ecs migrate went on although it could not see the running tasks"; fi
if grep -q '^ecs run-task' "$CALLS"; then fail "ecs migrate started a task without knowing what runs"; fi

# migrate on ECS: with credentials of another account than the cluster's, it stops before it runs anything and says how to fix it.
code=0
CALLER_ACCOUNT=2 ecs_migrate --version 0.2.0 || code=$?
[ "$code" = 1 ] || fail "ecs migrate exited $code with credentials of another account, want 1"
if grep -q '^ecs ' "$CALLS"; then fail "ecs migrate called ECS with credentials of another account: $(cat "$CALLS")"; fi
grep -q 'runs as the account 2, but the cluster my is in 1' "$tmp/out" || fail "ecs migrate did not name both accounts: $(cat "$tmp/out")"
grep -q 'not the assume_role' "$tmp/out" || fail "ecs migrate did not say the fix: $(cat "$tmp/out")"

# migrate on ECS: -allow-destructive only for the version named.
ecs_migrate --version 0.3.0 --allow-destructive-for 0.3.0 || fail "ecs migrate failed: $(cat "$tmp/out")"
grep -qF -- '"command":["upgrade","-allow-destructive"]' "$CALLS" || fail "ecs migrate did not pass -allow-destructive for the named version: $(cat "$CALLS")"
ecs_migrate --version 0.4.0 --allow-destructive-for 0.3.0 || fail "ecs migrate failed: $(cat "$tmp/out")"
if grep -q -- '-allow-destructive' "$CALLS"; then fail "ecs migrate passed -allow-destructive for another version: $(cat "$CALLS")"; fi

# migrate on ECS: a task that fails fails it, with the command's exit code, so that the apply stops before the services.
code=0
TASK='{"lastStatus":"STOPPED","containers":[{"name":"my","exitCode":3}]}' ecs_migrate --version 0.2.0 || code=$?
[ "$code" = 3 ] || fail "ecs migrate exited $code on a failed migration, want the command's 3"
grep -q 'apply again with the same version' "$tmp/out" || fail "ecs migrate did not say what to do: $(cat "$tmp/out")"
code=0
TASK='{"lastStatus":"STOPPED","stoppedReason":"CannotPullContainerError","containers":[{"name":"my"}]}' ecs_migrate --version 0.2.0 || code=$?
[ "$code" = 1 ] || fail "ecs migrate exited $code on a task that could not start, want 1"
code=0
STARTED='{"tasks":[],"failures":[{"reason":"MISSING"}]}' ecs_migrate --version 0.2.0 || code=$?
[ "$code" = 1 ] || fail "ecs migrate exited $code on a task that did not start, want 1"

# tofu-env-check: a setting of the reference passes, its _FILE form only where the reference has it.
cat > "$tmp/reference.md" << 'EOF'
- Environment variable: `MY_HOST`
- Environment variable: `MY_KEK` or `MY_KEK_FILE`
EOF
mkdir "$tmp/ok" "$tmp/bad"
echo 'MY_HOST = 1, MY_KEK_FILE = 2, MY_CONFIG = 3' > "$tmp/ok/main.tf"
echo 'MY_HOST_FILE = 1' > "$tmp/bad/main.tf"
"$root/scripts/tofu-env-check.sh" -r "$tmp/reference.md" "$tmp/ok" || fail "env check refused known names"
if "$root/scripts/tofu-env-check.sh" -r "$tmp/reference.md" "$tmp/bad" 2> /dev/null; then fail "env check passed an unknown name"; fi

# tofu-examples: the sources and the release gate, on a small tree.
tree="$tmp/tree"
mkdir -p "$tree/deploy/opentofu/examples/e" "$tree/deploy/opentofu/modules/internal/m" "$tree/deploy/opentofu/mycroblog-p" \
  "$tree/docs/operations"
echo v0.1.0 > "$tree/deploy/opentofu/MODULE_REF"
good='git::https://github.com/mycroblog/my.git//deploy/opentofu/mycroblog-p?ref=v0.1.0&depth=1'
write_public() {
  printf 'module "m" {\n  source = "%s"\n}\n' "$1" > "$tree/deploy/opentofu/mycroblog-p/main.tf"
}
write_public '../modules/internal/m'
write_example() {
  printf 'terraform {\n  required_providers {\n    google = {\n      source = "hashicorp/google"\n    }\n  }\n}\nmodule "m" {\n  source = "%s"\n}\n' "$1" > "$tree/deploy/opentofu/examples/e/main.tf"
}
write_document() {
  printf '```hcl\nmodule "m" {\n  source = "%s"\n}\n```\n' "$1" > "$tree/docs/operations/deploy-aws.md"
}
placeheld="${good/v0.1.0/vX.Y.Z}"
write_document "$placeheld"
examples() {
  TOFU_EXAMPLES_ROOT="$tree" "$root/scripts/tofu-examples.sh" "$@" > /dev/null 2>&1
}
write_example "$good"
examples check || fail "a good source was refused"
write_example 'git::https://github.com/mycroblog/my.git//deploy/opentofu/modules/internal/m?ref=v0.1.0&depth=1'
examples check || fail "an internal module by its Git source was refused"
for bad in '../../mycroblog-p' '../../modules/internal/m' 'git::https://github.com/mycroblog/my.git//deploy/opentofu/mycroblog-p' \
  'git::https://github.com/mycroblog/my.git//deploy/opentofu/examples/e?ref=v0.1.0&depth=1' \
  'git::https://github.com/mycroblog/my.git//deploy/opentofu/modules/internal/m' \
  'git::https://github.com/mycroblog/my.git//deploy/opentofu/modules/internal/m?ref=v0.0.9&depth=1' \
  'git::https://github.com/mycroblog/my.git//deploy/opentofu/modules/internal/none?ref=v0.1.0&depth=1' \
  'git::https://github.com/someone/else.git//deploy/opentofu/modules/internal/m?ref=v0.1.0&depth=1'; do
  write_example "$bad"
  if examples check; then fail "check passed: $bad"; fi
done
write_example "$good"
printf '#   source = "../../modules/internal/m"\n' >> "$tree/deploy/opentofu/examples/e/main.tf"
if examples check; then fail "check passed a relative source in a comment"; fi
write_example "$good"
for bad in '../modules/internal/none' '../../modules/internal/m' \
  'git::https://github.com/mycroblog/my.git//deploy/opentofu/modules/internal/m?ref=v0.1.0&depth=1'; do
  write_public "$bad"
  if examples check; then fail "check passed in a public module: $bad"; fi
done
write_public '../modules/internal/m'
write_example "$placeheld"
if examples check; then fail "check passed an example that names no release"; fi
write_example "$good"
for bad in "$good" '../../mycroblog-p'; do
  write_document "$bad"
  if examples check; then fail "check passed in a document: $bad"; fi
done
write_document "$placeheld"
examples check --release v0.1.0 || fail "the release of MODULE_REF was refused"
examples check --release v0.2.0-rc.1 || fail "a prerelease was checked"
if examples check --release v0.2.0; then fail "a stable release passed with another ref"; fi
examples bump v0.2.0 || fail "bump failed"
examples check --release v0.2.0 || fail "bump left something behind"
grep -qF 'ref=v0.2.0&depth=1' "$tree/deploy/opentofu/examples/e/main.tf" || fail "bump did not change the source"
grep -qF "$placeheld" "$tree/docs/operations/deploy-aws.md" || fail "bump changed a document"

# tofu-backend-fields-check: the real modules pass, and each way for a backend's field to vanish fails.
"$root/scripts/tofu-backend-fields-check.sh" || fail "the fields check refused the repository"
fields="$tmp/fields"
fields_copy() {
  rm -rf "$fields"
  mkdir -p "$fields"
  cp "$root/deploy/opentofu/modules/internal/README.md" "$fields/"
  for module in "$root"/deploy/opentofu/modules/internal/*/; do
    mkdir "$fields/$(basename "$module")"
    cp "$module"*.tf "$fields/$(basename "$module")/"
    cp -r "$module"tests "$fields/$(basename "$module")/"
  done
}
fields_copy
"$root/scripts/tofu-backend-fields-check.sh" "$fields" || fail "the fields check refused a copy"
sed -i '/^    billing_sources = /d' "$fields/app-aws-ecs/variables.tf"
if "$root/scripts/tofu-backend-fields-check.sh" "$fields" 2> "$tmp/fields.err"; then fail "the fields check passed an app without a contract field"; fi
grep -qF 'app-aws-ecs: backends has no field billing_sources' "$tmp/fields.err" || fail "the fields check did not name the missing field"
fields_copy
# shellcheck disable=SC2016 # the backticks are the table's
sed -i 's/^| `billing_sources` (optional)/| `new_field` (optional)/' "$fields/README.md"
if "$root/scripts/tofu-backend-fields-check.sh" "$fields" 2> "$tmp/fields.err"; then fail "the fields check passed a contract field that no app has"; fi
grep -qF 'backends has no field new_field' "$tmp/fields.err" || fail "the fields check did not name the new contract field"
grep -qF 'billing_sources, which the contract' "$tmp/fields.err" || fail "the fields check did not name a field outside the contract"
fields_copy
sed -i 's/b\.cloud_sql_instances/b.other/g' "$fields/app-gcp-cloud-run/main.tf"
if "$root/scripts/tofu-backend-fields-check.sh" "$fields" 2> "$tmp/fields.err"; then fail "the fields check passed a field that nothing reads"; fi
grep -qF 'app-gcp-cloud-run: nothing reads or refuses b.cloud_sql_instances' "$tmp/fields.err" || fail "the fields check did not name the field nothing reads"
fields_copy
printf 'output "client_group" {\n  value = "x"\n}\n' >> "$fields/kv-external/main.tf"
if "$root/scripts/tofu-backend-fields-check.sh" "$fields" 2> "$tmp/fields.err"; then fail "the fields check passed an output outside the contract"; fi
grep -qF 'kv-external: the output client_group' "$tmp/fields.err" || fail "the fields check did not name the output"
fields_copy
sed -i '/^output "platform"/,/^}/d' "$fields/blob-s3/main.tf"
if "$root/scripts/tofu-backend-fields-check.sh" "$fields" 2> "$tmp/fields.err"; then fail "the fields check passed a module with no platform"; fi
grep -qF 'blob-s3: its platform is ""' "$tmp/fields.err" || fail "the fields check did not name the module with no platform"
fields_copy
sed -i '/^output "platform"/,/^}/s/"aws"/"neutral"/' "$fields/blob-aws-s3/main.tf"
if "$root/scripts/tofu-backend-fields-check.sh" "$fields" 2> "$tmp/fields.err"; then fail "the fields check passed a module of AWS that says it is neutral"; fi
grep -qF 'blob-aws-s3: its platform is "neutral", and its name says aws' "$tmp/fields.err" || fail "the fields check did not name the module with the wrong platform"
fields_copy
rm -r "$fields/stream-gcp-pubsub/tests"
if "$root/scripts/tofu-backend-fields-check.sh" "$fields" 2> "$tmp/fields.err"; then fail "the fields check passed a module without tests"; fi
grep -qF 'stream-gcp-pubsub: no tests/*.tftest.hcl' "$tmp/fields.err" || fail "the fields check did not name the module without tests"

# tofu-backend-fields-check: a network's fields.
fields_copy
sed -i '/^    nat  *= optional/d' "$fields/kv-aws-elasticache/main.tf"
if "$root/scripts/tofu-backend-fields-check.sh" "$fields" 2> "$tmp/fields.err"; then fail "the fields check passed a module whose network type lacks a field"; fi
grep -qF 'kv-aws-elasticache: the type of network' "$tmp/fields.err" || fail "the fields check did not name the module with the wrong network type"
fields_copy
printf 'output "extra" {\n  value = "x"\n}\n' >> "$fields/network-aws-vpc/main.tf"
if "$root/scripts/tofu-backend-fields-check.sh" "$fields" 2> "$tmp/fields.err"; then fail "the fields check passed a network with a field outside its table"; fi
grep -qF 'network-aws-vpc: a network returns' "$tmp/fields.err" || fail "the fields check did not name the network with the wrong outputs"

# tofu-workers-check: the real lists pass, and each drift fails.
"$root/scripts/tofu-workers-check.sh" || fail "the workers check refused the repository"
workers_copy() {
  rm -rf "$tmp/w"
  mkdir -p "$tmp/w/deploy/opentofu/modules/internal/workers" "$tmp/w/internal/platform" "$tmp/w/docs/operations"
  cp "$root/deploy/opentofu/modules/internal/workers/"*.json "$tmp/w/deploy/opentofu/modules/internal/workers/"
  cp "$root/internal/platform/job_types.go" "$tmp/w/internal/platform/"
  cp "$root/docs/operations/running.md" "$tmp/w/docs/operations/"
}
workers_copy
TOFU_WORKERS_ROOT="$tmp/w" "$root/scripts/tofu-workers-check.sh" || fail "the workers check refused a copy"
sed -i 's/^var jobTypes = \[\]string{/&\n\t"brand.new",/' "$tmp/w/internal/platform/job_types.go"
if TOFU_WORKERS_ROOT="$tmp/w" "$root/scripts/tofu-workers-check.sh" 2> "$tmp/workers.err"; then fail "the workers check passed a job type that the list does not have"; fi
grep -qF 'job_types.json and internal/platform/job_types.go differ' "$tmp/workers.err" || fail "the workers check did not name the job types: $(cat "$tmp/workers.err")"
TOFU_WORKERS_ROOT="$tmp/w" "$root/scripts/tofu-workers-check.sh" --write
TOFU_WORKERS_ROOT="$tmp/w" "$root/scripts/tofu-workers-check.sh" || fail "--write did not bring the list in step"
workers_copy
# shellcheck disable=SC2016 # the backticks are the table's
sed -i 's/^| `supporters.sync`, `supporters.command` |/| `supporters.sync` |/' "$tmp/w/docs/operations/running.md"
if TOFU_WORKERS_ROOT="$tmp/w" "$root/scripts/tofu-workers-check.sh" 2> "$tmp/workers.err"; then fail "the workers check passed a table that differs"; fi
grep -qF 'keep_together.json and the table' "$tmp/workers.err" || fail "the workers check did not name the table: $(cat "$tmp/workers.err")"

# tofu-coverage: the real classifications pass, and each mistake fails with its message.
(cd "$root" && scripts/tofu-coverage.sh) || fail "the coverage check refused the repository"
coverage_copy() {
  rm -rf "$tmp/c"
  mkdir -p "$tmp/c/deploy/opentofu/modules/internal/settings"
  cp "$root/deploy/opentofu/modules/internal/settings/settings.json" "$tmp/c/deploy/opentofu/modules/internal/settings/"
  local module
  for module in "$root"/deploy/opentofu/mycroblog-*/; do
    module="$(basename "$module")"
    mkdir -p "$tmp/c/deploy/opentofu/$module/tests"
    cp "$root/deploy/opentofu/$module/"*.tf "$root/deploy/opentofu/$module/coverage.json" "$tmp/c/deploy/opentofu/$module/"
    cp "$root/deploy/opentofu/$module/tests/coverage.tftest.hcl" "$tmp/c/deploy/opentofu/$module/tests/"
  done
}
# Runs the check on the copy, which must fail and say $1 ($2 names the mistake), and restores the copy.
coverage_fails() {
  if TOFU_COVERAGE_ROOT="$tmp/c" "$root/scripts/tofu-coverage.sh" 2> "$tmp/coverage.err"; then
    fail "the coverage check passed $2"
  elif ! grep -qF -- "$1" "$tmp/coverage.err"; then
    fail "the coverage check did not say '$1' for $2: $(cat "$tmp/coverage.err")"
  fi
  coverage_copy
}
# Rewrites a JSON file of the copy with a jq filter.
coverage_jq() {
  jq "$2" "$1" > "$tmp/c.json" && mv "$tmp/c.json" "$1"
}
gcp="$tmp/c/deploy/opentofu/mycroblog-gcp"
coverage_copy
TOFU_COVERAGE_ROOT="$tmp/c" "$root/scripts/tofu-coverage.sh" || fail "the coverage check refused a copy"
coverage_jq "$tmp/c/deploy/opentofu/modules/internal/settings/settings.json" '. + {brand_new: {env: "MY_BRAND_NEW", secret: false}}'
coverage_fails "brand_new has no class" "a configuration key that no entry classifies"
coverage_jq "$gcp/coverage.json" '.generic += ["listen"]'
coverage_fails "listen is in two entries: listen (generic), listen (excluded)" "a key in two entries"
coverage_jq "$gcp/coverage.json" '.section.media += ["blob_*"]'
coverage_fails "blob_s3_bucket is in two entries" "a key that a prefix and another entry match"
coverage_jq "$gcp/coverage.json" '.generic += ["gone_*"]'
coverage_fails "gone_* (generic) matches no configuration key" "an entry that matches no key"
coverage_jq "$gcp/coverage.json" '.section.cache = .section.kv | del(.section.kv)'
coverage_fails "the section cache is no variable of the module" "a section that the module does not have"
coverage_jq "$gcp/coverage.json" '.excluded.listen = ""'
coverage_fails "the excluded listen gives no reason" "an exclusion without a reason"
coverage_jq "$gcp/coverage.json" '.other = []'
coverage_fails "other is no class" "an unknown class"
sed -i 's/"MY_KMS_KEY"//' "$gcp/tests/coverage.tftest.hcl"
coverage_fails "kms_key (section kek) has no wiring test" "a section key that no wiring test names"
rm "$gcp/coverage.json"
coverage_fails "mycroblog-gcp has no coverage.json" "a public module without a classification"

if [ "$failures" -gt 0 ]; then
  echo "tofu-scripts-test: $failures failed" >&2
  exit 1
fi
echo "tofu-scripts-test: ok"
