---
name: investigate-performance
description: Read the last 6 to 24 hours of metrics, traces and logs of a host that runs my (Prometheus, Tempo, Loki, Grafana over SSH) and rank where performance work would pay off, with the evidence and the code each lead points to. Use when asked to investigate performance, find bottlenecks or slow endpoints, look at the metrics or the dashboards of a running instance, or find where to start a performance improvement.
---

# Investigate performance on a running host

The way in to a performance change: what the host measured, ranked by what it costs, each lead tied to code. It
ends at a report; issues and changes come after the decider picks.

## Rules

- **The host comes from the environment.** `MY_METRICS_HOST`, and `MY_METRICS_USER` unless the SSH configuration has
  it; the other variables are in the header of [obs.sh](obs.sh). If they are unset, ask the user to set them. Never
  write the host, the user, or an address of it into a file, an issue, a pull request, or a commit: say "the metrics
  host".
- **Read only.** Only `obs.sh`'s GETs. No restart, no change of configuration, no write to the host's files or
  databases, no query wider than the window that was asked for (7 days at most).
- **Logs and traces hold personal data** (accounts, addresses, remote servers). Outside this session quote counts
  (`log-counts`) and shapes, not lines; `trace` already writes remote hosts as `remote-N`.

## Steps

`O=.claude/skills/investigate-performance/obs.sh`. Every command reads the 24 hours before now; `--since` and `--end`
move the window (`--end 16h --since 1h` is the hour that ended 16 hours ago), so a peak found by `range` can be read
again by every other command. `$O --raw <command>` prints the JSON for jq.

1. **Connect.** `$O check`, then `$O targets` for the job names (`my`, and an exporter per job: postgres, valkey,
   node, ...) and `$O datasources` when Loki or Tempo fails `check`. `$O prom 'target_info'` gives the running
   `service_version`: read the code at that tag (below), not at `main`. It says nothing of the versions before:
   `$O prom 'changes(process_start_time_seconds{job="my"}[24h])'` counts the restarts, and
   `$O logs '{unit="my.service"} |= "starting"'` gives the version each one started with. Say which part of the
   window each version ran.
2. **Find the peaks.** `range` on the request rate, the latency and the CPU; note the peaks' times. Compare the busiest
   hour with a quiet one before calling something slow. `range` on a series that is 0 or 1 (an alert, `up`) says when
   it was above 0.
