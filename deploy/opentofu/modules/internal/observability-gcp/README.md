# observability-gcp

Where the logs, the metrics, the traces, and the error reports of a server on Cloud Run go, as the server's exporter settings, and the APIs of Google Cloud's destinations. It follows [the backend contract](../README.md#the-backend-contract), and works only with `app-gcp-cloud-run`. `mycroblog-gcp` calls it for its section `observability`, and gives `monitoring-gcp` the exporter it sets.

**This module has never been applied.** The tests mock the provider, so they show that the configuration is consistent, not that Google Cloud accepts it.

| Input | Default | Meaning |
| --- | --- | --- |
| `project_id` | required | The project of the service, where the APIs are enabled |
| `trace_location` | required | Where the `_Trace` bucket keeps the spans: a region, or `us` or `eu`. `mycroblog-gcp` gives its `observability.trace_location`, `region` by default. It cannot change once the bucket exists |
| `logs` | `cloud-logging` | Or `settings` |
| `metrics` | `cloud-monitoring` | Or `settings` |
| `traces` | `cloud-trace` | Or `settings` |
| `server_spans` | `false` | With `cloud-trace`, also the server's own spans: [below](#the-servers-spans) |
| `errors` | `error-reporting` | Or `settings` |

| Output | Value |
| --- | --- |
| `env` | `MY_LOGS_EXPORTER` = `gcp`, and `MY_METRICS_EXPORTER`, `MY_TRACES_EXPORTER`, and `MY_ERRORS_EXPORTER`, each `none`, for the signals that go to Google Cloud; with `server_spans`, the settings of the server's spans |
| `secret_env` | Empty |
| `permissions` | `roles/telemetry.tracesWriter` on the project with `server_spans`; otherwise empty |

## The destinations

Each one reads what Cloud Run already sends, so the server exports nothing to it, unless `server_spans` is on:

| Signal | Destination | API the module enables | What arrives |
| --- | --- | --- | --- |
| `logs` | Cloud Logging | `logging.googleapis.com` | The server's lines in the shape of Cloud Logging (`logs_exporter = gcp`): each line linked to its trace, and each access line shown as a request |
| `metrics` | Cloud Monitoring | `monitoring.googleapis.com` | Cloud Run's metrics of the service, and the log-based metrics that `monitoring-gcp` makes from the server's lines |
| `traces` | Cloud Trace | `cloudtrace.googleapis.com`, `telemetry.googleapis.com`, `observability.googleapis.com` | The trace that Cloud Run records of each request, kept in the `_Trace` bucket that the module creates. The log lines carry its ID when the ingress is a trusted proxy, and link to it with `logs = cloud-logging` |
| `errors` | Error Reporting | `clouderrorreporting.googleapis.com` | The `error report` line, which Error Reporting reads from Cloud Logging and groups |

Cloud Run's spans are stored only once the project has its `_Trace` observability bucket, and they never create it
([Trace storage overview](https://docs.cloud.google.com/trace/docs/storage-overview)), so the module does. It keeps the spans
30 days, and ingestion costs $0.20 per million spans after 2.5 million a month per billing account. A project has at most one
`_Trace`: where the Trace explorer's Enable made it already, the apply fails until it is imported, by
`<project>/<location>/_Trace`. Google lets nobody delete it, so `destroy` forgets it (`lifecycle { destroy = false }`) and
needs `-suppress-forget-errors` to end without an error.

`settings` leaves a signal to the `settings` input of the public module: the module sets nothing and enables nothing for it,
so that `errors_exporter = sentry`, for one, can go there. The APIs stay enabled when the module goes.

## The server's spans

`server_spans = true` adds the server's own spans (its requests, queries, jobs, and deliveries) under the trace that Cloud Run
records of each request. The server sends them over OTLP straight to `https://telemetry.googleapis.com/v1/traces` with its
service account's token from the metadata server (`MY_OTLP_AUTH` = `google`, ADR-0055 §21), with no Collector beside it. It sends
them before a recorded request answers (`MY_TRACES_FLUSH` = `unit`), since Cloud Run takes the CPU away after the answer, so
a recorded request waits one round trip more. Cloud Run records at most 0.1 requests a second per instance, and the server
follows it. A request made about 36 spans in the benchmark, so one instance that is always busy makes at most about 9.3 million
spans a month, about $1.40 (#3646).

Unverified, until the first apply: that the Telemetry API takes these requests with no `x-goog-user-project` and no
`roles/serviceusage.serviceUsageConsumer`, that Cloud Trace shows the server's spans under Cloud Run's span, and how long the
round trip is. The server's own metrics still could reach Google Cloud only through an OpenTelemetry Collector beside it:
[`monitoring-gcp`](../monitoring-gcp/README.md#how-the-servers-metrics-reach-cloud-monitoring) says why.

Unverified: that Cloud Logging links a line to its trace by the bare trace ID, which the LogEntry reference recommends over `projects/<id>/traces/<id>` (ADR-0055 §18), and that Cloud Trace shows Cloud Run's traces of the service and Error Reporting groups the lines once the APIs are on, with no grant to the service account.
