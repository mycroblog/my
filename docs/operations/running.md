# Running the server: start, stop and health checks

How to start and stop the server, get its image, and watch it while it runs: metrics, traces, the job queue, and health checks.

## Start the server

```sh
my config check   # report every configuration problem at once
my config check -instance   # also warn about instance settings that are not set (opens the database)
my serve          # start according to the configured role (-config <file> reads a TOML file)
my version        # print the version of the binary
```

`my serve` validates the configuration, builds the database, job queue and key-management adapters, and accepts HTTP on `listen`.
With `tls = off`, the default, it speaks plain HTTP/1.1 there: put a reverse proxy or load balancer in front that terminates HTTPS (and HTTP/2 or HTTP/3 for the clients) and forwards over HTTP/1.1.
To serve HTTPS without a proxy, see [Serving HTTPS from the server](#serving-https-from-the-server).
The real-time updates (`GET /api/v1/streaming`, the streams of the local and federated timelines, and the voice chat room streams) are long-lived responses that send a heartbeat comment every 30 seconds (15 for a voice room) and stay open while idle.
The proxy must not buffer these responses (nginx: the server sends `X-Accel-Buffering: no`), and its idle or read timeout must be longer than the heartbeat interval.
It does not apply the schema or run the data upgrade steps: run `my schema apply` and then `my db upgrade` before starting (see [Database](database.md); upgrades run both as part of [Upgrading](database.md#upgrading)). Until `my db upgrade` has recorded every step of the release, `/readyz` answers `503`.
In the Docker Compose setup (`deploy/docker/compose.yaml`; see [Deploying with Docker Compose](deploy-docker-compose.md)), the one-shot `schema` and `upgrade` services run `my schema apply` and `my db upgrade` before the server starts.
If the schema is not applied, the process still starts and readiness returns 503, and it serves nothing else until the schema is there.

The first `my serve` or `my` command that uses the database records `host` and `account_domain` in it. When the configuration differs from the recorded values, `my serve` logs `start failed` with both pairs of values and exits with code 1, and the commands print the same error. The exceptions are `my schema apply` and `my db backup`, which do not check, and the maintenance mode, which does not read the database. `my config check -instance` and `my db upgrade -check` check but record nothing.
A process that could not read the database when it started is not ready until it can, and until then it runs no jobs and answers `503` with `Retry-After` to every request except the health checks (`/healthz`, `/readyz`, `/health/live`, `/health/ready`, `/api/v1/instance/health`). This is also what a server started before `my schema apply` does. If it then finds different values, it stops with the same error.

In the `production` profile, `my config check` also checks that the valid settings suit a production instance: errors, such as a `host` that other servers cannot reach or a KEK that is not random, make it exit 1, and warnings, such as `mail = none`, do not.
`my serve` logs both as warnings when it starts but starts anyway, so run `my config check` as a step of the deployment.
The [production checklist](production-checklist.md) lists the checks and what to verify by hand before going live.

| `role` | HTTP | Job worker |
| --- | --- | --- |
| `all` (default) | All routes | Runs |
| `web` | All routes | Does not run |
| `worker` | Health checks only (for platform probes) | Runs |
| `sfu` | Health checks and the WebSocket of the media node of `voice = sfu`, which takes the audio on its own UDP and TCP ports ([Voice chat](voice.md#run-media-nodes)) | Does not run |

Logs go to standard error as JSON Lines. Every line has `level` (`DEBUG`, `INFO`, `WARN`, `ERROR`) and `severity`, the same level in the form Cloud Logging reads (`DEBUG`, `INFO`, `WARNING`, `ERROR`, and `CRITICAL` for an error that stops the process).
Logs written while handling a request carry a `request_id`, and the same ID is returned in the `X-Request-Id` response header.
If the request's `X-Request-Id` is at most 128 characters of letters, digits and `-_.:`, it is used as is, as the ID assigned by a load balancer.
Logs inside a trace (requests and jobs) also carry `trace_id` and `span_id` (see [Traces](#traces)).
With `logs_exporter = gcp`, for Cloud Run, the lines also carry the fields of Cloud Logging that link a line to its trace in Cloud Trace, and each access line its request as `httpRequest`; the other fields stay as they are.

With `logs_exporter = otlp`, the server sends the lines as OpenTelemetry log records over OTLP/HTTP to the receiver at `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` or `OTEL_EXPORTER_OTLP_ENDPOINT` (default `http://localhost:4318`), with `OTEL_EXPORTER_OTLP_HEADERS`.
Each record has the fields of its line as attributes and the trace and span of its line, so an OpenTelemetry Collector that every host sends to gathers the logs of all of them in one place, next to their traces (`traces_exporter = otlp`).
The lines written before the server has started, and the records that the receiver did not take, still go to standard error, followed by a line `otlp logs export failed`.
A burst of more than 2,048 lines while the receiver is slow drops the lines that do not fit in the send queue.
A minimal pipeline of the Collector for the logs:

```yaml
receivers:
  otlp:
    protocols:
      http:
        endpoint: 0.0.0.0:4318
exporters:
  otlphttp:
    endpoint: http://loki:3100/otlp # any receiver of OTLP logs, such as Loki
service:
  pipelines:
    logs:
      receivers: [otlp]
      exporters: [otlphttp]
```

Each HTTP request and each job execution writes one line when it finishes. The line has the same names and values as the labels of the [metrics](#metrics) below,
so with `metrics_exporter = none` a platform can build log-based metrics (counters and distributions) from these lines.

| Line (`msg`) | Fields |
| --- | --- |
| `http request` (`INFO`; health checks use `DEBUG`) | `http.request.method`, `http.route`, `my.surface` and `http.response.status_code` (a number) have the same values as the labels of `http.server.request.duration`. Also `duration_seconds` (a number of seconds), `url.path` (the path without the query string), `http.response.body.size` and `request_id`. `http.route` and `my.surface` are absent for requests that did not reach a route (health checks, requests refused before routing), and the metric does not count them. A request whose client left before the server could answer has the status `499` instead of a 5xx, unless a handler panicked; the client received nothing, so it does not count as a server error |
| `job` (`INFO` on success and for `postponed`, `WARN` for `retry`, `ERROR` for `dead`) | `my.job.type` and `my.outcome` have the same values as the labels of `my.job.duration`. Also `duration_seconds` (`my.job.duration`), `wait_seconds` (`my.job.wait`), `job_id`, `attempt`, and `error` on failure |
| `error report` (`ERROR`; `CRITICAL` for a failure that stops the process) | One line per reported error ([Error reports](#error-reports)) |

With `metrics_exporter = none`, the `http request` and `job` lines also carry the [system metrics](#system-metrics) of the adapters and the database pool.
When the request or job ran queue, key-value, stream or blob operations: `my.adapter.operations.total`, `my.adapter.errors.total`, and
`my.adapter.errors`, the errors by `my.adapter` (such as `{"kv.valkey": 2}`). `db.client.connection.usage`, the used connections over the pool's
maximum, when it has one. When not zero, `my.db.client.connection.waits`, `db.client.connection.wait_time` (seconds) and `db.client.connection.timeouts`: the increase
since the process's previous line, so their sum over the lines is the process's total.

### Error reports

The [Error reporting](error-reporting.md) guide covers where to read these lines on each platform, the Errors screen, notifications, and sending reports to an error tracker.

The server reports the errors that need the operator's attention as one `error report` line each:

- a panic in an HTTP handler, a job, or a background task;
- an error behind a 5xx response of the client API, the admin API, the sign-in pages, ActivityPub, OAuth, or media;
- a job that fails for good (`dead`): it ran out of retries, or refused to run again. Deliveries that gave up because the other server kept failing are not reported;
- a failure to start: an invalid configuration, or a database or adapter that cannot be set up.

4xx responses, job retries, the maintenance mode, failed readiness checks, requests whose client went away, and failures caused by other servers are not reported; the metrics and the other log lines cover them.

When a request's client goes away, the server's other error lines for that request are written at `INFO` instead of `WARN` or `ERROR`, since most of them only say that the request was canceled.

The line is in the form Google Cloud Error Reporting reads: on Cloud Run, the reports appear in Error Reporting grouped as errors without any setup. On other platforms it is a plain JSON line:

| Field | Value |
| --- | --- |
| `@type`, `serviceContext` | The Error Reporting event type, and `{"service": "my", "version": "<version>"}` |
| `my.error.fingerprint` | 32 hexadecimal digits that are the same for every occurrence of the same error: built from the source, the place, the error type, and the functions of the server in the stack, without line numbers |
| `my.error.source`, `my.error.kind` | `server` (or `web`), and `panic` or `error` |
| `my.error.where` | Where it happened: `<surface> <method> <route>` for a request (such as `client_api GET /api/v1/statuses/{id}`), the job type for a job, the task name for a background task, `startup` for a failure to start |
| `my.role`, `deployment.environment.name` | The `role` of the process and `errors_environment` |
| `request_id`, `job_id`, `attempt`, `trace_id`, `span_id` | The IDs to find the request or job lines of the same error, when it has them |
| `context.httpRequest` | For an error of a request: `method`, `url` (the route, such as `/api/v1/statuses/{id}`, never the path the client asked for), and `responseStatusCode`, the status answered (500) |
| `message` | Last on the line: `<type>: <message>`, a newline, and the Go stack |

Before a report leaves the process, the message has URLs, email addresses, `@user@host` handles, IP addresses, UUIDs and ULIDs, and numbers of 10 digits or more replaced with `<url>`, `<email>`, `<acct>`, `<ip>`, `<id>` and `<n>`, and is cut to 1 KiB.
The stack keeps its file positions but not the argument values of its function lines (they are shown as `(...)`), and is cut to 16 KiB. No report carries a request body, header, query, cookie, account, user name, IP address, or User-Agent.
No other line carries a stack, so Error Reporting finds the stacks of these lines only.

A field name is a single key that contains `.`; it is not nested. Quote it in Cloud Logging filters and extractions (for example `jsonPayload."http.route"`, and `EXTRACT(jsonPayload.duration_seconds)` for a distribution value).
Fields used as labels take values from a finite set only; `url.path`, `request_id` and `job_id` are never labels.

With `metrics_exporter = emf`, these two lines are the EMF lines themselves. The `http request` line carries the value of `http.server.request.duration`, and the `job` line carries the values of `my.job.duration` and `my.job.wait` (keys named after the metrics),
plus the `_aws` directive, `service.name`, `service.version`, `my.role` and `service.namespace` (the `host`). These three metrics are not written on any other line. Fields you choose in `metrics_emf_dimensions` are written as strings, as EMF requires (for example the dimension `http.response.status_code` is `"200"`).
Logs go to standard error and the other EMF lines go to standard output. The `awslogs` log driver of ECS sends both to CloudWatch Logs, so metrics are extracted from both.

## Docker Compose files

`deploy/docker/` holds what deploys an instance. `compose.yaml` runs alone, and the other files layer on top of it.

| File | Adds | Use it when |
| --- | --- | --- |
| `compose.yaml` | The server and its one-off database services, on SQLite and media files in the volume `data` | Always |
| `compose.postgres.yaml` | PostgreSQL in a container, in the volume `postgres` | You want PostgreSQL on this machine. For a PostgreSQL server elsewhere, leave it out and set `MY_DATABASE` and `MY_DATABASE_URL` in `.env` |
| `compose.s3.yaml` | Media in an S3-compatible bucket; with `COMPOSE_PROFILES=garage` also a one-node [Garage](https://garagehq.deuxfleurs.fr/) store in the volume `garage` | Media outgrow one disk, or you want them in a bucket. Without the profile, the store is the external one of the `MY_BLOB_S3_*` settings |
| `compose.caddy.yaml` | Caddy, with TLS certificates on ports 80 and 443 | `MY_HOST` is a public domain and nothing else terminates TLS on this machine |
| `compose.sfu.yaml` | Voice chat with a media node: the server splits into `role = web`, `worker` and `sfu`, and Caddy sends the node's WebSocket to the node. Needs `compose.postgres.yaml` and `compose.caddy.yaml` | You want `voice = sfu` ([Voice chat](voice.md#docker-compose)) |
| `compose.build.yaml` | Builds the image from a checkout | You run your own build |

Choose the database and the media store before the first start: the data does not move by itself when the files change
([Backing up](backup.md) shows what has to move).

**Layer files** with `-f` options in that order, or name them once in `.env`, so that every later `docker compose` command
(`exec`, `logs`, `pull`, and those in the other guides) uses the same files:

```sh
cd deploy/docker
cp example.env .env
# In .env: COMPOSE_FILE=compose.yaml:compose.postgres.yaml:compose.caddy.yaml
```

A file named `compose.override.yaml` in the directory is read only when neither `-f` nor `COMPOSE_FILE` names files. With
them, list it as well.

**Settings.** Copy `example.env` to `.env`. Compose reads `.env` to fill in the variables of its files, and hands the whole
file to the server's containers, so every setting of the [configuration reference](../reference/configuration.md) works by
being set there. The template lists them all, with a sentence on each.

- The key-encryption key stays out of `.env`, in the file `secrets/kek`, and the containers read it as the Docker secret
  `/run/secrets/my_kek`, so it never becomes an environment variable. A `MY_KEK` line in `.env` stops the server, which
  refuses `MY_KEK` and `MY_KEK_FILE` together ([managing the key](key-management.md)).
- The server runs as the user `65532`, and Compose mounts the file with the permissions it has, so the file has to be
  readable by others. Keep it in a directory only you can enter, as the commands in `example.env` do.
- The other secrets reach the containers as environment variables. To pass one as a file instead, mount it with a secret
  in a `compose.override.yaml` of your own and set its `<NAME>_FILE`, as `compose.yaml` does for the key.
- `.env` holds secrets: `chmod 600 .env`, and keep a copy with your backups.
- `MY_LISTEN` stays `:8080`, since the files connect to that port, unless the server serves HTTPS itself
  ([Serving HTTPS from the server](#serving-https-from-the-server)).

**TLS with Caddy.** Set `MY_HOST` to a domain whose DNS points at the machine, with ports 80 and 443 reachable from the
internet, and remove `MY_WEB_ORIGIN` from `.env`. Caddy gets and renews the certificate by itself on the first request.
The server trusts the `X-Forwarded-For` of Docker's default address pools; set `MY_TRUSTED_PROXIES` if yours differ.

**While the server restarts**, Caddy holds the requests for up to 30 seconds and passes them on once the server listens, instead of answering `502`. When the server stays down, a visitor
waits those 30 seconds for the error.

**The bundled Garage.** `compose.s3.yaml` with `COMPOSE_PROFILES=garage` needs the values that `example.env` lists at its top.
The one-off service `garage-init` prepares the store on each `up`. It stays inside the Compose network, since the server
serves the media itself. One node is one disk: back up the volume `garage` or the bucket ([Backing up](backup.md#media-in-a-bucket)).

## Serving HTTPS from the server

`my` can serve HTTPS itself, so that a small machine runs the whole server as one binary with a domain and ports 80 and 443,
without a reverse proxy. With `tls = acme`, it obtains its certificates from an ACME certificate authority such as Let's
Encrypt. With `tls = files`, it serves a certificate and key that you provide and keep up to date with another tool, such
as certbot.

```sh
MY_TLS=acme
MY_TLS_ACME_AGREE_TERMS=true            # you agree to the terms of service of the certificate authority
# MY_TLS_ACME_EMAIL=ops@social.example  optional contact of the account
# MY_LISTEN=:443          the default with tls other than off
# MY_TLS_HTTP_LISTEN=:80  the default; empty opens no port 80
```

```sh
MY_TLS=files
MY_TLS_CERT_FILE=/etc/letsencrypt/live/social.example/fullchain.pem
MY_TLS_KEY_FILE=/etc/letsencrypt/live/social.example/privkey.pem
```

- **Ports.** The server serves HTTPS on `listen` (`:443` by default once `tls` is not `off`). On `tls_http_listen` (`:80`
  by default) it sends `GET` and `HEAD` requests to the same path on `https` with `301`, and answers `400` to every other
  method, so that no request body travels in plain text.
- **Hosts.** The server serves `host`, and the host of `web_origin` when that differs. A handshake for any other name
  fails without a certificate, and never makes the server order one.
- **Connections.** TLS 1.2 or later with Go's default cipher suites, HTTP/2 and HTTP/1.1, at most 64 KiB of request
  headers, and at most 100 concurrent streams on an HTTP/2 connection. The timeouts are those of plain HTTP. The server
  still adds `Strict-Transport-Security` to every response ([Security headers](#security-headers)).
- **Roles.** Only the `web`, `all` and `sfu` roles listen with TLS. A media node (`role = sfu`) serves the host of
  `voice_sfu_public_url` instead of `host`. A `worker` serves its health checks in plain HTTP on `listen` (`:8080` by
  default) and opens no port 80.
- **Client addresses.** Without a proxy in front, the connection's peer is the client: leave `trusted_proxies` empty.
  Set it only when a CDN in front connects to the server over `https`.
- **Maintenance mode.** `my serve -maintenance` reads neither `tls` nor the certificates and answers in plain HTTP on
  `listen` (`:8080` unless you set it), so point `MY_LISTEN` and your firewall at that port while it runs, or keep a
  reverse proxy for maintenance.

### Certificates from an ACME certificate authority

With `tls = acme`, the server orders a certificate for each of its hosts that has none, from the certificate authority
at `tls_acme_directory` (Let's Encrypt by default).

- **Before you start.** `host` must be a DNS name that points at the server, and ports 443 and 80 must be reachable from
  the internet: the certificate authority checks that the server controls the name by connecting to it. It answers on
  `listen` (the TLS-ALPN-01 challenge) or on `tls_http_listen` (the HTTP-01 challenge), so an empty `tls_http_listen`
  still works with port 443 alone. Wildcard certificates and validation through DNS records are not available.
- **First start.** The server starts listening without waiting for a certificate, then orders them. Until a host has its
  certificate, a handshake for it fails; with Let's Encrypt the first certificates usually come within a minute. The log
  says `obtained a TLS certificate` for each host, and `the TLS certificate could not be obtained` with the reason when an
  order fails.
- **Renewals.** The server renews each certificate at the time the certificate authority suggests for it (ACME Renewal
  Information): it picks a random time inside the suggested window once, keeps it while the window stays, and asks again
  as the authority's `Retry-After` says, at least every 12 hours, so that an authority that must replace certificates
  early can move the window. When the authority offers no such window, the server renews after two thirds of the
  certificate's lifetime, or after half of it for a certificate valid for less than 10 days. A renewal tells the
  authority which certificate it replaces, which keeps it outside Let's Encrypt's rate limits. The current certificate
  stays in service until its renewal comes, and a renewal that fails waits as a first order does.
- **Failed orders.** After a failed order the server waits before the next one for the same host: 1 minute after the
  first failure, 10 minutes after the second, 100 minutes after the third, then a day, so that it stays within the
  certificate authority's limits. The wait is kept in the database and survives restarts. Fix the cause (DNS, a firewall,
  a port) and the next order goes out when the wait ends.
- **Where they are kept.** The account with the certificate authority, the certificates, and the record of every order
  are kept in the database; the private keys are sealed with the key-encryption key, like the other secrets
  ([key management](key-management.md)). A backup of the database includes them, and a restarted server serves the
  stored certificates at once, without ordering. Changing the key-encryption key re-wraps them; it does not order new
  certificates.
- **Several processes.** Processes that share the database and the `kv` store coordinate: one orders the certificate of
  a host while the others wait and then load it, and whichever process the certificate authority connects to answers its
  check. Use `kv = db` or `kv = valkey`; `kv = memory` is refused unless one process runs everything (`role = all`).
  The process that obtains a certificate tells the others through the [`stream`](../reference/configuration.md#stream) broker, and they serve it within
  seconds; each `web` process with `tls = acme` therefore keeps listening on the broker. With `stream = hub`, or when a
  notice is lost, every process still reads the current certificates from the database every 5 minutes, and every
  minute once its certificate has reached its renewal time, so a renewal reaches them well before the old certificate
  expires.
- **Profiles.** `tls_acme_profile` picks a profile that the certificate authority offers, such as `shortlived` at Let's
  Encrypt. Empty takes its default. After a change of profile, the next renewal follows it, and the certificate it brings
  is served even when it expires before the one it replaces.

To try it without spending the limits of Let's Encrypt's production environment, start with its staging environment,
which issues certificates that browsers do not trust under much higher limits:

```sh
MY_TLS_ACME_DIRECTORY=https://acme-staging-v02.api.letsencrypt.org/directory
```

Once the log says the certificates were obtained and `curl -kv https://social.example/` shows a certificate from
`(STAGING)`, remove the setting and restart. The server registers a new account with the production environment and
orders its certificates there; the staging ones stay in the database and are no longer served.

### Certificates from files

With `tls = files`, `tls_cert_file` holds the server's certificate first, then its intermediates (certbot's
`fullchain.pem`); `tls_key_file` holds its key. The certificate must cover `host`, and it also serves the host of
`web_origin` when that differs and the certificate covers it.

The server looks at the modification times of both files every minute and loads them again when either changes, without
a restart. A pair that does not match yet (a new certificate before its new key) keeps the previous certificate in
service until the next check, and the log says why.

### Commands and metrics

`my tls` shows and controls the certificates with the server's configuration, from any machine that reaches the
database (the [admin CLI](admin-cli.md#tls-certificates)):

```sh
my tls status                                          # each host: certificate, renewal, latest orders
my tls renew -host social.example                      # order now, without waiting
my tls revoke -host social.example -reason key_compromise
```

- **`status`** shows, for each host, the current certificate (its serial, issuer, and expiry), when it is renewed (the
  certificate authority's window, or the time derived from its lifetime), how many orders in a row obtained none, and
  the latest orders with their errors. With `tls = files` it shows the certificate of `tls_cert_file`.
- **`renew`** orders a certificate now, skipping the renewal time and the wait after failed orders: run it once you
  have fixed the cause of failed orders. The running server answers the certificate authority's check, so it must be
  up, and its processes serve the new certificate within seconds, or within 5 minutes with `stream = hub`.
- **`revoke`** first orders a certificate that replaces the current one, then asks the certificate authority to revoke
  the current one and records it; every process stops serving the revoked certificate within seconds, or within 5
  minutes with `stream = hub`. Use `key_compromise` when the private key may be known to others, `superseded` or
  `operator` otherwise. When the replacement cannot be ordered, the revocation still goes ahead: the processes serve the
  host's previous certificate if it is not revoked, or nothing until the server obtains a new one.
- `renew` and `revoke` need `tls = acme` and a `kv` other than `memory`, since the processes that the certificate
  authority connects to read the answers to its checks from the `kv` store. With `tls = files` they are refused: renew
  or revoke the certificate with the tool that writes the files.

With [`metrics_exporter`](#metrics) set, alert on `my.tls.certificate.expiry` under 7 days and on
`my.tls.order.consecutive_failures` of 3 or more ([alerts](alerts.md#mytlscertificateexpiring)): a failing renewal shows
weeks before the certificate expires.

### Checks and running it

`my config check` reports, with `tls = acme`, terms that are not agreed to, a `host` that is an IP address, `localhost`,
or a name without a dot, a `tls_acme_directory` that is not an `https` URL, and `kv = memory` with a `role` other than
`all`, as errors. With `tls = files` it reports a certificate or key that cannot be read, a key that does not match the
certificate, and a certificate that does not cover `host`, has expired, or is not valid yet, as errors, and warns when
fewer than 14 days are left. It warns when `trusted_proxies` is set with `tls` other than `off`. With `tls = off` it warns
when `listen` is port 80 or 443 on an address other than loopback, since nothing seems to terminate TLS in front of the
server; the server logs the same warning once per start when such a server, with `trusted_proxies` empty, gets a plain
HTTP request from an address other than loopback.

**systemd.** Ports below 1024 need a capability for a user other than root. Give it to the service and nothing else:

```ini
[Service]
User=my
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
```

With `tls = files`, the user also needs to read the certificate files. With certbot, its `live` and `archive` directories
are readable only by root: grant the group of the service access (`chgrp` and `chmod g+rx` on the directories, `g+r` on
the keys), or copy the files in a deploy hook to a directory that the service reads.

**Docker.** Docker 20.10 and later let a container open ports below 1024 without a capability, so the image works as it
is. The image sets `MY_LISTEN=:8080`, so set `MY_LISTEN=:443` in `.env`, publish both ports in a
`compose.override.yaml` (`ports: ["80:80", "443:443"]`). With `tls = files`, mount the certificate files read-only
where `MY_TLS_CERT_FILE` and `MY_TLS_KEY_FILE` point; the server runs as the user `65532`, which must be able to read
them. With `tls = acme` there is nothing to mount: the certificates live in the database.
Leave out `compose.caddy.yaml`, which would take the same ports. This does not hold with `network_mode: host`, where
the container shares the machine's network and needs the same capability as a service outside a container.

**Compared with Caddy.** Serving HTTPS from `my` gives up HTTP/3, compression of responses (the server sends the web
client's files compressed and compresses nothing else), an access log of its own (the server's `http request` log lines remain), and certificates validated through
DNS, including wildcard certificates. Keep `compose.caddy.yaml`, or another proxy, when you need any of these.

## Get the image

The server image is `ghcr.io/mycroblog/my`, public, for `linux/amd64` and `linux/arm64`, with every adapter.

| Tag | Points at | Use it for |
| --- | --- | --- |
| `0.1.0` | That version, for good | Naming a version |
| `0.1` | The latest patch of `v0.1` | Docker Compose, which applies the schema on every `up` |
| `0.1.0-rc.1` | That prerelease | Trying a release before it comes out |
| `nightly` | The latest commit of `main` that passed the nightly tests, moved every night it changes | Trying changes before a prerelease, on an instance you can throw away |

There is no `latest` and no `0`: both would cross a minor version, and each upgrade to a new minor version has to go [through the previous one](database.md#skipping-releases). Name a version in every command; `docker pull ghcr.io/mycroblog/my` alone fails with `manifest unknown`.
A patch release can need `my schema apply` and `my db upgrade` too, so outside Docker Compose follow [Upgrading](database.md#upgrading) for each version. In production, pin the digest that the release's notes give:

```text
ghcr.io/mycroblog/my:0.1.0@sha256:...
```

**`nightly` has no upgrade path.** Upgrades are promised only between released versions: from one `nightly` image to
the next, or from `nightly` to a release, the schema and the data steps of `my db upgrade` can change in ways that no
release goes through, so expect to recreate its database. Never run it in production. `my version` prints which commit it is, as in
`v0.1.0-rc.5.0.20261109182600.g7a789720a1b2`: a version after the latest release (`v0.1.0-rc.5`), the commit's time in UTC, and the
first 12 characters of the commit after `g`. To keep one build, pin its digest (`ghcr.io/mycroblog/my:nightly@sha256:...`): an older build loses
the tag but stays pullable by its digest.

Where to run it:

- **Docker Compose**: `deploy/docker/compose.yaml` runs the image of `MY_VERSION` in `.env` ([Docker Compose files](#docker-compose-files)). To build it from a checkout instead, add the override `compose.build.yaml` (`docker compose -f compose.yaml -f compose.build.yaml up -d --build`), and set `MY_VERSION` to a name of your own, since it names your local image and is what `my version` prints.
- **Google Cloud and AWS**: the OpenTofu modules run the image from `ghcr.io` as it is, the release that their `ref` names ([Deploying with OpenTofu](deploy-opentofu.md#the-root-modules)).
- **Kubernetes**: pull it from `ghcr.io` as it is.

### Verify an image

Each released image has provenance signed through Sigstore, which ties the digest to the workflow and the commit that built it, and an SBOM. With the [GitHub CLI](https://cli.github.com/), and logged in to `ghcr.io` if the command asks for it:

```sh
gh attestation verify oci://ghcr.io/mycroblog/my@sha256:... -R mycroblog/my \
  --signer-workflow mycroblog/my/.github/workflows/release.yml
docker buildx imagetools inspect ghcr.io/mycroblog/my@sha256:... --format '{{ json .SBOM }}'
```

The first command fails unless the image was built by the release workflow of this repository. For a `nightly` image, verify it with
`--signer-workflow mycroblog/my/.github/workflows/nightly.yml` instead. It prints the commit, which is the commit of the version's tag; the image's label `org.opencontainers.image.revision` names the same one.

## Get the binary

To run `my` without a container, each release attaches the binary of the image, for `linux/amd64` and `linux/arm64`,
as `my_<version>_linux_<arch>.tar.gz`. It is a single static binary with the web client inside; the archive also holds
`LICENSE`, the license notices in `licenses/`, and a README. There is no build for other operating systems.

```sh
curl -fsSLO https://github.com/mycroblog/my/releases/download/v0.1.0/my_v0.1.0_linux_amd64.tar.gz
tar xzf my_v0.1.0_linux_amd64.tar.gz my
./my version
```

Configure it as the image is configured ([configuration reference](../reference/configuration.md)), and follow
[Upgrading](database.md#upgrading) for each version: nothing applies the schema for you.

### Verify a binary

Each archive has provenance signed through Sigstore, as an image has, and the release lists the archives' SHA-256 in `SHA256SUMS`:

```sh
gh attestation verify my_v0.1.0_linux_amd64.tar.gz -R mycroblog/my \
  --signer-workflow mycroblog/my/.github/workflows/release.yml
sha256sum --ignore-missing -c SHA256SUMS
```

## Publish the source code (AGPL-3.0)

`my` is licensed under AGPL-3.0-only. Section 13 of the AGPL-3.0 requires anyone who runs the server and lets users interact with it over a network
to offer those users a way to get the corresponding source code of the program that is running. This applies to everyone who interacts with the server, not only to people with an account.

Point to where the source is published with the setting `source_url` (environment variable `MY_SOURCE_URL`; see the [configuration reference](../reference/configuration.md#source_url)).

| Value | Meaning |
| --- | --- |
| Not set | The default, `https://github.com/mycroblog/my`. Use it when you run `my` unmodified: a release's `GET /instance` then names the source of that version, `https://github.com/mycroblog/my/tree/v0.1.0`, and NodeInfo the repository |
| An `https:` URL | A place where the source can be read (the repository of a fork, the tag or archive of a particular version, and so on) |
| A `mailto:` URI | An email address to request the source from (for example `mailto:source@example.org`; `?subject=...` is allowed) |

Any other value (`http:`, `git@...`, a relative path, a URL with user information or a `#`, a `mailto:` without an address, and so on) makes `my config check` fail, and the server does not start.

The value appears in these places:

- `source_url` in the client API's `GET /instance`
- The "Source code" section of the web client's instance information page (`/about`) and a link on the landing page (`/`)
- `metadata.sourceCode` in NodeInfo (`/nodeinfo/2.1`). An `https:` URL is also published as `software.repository`
  (the NodeInfo 2.1 schema allows only an `http(s)` URL in `software.repository`, so a `mailto:` value appears only in `metadata.sourceCode`)

The image carries the license of `my` at `/usr/share/doc/my/LICENSE`, and the license notices of the third-party code and data in the binary in `/usr/share/doc/my/licenses/`:
`go-modules.md` for the Go modules, `npm-packages.md` and `npm-packages-sw.md` for the npm packages of the web client, and the licenses of its bundled data and fonts.
If you distribute the image or the binary, pass these files along with it.

### When you fork or modify `my`

If you run a modified `my` (you apply patches, build a fork, or swap dependencies), the default URL no longer points to the source of what is running.
Change `source_url` to where the source of the running version, with your modifications, can be found. Pointing to the commit, tag or archive that matches the running version, rather than the latest state of a repository, lets users reliably get the same source.
If you run an unmodified official release, keep the default.

### When you use `mailto:`

- Be ready to hand over the corresponding source code (including the scripts needed to build it) promptly when someone asks. Only naming an address, without being prepared to deliver, does not meet the obligation.
- Use an address that still works after you stop operating the server or the person in charge changes. A shared operations address is better than a personal inbox.
- Make sure spam filtering does not drop requests.
- Use an address you are happy to make public: anyone can see it on the information page, the landing page and in NodeInfo.

## Metrics

The setting `metrics_exporter` (default `none`) exports service metrics. Its related settings are in the [configuration reference](../reference/configuration.md).

| `metrics_exporter` | Path | Suited to |
| --- | --- | --- |
| `none` | Nothing is exported. Instrumentation costs almost nothing. The instance-wide values still go to one `metrics snapshot` log line every 15 minutes, and the adapters' and the pool's to the request and job lines | Google Cloud, where the platform's metrics and log-based metrics take its place ([Deploying on Google Cloud](deploy-google-cloud.md#monitoring-and-alerts)) |
| `prometheus` | `GET /metrics` on `metrics_listen` (default `127.0.0.1:9464`). It is a listener separate from the public `listen`, with no authentication, and runs for every `role` | Self-hosted (scraped by a Prometheus-compatible server or KEDA) |
| `otlp` | Sent to an OpenTelemetry Collector over OTLP/HTTP. The destination comes from the standard OTel environment variables such as `OTEL_EXPORTER_OTLP_ENDPOINT` | Setups where you can run a collector |
| `emf` | CloudWatch Embedded Metric Format JSON lines. Request and job metrics ride on the closing log lines above; the others are written to standard output, one line per label set, when a request or job finishes | AWS ([Deploying on AWS](deploy-aws.md#monitoring-and-alerts)) |

The metrics are listed below. In Prometheus, `.` in a name becomes `_` and a unit suffix (`_seconds`, and `_total` for a counter) is added.

| Metric | Kind | Labels |
| --- | --- | --- |
| `http.server.request.duration` | Histogram, seconds | `http.request.method`, `http.route` (the route pattern's path; `other` when none matches), `http.response.status_code`, `my.surface` (`client_api` / `streaming` (the client API's event streams) / `admin` / `activitypub` / `oauth` / `media` / `web` / `payments` / `voice` / `queue`) |
| `http.server.active_requests` | UpDownCounter | `my.surface` |
| `my.inbox.activities` | Counter | `activity.type` (a known Activity type, or `other`), `my.outcome` (`accepted` / `duplicate` / `rejected` / `ignored` / `error`), `my.inbox.rejection` (only with `rejected`: `signature` for a signature or integrity proof that is missing, invalid or does not verify, or whose key could not be fetched; `suspended` for a suspended domain; `federation_off`; `rate_limited`; `invalid` for an activity without a valid `id`, `type`, `actor` or `object`) |
| `my.relay.activities` | Counter | `my.outcome` (`admitted` / `over_limit` / `restricted` / `not_receiving`: whether an activity carried by a relay was ingested, and why it was dropped; see [Federation relays](relays.md)) |
| `my.move.activities` | Counter | `my.outcome` (`recorded` / `duplicate` / `not_own_actor` / `same_account` / `target_unavailable` / `alias_missing` / `target_moved` / `suspended` / `too_soon`: whether a received `Move` was recorded, and why it was dropped) |
| `my.follow_sync.repairs` | Counter | `my.outcome` (`ended` / `accepted` / `undone`: a follow repaired from the follower list of the followee's server, because the list lacks it, because it was still pending here, or because only that server had it) |
| `my.delivery.attempts` | Counter | `my.outcome` (`success` / `retry` / `gone` / `failed`; `gone` covers a 410 and deliveries skipped because the server is unavailable or suspended) |
| `my.delivery.duration` | Histogram, seconds | `my.outcome` |
| `my.ux.duration` | Histogram, seconds | `my.ux.metric` (`lcp` / `inp` / `long_frame` / `transition` / `press` / `call_rtt` / `call_jitter`), `my.ux.name` (the route, interaction kind, action, or call transport; [UX measurements](error-reporting.md#ux-measurements)) |
| `my.ux.call.packet_loss` | Histogram, percent | `my.ux.name` (the call transport) |
| `my.plugin.failures` | Counter | `my.plugin.kind` (a kind of [plugin](plugins.md)), `my.plugin.code` (the Connect code of the failure) |
| `my.plugin.slot_wait` | Histogram, seconds | `my.plugin.kind` (how long a call waited for its turn among the calls of that kind that run at once) |
| `my.hook.decisions` | Counter | `hook`, `mode`, `outcome` (the decisions a [decision hook](decision-hooks.md) recorded) |
| `my.hook.failures` | Counter | `hook`, `outcome` (`timeout`, `error`, `invalid`, or `breaker_open`) |
| `my.hook.duration` | Histogram | `hook` (seconds per call of the plugin) |
| `my.job.duration` | Histogram, seconds | `my.job.type` (a registered job type, or `other`), `my.outcome` (`success` / `retry` / `dead` / `postponed`: `postponed` is a run that did no work and uses none of the job's attempts, such as a link card fetch that waits for its host) |
| `my.job.wait` | Histogram, seconds | `my.job.type` |
| `my.link_card.host_pauses` | Counter | `http.response.status_code` (`429` / `503`). One per pause of the link card fetches from a host; see [Link previews](link-previews.md#limits-per-host) |
| `my.projection.drifts` | Counter | `my.projection` (a projection's name). One per scheduled verification that found the projection drifted; see [Checking and rebuilding projections](database.md#checking-and-rebuilding-projections) |
| `my.translation.requests` | Counter | `my.outcome` (`author` / `cache` / `provider` / `no_provider` / `limit` / `unsupported` / `failed`). One per request to translate a post that the viewer may see, or a report's post or comment that a moderator asks for: answered from the author's own words, from a kept translation, or by a provider, or refused because no provider may receive the post, a monthly limit is reached, no provider translates the language, or no provider returned a usable translation. |
| `my.translation.lock_waits` | Counter | None. One per request that waited for another request translating the same post into the same language, instead of asking a provider |
| `my.translation.characters` | Counter | `my.provider` (the ID of a translation provider). The characters of posts and report comments sent to the provider, without markers, including calls that fail. This is what the [monthly limits](instance-settings.md#admin-screens-and-the-client-api) count, and it can differ from what the provider bills |
| `my.timeline.delivery.lag` | Histogram, seconds | None (from the creation of a local post to its write into home timelines and the notification to streams) |
| `my.stream.connections` | UpDownCounter | `my.stream.kind` (`user`, `timeline` for the streams of the local and federated timelines, `voice` for the streams of the voice chat rooms) |
| `my.stream.signals` | Counter | `my.stream.kind` (`user` / `timeline`). One per signal that an open stream handled, whether or not it sent the client anything |
| `my.accounts.registered` | Counter | None |
| `my.statuses.created` | Counter | `my.visibility` |
| `my.billing.imports` | Counter | `my.billing.source` (`aws` / `gcp` / `plugin`), `my.outcome` (`success` / `failed`), `error.type` (only with `failed`: the kind of failure, as in [Importing cloud usage charges](billing-import.md)). Every attempt counts, including the retries and the failures that wait for the next daily import |
| `my.supporter.tip_checkouts` | Counter | `my.outcome` (`started` / `rate_limited` / `paid` / `expired`). One per start of a tip that got the provider's page, per start that the limits refused, and per tip that was paid or ended unpaid; see [tips](supporters.md#tips) for the alerts it serves |
| `my.voice.turn.credentials` | Counter | `my.voice.turn` (`coturn` / `cloudflare`), `my.outcome` (`issued` / `reused` / `failed`). One per TURN credential that a voice chat participant asked for when joining a room or renewing its connection: `reused` means Cloudflare credentials issued earlier for the same connection were returned again, and `failed` means Cloudflare could not be reached or refused, so the participant got an error and could not connect |
| `my.voice.sfu.rooms`, `my.voice.sfu.sessions` | Gauge | None (per media node of `voice = sfu`: the rooms with connections on the node and the sessions connected to it) |
| `my.voice.sfu.capacity.reserved`, `my.voice.sfu.capacity.connected` | Gauge | None (per media node: the sum of the maximums of the rooms placed on it, and the sessions connected to it, both against `voice_sfu_node_capacity`) |
| `my.voice.sfu.packets` | Counter | `my.outcome` (`forwarded`, one per participant an audio packet was sent to; or why a packet was dropped: `silent`, `not_allowed` for a participant who may not speak or is muted, `queue_full` for a participant whose connection could not keep up) |
| `my.voice.sfu.bytes` | Counter, bytes | None (the audio that the media node forwarded) |
| `my.voice.sfu.renegotiations`, `my.voice.sfu.ice_restarts`, `my.voice.sfu.migrations` | Counter | None (new offers after the first, because the speakers changed; ICE restarts that clients asked for after a network change; sessions that a stopping node sent to another node) |
| `my.voice.sfu.ticket_refusals` | Counter | `my.voice.sfu.reason` (`invalid` for an expired, used or unknown ticket, `other_node` for a ticket of another node) |
| `my.voice.sfu.client.rtt` | Histogram, seconds | None (the round-trip time to the participants, from their RTCP reports) |
| `my.voice.sfu.client.packet_loss` | Histogram, percent | None (the loss on the way to the participants, from their RTCP reports) |
| `my.voice.sfu.offer.wait` | Histogram, seconds | None (the time from a participant's join to the media node's first offer) |
| `my.errors.exported` | Counter | `my.outcome` (`success` / `dropped` / `failed`: one per error report for the service of `errors_exporter`. `dropped` means the report was not sent because 1,000 reports were already waiting or the service asked the server to slow down, and the server waits as long as the service asks before sending again; `failed` means the service could not be reached or refused the report. A report is sent once and never retried, and the reports still waiting 2 seconds into a shutdown are lost) |
| `my.queue.ready` | Gauge | `my.job.type` (the number of jobs in the database queue that a worker could run now) |
| `my.queue.blocked` | Gauge | `my.job.type` (the number of due jobs that wait for an earlier job of their ordering key; no alert reads it) |
| `my.queue.oldest_ready_age` | Gauge, seconds | `my.job.type` (how long the oldest job of each type that a worker could run now has waited; a type with no such job has no value) |
| `my.queue.dead` | Gauge | None |
| `my.instance.users`, `my.instance.statuses` | Gauge | None (the local user and post counts, as in NodeInfo) |
| `my.media.stored_bytes` | Gauge, bytes | `my.media.origin` (`local` / `remote_cache`) |
| `my.db.size` | Gauge, bytes | None (the size of the database: the relations of the current schema for PostgreSQL; the database file without its write-ahead log for SQLite) |
| `my.billing.import.failing` | Gauge | `my.billing.source` (1 when the newest import of the source failed, 0 otherwise) |
| `my.federation.instances` | Gauge | `my.federation.instance.state` (`available`: servers that deliveries still go to but that failed on at least one day since they last answered; `unavailable`: servers whose deliveries are paused) |
| `my.metrics.snapshot.age` | Gauge, seconds | `my.metrics.snapshot.part` (`queue` / `totals`) |
| `my.errors.reported` | Counter | `my.error.source` (`server` / `web`), `my.error.kind` (`panic` / `error`). One per [error report](#error-reports) |
| `my.tls.certificate.expiry` | Gauge, seconds | `host` (the time until the certificate that this process serves for one of its hosts expires, with `tls = acme` or `tls = files`; each process reports its own, so a process left with an old certificate shows. See [Commands and metrics](#commands-and-metrics)) |
| `my.tls.order.attempts` | Counter | `host`, `result` (`issued` / `failed`). One per order of a certificate from the ACME certificate authority, by the process that placed it, `my tls renew` and `my tls revoke` included |
| `my.tls.order.consecutive_failures` | Gauge | `host` (the orders since the host's current certificate that obtained none: the count that sets the wait before the next order) |
| `my.tls.rounds` | Counter | None. One per round of the certificate manager over its hosts with `tls = acme`; a count that stops growing means the manager stopped |

Health checks (`/healthz`, `/readyz`, `/health/live`, `/health/ready`) are not measured. No label contains a remote domain, account, URL or client IP.
`my.queue.*`, `my.instance.*`, `my.media.stored_bytes`, `my.db.size`, `my.federation.instances` and `my.billing.import.failing` are values for the whole instance: every process reports the same value from one snapshot kept in the key-value store.

### System metrics

Metrics about the process, the Go runtime and connections to resources are exported through the same `metrics_exporter`.
Container CPU, memory, instance count and ingress requests are left to the platform's metrics; these cover saturation inside the process that the platform cannot see.
Do not use them to trigger scaling; use them for alerts and for estimating the instance cap.

| Metric | Kind | Labels |
| --- | --- | --- |
| `go.memory.used`, `go.memory.limit`, `go.memory.gc.goal` | Gauge, bytes | Only `go.memory.used` has `go.memory.type` (`stack` / `other`). `go.memory.limit` appears only when `GOMEMLIMIT` is set |
| `go.memory.allocated`, `go.memory.allocations` | Counter | None |
| `go.goroutine.count`, `go.processor.limit`, `go.config.gogc` | Gauge | None |
| `go.schedule.duration`, `go.memory.gc.pause.duration` | Histogram, seconds | None (the wait from becoming runnable to running, and GC pauses) |
| `go.memory.gc.cycles` | Counter | None |
| `process.cpu.time` | Observable Counter, seconds (total since start) | `cpu.mode` (`user` / `system`) |
| `process.memory.usage` | Gauge, bytes | None (resident memory, RSS) |
| `process.unix.file_descriptor.count`, `my.process.file_descriptor.limit` | Gauge | None (open file descriptors and the limit) |
| `process.uptime` | Gauge, seconds | None |
| `db.client.connection.count` | Gauge | `db.client.connection.pool.name` (`postgres` / `sqlite`), `db.client.connection.state` (`idle` / `used`) |
| `db.client.connection.max` | Gauge | `db.client.connection.pool.name` |
| `db.client.connection.wait_time`, `my.db.client.connection.waits`, `db.client.connection.timeouts` | Observable Counter (total since start; seconds or count) | `db.client.connection.pool.name`. `timeouts` is PostgreSQL only |
| `my.adapter.operation.duration` | Histogram, seconds | `my.adapter` (`queue.db` / `kv.db` / `kv.memory` / `kv.valkey` / `stream.<stream>` / `blob.fs` / `blob.s3` / `blob.gcs`), `my.operation`, `my.outcome` (`success` / `error`). Bounds run up to 5 minutes |
| `my.adapter.operation.size` | Histogram, bytes | As `my.adapter.operation.duration`, for the blob `put` that succeeded and the `get` that found the blob: the blob's size. Divide the rate of `my_adapter_operation_duration_seconds_sum` by that of `my_adapter_operation_size_bytes_sum`, both with `my_operation="put",my_outcome="success"`, to read the seconds per byte of the blob store; a `get` measures only the time until the blob can be read |
| `my.adapter.connections` | UpDownCounter | `my.adapter` (`valkey` connections, and `stream.<stream>` subscribers) |
| `my.adapter.reconnects` | Counter | `my.adapter` |
| `http.client.request.duration` | Histogram, seconds | `my.http.purpose` (`json` / `html` / `image` / `video` / `human_check` / `web_push` / `webhook` / `client_metadata` / `login_provider` / `robots` / `domain_list` / `oembed`), `http.request.method`, `my.http.status_class` (`2xx` and so on), `error.type` (`forbidden_destination` is a refusal by the SSRF guard). A request lasts until its body is read to the end, fails, or is closed, so a large or slow body counts |
| `http.client.open_connections` | UpDownCounter | None |
| `my.readiness.failures` | Counter | None |
| `my.readiness.shared` | Counter | None. One per readiness request that took the result of a check already running instead of starting one |
| `my.http.origin_refused` | Counter | None. One per request refused because it did not come through the CDN ([`origin_secret`](cdn.md#refuse-requests-that-did-not-come-through-the-cdn)). Probes of the origin's address raise it slowly; a jump while the traffic stops means the CDN no longer sends the header. The maintenance mode measures nothing, so only its access log shows them |

- Go runtime metrics (`go.*`) are exported only by `prometheus` and `otlp`. With `emf`, a periodic snapshot job writes the process and connection-pool gauges and observable counters.
- Pool waits and CPU time are Observable Counters: the pool and the kernel keep totals since start, and they are read at collection time. In Prometheus they are `_total` counters (such as `process_cpu_time_seconds_total`), in OTLP they are monotonic sums, and you see their growth with PromQL `rate()`.
  `emf` has no total counters, so it writes the increase since the previous write (add them up with the CloudWatch Sum statistic).
- The remote media cache writes its copies to the blob store after the response, so the time of those `put`s is
  nobody's wait: a `blob.s3 put` that leads `my.adapter.operation.duration` costs bandwidth to the store and goroutines, and
  the time users wait is in `http.server.request.duration`.
- Queue `claim` is measured only when it takes a job or fails. A waiting worker's polling records nothing.
- `db.client.connection.pending_requests` is not exported: the pgx and `database/sql` statistics do not report how many are waiting, so the number and duration of waits stand in for it.
- Alert on the ratio of the sum of `go.memory.used` to `go.memory.limit`, and on the growth of `db.client.connection.wait_time` (the pool limit is being hit).

### Memory limit (`GOMEMLIMIT`)

`GOMEMLIMIT` is a Go runtime environment variable that the operator sets; the application does not choose it.
Without it, Go runs with its default (no limit), and the heap does not collect eagerly as it approaches the container's memory limit.
With a container memory limit, set it to about 90% of that limit (for example `GOMEMLIMIT=460MiB` for a 512 MiB container). The OpenTofu modules set it so for each service, from its size, and the Ansible role sets it from `my_gomemlimit`.
Do not set `GOMAXPROCS`: Go's default follows the container's CPU limit.

## Traces

The setting `traces_exporter` (default `none`) exports distributed traces. Its related settings are in the [configuration reference](../reference/configuration.md).

| Span | Name | Attributes |
| --- | --- | --- |
| HTTP request (server) | `<method> <http.route>` (`<method>` for a request that did not reach a route) | `http.request.method`, `http.route`, `http.response.status_code`, `my.surface`. A 5xx is a failure |
| Job execution (consumer) | The job type (`my.job.type`) | `my.job.type`, `my.job.attempt`, `my.outcome`. Each retry is a separate span |
| Transaction | `my.db.transaction` | `db.system.name`. Each retry is a separate span |
| Query (client) | The sqlc query name (such as `InsertJobs`; otherwise the first word of the SQL, such as `BEGIN`) | `db.system.name`, `db.operation.name` |
| Delivery (`my.delivery`) | `my.delivery` | `activity.type`, `my.outcome` |
| Small variant of a remote image (the media proxy's resize, within the request or the job that fetches the image ahead) | `my.media.preview` | `my.media.bytes`, `my.media.width`, `my.media.height` (the input's size and dimensions), `my.media.type` (such as `image/png`) |
| Outgoing HTTP (client) | `<method>` | `http.request.method`, `server.address` (the destination host name only), `http.response.status_code`. A 4xx or 5xx is a failure |
| Queue, key-value, stream and blob operation (client) | `<my.adapter> <my.operation>` (such as `blob.s3 put`) | `my.adapter`, `my.operation` |
| Plugin call (client) | The procedure (such as `my.media.v1.MediaService/Process`) | `my.plugin.kind`. A failure has its Connect code as `error.type` |
| Background work | `my.queue.poll` (`my.job.type` of the job it claimed), `my.queue.schedule`, `my.metrics.collect`, `my.stream.heartbeat`, `my.diagnostics.flush`, `my.readiness`, `my.instance.verify_domains`, `my.startup` (the preparation once the domains are verified) | The root of the queries of work that no request or job runs |

A failed span has `error.type` (a finite name such as `timeout`, or a status code). Attributes never contain account, post or job IDs, URLs, paths or queries, client IPs, User-Agent values, SQL text or error strings.
`server.address` leaves the host names of remote servers with the receiver, so you decide how long the receiver keeps them and who can view them. Health checks (except their readiness check, `my.readiness`) and the requests refused by `origin_secret` create no span.

- A job execution is not a child of the span that enqueued it (usually an HTTP request). It is the **root of a new trace** with a link to the enqueuing span. In a viewer, follow the link from the request's trace.
- An incoming `traceparent` becomes the parent only when the connecting peer is in `trusted_proxies` and, with [`origin_secret`](cdn.md#refuse-requests-that-did-not-come-through-the-cdn), the request carries the secret. Otherwise it is discarded and a new trace starts. `tracestate` is always discarded. Outgoing HTTP (federation, WebFinger, media, Web Push and so on) carries no `traceparent`.
- Sampling: a request is recorded if its trusted-proxy parent was recorded, or if the link target of a job was recorded; otherwise it is recorded at the ratio `traces_sample_ratio` (default 0.01). Lowering the ratio never leaves the jobs that continue a recorded request without their trace.

| Target | Settings | Path |
| --- | --- | --- |
| Default, small self-hosted | `traces_exporter = none` | No spans are exported. Follow `request_id` and `job_id` in the logs. If a trusted proxy supplies a `traceparent`, its `trace_id` and `span_id` are added to the logs |
| Self-hosted (Jaeger, Tempo, an OpenTelemetry Collector and so on) | `traces_exporter = otlp`, `traces_flush = batch` | Sent over OTLP/HTTP to the receiver at `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` (or `OTEL_EXPORTER_OTLP_ENDPOINT`, default `http://localhost:4318`). Authentication headers go in `OTEL_EXPORTER_OTLP_HEADERS`. To reliably keep errors and slow traces, use the Collector's tail sampling |
| Google Cloud | `traces_exporter = none`, or `otlp` with `traces_flush = unit` and `otlp_auth = google` | Cloud Trace shows the trace that Cloud Run records of each request, and with `otlp` the server's spans inside it, sent to `https://telemetry.googleapis.com` with the service account's token: [Deploying on Google Cloud](deploy-google-cloud.md#traces) |
| AWS | `traces_exporter = otlp`, to a collector in every task | X-Ray: [Traces to X-Ray](deploy-aws.md#traces-to-x-ray) |

## Profiles

The [system metrics](#system-metrics) say how much memory and CPU a process uses; a profile of the Go runtime says what uses it.
`pprof_listen` names the address of a listener that serves the profiles under `/debug/pprof/`, for every `role`. It is empty by default, which opens no listener.

```sh
MY_PPROF_LISTEN=127.0.0.1:6060 my serve

go tool pprof -sample_index=inuse_space http://127.0.0.1:6060/debug/pprof/heap   # what holds the heap now
go tool pprof -sample_index=alloc_space http://127.0.0.1:6060/debug/pprof/heap   # what has allocated since the start
go tool pprof 'http://127.0.0.1:6060/debug/pprof/profile?seconds=30'             # where the CPU goes, for 30 seconds
curl 'http://127.0.0.1:6060/debug/pprof/goroutine?debug=1'                       # every goroutine, by where it waits
go tool pprof 'http://127.0.0.1:6060/debug/pprof/mutex?seconds=30'               # where goroutines wait on locks, for 30 seconds
curl 'http://127.0.0.1:6060/debug/pprof/heap?debug=1' | grep '^# '               # the runtime's memory statistics
```

The listener has no authentication, a profile shows the internals of the process, and taking one costs CPU: keep it on loopback and reach it through a tunnel (`ssh -L 6060:127.0.0.1:6060 <host>`, `kubectl port-forward`), and unset it when you are done.
The heap profile covers the Go heap only. The resident memory of the process also holds the pages of the binary that were read, the stacks, and the runtime's own structures; the memory statistics give those.
The block and mutex profiles sample only while a request with `seconds` takes them, and are empty without it.

## Stop the server

On SIGTERM or SIGINT the server shuts down gracefully.

1. It stops accepting new connections and taking jobs.
2. It waits up to 25 seconds for in-flight requests and running jobs to finish.
3. After 25 seconds it cancels the context of the remaining requests and jobs and closes connections.
   It then gives a cancelled job up to 3 more seconds to record its result, and exits with code 1 (at most 28 seconds in all, within the default 30-second grace period of Kubernetes and ECS).
   A cancelled job is retried. A job that does not stop within those 3 seconds, or that is killed midway, is abandoned and picked up again by a worker when its lease expires, so it may run twice.

A process that runs a media node of `voice = sfu` (`role = sfu`, or `all`) first drains it: it stops taking rooms, moves
its rooms to other nodes and tells their clients to reconnect there, and waits up to 20 of the 25 seconds for them to
leave before it waits for the requests. Give it the same grace period of at least 30 seconds (Docker's default is 10:
set `stop_grace_period` or `docker stop -t 30`). See [Voice chat](voice.md#drain-a-node-for-a-deploy).

A panic in one of the server's background tasks starts the same shutdown, so that the server never keeps running in a broken state.
The `serve failed` log line names the task, and the process exits with code 1 for the platform or the process manager to restart it.

For work on the database, key-value store or queue, restart in maintenance mode (`MY_MAINTENANCE=true`) instead of stopping. See [Maintenance](maintenance.md).

### Restart without refusing connections

Between the old process and the new one, nothing listens, and connections are refused: for about a second, or longer while the old process waits
for its requests. systemd can hold the port instead, and a connection then waits until the new process takes it. Next to a `my.service`, add a socket of the same name:

```ini
# /etc/systemd/system/my.socket
[Socket]
ListenStream=127.0.0.1:8080
FreeBind=true

[Install]
WantedBy=sockets.target
```

A socket opens only while its service is stopped, so do this once:

```sh
sudo systemctl daemon-reload
sudo systemctl stop my
sudo systemctl enable --now my.socket
sudo systemctl start my
```

Give each address its `ListenStream`: that of `listen`, and with `tls` other than `off` that of `tls_http_listen` too (`443` and `80` by default). The server
finds the sockets by their ports, and stops with an error when a port is neither. There is nothing to set in `my`.

- Stop both units, with `sudo systemctl stop my.socket my`: while the socket is open, the next connection starts the service again.
- In the maintenance mode with `tls` other than `off`, the server listens on another port. Stop `my.socket` for that time.
- Open event streams still end and reconnect.

## The job queue and failed (dead) jobs

[Jobs](../reference/jobs.md) lists every job type: what it does, what starts it, how it retries, and what running it again does.

The admin jobs page (Administration → Jobs, `/admin/jobs`, permission `manage_jobs`) has three pages:

- **Queue state** (`/admin/jobs`): how many jobs failed, first, with a link to them; the count per state (queued, running, waiting to retry, failed), each leading to the jobs in that state; how long the oldest due job has waited; and a table of the counts per type and state with how long each type keeps a job waiting.
- **Job list** (`/admin/jobs/list`): the jobs that are not finished (queued, running, waiting to retry), or of one state, and of one type, a page at a time, with the type, the number of attempts, the time it is due or failed, the state, and the first line of the last error. Over the failed jobs, **Delete all failed jobs**, or **Delete all failed jobs of this type** when the list is filtered by a type, deletes them without running them, and asks first.
- **A job** (`/admin/jobs/<id>`, from the type in the list): **Run again** for a failed job, which asks first, since a run may repeat what the job did before it failed, and **Delete**, which deletes it without running it and asks first too; every fact of the job, its ID and keys each with a copy button; its last error and its payload, each with a copy button; a table of the unsuccessful attempts, newest first (result, end time, worker, and the error); and a link to the jobs of its type.

The admin API is `GET /api/v1/admin/queue`, `GET /api/v1/admin/jobs?state=&type=`, `GET /api/v1/admin/jobs/{id}`, `GET /api/v1/admin/jobs/{id}/attempts`, `POST /api/v1/admin/jobs/{id}/retry`, `DELETE /api/v1/admin/jobs/{id}` and `DELETE /api/v1/admin/jobs?state=dead&type=&failed_before=`.
The two `DELETE` requests remove failed jobs only, never a queued, running or retrying one. Clearing removes the jobs that failed before `failed_before` (the time of the request when omitted), up to 20,000 per request:
while the answer has `more: true`, send the request again with the `failed_before` of the answer, so that jobs that fail in the meantime stay.
A completed job is no longer in the queue, so its page is not found.

- Waiting, running and retry-waiting jobs can be listed only for the queues whose jobs the server holds: `queue = db`, `queue = cloudtasks` (the jobs are in the database too), and `queue = inline`. Failed jobs and the attempt history are in the application database for every queue, so they can always be listed.
- The attempt history keeps only unsuccessful attempts (retries and the attempt that finally failed). Follow a successful run through the structured `job` log line (which carries `job_id`).
  The history is removed by the hourly cleanup once `job_attempt_retention` (default 30 days; see the [setting](../reference/configuration.md#job_attempt_retention)) has passed since the attempt ended.
  The history holds no payload or handler log, and an error message is cut to its first 2,000 bytes. Job handlers keep email addresses, IP addresses, tokens and post bodies out of error messages.
  For a view limited to email job types, see [Sending email](email.md).

A job whose handler decided it failed for good, and a job that used up its retries, becomes a dead job in the database queue (`queue = db` and `queue = cloudtasks`).
`my job` lists, retries and deletes them. The "Failed" state of the jobs page and the admin API can also list, retry and delete them.

```sh
my job list                  # newest failures first: ID, type, run count, time of failure, last error (-limit sets the count, default 50)
my job retry <id> [<id>...]  # reset the attempt count and put the job back in the queue to run immediately
my job delete <id> [<id>...] # remove without running
my job cancel <id> [<id>...] # remove a queued or retrying job without running it
my job types                 # print every job type of this release
```

`my job cancel` takes the ID of a pending job from the jobs page; the jobs behind it in its ordering key then run. It refuses a job that a worker is running.

- If a job with the same idempotency key is already waiting, that job stands in for the retried one. Job handlers are idempotent, so putting the same job back any number of times is safe.
- An unknown ID is printed and the command exits with code 1; the other IDs are still processed. Exit code 2 means a usage error.
- A dead job that nobody retries or deletes is removed by the hourly cleanup once `dead_job_retention` (default 30 days; see the [setting](../reference/configuration.md#dead_job_retention)) has passed since the failure.
- Dead jobs of `queue = inline` live in the server process's memory, so `my job` cannot handle them (exit code 1).

### Splitting workers by job type

By default every worker runs every job type, in the order the jobs fell due, one job at a time per process (see [Running several jobs at once](#running-several-jobs-at-once)). A burst of deliveries then delays email and notifications, and any worker you add shares its time among all of them. With `queue = db` you can give some types their own workers:

- [`worker_job_types`](../reference/configuration.md#worker_job_types): this process runs only these types.
- [`worker_job_types_except`](../reference/configuration.md#worker_job_types_except): this process runs every type but these.

Each is a comma-separated list of [job types](../reference/jobs.md) (`my job types` prints them; `my config check` refuses a name that matches none), written as a name (`federation.deliver`) or a prefix (`federation.*`). Set them per process, for example with `MY_WORKER_JOB_TYPES`. You cannot set both on one process. A name or prefix that matches no job type stops the start, which also catches a type that a release renamed, or a type that exists only with a setting you have not set. They do not work with `role = web`, or with `queue = cloudtasks` or `inline`, where the start fails too: there a signal names the job to run, so a process cannot choose its jobs.

At the start, a process with one of the settings logs the types it skips. It cannot see the settings of the other processes, so **make sure that some process runs every type**, or those jobs wait forever. Periodic cleanup and email are job types too. Every process still starts the periodic jobs; which process runs them depends on these settings.

Decide what to split from the metrics, not from the type names. `my.job.wait` (Prometheus: `my_job_wait_seconds`) shows how long jobs waited by type before they started:

```promql
histogram_quantile(0.95, sum by (my_job_type, le) (rate(my_job_wait_seconds_bucket[15m])))
```

`sum by (my_job_type) (rate(my_job_duration_seconds_sum[1h]))` shows the worker time each type uses, which is also about how many processes it needs. A type that uses most of the time and makes the others wait is the one to move.

Four common layouts, with the number of processes of your choosing:

| Layout | Processes |
| --- | --- |
| Keep deliveries from delaying the rest | `worker_job_types = federation.fanout,federation.deliver` for the deliveries, and `worker_job_types_except = federation.fanout,federation.deliver` for everything else. Add processes to the first group during a burst. |
| Keep a search backend from delaying the rest | `worker_job_types = search.*` for the search jobs, and `worker_job_types_except = search.*` for everything else ([Keeping search from delaying other jobs](search.md#keeping-search-from-delaying-other-jobs)). |
| Keep slow remote images from delaying the rest | `worker_job_types = media.probe_remote_image,media.prefetch_remote_image` for the images, and `worker_job_types_except = media.probe_remote_image,media.prefetch_remote_image` for everything else. A process that runs one job at a time waits for a server that does not answer: up to 10 seconds in `media.prefetch_remote_image`, and up to 30 seconds in `media.probe_remote_image`. With a `media_video` plugin that makes posters, add `media.make_remote_poster` to both lists: each run downloads a whole video and waits for the plugin. |
| Keep email and notifications quick | `worker_job_types = identity.verification_email,identity.password_reset_email,identity.password_notice_email,identity.closure_email,identity.deactivation_email,notification.email,notification.moderator_email,notification.supporter_email,notification.push,notification.post_subscribers,instance.notify_announcement,voice.notify_started` for these, and a worker without a setting for everything, which also helps with these types when it is free. Leave out the types of settings you have not set, or the start stops: `notification.push` needs `vapid_private_key`, and `notification.email`, `notification.moderator_email`, and `notification.supporter_email` need `mail`. See [Jobs that depend on settings](../reference/jobs.md#jobs-that-depend-on-settings). |

A prefix such as `identity.*` is the code module that owns the types, not a kind of work. `identity.*` also takes data exports, imports, and expiry jobs, and it misses `instance.notify_announcement` and `voice.notify_started`, so a layout for one kind of work names each type.

Keep these together, on workers with the same setting. Jobs of one ordering key run in order whatever their type, so if nothing runs the earlier job, the later one waits too, and if the group of the earlier job is backed up, the later job waits for it:

| Types | What they keep in order |
| --- | --- |
| `federation.fanout`, `federation.deliver` | The deliveries of a like and its undo |
| `supporters.sync`, `supporters.command` | The changes of one subscription |
| `media.probe_remote_image`, `media.prefetch_remote_image` | The fetches of one remote image, so that the second uses the copy of the first |

When you upgrade:

- A process with `worker_job_types` does not run the types a new version adds. Check the release notes and the skipped types in the log. A process with `worker_job_types_except` runs them, which makes it the safer place for everything else.
- A renamed type stops the start, so read the release notes first.

To roll a split out, start the new workers first, then add the setting to the old ones. To roll it back, remove the setting from one group before you stop the other. Jobs stay in the queue, so nothing is lost, and a type that is run by nobody for a while only waits.

**Detecting a type that nothing runs.** The jobs of such a type wait, so `my.queue.oldest_ready_age` grows for that type, and the alerts `MyQueueBacklog` and `MyQueueStalled` fire on the type that waits longest. To see which one, or to alert per type:

```promql
max by (my_job_type) (my_queue_oldest_ready_age_seconds) > 1800
```

The admin jobs page shows the same wait per type. A worker with one of the settings also leaves alone a job whose type has no handler at all (it counts under `other` in the metric), so with no worker without a setting, such a job waits instead of becoming a dead job.

### Running several jobs at once

[`worker_job_concurrency`](../reference/configuration.md#worker_job_concurrency) sets how many jobs a process runs at once, from 1 to 128. It works with `queue = db`; with Cloud Tasks the platform decides it. The default is one job at a time, and a setting of 1 behaves the same.

Raise it for jobs that spend their time waiting on other servers, such as `federation.deliver`. Those use little memory and few database connections per job, so one process does the work of many: in a local test where a job only waited 200 ms for a response, one process with 32 slots matched 32 processes with one slot each, using a small part of the memory. Those jobs did nothing else, so measure your own instance. Pair it with `worker_job_types`, and give each kind of job a process with its own number.

Keep these limits in mind:

- **Database connections**: a job needs a connection to be claimed, for its own work, and to record its result. The setting must be below the pool maximum, or the server does not start. The maximum is `pool_max_conns` in `database_url`, by default the greater of 4 and the CPU count, so one vCPU allows 3 until you raise it. Check that your database or connection pooler accepts the connections of all your processes.
- **SQLite**: it writes one transaction at a time, and in a local test it ran slower at 128 than at 32.
- **CPU-heavy jobs**: slots share one process's CPU and memory. `media.process` waits for its turn at a limit of half the CPUs by default, and the wait counts against the job's 5-minute lease, so a process full of `media.process` can run past the lease and start over. Give such jobs a process with few slots.
- **One server at a time**: a process makes at most 8 connections to any one host, so one process delivers to a single server no faster than 8 connections allow, however many slots it has. Where most deliveries go to a few large servers, more processes help where more slots do not.
- **A stuck server holds slots**: slots waiting on a slow server are not free for other jobs, so keep deliveries apart from email and notifications.
- **Deploys use attempts**: when the server stops, jobs still running after `ShutdownTimeout` (25 seconds by default) are cancelled, and each cancelled job uses one attempt. The more slots run slow jobs, the more attempts each deploy uses. A cancelled job whose result is not recorded in time waits for its lease to expire before it runs again.
- **A crash takes every slot with it**: if the process runs out of memory, all its jobs wait for their leases to expire.

To decide whether to raise it, read `my.job.wait` per `my.job.type`: if jobs of a type wait for long while `my.job.duration` is mostly time spent waiting on other servers and CPU and memory stay low, more slots should help. If waits stay high after raising it, look at database connections and the host limit above before raising it again.

While no job is due, one slot polls and the others wait, so an idle process costs the database what a one-job process costs.

### Waiting for a database connection

With `database = postgres`, every statement and transaction first waits for a free connection of the process's pool.
[`database_acquire_timeout`](../reference/configuration.md#database_acquire_timeout) (default `60s`) bounds that wait, and nothing else: a long query or
transaction that already has its connection runs on, however long it takes. `0` waits without a limit. SQLite has no limit on connections to wait for, so setting it there fails at startup.

When the wait runs out:

- A request is answered `503 Service Unavailable` with `Retry-After: 5`.
- A job runs again 30 seconds later and uses no attempt, so a busy database never turns a job into a dead job.
- The `db.client.connection.timeouts` metric counts it, and the [`MyDBPoolWaiting`](alerts.md#mydbpoolwaiting) alert fires.

The default is the server's 60-second write timeout: a request that waited longer could not send its answer anyway, so the default fails no request that could still have succeeded.
Choose a value from how your instance runs:

- **Lower it** to shed load quickly: clients retry after `Retry-After` instead of holding their requests open. Keep it longer than your slowest normal transactions, or a short burst starts answering `503`.
- **Size the pool first.** A process needs about as many connections as it runs work at once. `pool_max_conns` in `database_url` defaults to the larger of 4 and the CPU count, and all processes together must stay under the database's connection limit.
  - With [`worker_job_concurrency`](#running-several-jobs-at-once), slots wait for connections too, and the setting must stay below the pool maximum.
  - On Google Cloud, an instance takes many requests at once: [An external PostgreSQL](deploy-google-cloud.md#an-external-postgresql) sizes its pool.
- **Frequent `503`s or `db.client.connection.timeouts`** mean the pool is too small or queries got slower; a longer timeout only hides that. Follow [`MyDBPoolSaturated`](alerts.md#mydbpoolsaturated).

### Cloud Tasks

[Deploying on Google Cloud](deploy-google-cloud.md) sets up everything below with OpenTofu modules.

With `queue = cloudtasks` the jobs stay in the database (`database = postgres`), and Google Cloud Tasks only wakes the server up for each of them:

- For every job it stores, retries, or puts back, the server creates a task in `queue_cloudtasks_queue` once the transaction commits. The task calls
  `POST {queue_cloudtasks_url}/_internal/jobs` at the time the job is due, with the job's ID as its body and an OIDC ID token of
  `queue_cloudtasks_service_account`. A job due more than 30 days ahead is signaled at 30 days, and again when that task arrives.
- The process that receives the task runs the job and answers `204` once its result is recorded, also when the job already ran or is not due.
  A job that fails is retried by the server at its next attempt time, not by Cloud Tasks. Cloud Tasks retries a task only when the
  answer is `5xx` (the database could not be reached) or `401` (a token that the server refused), so its `retryConfig` needs no tuning.
- No process polls the table and no process runs the periodic jobs by itself. A Cloud Scheduler job calls
  `POST {queue_cloudtasks_url}/_internal/tick`, every minute (`* * * * *`) by default, with an OIDC token of the same service account (and the audience of
  `queue_cloudtasks_audience`, when set). Each tick enqueues the periodic jobs whose period came, once for the whole instance (the periods are claimed in the KV,
  so `kv` must be `db` or `valkey`), and signals again the jobs that have been due for over 2 minutes without running, which recovers a lost signal.
- `/_internal/jobs` and `/_internal/tick` are served by the processes with `role = all` or `worker`, and accept only a token signed by Google for
  `queue_cloudtasks_service_account` with a verified email, whose only audience is `queue_cloudtasks_audience` or, by default, the URL called. Any other request is a `401`.
- A delivery runs one job, for at most the 5-minute lease. Keep `queue_cloudtasks_dispatch_deadline` (default 10 minutes) and the request timeout of
  the Cloud Run service longer than that.
- The server's own service account needs `roles/cloudtasks.enqueuer` on the queue and `roles/iam.serviceAccountUser` on `queue_cloudtasks_service_account`.
  It authenticates with Application Default Credentials.

### How late periodic jobs run

A periodic job runs up to one period of its trigger after its time, plus the time the platform takes to start it. This is what
decides how late the reminders and start notifications of events arrive and their voice chat rooms open, since `gathering.queue_due` starts them: a reminder is
late by up to the interval in the table. The values are what the scheduler code and each platform's trigger give; they were
not measured on a running server.

| Platform | What starts the periodic jobs | Expected delay of an event reminder or start |
| --- | --- | --- |
| Self-hosting and [Docker Compose](deploy-docker-compose.md) (`queue = db`) | The scheduler in each process with `role = all` or `worker` checks once a minute, from when the process started, and queues each job once per period for the whole server | Up to 1 minute, plus about a second for a worker to pick the job up |
| [AWS](deploy-aws.md) (`queue = db`) | The same scheduler, in every task | Up to 1 minute, plus about a second |
| [Google Cloud](deploy-google-cloud.md) (`queue = cloudtasks`) | Cloud Scheduler calls `/_internal/tick` on `queue.tick_schedule`, every minute by default; Cloud Tasks then wakes the server for each job | Up to 1 minute, plus the start of an instance when none is running (a cold start, usually a few seconds). With a longer `tick_schedule`, up to that interval ([Where care reduces it](deploy-google-cloud.md#where-care-reduces-it)) |

A reminder that would arrive after its event started is not sent, and neither is a start notification after the event ended.
So with a tick longer than 5 minutes, the shortest reminders can be lost.

### Routing job types to their own queues

With `queue = cloudtasks`, a worker cannot choose the jobs it runs: `worker_job_types` works only with `queue = db`, because the platform decides who receives a signal.
To give some job types their own capacity, send their signals to their own queue, and set the capacity of that queue on the platform.
Nothing changes unless you set a route.

[`queue_cloudtasks_routes`](../reference/configuration.md#queue_cloudtasks_routes): `federation.*=projects/p/locations/l/queues/my-federation@https://federation-worker.example.com,notification.email=projects/p/locations/l/queues/my-mail`.
A route without `@` and a URL calls `queue_cloudtasks_url`.

The left side is a job type from the [job reference](../reference/jobs.md) or a prefix. A name wins over a prefix, and a longer prefix over a shorter one.
Types that match no route, including those a later release adds, use the default queue (`queue_cloudtasks_queue`), so they keep running.
`my config check` checks the form of the routes; a left side that matches no job type stops `my serve` at startup.

**Give every process the same routes, `role = web` included.** A signal is sent by the process that stores the job: a web process for most of what users do, such as the
first job of a post, and a worker for the jobs that a job stores, retries, the next job of an ordering key, and the sweep of lost signals.
On Google Cloud, `workers` gives each worker its own queue and service, and every service the same routes and permissions:
[Splitting jobs into workers](deploy-opentofu.md#splitting-jobs-into-workers).

A process with other routes raises no error and loses no job: its signals go to another queue, and the jobs run there, outside the capacity you set.
`my.queue.oldest_ready_age` does not show this, because those jobs do not wait. To compare the processes, each logs at startup a line with its `routes` and their `routes_hash`:
the hash has to be the same everywhere. To see where signals go, read the platform's own metrics of each queue.

**Permissions.** The credentials of every process need to send to every queue of the routes: `roles/cloudtasks.enqueuer`.
A send that fails is logged and not tried on another queue, so that a type you limit does not overflow to the others. Those jobs start late, once the sweep sends their signals again after 2 minutes.

**Capacity.** Any receiver runs any job, so you choose how far to separate them:

| Platform | One receiver | Separate receivers |
| --- | --- | --- |
| Google Cloud | One service. Each queue has its own `maxConcurrentDispatches` and `maxDispatchesPerSecond`; the service's instance limit is shared | A service per queue, named by the URL in the route, each with its own instance limit and concurrency. Each sets `queue_cloudtasks_url` to its own URL |

A queue needs the same setup as the default one: the role on the queue.
Only the default queue needs the tick.

**What a queue adds.** Each queue is one more thing to create, watch, and pay for, and how much that matters depends on the size of your instance.
Split what you have seen waiting in `my.job.wait`, not everything.

**The sweep.** Every minute the sweep looks for jobs that have been due for over 2 minutes without running, up to 500 per route and 500 for the default queue, and signals them again.
So a queue that cannot keep up gets up to 500 duplicate signals a minute. They do not run a job twice, but they are messages you pay for, and they stop once the backlog clears.

**Ordering keys** still hold: the database decides what may run. Jobs of one key may be on different queues, but a stalled queue also delays the later jobs of its keys.

**Adding, moving and removing a queue.**

1. Create the queue and its receiver, and give every process permission to send to it.
2. Change the routes on every process. While they differ, signals go to either queue and the jobs run in both places.
3. To remove a queue, take it out of the routes everywhere first, and wait until it is empty before deleting it. A signal in a deleted queue is lost, not its job: the sweep signals the job again once it has been due for 2 minutes.
   A Cloud Tasks task can hold a signal for a job up to 30 days ahead, so a job due later than the wait is simply signaled by the sweep when its time comes.

## Health checks

| Path | Kind | When it returns 200 |
| --- | --- | --- |
| `GET /healthz`, `GET /health/live` | liveness | The process can answer HTTP. It does not look at dependencies such as the database (so a slow database does not restart the process) |
| `GET /readyz`, `GET /health/ready` | readiness | The database is reachable and the schema is applied |
| `GET /api/v1/instance/health` | Uptime monitoring, status pages and clients (served by the `web` role) | The same as readiness. The result is cached in the process for 60 seconds |

- Cloud Run reserves some paths that end in `z`, `/healthz` among them, and answers them itself with a `404`; behind it, call `/health/live` and `/health/ready`, which answer the same.
- A 200 from any of them has the body `{"status":"ok"}`.
- `/readyz` checks the database on every request, and concurrent requests share one check.
- `/api/v1/instance/health` returns 200 and `{"status":"ok","checked_at":"<RFC 3339>"}` when healthy, and 503 and `{"status":"unavailable","checked_at":...}` on failure (`Cache-Control: no-store`).
  Each process touches the database at most once a minute however often it is monitored or requested, and it looks at neither the access token nor the rate limit. Point uptime monitors at this endpoint, not at the probe (`/readyz` or `/health/ready`).
  For per-service setup, monitoring interval and cost, and how maintenance is treated, see the [uptime monitoring guide](monitoring.md).
- All three log at the Debug level in the access log and create no request span; a readiness check is a `my.readiness` span.
- When readiness is not met, the response is 503 with an RFC 9457 `application/problem+json` body.
  Its `title` is translated according to `Accept-Language` and contains no internal detail. The cause (a connection error, or the names of missing tables) goes to the log.
- One readiness check is cut off after 3 seconds.
- Readiness also requires that the database holds the configured `host` and `account_domain`, or that the process could record them.
- **Schema applied** means every table that the database's schema files (`schema/<NN>-<module>/<dialect>.sql`) declare with `CREATE TABLE` exists
  (SQLite is checked through `sqlite_schema`, PostgreSQL through the connection's `current_schema()`). `my schema apply` applies the whole schema, so a missing table means the schema is not applied or is older than the binary.
  Column and index differences are not checked; `my schema apply -dry-run` prints what would change.

## Requests that bypass the CDN

When the server is behind a CDN and its own address stays public, set `origin_secret` and `origin_secret_header` so that it refuses what did not come through the CDN. The health checks stay reachable. See [Refuse requests that did not come through the CDN](cdn.md#refuse-requests-that-did-not-come-through-the-cdn).

## Security headers

Every response carries `Strict-Transport-Security`, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`, `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy: same-site` and `X-Frame-Options`,
and, for responses that are not documents, `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'; base-uri 'none'`.
A handler overrides these for responses that need other values, such as ActivityPub JSON and public media.
`Permissions-Policy` denies the camera, geolocation, payment and USB. It denies the microphone too, except while the voice chat is on (`voice` is not `off`):
then it allows the microphone for pages of the server's own origin only (`microphone=(self)`), so that browsers can speak in a call.
The web client's HTML gets a document CSP that does not use a nonce (`script-src 'self'` and so on).
It requires Trusted Types (`require-trusted-types-for 'script'`) and limits the policies that can be created to the client's two (`trusted-types my-server-sanitized-html my-service-worker`).

## Web client

A process whose `role` is `web` or `all` serves the web client embedded in the binary.

| Path | Content | `Cache-Control` |
| --- | --- | --- |
| Any `GET` that no other route matches (`/`, `/@alice`, `/@alice/status/{id}`, `/settings` and so on) | The SPA's HTML shell. The instance settings are passed in `<script type="application/json" id="config">` | `public, max-age=60, stale-while-revalidate=300`, ETag |
| `GET /assets/*` | Build files with hashed names | `public, max-age=31536000, immutable`, ETag |
| `GET /manifest.webmanifest` | The web app manifest built from the instance settings | `public, max-age=60, stale-while-revalidate=300`, ETag |
| `GET /sw.js`, `/icon.svg` and other files directly under the build | Served as they are | `no-cache`, ETag |
| `GET /licenses/*` | The licenses of what the build bundles (npm package notices, and `LICENSE-Unicode.txt` and `OFL.txt` for bundled non-npm data). Served as `text/plain; charset=utf-8` whatever the extension | `no-cache`, ETag |
| `GET /robots.txt`, `/.well-known/tdmrep.json`, `/.well-known/security.txt` | Built from the instance settings (see [Search engines and AI crawlers](crawlers.md)) | `public, max-age=3600`, ETag |

- Paths under `/api`, `/oauth`, `/auth`, `/.well-known`, `/nodeinfo`, `/ap`, `/media`, `/uploads`, `/theme` (the server theme's stylesheet) and `/licenses`, and `/robots.txt`, never return the shell; if no other route matches they return a 404 problem.
- The shell is served after ActivityPub content negotiation. Requesting a shell path with an ActivityPub `Accept` returns 404 (post pages redirect, as described below).
  The shell always carries `Vary: Accept`. When you put a CDN in front, include the kind of `Accept` (ActivityPub or HTML) in the cache key, or exclude the shell, `/ap/*` and `/@*` from caching.
  Serve only `/assets/*` from the CDN.
- The build's text files (scripts, stylesheets, SVG images, license notices) are embedded compressed only. A request that accepts Brotli gets them with `Content-Encoding: br`, one that accepts gzip with `Content-Encoding: gzip`, and any other request gets them decompressed, always with `Vary: Accept-Encoding` and an ETag for each encoding.
  A proxy in front needs no compression of its own for them, and a CDN must keep `Vary: Accept-Encoding` (or the encoding) in its cache key for `/assets/*`.
- The shell and the sign-in screens carry `Link` headers that name the stylesheets and the entry script the page loads first, from which a CDN such as Cloudflare (its Early Hints feature) can make early hints of its own.
  With [`web_early_hints`](../reference/configuration.md#web_early_hints) = `true`, the server also sends them first in a `103 Early Hints` response, so that the browser fetches the files while the server prepares the page. It is off by default, since a proxy that cannot pass a 103 on may fail the request:
  - A Google Cloud external Application Load Balancer answers 502 or 503 (`backend_interim_response_not_supported`): leave it off behind one, as the Cloud Run deployment does.
  - nginx passes it on from 1.29.0, with `early_hints` set.
  - Caddy's `reverse_proxy` passes it on; an `encode` directive drops it in releases before 2.8.
  - Browsers use a 103 only for a page they navigate to, and Chrome and Edge only over HTTP/2 and HTTP/3.
- A binary built without the web client (a plain `go build`, without building the client first) logs a warning at start-up and serves a shell without scripts.

## Federation endpoints

A process whose `role` is `web` or `all` answers these endpoints, which other Fediverse servers use to find and display your accounts.

| Path | Content |
| --- | --- |
| `GET /.well-known/webfinger` | WebFinger (RFC 7033). `resource` is `acct:alice@{account_domain}` (`acct:alice@{host}` also works), an Actor `id`, or the `/@alice` URL. `subject` is always the handle on the `account_domain` side |
| `GET /.well-known/host-meta`, `/.well-known/host-meta.json` | The WebFinger URI template (XRD / JRD) |
| `GET /.well-known/nodeinfo`, `GET /nodeinfo/2.1` | NodeInfo 2.1. `metadata.sourceCode` is the setting `source_url`, and `software.repository` is set too for an `https:` URL (see [Publish the source code](#publish-the-source-code-agpl-30)) |
| `GET /ap/actors/{uuid}` | The Actor (`publicKey` is the RSA `#main-key`). A request that prefers HTML gets a 303 to `/@{username}` |
| `GET /ap/actors/{uuid}/{outbox,followers,following,featured,featured-tags}` | Collections |
| `POST /ap/actors/{uuid}/inbox`, `POST /ap/inbox` | The inbox of each local actor and the shared inbox. Requests must be HTTP-signed |
| `GET /@{username}` | A 302 to the Actor's `id` for an ActivityPub `Accept`; otherwise the web client's HTML (see below) |
| `GET /@{username}/status/{uuid}` | For an ActivityPub `Accept`, a 302 to the `id` (`/ap/objects/{uuid}`) of the post if a signed-out visitor can see it, and 404 if not. Otherwise the web client's HTML |

- The instance Actor's handle is `{account_domain}@{account_domain}` (the same form as Mastodon).
- An account that does not exist or cannot be shown (suspended, deactivated, deleted, or remote) always gets the same 404 (`Cache-Control: no-store`).
- Anonymous responses carry `Cache-Control: public, max-age=60`. Responses that vary by `Accept` carry `Vary: Accept`.
  For a CDN that cannot handle `Vary: Accept`, exclude `/ap/*` and `/@*` from caching.

### Separate handle and delivery domains

When `account_domain` differs from `host`, requests to `/.well-known/webfinger`, `/.well-known/host-meta` and `/.well-known/nodeinfo` on the `account_domain` side are redirected to `host` with a 301 (with `Access-Control-Allow-Origin: *`).
If you route requests for `account_domain` to this server, the server returns that redirect itself.
If another server or reverse proxy answers instead, redirect to `https://{host}` keeping the path and query string.
