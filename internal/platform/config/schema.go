// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mycroblog/my/internal/adapter/translator/libretranslate"
	"github.com/mycroblog/my/internal/adapter/webpush"
	"github.com/mycroblog/my/internal/app/blob"
	"github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/app/supporters"
	"github.com/mycroblog/my/internal/app/voice"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/interface/mailevents"
)

// EnvPrefix is prepended to the upper-cased key to form a setting's environment variable.
const EnvPrefix = "MY_"

// EnvConfigFile names the environment variable that points at the optional TOML file.
const EnvConfigFile = EnvPrefix + "CONFIG"

// DefaultSourceURL is the repository of the unmodified server, the default of source_url.
const DefaultSourceURL = "https://github.com/mycroblog/my"

// releaseVersion matches the version of a release's tag, vX.Y.Z or vX.Y.Z-<pre-release> (ADR-0010 §10). Neither a commit
// after a tag (git describe's v0.1.0-3-gabcdef0, whose "-" this rejects) nor a dirty tree is a release; see VersionedSourceURL.
var releaseVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z]+(\.[0-9A-Za-z]+)*)?$`)

// VersionedSourceURL returns the source_url that GET /instance offers: at the default and with the version of a release,
// the source of that version at its tag; anything else as it is, an operator's own value above all.
func VersionedSourceURL(sourceURL, version string) string {
	if sourceURL != DefaultSourceURL || !releaseVersion.MatchString(version) || strings.HasSuffix(version, "-dirty") {
		return sourceURL
	}
	return DefaultSourceURL + "/tree/" + version
}

// kekSize is the length in bytes of the AES-256 key-encryption key (ADR-0019 §6).
const kekSize = 32

// choice is one allowed value of an enumerated setting.
type choice struct {
	value string
	doc   string
}

// field describes one setting. The schema is the single source of truth for
// loading, validation, and the generated reference (docs/reference/configuration.md).
type field struct {
	// key is the TOML key; the environment variable is EnvPrefix + upper(key).
	key string
	doc string
	// def is the default value; empty means no default.
	def string
	// defDoc documents a default computed from other settings (def is then empty).
	defDoc   string
	required bool
	// requiredWhen documents a condition under which the setting is required (checked in crossChecks).
	requiredWhen string
	// secret settings are read only from the environment (NAME or NAME_FILE)
	// and are never printed (ADR-0010, ADR-0019 §6).
	secret  bool
	choices []choice
	// check validates a non-empty value beyond the choices.
	check func(string) error
	// set stores a validated value in the Config.
	set func(*Config, string)
}

// maintenanceKeys are the settings LoadMaintenance reads: the maintenance mode (ADR-0088 §9)
// reads only these and never the adapters' keys.
var maintenanceKeys = map[string]bool{
	"host": true, "account_domain": true, "web_origin": true, "listen": true,
	"trusted_proxies": true, "trusted_proxy_header": true, "status_page_url": true,
	"origin_secret": true, "origin_secret_previous": true, "origin_secret_header": true,
	"maintenance": true, "maintenance_server_name": true, "maintenance_message": true,
	"maintenance_until": true, "maintenance_retry_after": true,
}

// schemaApplyKeys are the settings LoadSchemaApply reads.
var schemaApplyKeys = map[string]bool{"database": true, "database_url": true, "database_dev_url": true}

// env returns the environment variable that sets f.
func (f *field) env() string { return EnvPrefix + strings.ToUpper(f.key) }

// Keys returns the key of every setting, in documentation order.
func Keys() []string {
	keys := make([]string, len(schema))
	for i := range schema {
		keys[i] = schema[i].key
	}
	return keys
}

// schema lists every setting in documentation order.
var schema = []field{
	{
		key:      "host",
		doc:      "Domain that serves the instance. Every ActivityPub `id` is under `https://{host}/`. A port is allowed for local development. Recorded in the database on first start and must not change afterwards: the server and the `my` commands refuse to run when the configuration differs from the recorded value.",
		required: true,
		check:    checkDomain,
		set:      func(c *Config, v string) { c.Host = v },
	},
	{
		key:    "account_domain",
		defDoc: "value of `host`",
		doc:    "Domain of user handles (`@alice@{account_domain}`). Defaults to `host`. When it differs, `account_domain` must redirect `/.well-known/webfinger`, `/.well-known/host-meta`, and `/.well-known/nodeinfo` to `host`. Recorded in the database on first start and must not change afterwards: the server and the `my` commands refuse to run when the configuration differs from the recorded value.",
		check:  checkDomain,
		set:    func(c *Config, v string) { c.AccountDomain = v },
	},
	{
		key:   "source_url",
		doc:   "Where users get the source code of the running server, as an `https` URL or a `mailto:` address to request it from. AGPL-3.0 section 13 requires offering the source to everyone who uses the server over the network; `GET /instance`, the information page (`/about`), the landing page, and NodeInfo (`metadata.sourceCode`, and `software.repository` for an `https` URL) publish it. At the default, a release's `GET /instance`, and so the information and landing pages, link to the source at the release's tag (`https://github.com/mycroblog/my/tree/v0.1.0`), and NodeInfo to the repository. Point it at your own source when you run a fork or a modified version ([running the server](../operations/running.md)).",
		def:   DefaultSourceURL,
		check: checkSourceURL,
		set:   func(c *Config, v string) { c.SourceURL = v },
	},
	{
		key:   "status_page_url",
		doc:   "Address of the instance's status page, an absolute `https` URL on a service apart from the server. Empty means none. `GET /instance`, the sign-in screen, and the server-rendered error pages link to it, and so does the maintenance page, which is why it is a setting rather than an instance setting in the database: the link must show while the database is out of reach.",
		check: checkStatusPageURL,
		set:   func(c *Config, v string) { c.StatusPageURL = v },
	},
	{
		key: "maintenance",
		doc: "Starts `my serve` in the maintenance mode, also set by `my serve -maintenance`. The process then opens no adapter and reads only the settings marked for it (the listen address, the host and origins, the proxies, `status_page_url`, and the `maintenance_*` settings), so that it starts while the database, the KV, or the queue is out of reach. Whatever the `role`, it serves HTTP only and answers every request with a `503` that says the server is under maintenance; `/healthz`, `/readyz`, `/health/live`, and `/health/ready` answer `200` with `{\"status\":\"maintenance\"}`. Switch it by redeploying ([maintenance](../operations/maintenance.md)).",
		def: "false",
		choices: []choice{
			{value: "false", doc: "Normal operation."},
			{value: "true", doc: "Maintenance mode."},
		},
		set: func(c *Config, v string) { c.Maintenance = v == "true" },
	},
	{
		key:    "maintenance_server_name",
		defDoc: "value of `host`",
		doc:    "Name of the server on the maintenance page and the exported maintenance pages (`my maintenance export`). The instance's own name is in the database, which the maintenance mode does not read.",
		check:  checkMaintenanceServerName,
		set:    func(c *Config, v string) { c.MaintenanceServerName = v },
	},
	{
		key:   "maintenance_message",
		doc:   "Notice of the maintenance as plain text, at most 2,000 characters, shown on the maintenance page and in the `message` of the maintenance problem of the client API. The same text is shown in every locale.",
		check: checkMaintenanceMessage,
		set:   func(c *Config, v string) { c.MaintenanceMessage = v },
	},
	{
		key:   "maintenance_until",
		doc:   "When the maintenance is expected to end, as an RFC 3339 time such as `2026-10-24T03:00:00Z`. The maintenance page shows it in UTC, the maintenance problem has it as `until`, and while it is in the future `Retry-After` counts the seconds to it (at most 86,400).",
		check: checkRFC3339,
		set: func(c *Config, v string) {
			c.MaintenanceUntil, _ = time.Parse(time.RFC3339, v)
		},
	},
	{
		key:   "maintenance_retry_after",
		doc:   "The `Retry-After` of the maintenance responses when `maintenance_until` is unset or past, a Go duration from `1s` to `24h`.",
		def:   "10m",
		check: checkRetryAfter,
		set:   func(c *Config, v string) { c.MaintenanceRetryAfter, _ = time.ParseDuration(v) },
	},
	{
		key:    "web_origin",
		defDoc: "`https://{host}`",
		doc:    "Origin (`scheme://host[:port]`) of the web client. The client API allows only this origin by CORS. Set it when the web client is served from another origin, for example a development server at `http://localhost:5173`. An origin on `host` is where the server itself serves the web client, and the client served there calls the API at it: set `http://localhost:8080` (with `host` = `localhost:8080`) to run the server over plain HTTP on localhost, where the sign-in screens, the OAuth issuer, the client API, the links to the instance's pages in its responses, media URLs, and email and invite links are all on `http://localhost:8080`. ActivityPub ids stay under `https://{host}/` in every setup.",
		check:  checkOrigin,
		set:    func(c *Config, v string) { c.WebOrigin = v },
	},
	{
		key: "web_early_hints",
		doc: "Whether the web client's pages (the app and the sign-in screens) are preceded by a `103 Early Hints` response that names the stylesheets and scripts the page loads, so that the browser fetches them while the server prepares the page. The pages carry the same `Link` headers either way. Turn it on only when every proxy in front passes a 103 on: a Google Cloud external Application Load Balancer fails the request instead ([web client](../operations/running.md#web-client)).",
		def: "false",
		choices: []choice{
			{value: "false", doc: "No 103; the `Link` headers come with the page."},
			{value: "true", doc: "A 103 with the `Link` headers before each page."},
		},
		set: func(c *Config, v string) { c.WebEarlyHints = v == "true" },
	},
	{
		key: "role",
		doc: "What this process runs.",
		def: string(RoleAll),
		choices: []choice{
			{value: string(RoleAll), doc: "HTTP server and job worker in one process."},
			{value: string(RoleWeb), doc: "HTTP server only."},
			{value: string(RoleWorker), doc: "Job worker only; the HTTP server answers only the health checks ([running the server](../operations/running.md))."},
			{value: string(RoleSFU), doc: "A media node of `voice = sfu`, which runs no jobs; the HTTP server answers the health checks and the WebSocket of the node, and the node receives the audio on `voice_sfu_udp_port` and `voice_sfu_tcp_port`. Needs `voice = sfu`."},
		},
		set: func(c *Config, v string) { c.Role = Role(v) },
	},
	{
		key:   "worker_job_types",
		doc:   "Comma-separated job types that this process runs, each a name such as `federation.deliver` or a prefix such as `federation.*`; the others wait for another worker. A name or prefix that matches no job type fails the start. Needs `queue = db` and `role = all` or `worker`, and excludes `worker_job_types_except`. Empty runs every type ([running the server](../operations/running.md)).",
		check: checkJobTypePatterns,
		set:   func(c *Config, v string) { c.WorkerJobTypes = splitJobTypePatterns(v) },
	},
	{
		key:   "worker_job_types_except",
		doc:   "Comma-separated job types that this process does not run, written like `worker_job_types`. Types that a later release adds are run. Needs `queue = db` and `role = all` or `worker`, and excludes `worker_job_types`. Empty runs every type ([running the server](../operations/running.md)).",
		check: checkJobTypePatterns,
		set:   func(c *Config, v string) { c.WorkerJobTypesExcept = splitJobTypePatterns(v) },
	},
	{
		key:    "worker_job_concurrency",
		defDoc: "`1`",
		doc:    "How many jobs this process runs at once, from 1 to 128. Raise it for jobs that mostly wait on other servers, usually together with `worker_job_types`. It must be below the pool maximum (`pool_max_conns` of `database_url`, by default the greater of 4 and the CPU count), or the server does not start. A value of 2 or more needs `queue = db` and `role = all` or `worker`.",
		check:  checkWorkerJobConcurrency,
		set:    func(c *Config, v string) { c.WorkerJobConcurrency, _ = strconv.Atoi(v) },
	},
	{
		key:    "listen",
		doc:    "TCP address the HTTP server listens on, as `host:port`. With `tls` other than `off`, the `web`, `all`, and `sfu` roles serve HTTPS on it; the `worker` role always serves plain HTTP (its health checks).",
		defDoc: "`:443` with `tls` other than `off` in the `web`, `all`, and `sfu` roles, `:8080` otherwise",
		check:  checkListen,
		set:    func(c *Config, v string) { c.Listen = v },
	},
	{
		key: "tls",
		doc: "Whether the server serves HTTPS itself, so that it runs without a reverse proxy ([serving HTTPS from the server](../operations/running.md#serving-https-from-the-server)). Only the `web`, `all`, and `sfu` roles listen with TLS; a media node (`role = sfu`) serves the host of `voice_sfu_public_url` instead of `host`.",
		def: TLSOff,
		choices: []choice{
			{value: TLSOff, doc: "Plain HTTP on `listen`: a reverse proxy, a load balancer, or a CDN in front terminates TLS."},
			{value: TLSACME, doc: "HTTPS on `listen` with certificates that the server obtains itself from the ACME certificate authority `tls_acme_directory`, for `host` and, when it differs, the host of `web_origin`. It needs `tls_acme_agree_terms = true`, a `host` that is a DNS name with a dot, and a `kv` that every process shares (`kv = memory` only with `role = all`). The certificates and their keys are kept in the database, the keys sealed. The first certificate is ordered after the server starts listening, and handshakes for a host fail until it has one. The CA validates the order on `listen` (TLS-ALPN-01) or on `tls_http_listen` (HTTP-01), so both must be reachable from the internet on ports 443 and 80, or at least `listen` on port 443."},
			{value: TLSFiles, doc: "HTTPS on `listen` with the certificate `tls_cert_file` and its key `tls_key_file`, which another tool such as certbot keeps up to date. The server looks at their modification times every minute and loads them again when they change, without a restart. Port `tls_http_listen` redirects to `https`."},
		},
		set: func(c *Config, v string) { c.TLS = v },
	},
	{
		key:   "tls_acme_directory",
		doc:   "Directory URL of the ACME certificate authority of `tls = acme`, an `https` URL. The default is Let's Encrypt; its staging environment, `https://acme-staging-v02.api.letsencrypt.org/directory`, issues certificates that browsers do not trust, under higher rate limits, for a first try ([serving HTTPS from the server](../operations/running.md#serving-https-from-the-server)). The server reaches it directly and follows no redirect.",
		def:   DefaultTLSACMEDirectory,
		check: checkStatusPageURL,
		set:   func(c *Config, v string) { c.TLSACMEDirectory = v },
	},
	{
		key:          "tls_acme_agree_terms",
		doc:          "Whether you agree to the terms of service of the certificate authority `tls_acme_directory`, which `tls = acme` requires. Read them first: the directory links them.",
		def:          "false",
		requiredWhen: "`tls = acme` (set to `true`)",
		choices: []choice{
			{value: "false", doc: "Not agreed: `tls = acme` is refused."},
			{value: "true", doc: "Agreed: the server registers its account with the certificate authority on its first order."},
		},
		set: func(c *Config, v string) { c.TLSACMEAgreeTerms = v == "true" },
	},
	{
		key:   "tls_acme_email",
		doc:   "Email address that the account of `tls = acme` gives the certificate authority as its contact, such as `ops@example.com`. Empty gives none. Let's Encrypt sends no email about expiring certificates.",
		check: checkBareAddress,
		set:   func(c *Config, v string) { c.TLSACMEEmail = v },
	},
	{
		key: "tls_acme_profile",
		doc: "Profile of the certificates that `tls = acme` orders, among those the certificate authority offers (its directory lists them), such as `shortlived` at Let's Encrypt. Empty takes the authority's default.",
		set: func(c *Config, v string) { c.TLSACMEProfile = v },
	},
	{
		key:          "tls_cert_file",
		doc:          "Path of the certificate chain in PEM, the server's certificate first and then its intermediates, for `tls = files`. It must cover `host`.",
		requiredWhen: "`tls = files`",
		set:          func(c *Config, v string) { c.TLSCertFile = v },
	},
	{
		key:          "tls_key_file",
		doc:          "Path of the private key of `tls_cert_file` in PEM, for `tls = files`.",
		requiredWhen: "`tls = files`",
		set:          func(c *Config, v string) { c.TLSKeyFile = v },
	},
	{
		key:   "tls_http_listen",
		doc:   "TCP address of the plain HTTP port with `tls` other than `off`, as `host:port`. It sends `GET` and `HEAD` requests to the same path on `https` with `301` and answers `400` to every other method, so that no request body travels in plain text. Empty opens no such port.",
		def:   ":80",
		check: checkListen,
		set:   func(c *Config, v string) { c.TLSHTTPListen = v },
	},
	{
		key:   "trusted_proxies",
		doc:   "Reverse proxies and load balancers in front of the server whose forwarding header (`trusted_proxy_header`) tells the client IP, as comma-separated CIDRs or addresses such as `10.0.0.0/8, 2001:db8::/32, 192.0.2.10`. The client IP keys the rate limits of sign-in, registration, the client API, and the inbox. When the connection's peer is in this list, the client IP is the rightmost address of the header that is not in it; otherwise the header is ignored and the client IP is the peer. Empty trusts no one: behind a proxy every request then shares the proxy's limits. List only addresses that nothing but your proxies can connect from, and only proxies that append to the header rather than pass a client's value through.",
		check: checkTrustedProxies,
		set:   func(c *Config, v string) { c.TrustedProxies = parseTrustedProxies(v) },
	},
	{
		key: "trusted_proxy_header",
		doc: "Forwarding header that the `trusted_proxies` append the client IP to. Only this header is read, so that a client cannot add the other one past a proxy that does not know it.",
		def: "x-forwarded-for",
		choices: []choice{
			{value: "x-forwarded-for", doc: "`X-Forwarded-For`, which nginx, Caddy, Traefik, Google Cloud load balancers and Cloud Run, and AWS Application Load Balancers append to."},
			{value: "forwarded", doc: "The `for` parameters of `Forwarded` (RFC 7239)."},
		},
		set: func(c *Config, v string) { c.TrustedProxyHeader = v },
	},
	{
		key:    "origin_secret",
		doc:    "Refuses the requests that did not come through your CDN: a request gets `403` unless it carries the header `origin_secret_header` with this value, which the CDN adds to every request it forwards. Only the health checks and the calls of the platform's queue pass without it. Empty checks nothing. A wrong setup refuses everyone while the health checks stay fine, so read [serving media through a CDN](../operations/cdn.md) first. A random string of at least 32 bytes of visible ASCII without spaces, such as the output of `openssl rand -hex 32`. It does nothing for a platform feature that adds no header, such as a Cloud Run domain mapping.",
		secret: true,
		check:  checkOriginSecret,
		set:    func(c *Config, v string) { c.OriginSecret = v },
	},
	{
		key:    "origin_secret_previous",
		doc:    "A second value that the check accepts while you rotate `origin_secret`, in the same format, since the CDN and the server cannot change at the same moment. Remove it once the CDN sends the new value ([serving media through a CDN](../operations/cdn.md)).",
		secret: true,
		check:  checkOriginSecret,
		set:    func(c *Config, v string) { c.OriginSecretPrevious = v },
	},
	{
		key:          "origin_secret_header",
		doc:          "Name of the request header that carries `origin_secret`, which the server removes before anything else reads the request. Letters, digits, and hyphens, and not a name that a CDN refuses to set or that the server or a proxy reads for itself, such as those starting `cf-`, `x-cf-`, `x-amz-`, or `x-forwarded-`, or `authorization`.",
		requiredWhen: "when `origin_secret` is set",
		check:        checkOriginSecretHeader,
		set:          func(c *Config, v string) { c.OriginSecretHeader = v },
	},
	{
		key: "database",
		doc: "Database adapter. The adapter is never inferred from `database_url`.",
		def: "sqlite",
		choices: []choice{
			{value: "sqlite", doc: "Local SQLite file (`modernc.org/sqlite`)."},
			{value: "postgres", doc: "PostgreSQL and compatible services (`pgx/v5`)."},
		},
		set: func(c *Config, v string) { c.DB = v },
	},
	{
		key:      "database_url",
		doc:      "Connection string passed to the `database` adapter, in that adapter's format. For `database = sqlite`, a path or a `file:` URI; `pool_max_conns` sets how many connections may be open (by default the greater of 4 and the CPU count, as for PostgreSQL) and `pool_max_idle_conns` how many idle ones are kept (by default all of them; none is closed by time); the read-only transactions have a quarter as many more of their own, at least two.",
		required: true,
		secret:   true,
		set:      func(c *Config, v string) { c.DatabaseURL = v },
	},
	{
		key:    "database_acquire_timeout",
		defDoc: "`60s`",
		doc:    "How long a request or a job waits for a free connection of the database's pool before giving up, as a Go duration; `0` waits without a limit. It bounds only the wait, never the query or the transaction that follows. A request that gives up gets a `503` with `Retry-After`, and a job runs again later without using an attempt. Only for `database = postgres`: SQLite has no limit on connections to wait for, and setting it fails there. Each process has its own value, so processes of different roles can differ.",
		check:  checkAcquireTimeout,
		set:    func(c *Config, v string) { c.DatabaseAcquireTimeout, _ = time.ParseDuration(v) },
	},
	{
		key:    "database_dev_url",
		defDoc: "a temporary schema in the database of `database_url`",
		doc:    "Connection string of the dev database that `my schema apply` builds the desired schema in, for `database = postgres`, in the format of `database_url`. Each run creates a temporary schema there and drops it at the end. Set it when the role of `database_url` may not create a schema in its database; the role of this URL needs that privilege. The server itself never uses it.",
		secret: true,
		set:    func(c *Config, v string) { c.DatabaseDevURL = v },
	},
	{
		key: "queue",
		doc: "Job queue adapter.",
		def: "db",
		choices: []choice{
			{value: "db", doc: "Queue table in the database."},
			{value: "inline", doc: "Runs jobs synchronously in the enqueuing process; for tests and development. Requires `role = all`."},
			{value: "cloudtasks", doc: "The queue table in the database (`database = postgres`), with Google Cloud Tasks carrying a wake-up signal for each job to `POST /_internal/jobs` (`queue_cloudtasks_` settings). Cloud Scheduler calls `POST /_internal/tick` every minute for the periodic jobs instead of a scheduler in the process, and no process polls the table. Requires `kv = db` or `valkey`. Application Default Credentials ([running the server](../operations/running.md))."},
		},
		set: func(c *Config, v string) { c.Queue = v },
	},
	{
		key:   "queue_cloudtasks_routes",
		doc:   "Comma-separated routes of `queue = cloudtasks`, each `type=queue resource name` with an optional `@receiver URL`, that send the wake-up signals of those job types to their own queue, and to a separate service when the URL is given (`queue_cloudtasks_url` otherwise). A type is a name such as `notification.email` or a prefix such as `federation.*`; a name wins over a prefix, and a longer prefix over a shorter one. The others go to `queue_cloudtasks_queue`. Give every process, `role = web` included, the same value: a process without it sends its signals to the default queue, which loses no job but undoes the split without an error. A type that matches no job type fails at startup.",
		check: checkCloudTasksRoutes,
		set:   func(c *Config, v string) { c.QueueCloudTasksRoutes = splitQueueRoutes(v) },
	},
	{
		key:          "queue_cloudtasks_queue",
		doc:          "Resource name of the Cloud Tasks queue of `queue = cloudtasks`, `projects/{project}/locations/{location}/queues/{queue}`, which the deployment template creates.",
		requiredWhen: "when `queue = cloudtasks`",
		check:        checkCloudTasksQueue,
		set:          func(c *Config, v string) { c.QueueCloudTasksQueue = v },
	},
	{
		key:    "queue_cloudtasks_url",
		defDoc: "`https://{host}`",
		doc:    "Absolute `https` URL of the server that Cloud Tasks and Cloud Scheduler call with `queue = cloudtasks`, without a path: the tasks go to `{url}/_internal/jobs`, and the Cloud Scheduler job must call `POST {url}/_internal/tick`. Set it to the URL of the Cloud Run service of the processes that run the jobs (`role = all` or `worker`).",
		check:  checkServiceURL,
		set:    func(c *Config, v string) { c.QueueCloudTasksURL = strings.TrimSuffix(v, "/") },
	},
	{
		key:          "queue_cloudtasks_service_account",
		doc:          "Email of the service account whose OIDC ID token each task of `queue = cloudtasks` carries, and that the Cloud Scheduler job of the tick uses too. The server's own service account needs `roles/iam.serviceAccountUser` on it to create the tasks. `/_internal/jobs` and `/_internal/tick` accept only a Google-signed token of this account with a verified email.",
		requiredWhen: "when `queue = cloudtasks`",
		check:        checkBareAddress,
		set:          func(c *Config, v string) { c.QueueCloudTasksServiceAccount = v },
	},
	{
		key:    "queue_cloudtasks_audience",
		defDoc: "the URL of the endpoint called",
		doc:    "Audience of the OIDC ID tokens of `queue = cloudtasks`, which the tasks ask for and the endpoints require. Empty leaves the default of Cloud Tasks and Cloud Scheduler, the URL of the endpoint (`{queue_cloudtasks_url}/_internal/jobs`, `{queue_cloudtasks_url}/_internal/tick`); set the same value as the audience of the Cloud Scheduler job when you set it.",
		check:  checkNotBlank,
		set:    func(c *Config, v string) { c.QueueCloudTasksAudience = v },
	},
	{
		key:    "queue_cloudtasks_dispatch_deadline",
		doc:    "How long Cloud Tasks waits for one delivery of `queue = cloudtasks` to answer, from `15s` to `30m`. It must be longer than the 5-minute lease of a job run; set the request timeout of the Cloud Run service to at least this value.",
		defDoc: "`10m`",
		check:  checkDispatchDeadline,
		set:    func(c *Config, v string) { c.QueueCloudTasksDispatchDeadline, _ = time.ParseDuration(v) },
	},
	{
		key: "blob",
		doc: "Blob storage adapter for media.",
		def: "fs",
		choices: []choice{
			{value: "fs", doc: "Local file system."},
			{value: "s3", doc: "S3-compatible object storage (Amazon S3, Cloudflare R2, the XML API of Google Cloud Storage, MinIO, Garage): `blob_s3_bucket` and the other `blob_s3_` settings."},
			{value: "gcs", doc: "Google Cloud Storage through its JSON API, with Application Default Credentials (the service account of Cloud Run or of the instance), so that no key is kept: `blob_gcs_bucket`."},
		},
		set: func(c *Config, v string) { c.Blob = v },
	},
	{
		key: "media_image",
		doc: "Processor of images: their variants, without metadata.",
		def: "native",
		choices: []choice{
			{value: "native", doc: "In the server, in pure Go."},
			{value: "plugin", doc: "A plugin of yours (`plugin_media_image_address`) re-encodes images into their variants, so that heavy conversion runs on another machine; the server still checks uploads and every output itself, and removing metadata is left to the plugin ([plugins](../operations/plugins.md))."},
		},
		set: func(c *Config, v string) { c.MediaImage = v },
	},
	{
		key: "media_video",
		doc: "Processor of videos: writing their streams again without metadata.",
		def: "native",
		choices: []choice{
			{value: "native", doc: "In the server, in pure Go."},
			{value: "plugin", doc: "A plugin of yours (`plugin_media_video_address`) remuxes videos, so that heavy conversion runs on another machine; the server still checks uploads and every output itself, and removing metadata is left to the plugin ([plugins](../operations/plugins.md))."},
		},
		set: func(c *Config, v string) { c.MediaVideo = v },
	},
	{
		key: "media_audio",
		doc: "Processor of audio-only files: writing their streams again without metadata.",
		def: "native",
		choices: []choice{
			{value: "native", doc: "In the server, in pure Go."},
			{value: "plugin", doc: "A plugin of yours (`plugin_media_audio_address`) remuxes audio files, so that heavy conversion runs on another machine; the server still checks uploads and every output itself, and removing metadata is left to the plugin ([plugins](../operations/plugins.md))."},
		},
		set: func(c *Config, v string) { c.MediaAudio = v },
	},
	{
		key:   "blob_fs_dir",
		doc:   "Directory of the `fs` blob store, relative to the working directory or absolute. It holds the uploads as received (private) and the processed media, which the server serves under `/media/`. Share it between the web and worker processes, and back it up with the database.",
		def:   "blobs",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.BlobFSDir = v },
	},
	{
		key:          "blob_s3_bucket",
		doc:          "Bucket of the `s3` blob store. It holds the uploads as received (private) and the processed media, which the server reads from the bucket and serves under `/media/`, so the bucket stays private. Share it between the web and worker processes, and back it up with the database ([backup and restore](../operations/backup.md)).",
		requiredWhen: "when `blob = s3`",
		check:        checkS3Bucket,
		set:          func(c *Config, v string) { c.BlobS3Bucket = v },
	},
	{
		key:   "blob_s3_prefix",
		doc:   "Prefix of the name of every object that `blob = s3` writes and reads in its bucket, so that several instances or other applications share the bucket: empty, or segments such as `tenant-a/` that end with `/`. Give each instance its own; the URLs of the media do not change with it. Changing it later leaves the objects under the old names: copy them under the new prefix first.",
		check: checkBlobPrefix,
		set:   func(c *Config, v string) { c.BlobS3Prefix = v },
	},
	{
		key:   "blob_s3_endpoint",
		doc:   "Origin of the S3-compatible API of `blob = s3`, such as `https://<account>.r2.cloudflarestorage.com` (Cloudflare R2), `https://storage.googleapis.com` (Google Cloud Storage with an HMAC key), or `http://minio:9000`. Empty uses Amazon S3's endpoint of `blob_s3_region`. Use `https` unless the server is on a private network that you trust: the requests carry the blobs.",
		check: checkOrigin,
		set:   func(c *Config, v string) { c.BlobS3Endpoint = v },
	},
	{
		key:   "blob_s3_region",
		doc:   "Region of the bucket of `blob = s3`, such as `eu-west-1`; `auto` for Cloudflare R2 and Google Cloud Storage. Empty takes the region of the AWS SDK's default chain (`AWS_REGION`), and with `blob_s3_endpoint` set and no region there, `us-east-1`, which MinIO and most S3-compatible servers expect.",
		check: checkS3Region,
		set:   func(c *Config, v string) { c.BlobS3Region = v },
	},
	{
		key: "blob_s3_path_style",
		doc: "How `blob = s3` addresses the bucket.",
		def: "false",
		choices: []choice{
			{value: "false", doc: "In the host name (`https://<bucket>.<endpoint>/<key>`), as Amazon S3, R2, and Cloud Storage take it."},
			{value: "true", doc: "In the path (`https://<endpoint>/<bucket>/<key>`), for MinIO and other servers without a host name per bucket."},
		},
		set: func(c *Config, v string) { c.BlobS3PathStyle = v == "true" },
	},
	{
		key: "blob_s3_access_key_id",
		doc: "Access key ID of `blob = s3`, with `blob_s3_secret_access_key`. Empty takes the credentials of the AWS SDK's default chain: the environment (`AWS_ACCESS_KEY_ID`), the shared files, or the role of the instance or container, which needs no key in the configuration on AWS.",
		set: func(c *Config, v string) { c.BlobS3AccessKeyID = v },
	},
	{
		key:          "blob_s3_secret_access_key",
		doc:          "Secret access key of `blob_s3_access_key_id`.",
		secret:       true,
		requiredWhen: "when `blob_s3_access_key_id` is set",
		check:        checkNotBlank,
		set:          func(c *Config, v string) { c.BlobS3SecretAccessKey = v },
	},
	{
		key:          "blob_gcs_bucket",
		doc:          "Bucket of the `gcs` blob store. It holds the uploads as received (private) and the processed media, which the server reads from the bucket and serves under `/media/`, so the bucket stays private. The credentials are Application Default Credentials: the service account of Cloud Run or of the instance, or the key file of `GOOGLE_APPLICATION_CREDENTIALS`; the service account needs `roles/storage.objectUser` on the bucket. Signed URLs are signed with the private key of a key file, or without one with the IAM `signBlob` method as the service account itself, which needs `roles/iam.serviceAccountTokenCreator` on that service account. Share it between the web and worker processes, and back it up with the database ([backup and restore](../operations/backup.md)).",
		requiredWhen: "when `blob = gcs`",
		check:        checkS3Bucket,
		set:          func(c *Config, v string) { c.BlobGCSBucket = v },
	},
	{
		key:   "blob_gcs_prefix",
		doc:   "Prefix of the name of every object that `blob = gcs` writes and reads in its bucket, so that several instances or other applications share the bucket: empty, or segments such as `tenant-a/` that end with `/`. Give each instance its own; the URLs of the media do not change with it. Changing it later leaves the objects under the old names: copy them under the new prefix first.",
		check: checkBlobPrefix,
		set:   func(c *Config, v string) { c.BlobGCSPrefix = v },
	},
	{
		key:    "media_origin",
		defDoc: "the server's own origin (`https://{host}`)",
		doc:    "Origin (`scheme://host[:port]`, no path) at which the media files are served, for a CDN in front of the server's `/media/`. It is the origin of the URLs of the local media files (`/media/...`) and of the remote media proxy (`/media/proxy/...`) in the client API, ActivityPub and link previews, and the web client's Content-Security-Policy allows images and media from it. `https` is required; `http` is accepted only for a loopback host (`localhost`, `127.0.0.1`, `[::1]`). Unset, the media is served from the server's own origin. The URLs are built when they are read, so a change applies to the media that already exists. ActivityPub ids never use it ([serving media through a CDN](../operations/cdn.md)).",
		check:  checkMediaOrigin,
		set:    func(c *Config, v string) { c.MediaOrigin = v },
	},
	{
		key:   "media_max_image_bytes",
		doc:   "Largest accepted image upload in bytes.",
		def:   strconv.Itoa(16 << 20),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.MediaMaxImageBytes, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "media_max_image_side",
		doc:   "Largest accepted image width and height in pixels, read from the file's header before decoding.",
		def:   "8192",
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.MediaMaxImageSide, _ = strconv.Atoi(v) },
	},
	{
		key:   "media_max_image_pixels",
		doc:   "Largest accepted image area (width × height, and for an animated GIF the frames together), read from the file's header before decoding. The default is 33 MP (7680 × 4320).",
		def:   strconv.Itoa(7680 * 4320),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.MediaMaxImagePixels, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "media_unattached_retention",
		doc:   "How long an upload may stay unattached to any post or profile before the hourly cleanup deletes it, as a Go duration such as `24h`.",
		def:   "24h",
		check: checkPositiveDuration,
		set:   func(c *Config, v string) { c.MediaUnattachedTTL, _ = time.ParseDuration(v) },
	},
	{
		key:   "media_replaced_retention",
		doc:   "How long the files of an image's replaced version stay after a newer version replaces them, as a Go duration such as `720h`. Pages that are open, caches, and other servers still hold their URLs, which answer `404` once the hourly cleanup deletes them.",
		def:   "720h",
		check: checkPositiveDuration,
		set:   func(c *Config, v string) { c.MediaReplacedRetention, _ = time.ParseDuration(v) },
	},
	{
		key:   "media_max_av_bytes",
		doc:   "Largest accepted video or audio upload in bytes. An upload is written to a file in the system's temporary directory (`TMPDIR`, `/tmp` by default) while it is checked, and its processing job writes the file and its remuxed copy there, so the directory needs room for the uploads received at once (`media_upload_budget_bytes`) and twice this for each video or audio job at once; where it is in memory, as on Cloud Run, they take memory instead.",
		def:   strconv.Itoa(100 << 20),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.MediaMaxAVBytes, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "media_upload_budget_bytes",
		doc:   "Most bytes of media uploads that the server receives and checks at once, counted by each request's declared length (the largest accepted upload for a request without one). An upload that does not fit is refused with `503` and `Retry-After` before it is read, so that uploads arriving together cannot exhaust the memory or the temporary directory. The default, 256 MiB, holds two video or audio uploads at the default `media_max_av_bytes` and leaves the rest of a 1 GB VM to the server; raise it with the memory. One upload is always received, however large.",
		def:   strconv.Itoa(256 << 20),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.MediaUploadBudgetBytes, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "media_max_video_duration",
		doc:   "Longest accepted video upload, as a Go duration such as `5m`.",
		def:   "5m",
		check: checkPositiveDuration,
		set:   func(c *Config, v string) { c.MediaMaxVideoDuration, _ = time.ParseDuration(v) },
	},
	{
		key:   "media_max_audio_duration",
		doc:   "Longest accepted audio upload, as a Go duration such as `10m`.",
		def:   "10m",
		check: checkPositiveDuration,
		set:   func(c *Config, v string) { c.MediaMaxAudioDuration, _ = time.ParseDuration(v) },
	},
	{
		key:   "custom_emoji_max_bytes",
		doc:   "Largest image in bytes that a local custom emoji may be registered with; the image must also be a PNG, a GIF, or a WebP of at most 1,024 pixels on a side. The default is Mastodon's limit. GoToSocial does not fetch remote emoji larger than 100 KiB by default.",
		def:   strconv.Itoa(256 << 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.CustomEmojiMaxBytes, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "remote_custom_emoji_max_bytes",
		doc:   "Largest image in bytes of a remote custom emoji that the media proxy serves; the proxy answers 404 for a larger one, and for one that is not a PNG, a GIF, or a WebP.",
		def:   strconv.Itoa(1 << 20),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RemoteCustomEmojiMaxBytes, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key: "kv",
		doc: "Key-value store adapter for caches and rate limits.",
		def: "db",
		choices: []choice{
			{value: "db", doc: "Table in the database."},
			{value: "memory", doc: "In-process memory; limits are per process."},
			{value: "valkey", doc: "Valkey or another server that speaks the Redis protocol (`valkey_url`); entries are shared by every process on the server."},
		},
		set: func(c *Config, v string) { c.KV = v },
	},
	{
		key:          "valkey_url",
		doc:          "Valkey server of the adapters that use one (`kv = valkey`, `stream = valkey`):`valkey://[user:password@]host[:port][/db]` (`redis://` is the same), `valkeys://` or `rediss://` for TLS, or `unix:///path/to/socket`. The path selects the database number. A cluster is found by itself.",
		secret:       true,
		requiredWhen: "when `kv = valkey` or `stream = valkey`",
		check:        checkValkeyURL,
		set:          func(c *Config, v string) { c.ValkeyURL = v },
	},
	{
		key:   "valkey_tls_ca_file",
		doc:   "PEM file of the certificate authorities that the TLS certificate of `valkey_url` chains to, for a managed service with a private CA. Empty uses the system roots; it needs a `valkeys://` or `rediss://` URL.",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.ValkeyTLSCAFile = v },
	},
	{
		key:   "valkey_key_prefix",
		doc:   "Prefix of every key that this server writes to `valkey_url`, so that several instances or other applications can share the server.",
		def:   "my:",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.ValkeyKeyPrefix = v },
	},
	{
		key:   "rate_limit_anonymous_requests",
		doc:   "Most client API requests without a valid access token that one client IP address (an IPv6 /64) may make in 5 minutes. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(clientapi.AnonymousLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.AnonymousRequests, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "rate_limit_account_requests",
		doc:   "Most client API requests that one account may make in 5 minutes, across all of its apps and browsers. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(clientapi.AccountLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.AccountRequests, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "rate_limit_posts",
		doc:   "Most posts that one account may publish in 3 hours: statuses, articles, published drafts, and the posts of event boards together. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(clientapi.PostLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.Posts, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "rate_limit_media_uploads",
		doc:   "Most media files that one account may upload in 30 minutes. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(clientapi.UploadLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.MediaUploads, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "rate_limit_post_searches",
		doc:   "Most full-text searches of posts that one account may make in 5 minutes. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(clientapi.StatusSearchLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.PostSearches, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "rate_limit_remote_lookups",
		doc:   "Most accounts and posts that one account may have the server fetch from other servers, by looking them up, in 5 minutes. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(clientapi.ResolveLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.RemoteLookups, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "rate_limit_reports",
		doc:   "Most reports that one account may file in an hour. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(clientapi.ReportLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.Reports, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "rate_limit_event_creations",
		doc:   "Most events that one account may create in an hour. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(gathering.CreationLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.EventCreations, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "rate_limit_event_invitations",
		doc:   "Most invitations that one event may send in an hour. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(gathering.InvitationLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.EventInvitations, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:   "rate_limit_voice_invitations",
		doc:   "Most invitations that one voice chat room may send in an hour. More are refused with `429` and `Retry-After`.",
		def:   strconv.FormatInt(voice.InvitationLimit.Max, 10),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RateLimits.VoiceInvitations, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key: "stream",
		doc: "Broker that carries the signals of the real-time updates (`GET /api/v1/streaming`) between processes. It is never inferred from the other settings. With `hub`, a stream receives only the changes made in its own process, so run one process with `role = all`; a process with another role warns at start. The other brokers reach every process of the instance, and a process connects to them only while it has open streams.",
		def: "hub",
		choices: []choice{
			{value: "hub", doc: "In-process only; for one process with `role = all` (SQLite, or one PostgreSQL server process)."},
			{value: "postgres", doc: "PostgreSQL `LISTEN` / `NOTIFY` on the database of `database_url` (or `stream_postgres_url`). Requires `database = postgres`."},
			{value: "valkey", doc: "Valkey Pub/Sub on `valkey_url`, with the channel `{valkey_key_prefix}stream`."},
			{value: "sns", doc: "An Amazon SNS standard topic (`stream_sns_topic_arn`) that fans out to one SQS queue per listening process (`stream_sns_queue_prefix`); credentials and settings from the AWS SDK's default chain."},
			{value: "pubsub", doc: "A Google Cloud Pub/Sub topic (`stream_pubsub_topic`) with one subscription per listening process (`stream_pubsub_subscription_prefix`); Application Default Credentials, or the emulator at `PUBSUB_EMULATOR_HOST`."},
			{value: "nats", doc: "Core NATS on `stream_nats_url`, with the subject `{stream_nats_subject_prefix}stream`; no JetStream. A NATS cluster spreads the fan-out over its nodes, which one Valkey channel does not."},
		},
		set: func(c *Config, v string) { c.Stream = v },
	},
	{
		key:    "stream_postgres_url",
		defDoc: "value of `database_url`",
		doc:    "Connection string of the `LISTEN` connections of `stream = postgres`, in the format of `database_url`. Set it when `database_url` goes through a pooler in transaction mode (PgBouncer's transaction pooling, Neon's pooled connection string, Supabase's port 6543), where `LISTEN` does not work: it must reach the same database directly or through a pooler in session mode. The channel is named after the schema of `database_url`, whatever the `search_path` of this URL.",
		secret: true,
		set:    func(c *Config, v string) { c.StreamPostgresURL = v },
	},
	{
		key:          "stream_sns_topic_arn",
		doc:          "ARN of the Amazon SNS standard topic of `stream = sns`, which the deployment template creates. The queues are created in its account and region.",
		requiredWhen: "when `stream = sns`",
		check:        checkSNSTopicARN,
		set:          func(c *Config, v string) { c.StreamSNSTopicARN = v },
	},
	{
		key:          "stream_sns_queue_prefix",
		doc:          "Start of the names of the per-process SQS queues of `stream = sns`, `{prefix}-{process id}-{n}`: at most 40 letters, digits, hyphens, and underscores. The `stream.sweep` job deletes the queues under it that ended processes left behind, so it belongs to one instance.",
		requiredWhen: "when `stream = sns`",
		check:        checkSQSQueuePrefix,
		set:          func(c *Config, v string) { c.StreamSQSQueuePrefix = v },
	},
	{
		key:          "stream_pubsub_topic",
		doc:          "Full name of the Google Cloud Pub/Sub topic of `stream = pubsub`, `projects/{project}/topics/{topic}`, which the deployment template creates. The subscriptions are created in its project.",
		requiredWhen: "when `stream = pubsub`",
		check:        checkPubSubTopic,
		set:          func(c *Config, v string) { c.StreamPubSubTopic = v },
	},
	{
		key:          "stream_pubsub_subscription_prefix",
		doc:          "Start of the IDs of the per-process subscriptions of `stream = pubsub`, `{prefix}-{process id}-{n}`: a letter, then letters, digits, and `-_.~+%`, not starting with `goog`. The `stream.sweep` job deletes the subscriptions under it that ended processes left behind, so it belongs to one instance.",
		requiredWhen: "when `stream = pubsub`",
		check:        checkPubSubSubscriptionPrefix,
		set:          func(c *Config, v string) { c.StreamPubSubSubscriptionPrefix = v },
	},
	{
		key:          "stream_nats_url",
		doc:          "NATS server of `stream = nats`: `nats://host[:port]`, or `tls://host[:port]` for TLS, or several separated by commas for a cluster. A user and password (`nats://user:password@host`) or a token (`nats://token@host`) go in the URL.",
		secret:       true,
		requiredWhen: "when `stream = nats`",
		check:        checkNATSURL,
		set:          func(c *Config, v string) { c.StreamNATSURL = v },
	},
	{
		key:   "stream_nats_tls_ca_file",
		doc:   "PEM file of the certificate authorities that the TLS certificate of `stream_nats_url` chains to, for a private CA. Setting it requires TLS whatever the scheme; empty uses the system roots.",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.StreamNATSTLSCAFile = v },
	},
	{
		key:   "stream_nats_creds_file",
		doc:   "NATS credentials file (`.creds`, a user JWT and its NKey seed) of `stream = nats`, for a server with decentralized authentication. The file holds the secret; it is read again at each connection.",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.StreamNATSCredsFile = v },
	},
	{
		key:   "stream_nats_subject_prefix",
		doc:   "Start of the subject `{prefix}stream` of `stream = nats`, so that several instances can share a NATS server: tokens separated by dots, with no empty token, no wildcard (`*`, `>`), and no white space.",
		def:   "my.",
		check: checkNATSSubjectPrefix,
		set:   func(c *Config, v string) { c.StreamNATSSubjectPrefix = v },
	},
	{
		key: "key_manager",
		doc: "Key manager adapter that encrypts actor private keys.",
		def: "local",
		choices: []choice{
			{value: "local", doc: "Uses the key-encryption key from `kek`. With `plugin_key_manager_address` set, the plugin only decrypts the secrets it still holds, while they move to `kek`."},
			{value: "gcpkms", doc: "Google Cloud KMS: the symmetric CryptoKey of `kms_key` encrypts the data-encryption keys, with Application Default Credentials ([key management](../operations/key-management.md))."},
			{value: "awskms", doc: "AWS KMS: the symmetric key of `kms_key` encrypts the data-encryption keys, with the credentials and region of the AWS SDK's default chain ([key management](../operations/key-management.md))."},
			{value: "plugin", doc: "A plugin of yours at `plugin_key_manager_address`, such as one before Vault or an HSM. It sees the data-encryption keys, so it is in the same trust boundary as the key-encryption key. The server does not start without its answer or when it fails a self-test, and nothing falls back to another key ([key management](../operations/key-management.md))."},
		},
		set: func(c *Config, v string) { c.KeyManager = v },
	},
	{
		key:          "kek",
		doc:          "Key-encryption key for actor private keys and the other secrets in the database: 32 random bytes in standard base64 (for example `openssl rand -base64 32`). Required when `key_manager = local`; with another `key_manager` it only decrypts, while the secrets move to the KMS or plugin. Back it up separately from the database; losing it loses every actor key ([key management](../operations/key-management.md)).",
		secret:       true,
		requiredWhen: "when `key_manager = local`",
		check:        checkKEK,
		set: func(c *Config, v string) {
			c.KEK, _ = base64.StdEncoding.DecodeString(v) // validated by checkKEK
		},
	},
	{
		key:    "kek_previous",
		doc:    "Previous key-encryption keys, comma-separated, each in the format of `kek`. They only decrypt; new secrets are always encrypted with `kek`, or with the KMS or plugin when `key_manager` is not `local`. Set the replaced key here while rotating `kek` ([key management](../operations/key-management.md)).",
		secret: true,
		check:  checkPreviousKEKs,
		set: func(c *Config, v string) {
			for k := range strings.SplitSeq(v, ",") {
				b, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(k)) // validated by checkPreviousKEKs
				c.PreviousKEKs = append(c.PreviousKEKs, b)
			}
		},
	},
	{
		key:          "kms_key",
		doc:          "Key of the KMS that encrypts the secrets when `key_manager` is `gcpkms` or `awskms`: the resource name of a Cloud KMS CryptoKey (`projects/{project}/locations/{location}/keyRings/{ring}/cryptoKeys/{key}`, without a version) or the ARN, an alias (`alias/...`), or the key ID of an AWS KMS key, which the server resolves to the key's ARN at start. At most 248 bytes. With `key_manager = local`, it only decrypts, like `kms_key_previous`.",
		requiredWhen: "when `key_manager` is `gcpkms` or `awskms`",
		check:        checkKMSKey,
		set:          func(c *Config, v string) { c.KMSKey = v },
	},
	{
		key:   "kms_key_previous",
		doc:   "Previous keys of the same KMS, comma-separated, each in the format of `kms_key`. They only decrypt; set the replaced key here while moving to another `kms_key`. With `key_manager = local`, `kms_key` and these keys only decrypt the secrets still encrypted with the KMS, while they move to `kek` ([key management](../operations/key-management.md)).",
		check: checkPreviousKMSKeys,
		set: func(c *Config, v string) {
			for k := range strings.SplitSeq(v, ",") {
				c.PreviousKMSKeys = append(c.PreviousKMSKeys, strings.TrimSpace(k))
			}
		},
	},
	{
		key:   "instance_settings_cache_ttl",
		doc:   "How long each process keeps the instance settings it read, as a Go duration, so that it reads them about once per this period instead of on every use. A change of the settings shows at once in the process that made it, and within this period in the others. A long period suits an instance whose settings rarely change; a new one, still being set up, wants a short one. `0` reads them every time.",
		def:   "10s",
		check: checkNonNegativeDuration,
		set:   func(c *Config, v string) { c.InstanceSettingsCacheTTL, _ = time.ParseDuration(v) },
	},
	{
		key:   "projection_verify_interval",
		doc:   "How often the worker verifies every projection against its sources (`projection.verify`), as a Go duration. It reports a drift in the log and the metric `my.projection.drifts` and corrects nothing: `my projection rebuild` does. Each verification derives a projection again inside a transaction, which loads the database. `0` schedules none; `my projection verify` still runs by hand.",
		def:   "0",
		check: checkNonNegativeDuration,
		set:   func(c *Config, v string) { c.ProjectionVerifyInterval, _ = time.ParseDuration(v) },
	},
	{
		key:   "kms_dek_cache_ttl",
		doc:   "How long the server keeps a data-encryption key that the KMS or plugin decrypted, as a Go duration, so that a secret in use reaches it about once per this period and process. `0` disables the cache. Not used when `key_manager = local`.",
		def:   "10m",
		check: checkNonNegativeDuration,
		set:   func(c *Config, v string) { c.DEKCacheTTL, _ = time.ParseDuration(v) },
	},
	{
		key:   "kms_dek_cache_entries",
		doc:   "Most data-encryption keys that the cache of `kms_dek_cache_ttl` keeps, the least recently used going first. `0` disables the cache.",
		def:   "1024",
		check: checkNonNegativeInt,
		set:   func(c *Config, v string) { c.DEKCacheEntries, _ = strconv.Atoi(v) },
	},
	{
		key: "mail",
		doc: "Mailer adapter for verification emails. With `none`, no email reaches users, so an unverified address does not keep a user out and sign-ups in the `open` registration mode wait for a moderator's approval instead.",
		def: "none",
		choices: []choice{
			{value: "none", doc: "Sends nothing and logs each message's category; for instances without email. With `profile = development` it logs the whole message, including its links."},
			{value: "smtp", doc: "SMTP submission with mandatory STARTTLS (`mail_smtp_host`, `mail_smtp_port`, `mail_smtp_username`, `mail_smtp_password`)."},
			{value: "ses", doc: "The Amazon SES v2 API (`mail_ses_region`, `mail_ses_configuration_set`); credentials from the AWS SDK's default chain, such as the execution role, so no SMTP password."},
			{value: "plugin", doc: "A plugin of yours (`plugin_mailer_address`), for a mail service that offers only an HTTP API. It gets the parts of each message and adds `Message-ID`, `Date`, and `Auto-Submitted` itself ([sending email](../operations/email.md))."},
			{value: "fake", doc: "Test builds only: a stand-in mailer for end-to-end tests and demonstrations that sends nothing and writes each message whole, with its links, to the server log, while the server treats it as a mailer that delivers: it asks users to confirm their addresses and mails password reset links. Only a binary built with the build tag `e2e_fakes` has it, and that binary refuses it unless `profile = development`; released binaries and images never have it ([contributing guide](../../CONTRIBUTING.md#build-tags)). It needs `mail_from` alone."},
		},
		set: func(c *Config, v string) { c.Mail = v },
	},
	{
		key:          "mail_from",
		doc:          "Sender address of emails, as a bare address such as `noreply@social.example`. Emails name the instance as the sender (`From: \"<instance name>\" <mail_from>`), take their `Message-ID` domain from it, and send replies to the instance setting `contact_email` when it is set.",
		requiredWhen: "when `mail` is not `none`",
		check:        checkBareAddress,
		set:          func(c *Config, v string) { c.MailFrom = v },
	},
	{
		key:          "mail_smtp_host",
		doc:          "Host name of the SMTP server. The server must offer STARTTLS with a certificate valid for this name; the connection is refused otherwise.",
		requiredWhen: "when `mail = smtp`",
		check:        checkHostName,
		set:          func(c *Config, v string) { c.SMTPHost = v },
	},
	{
		key:   "mail_smtp_port",
		doc:   "TCP port of the SMTP server (submission).",
		def:   "587",
		check: checkPort,
		set: func(c *Config, v string) {
			c.SMTPPort, _ = strconv.Atoi(v) // validated by checkPort
		},
	},
	{
		key: "mail_smtp_username",
		doc: "User name for SMTP AUTH PLAIN, sent only after STARTTLS. Leave it empty for a server that needs no authentication.",
		set: func(c *Config, v string) { c.SMTPUsername = v },
	},
	{
		key:    "mail_smtp_password",
		doc:    "Password for SMTP AUTH PLAIN.",
		secret: true,
		set:    func(c *Config, v string) { c.SMTPPassword = v },
	},
	{
		key:   "mail_ses_region",
		doc:   "AWS region of the SES endpoint of `mail = ses`, such as `eu-west-1`: the region where the identity of `mail_from` is verified. Empty takes the region of the AWS SDK's default chain (`AWS_REGION`).",
		check: checkAWSRegion,
		set:   func(c *Config, v string) { c.SESRegion = v },
	},
	{
		key:   "mail_ses_configuration_set",
		doc:   "Name of the SES configuration set that `mail = ses` applies to every message, for its event destinations such as the SNS topic of the bounces and complaints ([sending email](../operations/email.md)). Empty sends without one.",
		check: checkSESConfigurationSet,
		set:   func(c *Config, v string) { c.SESConfigurationSet = v },
	},
	{
		key: "mail_ses_sns_topic_arn",
		doc: "ARN of the SNS topic that SES publishes the bounces and complaints to, `arn:aws:sns:<region>:<account>:<topic>`, with the topic attribute `SignatureVersion` set to `2` ([sending email](../operations/email.md)). " +
			"Setting it opens `POST /mail/events/ses` for the topic's HTTPS subscription, which records the permanent bounces and the complaints as suppressions; empty answers `404` there.",
		check: checkSESSNSTopicARN,
		set:   func(c *Config, v string) { c.SESSNSTopicARN = v },
	},
	{
		key: "captcha",
		doc: "CAPTCHA service that the sign-in and registration forms check. The service receives the visitor's IP address, browser details, and cookies, and the two pages load its script; say so in the instance's privacy policy. Only `none` keeps every request on this server.",
		def: "none",
		choices: []choice{
			{value: "none", doc: "No CAPTCHA; nothing is sent to a third party."},
			{value: "turnstile", doc: "Cloudflare Turnstile."},
			{value: "hcaptcha", doc: "hCaptcha."},
			{value: "recaptcha", doc: "Google reCAPTCHA v2 with the checkbox (not v3 or Enterprise)."},
		},
		set: func(c *Config, v string) { c.Captcha = v },
	},
	{
		key:          "captcha_site_key",
		doc:          "Public site key of the `captcha` service, which the widget on the forms carries.",
		requiredWhen: "when `captcha` is not `none`",
		check:        checkNotBlank,
		set:          func(c *Config, v string) { c.CaptchaSiteKey = v },
	},
	{
		key:          "captcha_secret_key",
		doc:          "Secret key of the `captcha` service, which the server sends with each token to the service's siteverify API. The server does not try the key at start: a key that the service refuses is logged as an error on the first check, and until it is fixed registrations are refused and sign-ins skip the CAPTCHA.",
		secret:       true,
		requiredWhen: "when `captcha` is not `none`",
		check:        checkNotBlank,
		set:          func(c *Config, v string) { c.CaptchaSecretKey = v },
	},
	{
		key:    "vapid_private_key",
		doc:    "VAPID private key of the server's Web Push notifications (RFC 8292): a P-256 private key, 32 bytes in base64url. Generate one with `my config vapid-key`. Without it, the server sends no Web Push and clients do not offer it. Changing it ends every subscription, since browsers subscribe with its public key ([key management](../operations/key-management.md)).",
		secret: true,
		check: func(v string) error {
			_, err := webpush.ParsePrivateKey(v)
			return err
		},
		set: func(c *Config, v string) { c.VAPIDPrivateKey = v },
	},
	{
		key: "profile",
		doc: "Whether this is a production instance. Settings that weaken a security default for development, such as `http_allow_private_networks`, are refused in the `production` profile.",
		def: "production",
		choices: []choice{
			{value: "production", doc: "A production instance."},
			{value: "development", doc: "A development or test instance."},
		},
		set: func(c *Config, v string) { c.Profile = v },
	},
	{
		key: "http_allow_private_networks",
		doc: "Lets outbound HTTP (federation, media, link previews) reach loopback, private, and other non-public addresses and host names, over plain `http` and on any port. For development and tests against local servers only: the server logs a warning at start, and the `production` profile refuses it.",
		def: "false",
		choices: []choice{
			{value: "false", doc: "Only public `https` destinations on ports 443 and 80."},
			{value: "true", doc: "Every destination; requires `profile = development`."},
		},
		set: func(c *Config, v string) { c.HTTPAllowPrivateNetworks = v == "true" },
	},
	{
		key:   "webhook_allowed_destinations",
		doc:   "Destinations on loopback or a private network that the instance's webhooks may reach, such as an automation tool on the same host or in the same VPC: comma-separated host names, IP addresses, and CIDRs such as `n8n.internal, 10.0.0.0/8`. The SSRF guard of outbound HTTP refuses them otherwise; for these destinations alone, and for the webhooks alone, it also allows plain `http` and any port. A host name is allowed whatever it resolves to; an address range allows the URLs that name an address in it and the host names that resolve into it only when they are listed too. Only the operator can change it: the administrators of the web client cannot reach an internal network on their own. Empty allows none.",
		check: checkDestinations,
		set: func(c *Config, v string) {
			c.WebhookAllowedHosts, c.WebhookAllowedPrefixes = parseDestinations(v)
		},
	},
	{
		key:   "login_provider_allowed_destinations",
		doc:   "Destinations on loopback or a private network that the external sign-in providers may be on, such as an OpenID Connect provider in the same VPC: comma-separated host names, IP addresses, and CIDRs such as `keycloak.internal, 10.0.0.0/8`. The issuers whose ID tokens users accept for their own apps may be on them too, so every user who may register an app can have the server read an OpenID Connect discovery document there. The SSRF guard of outbound HTTP refuses them otherwise; for these destinations alone, and for the requests to sign-in providers and those issuers alone, it also allows plain `http` and any port. A host name is allowed whatever it resolves to; an address range allows the URLs that name an address in it and the host names that resolve into it only when they are listed too. Only the operator can change it: the administrators of the web client cannot reach an internal network on their own. Empty allows none.",
		check: checkDestinations,
		set: func(c *Config, v string) {
			c.LoginProviderAllowedHosts, c.LoginProviderAllowedPrefixes = parseDestinations(v)
		},
	},
	{
		key:   "push_allowed_destinations",
		doc:   "For development only: destinations on loopback or a private network that the Web Push sends may reach, such as a fake push service on the same host: comma-separated host names, IP addresses, and CIDRs such as `localhost, 127.0.0.0/8`. The SSRF guard of outbound HTTP refuses them otherwise; for these destinations alone, and for the Web Push sends alone, it also allows any port, still over `https` and without following a redirect. A host name is allowed whatever it resolves to; an address range allows the URLs that name an address in it and the host names that resolve into it only when they are listed too. Every other outbound request keeps the guard. The `production` profile refuses it, and the server logs a warning at start when it is set. Empty allows none.",
		check: checkDestinations,
		set: func(c *Config, v string) {
			c.PushAllowedHosts, c.PushAllowedPrefixes = parseDestinations(v)
		},
	},
	{
		key:   "relay_max_activities_per_hour",
		doc:   "How many activities each relay may bring in per hour. The ones over it are dropped before their posts are fetched, and counted in `my.relay.activities` and on the relays screen. It bounds the fetches, rows, and jobs that a relay costs.",
		def:   "1000",
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.RelayIngestHourlyLimit, _ = strconv.Atoi(v) },
	},
	{
		key:   "billing_sources",
		doc:   "Cloud providers whose usage charges are imported into the instance's costs every 24 hours, comma-separated: `aws` (AWS Cost Explorer, about $0.01 per billed request), `gcp` (the Cloud Billing export to BigQuery, or the Pub/Sub notifications of a budget: `billing_gcp_method`), `cloudflare` (the usage charges of a pay-as-you-go Cloudflare account by product, without plans, taxes, or credits: `billing_cloudflare_account_id`), and `plugin` (a plugin of yours that aggregates any other providers: `plugin_billing_address`). Each import records the charges of the current billing month and of the previous one (through the 15th, or until it is final) by service and charge type, as estimates until the provider closes the month, then final, then corrections; `GET /api/v1/admin/billing_imports` shows the state of the imports. A provider whose adapter is not in this build is refused at start. Credentials come from the SDK's default chain of AWS and Google Cloud, and from `billing_cloudflare_api_token` for Cloudflare ([importing cloud costs](../operations/billing-import.md)). Empty imports nothing.",
		check: checkBillingSources,
		set: func(c *Config, v string) {
			for s := range strings.SplitSeq(v, ",") {
				c.BillingSources = append(c.BillingSources, strings.TrimSpace(s))
			}
		},
	},
	{
		key:   "billing_aws_max_requests_per_day",
		doc:   "How many billed AWS Cost Explorer requests (one per page, $0.01 each) the imports of `billing_sources = aws` may make per UTC day, counting the scheduled imports, their retries, and the imports that an administrator starts. An import with none left calls nothing and is recorded as `request_cap`; the next day's import tries again.",
		def:   strconv.Itoa(defaultBillingAWSRequestsPerDay),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.BillingAWSMaxRequestsPerDay, _ = strconv.Atoi(v) },
	},
	{
		key:   "billing_aws_max_requests_per_month",
		doc:   "How many billed AWS Cost Explorer requests the imports may make per UTC calendar month, the bound of the cost of the imports (the default is $1.20 a month: four imports a day for thirty days). An import with none left calls nothing and is recorded as `request_cap` until the next month.",
		def:   strconv.Itoa(defaultBillingAWSRequestsPerMonth),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.BillingAWSMaxRequestsPerMonth, _ = strconv.Atoi(v) },
	},
	{
		key: "billing_aws_metric",
		doc: "Cost Explorer metric that the imports of `billing_sources = aws` record.",
		def: "NetUnblendedCost",
		choices: []choice{
			{value: "NetUnblendedCost", doc: "The cost after the discounts (Savings Plans, Reserved Instances, private pricing), the closest to the invoice."},
			{value: "UnblendedCost", doc: "The cost before the discounts."},
		},
		set: func(c *Config, v string) { c.BillingAWSMetric = v },
	},
	{
		key: "billing_aws_filter",
		doc: "Which costs of the AWS account the imports of `billing_sources = aws` take. The most accurate is an AWS account that serves this instance alone, with `none`: the taxes and the support fees carry no tag and may fall out of a tag filter ([importing cloud costs](../operations/billing-import.md)).",
		def: "none",
		choices: []choice{
			{value: "none", doc: "Every cost that the credentials can see: the account's own, or, from the management account of an organization, every member account's."},
			{value: "linked_account", doc: "The costs of the member accounts of `billing_aws_linked_accounts` (the `LINKED_ACCOUNT` dimension)."},
			{value: "tag", doc: "The costs of the resources that carry the cost allocation tag `billing_aws_tag`, which must be activated in the Billing console first."},
		},
		set: func(c *Config, v string) { c.BillingAWSFilter = v },
	},
	{
		key:          "billing_aws_tag",
		doc:          "The activated cost allocation tag of `billing_aws_filter = tag`, `key=value` such as `app=my`. A tag shows in the billing data from its activation on, up to 24 hours after it is activated; older costs need a backfill in the Billing console ([importing cloud costs](../operations/billing-import.md)).",
		requiredWhen: "when `billing_aws_filter = tag`",
		check:        checkBillingAWSTag,
		set:          func(c *Config, v string) { c.BillingAWSTag = strings.TrimSpace(v) },
	},
	{
		key:          "billing_aws_linked_accounts",
		doc:          "The 12-digit IDs of the member accounts of `billing_aws_filter = linked_account`, comma-separated. Reading them from a member account needs Linked Account Access, which the management account turns on in the Cost Explorer preferences.",
		requiredWhen: "when `billing_aws_filter = linked_account`",
		check:        checkBillingAWSLinkedAccounts,
		set: func(c *Config, v string) {
			for s := range strings.SplitSeq(v, ",") {
				if s = strings.TrimSpace(s); s != "" {
					c.BillingAWSLinkedAccounts = append(c.BillingAWSLinkedAccounts, s)
				}
			}
		},
	},
	{
		key:   "billing_aws_role_arn",
		doc:   "ARN of an IAM role that the imports of `billing_sources = aws` assume with the Google ID token of the instance's service account (`AssumeRoleWithWebIdentity`, audience: this ARN), for a server on Google Cloud (Cloud Run) without AWS keys. The role trusts the identity provider `accounts.google.com` for the service account ([importing cloud costs](../operations/billing-import.md)). Empty uses the AWS SDK's default chain (the execution role, `AWS_ACCESS_KEY_ID`, the shared files).",
		check: checkBillingAWSRoleARN,
		set:   func(c *Config, v string) { c.BillingAWSRoleARN = v },
	},
	{
		key: "billing_gcp_method",
		doc: "How the imports of `billing_sources = gcp` read the Google Cloud usage charges. The billing months are the invoice months of Cloud Billing, US Pacific calendar months; a month is final from the 5th of the next month on (Pacific time).",
		def: "bigquery",
		choices: []choice{
			{value: "bigquery", doc: "Sum the standard usage cost export of Cloud Billing to BigQuery (`billing_gcp_table`) with one query a day, within the free tier of BigQuery ([importing cloud costs](../operations/billing-import.md))."},
			{value: "budget", doc: "Read the notifications of a monthly Cloud Billing budget from a Pub/Sub pull subscription (`billing_gcp_budget_subscription`) once a day: the budget's estimated total of each month, one line named after the budget, without the services, the charge types, or the export's days ([importing cloud costs](../operations/billing-import.md)). A simple way for an operator without the BigQuery export; free within the free tier of Pub/Sub."},
		},
		set: func(c *Config, v string) { c.BillingGCPMethod = v },
	},
	{
		key:          "billing_gcp_table",
		doc:          "The table of the standard usage cost export of Cloud Billing to BigQuery, `project.dataset.table` such as `my-project.billing_export.gcp_billing_export_v1_012345_6789AB_CDEF01`. The service account of the server needs `roles/bigquery.dataViewer` on its dataset ([importing cloud costs](../operations/billing-import.md)).",
		requiredWhen: "when `billing_sources` includes `gcp` and `billing_gcp_method = bigquery`",
		check:        checkBillingGCPTable,
		set:          func(c *Config, v string) { c.BillingGCPTable = strings.TrimSpace(v) },
	},
	{
		key:   "billing_gcp_query_project",
		doc:   "The Google Cloud project that runs the BigQuery queries of `billing_gcp_method = bigquery` and is billed for their bytes; the service account of the server needs `roles/bigquery.jobUser` on it. Empty uses the project of `billing_gcp_table`.",
		check: checkBillingGCPProject,
		set:   func(c *Config, v string) { c.BillingGCPQueryProject = strings.TrimSpace(v) },
	},
	{
		key:   "billing_gcp_projects",
		doc:   "Google Cloud project IDs, comma-separated, whose costs the imports of `billing_gcp_method = bigquery` take (`project.id` of the export). Empty takes every cost of the billing account. The taxes and the other charges of the invoice that carry no project may fall out of this filter ([importing cloud costs](../operations/billing-import.md)).",
		check: checkBillingGCPProjects,
		set: func(c *Config, v string) {
			for s := range strings.SplitSeq(v, ",") {
				if s = strings.TrimSpace(s); s != "" {
					c.BillingGCPProjects = append(c.BillingGCPProjects, s)
				}
			}
		},
	},
	{
		key:   "billing_gcp_label",
		doc:   "A label `key=value`, such as `app=my`, whose resources' costs the imports of `billing_gcp_method = bigquery` take (`labels` of the export). Empty takes the costs with or without labels. The taxes and the costs of resources without the label fall out of this filter.",
		check: checkBillingGCPLabel,
		set:   func(c *Config, v string) { c.BillingGCPLabel = strings.TrimSpace(v) },
	},
	{
		key:   "billing_gcp_max_bytes_billed",
		doc:   "The `maximumBytesBilled` of each BigQuery query of `billing_gcp_method = bigquery`, in bytes: a query that would bill more fails as `bytes_cap` and bills nothing. The default, 1 GiB, keeps a query a day well within the free tier of 1 TiB a month, which the billing account shares with its other uses; BigQuery bills at least 10 MB a query.",
		def:   strconv.FormatInt(defaultBillingGCPMaxBytesBilled, 10),
		check: checkPositiveInt64,
		set:   func(c *Config, v string) { c.BillingGCPMaxBytesBilled, _ = strconv.ParseInt(v, 10, 64) },
	},
	{
		key:          "billing_gcp_budget_subscription",
		doc:          "The pull subscription of the Pub/Sub topic of a monthly Cloud Billing budget that `billing_gcp_method = budget` reads, `projects/{project}/subscriptions/{subscription}`. The imports acknowledge a notification once a later one of its budget and month replaces it or once its month is final and no longer imported, and keep the latest of each month imported, so the subscription needs a message retention of at least 14 days (31 recommended) and must not be read by anything else. The service account of the server needs `roles/pubsub.subscriber` on it ([importing cloud costs](../operations/billing-import.md)).",
		requiredWhen: "when `billing_sources` includes `gcp` and `billing_gcp_method = budget`",
		check:        checkBillingGCPSubscription,
		set:          func(c *Config, v string) { c.BillingGCPBudgetSubscription = strings.TrimSpace(v) },
	},
	{
		key:          "billing_cloudflare_account_id",
		doc:          "The Cloudflare account whose usage charges `billing_sources = cloudflare` imports: its account ID, 32 hexadecimal digits, on the account's overview in the dashboard. Only a pay-as-you-go account has them; an Enterprise contract account fails as `not_enabled` ([importing cloud costs](../operations/billing-import.md)).",
		requiredWhen: "when `billing_sources` includes `cloudflare`",
		check:        checkBillingCloudflareAccountID,
		set:          func(c *Config, v string) { c.BillingCloudflareAccountID = strings.TrimSpace(v) },
	},
	{
		key:          "billing_cloudflare_api_token",
		doc:          "An API token of the account of `billing_cloudflare_account_id` that the Cloudflare imports read with. Give it the account permission Billing Read and nothing else: the imports only read. Use a token of its own rather than one that also edits DNS or Workers; the server never reads `CLOUDFLARE_API_TOKEN` ([importing cloud costs](../operations/billing-import.md)).",
		requiredWhen: "when `billing_sources` includes `cloudflare`",
		secret:       true,
		set:          func(c *Config, v string) { c.BillingCloudflareAPIToken = strings.TrimSpace(v) },
	},
	{
		key: "exchange_rates",
		doc: "Where the exchange rates come from that convert the costs and the income to the instance setting `finance_base_currency`. Only this setting chooses it: the admin screen and the instance settings do not.",
		def: "native",
		choices: []choice{
			{value: "native", doc: "The holders of the `manage_finance` permission enter each rate on the admin screen, effective from a date (today unless they choose an earlier one); each entry is recorded in the audit log."},
			{value: "plugin", doc: "The `exchange_rate` plugin at `plugin_exchange_rate_address` supplies the rates, asked at start and each UTC day while `finance_base_currency` is set; nobody can enter one by hand."},
		},
		set: func(c *Config, v string) { c.ExchangeRates = v },
	},
	{
		key: "payments",
		doc: "The payment provider of the supporters: local users subscribe to paid plans on its hosted checkout (PAY.JP: the server's own checkout page), and the roles of the plans follow the state of their payments. Only one provider is active on a server; switching to another one needs the subscribers to subscribe again. The provider calls `POST /payments/webhooks/{provider}` (signed or carrying the account's token, at most 1 MiB, recorded once per event), and a reconciliation reads its lists every `payments_reconcile_interval`. Card details never reach the server. An administrator still enables the supporters and sets up the plans on the admin screen.",
		def: "none",
		choices: []choice{
			{value: "none", doc: "No payments: the webhook endpoint and the reconciliation do not run."},
			{value: "stripe", doc: "Stripe Billing: Checkout in subscription mode and the customer portal, with `payments_stripe_secret_key` and `payments_stripe_webhook_secret` ([payments with Stripe](../operations/payments-stripe.md))."},
			{value: "payjp", doc: "PAY.JP on its API v1: plans and subscriptions of PAY.JP, with the server's own checkout and card pages that load payjp.js, with `payments_payjp_secret_key`, `payments_payjp_public_key`, and `payments_payjp_webhook_token` ([payments with PAY.JP](../operations/payments-payjp.md)). JPY only."},
			{value: "fake", doc: "Test builds only: a stand-in provider for end-to-end tests and demonstrations that keeps its side in the server's memory and serves its own checkout page, where paying records the subscription as paid without any money moving. Only a binary built with the build tag `e2e_fakes` has it, and that binary refuses it unless `profile = development`; released binaries and images never have it ([contributing guide](../../CONTRIBUTING.md#build-tags)). It needs no other setting."},
		},
		set: func(c *Config, v string) { c.PaymentsProvider = v },
	},
	{
		key:          "payments_stripe_secret_key",
		doc:          "The API key of the Stripe account of `payments = stripe`: a restricted key (`rk_test_` / `rk_live_`) with the permissions of [payments with Stripe](../operations/payments-stripe.md), or a secret key (`sk_test_` / `sk_live_`). Its prefix sets the mode: a test key charges nothing, and the webhook endpoint refuses live events with it (and test events with a live key).",
		secret:       true,
		requiredWhen: "when `payments = stripe`",
		check:        checkStripeSecretKey,
		set:          func(c *Config, v string) { c.PaymentsStripeSecretKey = v },
	},
	{
		key:          "payments_stripe_webhook_secret",
		doc:          "The signing secret (`whsec_`) of the webhook endpoint `https://<domain>/payments/webhooks/stripe` that the operator registers on Stripe's dashboard, or of `stripe listen` for local tests. While a secret is rolled, Stripe signs with the old and the new one, so one is enough.",
		secret:       true,
		requiredWhen: "when `payments = stripe`",
		check:        checkStripeWebhookSecret,
		set:          func(c *Config, v string) { c.PaymentsStripeWebhookSecret = v },
	},
	{
		key:          "payments_payjp_secret_key",
		doc:          "The secret key (`sk_test_` / `sk_live_`) of the PAY.JP account of `payments = payjp`. Its prefix sets the mode: a test key charges nothing, and the webhook endpoint refuses live events with it (and test events with a live key). The server also signs the URLs of its checkout and card pages with a key derived from it, so a new secret key ends the pages open at the time.",
		secret:       true,
		requiredWhen: "when `payments = payjp`",
		check:        checkPayjpSecretKey,
		set:          func(c *Config, v string) { c.PaymentsPayjpSecretKey = v },
	},
	{
		key:          "payments_payjp_public_key",
		doc:          "The public key (`pk_test_` / `pk_live_`) of the PAY.JP account of `payments = payjp`, of the mode of `payments_payjp_secret_key`, which the server's checkout and card pages give payjp.js.",
		requiredWhen: "when `payments = payjp`",
		check:        checkPayjpPublicKey,
		set:          func(c *Config, v string) { c.PaymentsPayjpPublicKey = v },
	},
	{
		key:          "payments_payjp_webhook_token",
		doc:          "The webhook token (`whook_`) of the PAY.JP account in the mode of `payments_payjp_secret_key`, which PAY.JP sends in `X-Payjp-Webhook-Token` to `https://<domain>/payments/webhooks/payjp`. Test and live mode have different tokens.",
		secret:       true,
		requiredWhen: "when `payments = payjp`",
		check:        checkPayjpWebhookToken,
		set:          func(c *Config, v string) { c.PaymentsPayjpWebhookToken = v },
	},
	{
		key:   "payments_reconcile_interval",
		doc:   "How often the reconciliation with `payments` runs: it reads the provider's changes since the previous run, the checkouts in progress, the money movements, and a sweep of every subscription, and corrects what the webhooks missed. A Go duration from `15m` to `168h`; raise it, or `payments_reconcile_max_requests`, when the runs often stop at the cap.",
		def:   "6h",
		check: checkReconcileInterval,
		set:   func(c *Config, v string) { c.PaymentsReconcileInterval, _ = time.ParseDuration(v) },
	},
	{
		key:   "payments_reconcile_max_requests",
		doc:   "How many requests one reconciliation sends to `payments`, a page of a list counting as one. A run that reaches it records where it stopped and a continuation picks up the rest a minute later. The provider's adapter also keeps the requests within its rate limits.",
		def:   strconv.Itoa(supporters.DefaultReconcileMaxRequests),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.PaymentsReconcileMaxRequests, _ = strconv.Atoi(v) },
	},
	{
		key: "payments_account_shared",
		doc: "Whether other instances use the account of `payments` too. The webhooks and the reconciliation act only on this instance's subscriptions and tips either way; this setting decides what the import of the income keeps.",
		def: "false",
		choices: []choice{
			{value: "false", doc: "The account is this instance's: every money movement of the account is its income, those of no subscription or tip of its own (fees of the account, other subscriptions) of unknown source."},
			{value: "true", doc: "The account is shared: the income keeps only the payments of this instance's subscriptions and tips with their refunds and chargebacks, and leaves out the other instances' movements and the fees of the account."},
		},
		set: func(c *Config, v string) { c.PaymentsAccountShared = v == "true" },
	},
	{
		key:   "translator_libretranslate_url",
		doc:   "The base URL of the LibreTranslate server of the translation provider `libretranslate`, such as `https://libretranslate.com` or a server you run on a private address, such as `http://libretranslate:5000`; `http:` is accepted on any host. Setting it registers the provider, which the instance setting `translation_providers` then enables.",
		check: func(v string) error { return libretranslate.CheckURL(strings.TrimSpace(v)) },
		set:   func(c *Config, v string) { c.TranslatorLibreTranslateURL = strings.TrimSpace(v) },
	},
	{
		key:    "translator_libretranslate_api_key",
		doc:    "The API key of the LibreTranslate server of `translator_libretranslate_url`, when the server requires one, as `libretranslate.com` does. The server sends it with each translation and never shows it to clients.",
		secret: true,
		check:  checkNotBlank,
		set:    func(c *Config, v string) { c.TranslatorLibreTranslateAPIKey = strings.TrimSpace(v) },
	},
	{
		key:    "translator_deepl_api_key",
		doc:    "The authentication key of DeepL's API, which makes DeepL a translation provider that `translation_providers` can enable as `deepl` ([translation](../operations/translation.md#deepl)). A key of the free plan ends in `:fx`; DeepL may keep the text that the free plan translates.",
		secret: true,
		check:  checkNotBlank,
		set:    func(c *Config, v string) { c.TranslatorDeepLAPIKey = strings.TrimSpace(v) },
	},
	{
		key:    "translator_deepl_url",
		doc:    "The `https:` URL of DeepL's API that the server calls, such as a proxy in front of it; `http:` is accepted for localhost only.",
		defDoc: "`https://api-free.deepl.com` for a key of the free plan, `https://api.deepl.com` otherwise",
		check:  checkVoiceHTTPURL,
		set:    func(c *Config, v string) { c.TranslatorDeepLURL = strings.TrimRight(v, "/") },
	},
	{
		key:   "translator_google_project",
		doc:   "The Google Cloud project that the translations of the provider `google`, Google Cloud Translation, are billed to; the Cloud Translation API must be enabled in it, and the service account of the server needs `roles/cloudtranslate.user` on it. Setting it registers the provider, which the instance setting `translation_providers` enables; credentials come from Application Default Credentials ([translation providers](../operations/translation.md#google-cloud-translation)). Empty registers no such provider.",
		check: checkTranslatorGoogleProject,
		set:   func(c *Config, v string) { c.TranslatorGoogleProject = strings.TrimSpace(v) },
	},
	{
		key:    "translator_google_location",
		doc:    "The location of the requests of the provider `google`: `global`, or a location of Cloud Translation such as `us-central1` (`projects/{project}/locations/{location}`). Not every location serves the general translation model; see Google's list of the locations of Cloud Translation.",
		defDoc: "`global`",
		check:  checkTranslatorGoogleLocation,
		set:    func(c *Config, v string) { c.TranslatorGoogleLocation = strings.TrimSpace(v) },
	},
	{
		key:   "translator_aws_region",
		doc:   "The AWS region of Amazon Translate, such as `us-east-1`. Setting it registers Amazon Translate as the translation provider `aws`, which the instance setting `translation_providers` enables ([translation providers](../operations/translation.md#amazon-translate)); the credentials come from the AWS SDK's default chain, such as the execution role. Empty registers no such provider.",
		check: checkTranslatorAWSRegion,
		set:   func(c *Config, v string) { c.TranslatorAWSRegion = v },
	},
	{
		key: "translator_fake",
		doc: "Test builds only: registers the stand-in translation provider `fake`, which the instance setting `translation_providers` then enables, for end-to-end tests and demonstrations. It calls no service: it puts the target language before each text, as `[ja] Hello`, and fails as a provider that is down when a text contains `[translation-fails]`.",
		def: "false",
		choices: []choice{
			{value: "false", doc: "No such provider."},
			{value: "true", doc: "The provider `fake`. Only a binary built with the build tag `e2e_fakes` has it, and that binary refuses it unless `profile = development`; released binaries and images never have it ([contributing guide](../../CONTRIBUTING.md#build-tags))."},
		},
		set: func(c *Config, v string) { c.TranslatorFake = v == "true" },
	},
	{
		key: "search",
		doc: "The search engine of the full-text search of statuses. The search of accounts and hashtags uses the database and does not depend on this setting.",
		def: "none",
		choices: []choice{
			{value: "none", doc: "No full-text search: the server connects to no engine and enqueues no search job, and `GET /api/v1/instance` tells clients that the search is not available."},
			{value: "fake", doc: "Test builds only: a stand-in index in the server's memory, for end-to-end tests and demonstrations. Only a binary built with the build tag `e2e_fakes` has it, and that binary refuses it unless `profile = development`; released binaries and images never have it ([contributing guide](../../CONTRIBUTING.md#build-tags)). It needs no other setting."},
			{value: "elasticsearch", doc: "An Elasticsearch cluster, version 8 or later, at `search_elasticsearch_url`, with `search_elasticsearch_api_key` or `search_elasticsearch_username` and `search_elasticsearch_password` when it has security on. The server creates and upgrades the index itself ([search engines](../operations/search-engines.md#elasticsearch))."},
			{value: "opensearch", doc: "An OpenSearch cluster, or a domain of Amazon OpenSearch Service, at `search_opensearch_url` ([search engines](../operations/search-engines.md#opensearch)). The server creates its index at start."},
			{value: "meilisearch", doc: "A Meilisearch server (self-hosted or Meilisearch Cloud) at `search_meilisearch_url`, with `search_meilisearch_api_key`. The server creates the index `search_meilisearch_index` and its settings."},
			{value: "plugin", doc: "A plugin of yours (`plugin_search_address`), for an engine that the server has no built-in support for, such as Groonga or an index built with Sudachi. The plugin receives the text, author, visibility, and language of the posts that the index holds and the queries of signed-in people, and returns post IDs only ([plugins](../operations/plugins.md#searching-posts), [search protocol](../plugins/search.md))."},
		},
		set: func(c *Config, v string) { c.Search = v },
	},
	{
		key:          "search_elasticsearch_url",
		doc:          "The URL of the REST API of the Elasticsearch cluster of `search = elasticsearch`, such as `https://search.internal.example:9200`, without credentials, query, or fragment; a path is kept, for a proxy that serves the API under one. Use `https:` whenever the server sends credentials over a network that others share.",
		requiredWhen: "when `search = elasticsearch`",
		check:        checkSearchURL,
		set:          func(c *Config, v string) { c.SearchElasticsearchURL = strings.TrimSpace(v) },
	},
	{
		key:    "search_elasticsearch_api_key",
		doc:    "The API key of `search = elasticsearch`, the `encoded` value that Elasticsearch returns when it creates the key, sent as `Authorization: ApiKey <key>`. Set it or `search_elasticsearch_username` and `search_elasticsearch_password`, not both; with neither, the server sends no credentials.",
		secret: true,
		check:  checkNotBlank,
		set:    func(c *Config, v string) { c.SearchElasticsearchAPIKey = strings.TrimSpace(v) },
	},
	{
		key:   "search_elasticsearch_username",
		doc:   "The user of `search = elasticsearch` for basic authentication, with `search_elasticsearch_password`, when `search_elasticsearch_api_key` is not set.",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.SearchElasticsearchUsername = strings.TrimSpace(v) },
	},
	{
		key:          "search_elasticsearch_password",
		doc:          "The password of `search_elasticsearch_username`.",
		secret:       true,
		requiredWhen: "when `search_elasticsearch_username` is set",
		check:        checkNotBlank,
		set:          func(c *Config, v string) { c.SearchElasticsearchPassword = v },
	},
	{
		key:    "search_elasticsearch_index",
		doc:    "The name of the alias that the index of `search = elasticsearch` lives behind; the server names the index behind it from this name with a suffix, such as `my-statuses-v1`. Up to 200 lowercase letters, digits, `-`, `_`, or `.`, starting with a letter or digit. Give each server that shares a cluster its own name.",
		defDoc: "`my-statuses`",
		check:  checkElasticsearchIndex,
		set:    func(c *Config, v string) { c.SearchElasticsearchIndex = strings.TrimSpace(v) },
	},
	{
		key:   "search_elasticsearch_index_settings_file",
		doc:   "JSON file of the settings of each index that the server creates for `search = elasticsearch`, one object such as `{\"number_of_shards\": 1, \"number_of_replicas\": 0, \"analysis\": {...}}`: the analysis, the shards, the replicas, and any other index setting. It must define the analyzer `my_text`, which analyzes the posts, and may define `my_text_search`, which then analyzes the words of the queries. Empty uses the built-in settings, which need no plugin. The server reads it at start; after a change, it creates a new empty index and `my search rebuild` must fill it ([search engines](../operations/search-engines.md#tuning-the-analysis-of-elasticsearch)).",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.SearchElasticsearchIndexSettingsFile = strings.TrimSpace(v) },
	},
	{
		key:   "search_elasticsearch_tls_ca_file",
		doc:   "PEM file of the certificate authorities that the TLS certificate of `search_elasticsearch_url` chains to, such as the `http_ca.crt` that Elasticsearch generates when it starts with security on. Empty uses the system roots; it needs an `https:` URL.",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.SearchElasticsearchTLSCAFile = strings.TrimSpace(v) },
	},
	{
		key:          "search_opensearch_url",
		doc:          "The URL of the REST API of the OpenSearch cluster of `search = opensearch`, such as `https://search.example.org:9200`, with no credentials, query, or fragment; a path is kept, for a cluster behind a reverse proxy.",
		requiredWhen: "when `search = opensearch`",
		check:        checkSearchURL,
		set:          func(c *Config, v string) { c.SearchOpenSearchURL = v },
	},
	{
		key:    "search_opensearch_index",
		doc:    "The name of the alias of the index of `search = opensearch`. The server keeps the documents in the index named after it with the version of its mapping, such as `my-statuses-v1`, and points the alias at it. Lowercase letters, digits, `-`, and `_`, starting with a letter or a digit.",
		defDoc: "`my-statuses`",
		check:  checkSearchIndexName,
		set:    func(c *Config, v string) { c.SearchOpenSearchIndex = v },
	},
	{
		key: "search_opensearch_index_settings_file",
		doc: "The path of a JSON file whose object the server uses as the `settings` of every index of `search = opensearch` that it creates: the analysis, the shards, the replicas, and any other index setting. It must define the analyzers `my_text`, of the text of the posts, and `my_text_search`, of the queries ([tuning the analysis](../operations/search-engines.md#tuning-the-analysis-of-opensearch)). Empty uses the built-in settings. A change of the file takes effect at the next start, in a new empty index, so it needs a rebuild of the index.",
		set: func(c *Config, v string) { c.SearchOpenSearchIndexSettingsFile = v },
	},
	{
		key:   "search_opensearch_username",
		doc:   "The user of the HTTP Basic authentication of `search = opensearch`, such as a user of the OpenSearch security plugin or the master user of an Amazon OpenSearch Service domain with fine-grained access control. Empty sends no credentials. It excludes `search_opensearch_aws_signing`.",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.SearchOpenSearchUsername = strings.TrimSpace(v) },
	},
	{
		key:          "search_opensearch_password",
		doc:          "The password of `search_opensearch_username`.",
		secret:       true,
		requiredWhen: "when `search_opensearch_username` is set",
		check:        checkNotBlank,
		set:          func(c *Config, v string) { c.SearchOpenSearchPassword = v },
	},
	{
		key: "search_opensearch_aws_signing",
		doc: "Whether the server signs the requests of `search = opensearch` with AWS Signature Version 4, as a domain of Amazon OpenSearch Service with an IAM access policy needs. The credentials come from the AWS SDK's default chain: the environment, the shared files, the execution role.",
		def: "off",
		choices: []choice{
			{value: "off", doc: "No signing."},
			{value: "es", doc: "Sign for a domain of Amazon OpenSearch Service (the service name `es`) in `search_opensearch_aws_region`. OpenSearch Serverless (`aoss`) is not supported."},
		},
		set: func(c *Config, v string) { c.SearchOpenSearchAWSSigning = v },
	},
	{
		key:    "search_opensearch_aws_region",
		doc:    "The AWS region of the domain of `search_opensearch_aws_signing = es`, such as `us-east-1`.",
		defDoc: "the region of the AWS SDK's default chain (`AWS_REGION`)",
		check:  checkNotBlank,
		set:    func(c *Config, v string) { c.SearchOpenSearchAWSRegion = strings.TrimSpace(v) },
	},
	{
		key:          "search_meilisearch_url",
		doc:          "The base URL of the Meilisearch server of `search = meilisearch`, such as `https://meilisearch.example.org` or `http://meilisearch:7700` on a private network. It holds no credentials: the key goes in `search_meilisearch_api_key`.",
		requiredWhen: "when `search = meilisearch`",
		check:        checkMeilisearchURL,
		set:          func(c *Config, v string) { c.SearchMeilisearchURL = v },
	},
	{
		key:    "search_meilisearch_api_key",
		doc:    "The master key of the Meilisearch server, or an API key with the actions `search`, `documents.add`, `documents.get`, `documents.delete`, `indexes.create`, `indexes.get`, `indexes.delete`, `settings.update`, and `tasks.get` on `search_meilisearch_index`. Empty sends no key, for a server without a master key.",
		secret: true,
		set:    func(c *Config, v string) { c.SearchMeilisearchAPIKey = strings.TrimSpace(v) },
	},
	{
		key:    "search_meilisearch_index",
		doc:    "The uid of the Meilisearch index of the posts, which the server creates when it does not exist: letters, digits, hyphens, and underscores. Servers that share a Meilisearch server need different ones.",
		defDoc: "`my-statuses`",
		check:  checkMeilisearchIndex,
		set:    func(c *Config, v string) { c.SearchMeilisearchIndex = v },
	},
	{
		key: "search_meilisearch_index_settings_file",
		doc: "The path of a JSON object of Meilisearch index settings, to tune the engine: `rankingRules` (which must start with `sort`), `typoTolerance`, `stopWords`, `synonyms`, `dictionary`, `separatorTokens`, `nonSeparatorTokens`, `localizedAttributes`, `proximityPrecision`, `pagination`, and the like. The server sets `searchableAttributes`, `displayedAttributes`, `filterableAttributes`, and `sortableAttributes` itself and refuses a file that sets them. A setting the file leaves out takes the server's default. The server reads the file at start and sends the settings when they differ from what the index has. Empty uses the server's defaults.",
		set: func(c *Config, v string) { c.SearchMeilisearchIndexSettingsFile = v },
	},
	{
		key: "voice",
		doc: "How the voice chat rooms connect their participants. With `off`, the voice chat API answers 404, the web client shows no voice chat, and the other `voice_*` settings are not checked at start.",
		def: "off",
		choices: []choice{
			{value: "off", doc: "No voice chat."},
			{value: "p2p", doc: "The browsers connect to each other, with the STUN servers of `voice_stun_urls`; the server only relays what they send to set up the connections. The server gives the browsers the TURN servers of `voice_turn` (coturn or Cloudflare) with short-lived credentials. `voice_max_participants` may be at most 50. Without STUN and TURN, which the server warns about at start, only browsers on the same network connect."},
			{value: "sfu", doc: "The server's own media nodes carry the audio: each browser connects to the node that holds its room, at `voice_sfu_public_url`, and the node forwards the audio of the speakers to the participants. The processes with `role = all` or `sfu` run a node; the `web` and `worker` roles place the rooms on the nodes. The browsers may use the TURN servers of `voice_turn`; `voice_ice_transport_policy = relay` is refused. The build tag `no_voice_sfu` leaves the nodes out, and the server then does not start with it."},
		},
		set: func(c *Config, v string) { c.Voice = v },
	},
	{
		key:   "voice_max_participants",
		doc:   "The most people a room may hold, from 2 to 500 and at most 50 with `voice = p2p`: the default and the bound of the maximum that the host of each room sets. A join beyond a room's maximum is refused. With `p2p` every speaker sends their audio to every other participant, so a larger room needs more upload bandwidth of each speaker.",
		def:   strconv.Itoa(defaultVoiceMaxParticipants),
		check: checkVoiceMaxParticipants,
		set:   func(c *Config, v string) { c.VoiceMaxParticipants, _ = strconv.Atoi(v) },
	},
	{
		key:   "voice_max_room_duration",
		doc:   "The longest a room stays open, a Go duration such as `4h`; a room that reaches it is ended. `0` sets no limit.",
		def:   defaultVoiceMaxRoomDuration,
		check: checkNonNegativeDuration,
		set:   func(c *Config, v string) { c.VoiceMaxRoomDuration, _ = time.ParseDuration(v) },
	},
	{
		key:   "voice_max_open_rooms",
		doc:   "How many rooms may be open on the server at the same time; opening one more is refused. `0` sets no limit.",
		def:   strconv.Itoa(defaultVoiceMaxOpenRooms),
		check: checkNonNegativeInt,
		set:   func(c *Config, v string) { c.VoiceMaxOpenRooms, _ = strconv.Atoi(v) },
	},
	{
		key:   "voice_stun_urls",
		doc:   "The STUN servers with which the browsers of `voice = p2p` find their public addresses (a media node of `voice = sfu` has a public address and needs none), comma-separated `stun:` or `stuns:` URLs such as `stun:stun.example.org:3478`. Empty uses none.",
		check: checkVoiceURLs("stun", "stuns"),
		set:   func(c *Config, v string) { c.VoiceSTUNURLs = splitList(v) },
	},
	{
		key: "voice_turn",
		doc: "The TURN server that relays the audio of `voice = p2p` and `voice = sfu` for browsers that cannot reach the other browsers or the media node directly, with short-lived credentials for each participant. The server checks the setting at start and gives the browsers the TURN servers of coturn or Cloudflare.",
		def: "none",
		choices: []choice{
			{value: "none", doc: "No TURN server: browsers behind strict NATs or firewalls may not connect."},
			{value: "coturn", doc: "A coturn server at `voice_turn_coturn_urls`, with its `static-auth-secret` in `voice_turn_coturn_secret`."},
			{value: "cloudflare", doc: "Cloudflare's TURN service, with `voice_turn_cloudflare_key_id` and `voice_turn_cloudflare_api_token`; the server asks it for the credentials of each participant."},
		},
		set: func(c *Config, v string) { c.VoiceTURN = v },
	},
	{
		key:          "voice_turn_coturn_urls",
		doc:          "The URLs of the coturn server of `voice_turn = coturn`, comma-separated `turn:` or `turns:` URLs such as `turn:turn.example.org:3478?transport=udp, turns:turn.example.org:5349`.",
		requiredWhen: "when `voice = p2p` or `sfu` and `voice_turn = coturn`",
		check:        checkVoiceURLs("turn", "turns"),
		set:          func(c *Config, v string) { c.VoiceTURNURLs = splitList(v) },
	},
	{
		key:          "voice_turn_coturn_secret",
		doc:          "The `static-auth-secret` of the coturn server of `voice_turn = coturn`, which signs the short-lived credentials that the server gives the participants.",
		secret:       true,
		requiredWhen: "when `voice = p2p` or `sfu` and `voice_turn = coturn`",
		check:        checkNotBlank,
		set:          func(c *Config, v string) { c.VoiceTURNSecret = v },
	},
	{
		key:          "voice_turn_cloudflare_key_id",
		doc:          "The ID of the TURN key of `voice_turn = cloudflare`, from Cloudflare's dashboard.",
		requiredWhen: "when `voice = p2p` or `sfu` and `voice_turn = cloudflare`",
		check:        checkNotBlank,
		set:          func(c *Config, v string) { c.VoiceTURNCloudflareKeyID = strings.TrimSpace(v) },
	},
	{
		key:          "voice_turn_cloudflare_api_token",
		doc:          "The API token of the TURN key of `voice_turn = cloudflare`, with which the server asks Cloudflare for the credentials of each participant.",
		secret:       true,
		requiredWhen: "when `voice = p2p` or `sfu` and `voice_turn = cloudflare`",
		check:        checkNotBlank,
		set:          func(c *Config, v string) { c.VoiceTURNCloudflareAPIToken = v },
	},
	{
		key:   "voice_turn_credential_ttl",
		doc:   "How long the TURN credentials of a participant stay valid, a Go duration; the web client asks for new ones before they expire. With `voice_turn = cloudflare` it may be at most `48h`.",
		def:   "6h",
		check: checkPositiveDuration,
		set:   func(c *Config, v string) { c.VoiceTURNCredentialTTL, _ = time.ParseDuration(v) },
	},
	{
		key: "voice_ice_transport_policy",
		doc: "Which connections the browsers of `voice = p2p` make. `voice = sfu` refuses `relay`: the browsers connect only to the media node, so the participants never learn each other's IP addresses, and relaying would only add TURN traffic.",
		def: "all",
		choices: []choice{
			{value: "all", doc: "Direct connections where possible and the TURN server otherwise; the participants of a room may learn each other's IP addresses."},
			{value: "relay", doc: "Only through the TURN server, which hides the participants' IP addresses from each other; needs `voice_turn`."},
		},
		set: func(c *Config, v string) { c.VoiceICETransportPolicy = v },
	},
	{
		key:   "voice_sfu_udp_port",
		doc:   "The UDP port on which a media node of `voice = sfu` receives the audio of every session (one port for all of them).",
		def:   strconv.Itoa(defaultVoiceSFUUDPPort),
		check: checkVoiceSFUPort,
		set:   func(c *Config, v string) { c.VoiceSFUUDPPort, _ = strconv.Atoi(v) },
	},
	{
		key:   "voice_sfu_tcp_port",
		doc:   "The TCP port on which a media node of `voice = sfu` receives the audio of the browsers that cannot use UDP (ICE over TCP).",
		def:   strconv.Itoa(defaultVoiceSFUTCPPort),
		check: checkVoiceSFUPort,
		set:   func(c *Config, v string) { c.VoiceSFUTCPPort, _ = strconv.Atoi(v) },
	},
	{
		key:    "voice_sfu_public_ip",
		doc:    "The public IP address of a media node of `voice = sfu` behind NAT, which the node gives the browsers as its address.",
		defDoc: "the node's own address",
		check:  checkIPAddress,
		set:    func(c *Config, v string) { c.VoiceSFUPublicIP = strings.TrimSpace(v) },
	},
	{
		key:    "voice_sfu_public_url",
		doc:    "The `wss:` URL of a media node of `voice = sfu` that the browsers connect to, such as `wss://sfu1.example.org/voice/sfu`; `ws:` is accepted for localhost only. Each node of several has its own.",
		defDoc: "`wss://<host>/voice/sfu` (`ws:` when `web_origin` is plain HTTP on `host`)",
		check:  checkVoiceWebSocketURL,
		set:    func(c *Config, v string) { c.VoiceSFUPublicURL = v },
	},
	{
		key:   "voice_sfu_node_capacity",
		doc:   "How many participants a media node of `voice = sfu` holds. A room on the node reserves its maximum, and a room goes only to a node with room for its maximum.",
		def:   strconv.Itoa(defaultVoiceSFUNodeCapacity),
		check: checkPositiveInt,
		set:   func(c *Config, v string) { c.VoiceSFUNodeCapacity, _ = strconv.Atoi(v) },
	},
	{
		key:    "voice_sfu_origins",
		doc:    "Comma-separated `wss:` origins of the media nodes of `voice = sfu` that are not on `host`, such as `wss://*.sfu.example.org`, which the web client may connect to (its Content Security Policy); a host may start with `*.` for every node under a domain. A node on `host` needs none.",
		defDoc: "none",
		check:  checkVoiceSFUOrigins,
		set:    func(c *Config, v string) { c.VoiceSFUOrigins = splitList(v) },
	},
	{
		key:   "dead_job_retention",
		doc:   "How long a dead job (a job that failed for good or used up its attempts) is kept after it failed, for an operator to inspect and requeue it; the hourly purge then deletes it. A Go duration such as `720h` (30 days).",
		def:   "720h",
		check: checkPositiveDuration,
		set:   func(c *Config, v string) { c.DeadJobRetention, _ = time.ParseDuration(v) },
	},
	{
		key:   "job_attempt_retention",
		doc:   "How long the record of a job's run that did not succeed (a retry, or the run that made it a dead job) is kept after the run, for the queue dashboard of the admin screen; the hourly purge then deletes it. Successful runs are not recorded. A Go duration such as `720h` (30 days).",
		def:   "720h",
		check: checkPositiveDuration,
		set:   func(c *Config, v string) { c.JobAttemptRetention, _ = time.ParseDuration(v) },
	},
	{
		key:   "dynamic_client_unredeemed_retention",
		doc:   "How long a dynamically registered OAuth client (RFC 7591, `POST /oauth/register`) may wait for the exchange of its first authorization code: the hourly clean-up deletes a client that is older than this and had no code exchanged. From 30 days on, `dynamic_client_idle_retention` decides instead, because exchanged codes are purged by then. A Go duration such as `24h`.",
		def:   "24h",
		check: checkPositiveDuration,
		set:   func(c *Config, v string) { c.DynamicClientUnredeemedTTL, _ = time.ParseDuration(v) },
	},
	{
		key:   "dynamic_client_idle_retention",
		doc:   "How long a dynamically registered OAuth client without a usable token may go unused before the hourly clean-up deletes it. Until the last use of a token is recorded, the time the client's newest token was issued stands for it. A Go duration such as `2160h` (90 days).",
		def:   "2160h",
		check: checkPositiveDuration,
		set:   func(c *Config, v string) { c.DynamicClientIdleTTL, _ = time.ParseDuration(v) },
	},
	{
		key: "metrics_exporter",
		doc: "Where the service metrics go: the request, federation, delivery, job, and stream metrics, named after the OpenTelemetry semantic conventions or with the prefix `my.`. Labels never carry a remote domain, an account, a URL, or a client IP.",
		def: "none",
		choices: []choice{
			{value: "none", doc: "No metrics exporter; measuring costs next to nothing. The job `metrics.snapshot` still writes the instance-wide gauges every 15 minutes as one `metrics snapshot` log line. On Cloud Run the platform's metrics and log-based metrics made from the log lines stand in for them."},
			{value: "prometheus", doc: "The Prometheus text format at `GET /metrics` on `metrics_listen`, a listener of its own, for a Prometheus-compatible server (and KEDA) to scrape; for self-hosted instances."},
			{value: "otlp", doc: "OTLP over HTTP (protobuf) to an OpenTelemetry Collector, configured by the standard environment variables `OTEL_EXPORTER_OTLP_ENDPOINT` (default `http://localhost:4318`), `OTEL_EXPORTER_OTLP_HEADERS`, and `OTEL_METRIC_EXPORT_INTERVAL` (default 60 seconds), with the credentials of `otlp_auth`."},
			{value: "emf", doc: "CloudWatch Embedded Metric Format lines, which CloudWatch Logs turns into metrics; for AWS (ECS). The log line that ends each request and job carries its duration metrics, and the other measurements are written on standard output, one line per label set, at the end of each request and job. Requests in progress and open streams are not written."},
		},
		set: func(c *Config, v string) { c.MetricsExporter = v },
	},
	{
		key:   "metrics_listen",
		doc:   "TCP address, as `host:port`, of the listener that serves `GET /metrics` when `metrics_exporter = prometheus`, apart from `listen`. It has no authentication: keep it on loopback or a private network, or protect it with the network or a proxy.",
		def:   "127.0.0.1:9464",
		check: checkListen,
		set:   func(c *Config, v string) { c.MetricsListen = v },
	},
	{
		key:   "metrics_emf_namespace",
		doc:   "CloudWatch namespace of the metrics of `metrics_exporter = emf`.",
		def:   "my",
		check: checkNotBlank,
		set:   func(c *Config, v string) { c.MetricsEMFNamespace = v },
	},
	{
		key:   "metrics_emf_dimensions",
		doc:   "Labels that become CloudWatch dimensions with `metrics_exporter = emf`, comma-separated, such as `my.surface, my.role`, or `service.namespace` (the instance's `host`), which every line carries; the other labels stay fields of the log line. CloudWatch bills every combination of dimension values as a metric, so the deployment template chooses them. Empty makes every metric one series per namespace.",
		check: checkLabelKeys,
		set: func(c *Config, v string) {
			for k := range strings.SplitSeq(v, ",") {
				c.MetricsEMFDimensions = append(c.MetricsEMFDimensions, strings.TrimSpace(k))
			}
		},
	},
	{
		key: "logs_exporter",
		doc: "Where the log lines go, and in which shape. Every line carries `request_id` or `job_id`, and `trace_id` and `span_id` inside a trace, whatever this setting.",
		def: LogsStderr,
		choices: []choice{
			{value: LogsStderr, doc: "JSON lines on standard error, which the platform or a log collector of the operator gathers."},
			{value: LogsGCP, doc: "The same lines with the fields of Cloud Logging's structured logging, for Cloud Run: the trace fields that link a line to its trace in Cloud Trace (`logging.googleapis.com/trace`, `spanId`, and `trace_sampled`), and the request of each access line as `httpRequest`, without the query, the client IP, or the User-Agent."},
			{value: LogsOTLP, doc: "OpenTelemetry log records over OTLP over HTTP (protobuf, gzip) to an OpenTelemetry Collector or another receiver, configured by the standard environment variables `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` or `OTEL_EXPORTER_OTLP_ENDPOINT` (default `http://localhost:4318`) and `OTEL_EXPORTER_OTLP_HEADERS`, with the credentials of `otlp_auth`. Each record carries the attributes of the line and the trace and span of its context. The lines written before the exporter is ready, such as a startup failure, and the records that it fails to send go to standard error as JSON lines."},
		},
		set: func(c *Config, v string) { c.LogsExporter = v },
	},
	{
		key: "traces_exporter",
		doc: "Where the distributed traces go: the spans of the HTTP requests, the job runs (each the root of a new trace linked to the request that enqueued it), the transactions and queries, the deliveries, and the outbound requests. Span attributes never carry an account, a URL or a path, a client IP, a User-Agent, an SQL text, or an error message; the outbound requests carry the destination's host name. No outbound request carries a `traceparent`, and an incoming `traceparent` is taken only from `trusted_proxies`.",
		def: "none",
		choices: []choice{
			{value: "none", doc: "No spans; tracing costs next to nothing. The log lines still carry `trace_id` and `span_id` of a `traceparent` from `trusted_proxies`, which correlates them with the platform's traces (Cloud Run)."},
			{value: "otlp", doc: "OTLP over HTTP (protobuf, gzip) to an OpenTelemetry Collector or another receiver, configured by the standard environment variables `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` or `OTEL_EXPORTER_OTLP_ENDPOINT` (default `http://localhost:4318`) and `OTEL_EXPORTER_OTLP_HEADERS`, with the credentials of `otlp_auth`. On Google Cloud the server can send to Cloud Trace itself with `otlp_auth = google`; for X-Ray, send to a collector next to it, which signs the requests ([running the server](../operations/running.md))."},
		},
		set: func(c *Config, v string) { c.TracesExporter = v },
	},
	{
		key:   "traces_sample_ratio",
		doc:   "Share of the traces recorded with `traces_exporter = otlp`, from `0` to `1`, among the requests and jobs without a sampled parent: a request follows the sampling of a `traceparent` from `trusted_proxies`, and a job is recorded when the request that enqueued it was. The default records about 1,000 traces a day of an instance that serves 100,000 requests a day.",
		def:   "0.01",
		check: checkRatio,
		set:   func(c *Config, v string) { c.TracesSampleRatio, _ = strconv.ParseFloat(v, 64) },
	},
	{
		key: "traces_flush",
		doc: "When the spans of `traces_exporter = otlp` are sent.",
		def: "batch",
		choices: []choice{
			{value: "batch", doc: "In batches, every few seconds, in the background; for processes that keep running (self-hosted)."},
			{value: "unit", doc: "Also at the end of every recorded HTTP request and job, before it returns, which delays a recorded request by a round trip to the receiver; for the platforms that throttle or freeze an idle instance (Cloud Run with request-based billing). A request that is not recorded sends nothing."},
		},
		set: func(c *Config, v string) { c.TracesFlush = v },
	},
	{
		key: "errors_exporter",
		doc: "Where the error reports also go: the panics, the errors behind a 5xx response or a job that used up its retries, the startup failures, and the uncaught errors of the web client, each with its stack and a fingerprint that groups its repeats. The log line of each report and the error groups in the database are kept whatever this setting.",
		def: "none",
		choices: []choice{
			{value: "none", doc: "Only the log line and the error groups in the database."},
			{value: "sentry", doc: "Also to a Sentry-compatible service at `errors_sentry_dsn`: Sentry (hosted or self-hosted), GlitchTip, or Datadog Error Tracking."},
			{value: "otlp", doc: "Also as OpenTelemetry log records of exceptions (event name `exception`) over OTLP/HTTP (protobuf, gzip), to the endpoint of the standard environment variables `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` or `OTEL_EXPORTER_OTLP_ENDPOINT` (default `http://localhost:4318`) with `OTEL_EXPORTER_OTLP_HEADERS` and the credentials of `otlp_auth`. Whether the receiving backend groups them as errors depends on the backend; for Sentry, GlitchTip, and Datadog use `sentry`."},
		},
		set: func(c *Config, v string) { c.ErrorsExporter = v },
	},
	{
		key:          "errors_sentry_dsn",
		doc:          "DSN of the project that receives the error reports of `errors_exporter = sentry`, as the service shows it, such as `https://<key>@o0.ingest.sentry.io/<project>`.",
		secret:       true,
		requiredWhen: "when `errors_exporter` is `sentry`",
		check:        checkNotBlank,
		set:          func(c *Config, v string) { c.ErrorsSentryDSN = v },
	},
	{
		key:    "errors_environment",
		doc:    "Name of the environment that every error report carries, such as `staging`, to tell the reports of several deployments apart: up to 64 letters, digits, dots, hyphens, and underscores.",
		defDoc: "the value of `profile`",
		check:  checkEnvironmentName,
		set:    func(c *Config, v string) { c.ErrorsEnvironment = v },
	},
	{
		key: "otlp_auth",
		doc: "How the server authenticates to the receiver of every OTLP export: the metrics, traces, logs, and error reports of `metrics_exporter`, `traces_exporter`, `logs_exporter`, and `errors_exporter` set to `otlp`. The endpoint and the resource attributes stay those of the standard environment variables. It has no effect when no exporter is `otlp`.",
		def: OTLPAuthNone,
		choices: []choice{
			{value: OTLPAuthNone, doc: "No credentials of the server's own; `OTEL_EXPORTER_OTLP_HEADERS` can still carry a static header, for a collector next to the server."},
			{value: OTLPAuthGoogle, doc: "The access token of the service account that the process runs as, from Google Cloud's metadata server, as an `Authorization: Bearer` header, fetched again before it expires; for Google's OTLP endpoint `https://telemetry.googleapis.com` on Cloud Run. The service account needs a role that lets it write each exported signal. Outside Google Cloud, where there is no metadata server, the server fails to start."},
		},
		set: func(c *Config, v string) { c.OTLPAuth = v },
	},
	{
		key:   "pprof_listen",
		doc:   "TCP address, as `host:port`, of a listener that serves the Go runtime's profiles (heap, allocations, goroutines, CPU, execution trace, and the blocking and mutex contention that `?seconds=N` samples for N seconds) under `/debug/pprof/`, for `go tool pprof`, apart from `listen`. Empty opens no such listener. It has no authentication, and a profile shows the internals of the process and costs CPU while it is taken: keep it on loopback, and reach it through a tunnel. The `production` profile warns when it is not on a loopback address.",
		check: checkListen,
		set:   func(c *Config, v string) { c.PprofListen = v },
	},
}

