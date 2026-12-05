#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Fails when the type of `backends` of an app module and the backend contract disagree. OpenTofu drops an unknown field
# without a word when it converts a module's outputs to that type, so a setting or a security group that a backend returns
# would vanish, with a plan that passes. So:
#
#   - every field of the contract tables of README.md is in the `backends` of every app-* module, and nothing else is;
#   - every such field is read or refused by that module: `b.<field>` is in its configuration;
#   - every output of the other modules is either in the contract or listed here as being for the operator;
#   - every other module returns platform, which is what its name says: gcp or aws when the name has it, neutral otherwise;
#   - a network-* module is no backend: it returns the fields of its platform's table of the network contract and nothing else;
#   - every module with an input network, and every app-*, has those same fields in its type: a conversion drops a field that the
#     type does not name in the same way;
#   - every module has tests (tests/*.tftest.hcl): tofu:test runs only the modules that have them, so one without would
#     pass unread.
#
# Usage: scripts/tofu-backend-fields-check.sh [DIR]   (default: deploy/opentofu/modules/internal, whose README.md holds the contract)
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
dir="${1:-$root/deploy/opentofu/modules/internal}"

# Outputs that the operator reads, or hands to another block by name, and that never go through backends. A new output
# that the app should take goes in the contract instead.
for_the_operator="
  alarm_metrics alerts arn_suffix budget_topic canary_name cloudfront_origin connection_name connection_uri instance_identifier
  connection_uri_pooler dns_note dns_records domain_name hosted_zone_id ids ip_address notification_channels
  origin_secret platform_alarms project_id role_arn rules topic_arn uptime_check_id url_without_password
"

# The first column of the first table of a section, named with its hashes, without a marker such as "(optional)".
# shellcheck disable=SC2016 # the backticks are the table's
table_fields() {
  awk -v section="$2" '
    $0 == section { in_section = 1; next }
    in_section && /^#+ / { exit }
    in_section && /^\| / { in_table = 1; print; next }
    in_section && in_table { exit }
  ' "$1" | grep -oE '^\| `[a-z_]+`' | tr -d '|` '
}

# The fields of the object of the backends variable: at the object's own indent, not the deeper ones of a nested object.
backends_fields() {
  awk '
    /^variable "backends"/ { in_var = 1; next }
    in_var && /^  default/ { exit }
    in_var && /^    [a-z_]+ +=/ { print $1 }
  ' "$1"
}

# The fields of the object of the network variable of a module, read from all its files. awk reads the files itself:
# fed through a pipe, the writer would die of SIGPIPE when awk exits early, and pipefail would fail the script with it.
network_fields() {
  awk '
    /^variable "network"/ { in_var = 1; next }
    in_var && /^  }\)/ { exit }
    in_var && /^    [a-z_]+ +=/ { print $1 }
  ' "$1"/*.tf
}

contract="$(mktemp)"
trap 'rm -f "$contract"' EXIT
{
  table_fields "$dir/README.md" "## The backend contract"
  table_fields "$dir/README.md" "## The ingress contract"
} | grep -vxF dns_records | sort -u > "$contract"
[ "$(wc -l < "$contract")" -gt 3 ] || {
  echo "tofu-backend-fields-check: no fields found in the contract tables of $dir/README.md" >&2
  exit 1
}

network_gcp="$(table_fields "$dir/README.md" "### The network on Google Cloud" | sort -u)"
network_aws="$(table_fields "$dir/README.md" "### The network on AWS" | sort -u)"
if [ -z "$network_gcp" ] || [ -z "$network_aws" ]; then
  echo "tofu-backend-fields-check: no fields found in the network tables of $dir/README.md" >&2
  exit 1
fi

status=0
apps=0
for app in "$dir"/app-*/; do
  apps=$((apps + 1))
  name="$(basename "$app")"
  fields="$(backends_fields "$app/variables.tf" | sort -u)"
  while IFS= read -r field; do
    echo "$name: backends has no field $field, so what a backend returns there is dropped without a word" >&2
    status=1
  done < <(comm -23 "$contract" <(echo "$fields") | grep . || true)
  while IFS= read -r field; do
    echo "$name: backends has the field $field, which the contract in README.md does not name" >&2
    status=1
  done < <(comm -13 "$contract" <(echo "$fields") | grep . || true)
  while IFS= read -r field; do
    if ! grep -qE "\bb\.$field\b" "$app"/*.tf; then
      echo "$name: nothing reads or refuses b.$field: a backend's value would do nothing" >&2
      status=1
    fi
  done <<< "$fields"
done
[ "$apps" -gt 0 ] || {
  echo "tofu-backend-fields-check: no app-* module in $dir" >&2
  exit 1
}

for module in "$dir"/*/; do
  name="$(basename "$module")"
  if ! compgen -G "$module/tests/*.tftest.hcl" > /dev/null; then
    echo "$name: no tests/*.tftest.hcl, so tofu:test never reads it: test what it promises its callers, on mocked providers" >&2
    status=1
  fi
  # What the workers and settings inputs mean, read by the modules that take them: no backend, with no platform to compare.
  case "$name" in workers | settings) continue ;; esac
  case "$name" in
    *-gcp | *-gcp-*) expected=gcp shape="$network_gcp" ;;
    *-aws | *-aws-*) expected=aws shape="$network_aws" ;;
    *) expected=neutral shape="" ;;
  esac
  fields="$(network_fields "$module" | sort -u)"
  case "$name" in app-*) [ -n "$fields" ] || {
    echo "$name: an app takes the input network, of the type its platform's table in README.md gives" >&2
    status=1
  } ;; esac
  if [ -n "$fields" ] && [ "$fields" != "$shape" ]; then
    echo "$name: the type of network has the fields: $(echo "$fields" | tr '\n' ' ')which are not those of its platform's table in README.md, so a field would be dropped without a word" >&2
    status=1
  fi
  case "$name" in app-*) continue ;; esac
  case "$name" in network-*)
    outputs="$(cat "$module"/*.tf | grep -oE '^output "[a-z_0-9]+"' | cut -d'"' -f2 | sort -u)"
    if [ "$outputs" != "$shape" ]; then
      echo "$name: a network returns the fields of its platform's table in README.md and nothing else, and this one returns: $(echo "$outputs" | tr '\n' ' ')" >&2
      status=1
    fi
    ;;
  esac
  platform="$(awk '/^output "platform"/ { in_output = 1; next } in_output && /^}/ { exit } in_output && /^  value +=/ { print $3 }' "$module"/*.tf | tr -d '"')"
  if [ "$platform" != "$expected" ]; then
    echo "$name: its platform is \"$platform\", and its name says $expected: an app refuses a backend of another platform by this" >&2
    status=1
  fi
  case "$name" in network-*) continue ;; esac
  while IFS= read -r output; do
    grep -qxF "$output" "$contract" && continue
    # A here-string, not a pipe: grep -q exits at the first match, and the writer of a pipe would die of SIGPIPE.
    # shellcheck disable=SC2086 # the list is words on purpose
    grep -qxF "$output" <<< "$(printf '%s\n' $for_the_operator)" && continue
    echo "$name: the output $output is neither in the contract in README.md nor listed for the operator in $(basename "$0")" >&2
    status=1
  done < <(cat "$module"/*.tf | grep -oE '^output "[a-z_0-9]+"' | cut -d'"' -f2)
done
exit "$status"