3. **Survey every area below**, `range` for the shape and `prom` for the ranking. Rank by **total time**
   (`increase(<histogram>_sum[24h])` by the label), not by mean latency. The queries of the dashboards in
   [deploy/monitoring/grafana/](../../../deploy/monitoring/grafana) are the starting set (`jq -r '.. | .expr? //
   empty'` on a file; replace `$__rate_interval` with `5m` and drop `{job=~"$job"}`).
   Totals come from `increase(...[24h])`: the mean of a `range` times the window samples the series and disagrees.
   A ratio whose numerator had no sample is an empty answer, not 0: add `or vector(0)`.
   - Alerts: `$O alerts`, `$O range 'ALERTS{alertstate="firing"}'` for those that fired in the window, and
     `$O rules` for the rules loaded (the manual's feedback needs it).
   - HTTP in: `http_server_request_duration_seconds` by `http_route`, with `my_surface!="streaming"`; the 5xx ratio.
   - HTTP out: `http_client_request_duration_seconds` by `my_http_purpose` and `error_type`. Federation's fetches
     run here, sometimes inside an incoming request.
   - Adapters: `my_adapter_operation_duration_seconds` and `my_adapter_operation_size_bytes` by `my_adapter`,
     `my_operation`, and `my_outcome` (success or error) (blob storage, kv, queue, stream).
   - The worker: `my_job_duration_seconds` by `my_job_type` and `my_outcome`, `my_queue_ready`,
     `my_queue_oldest_ready_age_seconds`, `my_queue_dead`.
   - Federation: `my_delivery_duration_seconds` and `my_delivery_attempts_total` by `my_outcome`,
     `my_inbox_activities_total`, `my_federation_instances` (servers whose deliveries fail, not all servers).
   - The database pool: `db_client_connection_count` used against `db_client_connection_max`, and
     `db_client_connection_wait_time_seconds_total` / `db_client_connection_timeouts_total`. The wait counts every
     acquisition that found no idle connection (pgx's EmptyAcquire), opening a new one included: a burst of it with the
     pool mostly empty is connections being opened, not queueing.
   - PostgreSQL: `pg_stat_statements_seconds_total` by `queryid` (total and per call) without the exporter's own
     queries (`$O prom 'count by (user) (pg_stat_statements_calls_total)'` names its user; add `user!="<it>"`), cache
     hit ratio, dead rows.
   - Valkey: `redis_commands_duration_seconds_total` by `cmd`, hit ratio, memory, evictions.
   - The process: `process_cpu_time_seconds_total`, `go_memory_used_bytes`, `go_goroutine_count`,
     `go_memory_gc_pause_duration_seconds`.
   - The host: every resource of [host.md](host.md) (CPU, memory, disks, network, kernel limits, units, the clock), its
     utilization, saturation and errors from node_exporter.
   - `$O names REGEX` finds a metric this list misses. Before reading a metric, `$O meta REGEX` gives what it counts;
     a value that still disagrees with the others after that (a gauge at 0 while they show traffic) is a lead, and
     the code that fills it (`git grep` its name) says whether it is a bug.
4. **Drill down** on the two or three biggest costs, at their peak's window. `$O trace-tags` lists the attributes.
   `traces` returns the first matches Tempo finds, not the slowest: put the threshold in the query, as in
   `$O traces '{ span.http.route = "<route>" && duration > 1s }' --end <peak> --since 30m`. `$O trace <id>` shows what
   dominates (the database, an outbound request, a timeout) and the names repeated in one trace (an N+1). A span
   that outlives its parent is work left running after the answer: its time is nobody's wait, so a large total of
   it (a blob put of the remote media cache) costs bandwidth and goroutines, not latency. For the logs,
   `$O loki-labels` (the server's lines are a systemd unit's, such as `{unit="my.service"}`), then
   `$O log-counts '{unit="my.service"} | json | __error__=""' --by level,msg` for how many of what, and `$O logs` to
   read a few.
5. **Tie each lead to code at the running tag**: `git fetch --tags`, `git grep -n '<pattern>' <tag> -- internal`,
   `git show <tag>:<path>`; `scripts/agentkit.sh grep` and `outline` read the working tree, which is right when `main`
   has not changed that code since (`git diff <tag> main -- <path>`). Search for a route, a span name, a job type, a
   `db.operation.name`, a fragment of SQL, and find the ADR that owns the area.

## Report

In the user's language:

1. **The window and the load**: the time range read, the running version, the peaks.
2. **Leads**, ranked by the time or resources they would save, each with
   - **the symptom**: the number, the window, the peak's time, and the query that gives it;
   - **the cause**: measured (a trace shows it) or a hypothesis (say what would confirm it);
   - **where**: `file:line` at the tag, and the ADR;
   - **the gain and the risk**: rough size of the win, and what the change could break.
3. **Every area of step 3**, one line each: the numbers read and the verdict (no problem, a lead above, or not
   measured and why). An area left out reads as one not looked at.
4. **What was not measured** (a missing metric, a gap in the window, data not read for privacy).
5. **Feedback on the operations manual** ([docs/operations/](../../../docs/operations)), from what this host showed,
   read with `scripts/agentkit.sh outline` and `grep` like the code (`deploy/` holds the role and the alert rules).
   For each, the page and its section, what an operator would have missed or done wrong by it, and the change:
   - an alert that fired: does its runbook in `alerts.md` lead to the cause found here;
   - a lead or a risk no alert caught (an OOM with no swap, a slow peak): which alert or threshold would have;
   - a metric that misled or that `running.md` describes differently from what it counts;
   - the host itself against `deploy-ansible.md` and `production-checklist.md`: what it runs that the guide does not
     set up, and what the guide recommends that it lacks.

Offer `/new-issue` for the leads and the manual's changes the decider picks. File nothing, and edit no document,
unasked.