// pprofChecks keeps the profiles off the other listeners of the process.
func pprofChecks(vals map[string]string) []Issue {
	l := vals["pprof_listen"]
	switch {
	case l == "":
	case l == effectiveListen(vals):
		return []Issue{{Key: "pprof_listen", Message: "must differ from listen: the profiles are never served on the public listener"}}
	case l == vals["tls_http_listen"] && vals["tls"] != "" && vals["tls"] != TLSOff && Role(vals["role"]).ServesAPI():
		return []Issue{{Key: "pprof_listen", Message: "must differ from tls_http_listen"}}
	case l == vals["metrics_listen"] && vals["metrics_exporter"] == "prometheus":
		return []Issue{{Key: "pprof_listen", Message: "must differ from metrics_listen"}}
	}
	return nil
}

// crossChecks rejects missing conditional settings and contradictory combinations.
// vals holds every setting that passed its own validation; present holds every
// setting that was given a non-empty value, valid or not.
func crossChecks(vals map[string]string, present map[string]bool) []Issue {
	issues := pluginChecks(vals, present)
	if vals["key_manager"] == "local" {
		if !present["kek"] {
			issues = append(issues, Issue{Key: "kek", Missing: true, Message: "required when key_manager is local"})
		}
	} else if vals["key_manager"] != "" && vals["key_manager"] != "plugin" && !present["kms_key"] {
		issues = append(issues, Issue{Key: "kms_key", Missing: true, Message: "required when key_manager is gcpkms or awskms"})
	}
	issues = append(issues, kmsKeyChecks(vals)...)
	if prev, ok := vals["kms_key_previous"]; ok {
		seen := map[string]bool{vals["kms_key"]: true}
		for k := range strings.SplitSeq(prev, ",") {
			k = strings.TrimSpace(k)
			if seen[k] {
				issues = append(issues, Issue{Key: "kms_key_previous", Message: "must not repeat a key or contain the current kms_key"})
				break
			}
			seen[k] = true
		}
	}
	if prev, ok := vals["kek_previous"]; ok {
		seen := map[string]bool{}
		if kek, ok := vals["kek"]; ok {
			seen[kek] = true
		}
		for k := range strings.SplitSeq(prev, ",") {
			k = strings.TrimSpace(k)
			if seen[k] {
				issues = append(issues, Issue{Key: "kek_previous", Message: "must not repeat a key or contain the current kek"})
				break
			}
			seen[k] = true
		}
	}
	if vals["blob"] == "s3" && !present["blob_s3_bucket"] {
		issues = append(issues, Issue{Key: "blob_s3_bucket", Missing: true, Message: "required when blob is s3"})
	}
	if vals["blob"] == "gcs" && !present["blob_gcs_bucket"] {
		issues = append(issues, Issue{Key: "blob_gcs_bucket", Missing: true, Message: "required when blob is gcs"})
	}
	if present["blob_s3_access_key_id"] && !present["blob_s3_secret_access_key"] {
		issues = append(issues, Issue{Key: "blob_s3_secret_access_key", Missing: true, Message: "required when blob_s3_access_key_id is set"})
	}
	if present["blob_s3_secret_access_key"] && !present["blob_s3_access_key_id"] {
		issues = append(issues, Issue{Key: "blob_s3_access_key_id", Missing: true, Message: "required when blob_s3_secret_access_key is set"})
	}
	if vals["kv"] == "valkey" && !present["valkey_url"] {
		issues = append(issues, Issue{Key: "valkey_url", Missing: true, Message: "required when kv is valkey"})
	} else if vals["stream"] == "valkey" && !present["valkey_url"] {
		issues = append(issues, Issue{Key: "valkey_url", Missing: true, Message: "required when stream is valkey"})
	}
	if db, ok := vals["database"]; ok && vals["stream"] == "postgres" && db != "postgres" {
		issues = append(issues, Issue{Key: "stream", Message: "postgres requires database = postgres, not " + db})
	}
	if vals["stream"] == "sns" {
		for _, k := range []string{"stream_sns_topic_arn", "stream_sns_queue_prefix"} {
			if !present[k] {
				issues = append(issues, Issue{Key: k, Missing: true, Message: "required when stream is sns"})
			}
		}
	}
	if vals["stream"] == "pubsub" {
		for _, k := range []string{"stream_pubsub_topic", "stream_pubsub_subscription_prefix"} {
			if !present[k] {
				issues = append(issues, Issue{Key: k, Missing: true, Message: "required when stream is pubsub"})
			}
		}
	}
	if vals["stream"] == "nats" && !present["stream_nats_url"] {
		issues = append(issues, Issue{Key: "stream_nats_url", Missing: true, Message: "required when stream is nats"})
	}
	if vals["valkey_tls_ca_file"] != "" && vals["valkey_url"] != "" && !strings.HasPrefix(vals["valkey_url"], "valkeys://") && !strings.HasPrefix(vals["valkey_url"], "rediss://") {
		issues = append(issues, Issue{Key: "valkey_tls_ca_file", Message: "needs a valkeys:// or rediss:// valkey_url"})
	}
	if mail, ok := vals["mail"]; ok && mail != "none" && !present["mail_from"] {
		issues = append(issues, Issue{Key: "mail_from", Missing: true, Message: "required when mail is not none"})
	}
	if vals["mail"] == "smtp" && !present["mail_smtp_host"] {
		issues = append(issues, Issue{Key: "mail_smtp_host", Missing: true, Message: "required when mail is smtp"})
	}
	if captcha, ok := vals["captcha"]; ok && captcha != "none" {
		for _, k := range []string{"captcha_site_key", "captcha_secret_key"} {
			if !present[k] {
				issues = append(issues, Issue{Key: k, Missing: true, Message: "required when captcha is not none"})
			}
		}
	}
	if vals["payments"] == "stripe" {
		for _, k := range []string{"payments_stripe_secret_key", "payments_stripe_webhook_secret"} {
			if !present[k] {
				issues = append(issues, Issue{Key: k, Missing: true, Message: "required when payments is stripe"})
			}
		}
	}
	if vals["payments"] == "payjp" {
		for _, k := range []string{"payments_payjp_secret_key", "payments_payjp_public_key", "payments_payjp_webhook_token"} {
			if !present[k] {
				issues = append(issues, Issue{Key: k, Missing: true, Message: "required when payments is payjp"})
			}
		}
		sk, pk := vals["payments_payjp_secret_key"], vals["payments_payjp_public_key"]
		if present["payments_payjp_secret_key"] && present["payments_payjp_public_key"] && strings.HasPrefix(sk, "sk_live_") != strings.HasPrefix(pk, "pk_live_") {
			issues = append(issues, Issue{Key: "payments_payjp_public_key", Message: "must be of the mode of payments_payjp_secret_key (both test or both live)"})
		}
	}
	issues = append(issues, voiceChecks(vals, present)...)
	issues = append(issues, searchElasticsearchChecks(vals, present)...)
	issues = append(issues, searchOpenSearchChecks(vals, present)...)
	issues = append(issues, searchMeilisearchChecks(vals, present)...)
	if vals["errors_exporter"] == "sentry" && !present["errors_sentry_dsn"] {
		issues = append(issues, Issue{Key: "errors_sentry_dsn", Missing: true, Message: "required when errors_exporter is sentry"})
	}
	if vals["billing_aws_filter"] == "tag" && !present["billing_aws_tag"] {
		issues = append(issues, Issue{Key: "billing_aws_tag", Missing: true, Message: "required when billing_aws_filter is tag"})
	}
	if vals["billing_aws_filter"] == "linked_account" && !present["billing_aws_linked_accounts"] {
		issues = append(issues, Issue{Key: "billing_aws_linked_accounts", Missing: true, Message: "required when billing_aws_filter is linked_account"})
	}
	if slices.Contains(splitList(vals["billing_sources"]), "gcp") && cmp.Or(vals["billing_gcp_method"], "bigquery") == "bigquery" && !present["billing_gcp_table"] {
		issues = append(issues, Issue{Key: "billing_gcp_table", Missing: true, Message: "required when billing_sources includes gcp and billing_gcp_method is bigquery"})
	}
	if slices.Contains(splitList(vals["billing_sources"]), "gcp") && vals["billing_gcp_method"] == "budget" && !present["billing_gcp_budget_subscription"] {
		issues = append(issues, Issue{Key: "billing_gcp_budget_subscription", Missing: true, Message: "required when billing_sources includes gcp and billing_gcp_method is budget"})
	}
	for _, key := range []string{"billing_cloudflare_account_id", "billing_cloudflare_api_token"} {
		if slices.Contains(splitList(vals["billing_sources"]), "cloudflare") && !present[key] {
			issues = append(issues, Issue{Key: key, Missing: true, Message: "required when billing_sources includes cloudflare"})
		}
	}
	if vals["payments"] == "fake" && vals["profile"] != "development" {
		issues = append(issues, Issue{Key: "payments", Message: "fake is refused in the production profile: it records payments as paid without any money moving; set profile = development"})
	}
	if vals["mail"] == "fake" && vals["profile"] != "development" {
		issues = append(issues, Issue{Key: "mail", Message: "fake is refused in the production profile: it sends nothing and writes each message to the log; set profile = development"})
	}
	if vals["search"] == "fake" && vals["profile"] != "development" {
		issues = append(issues, Issue{Key: "search", Message: "fake is refused in the production profile: it is an index in memory for tests; set profile = development"})
	}
	if vals["translator_fake"] == "true" && vals["profile"] != "development" {
		issues = append(issues, Issue{Key: "translator_fake", Message: "true is refused in the production profile: the provider fake translates nothing; set profile = development"})
	}
	if vals["http_allow_private_networks"] == "true" && vals["profile"] != "development" {
		issues = append(issues, Issue{Key: "http_allow_private_networks", Message: "true is refused in the production profile; set profile = development"})
	}
	if vals["push_allowed_destinations"] != "" && vals["profile"] != "development" {
		issues = append(issues, Issue{Key: "push_allowed_destinations", Message: "is refused in the production profile; set profile = development"})
	}
	issues = append(issues, tlsChecks(vals, present)...)
	if vals["metrics_exporter"] == "prometheus" && vals["metrics_listen"] != "" && vals["metrics_listen"] == effectiveListen(vals) {
		issues = append(issues, Issue{Key: "metrics_listen", Message: "must differ from listen: the metrics are never served on the public listener"})
	}
	issues = append(issues, pprofChecks(vals)...)
	if vals["queue"] == "inline" && vals["role"] != "" && vals["role"] != string(RoleAll) {
		issues = append(issues, Issue{Key: "queue", Message: fmt.Sprintf("inline runs jobs in the enqueuing process and requires role = all, not %s", vals["role"])})
	}
	issues = append(issues, databaseAcquireTimeoutChecks(vals, present)...)
	issues = append(issues, wakerQueueChecks(vals, present)...)
	issues = append(issues, workerJobTypeChecks(vals)...)
	issues = append(issues, workerJobConcurrencyChecks(vals)...)
	issues = append(issues, queueRouteChecks(vals)...)
	if present["translator_libretranslate_api_key"] && !present["translator_libretranslate_url"] {
		issues = append(issues, Issue{Key: "translator_libretranslate_url", Missing: true, Message: "required when translator_libretranslate_api_key is set"})
	}
	return issues
}

