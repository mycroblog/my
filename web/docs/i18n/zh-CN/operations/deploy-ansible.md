<!-- source: deploying-on-a-vps-with-ansible 656b7d17e821 -->
# 使用 Ansible 部署到 VPS

本文介绍如何不使用容器，在虚拟专用服务器上运行 `my`：由一个 Ansible playbook 把某个版本的二进制文件（[获取二进制文件](running.md#get-the-binary)）安装为 systemd 服务。默认值是最小的配置：一个进程（`role = all`）使用一个 SQLite 文件，媒体文件放在一个目录中，由服务器自己提供 HTTPS，证书来自 Let's Encrypt（[由服务器提供 HTTPS](running.md#serving-https-from-the-server)）。

你需要：

- **主机**：Debian 13，或者 Ubuntu 24.04 或 26.04，架构为 `amd64` 或 `arm64`，你通过 SSH 以一个可以 `sudo` 的用户连接它。
- **控制机**：`ansible-core` 2.15 或更高版本。playbook 只使用它的内置模块。
- **一个域名**：其 DNS 指向该主机，并且 80 和 443 端口对互联网开放。

<!-- source: start-the-server c2a20462a8a3 -->
## 启动服务器

playbook 位于源代码的 [`deploy/ansible`](../../deploy/ansible/site.yml) 中。请从你所运行版本的标签获取它：

```sh
git clone --depth 1 --branch v0.1.0 https://github.com/mycroblog/my.git
cd my/deploy/ansible
cp inventory.example.yml inventory.yml
# Set the host, my_version and my_host in inventory.yml, then the key encryption key:
ansible-vault encrypt_string "$(openssl rand -base64 32)" --name my_kek   # paste the output into inventory.yml
ansible-playbook site.yml --ask-vault-pass
```

一次运行会：

1. 下载 `my_version` 对应的 `my_<version>_linux_<arch>.tar.gz`，并用该版本的 `SHA256SUMS` 校验。如果压缩包不匹配，运行会在安装任何内容之前停止。
2. 把它解压到 `/opt/my/releases` 下它自己的目录中，与之前安装的版本并列。
3. 写入配置，并用新的二进制文件运行 `my config check`。出现问题时，运行会连同其输出一起停止，服务器保持原样继续运行。
4. 如果该版本不是正在运行的版本，就运行它的 `my upgrade`，它会应用模式和数据升级步骤，然后让 `/opt/my/current` 指向它。首次运行时，这会初始化数据库；在已安装的实例上，这就是[升级](#upgrade)。
5. 只要有任何内容发生了变化，就重启服务，并等到 `/readyz` 返回 `200`。

使用相同变量再运行一次不会改变任何内容。第一张证书通常在首次启动后一分钟内到位；在此之前，运行会不断请求 `/readyz`，默认持续 5 分钟。

密钥加密密钥除了放在保险库（vault）中，还要与数据库备份分开保管：恢复后的数据库需要它（[管理密钥加密密钥](key-management.md)）。

<!-- source: variables f810b9ea5ce9 -->
## 变量

`my_version`、`my_host` 和 `my_kek` 是必需的；缺少它们时，运行会立即停止。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `my_version` | 无 | 要运行的版本，例如 `v0.1.0`。没有 `latest`：每次升级都是对这个变量的一次更改 |
| `my_host` | 无 | 设置 [`host`](../reference/configuration.md#host)，即实例的域名 |
| `my_kek` | 无 | 密钥加密密钥，即 [`kek`](../reference/configuration.md#kek)。请把它保存在 Ansible Vault 中 |
| `my_config` | `{}` | [配置参考](../reference/configuration.md)中除机密之外的设置，按其键名给出，例如 `tls_acme_agree_terms: true`。它们会覆盖 playbook 自己的设置 |
| `my_secrets` | `{}` | 机密设置，按其键名给出，例如 `mail_smtp_password` 或 `vapid_private_key`。每一项都写入一个只有服务的用户能读取的文件，由 `MY_<KEY>_FILE` 指定。请把它们保存在 Ansible Vault 中 |
| `my_caddy` | `false` | `true` 会在服务器前面放置 Caddy（[Caddy](#caddy)） |
| `my_caddy_media` | `true` | 配合 `my_caddy`：当 `media_origin` 的主机不是 `my_host` 时，也在该主机上提供 `/media/`（[Caddy](#caddy)）。`false` 会把该主机留给其他程序 |
| `my_garage` | `false` | `true` 会把媒体保存在主机上 Garage 的一个存储桶中（[Garage](#garage)） |
| `my_garage_rpc_secret`, `my_garage_secret_key` | 无 | 配合 `my_garage`：各为 64 位十六进制数字（`openssl rand -hex 32`）。请把它们保存在 Ansible Vault 中 |
| `my_garage_admin_token` | 无 | 配合 `my_garage`：Garage 管理 API 的令牌（`openssl rand -base64 32`）。请把它保存在 Ansible Vault 中 |
| `my_garage_key_id` | 无 | 配合 `my_garage`：服务器的访问密钥 ID（`echo "GK$(openssl rand -hex 12)"`） |
| `my_garage_bucket` | `my-media` | 媒体的存储桶 |
| `my_garage_version`, `my_garage_sha256` | `v2.6.0` 及其校验和 | Garage 的版本，以及它在 `amd64` 和 `arm64` 上的二进制文件的 SHA-256 |
| `my_garage_dir` | `/var/lib/garage` | Garage 的元数据和数据 |
| `my_valkey` | `false` | `true` 会在主机上用 Valkey 运行 `kv` 和 `stream`（[Valkey 和 Meilisearch](#valkey-and-meilisearch)） |
| `my_valkey_maxmemory`, `my_valkey_maxmemory_policy` | `256mb` 和 `noeviction` | 配合 `my_valkey`：Valkey 的 `maxmemory`（`0` 表示不设上限）和 `maxmemory-policy`（[Valkey 和 Meilisearch](#valkey-and-meilisearch)） |
| `my_meilisearch` | `false` | `true` 会在主机上用 Meilisearch 运行全文搜索（[Valkey 和 Meilisearch](#valkey-and-meilisearch)） |
| `my_meilisearch_master_key` | 无 | 配合 `my_meilisearch`：主密钥，至少 16 字节（`openssl rand -base64 32`）。请把它保存在 Ansible Vault 中 |
| `my_meilisearch_version`, `my_meilisearch_sha256` | `v1.60.2` 及其校验和 | Meilisearch 的版本，以及它在 `amd64` 和 `arm64` 上的二进制文件的 SHA-256 |
| `my_meilisearch_dir` | `/var/lib/meilisearch` | Meilisearch 的数据库 |
| `my_plugins` | `{}` | 要安装的官方插件，每个都带上它的 `/etc/default` 文件中的环境变量（[插件](#plugins)） |
| `my_sfu` | `false` | `true` 会用服务器自己的媒体节点运行语音聊天（[语音聊天](#voice-chat)）。需要 `my_postgres` 和 `my_caddy` |
| `my_sfu_public_ip` | 默认路由的地址 | 主机的公网地址，媒体节点会把它提供给浏览器 |
| `my_prometheus` | `false` | `true` 会安装带告警规则的 Prometheus（[监控](#monitoring)） |
| `my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter` | `false` | `true` 会安装主机、PostgreSQL 或 Valkey 的 exporter，并带上它的告警规则和仪表板。每一个都需要 `my_prometheus`，后两个还分别需要 `my_postgres` 或 `my_valkey`（[监控](#monitoring)） |
| `my_postgres_exporter_version`, `my_postgres_exporter_sha256` | `0.21.1` 及其校验和 | PostgreSQL exporter 的版本，以及它的归档文件在 `amd64` 和 `arm64` 上的 SHA-256 |
| `my_disabled_alerts` | `[]` | 要忽略的告警，按名称给出，例如 `MyAPILatencyHigh`（[忽略某个告警](alerts.md#leaving-an-alert-out)） |
| `my_alertmanager` | `false` | `true` 会安装 Alertmanager，它按严重程度发送告警。需要 `my_prometheus`（[监控](#monitoring)） |
| `my_alertmanager_receivers` | `[]` | 每项为 `{type: email, to: [...]}` 或 `{type: slack, discord or webhook, url: ...}`，并带有 `severities`，默认为 `[page, ticket]`。请把 URL 保存在 Ansible Vault 中 |
| `my_alertmanager_smtp_smarthost`, `_from`, `_username`, `_password`, `_require_tls` | 无，以及 `true` | 配合 `email` 接收方：SMTP 服务器（`host:port`）、发件人、服务器要求时的凭据，以及是否要求 STARTTLS。请把密码保存在 Ansible Vault 中 |
| `my_alertmanager_config` | 无 | 你自己的 Alertmanager 配置的 YAML，会取代角色自带的配置写入 |
| `my_otlp` | `false` | `true` 会安装 OpenTelemetry Collector，并把追踪数据发送给它（[监控](#monitoring)） |
| `my_otlp_endpoint`, `my_otlp_headers` | 无 | Collector 通过 OTLP/HTTP 转发追踪数据的目标，以及这些请求的请求头。请把请求头保存在 Ansible Vault 中 |
| `my_grafana` | `false` | `true` 会安装带仪表板的 Grafana，配合 `my_otlp` 时还会安装 Tempo。需要 `my_prometheus`（[监控](#monitoring)） |
| `my_grafana_admin_password` | 无 | 配合 `my_grafana`：用户 `admin` 的密码，至少 12 个字符。请把它保存在 Ansible Vault 中 |
| `my_grafana_path` | 无 | 配合 `my_grafana` 和 `my_caddy`：`host` 下的一个路径，例如 `/grafana`，Caddy 在该路径下提供 Grafana |
| `my_otelcol_version`, `my_tempo_version`, 及其 `_sha256` | `0.167.0`、`3.1.2` 及其校验和 | Collector 和 Tempo 的版本，以及它们的软件包在 `amd64` 和 `arm64` 上的 SHA-256 |
| `my_tempo_retention` | `168h` | Tempo 保留追踪数据多久 |
| `my_postgres` | `false` | `true` 会在主机上用 PostgreSQL 而不是 SQLite 运行数据库（[PostgreSQL](#postgresql)） |
| `my_postgres_version` | `18` | 要安装的 PostgreSQL 主版本 |
| `my_postgres_database` | `my` | 数据库名称 |
| `my_gomemlimit` | 无 | 服务器每个进程的 `GOMEMLIMIT`，例如 `512MiB`（[内存限制](running.md#memory-limit-gomemlimit)）。在没有 swap 的主机上，请把它设得让服务器的各个进程、`my_valkey_maxmemory` 和 PostgreSQL 的内存都能容下并留有余量（[内存](production-checklist.md#operations)） |
| `my_environment` | `{}` | 服务器的 `MY_*` 之外的环境变量，例如 `GOOGLE_APPLICATION_CREDENTIALS`、`AWS_REGION` 或 `OTEL_EXPORTER_OTLP_ENDPOINT`。值中不能含有单引号和换行 |
| `my_credential_files` | `{}` | 按名称给出的文件，写入 `/etc/my/credentials/`，只有 `my` 能读取，例如 Google 服务账号的 JSON 密钥。请把它们的内容保存在 Ansible Vault 中 |
| `my_release_url` | `https://github.com/mycroblog/my/releases/download` | 下载压缩包和 `SHA256SUMS` 的地址，可用于镜像 |
| `my_user` | `my` | 运行服务器的系统用户 |
| `my_install_dir` | `/opt/my` | 各个版本，以及指向正在运行版本的链接 `current` |
| `my_config_dir` | `/etc/my` | 配置、环境文件和机密 |
| `my_data_dir` | `/var/lib/my` | 工作目录，其中有 SQLite 数据库 `my.db` 和 `blobs` 中的媒体 |
| `my_backup_dir` | `/var/backups/my` | 升级时先为 `my_data_dir` 制作的归档的存放位置 |
| `my_keep_releases` | `3` | 升级后保留多少个版本，以及多少次升级的备份；`0` 表示全部保留（[升级](#upgrade)） |
| `my_upgrade_dry_run` | `false` | `true` 会打印升级到 `my_version` 将会做的事，不做其他任何更改（[升级](#upgrade)） |
| `my_upgrade_maintenance` | `false` | `true` 会让不需要维护模式的升级也进入维护模式（[升级](#upgrade)） |
| `my_upgrade_allow_destructive` | `false` | 设为 `true` 时运行 `my upgrade -allow-destructive`，用于计划有意删除表或列的升级（[升级](#upgrade)） |
| `my_readyz_retries` | `60` | 运行在失败之前请求 `/readyz` 的次数，每次间隔 5 秒 |

playbook 会根据 `my_host` 设置 `host`，还会设置 `tls = acme`、`blob_fs_dir`，以及机密 `kek` 和 `database_url`（SQLite 文件）；`my_config` 和 `my_secrets` 会覆盖它们。`tls = acme` 需要 `tls_acme_agree_terms: true`，这表示你同意证书颁发机构的条款；没有它时，`my config check` 会让运行停止。

在 YAML 中请给 `"off"` 和 `"on"` 加引号：不加引号时，YAML 会把它们读作布尔值，`tls: off` 无法通过 `my config check`。

如果想在试用 playbook 时不消耗 Let's Encrypt 的限额，请先使用它的测试环境（[来自 ACME 证书颁发机构的证书](running.md#certificates-from-an-acme-certificate-authority)）：

```yaml
my_config:
  tls_acme_agree_terms: true
  tls_acme_directory: https://acme-staging-v02.api.letsencrypt.org/directory
```

<!-- source: caddy faa0ba8bad82 -->
## Caddy

设置 `my_caddy: true` 后，运行会从[它的 apt 仓库](https://caddyserver.com/docs/install#debian-ubuntu-raspbian)安装 Caddy。Caddy 在 80 和 443 端口上提供 `host`，证书由它自己获取和续期，并把每个请求传给服务器，就像 `compose.caddy.yaml` 所做的那样。此时服务器监听 `127.0.0.1:8080`，`tls = off`，并且只信任来自回环地址的转发客户端地址（`trusted_proxies`）。如果需要服务器自己的 HTTPS 所不具备的功能，请选择 Caddy（[与 Caddy 的比较](running.md#checks-and-running-it)）；升级期间，Caddy 会继续在 443 端口上应答，并显示服务器的维护页面。

当 `my_config` 中的 `media_origin` 指向另一个主机时，例如用于[媒体前面的 CDN](cdn.md) 的 `https://media.example.org`，Caddy 也会提供该主机：它把 `/media/` 传给服务器，并对其他所有路径应答 `404`。这样 CDN 就可以带着该 `Host` 发送请求，就像 Cloudflare 在企业版以下的套餐中所做的那样。Caddy 获取该主机证书的方式与获取 `host` 的证书相同，因此 CDN 必须把 80 端口上的明文 HTTP 传给服务器（在 Cloudflare 上，请关闭“Always Use HTTPS”）。当提供媒体主机的不是这个 Caddy 时，请设置 `my_caddy_media: false`。

<!-- source: garage 35db33ebaad8 -->
## Garage

设置 `my_garage: true` 后，运行会把 [Garage](https://garagehq.deuxfleurs.fr/) 安装为监听回环地址的单个节点，就像 `compose.s3.yaml` 用 `garage` profile 所做的那样：它下载 `my_garage_version` 的二进制文件并用 `my_garage_sha256` 校验，作为服务 `garage` 运行，给节点分配角色，导入服务器的密钥，创建存储桶，并设置 `blob = s3` 和 `blob_s3_*` 设置。媒体仍由服务器自己提供，所以 Garage 永远不会从互联网访问到。升级会让 Garage 短暂停止，并把 `my_garage_dir` 归档为 `my-<previous>-to-<new>-garage.tar.gz`。

更改 Garage 版本的运行会先把它的元数据归档为 `/var/backups/my` 中的 `garage-<version>-meta.tar.gz`。Garage 2.5 及更高版本无法退回到旧版本：回退 `my` 时，请保持 `my_garage_version` 不变。

请在首次运行之前选定：媒体不会自己从目录迁移到存储桶。如果要用别处的存储（Amazon S3、Cloudflare R2、MinIO 等），请让 `my_garage` 保持 false，在 `my_config` 中设置 `blob: s3` 和 `blob_s3_*` 设置，并在 `my_secrets` 中设置 `blob_s3_secret_access_key`（[`blob`](../reference/configuration.md#blob)）。

<!-- source: valkey-and-meilisearch 091af286ee66 -->
## Valkey 和 Meilisearch

设置 `my_valkey: true` 后，运行会从发行版安装 Valkey，关闭它的 TCP 端口，使它只监听 Unix 套接字 `/run/valkey/valkey-server.sock`，把用户 `my` 加入可以使用该套接字的组，并设置 `kv = valkey`、`stream = valkey` 和 `valkey_url`。没有密码。运行会把 `my_valkey_maxmemory` 和 `my_valkey_maxmemory_policy` 写入 `/etc/valkey/valkey.conf`，不改动该文件的其他行，并在它们变化时重启 Valkey。有了这个上限，[MyValkeyMemoryNearMax](alerts.md#myvalkeymemorynearmax) 才能触发；`my_valkey_maxmemory: 0` 会去掉上限。请保持 `noeviction`：服务器在 Valkey 中保存租约和锁，淘汰键的策略会在它们被持有时把它们删掉。到达上限后，Valkey 会拒绝服务器的写入，这些写入会以错误失败，直到条目过期。

设置 `my_meilisearch: true` 后，运行会安装 `my_meilisearch_version` 的二进制文件并用 `my_meilisearch_sha256` 校验，把它作为服务 `meilisearch` 以带主密钥的生产模式运行在 `127.0.0.1:7700` 上，创建一个只能使用服务器索引的密钥（[Meilisearch](search-engines.md#meilisearch)），并用该密钥设置 `search = meilisearch`。索引可以从数据库重建（`sudo my search rebuild`，[全文搜索](search.md)），所以升级不会备份它。较新的 Meilisearch 会在启动时升级自己的数据库。要退回到旧版本，请清空 `my_meilisearch_dir` 并重建索引。

<!-- source: plugins d0319475b899 -->
## 插件

`my_plugins` 列出要在 Debian 13、Ubuntu 24.04 或 Ubuntu 26.04 上从 mycroblog/plugin 的 apt 仓库（<https://plugins.mycroblog.dev/>）安装的[官方插件](plugins.md)。每个插件带上它的 `/etc/default/<plugin>` 中的环境变量（从 vault 写入），或者 `{}`：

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

`EXTRA_ARGS` 会在 role 启动插件所用的标志（`-address` 和 `-socket-mode`）之外，再加上插件的其他标志，以空格分隔；标志的值不能包含空格：

```yaml
my_plugins:
  my-media-ffmpeg:
    EXTRA_ARGS: -hevc=false
```

运行会安装每个插件的最新版本，在 `unix:///run/<plugin>/plugin.sock` 上启动它，并把用户 `my` 加入插件的组。让服务器使用插件的设置写在 `my_config` 中。插件讲的是 my 某个版本的协议：更改 `my_version` 时，用 `apt` 升级插件，并用 `sudo my plugin test --kind probe unix:///run/<plugin>/plugin.sock` 检查它。

<!-- source: postgresql 347122673a25 -->
## PostgreSQL

设置 `my_postgres: true` 后，运行会从 [PostgreSQL apt 仓库](https://wiki.postgresql.org/wiki/Apt)安装 PostgreSQL，使每个受支持的操作系统得到相同的版本，创建角色 `my` 和由它拥有的数据库 `my`，并设置 `database = postgres`。服务器通过 Unix 套接字，以它自己用户的角色连接，所以没有密码，PostgreSQL 也只监听 `localhost`。升级时还会在 `my_data_dir` 的归档旁边写入数据库的 `pg_dump --format=custom`，文件名为 `my-<previous>-to-<new>.dump`。

请在首次运行之前选定：之后再把实例从 SQLite 迁移到 PostgreSQL，并不是改一下变量就行。如果要改用别处的 PostgreSQL 服务器，请让 `my_postgres` 保持 false，在 `my_config` 中设置 `database: postgres`，在 `my_secrets` 中设置 `database_url`；每次升级之前请自行备份该数据库（[备份](database.md#backing-up)）。

<!-- source: voice-chat 8bc3ca3fbef4 -->
## 语音聊天

设置 `my_sfu: true` 后，服务器会作为同一个二进制文件和同一份配置的三个服务运行，就像 `compose.sfu.yaml` 所做的那样（[语音聊天](voice.md)）：`my` 以 `role = web` 运行在 `127.0.0.1:8080`，`my-worker` 以 `role = worker` 运行在 `127.0.0.1:8081`，`my-sfu` 以 `role = sfu` 运行在 `127.0.0.1:8082`。运行会设置 `voice = sfu`、`voice_sfu_public_ip` 和 `stream = postgres`（配合 `my_valkey` 时则保持 `stream = valkey`），Caddy 把 `/voice/sfu` 传给媒体节点，其余每个请求传给 `my`。它需要 `my_postgres` 和 `my_caddy`，缺少它们时会拒绝运行。

除了 80 和 443，还要向互联网开放 UDP 7882 和 TCP 7881（`voice_sfu_udp_port` 和 `voice_sfu_tcp_port`）；运行结束时会打印这些端口。当主机在 NAT 之后，或者它的默认路由不是它的公网地址时，请设置 `my_sfu_public_ip`。进入维护模式的升级会让三个服务都进入维护模式，每个服务有 35 秒的时间停止，足以让媒体节点把它的房间排空（[为部署排空一个节点](voice.md#drain-a-node-for-a-deploy)）。再次关闭 `my_sfu` 会停止并移除 `my-worker` 和 `my-sfu`。

<!-- source: monitoring 3ea8f30b2f48 -->
## 监控

每个部分都是各自独立的选项，并且都只监听回环地址。

- **`my_prometheus: true`** 会从发行版安装 Prometheus，监听 `127.0.0.1:9090`，设置 `metrics_exporter = prometheus`，并以任务名 `my` 抓取 `my` 的每个服务，告警规则取自该版本标签下的 [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml)（[告警](alerts.md)）。Prometheus 和 Grafana 会显示正在触发的告警。`my_alertmanager` 会把告警送达相关的人。如果想改用你自己的 Alertmanager，请把它写进 `/etc/prometheus/alertmanagers.d/*.yml` 中的文件，例如 `- targets: ["alertmanager.internal:9093"]`；Prometheus 会自行重新读取，无需重启。
  Prometheus 还会从 `/etc/prometheus/scrape.d/*.yml` 读取你自己的抓取配置，从 `/etc/prometheus/rules.d/*.yml` 读取规则文件，角色不会改动它们；如果 Prometheus 会拒绝其中某个文件，运行就会失败。Prometheus 在重启时（`sudo systemctl restart prometheus`）读取它们。
- **`my_node_exporter`、`my_postgres_exporter`、`my_valkey_exporter: true`** 会分别安装主机的 exporter（监听 `127.0.0.1:9100`）、`my_postgres` 的 PostgreSQL 的 exporter（监听 `127.0.0.1:9187`）和 `my_valkey` 的 Valkey 的 exporter（监听 `127.0.0.1:9121`）。Prometheus 以各自的任务名 `node`、`postgres` 或 `valkey` 抓取它们，并带上它们的告警规则（[告警](alerts.md#the-alerts)）；如果你在 `scrape.d` 中自己的抓取配置使用了相同的任务名，运行就会失败。node 和 Redis 的 exporter 来自发行版，PostgreSQL 的 exporter 来自它的发布版二进制文件。它以角色 `prometheus` 连接，该角色是 `pg_monitor` 的成员，并读取 `pg_stat_statements`；运行会把它加载到 `shared_preload_libraries` 中（因此会重启一次 PostgreSQL），并在数据库中创建它。
- **`my_alertmanager: true`** 会从发行版安装 Alertmanager，监听 `127.0.0.1:9093`，不开放其集群端口，并把它写进 `/etc/prometheus/alertmanagers.d/my.yml`。它把每条告警发送给 `my_alertmanager_receivers` 中接受该严重程度的接收方：`page` 立即发送，之后每小时重复一次；`ticket` 合并发送，之后每天重复一次（[严重程度](alerts.md#prometheus-and-alertmanager)）。接收方可以是发往 `to` 中各地址的 `email`（通过 `my_alertmanager_smtp_*`），也可以是向 `url` 发送的 POST：Slack 或 Mattermost 的传入 webhook（`slack`）、Discord 的（`discord`），或 Alertmanager 的 JSON（`webhook`）。请把 URL 和密码保存在 Ansible Vault 中。如需其他接收方和路由，请把你自己的配置放进 `my_alertmanager_config`，运行时会用 `amtool check-config` 检查它，并取代角色自带的配置写入，例如 `my_alertmanager_config: "{{ lookup('file', 'alertmanager.yml') }}"`。
- **`my_otlp: true`** 会安装监听 `127.0.0.1:4318` 的 OpenTelemetry Collector，并设置 `traces_exporter = otlp`（[追踪](running.md#traces)）。设置了 `my_otlp_endpoint` 时，Collector 会带着 `my_otlp_headers` 把追踪数据转发到该 OTLP/HTTP 端点，例如某个追踪服务。如果想保留更多追踪数据，请在 `my_config` 中调高 `traces_sample_ratio`。
- **`my_grafana: true`** 会从[它的 apt 仓库](https://grafana.com/docs/grafana/latest/setup-grafana/installation/debian/)安装 Grafana，监听 `127.0.0.1:3000`，以 Prometheus 为数据源，并带有 [`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json) 的仪表板，以及每个 exporter 的仪表板。同时设置了 `my_otlp` 时，还会安装 Tempo，它按 `my_tempo_retention` 保留追踪数据，作为 Grafana 的追踪数据源。注册和匿名访问都是关闭的；`my_grafana_admin_password` 会在 Grafana 首次启动时成为 `admin` 的密码，之后要更改需要 `sudo grafana cli admin reset-admin-password`。

请通过 SSH 隧道访问 Grafana：`ssh -L 3000:127.0.0.1:3000 social.example`，然后打开 `http://localhost:3000`。设置了 `my_caddy` 和 `my_grafana_path: /grafana` 时，Caddy 会改为在 `https://social.example/grafana/` 提供它，此时保护它的只有它自己的登录。

Alertmanager 没有登录，因此它只在回环地址上监听，Caddy 也绝不会提供它。要打开它的界面，以便在维护期间静默告警，请通过 SSH 隧道访问：`ssh -L 9093:127.0.0.1:9093 social.example`，然后打开 `http://localhost:9093`。

<!-- source: media-in-amazon-s3-or-google-cloud-storage 9dd7d9b69c1b -->
## Amazon S3 或 Google Cloud Storage 中的媒体

云上的存储桶不需要专门的变量：它的设置通过 `my_config` 和 `my_secrets` 提供，云的 SDK 所读取的内容则通过 `my_environment` 和 `my_credential_files` 提供。请让 `my_garage` 保持 false。

Amazon S3，或者 Cloudflare R2 这样的其他 S3 兼容存储，使用访问密钥：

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

通过 JSON API 使用 Google Cloud Storage（`blob = gcs`），把可以写入该存储桶的服务账号的密钥作为 Application Default Credentials：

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

Google Cloud Storage 也可以通过 HMAC 密钥应答 S3 API：`blob: s3`、`blob_s3_endpoint: https://storage.googleapis.com`，并把 HMAC 密钥用作 `blob_s3_access_key_id` 和 `blob_s3_secret_access_key`（[`blob`](../reference/configuration.md#blob)）。请用云自己的工具备份存储桶（[存储桶中的媒体](backup.md#media-in-a-bucket)）：升级只会归档主机上的目录。

<!-- source: on-the-host eb581195c35a -->
## 在主机上

| 路径 | 说明 |
| --- | --- |
| `/etc/systemd/system/my.service` | 服务。它以用户 `my` 运行 `/opt/my/current/my serve`，该用户可以打开 80 和 443 端口，并且只能写入 `/var/lib/my`，服务器有 35 秒的时间停止（[停止服务器](running.md#stop-the-server)） |
| `/etc/systemd/system/my.socket` | 服务的端口（v0.4.6 起）：由 systemd 持有，因此服务重启时连接会等待（[重启时不拒绝连接](running.md#restart-without-refusing-connections)）。请与服务一起停止：`sudo systemctl stop my.socket my` |
| `/etc/my/my.toml` | `my_config` 的设置 |
| `/etc/my/my.env` | `MY_CONFIG`、`my_environment` 的变量，以及每个机密的 `MY_<KEY>_FILE`，由服务读取 |
| `/etc/my/secrets/` | 每个机密一个文件，只有 `my` 能读取 |
| `/etc/my/credentials/` | `my_credential_files` 的文件，只有 `my` 能读取 |
| `/usr/local/sbin/my` | 像服务那样运行 `my` 的命令，使用它的用户、配置和工作目录：`sudo my tls status`、`sudo my admin ...`（[管理员 CLI](admin-cli.md)）。`MY_BINARY` 可以指定另一个二进制文件，例如尚未运行的版本 |
| `/opt/my/releases/<version>/` | 最近安装的版本，压缩包就在它们旁边（`my_keep_releases`） |
| `/var/backups/my/` | 最近几次升级所制作的归档和转储（`my_keep_releases`） |

服务器把日志写入 journal：`journalctl -u my`（配合 `my_sfu` 时还有 `-u my-worker` 和 `-u my-sfu`）。

<!-- source: upgrade 8c05c91a3491 -->
## 升级

请阅读发布说明，然后把 `my_version` 改为新版本（[跳过版本](database.md#skipping-releases)说明哪些版本可以跳过），并检查升级会做什么。下面的命令会用已安装的配置运行新版本的 `my upgrade -dry-run`，打印它将应用的 SQL 和将运行的数据升级步骤，不做其他任何更改：

```sh
ansible-playbook site.yml --ask-vault-pass -e '{"my_upgrade_dry_run": true}'
```

然后照常运行 playbook。当 `my_version` 与正在运行的版本不同时，它会按照[升级](database.md#upgrading)进行。只有在正在运行的服务器无法与升级并行继续运行时，它才会进入[维护模式](maintenance.md)，并打印下列哪些条件成立，或者都不成立：

- 主版本号发生变化，例如从 `v0.x` 到 `v1.x`；
- `my_upgrade_maintenance` 为 `true`；
- 新版本的 `my upgrade -dry-run` 列出了要运行的数据升级步骤，或者会删除表或列的计划，或者无法判断；
- 数据库是 SQLite，它的归档和单一写入者需要停止服务器。

设置 `my_upgrade_maintenance: true`（或 `-e '{"my_upgrade_maintenance": true}'`）可以强制进入维护模式。之后运行会：

1. 仅在维护模式下：通过 systemd drop-in `/etc/systemd/system/my.service.d/maintenance.conf`，以维护模式重启服务器；该文件在重启系统后仍然保留。
2. 把 `my_data_dir`（含 SQLite 数据库和媒体）归档为 `/var/backups/my/my-<previous>-to-<new>.tar.gz`，并转储 PostgreSQL。不进入维护模式时，转储仍然是一致的，而在此期间被删除的媒体文件不会被归档。
3. 运行新版本的 `my upgrade`。
4. 让 `/opt/my/current` 指向新版本，移除 drop-in，重启一次，并等到 `/readyz` 返回 `200`。
5. 删除较旧的版本和较早升级的备份。两者各保留最近 3 个，其中包括正在运行的版本和它的前一个版本；`my_keep_releases` 可设置其他数量，`0` 表示全部保留。在这一步之前失败的运行不会删除任何内容。要更久地保留某个备份，请在升级前将它复制到别处。

无论 `tls` 如何设置，维护模式都会在 `listen`（未设置 `listen` 时为 `:8080`）上提供纯 HTTP，所以在 `tls = acme` 时，升级期间 443 端口上没有任何应答（[由服务器提供 HTTPS](running.md#serving-https-from-the-server)）；使用 [Caddy](#caddy) 时，则由维护页面应答。

计划有意删除表或列的版本会在其发布说明中写明。除非给出 `-allow-destructive`，`my upgrade` 会拒绝这样的计划：先用 `my_upgrade_dry_run` 阅读计划，然后只对这一次升级使用 `-e '{"my_upgrade_allow_destructive": true}'` 运行，而不要在清单中设置它。该升级会像上面一样进入维护模式，并先进行备份。

如果 `my upgrade` 失败，运行会连同它的输出和备份的名称一起停止，服务器仍运行着之前的版本：升级进入了维护模式时，它仍处于维护模式，否则照常运行。请排除原因后再次运行 playbook：已经完成的步骤会发现没有事情可做。如果 `my_version` 已经在运行，这次运行不会触碰服务器。

<!-- source: rolling-back 442c4739c579 -->
### 回滚

没有反向迁移（[回滚](database.md#rolling-back)）。要回到之前，请恢复升级所制作的备份，并运行之前的版本：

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

然后把 `my_version` 改回之前的版本并运行 playbook。它会经历升级到该版本的过程，其步骤在恢复后的数据库上发现没有事情可做，然后让 `/opt/my/current` 指回去，并启动服务器。
