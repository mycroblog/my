#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Runs the migration of an upgrade: `my upgrade` as one run of the migration job or task definition, which already has the
# new image, and waits for it. A public module runs it from an apply, before the workers and the service take the new image,
# on the machine that applies: it exits non-zero when the migration fails, which stops the apply there and leaves the step to
# run again on the next apply of the same version.
#
#   deploy/opentofu/migrate.sh --version VERSION [--allow-destructive-for VERSION] < migration.json
#
# Standard input describes the migration in the shape of the console output of an app module, without a service (console.sh,
# which runs the command). `my upgrade` gets -allow-destructive only when --allow-destructive-for names the version being
# applied, so that a value left in the configuration lets no later release drop data.
#
# An interrupted apply leaves its run going on the platform, and only one migration may run at a time: the script first waits
# for any run of the migration that has not ended. Each platform is a function wait_<platform> below, and needs the
# platform's CLI (gcloud or aws) and jq where the apply runs.
set -euo pipefail

usage() {
  sed -n '/^#   deploy/p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

version="" allow_destructive_for=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --version) version="${2:-}" && shift ;;
    --allow-destructive-for) allow_destructive_for="${2:-}" && shift ;;
    *) usage ;;
  esac
  shift
done
[ ! -t 0 ] || usage

# wait_gcp_cloud_run MIGRATION waits until no execution of the job is running. An execution that has ended, whether it
# succeeded, failed, or was cancelled, has a completion time. jq picks them out rather than --filter: gcloud parses the operand
# of a filter on a timestamp as a time, so that 'NOT status.completionTime:*' fails with "Unknown string format: *".
wait_gcp_cloud_run() {
  local project region job executions running waited=0
  project="$(jq -er .project <<< "$1")" || return 1
  region="$(jq -er .region <<< "$1")" || return 1
  job="$(jq -er .job <<< "$1")" || return 1
  while :; do
    executions="$(gcloud run jobs executions list --job="$job" --project="$project" --region="$region" \
      --format='json(metadata.name,status.completionTime)')" || return 1
    running="$(jq -r '.[] | select(.status.completionTime == null) | .metadata.name' <<< "$executions")" || return 1
    [ -n "$running" ] || return 0
    if [ "$waited" = 0 ]; then
      echo "migrate.sh: waiting for $(echo "$running" | paste -sd' ' -) of $job, which an earlier apply started, to end"
      waited=1
    fi
    sleep "${MIGRATE_POLL_SECONDS:-10}"
  done
}

# wait_aws_ecs MIGRATION waits until no task of the migration's family is running. The family runs nothing but the migration,
# and a task that is still starting counts too, by its desired status. It first checks that the CLI's credentials are of the
# cluster's account: the CLI takes those of the environment, never the assume_role of the apply's provider.
wait_aws_ecs() {
  local region cluster family account caller running waited=0
  region="$(jq -er .region <<< "$1")" || return 1
  cluster="$(jq -er .cluster <<< "$1")" || return 1
  family="$(jq -er .task_definition <<< "$1")" || return 1
  # An ARN, arn:aws:ecs:<region>:<account>:task-definition/<family>:<revision>, or the family alone.
  if [[ "$family" == arn:* ]]; then
    account="$(cut -d: -f5 <<< "$family")"
    caller="$(aws sts get-caller-identity --query Account --output text)" || return 1
    if [ "$caller" != "$account" ]; then
      echo "migrate.sh: the aws CLI runs as the account $caller, but the cluster $cluster is in $account. The migration takes the credentials of the environment, not the assume_role of the aws provider: apply with credentials of $account, such as AWS_PROFILE." >&2
      return 1
    fi
  fi
  family="${family##*/}"
  family="${family%%:*}"
  while :; do
    running="$(aws ecs list-tasks --cluster "$cluster" --family "$family" --desired-status RUNNING --region "$region" \
      --query 'taskArns[]' --output text)" || return 1
    if [ -z "$running" ] || [ "$running" = None ]; then
      return 0
    fi
    if [ "$waited" = 0 ]; then
      echo "migrate.sh: waiting for $(tr -s '\t ' '\n' <<< "$running" | sed 's#.*/##' | paste -sd' ' -) of $family, which an earlier apply started, to end"
      waited=1
    fi
    sleep "${MIGRATE_POLL_SECONDS:-10}"
  done
}

migration="$(cat)"
platform="$(jq -er .platform <<< "$migration")" || usage
case "$platform" in
  gcp-cloud-run) wait_gcp_cloud_run "$migration" ;;
  aws-ecs) wait_aws_ecs "$migration" ;;
  *)
    echo "migrate.sh: this script does not know the platform $platform" >&2
    exit 1
    ;;
esac

command=(upgrade)
if [ -n "$allow_destructive_for" ]; then
  if [ -n "$version" ] && [ "$allow_destructive_for" = "$version" ]; then
    command+=(-allow-destructive)
  else
    echo "migrate.sh: upgrade.allow_destructive_for is $allow_destructive_for, not ${version:-a version}: my upgrade runs without -allow-destructive"
  fi
fi

echo "==> my ${command[*]}${version:+ to $version}"
code=0
"$(dirname "${BASH_SOURCE[0]}")/console.sh" "${command[@]}" <<< "$migration" || code=$?
if [ "$code" != 0 ]; then
  echo "migrate.sh: the migration failed, and the services stay on their revisions. Fix the cause and apply again with the same version: the steps that completed find nothing left to do." >&2
  exit "$code"
fi