func checkNotBlank(v string) error {
	if strings.TrimSpace(v) == "" {
		return errors.New("must not be blank")
	}
	return nil
}

// checkEnvironmentName accepts the environment names that the error trackers take: 1 to 64
// letters, digits, dots, hyphens, and underscores.
func checkEnvironmentName(v string) error {
	if len(v) > 64 || strings.Trim(v, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-") != "" {
		return errors.New("must be up to 64 letters, digits, dots, hyphens, and underscores, such as staging")
	}
	return nil
}

func checkRatio(v string) error {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || f < 0 || f > 1 {
		return errors.New("must be a number from 0 to 1, for example 0.01")
	}
	return nil
}

// billingSourceNames are the values of billing_sources (ADR-0068).
var billingSourceNames = []string{"aws", "gcp", "cloudflare", "plugin"}

// The defaults of the AWS request caps (ADR-0068 §4); finance.DefaultAWSRequestsPerDay and
// _PerMonth are the same.
const (
	defaultBillingAWSRequestsPerDay   = 4
	defaultBillingAWSRequestsPerMonth = 120
)

// checkBillingSources accepts comma-separated names of billingSourceNames, each once.
func checkBillingSources(v string) error {
	seen := map[string]bool{}
	for s := range strings.SplitSeq(v, ",") {
		s = strings.TrimSpace(s)
		if !slices.Contains(billingSourceNames, s) {
			return fmt.Errorf("%q is not a billing source; use aws, gcp, cloudflare, or plugin, comma-separated", s)
		}
		if tag, ok := excludedValues["billing_sources"][s]; ok {
			return excludedError(s, tag)
		}
		if seen[s] {
			return fmt.Errorf("%q is listed twice", s)
		}
		seen[s] = true
	}
	return nil
}

