# Internal OpenTofu modules

The modules that the public module [`mycroblog-gcp`](../../mycroblog-gcp/main.tf) composes, one per backend, and the
contract that lets it swap one for another. They are written for [OpenTofu](https://opentofu.org) and need version 1.11 or
later: they use its `lifecycle` `enabled`, ephemeral resources, and write-only attributes. Only OpenTofu is supported. A
deployment calls the public module, which [the README of deploy/opentofu](../../README.md) describes; nothing promises that
these modules keep their inputs and outputs from one release to the next. This file is the contract for whoever changes or
adds one.

```text
deploy/opentofu/modules/internal/
  app-gcp-cloud-run/      service, migration job, console, service account, public access
  queue-gcp-cloud-tasks/  queue, Scheduler tick, the service account that calls the server
  queue-db/               the queue in the database, for a process that stays up: settings only
  blob-gcp-gcs/           media bucket
  stream-gcp-pubsub/      topic and the permissions for the server's own subscriptions
  db-external/            connection URLs in Secret Manager: Neon created by hand, or any PostgreSQL
  db-neon/                a Neon project it creates, with the password in the state: read its README
  db-gcp-cloud-sql/       Cloud SQL, through the connector's socket or on a network, never applied
  blob-s3/                any S3-compatible store, given an endpoint and a key
  blob-cloudflare-r2/     an R2 bucket, with its credentials by reference
  kv-external/            a Valkey outside this configuration, by a URL in the secret store
  kv-gcp-memorystore/     Memorystore for Valkey, on a network, never applied
  kv-aws-elasticache/     ElastiCache Serverless for Valkey, on a network, never applied
  network-gcp-vpc/        a VPC that the others take as network, never applied
  network-aws-vpc/        the same on AWS
  workers/                what the workers input means, for the app and queue modules: no backend
  settings/               what the settings and secrets inputs of a public module mean: no backend
  stream-valkey/          the broker on Valkey Pub/Sub, beside a kv module or alone
  stream-postgres/        the broker on LISTEN / NOTIFY of the database
  mail-smtp/              email through any SMTP service
  ingress-gcp-domain-mapping/  traffic through a Cloud Run domain mapping
  ingress-gcp-load-balancer/   traffic through a global external Application Load Balancer
  ingress-cloudflare-app/      traffic through Cloudflare, for any origin
  ingress-cloudflare-media/    a media host through Cloudflare, beside any ingress
  secrets-gcp-secret-manager/  secrets to fill by hand, or a VAPID key it generates
  kek-gcp-secret-manager/      the KEK it generates as a secret, mounted as a file
  kek-gcp-kms/                 the KEK in Cloud KMS
  billing-gcp/                 the usage cost import from Google Cloud, never applied
  billing-aws/                 the usage cost import from AWS
  monitoring-gcp/              uptime check, log-based metrics, and alert policies
  observability-gcp/           the APIs of Cloud Monitoring, Cloud Trace, and Error Reporting, and the exporters
  observability-aws/           the exporters to CloudWatch, and the collector that sends the traces to X-Ray
  translation-gcp-cloud-translation/  Cloud Translation's API and role, for the provider google
  translation-aws-translate/   Amazon Translate's IAM actions, for the provider aws: settings and permissions only
  search-aws-opensearch/       an Amazon OpenSearch Service domain of yours, with signed requests, never applied
  *-aws-*/                     the same on AWS: see "AWS: unverified" below
```

## How the public module uses them

`mycroblog-gcp` names each module by relative path, `../modules/internal/<name>`, which OpenTofu resolves inside the package of
the public module's `ref`, so a deployment pins one release and gets these modules at that release. It writes one block per
kind with `lifecycle` `enabled`, so that one module of each role is on, and gathers the enabled blocks into the `backends` of
the app: a reference to a block that is off is null and drops out. A block that is off still checks its inputs against its
module's validations, so the public module gives it well-formed values even where its section has none. The service's name
comes from the public module's `name`, so an ingress, the queue, and the monitoring take it as an input known in advance, and
none depends on the app.

`mycroblog-aws` composes the AWS modules the same way, and passes the load balancer as an object of its contract fields: its
sensitive `origin_secret` would make the whole list of backends sensitive. Inside the repository the checks test the modules
of the same commit: `scripts/task.sh tofu:example-test` runs the examples on a copy whose sources are rewritten to local
paths, and never fetches from GitHub.

## Naming

A module is named `<role>-<provider>-<service>`, so that the name says what it is for before where it runs:

| Role | What it provides |
| --- | --- |
| `app` | The server itself. It merges what the others return |
| `db` | The database |
| `queue` | The job queue and what triggers the periodic jobs |
| `blob` | The media store |
| `kv` | The key-value store of caches and rate limits, for `kv = valkey`. `kv = db`, the default, needs no module |
| `stream` | The broker of the real-time updates |
| `mail` | Email |
| `secrets` | Secrets, filled by hand or generated |
| `kek` | The key that encrypts the secrets in the database |
| `ingress` | How traffic reaches the app |
| `translation` | A translation provider that needs an API or a grant on the platform |
| `search` | A search engine that needs a grant on the platform |
| `observability` | Where the metrics, the traces, and the error reports go, as the exporter settings |
| `billing` | What the import of a provider's usage costs reads |
| `monitoring` | The uptime check, the alerts, and the dimensions of the metrics that they read |
| `network` | The private network that the others take as an input. It is no backend |

A module with no provider of its own drops that part (`db-external`, `mail-smtp`). The provider is what the module talks to,
not the platform behind it: `ingress-cloudflare-app` takes its origin as an input, so the same module fronts Cloud Run or AWS. Cloud SQL would be `db-gcp-cloud-sql`.
A module that covers a provider's several services for one purpose drops the service (`billing-gcp`, `observability-gcp`).

## Platforms

A module of one cloud works only with that cloud's app. Every module says which it belongs to in the output `platform`, and an app refuses a backend of another platform at plan, with what to use instead:

| `platform` | Modules | Apps |
| --- | --- | --- |
| `gcp` | Every module with `gcp` in its name | `app-gcp-cloud-run` |
| `aws` | Every module with `aws` in its name | `app-aws-ecs` |
| `neutral` | `db-external`, `db-neon`, `mail-smtp`, `blob-s3`, `blob-cloudflare-r2`, `kv-external`, `ingress-cloudflare-*`, `stream-valkey`, `stream-postgres`, `queue-db` | Every app |

A network has a platform too, and every module that takes one refuses another platform's: [The network contract](#the-network-contract).

Mixing them would take identity bridges between clouds, and more combinations that nobody has applied. A store outside the platform is still a neutral module away: on Cloud Run, `blob-s3` with keys takes the place of `blob-aws-s3`.

**The one exception** is `billing-aws` with `web_identity = true` on `app-gcp-cloud-run`, since reading another cloud's costs is only an outside API call: [The billing modules](#the-billing-modules) has how. The validation of `backends` in that app is the only place that allows it. `billing-gcp` has no such exception, so a server on AWS does not import Google Cloud's costs through these modules.

**`queue-db` needs a process that stays up**, so being neutral does not make it fit everywhere. `app-aws-ecs` takes it. `app-gcp-cloud-run` refuses it unless `min_instances` is at least 1 and `cpu_always_allocated` is `true`, which bills an instance all the time. Each refusal covers a deployment that names no queue, since `db` is the server's default.

`scripts/task.sh tofu:backend-fields` fails when a module has no `platform`, or one that its name contradicts.

## The backend contract

Every `db-*`, `queue-*`, `blob-*`, `kv-*`, `stream-*`, `mail-*`, `secrets-*`, `kek-*`, `translation-*`, `search-*`, `observability-*`, `billing-*`, and `monitoring-*` module returns the same outputs, so that changing the database means
changing one module block:

| Output | Type | Meaning |
| --- | --- | --- |
| `platform` | `string` | `gcp`, `aws`, or `neutral`: read [Platforms](#platforms). The one field that every backend must have, also one that names its outputs one by one |
| `env` | `map(string)` | Settings by variable name (`MY_DATABASE`) |
| `secret_env` | `map(string)` | Secret settings: variable name to a reference to a secret in the platform's store. The reference is the store's own: a secret ID in Secret Manager, a full ARN in AWS Secrets Manager. How the value reaches the server is the app module's business |
| `secret_files` (optional) | `map(string)` | Secret settings to mount as files: a variable name ending in `_FILE` to the secret's reference. The app sets the variable to the path, on the service and every job. A platform with no mounted secrets treats it as `secret_env` of the name without `_FILE` |
| `permissions` | `list(object({ permission, resource, ... }))`, with `scope` and `condition` on Google Cloud and `conditions` on AWS | What the app's identity is permitted |
| `direct_secret_env` (optional) | `map(string)` | What the one-off work takes over a setting of `secret_env`, which the service keeps: `MY_DATABASE_URL` as a direct connection when `secret_env` names a pooled one. Each name must be in `secret_env` |
| `cloud_sql_instances` (optional) | `list(string)` | Cloud SQL instances, as `<project>:<region>:<instance>`, that Cloud Run mounts at `/cloudsql` on the service and every job |
| `security_group_ids` (optional) | `list(string)` | Security groups the app joins to reach a backend in a VPC, on AWS, such as those of `db-aws-rds` and `kv-aws-elasticache` |
| `private_network` (optional) | `string` | The network on which this backend has private addresses: `network` of the shape on Google Cloud, `vpc_id` on AWS. The app must have the same network, and a plan fails otherwise. Read [The network contract](#the-network-contract) |
| `invokers` (optional) | `list(string)` | Service accounts that call the app and need permission to invoke it, on a platform where something calls it |
| `workers` (optional) | `map(list(string))` | The job types of each worker that a queue module was given. The app must have been given the same, and a plan fails otherwise. Read [Workers](#workers) |
| `pool_max_conns` (optional) | `number` | `pool_max_conns` of the database URL, or `0` for the server's default, where a `db-*` module knows it: what the `concurrency` of a worker must stay below |
| `billing_sources` (optional) | `list(string)` | What this module adds to the one setting `MY_BILLING_SOURCES`, which the app sets from all of them |
| `sidecars` (optional) | `list(object({ name, image, cpu, memory_mib, env }))` | Containers that every task runs beside the server, on AWS: the collector of `observability-aws`. The image names a version or a digest, never `latest`; the CPU units and the MiB of memory come out of the task's, and the app gives the server the rest. Google Cloud's app refuses it |

A permission means what the platform's IAM means: what the identity is permitted, which on Google Cloud is a role, so its shape is the platform's:

| Platform | `permission` | `scope` | `resource` | `conditions` |
| --- | --- | --- | --- | --- |
| Google Cloud | A role, such as `roles/storage.objectUser` | `project`, `bucket`, `topic`, `queue`, `service_account`, `crypto_key`, `dataset`, or `subscription`, each a different kind of binding | The resource's name. For `project`, null is the app's project, and otherwise another project's ID. For `dataset`, `projects/<project>/datasets/<dataset>`, and the permission is what an access entry holds | None. On `bucket` alone, an optional `condition`, `{ title, expression }`: the IAM condition of the binding |
| AWS | One IAM action, such as `s3:GetObject` | None: every grant is a statement of one policy | An ARN or an ARN pattern, or `*` | Optional: `{ test, variable, values }` of the statement |

The service and its jobs share one identity, so a grant reaches them all. The app grants each permission on that resource alone, so a
backend asks for as little as it can. Google Cloud's app keys one resource on each grant, so it reads the names of `permissions` and
`invokers` at plan time: a backend there builds them from its inputs rather than from attributes of its resources, and uses
`depends_on` on the output for the order. AWS's app makes one document of them, so a backend there may name an attribute of its
resources.

The rules:

- No secret value reaches the plan or the state, with one exception: the origin secret of an ingress, as its section says. A backend takes or creates a secret by ID, and the operator adds a value that
  comes from elsewhere by hand. What the deployment can generate itself (the KEK, a VAPID key) goes through an ephemeral
  resource and a write-only attribute, whose version number is fixed in the module, never an input: changing it writes a new
  value, and the old one cannot be had again. A value that another system also holds, which can be written again without losing anything, is the
  exception, and its version is an input: a database's password goes to the database and into the URL in one apply (`password_version`), and a value
  from a module with no write-only form goes through `write_values` of a `secrets-*` module (`write_version`). `secrets-gcp-secret-manager` exposes the IDs as `ids`; a secret made elsewhere needs only its ID. The app can read every secret in `secret_env`, `direct_secret_env`, and `secret_files` without a role for it.
- Exactly one KEK: a plan fails if the server would need one and no backend provides it (`kek` with `key_manager = local`,
  `kms_key` otherwise).
- A backend does not name the app. What it needs from the app is an input known in advance, such as `host`, so nothing
  is circular: the queue calls the service's `run.app` URL, built from the service's name, and its service account exists before the service does.
- A setting belongs to one place. The same setting named by two backends, by `env` and `secret_env`, by what the app
  module sets itself, or as both `X` and `X_FILE`, fails the plan and lists the names. `merge()` alone would let the last
  one win without a word. `MY_BILLING_SOURCES` is one setting that lists what several modules read, so no module names it: each
  returns `billing_sources`. The same source twice, or the setting in `env` beside them, fails the same way.

Anything without a backend (VAPID, CAPTCHA, and every other setting) goes through the `env` and
`secret_env`, and `secret_files` inputs of the app module, so no setting is out of reach. A backend of your own needs nothing special: any
object with `platform` and these fields can go in `backends`.

**An app takes every field of these tables and either uses it or refuses it**, because OpenTofu drops an unknown field without a word when it converts a module's
outputs to the type of `backends`, and a backend's settings or security groups would vanish while the plan passes. So a field of another platform fails the plan, and
`scripts/task.sh tofu:backend-fields` fails when the tables and the type of `backends` of an app disagree, or when a module returns an output that is neither here nor listed there as being for the operator.

### The database's two connections

A database has a direct connection, and may have a pooled one. `my schema apply` holds a session-level lock and `LISTEN` belongs to
a session, so neither can go through a pooler in transaction mode, while the service gets the most from one, and works through one
that handles protocol-level prepared statements: [Through a connection pooler](../../../../docs/operations/database.md#through-a-connection-pooler). So:

| Who | `MY_DATABASE_URL` | Comes from |
| --- | --- | --- |
| The service | The pooled connection when there is one, otherwise the direct one | `secret_env` |
| The migration job and the console | Always the direct one | `direct_secret_env`, over `secret_env` |

A `db-*` module with a pooled connection also returns `MY_STREAM_POSTGRES_URL`, the direct one, in `secret_env`, for `stream = postgres`.
Which module has what:

| Module | Direct | Pooled |
| --- | --- | --- |
| `db-external` | `url_secret_id`, required | `pooled_url_secret_id`, optional |
| `db-neon` | `connection_uri` | `connection_uri_pooler` |
| `db-gcp-cloud-sql` | The connector's socket, or the private address with a network | None: its pooling needs the Enterprise Plus edition |
| `db-aws-rds` | The instance's endpoint | None: RDS Proxy pins on what the server does. Its README has why |

The module list above names the database modules; each README says what stays unverified, and what moving your data takes. **Changing the `db` block is one block in the
configuration and a data migration in practice**: a new database is empty.

## The ingress contract

An `ingress-*` module decides how traffic reaches the app. It is a backend, with these outputs on top of the usual ones:

| Output | Type | Meaning |
| --- | --- | --- |
| `trusted_proxies` | `list(string)` | What this ingress puts in front of the platform. The app module adds what the platform itself puts in front of the server (Cloud Run's `169.254.0.0/16`) and sets `MY_TRUSTED_PROXIES` from both, so that the server finds the client's address in `X-Forwarded-For` and the ingress does not need to know the platform |
| `service_ingress` | `string` or null | What the ingress needs of the service: `all` when its traffic comes from the internet, `internal-and-load-balancer` for a load balancer of Cloud Run, `load-balancer` for one that the service attaches to, as on ECS. It must agree with what the app can do, and a disagreement fails the plan. Null for a module that needs nothing, such as a media host |
| `dns_records` | `list(object({ name, type, rrdata }))` | What to add at the DNS provider |
| `load_balancer` (optional) | `object({ target_group_arn, security_group_id })` | What the service attaches to, on a platform where the app registers with its load balancer rather than the load balancer naming the app. An app with no way to attach refuses the ingress by its `service_ingress` |

It takes the service's name as an input. The public module passes the name it gives the app, known before the app exists, so
the whole module goes in `backends`. A configuration that passes `service_name = module.app.service_name` instead has no cycle
only as long as `platform`, `env`, `service_ingress`, and `trusted_proxies` do not depend on anything that reads the service's
name. `dns_records` may, so its `backends` names those four outputs rather than the whole module:

```hcl
{ platform = module.ingress.platform, env = module.ingress.env, service_ingress = module.ingress.service_ingress, trusted_proxies = module.ingress.trusted_proxies },
```

A module that only adds a host, such as `ingress-cloudflare-media`, returns no `trusted_proxies` and no `service_ingress`, so
it sits beside any other. A Cloudflare zone has one ruleset per phase, so two modules in one zone share them: one owns them, and
takes the other's `rules` as `extra_rules`.

Swapping one for another changes its block, and `service_ingress` of the app if the new one needs another setting, which the plan says. `service_ingress` of Cloud Run's app is
required and has no default, so nothing opens a service by accident: [its README](app-gcp-cloud-run/README.md#who-may-reach-the-service) has what each setting means. AWS's app has no such input, because one setting works:
ECS accepts `load-balancer`, and refuses the others. An ingress may also be left out, for a deployment that uses the
service's own URL or has something else in front. Remove the block and that line: `MY_TRUSTED_PROXIES` is then only what the platform puts in front, or what `env` of the app says. Setting
it in `env` beside an ingress that names proxies fails the plan, and so do two ingresses that both name them.

An ingress closes the origin in one of three ways: on the platform (`ingress-gcp-load-balancer`, `ingress-aws-alb`), with a header that the server checks (`ingress-cloudflare-app`), or not at all (`ingress-gcp-domain-mapping`). A module that sets the header returns `MY_ORIGIN_SECRET_HEADER` in `env` and `MY_ORIGIN_SECRET` by reference in `secret_env`, and takes the value as a sensitive input.
**That value lands in the state**: the provider has no write-only form of it. So this is the one place that breaks the rule below that no secret value reaches the state, and the state must be kept private. Two modules must not name those settings twice, so `ingress-cloudflare-media` beside `ingress-cloudflare-app` leaves them out and comes through `extra_rules`.

`ingress-aws-cloudfront` is no backend: it sits in front of `ingress-aws-alb` with `behind_cloudfront`, which stays the app's ingress. The load balancer then admits CloudFront alone and checks CloudFront's header itself, so the server checks none, and the value lands in the state as above.

## The network contract

A `network-*` module is **no backend**: it returns no settings, it goes in no `backends`, and an app's `backends` would drop what it returns. It is an input of the others, so that one deployment has one private network it controls:

```hcl
module "network" {
  source = "git::https://github.com/mycroblog/my.git//deploy/opentofu/modules/internal/network-gcp-vpc?ref=v0.1.0&depth=1"
  # ...
}

module "db" {
  # ...
  network = module.network
}
```

**A network depends on nothing else, and the others only read it**, so nothing is circular, and the order follows from the references: its outputs wait for what they promise, so a database that reads `private_services_range` waits for the connection. A module takes `network` and no network of its own.

**A VPC you have already is the same object, with no module.** Write out the fields of your platform below and pass it where `module.network` would go. Nothing checks your VPC against what you say of it, so what you say of it must be true: a field you leave out is what a module that needs it refuses at plan.

A plan fails, with what to use instead:

- when a network of another platform reaches a module, by `platform`;
- when a field that a module needs is missing or in the wrong form;
- when a backend's `private_network` is not the app's network. On AWS an ID may be unknown until the apply that creates it, and the comparison waits for then.

### The network on Google Cloud

| Field | Type | Meaning |
| --- | --- | --- |
| `platform` | `string` | `gcp` |
| `network` | `string` | `projects/<project>/global/networks/<name>` |
| `subnetwork` | `string` | `projects/<project>/regions/<region>/subnetworks/<name>`, in the app's region, of `/26` or larger: what the service and the jobs attach to |
| `private_services_range` | `string` | Name of a reserved range with its connection to `servicenetworking.googleapis.com` made, of `/24` or larger, for `db-gcp-cloud-sql`. Null where you have none, which only that module refuses |
| `memorystore_connection_policy` | `bool` | Whether the VPC has a service connection policy of the class `gcp-memorystore` in this region, for `kv-gcp-memorystore`, which refuses `false` |
| `nat` | `bool` | Whether the subnet reaches the internet through Cloud NAT |

Keep every range in RFC 1918: an app with egress for private ranges sends only those through the VPC.

### The network on AWS

| Field | Type | Meaning |
| --- | --- | --- |
| `platform` | `string` | `aws` |
| `vpc_id` | `string` | The VPC |
| `vpc_cidr` | `string` | Its primary range, which the load balancer's group allows out to reach the tasks |
| `public_subnet_ids` | `list(string)` | Subnets with a route to an internet gateway: the load balancer's, in two zones or more, and the tasks' with `assign_public_ip` |
| `public_subnet_cidrs` | `list(string)` | The range of each of those, in the same order, which is what the server trusts behind the load balancer |
| `private_subnet_ids` | `list(string)` | Subnets for RDS, in two zones or more, ElastiCache, and the tasks without `assign_public_ip` |
| `nat` | `bool` | Whether the private subnets reach the internet, through a NAT gateway or anything else that does it |

### Who takes it

| Module | With a network | With none |
| --- | --- | --- |
| `app-gcp-cloud-run` | Direct VPC egress of the service and the jobs | Attaches nothing: enough for everything on public endpoints |
| `db-gcp-cloud-sql` | A private address alone, reached over TCP | A public address that only the connector reaches, which needs no VPC |
| `kv-gcp-memorystore` | Required | Refused: only Private Service Connect reaches it |
| `app-aws-ecs` | Required: a task is always in a VPC | Refused |
| `db-aws-rds`, `kv-aws-elasticache`, `ingress-aws-alb` | Required | Refused: they live in a VPC |

Nothing else takes one. `ingress-gcp-load-balancer` reaches the service through a serverless network endpoint group, so it has no address in a VPC.

### The way out to the internet

An instance that runs jobs must reach anyone, since federation does, so **a plan refuses every setting where it could not**:

| App | With `nat` of the network | With it off |
| --- | --- | --- |
| `app-gcp-cloud-run` with `vpc_egress = PRIVATE_RANGES_ONLY`, the default | Not used | Fine: only private ranges go into the VPC, and public destinations keep Cloud Run's own path |
| `app-gcp-cloud-run` with `vpc_egress = ALL_TRAFFIC` | Through Cloud NAT | **Refused** |
| `app-aws-ecs` with `assign_public_ip = true` | Not used: a public subnet, with the task's own address | Fine |
| `app-aws-ecs` with `assign_public_ip = false` | A private subnet, through the gateway | **Refused** |

`nat` of a VPC of yours is what you say of it: set it when the private subnets, or the subnet of Cloud Run, reach the internet by whatever means. Nothing reads the routes.

Google's guide for Direct VPC egress says that `all-traffic` sends everything through the VPC and that resources need Private Google Access for Google's APIs, which `network-gcp-vpc` sets, and it does not say in so many words that the internet then takes Cloud NAT. That follows from a subnet whose instances have no public address, and it is why the plan requires it. `ALL_TRAFFIC` with the connector of Cloud SQL is refused too: the same guide says to use a private address when all egress goes through the VPC.

### What stays closed

The server's outbound HTTP to destinations that remote servers influence, such as federation and link previews, goes through a client that refuses private and link-local addresses at connection time, so a network adds no way for a remote server to reach what is on it. `http_allow_private_networks` turns that off, and it is refused in the `production` profile, and an app on a network refuses it at plan. The database and Valkey clients do not go through that client, since their addresses come from the operator, so a private address works for them.

## The billing modules

`billing-gcp` works on Google Cloud's app, and `billing-aws` on either platform's: on Cloud Run it is [the one exception](#platforms). Both can sit in the `backends` of Cloud Run. Each module uses
the provider of the cloud it reads and no other, and takes what it needs of the other cloud as a string, so the root
configuration needs the other provider only when it has that block. A permission on AWS's resource cannot go through
`permissions` of Cloud Run's app, so the module holds it itself:

| Block | App | Provider of the block | What holds the permission |
| --- | --- | --- | --- |
| `billing-aws` | AWS | `aws`, which the app has | The app's role, through `permissions` |
| `billing-aws` with `web_identity` | Google Cloud | `aws`, on top of the app's `google` | A role of this module, which trusts the app's service account |
| `billing-gcp` | Google Cloud | `google`, which the app has | The app's service account, through `permissions` |

`billing-aws` on Cloud Run takes `module.app.service_account_unique_id`, so name its outputs in `backends` rather than the whole
module, as with an ingress. Its `env` is built from names, so it does not wait for the role. Without `web_identity` it asks the app for a permission, and Cloud Run's app refuses it.

`billing-gcp` has never been applied, and turning on a billing export or a budget stays a step in the Console: [each README](billing-gcp/README.md#what-stays-manual) says which, and [the guide](../../../../docs/operations/billing-import.md) what the import does with them.

## The modules of the services the server calls

A port of the server gets a module only when choosing it makes the public module do something on the platform: enable an
API, grant a permission, create a resource, join a network, or generate a value. A provider that takes only a URL and a
secret, such as DeepL, LibreTranslate, Sentry, Elasticsearch, or Meilisearch, goes through the `settings` and `secrets` of the
public module and has no module here.

- `translation-gcp-cloud-translation` enables `translate.googleapis.com` in the project that pays for the translations and
  asks for `roles/cloudtranslate.user` there, on the app's own project by no resource or on another one by its ID.
- `translation-aws-translate` asks for `translate:TranslateText` and `comprehend:DetectDominantLanguage`, and creates nothing.
- `search-aws-opensearch` reads a domain the operator created, asks for the HTTP methods the server sends on its indexes, and
  returns the domain's VPC as `private_network`, so that a domain on another network fails the plan.
- `observability-gcp` and `observability-aws` set the exporter of each signal, so that one module owns each of
  `metrics_exporter`, `traces_exporter`, and `errors_exporter` (and `metrics_emf_namespace` on AWS). A signal set to
  `settings` sets nothing, so that the public module lets `settings` name it. Google Cloud's destinations read what Cloud Run
  sends them, so `observability-gcp` exports nothing to them, only enables their APIs, and asks for no permission. On AWS the
  metrics and the error reports ride on the log lines that the log driver sends with the execution role, and the traces go
  to X-Ray through a collector: `observability-aws` returns it in `sidecars`, which `app-aws-ecs` runs in every task, and asks
  for `xray:PutTraceSegments`, which the collector writes with.

## The monitoring contract

A `monitoring-*` module is a backend: it returns `env`, with the settings of the metrics that its alerts read, so that a setting of them elsewhere fails the plan. The exporter is not one of them: `observability-*` sets it, and a `monitoring-*` module takes the exporter or its namespace as an input. It calls the service from outside and reads what the platform keeps, so it asks for no `permissions`, and it takes `host` as an input rather than an output of the app. It takes `notification_emails`, more channels of the platform as IDs, and the period of its uptime check, since each check wakes what scales to zero. Its alerts carry the names of [the runbook](../../../../docs/operations/alerts.md), and its README lists each alert of the runbook as covered, covered differently, or not expressible. No alert may fire on the absence of a metric that only traffic produces.

## The app contract

Every `app-*` module takes `backends`, `env`, `secret_env`, `secret_files`, `image`, and `host`, provides a console, and returns
`origin_host`, the host name its service answers on, for an ingress that takes the origin as an input. It is null on a platform
where the service has no host of its own, such as ECS, whose tasks each have another address: an ingress that needs a host then fails the plan.

### Private networking

Most backends are reached over the internet with the platform's own identity, and need no network of their own. A backend that has only private addresses says so through `backends`, and the backend still does not name the app:

| Platform | Field | What the app does | Returned by |
| --- | --- | --- | --- |
| Google Cloud, AWS | `private_network` | Fails the plan unless its own `network` is that one | `kv-gcp-memorystore`, `db-gcp-cloud-sql` with a network, `db-aws-rds`, `kv-aws-elasticache` |
| ECS | `security_group_ids` | The service and every one-off task join each group | `db-aws-rds`, `kv-aws-elasticache` |

The server has one Valkey setting for `kv` and `stream`, so `MY_VALKEY_URL` has one owner: `url_secret_id` of `stream-valkey` is
null beside a `kv-*` module. Both managed Valkey modules bill while the server is idle, and each README says what it costs.

### Workers

A busy type of job should not hold up the rest. An app takes `workers` and builds what it says, and a queue module takes the same value and creates what that needs, so **no queue name, URL, route, or `worker_job_types` is written by hand**:

```hcl
locals {
  workers = {
    delivery = {
      job_types     = ["federation.fanout", "federation.deliver"]
      max_instances = 20
      concurrency   = 16
    }
  }
}

module "queue" {
  # ...
  workers = local.workers
}

module "app" {
  # ...
  workers = local.workers
}
```

The key names everything, and whatever no worker names goes to the default service, which an app always has. **An empty `workers`, the default, plans as if it were not there**, with one service and one queue. Each is derived from inputs, not from created resources, so nothing is circular: the queue builds a service's URL from its name as it does for the default.

| | `queue-gcp-cloud-tasks` on Cloud Run | `queue-db` on Cloud Run or ECS |
| --- | --- | --- |
| A worker | A service `<app>-<key>`, a queue `<queue>-<key>` | A service `<app>-<key>`, no queue |
| How jobs reach it | `MY_QUEUE_CLOUDTASKS_ROUTES`, to its queue and its deterministic URL | `MY_WORKER_JOB_TYPES`, and `MY_WORKER_JOB_TYPES_EXCEPT` of the default with every type of every worker |
| `concurrency` | Requests of an instance at once, since one signal is one job | `MY_WORKER_JOB_CONCURRENCY` |

| Field | Cloud Run | ECS | Otherwise |
| --- | --- | --- | --- |
| `job_types` | Required | Required | Names and prefixes, as [the server reads them](../../../../docs/operations/running.md#splitting-workers-by-job-type) |
| `min_instances`, `max_instances` | Yes | | The service's. With `queue-db`, `min_instances` is 1 and must stay at least that |
| `instances` | | Yes | 1 task. ECS here has no scaling |
| `cpu`, `memory_mib` | Yes | Yes | The service's |
| `concurrency` | Yes | Yes | As in the table above |
| `max_concurrent_dispatches`, `max_dispatches_per_second` | With Cloud Tasks | | The queue's input, and Cloud Tasks' own default |

**A plan refuses** a field that nothing reads or that the platform and queue do not have, since a conversion would drop it without a word; a key that cannot name things or that a deployment already uses; a name or prefix that matches no job type; a type on two workers; a `concurrency` outside 1 to 128, or known not to be below the pool of the database; a queue module given other workers than the app, since a process with other routes undoes the split without an error; `stream = hub`, which would keep a job's updates in the process that ran it; and **a split of the types that must stay on one worker**, which [the guide](../../../../docs/operations/running.md#splitting-workers-by-job-type) lists. A prefix covers its types, so `federation.*` keeps them together.

`modules/workers` holds the job types and that list in one place, as JSON. It is no block of a deployment, and the modules that take `workers` read it. `scripts/tofu-workers-check.sh`, in `tofu:backend-fields`, fails when they drift from `internal/platform/job_types.go`, which `my job types` prints, or from the table in the guide; `--write` updates the types. **What the plan cannot see** is that some types exist only with a setting: a name that the running server has not registered, such as `notification.push` with no VAPID key, still stops the start.

What a worker has of the app: the image, the settings, the secrets with `direct_secret_env` left to the one-off work as for the service, the identity, and the network. **Its `role` is `worker`, and the default stays at the `role` it has**, `all` unless said otherwise: it serves the traffic and runs what no worker names. **A worker takes no public traffic.** On Cloud Run its service is internal, and only the queue's account may invoke it. On ECS it has no load balancer, and joins a group that admits nothing. The console is unaffected.

**One audience, and one account, across the services of Cloud Tasks.** A process checks a token against `queue_cloudtasks_url` plus the path, unless `queue_cloudtasks_audience` is set. That same URL is where the process sends the tasks of the default queue, so a worker cannot name its own URL there without taking those tasks. So with workers the queue module sets one audience, the default service's URL, for every process and for the tick, and a worker's service accepts it as a custom audience, which Cloud Run's own check of the token needs. There is one invoker account rather than one per service, because the server creates every task with the one `queue_cloudtasks_service_account` and accepts only that, and a route cannot name another.

An upgrade moves each worker after the migration and before the default, through the dependencies of the apply on both platforms. `monitoring-gcp` takes the same `workers`, so that the lines of a job count wherever it ran.

Never applied, like everything here. Unverified: that Cloud Run accepts a token whose audience is a custom one on a service that shares it with no other, on the URL that Cloud Tasks counts as internal, and that the same value of audience on several services is allowed, which Google's page does not say; that `gcloud`'s filter finds a service by that label; and that `role = worker` answers Cloud Run's probes as the configuration reference says it does.

### The console

A console runs one `my` command as a one-off, with the same image, settings, and secrets as the app, for tasks such as
creating the first administrator.

- The input `console_enabled`, off by default, turns it on for as long as it is needed, so that nothing extra that can
  read the secrets stays around.
- The output `console` is null while it is off. Otherwise it is an object with a `platform`, and whatever else that
  platform needs.
- [`console.sh`](../../console.sh) is the one way to use it. It reads that output on standard input and takes the `my` command
  as its arguments, waits for it, prints its output, and exits with its exit code. A new platform adds one function
  there, chosen by `platform`.
- The command has no standard input and no terminal, on every platform. Anything it prints stays wherever the platform
  keeps output, so a command that needs a secret must not take it from there or print it casually:
  `my admin create -password-link` exists for this.

```sh
tofu output -json console | deploy/opentofu/console.sh admin create -username alice -email alice@example.com -password-link
```

### Upgrading

An upgrade runs the same steps in the same order on every platform: the one-off migration takes the new image and runs `my upgrade`
(`config check`, `db upgrade -check`, `schema apply`, `db upgrade`), then the workers move, and only then the service.

Every `app-*` module does it in the apply. With `migration`, a `terraform_data` replaced by each new image runs
[`migrate.sh`](../../migrate.sh) through `local-exec`, and the workers depend on it, the service on the workers. A failed or
interrupted migration fails the provisioner and taints it, so the next apply of the same image runs it again. `migrate.sh`
first waits for a run of the migration still going, and reads a JSON in the shape of `console` without its `service`, which it
hands to `console.sh`; a new platform adds one function that waits.

- **`app-gcp-cloud-run`** runs an execution of the migration job, and waits for any execution without a completion time.
- **`app-aws-ecs`** runs one task of the migration's new revision, by its ARN, and waits for any task of the family whose
  desired status is `RUNNING`. Its services set `wait_for_steady_state`, so that the service waits for the workers to settle.

What holds a bad image back is the platform's: Cloud Run gives a revision no traffic until `/readyz` answers, and ECS goes back
when a new task fails its load balancer's check.

## AWS: unverified

The modules for AWS test whether this contract holds on a second platform. `db-aws-rds`, `kv-aws-elasticache`, `kek-aws-kms`, `search-aws-opensearch`, and `translation-aws-translate` have never been applied.

`app-aws-ecs` runs the released image as it is, with its secrets from ECS and its one-off commands as tasks, so nothing is known to be missing: `modules/app-aws-ecs/README.md` says what stays unverified and what it costs. Unlike Cloud Run it costs money while idle.

| Module | Replaces on AWS |
| --- | --- |
| `app-aws-ecs` | `app-gcp-cloud-run` |
| `db-aws-rds` | `db-gcp-cloud-sql` |
| `queue-db` | `queue-gcp-cloud-tasks` |
| `blob-aws-s3` | `blob-gcp-gcs` |
| `stream-aws-sns` | `stream-gcp-pubsub` |
| `mail-aws-ses` | Beside `mail-smtp`, which works unchanged |
| `secrets-aws-secrets-manager` | `secrets-gcp-secret-manager` |
| `kek-aws-secrets-manager`, `kek-aws-kms` | `kek-gcp-secret-manager`, `kek-gcp-kms` |
| `ingress-aws-alb`, and `ingress-aws-cloudfront` in front of it | `ingress-gcp-domain-mapping`, `ingress-gcp-load-balancer` |
| `billing-aws` | `billing-gcp`, and it also runs on Google Cloud's app: read [The billing modules](#the-billing-modules) |
| `monitoring-aws` | `monitoring-gcp` |
| `observability-aws` | `observability-gcp` |
| `translation-aws-translate` | `translation-gcp-cloud-translation` |
| `search-aws-opensearch` | Nothing: on Google Cloud a search engine goes through `settings` |

`db-external`, `db-neon`, and `mail-smtp` take the same blocks, with an ARN where Google Cloud has a secret's ID. The app's `backends`
tests show that a block of one platform fails the plan on the other's app. `mycroblog-aws` composes them, and its tests plan each kind
of each section; those tests mock the provider.

## Checks

`scripts/task.sh tofu:check` runs `tofu fmt -check`, `tofu init -backend=false` and `tofu validate` for each module, the
public module, and the examples, the tests on mocked providers, a check that every `MY_*` name here exists in the configuration, and a real
apply against a local stub of Secret Manager, which shows the formats of the generated values, that none reaches the plan or
the state, and that another apply writes nothing; `tofu:db-state-test` does the same against a stub of Cloud SQL and shows that the database user and the URL get the same password. None of them reaches a cloud, so they show that the configuration is
consistent, not that an apply on Google Cloud succeeds. Only the examples
pin their providers (`.terraform.lock.hcl`). `tofu:sources` fails on a relative source in an example or a document, on a `ref`
other than `MODULE_REF`, and on a source of a public module other than `../modules/internal/<name>`, and
`tofu:git-source-test` runs `tofu init` on a copy of each example against a local bare repository with the tag.
`settings/settings.json` lists every configuration key with its `MY_` name and whether it is a secret.
`scripts/task.sh go:config-docs` writes it from the configuration schema, and `go:test` fails when it is stale. The module
`settings` reads it, makes nothing, and refuses a key the configuration does not have, a secret in `settings`, a setting
that is not secret in `secrets`, a key that a section sets or the public module fixes (`managed`), and a key the public
module does not take (`excluded`, with the reason); its tests show each refusal. The public module builds both from its
`coverage.json`.
`tofu:aws-plan-test` plans the AWS example, as it is and with `db-aws-rds`, with no credentials and no call to AWS (a local stub
answers the one read of the caller's identity), and shows that the plan holds no generated value. There is no apply on that side, so nothing has shown what the state holds beyond what the provider's schema says.
