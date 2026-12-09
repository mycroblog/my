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
- **Logs and traces hold personal data** (accounts, addresses, remote servers). Quote counts and shapes, not lines,
  outside this session.

## Steps

`O=.claude/skills/investigate-performance/obs.sh`. Every command prints a summary; `$O --raw <command>` prints the
JSON for jq.

1. **Connect.** `$O check`, then `$O targets` for the job names (`my`, and an exporter per job: postgres, valkey,
   node, ...) and `$O datasources` when Loki or Tempo is not at its default URL. `$O prom 'target_info'` gives the
   running `service_version`: read the code at that tag, not at `main`.
2. **The window.** 24 hours by default (`range`), 6 hours for traces and logs. Note the peaks' times; compare the
   busiest hour with the quietest before calling something slow.
3. **Survey**, each with `range` for the shape and `prom` for the ranking now. The queries of the dashboards in
   [deploy/monitoring/grafana/](../../../deploy/monitoring/grafana) are the starting set (`jq -r '.. | .expr? //
   empty'` on a file; replace `$__rate_interval` with `5m` and drop `{job=~"$job"}`). In this order:
   - Alerts: `$O alerts`, and `$O range 'ALERTS{alertstate="firing"}'` for those that fired in the window.
   - HTTP: requests per second and the 5xx ratio, then p95 and p99 by `http_route` with `my_surface!="streaming"`.
     Rank routes by **total time**, `sum by (http_route) (rate(http_server_request_duration_seconds_sum[5m]))`, not
     by latency alone.
   - The worker: `my_job_duration_seconds_sum` by `my_job_type`, `my_queue_ready`, `my_queue_oldest_ready_age_seconds`.
   - Federation: `my_delivery_duration_seconds` by `my_outcome`, `my_inbox_activities_total`.
   - The database: the pool (`db_client_connection_count` used against `db_client_connection_max`,
     `db_client_connection_wait_time_seconds_total`), then `pg_stat_statements` by total time and by mean time, cache
     hit ratio, dead rows.
   - Valkey: command duration by `cmd`. The process and the host: CPU, `go_memory_used_bytes`, disk and network.
   - `$O names REGEX` finds a metric the dashboards do not use.
4. **Drill down** on the two or three biggest costs. `$O trace-tags` lists the attributes, then
   `$O traces '{ resource.service.name = "my" && span.http.route = "<route>" && duration > 500ms }' --since 6h` around
   a peak, and `$O trace <id>`: what dominates (the database, an outbound request, a lock wait), and a name repeated
   many times in one trace (an N+1). `$O loki-labels` and `$O logs '{<label>="<value>"} |= "<word>"'` for errors and
   timeouts at the same times.
5. **Tie each lead to code** with `scripts/agentkit.sh grep` (a route, a span name, a job type, a fragment of SQL) and
   `outline` / `refs`, and to the ADR that owns the area.

## Report

In the user's language, ranked by the time or resources it would save:

- **The symptom**: the number, the window, the peak's time, and the query that gives it.
- **The cause**: measured (a trace shows it) or a hypothesis (say what would confirm it).
- **Where**: `file:line` and the ADR.
- **The gain and the risk**: rough size of the win, and what the change could break.

End with what was not measured (a missing metric, a gap in the window) and offer `/new-issue` for the leads the
decider picks. File nothing unasked.