// defaultBillingGCPMaxBytesBilled is the default maximumBytesBilled of a BigQuery query, 1 GiB
// (ADR-0068 §4).
const defaultBillingGCPMaxBytesBilled int64 = 1 << 30

// splitList splits a comma-separated value, dropping the blanks.
func splitList(v string) []string {
	var out []string
	for s := range strings.SplitSeq(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func checkPositiveInt64(v string) error {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return fmt.Errorf("must be a whole number from 1 to %d", int64(math.MaxInt64))
	}
	return nil
}

func checkPositiveInt(v string) error {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 || n > math.MaxInt32 {
		return fmt.Errorf("must be a whole number from 1 to %d", math.MaxInt32)
	}
	return nil
}

// checkStripeSecretKey accepts the prefixes of Stripe's secret and restricted keys, which set
// the mode (ADR-0074 §5); publishable keys (pk_) are refused.
func checkStripeSecretKey(v string) error {
	for _, p := range []string{"sk_test_", "rk_test_", "sk_live_", "rk_live_"} {
		if strings.HasPrefix(v, p) && len(v) > len(p) {
			return nil
		}
	}
	return errors.New("must be a Stripe secret key (sk_test_, sk_live_) or restricted key (rk_test_, rk_live_)")
}

func checkStripeWebhookSecret(v string) error {
	if !strings.HasPrefix(v, "whsec_") || len(v) == len("whsec_") {
		return errors.New("must be a Stripe webhook signing secret (whsec_)")
	}
	return nil
}

func checkPayjpSecretKey(v string) error {
	for _, p := range []string{"sk_test_", "sk_live_"} {
		if strings.HasPrefix(v, p) && len(v) > len(p) {
			return nil
		}
	}
	return errors.New("must be a PAY.JP secret key (sk_test_, sk_live_)")
}

func checkPayjpPublicKey(v string) error {
	for _, p := range []string{"pk_test_", "pk_live_"} {
		if strings.HasPrefix(v, p) && len(v) > len(p) {
			return nil
		}
	}
	return errors.New("must be a PAY.JP public key (pk_test_, pk_live_)")
}

func checkPayjpWebhookToken(v string) error {
	if !strings.HasPrefix(v, "whook_") || len(v) == len("whook_") {
		return errors.New("must be a PAY.JP webhook token (whook_)")
	}
	return nil
}

func checkReconcileInterval(v string) error {
	d, err := time.ParseDuration(v)
	if err != nil || d < supporters.MinReconcileInterval || d > supporters.MaxReconcileInterval {
		return fmt.Errorf("must be a Go duration from %s to %s", supporters.MinReconcileInterval, supporters.MaxReconcileInterval)
	}
	return nil
}

// DefaultDatabaseAcquireTimeout is the default of database_acquire_timeout: the server's write
// timeout, after which a request that waited could not answer anyway. A job gives up no attempt
// for it, so the bound fails nothing that could still have succeeded.
const DefaultDatabaseAcquireTimeout = 60 * time.Second

// checkAcquireTimeout accepts a duration of 0 or more: 0 waits without a limit.
func checkAcquireTimeout(v string) error {
	if d, err := time.ParseDuration(v); err != nil || d < 0 {
		return errors.New("must be a Go duration of 0 or more, for example 60s; 0 waits without a limit")
	}
	return nil
}

// databaseAcquireTimeoutChecks refuses database_acquire_timeout where nothing can wait for a
// connection: only the pool of database = postgres has a limit that a process reaches.
func databaseAcquireTimeoutChecks(vals map[string]string, present map[string]bool) []Issue {
	if db := cmp.Or(vals["database"], "sqlite"); present["database_acquire_timeout"] && db != "postgres" {
		return []Issue{{Key: "database_acquire_timeout", Message: "works only with database = postgres, not " + db + ", which has no limit on connections to wait for"}}
	}
	return nil
}

func checkPositiveDuration(v string) error {
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return errors.New("must be a positive Go duration, for example 24h or 90m")
	}
	return nil
}

