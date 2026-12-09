#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Reads the Prometheus, Tempo, Loki and Grafana of a host that runs my, over SSH, and never changes anything there.
# The services listen on the host's loopback; each query runs curl on the host and the answer is summarized here.
#
#   obs.sh check                                    which of the four answer
#   obs.sh targets                                  scrape targets: job, instance, health
#   obs.sh names [REGEX]                            metric names, filtered by REGEX
#   obs.sh prom  'PROMQL'                           instant query, sorted by value
#   obs.sh range 'PROMQL' [--since 24h] [--step 5m] min, mean, max (and when), last of each series
#   obs.sh alerts                                   the alerts firing now
#   obs.sh trace-tags                               the span and resource attributes Tempo knows
#   obs.sh traces 'TRACEQL' [--since 6h] [--limit 20]
#   obs.sh trace TRACE_ID                           its spans, longest first
#   obs.sh loki-labels [LABEL]                      Loki's labels, or the values of LABEL
#   obs.sh logs 'LOGQL' [--since 6h] [--limit 200]
#   obs.sh datasources                              names, types and URLs of Grafana's provisioned data sources
#
# --raw before the command prints the answer's JSON instead of the summary.
#
# The host comes from the environment, never from a file of the repository:
#   MY_METRICS_HOST        the host (required)
#   MY_METRICS_USER        the SSH user (default: the SSH configuration's)
#   MY_METRICS_SSH_OPTS    more options for ssh, split on spaces (such as "-p 2222 -i ~/.ssh/key")
#   MY_METRICS_PROMETHEUS  default http://127.0.0.1:9090
#   MY_METRICS_TEMPO       default http://127.0.0.1:3200
#   MY_METRICS_LOKI        default http://127.0.0.1:3100
#   MY_METRICS_GRAFANA     default http://127.0.0.1:3000
set -euo pipefail

die() {
  echo "obs.sh: $*" >&2
  exit 2
}
usage() {
  sed -n '4,19p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

[ -n "${MY_METRICS_HOST:-}" ] || die "set MY_METRICS_HOST (and MY_METRICS_USER if the SSH configuration has no user for it)"
command -v jq > /dev/null || die "jq is needed here"
target="${MY_METRICS_USER:+$MY_METRICS_USER@}$MY_METRICS_HOST"
read -r -a ssh_opts <<< "${MY_METRICS_SSH_OPTS:-}"
prom="${MY_METRICS_PROMETHEUS:-http://127.0.0.1:9090}"
tempo="${MY_METRICS_TEMPO:-http://127.0.0.1:3200}"
loki="${MY_METRICS_LOKI:-http://127.0.0.1:3100}"
grafana="${MY_METRICS_GRAFANA:-http://127.0.0.1:3000}"

raw=0
if [ "${1:-}" = "--raw" ]; then raw=1 && shift; fi
[ "$#" -gt 0 ] || usage
cmd="$1" && shift

# One word for the remote shell, whatever shell it is.
sq() { printf "'%s'" "${1//\'/\'\\\'\'}"; }

# remote ARG...: runs ARG... on the host.
remote() {
  local line="" a
  for a in "$@"; do line+="$(sq "$a") "; done
  ssh -o BatchMode=yes -o ConnectTimeout=10 "${ssh_opts[@]}" "$target" "$line"
}

# get URL [NAME=VALUE]...: a GET with the pairs URL-encoded in the query string.
get() {
  local url="$1" && shift
  local args=(curl -fsS --max-time 60 -G "$url") p
  for p in "$@"; do args+=(--data-urlencode "$p"); done
  remote "${args[@]}"
}

# seconds 6h|90m|2d|3600 -> seconds
seconds() {
  case "$1" in
    *d) echo $((${1%d} * 86400)) ;;
    *h) echo $((${1%h} * 3600)) ;;
    *m) echo $((${1%m} * 60)) ;;
    *s) echo "${1%s}" ;;
    *[!0-9]* | "") die "not a duration: $1" ;;
    *) echo "$1" ;;
  esac
}

# show JQ: the summary, or the JSON with --raw.
show() { if [ "$raw" = 1 ]; then jq .; else jq -r "$1"; fi; }

since="" step="" limit=""
query="${1:-}"
[ "$#" -gt 0 ] && shift
while [ "$#" -gt 0 ]; do
  case "$1" in
    --since) since="${2:?}" && shift ;;
    --step) step="${2:?}" && shift ;;
    --limit) limit="${2:?}" && shift ;;
    *) usage ;;
  esac
  shift
done
# A range reads the day by default, a search of traces or logs the last 6 hours.
[ -n "$since" ] || if [ "$cmd" = range ]; then since=24h; else since=6h; fi
end="$(date +%s)"
start=$((end - $(seconds "$since")))

