#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Reads the Prometheus, Tempo, Loki and Grafana of a host that runs my, over SSH, and never changes anything there.
# The services listen on the host's loopback; each query runs curl on the host and the answer is summarized here.
#
#   obs.sh check                            which of the four answer
#   obs.sh targets                          scrape targets: job, instance, health
#   obs.sh names [REGEX]                    metric names, filtered by REGEX
#   obs.sh meta REGEX                       type, unit and description of the metrics REGEX matches
#   obs.sh prom 'PROMQL'                    instant query at the window's end, sorted by value
#   obs.sh range 'PROMQL' [--step 5m]       per series: min, mean, max and when, last, and when it was above 0
#   obs.sh alerts                           the alerts firing now
#   obs.sh rules [REGEX]                    the alert rules Prometheus has loaded: group, name, state, and for how long
#   obs.sh trace-tags                       the span and resource attributes Tempo knows
#   obs.sh traces 'TRACEQL' [--limit 20]    the first matches Tempo finds (not the slowest), longest first
#   obs.sh trace TRACE_ID                   its spans, longest first, and the names repeated in it
#   obs.sh loki-labels [LABEL]              Loki's labels, or the values of LABEL
#   obs.sh logs 'LOGQL' [--limit 200]       the lines, newest first
#   obs.sh log-counts 'LOGQL' [--by L,...]  the number of lines in the window, by labels (extracted ones too)
#   obs.sh datasources                      names, types and URLs of Grafana's provisioned data sources
#
# The window is --since (default 24h) before --end (default now). --end takes a duration ago (16h) or what
# `date -d` reads ("2026-12-08 18:20"). Summaries print this machine's local time (TZ= changes it); --raw before the
# command prints the answer's JSON, whose times are Unix seconds.
# Host names in a trace's attributes become remote-1, remote-2, ...: the same name gets the same number in one trace.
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
  sed -n '4,28p' "$0" | sed 's/^# \{0,1\}//' >&2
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
  local args=(curl -sS --fail-with-body --max-time 60 -G "$url") p
  for p in "$@"; do args+=(--data-urlencode "$p"); done
  # The body of a refusal says why (a query that does not parse, a range too wide): print it, not a jq error.
  local out
  if ! out="$(remote "${args[@]}")"; then
    printf '%s\n' "$out" >&2
    exit 1
  fi
  printf '%s\n' "$out"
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

since=24h until="" step="" limit="" by=""
query="${1:-}"
[ "$#" -gt 0 ] && shift
while [ "$#" -gt 0 ]; do
  case "$1" in
    --since) since="${2:?}" && shift ;;
    --end) until="${2:?}" && shift ;;
    --step) step="${2:?}" && shift ;;
    --by) by="${2:?}" && shift ;;
    --limit) limit="${2:?}" && shift ;;
    *) usage ;;
  esac
  shift
done
end="$(date +%s)"
case "$until" in
  "") ;;
  [0-9]*[smhd]) end=$((end - $(seconds "$until"))) ;;
  *) end="$(date -d "$until" +%s)" || die "not a time: $until" ;;