// checkDomain accepts a lower-case DNS name with an optional port.
func checkDomain(v string) error {
	errSyntax := errors.New("must be a domain name with an optional :port, without scheme or path")
	if strings.ContainsAny(v, "/?#@") {
		return errSyntax
	}
	name := v
	if strings.Contains(v, ":") {
		h, p, err := net.SplitHostPort(v)
		if err != nil {
			return errSyntax
		}
		if err := checkPort(p); err != nil {
			return err
		}
		name = h
	}
	if name != strings.ToLower(name) {
		return errors.New("must be lower case")
	}
	if net.ParseIP(name) != nil {
		return errors.New("must be a domain name, not an IP address")
	}
	if len(name) > 253 {
		return errors.New("must be at most 253 characters")
	}
	for label := range strings.SplitSeq(name, ".") {
		if !validLabel(label) {
			return errSyntax
		}
	}
	return nil
}

func validLabel(l string) bool {
	if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
		return false
	}
	for _, r := range l {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// checkSourceURL accepts an absolute https URL or a mailto: URI with an address, the two ways of offering the source
// that AGPL-3.0 section 13 leaves to the operator.
func checkSourceURL(v string) error {
	const msg = "must be an absolute https URL without user info or fragment, or a mailto: URI with an email address"
	u, err := url.Parse(v)
	if err != nil || u.Fragment != "" {
		return errors.New(msg)
	}
	switch u.Scheme {
	case "https":
		if u.Host == "" || u.User != nil {
			return errors.New(msg)
		}
	case "mailto":
		// mailto:alice@example.org[?subject=...]: the address is the opaque part, without "//".
		to, err := url.PathUnescape(u.Opaque)
		if err != nil || u.Host != "" || !strings.Contains(to, "@") {
			return errors.New(msg)
		}
	default:
		return errors.New(msg)
	}
	return nil
}

// checkStatusPageURL accepts an absolute https URL without user info or fragment.
func checkStatusPageURL(v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return errors.New("must be an absolute https URL without user info or fragment")
	}
	return nil
}