labels='(.metric // .stream // {} | to_entries | map("\(.key)=\(.value)") | join(","))'

case "$cmd" in
  check)
    for s in "prometheus $prom/-/ready" "tempo $tempo/ready" "loki $loki/ready" "grafana $grafana/api/health"; do
      if get "${s#* }" > /dev/null 2>&1; then echo "ok    ${s% *}"; else echo "fails ${s% *} (${s#* })"; fi
    done
    ;;
  targets)
    get "$prom/api/v1/targets" state=active |
      show '.data.activeTargets[] | [.labels.job, .labels.instance, .health, .lastError] | @tsv'
    ;;
  names)
    get "$prom/api/v1/label/__name__/values" | jq -r '.data[]' | grep -E -- "${query:-.}" || true
    ;;
  prom)
    [ -n "$query" ] || usage
    get "$prom/api/v1/query" "query=$query" |
      show ".data.result | sort_by(-(.value[1] | tonumber? // 0))[] | \"\(.value[1])\t\($labels)\""
    ;;
  range)
    [ -n "$query" ] || usage
    step="${step:-$(($(seconds "$since") / 288))}"
    get "$prom/api/v1/query_range" "query=$query" "start=$start" "end=$end" "step=$step" |
      show ".data.result[] | [.values[] | select(.[1] | test(\"^[-+0-9.e]+$\")) | [.[0], (.[1] | tonumber)]] as \$v
        | select(\$v | length > 0) | (\$v | max_by(.[1])) as \$peak
        | \"min \(\$v | map(.[1]) | min)\tmean \(\$v | map(.[1]) | add / length)\tmax \(\$peak[1]) at \(\$peak[0] | strflocaltime(\"%m-%d %H:%M\"))\tlast \(\$v[-1][1])\t\($labels)\""
    ;;
  alerts)
    get "$prom/api/v1/alerts" |
      show '.data.alerts[] | [.labels.alertname, .state, .activeAt, (.labels | del(.alertname) | tostring)] | @tsv'
    ;;
  trace-tags)
    get "$tempo/api/v2/search/tags" |
      show '.scopes[] | "\(.name): \(.tags | join(" "))"'
    ;;
  traces)
    [ -n "$query" ] || usage
    get "$tempo/api/search" "q=$query" "start=$start" "end=$end" "limit=${limit:-20}" |
      show '.traces // [] | sort_by(-(.durationMs // 0))[]
        | [.traceID, "\(.durationMs // 0)ms", (.startTimeUnixNano | tonumber / 1e9 | floor | strflocaltime("%m-%d %H:%M:%S")),
           .rootServiceName, .rootTraceName] | @tsv'
    ;;
  trace)
    [ -n "$query" ] || usage
    get "$tempo/api/traces/$query" |
      show '[(.batches // .resourceSpans)[] | (.scopeSpans // .instrumentationLibrarySpans)[] | .spans[]
        | {name, ms: (((.endTimeUnixNano | tonumber) - (.startTimeUnixNano | tonumber)) / 1e6),
           attrs: [.attributes[]? | select(.key | test("^(db|http|url|server|messaging|my)\\."))
             | "\(.key)=\(.value | to_entries[0].value | tostring | .[0:160])"] | join(" ")}]
        | "\(length) spans", (sort_by(-.ms)[0:40][] | "\(.ms | floor)ms\t\(.name)\t\(.attrs)"),
          "repeated names:", (group_by(.name) | map(select(length > 2) | "\(length)x\t\(.[0].name)\t\(map(.ms) | add | floor)ms in all")[])'
    ;;
  loki-labels)
    if [ -n "$query" ]; then
      get "$loki/loki/api/v1/label/$query/values" start="$start" end="$end" | show '.data[]'
    else
      get "$loki/loki/api/v1/labels" start="$start" end="$end" | show '.data[]'
    fi
    ;;
  logs)
    [ -n "$query" ] || usage
    get "$loki/loki/api/v1/query_range" "query=$query" "start=${start}000000000" "end=${end}000000000" \
      "limit=${limit:-200}" direction=backward |
      show ".data.result[].values[] | \"\(.[0] | tonumber / 1e9 | floor | strflocaltime(\"%m-%d %H:%M:%S\"))\t\(.[1] | .[0:400])\""
    ;;
  datasources)
    # Only names, types and URLs: the files may hold passwords.
    remote sh -c 'grep -hE "^[[:space:]]*(- )?(name|type|url):" /etc/grafana/provisioning/datasources/*.y*ml'
    ;;
  *) usage ;;
esac