esac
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
  meta)
    [ -n "$query" ] || usage
    get "$prom/api/v1/metadata" |
      jq -r --arg re "$query" '.data | to_entries[] | select(.key | test($re)) | "\(.key)\t\(.value[0].type)\t\(.value[0].unit)\t\(.value[0].help)"'
    ;;
  prom)
    [ -n "$query" ] || usage
    get "$prom/api/v1/query" "query=$query" "time=$end" |
      show ".data.result | sort_by(-(.value[1] | tonumber? // 0))[] | \"\(.value[1])\t\($labels)\""
    ;;
  range)
    [ -n "$query" ] || usage
    step="$(seconds "${step:-$(($(seconds "$since") / 288))}")"
    get "$prom/api/v1/query_range" "query=$query" "start=$start" "end=$end" "step=$step" |
      show ".data.result[] | [.values[] | select(.[1] | test(\"^[-+0-9.e]+$\")) | [.[0], (.[1] | tonumber)]] as \$v
        | select(\$v | length > 0) | (\$v | max_by(.[1])) as \$peak | [\$v[] | select(.[1] > 0) | .[0]] as \$up
        | def t: strflocaltime(\"%m-%d %H:%M\");
          \"min \(\$v | map(.[1]) | min)\tmean \(\$v | map(.[1]) | add / length)\tmax \(\$peak[1]) at \(\$peak[0] | t)\tlast \(\$v[-1][1])\"
          + (if (\$up | length) == 0 then \"\" else
              \"\tabove 0: \(\$up | length * $step / 60 | floor)m between \(\$up[0] | t) and \(\$up[-1] | t)\" end)
          + \"\t\($labels)\""
    ;;
  alerts)
    get "$prom/api/v1/alerts" |
      show '.data.alerts[] | [.labels.alertname, .state, .activeAt, (.labels | del(.alertname) | tostring)] | @tsv'
    ;;
  rules)
    get "$prom/api/v1/rules" type=alert |
      jq -r --arg re "${query:-.}" '.data.groups[] | .name as $g | .rules[] | select(.name | test($re))
        | [$g, .name, .state, "for \(.duration)s", .health] | @tsv'
    ;;
  trace-tags)
    get "$tempo/api/v2/search/tags" |
      show '.scopes[] | "\(.name): \(.tags | join(" "))"'
    ;;
  traces)
    [ -n "$query" ] || usage
    get "$tempo/api/search" "q=$query" "start=$start" "end=$end" "limit=${limit:-20}" |
      show '.traces // [] | sort_by(-(.durationMs // 0))[]
        | [(.traceID | ("0" * (32 - length)) + .), "\(.durationMs // 0)ms", (.startTimeUnixNano | tonumber / 1e9 | floor | strflocaltime("%m-%d %H:%M:%S")),
           .rootServiceName, .rootTraceName] | @tsv'
    ;;
  trace)
    [ -n "$query" ] || usage
    # shellcheck disable=SC2016 # jq's variables
    get "$tempo/api/traces/$query" |
      show '[(.batches // .resourceSpans)[] | (.scopeSpans // .instrumentationLibrarySpans)[] | .spans[]
        | {name, ms: (((.endTimeUnixNano | tonumber) - (.startTimeUnixNano | tonumber)) / 1e6),
           attrs: [.attributes[]? | select(.key | test("^(db|http|url|server|client|net|network|peer|messaging|my)\\."))
             | {key, value: (.value | to_entries[0].value | tostring)}]}]
        | ([.[].attrs[] | if (.key | test("address|host|peer\\.name")) then .value
             elif (.key | test("url")) then (.value | capture("//(?<h>[^/:?]+)").h // empty) else empty end]
           | unique | sort_by(-length)) as $hosts
        | map(.attrs |= (map("\(.key)=\(.value | reduce range($hosts | length) as $i (.; split($hosts[$i]) | join("remote-\($i + 1)")) | .[0:160])") | join(" ")))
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
  log-counts)
    [ -n "$query" ] || usage
    get "$loki/loki/api/v1/query" "query=sum by (${by}) (count_over_time(${query} [$(seconds "$since")s]))" "time=$end" |
      show ".data.result | sort_by(-(.value[1] | tonumber))[] | \"\(.value[1])\t\($labels)\""
    ;;
  datasources)
    # Only names, types and URLs: the files may hold passwords. They are often readable by root and grafana only.
    remote sh -c 'grep -hE "^[[:space:]]*(- )?(name|type|url):" /etc/grafana/provisioning/datasources/*.y*ml' ||
      die "the data sources are not readable by this user; when check passes, the default URLs are the right ones"
    ;;
  *) usage ;;
esac