// MaxMaintenanceMessage is the most characters maintenance_message may have (ADR-0088 §9).
const MaxMaintenanceMessage = 2000

// MaxRetryAfter is the longest a maintenance response asks clients to wait (ADR-0088 §10).
const MaxRetryAfter = 24 * time.Hour

func checkMaintenanceServerName(v string) error {
	if strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > 200 || strings.ContainsFunc(v, unicode.IsControl) {
		return errors.New("must be at most 200 characters on one line and not blank")
	}
	return nil
}

func checkMaintenanceMessage(v string) error {
	if !utf8.ValidString(v) || utf8.RuneCountInString(v) > MaxMaintenanceMessage {
		return fmt.Errorf("must be at most %d characters", MaxMaintenanceMessage)
	}
	return nil
}

func checkRFC3339(v string) error {
	if _, err := time.Parse(time.RFC3339, v); err != nil {
		return errors.New("must be an RFC 3339 time, such as 2026-10-24T03:00:00Z")
	}
	return nil
}

func checkRetryAfter(v string) error {
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Second || d > MaxRetryAfter {
		return errors.New("must be a Go duration from 1s to 24h, for example 10m")
	}
	return nil
}

func checkOrigin(v string) error {
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || v != u.Scheme+"://"+u.Host {
		return errors.New("must be an origin: http or https, a host, and an optional port, without path or trailing slash")
	}
	if u.Host != strings.ToLower(u.Host) {
		return errors.New("must be lower case")
	}
	return nil
}

