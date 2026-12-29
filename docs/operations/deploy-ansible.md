# Deploying on a VPS with Ansible

How to run `my` on a virtual private server without containers: an Ansible playbook installs the binary of a release
([Get the binary](running.md#get-the-binary)) as a systemd service. The defaults are the smallest setup: one process
(`role = all`) on a SQLite file, media files in a directory, and HTTPS served by the server itself with a certificate
from Let's Encrypt ([Serving HTTPS from the server](running.md#serving-https-from-the-server)).

You need:

- **The host**: Debian 13, or Ubuntu 24.04 or 26.04, on `amd64` or `arm64`, that you reach over SSH as a user who can `sudo`.
- **The control machine**: `ansible-core` 2.15 or later. The playbook uses its built-in modules only.
- **A domain** whose DNS points at the host, with ports 80 and 443 open to the internet.

## Start the server

The playbook is in [`deploy/ansible`](../../deploy/ansible/site.yml) of the source. Take it from the tag of the release
you run:

```sh
git clone --depth 1 --branch v0.1.0 https://github.com/mycroblog/my.git
cd my/deploy/ansible
cp inventory.example.yml inventory.yml
# Set the host, my_version and my_host in inventory.yml, then the key encryption key:
ansible-vault encrypt_string "$(openssl rand -base64 32)" --name my_kek   # paste the output into inventory.yml
ansible-playbook site.yml --ask-vault-pass
```

A run:

1. Downloads `my_<version>_linux_<arch>.tar.gz` of `my_version` and checks it against the release's `SHA256SUMS`. An
   archive that does not match stops the run before anything is installed.
2. Unpacks it into a directory of its own under `/opt/my/releases`, next to the releases installed before.
3. Writes the configuration, and runs `my config check` with the new binary. A problem stops the run with its output,
   and the server keeps running as it was.
4. When the release is not the one that runs, runs its `my upgrade`, which applies the schema and the data upgrade
   steps, then points `/opt/my/current` at it. On the first run this initializes the database; on an installed instance
   it is an [upgrade](#upgrade).
5. Restarts the service if anything changed, and waits until `/readyz` answers `200`.

A second run with the same variables changes nothing. The first certificate usually comes within a minute of the first
start; until it does, the run keeps asking `/readyz`, for 5 minutes by default.

Keep the key encryption key apart from the database backups as well as in the vault: a restored database needs it
([Managing the key](key-management.md)).

## Variables

`my_version`, `my_host`, and `my_kek` are required; the run stops at once without them.

| Variable | Default | What it is |
| --- | --- | --- |
| `my_version` | none | The release to run, such as `v0.1.0`. There is no `latest`: each upgrade is a change of this variable |
| `my_host` | none | The setting [`host`](../reference/configuration.md#host), the domain of the instance |
| `my_kek` | none | The key encryption key, [`kek`](../reference/configuration.md#kek). Keep it in Ansible Vault |
| `my_config` | `{}` | Settings of the [configuration reference](../reference/configuration.md) other than secrets, by their keys, such as `tls_acme_agree_terms: true`. They override the playbook's own |
| `my_secrets` | `{}` | Secret settings by their keys, such as `mail_smtp_password` or `vapid_private_key`. Each goes to a file that only the service's user reads, named by `MY_<KEY>_FILE`. Keep them in Ansible Vault |
| `my_caddy` | `false` | `true` puts Caddy in front of the server ([Caddy](#caddy)) |
| `my_caddy_media` | `true` | With `my_caddy`: serve `/media/` on the host of `media_origin` too, when it is not `my_host` ([Caddy](#caddy)). `false` leaves that host to something else |
| `my_garage` | `false` | `true` keeps the media in a bucket of Garage on the host ([Garage](#garage)) |
| `my_garage_rpc_secret`, `my_garage_secret_key` | none | With `my_garage`: 64 hexadecimal digits each (`openssl rand -hex 32`). Keep them in Ansible Vault |
| `my_garage_admin_token` | none | With `my_garage`: the token of Garage's admin API (`openssl rand -base64 32`). Keep it in Ansible Vault |
| `my_garage_key_id` | none | With `my_garage`: the server's access key ID (`echo "GK$(openssl rand -hex 12)"`) |
| `my_garage_bucket` | `my-media` | The bucket of the media |
| `my_garage_version`, `my_garage_sha256` | `v2.6.0` and its checksums | The release of Garage, and the SHA-256 of its binary for `amd64` and `arm64` |
| `my_garage_dir` | `/var/lib/garage` | The metadata and the data of Garage |
| `my_valkey` | `false` | `true` runs `kv` and `stream` on Valkey on the host ([Valkey and Meilisearch](#valkey-and-meilisearch)) |
| `my_valkey_maxmemory`, `my_valkey_maxmemory_policy` | `256mb` and `noeviction` | With `my_valkey`: Valkey's `maxmemory`, `0` for no bound, and `maxmemory-policy` ([Valkey and Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch` | `false` | `true` runs full-text search on Meilisearch on the host ([Valkey and Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch_master_key` | none | With `my_meilisearch`: the master key, at least 16 bytes (`openssl rand -base64 32`). Keep it in Ansible Vault |
| `my_meilisearch_version`, `my_meilisearch_sha256` | `v1.60.2` and its checksums | The release of Meilisearch, and the SHA-256 of its binary for `amd64` and `arm64` |
| `my_meilisearch_dir` | `/var/lib/meilisearch` | The database of Meilisearch |
| `my_plugins` | `{}` | The official plugins to install, each with the environment variables of its `/etc/default` file ([Plugins](#plugins)) |
| `my_sfu` | `false` | `true` runs voice chat with the server's own media node ([Voice chat](#voice-chat)). Needs `my_postgres` and `my_caddy` |
| `my_sfu_public_ip` | the address of the default route | The public address of the host, which the media node gives the browsers |
| `my_prometheus` | `false` | `true` installs Prometheus with the alert rules ([Monitoring](#monitoring)) |
| `my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter` | `false` | `true` installs the exporter of the host, of PostgreSQL, or of Valkey, with its alert rules and dashboard. Each needs `my_prometheus`, and the last two `my_postgres` or `my_valkey` ([Monitoring](#monitoring)) |
| `my_postgres_exporter_version`, `my_postgres_exporter_sha256` | `0.21.1` and its checksums | The release of the PostgreSQL exporter, and the SHA-256 of its archive for `amd64` and `arm64` |
| `my_disabled_alerts` | `[]` | Alerts to leave out, by name, such as `MyAPILatencyHigh` ([Leaving an alert out](alerts.md#leaving-an-alert-out)) |
| `my_alertmanager` | `false` | `true` installs Alertmanager, which sends the alerts by severity. Needs `my_prometheus` ([Monitoring](#monitoring)) |
| `my_alertmanager_receivers` | `[]` | Each `{type: email, to: [...]}` or `{type: slack, discord or webhook, url: ...}`, with `severities`, `[page, ticket]` by default. Keep the URLs in Ansible Vault |
| `my_alertmanager_smtp_smarthost`, `_from`, `_username`, `_password`, `_require_tls` | none, and `true` | With an `email` receiver: the SMTP server (`host:port`), the sender, the credentials if it asks for them, and whether STARTTLS is required. Keep the password in Ansible Vault |
| `my_alertmanager_config` | none | The YAML of your own Alertmanager configuration, written in the place of the role's |
| `my_otlp` | `false` | `true` installs the OpenTelemetry Collector and sends it the traces ([Monitoring](#monitoring)) |
| `my_otlp_endpoint`, `my_otlp_headers` | none | Where the Collector forwards the traces over OTLP/HTTP, and the headers of those requests. Keep the headers in Ansible Vault |
| `my_grafana` | `false` | `true` installs Grafana with the dashboard, and Tempo with `my_otlp`. Needs `my_prometheus` ([Monitoring](#monitoring)) |
| `my_grafana_admin_password` | none | With `my_grafana`: the password of the user `admin`, at least 12 characters. Keep it in Ansible Vault |
| `my_grafana_path` | none | With `my_grafana` and `my_caddy`: a path of `host`, such as `/grafana`, under which Caddy serves Grafana |
| `my_otelcol_version`, `my_tempo_version`, and their `_sha256` | `0.167.0`, `3.1.2`, and their checksums | The releases of the Collector and Tempo, and the SHA-256 of their packages for `amd64` and `arm64` |
| `my_tempo_retention` | `168h` | How long Tempo keeps the traces |
| `my_postgres` | `false` | `true` runs the database on PostgreSQL on the host instead of SQLite ([PostgreSQL](#postgresql)) |
| `my_postgres_version` | `18` | The major version of PostgreSQL to install |
| `my_postgres_database` | `my` | The name of the database |
| `my_gomemlimit` | none | `GOMEMLIMIT` of each process of the server, such as `512MiB` ([Memory limit](running.md#memory-limit-gomemlimit)). On a host without swap, set it so that the processes of the server, `my_valkey_maxmemory` and PostgreSQL's memory fit with room to spare ([Memory](production-checklist.md#operations)) |
| `my_environment` | `{}` | Environment variables of the server other than `MY_*`, such as `GOOGLE_APPLICATION_CREDENTIALS`, `AWS_REGION`, or `OTEL_EXPORTER_OTLP_ENDPOINT`. A value holds no single quote and no line break |
| `my_credential_files` | `{}` | Files by name, written to `/etc/my/credentials/` and readable only by `my`, such as the JSON key of a Google service account. Keep their contents in Ansible Vault |
| `my_release_url` | `https://github.com/mycroblog/my/releases/download` | Where the archives and `SHA256SUMS` are downloaded from, for a mirror |
| `my_user` | `my` | The system user that runs the server |
| `my_install_dir` | `/opt/my` | The releases, and the link `current` to the running one |
| `my_config_dir` | `/etc/my` | The configuration, the environment file, and the secrets |
| `my_data_dir` | `/var/lib/my` | The working directory, with the SQLite database `my.db` and the media in `blobs` |
| `my_backup_dir` | `/var/backups/my` | Where an upgrade writes the archive of `my_data_dir` it takes first |
| `my_keep_releases` | `3` | How many releases, and the backups of how many upgrades, stay after an upgrade; `0` keeps all ([Upgrade](#upgrade)) |
| `my_upgrade_dry_run` | `false` | `true` prints what the upgrade to `my_version` would do and changes nothing else ([Upgrade](#upgrade)) |
| `my_upgrade_maintenance` | `false` | `true` enters the maintenance mode for an upgrade that does not need it ([Upgrade](#upgrade)) |
| `my_upgrade_allow_destructive` | `false` | `true` runs `my upgrade -allow-destructive`, for an upgrade whose plan drops a table or a column on purpose ([Upgrade](#upgrade)) |
| `my_readyz_retries` | `60` | How many times, 5 seconds apart, the run asks `/readyz` before it fails |

The playbook sets `host` from `my_host`, `tls = acme`, and `blob_fs_dir`, and the secrets `kek` and `database_url` (the
SQLite file); `my_config` and `my_secrets` override them. `tls = acme` needs `tls_acme_agree_terms: true`, by which you
agree to the certificate authority's terms; `my config check` stops the run without it.

Quote `"off"` and `"on"` in YAML: unquoted, YAML reads them as booleans, and `tls: off` fails `my config check`.

To try the playbook without spending Let's Encrypt's limits, start with its staging environment
([Certificates from an ACME certificate authority](running.md#certificates-from-an-acme-certificate-authority)):

```yaml
my_config:
  tls_acme_agree_terms: true
  tls_acme_directory: https://acme-staging-v02.api.letsencrypt.org/directory
```

## Caddy

With `my_caddy: true`, the run installs Caddy from [its apt repository](https://caddyserver.com/docs/install#debian-ubuntu-raspbian),
which serves `host` on ports 80 and 443 with a certificate it obtains and renews itself, and passes every request to
the server, as `compose.caddy.yaml` does. The server then listens on `127.0.0.1:8080` with `tls = off`, and trusts the
forwarded client address from the loopback only (`trusted_proxies`). Choose Caddy for what the server's own HTTPS gives
up ([Compared with Caddy](running.md#checks-and-running-it)); during an upgrade, Caddy keeps answering on port 443 with
the server's maintenance page.

When `media_origin` in `my_config` names another host, such as `https://media.example.org` for a
[CDN in front of media](cdn.md), Caddy serves that host too: it passes `/media/` to the server and answers `404` to
every other path. The CDN can then send its requests with that `Host`, as Cloudflare does below the Enterprise plan.
Caddy obtains that host's certificate as it does `host`'s, so the CDN must pass plain HTTP on port 80 to the server
(on Cloudflare, leave "Always Use HTTPS" off). Set `my_caddy_media: false` when something other than this Caddy
serves the media host.

## Garage

With `my_garage: true`, the run installs [Garage](https://garagehq.deuxfleurs.fr/) as one node that listens on the
loopback, as `compose.s3.yaml` does with the profile `garage`: it downloads the binary of `my_garage_version`, checked
against `my_garage_sha256`, runs it as the service `garage`, gives the node its role, imports the server's key, creates
the bucket, and sets `blob = s3` and the `blob_s3_*` settings. The server keeps serving the media itself, so Garage is
never reachable from the internet. An upgrade stops Garage for a moment and archives `my_garage_dir` as
`my-<previous>-to-<new>-garage.tar.gz`.

A run that changes the version of Garage first archives its metadata as `garage-<version>-meta.tar.gz` in
`/var/backups/my`. Garage 2.5 and later cannot go back to an older version: leave `my_garage_version` as it is when you
roll back `my`.

Choose it before the first run: the media do not move from the directory to the bucket by themselves. For a store
elsewhere (Amazon S3, Cloudflare R2, MinIO, ...), leave `my_garage` false and set `blob: s3` and the `blob_s3_*` settings
in `my_config`, and `blob_s3_secret_access_key` in `my_secrets` ([`blob`](../reference/configuration.md#blob)).

## Valkey and Meilisearch

With `my_valkey: true`, the run installs Valkey from the distribution, turns off its TCP port so that it listens on the
Unix socket `/run/valkey/valkey-server.sock` only, adds the user `my` to the group that may use the socket, and sets
`kv = valkey`, `stream = valkey`, and `valkey_url`. There is no password. It writes `my_valkey_maxmemory` and
`my_valkey_maxmemory_policy` to `/etc/valkey/valkey.conf`, whose other lines it leaves alone, and restarts Valkey when
they change. The bound lets [MyValkeyMemoryNearMax](alerts.md#myvalkeymemorynearmax) fire; `my_valkey_maxmemory: 0`
removes it. Keep `noeviction`: the server keeps leases and locks in Valkey, which an evicting policy would drop while they
are held. At the bound, Valkey refuses the server's writes, which fail with errors, until entries expire.

With `my_meilisearch: true`, the run installs the binary of `my_meilisearch_version`, checked against
`my_meilisearch_sha256`, as the service `meilisearch` on `127.0.0.1:7700` in production mode with the master key, creates
a key that can use only the server's index ([Meilisearch](search-engines.md#meilisearch)), and sets `search = meilisearch`
with that key. The index can be rebuilt from the database (`sudo my search rebuild`, [Full-text search](search.md)), so
an upgrade does not back it up. A newer Meilisearch upgrades its database when it starts. To go back to an older one,
empty `my_meilisearch_dir` and rebuild the index.

## Plugins

`my_plugins` names [the official plugins](plugins.md) to install from the apt repository of mycroblog/plugin
(<https://plugins.mycroblog.dev/>), on Debian 13, Ubuntu 24.04, or Ubuntu 26.04. Each takes the environment variables of
its `/etc/default/<plugin>`, written from the vault, or `{}`:

```yaml
my_plugins:
  my-media-libvips: {}
  my-billing-neon:
    NEON_API_KEY: !vault |
      $ANSIBLE_VAULT;1.1;AES256
      ...
    NEON_ORG_ID: org-example
my_config:
  media_image: plugin
  plugin_media_image_address: unix:///run/my-media-libvips/plugin.sock
  billing_sources: plugin
  plugin_billing_address: unix:///run/my-billing-neon/plugin.sock
```

`EXTRA_ARGS` adds flags of the plugin to those the role starts it with (`-address` and `-socket-mode`), separated by
spaces; a flag's value cannot hold one:

```yaml
my_plugins:
  my-media-ffmpeg:
    EXTRA_ARGS: -hevc=false
```

The run installs the newest version of each, starts it on `unix:///run/<plugin>/plugin.sock`, and adds the user `my` to
the plugin's group. Set the settings that make the server use it in `my_config`. A plugin speaks the protocol of a
release of my: upgrade it with `apt` when you change `my_version`, and check it with
`sudo my plugin test --kind probe unix:///run/<plugin>/plugin.sock`.

## PostgreSQL

With `my_postgres: true`, the run installs PostgreSQL from the
[PostgreSQL apt repository](https://wiki.postgresql.org/wiki/Apt), so that every supported OS gets the same version,
creates the role `my` and the database `my` that it owns, and sets `database = postgres`. The server connects over the
Unix socket as the role of its own user, so there is no password, and PostgreSQL keeps listening on `localhost` only.
An upgrade also writes `pg_dump --format=custom` of the database next to the archive of `my_data_dir`, as
`my-<previous>-to-<new>.dump`.

Choose it before the first run: moving an instance from SQLite to PostgreSQL later is not a matter of changing the
variable. To use a PostgreSQL server elsewhere instead, leave `my_postgres` false and set `database: postgres` in
`my_config` and `database_url` in `my_secrets`; back that database up yourself before each upgrade
([Backing up](database.md#backing-up)).

## Voice chat

With `my_sfu: true`, the server runs as three services of the same binary and configuration, as `compose.sfu.yaml`
does ([Voice chat](voice.md)): `my` with `role = web` on `127.0.0.1:8080`, `my-worker` with `role = worker` on
`127.0.0.1:8081`, and `my-sfu` with `role = sfu` on `127.0.0.1:8082`. The run sets `voice = sfu`,
`voice_sfu_public_ip`, and `stream = postgres` (or keeps `stream = valkey` with `my_valkey`), and Caddy passes
`/voice/sfu` to the media node and every other request to `my`. It needs `my_postgres` and `my_caddy`, and refuses to run
without them.

Open UDP 7882 and TCP 7881 to the internet besides 80 and 443 (`voice_sfu_udp_port` and `voice_sfu_tcp_port`); the run
prints the ports at its end. When the host is behind NAT, or its default route is not its public address, set
`my_sfu_public_ip`. An upgrade that enters the maintenance mode puts all three services in it, and each has 35 seconds
to stop, which covers the media node's drain of its rooms ([Drain a node for a deploy](voice.md#drain-a-node-for-a-deploy)).
Turning `my_sfu` off again stops and removes `my-worker` and `my-sfu`.

## Monitoring

Each part is an option of its own, and every one listens on the loopback only.

- **`my_prometheus: true`** installs Prometheus from the distribution on `127.0.0.1:9090`, sets
  `metrics_exporter = prometheus`, and scrapes each service of `my` under the job `my`, with the alert rules of
  [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml) at the release's tag
  ([alerts](alerts.md)). Prometheus and Grafana show the firing ones; `my_alertmanager` sends them to people. To use an
  Alertmanager of your own instead, list it in a file of `/etc/prometheus/alertmanagers.d/*.yml`, such as
  `- targets: ["alertmanager.internal:9093"]`, which Prometheus reads again by itself, without a restart.
  Prometheus also reads your own scrape configs from `/etc/prometheus/scrape.d/*.yml` and rule files from
  `/etc/prometheus/rules.d/*.yml`, which the role leaves alone; a run fails when Prometheus would refuse one. Prometheus
  reads them when it restarts (`sudo systemctl restart prometheus`).
- **`my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter: true`** install the exporters of the host on
  `127.0.0.1:9100`, of the PostgreSQL of `my_postgres` on `127.0.0.1:9187`, and of the Valkey of `my_valkey` on
  `127.0.0.1:9121`. Prometheus scrapes each under its own job, `node`, `postgres`, or `valkey`, with its alert rules
  ([alerts](alerts.md#the-alerts)); a scrape config of your own in `scrape.d` with the same job name fails the run. The
  node and Redis exporters come from the distribution, the PostgreSQL exporter from its release binary. It connects as
  the role `prometheus`, a member of `pg_monitor`, and reads `pg_stat_statements`, which the run loads in
  `shared_preload_libraries`, restarting PostgreSQL once, and creates in the database.
- **`my_alertmanager: true`** installs Alertmanager from the distribution on `127.0.0.1:9093`, without its cluster port,
  and lists it in `/etc/prometheus/alertmanagers.d/my.yml`. It sends each alert to the receivers of
  `my_alertmanager_receivers` that take its severity: a `page` at once and again every hour, a `ticket` grouped and
  again every day ([severities](alerts.md#prometheus-and-alertmanager)). A receiver is an `email` to the addresses of
  `to`, through `my_alertmanager_smtp_*`, or a POST to `url`: an incoming webhook of Slack or Mattermost (`slack`), of
  Discord (`discord`), or the JSON of Alertmanager (`webhook`). Keep the URLs and the password in Ansible Vault. For
  other receivers and routes, put a configuration of your own in `my_alertmanager_config`, which the run checks with
  `amtool check-config` and writes in the place of the role's, such as
  `my_alertmanager_config: "{{ lookup('file', 'alertmanager.yml') }}"`.
- **`my_otlp: true`** installs the OpenTelemetry Collector on `127.0.0.1:4318` and sets `traces_exporter = otlp`
  ([Traces](running.md#traces)). With `my_otlp_endpoint`, the Collector forwards the traces to that OTLP/HTTP endpoint,
  such as a tracing service, with `my_otlp_headers`. Raise `traces_sample_ratio` in `my_config` to keep more of them.
- **`my_grafana: true`** installs Grafana from [its apt repository](https://grafana.com/docs/grafana/latest/setup-grafana/installation/debian/)
  on `127.0.0.1:3000`, with Prometheus as its data source and the dashboard of
  [`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json), and that of each exporter. With
  `my_otlp` too, it also installs Tempo, which keeps the traces for `my_tempo_retention`, as Grafana's trace data source.
  Sign-up and anonymous access are off; `my_grafana_admin_password` becomes the password of `admin` when Grafana first
  starts, and later changes need `sudo grafana cli admin reset-admin-password`.

Reach Grafana through an SSH tunnel, `ssh -L 3000:127.0.0.1:3000 social.example`, then `http://localhost:3000`. With
`my_caddy` and `my_grafana_path: /grafana`, Caddy serves it at `https://social.example/grafana/` instead, where its
sign-in is all that protects it.

Alertmanager has no sign-in, so it stays on the loopback and Caddy never serves it. Reach its UI, to silence alerts
during maintenance, through an SSH tunnel, `ssh -L 9093:127.0.0.1:9093 social.example`, then `http://localhost:9093`.

## Media in Amazon S3 or Google Cloud Storage

A bucket of a cloud needs no variable of its own: its settings go through `my_config` and `my_secrets`, and what the
cloud's SDK reads through `my_environment` and `my_credential_files`. Leave `my_garage` false.

Amazon S3, or another S3-compatible store such as Cloudflare R2, with an access key:

```yaml
my_config:
  blob: s3
  blob_s3_bucket: social-example-media
  blob_s3_region: ap-northeast-1
  blob_s3_access_key_id: AKIA...
my_secrets:
  blob_s3_secret_access_key: !vault |
    ...
```

Google Cloud Storage through its JSON API (`blob = gcs`), with the key of a service account that may write to the bucket
as Application Default Credentials:

```yaml
my_config:
  blob: gcs
  blob_gcs_bucket: social-example-media
my_environment:
  GOOGLE_APPLICATION_CREDENTIALS: /etc/my/credentials/google.json
my_credential_files:
  google.json: !vault |
    ...
```

Google Cloud Storage also answers the S3 API with an HMAC key: `blob: s3`, `blob_s3_endpoint: https://storage.googleapis.com`,
and the HMAC key as `blob_s3_access_key_id` and `blob_s3_secret_access_key` ([`blob`](../reference/configuration.md#blob)).
Back up a bucket with the cloud's own tools ([media in a bucket](backup.md#media-in-a-bucket)): an upgrade archives only
the host's directories.

## On the host

| Path | What it is |
| --- | --- |
| `/etc/systemd/system/my.service` | The service. It runs `/opt/my/current/my serve` as the user `my`, which may open ports 80 and 443 and write only to `/var/lib/my`, and gives the server 35 seconds to stop ([Stop the server](running.md#stop-the-server)) |
| `/etc/systemd/system/my.socket` | The ports of the service, from v0.4.6 on: systemd holds them, so that connections wait while the service restarts ([Restart without refusing connections](running.md#restart-without-refusing-connections)). Stop it with the service: `sudo systemctl stop my.socket my` |
| `/etc/my/my.toml` | The settings of `my_config` |
| `/etc/my/my.env` | `MY_CONFIG`, the variables of `my_environment`, and the `MY_<KEY>_FILE` of each secret, read by the service |
| `/etc/my/secrets/` | One file per secret, readable only by `my` |
| `/etc/my/credentials/` | The files of `my_credential_files`, readable only by `my` |
| `/usr/local/sbin/my` | Runs a command of `my` as the service does, with its user, configuration and working directory: `sudo my tls status`, `sudo my admin ...` ([admin CLI](admin-cli.md)). `MY_BINARY` names another binary, such as a release that does not run yet |
| `/opt/my/releases/<version>/` | The last releases installed, with their archives next to them (`my_keep_releases`) |
| `/var/backups/my/` | The archives and dumps that the last upgrades took (`my_keep_releases`) |

The server logs to the journal: `journalctl -u my` (and `-u my-worker`, `-u my-sfu` with `my_sfu`).

## Upgrade

Read the release notes, then change `my_version` to the new release ([Skipping releases](database.md#skipping-releases)
says which you may skip) and check what the upgrade would do. This runs `my upgrade -dry-run` of the new release with
the installed configuration, prints the SQL it would apply and the data upgrade steps it would run, and changes nothing
else:

```sh
ansible-playbook site.yml --ask-vault-pass -e '{"my_upgrade_dry_run": true}'
```

Then run the playbook as usual. When `my_version` differs from the running release, it follows
[Upgrading](database.md#upgrading). It enters the [maintenance mode](maintenance.md) only when the running server cannot
go on beside the upgrade, and prints which of these held, or that none did:

- the major version changes, such as `v0.x` to `v1.x`;
- `my_upgrade_maintenance` is `true`;
- the new release's `my upgrade -dry-run` lists a data upgrade step to run or a plan that drops a table or a column, or
  does not tell;
- the database is SQLite, whose archive and single writer need the server stopped.

Set `my_upgrade_maintenance: true` (or `-e '{"my_upgrade_maintenance": true}'`) to enter it anyway. The run then:

1. Only with the maintenance mode: restarts the server in it, through the systemd drop-in
   `/etc/systemd/system/my.service.d/maintenance.conf`, which a reboot keeps.
2. Archives `my_data_dir`, with the SQLite database and the media, as
   `/var/backups/my/my-<previous>-to-<new>.tar.gz`, and dumps PostgreSQL. Without the maintenance mode, the dump is
   consistent, and a media file that goes meanwhile is left out.
3. Runs `my upgrade` of the new release.
4. Points `/opt/my/current` at the new release, removes the drop-in, restarts once, and waits until `/readyz` answers `200`.
5. Removes the older releases and the backups of the older upgrades. The last 3 of each stay, among them the running
   release and the one before it; `my_keep_releases` sets another number, and `0` keeps all. A run that fails before
   this step removes nothing. To keep a backup for longer, copy it elsewhere before the upgrade.

The maintenance mode serves plain HTTP on `listen`, or `:8080` when `listen` is unset, whatever `tls` says, so with
`tls = acme` nothing answers on port 443 during the upgrade
([Serving HTTPS from the server](running.md#serving-https-from-the-server)); with [Caddy](#caddy), the maintenance page does.

A release whose plan drops a table or a column on purpose says so in its notes. `my upgrade` refuses such a plan
unless it is given `-allow-destructive`: read the plan with `my_upgrade_dry_run`, then run that one upgrade with
`-e '{"my_upgrade_allow_destructive": true}'` rather than setting it in the inventory. The upgrade enters the
maintenance mode and takes the backup first, as above.

If `my upgrade` fails, the run stops with its output, the backup's name, and the server on the previous release, in the
maintenance mode when the upgrade entered it and running as before otherwise. Fix the cause and run the playbook again:
the steps that completed find nothing left to do. A run whose `my_version` is already running does not touch the server.

### Rolling back

There are no reverse migrations ([Rolling back](database.md#rolling-back)). To go back, restore the backup that the
upgrade took, and run the previous release:

```sh
sudo systemctl stop my.socket my
sudo find /var/lib/my -mindepth 1 -delete
sudo tar -C /var/lib/my -xzf /var/backups/my/my-<previous>-to-<new>.tar.gz
# with my_garage:
sudo systemctl stop garage
sudo find /var/lib/garage -mindepth 1 -delete
sudo tar -C /var/lib/garage -xzf /var/backups/my/my-<previous>-to-<new>-garage.tar.gz
sudo systemctl start garage
# with my_postgres:
sudo cat /var/backups/my/my-<previous>-to-<new>.dump | sudo -u postgres pg_restore --clean --if-exists --dbname=my
```

Then set `my_version` back to the previous release and run the playbook. It goes through the upgrade to that release,
whose steps find nothing to do on the restored database, points `/opt/my/current` back, and starts the server.