// checkMediaOrigin accepts an origin that is https, or http on a loopback host.
func checkMediaOrigin(v string) error {
	if err := checkOrigin(v); err != nil {
		return err
	}
	u, _ := url.Parse(v)
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return errors.New("must be https; http is accepted only for localhost, 127.0.0.1, or [::1]")
	}
	return nil
}

// isLoopbackHost reports whether host is localhost or a loopback IP address.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func checkListen(v string) error {
	_, p, err := net.SplitHostPort(v)
	if err != nil {
		return errors.New("must be host:port, for example :8080 or 127.0.0.1:8080")
	}
	return checkPort(p)
}

// checkLabelKeys accepts comma-separated metric label keys such as my.surface.
func checkLabelKeys(v string) error {
	for k := range strings.SplitSeq(v, ",") {
		k = strings.TrimSpace(k)
		if k == "" || strings.Trim(k, "abcdefghijklmnopqrstuvwxyz0123456789._") != "" {
			return errors.New("must be comma-separated label keys of lower-case letters, digits, dots, and underscores, such as my.surface")
		}
	}
	return nil
}

func checkPort(p string) error {
	n, err := strconv.Atoi(p)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("port %q must be a number from 1 to 65535", p)
	}
	return nil
}

func checkKEK(v string) error {
	b, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return errors.New("must be standard base64")
	}
	if len(b) != kekSize {
		return fmt.Errorf("must decode to %d bytes, got %d", kekSize, len(b))
	}
	return nil
}

// awsRegion matches the name of an AWS region, such as us-east-1 or us-gov-west-1.
var awsRegion = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]+$`)

// checkAWSRegion accepts the name of an AWS region.
func checkAWSRegion(v string) error {
	if !awsRegion.MatchString(v) {
		return errors.New("must be an AWS region such as eu-west-1")
	}
	return nil
}

// s3Bucket matches a bucket name of Amazon S3, R2, and Cloud Storage: 3 to 222 lower-case
// letters, digits, dots, hyphens, and underscores, starting and ending with a letter or digit.
var s3Bucket = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,220}[a-z0-9]$`)

// checkBlobPrefix accepts the prefix of the object names of a blob store.
func checkBlobPrefix(v string) error {
	if err := blob.ValidatePrefix(v); err != nil {
		return errors.New("must be empty or segments of letters, digits, `.`, `_`, and `-` that end with `/` (`tenant-a/`), at most 256 bytes")
	}
	return nil
}

// checkS3Bucket accepts the name of a bucket.
func checkS3Bucket(v string) error {
	if !s3Bucket.MatchString(v) {
		return errors.New("must be a bucket name: 3 to 222 lower-case letters, digits, dots, hyphens, and underscores")
	}
	return nil
}

// s3Region matches the region of an S3-compatible service: an AWS region, or a name such as
// auto (R2, Cloud Storage) or garage.
var s3Region = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// checkS3Region accepts the region of an S3-compatible service.
func checkS3Region(v string) error {
	if !s3Region.MatchString(v) {
		return errors.New("must be a region such as eu-west-1 or auto: lower-case letters, digits, and hyphens")
	}
	return nil
}

// sesConfigurationSet matches the name of an SES configuration set: at most 64 letters,
// digits, hyphens, and underscores.
var sesConfigurationSet = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// checkSESConfigurationSet accepts the name of an SES configuration set.
func checkSESConfigurationSet(v string) error {
	if !sesConfigurationSet.MatchString(v) {
		return errors.New("must be at most 64 letters, digits, hyphens, and underscores")
	}
	return nil
}

// checkSESSNSTopicARN accepts the ARN of an SNS topic.
func checkSESSNSTopicARN(v string) error {
	_, err := mailevents.ParseTopicARN(v)
	return err
}

// checkBareAddress accepts an email address without a display name or angle brackets.
func checkBareAddress(v string) error {
	a, err := mail.ParseAddress(v)
	if err != nil || a.Name != "" || a.Address != v {
		return errors.New("must be a bare email address such as noreply@example.com")
	}
	return nil
}

// checkHostName accepts a lower-case DNS name or an IP address, without a port.
func checkHostName(v string) error {
	if net.ParseIP(v) != nil {
		return nil
	}
	if v != strings.ToLower(v) {
		return errors.New("must be lower case")
	}
	if len(v) > 253 {
		return errors.New("must be at most 253 characters")
	}
	for label := range strings.SplitSeq(v, ".") {
		if !validLabel(label) {
			return errors.New("must be a host name or an IP address, without scheme or port")
		}
	}
	return nil
}

// maxKMSKeyLen is the longest kms_key: a key ID is at most 255 bytes, and its kind prefix
// ("gcpkms:" or "awskms:") takes 7 of them.
const maxKMSKeyLen = 255 - len("gcpkms:")

func checkKMSKey(v string) error {
	if strings.TrimSpace(v) != v || v == "" || strings.ContainsAny(v, ", ") {
		return errors.New("must be a key name without spaces or commas")
	}
	if len(v) > maxKMSKeyLen {
		return fmt.Errorf("must be at most %d bytes, got %d", maxKMSKeyLen, len(v))
	}
	return nil
}

// kmsKeyChecks checks kms_key and kms_key_previous against the KMS that reads them: that of
// key_manager, or with key_manager = local, the KMS that the first of their names belongs to,
// which only decrypts; every name must then belong to that KMS. A Cloud KMS key is a CryptoKey
// resource name, which starts with "projects/"; any other name is of AWS KMS.
func kmsKeyChecks(vals map[string]string) []Issue {
	kindOf := func(name string) string {
		if strings.HasPrefix(name, "projects/") {
			return "gcpkms"
		}
		return "awskms"
	}
	var names [][2]string // setting, name
	if k, ok := vals["kms_key"]; ok {
		names = append(names, [2]string{"kms_key", k})
	}
	if prev, ok := vals["kms_key_previous"]; ok {
		for k := range strings.SplitSeq(prev, ",") {
			names = append(names, [2]string{"kms_key_previous", strings.TrimSpace(k)})
		}
	}
	kind := vals["key_manager"]
	if kind == "local" && len(names) > 0 {
		kind = kindOf(names[0][1])
	}
	var issues []Issue
	for _, n := range names {
		var err error
		switch {
		case vals["key_manager"] == "local" && kindOf(n[1]) != kind:
			err = errors.New("must be a key of the same KMS as the first of kms_key and kms_key_previous, to decrypt with it")
		case kind == "gcpkms":
			err = checkGCPKMSKeyName(n[1])
		case kind == "awskms":
			err = checkAWSKMSKeyName(n[1])
		}
		if err != nil {
			issues = append(issues, Issue{Key: n[0], Message: fmt.Sprintf("%q %s", n[1], err)})
		}
	}
	return issues
}

func checkPreviousKMSKeys(v string) error {
	for i, k := range strings.Split(v, ",") {
		if err := checkKMSKey(strings.TrimSpace(k)); err != nil {
			return fmt.Errorf("key #%d %w", i+1, err)
		}
	}
	return nil
}

func checkPreviousKEKs(v string) error {
	for i, k := range strings.Split(v, ",") {
		if err := checkKEK(strings.TrimSpace(k)); err != nil {
			return fmt.Errorf("key #%d %w", i+1, err)
		}
	}
	return nil
}

// parseProxy parses one entry of trusted_proxies: a CIDR, or an address as its single-address
// prefix. IPv4-mapped IPv6 entries are unmapped, like the addresses they are compared with.
func parseProxy(v string) (netip.Prefix, error) {
	if strings.Contains(v, "/") {
		p, err := netip.ParsePrefix(v)
		if err != nil {
			return netip.Prefix{}, err
		}
		if a := p.Addr(); a.Is4In6() {
			bits := p.Bits() - 96
			if bits < 0 {
				return netip.Prefix{}, errors.New("an IPv4-mapped prefix must be at least /96")
			}
			p = netip.PrefixFrom(a.Unmap(), bits)
		}
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(v)
	if err != nil {
		return netip.Prefix{}, err
	}
	if a.Zone() != "" {
		return netip.Prefix{}, errors.New("must not have a zone")
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), nil
}

func checkTrustedProxies(v string) error {
	for i, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if _, err := parseProxy(p); err != nil {
			return fmt.Errorf("entry #%d %q must be a CIDR such as 10.0.0.0/8 or an IP address", i+1, p)
		}
	}
	return nil
}

func parseTrustedProxies(v string) []netip.Prefix {
	var ps []netip.Prefix
	for p := range strings.SplitSeq(v, ",") {
		pfx, _ := parseProxy(strings.TrimSpace(p)) // validated by checkTrustedProxies
		ps = append(ps, pfx)
	}
	return ps
}

// checkDestinations accepts comma-separated host names, IP addresses, and CIDRs.
func checkDestinations(v string) error {
	for i, d := range strings.Split(v, ",") {
		d = strings.TrimSpace(d)
		if _, err := parseProxy(d); err == nil {
			continue
		}
		if d == "" || checkHostName(d) != nil {
			return fmt.Errorf("entry #%d %q must be a lower-case host name, an IP address, or a CIDR such as 10.0.0.0/8", i+1, d)
		}
	}
	return nil
}

// parseDestinations splits a value that checkDestinations accepted into host names
// and address ranges.
func parseDestinations(v string) (hosts []string, prefixes []netip.Prefix) {
	for d := range strings.SplitSeq(v, ",") {
		d = strings.TrimSpace(d)
		if p, err := parseProxy(d); err == nil {
			prefixes = append(prefixes, p)
			continue
		}
		hosts = append(hosts, strings.TrimSuffix(d, "."))
	}
	return hosts, prefixes
}
