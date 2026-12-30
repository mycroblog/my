<!-- source: deploying-on-a-vps-with-ansible 656b7d17e821 -->
# Ansible で VPS にデプロイする

コンテナを使わずに、仮想専用サーバー（VPS）で `my` を動かす方法を説明します。Ansible の playbook が、リリースのバイナリ（[バイナリを入手する](running.md#get-the-binary)）を systemd のサービスとしてインストールします。既定はいちばん小さな構成です。プロセスは 1 つ（`role = all`）で、データベースは SQLite のファイル、メディアのファイルはディレクトリに置き、HTTPS は Let's Encrypt の証明書でサーバー自身が提供します（[サーバーから HTTPS を提供する](running.md#serving-https-from-the-server)）。

必要なものは次のとおりです。

- **ホスト**: `amd64` か `arm64` の Debian 13、または Ubuntu 24.04 か 26.04 で、`sudo` できるユーザーで SSH 接続できること。
- **制御マシン**: `ansible-core` 2.15 以降。playbook は組み込みのモジュールだけを使います。
- **ドメイン**: DNS がホストを指していて、ポート 80 と 443 がインターネットに開いていること。

<!-- source: start-the-server c2a20462a8a3 -->
## サーバーを起動する

playbook は、ソースの [`deploy/ansible`](../../deploy/ansible/site.yml) にあります。動かすリリースのタグから取得してください。

```sh
git clone --depth 1 --branch v0.1.0 https://github.com/mycroblog/my.git
cd my/deploy/ansible
cp inventory.example.yml inventory.yml
# Set the host, my_version and my_host in inventory.yml, then the key encryption key:
ansible-vault encrypt_string "$(openssl rand -base64 32)" --name my_kek   # paste the output into inventory.yml
ansible-playbook site.yml --ask-vault-pass
```

1 回の実行では、次のことを行います。

1. `my_version` の `my_<version>_linux_<arch>.tar.gz` をダウンロードし、リリースの `SHA256SUMS` と照合します。一致しないアーカイブは、何もインストールする前に実行を止めます。
2. それを `/opt/my/releases` の下の専用のディレクトリに、以前にインストールしたリリースと並べて展開します。
3. 設定を書き込み、新しいバイナリで `my config check` を実行します。問題があれば、その出力とともに実行が止まり、サーバーはそれまでどおり動き続けます。
4. そのリリースが動いているものでなければ、その `my upgrade` を実行してスキーマとデータのアップグレードの手順を適用し、`/opt/my/current` をそのリリースに向けます。最初の実行ではこれがデータベースを初期化し、インストール済みのインスタンスでは[アップグレード](#upgrade)になります。
5. 何かが変わっていればサービスを再起動し、`/readyz` が `200` を返すまで待ちます。

同じ変数で 2 回目を実行しても、何も変わりません。最初の証明書は、たいてい最初の起動から 1 分以内に取得されます。それまでのあいだ、実行は `/readyz` に問い合わせ続けます（既定では 5 分間）。

鍵暗号化鍵は、vault に入れるだけでなく、データベースのバックアップとは別の場所にも保管してください。復元したデータベースにはこの鍵が必要です（[鍵暗号化鍵の管理](key-management.md)）。

<!-- source: variables f810b9ea5ce9 -->
## 変数

`my_version`、`my_host`、`my_kek` は必須です。これらがないと、実行はすぐに止まります。

| 変数 | 既定値 | 内容 |
| --- | --- | --- |
| `my_version` | なし | 動かすリリース（`v0.1.0` など）。`latest` はありません。アップグレードのたびにこの変数を変えます |
| `my_host` | なし | 設定 [`host`](../reference/configuration.md#host)。インスタンスのドメインです |
| `my_kek` | なし | 鍵暗号化鍵 [`kek`](../reference/configuration.md#kek)。Ansible Vault に入れてください |
| `my_config` | `{}` | [設定リファレンス](../reference/configuration.md)にある、シークレット以外の設定をキーで指定します（`tls_acme_agree_terms: true` など）。playbook 自身の設定より優先されます |
| `my_secrets` | `{}` | シークレットの設定をキーで指定します（`mail_smtp_password` や `vapid_private_key` など）。それぞれ、サービスのユーザーだけが読めるファイルに書き込まれ、`MY_<KEY>_FILE` で指定されます。Ansible Vault に入れてください |
| `my_caddy` | `false` | `true` でサーバーの前に Caddy を置きます（[Caddy](#caddy)） |
| `my_caddy_media` | `true` | `my_caddy` のとき: `media_origin` のホストが `my_host` でなければ、そのホストでも `/media/` を提供します（[Caddy](#caddy)）。`false` にすると、そのホストはほかのものに任せます |
| `my_garage` | `false` | `true` でメディアをホスト上の Garage のバケットに置きます（[Garage](#garage)） |
| `my_garage_rpc_secret`, `my_garage_secret_key` | なし | `my_garage` のとき: それぞれ 16 進数 64 桁（`openssl rand -hex 32`）。Ansible Vault に入れてください |
| `my_garage_admin_token` | なし | `my_garage` のとき: Garage の管理 API のトークン（`openssl rand -base64 32`）。Ansible Vault に入れてください |
| `my_garage_key_id` | なし | `my_garage` のとき: サーバーのアクセスキー ID（`echo "GK$(openssl rand -hex 12)"`） |
| `my_garage_bucket` | `my-media` | メディアのバケット |
| `my_garage_version`, `my_garage_sha256` | `v2.6.0` とそのチェックサム | Garage のリリースと、`amd64` と `arm64` のバイナリの SHA-256 |
| `my_garage_dir` | `/var/lib/garage` | Garage のメタデータとデータ |
| `my_valkey` | `false` | `true` で `kv` と `stream` をホスト上の Valkey で動かします（[Valkey と Meilisearch](#valkey-and-meilisearch)） |
| `my_valkey_maxmemory`, `my_valkey_maxmemory_policy` | `256mb` と `noeviction` | `my_valkey` のとき、Valkey の `maxmemory`（`0` で上限なし）と `maxmemory-policy` です（[Valkey と Meilisearch](#valkey-and-meilisearch)） |
| `my_meilisearch` | `false` | `true` で全文検索をホスト上の Meilisearch で動かします（[Valkey と Meilisearch](#valkey-and-meilisearch)） |
| `my_meilisearch_master_key` | なし | `my_meilisearch` のとき: マスターキー。16 バイト以上（`openssl rand -base64 32`）。Ansible Vault に入れてください |
| `my_meilisearch_version`, `my_meilisearch_sha256` | `v1.60.2` とそのチェックサム | Meilisearch のリリースと、`amd64` と `arm64` のバイナリの SHA-256 |
| `my_meilisearch_dir` | `/var/lib/meilisearch` | Meilisearch のデータベース |
| `my_plugins` | `{}` | インストールする公式プラグイン。それぞれに `/etc/default` のファイルの環境変数を添えます（[プラグイン](#plugins)） |
| `my_sfu` | `false` | `true` でサーバー自身のメディアノードを使って音声チャットを動かします（[音声チャット](#voice-chat)）。`my_postgres` と `my_caddy` が必要です |
| `my_sfu_public_ip` | デフォルトルートのアドレス | ホストの公開アドレス。メディアノードがブラウザーに伝えます |
| `my_prometheus` | `false` | `true` で Prometheus をアラートのルールとともにインストールします（[監視](#monitoring)） |
| `my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter` | `false` | `true` でホスト、PostgreSQL、Valkey のエクスポーターを、そのアラートのルールとダッシュボードとともにインストールします。いずれも `my_prometheus` が必要で、あとの 2 つは `my_postgres` または `my_valkey` も必要です（[監視](#monitoring)） |
| `my_postgres_exporter_version`, `my_postgres_exporter_sha256` | `0.21.1` とそのチェックサム | PostgreSQL エクスポーターのリリースと、`amd64` と `arm64` のアーカイブの SHA-256 |
| `my_disabled_alerts` | `[]` | 外すアラートの名前。たとえば `MyAPILatencyHigh`（[アラートを外す](alerts.md#leaving-an-alert-out)） |
| `my_alertmanager` | `false` | `true` で Alertmanager をインストールし、重大度ごとにアラートを送ります。`my_prometheus` が必要です（[監視](#monitoring)） |
| `my_alertmanager_receivers` | `[]` | 受信先ごとに `{type: email, to: [...]}` または `{type: slack, discord or webhook, url: ...}`。`severities` を添えられ、既定は `[page, ticket]` です。URL は Ansible Vault に入れてください |
| `my_alertmanager_smtp_smarthost`, `_from`, `_username`, `_password`, `_require_tls` | なし、`true` | `email` の受信先のとき: SMTP サーバー（`host:port`）、送信者、サーバーが求める場合の認証情報、STARTTLS を必須にするか。パスワードは Ansible Vault に入れてください |
| `my_alertmanager_config` | なし | 自分で書いた Alertmanager の設定の YAML。ロールのものの代わりに書き込まれます |
| `my_otlp` | `false` | `true` で OpenTelemetry Collector をインストールし、トレースをそこに送ります（[監視](#monitoring)） |
| `my_otlp_endpoint`, `my_otlp_headers` | なし | Collector が OTLP/HTTP でトレースを転送する先と、そのリクエストのヘッダー。ヘッダーは Ansible Vault に入れてください |
| `my_grafana` | `false` | `true` で Grafana をダッシュボードとともに、`my_otlp` もあれば Tempo もインストールします。`my_prometheus` が必要です（[監視](#monitoring)） |
| `my_grafana_admin_password` | なし | `my_grafana` のとき: ユーザー `admin` のパスワード。12 文字以上。Ansible Vault に入れてください |
| `my_grafana_path` | なし | `my_grafana` と `my_caddy` のとき: Caddy が Grafana を提供する `host` のパス（`/grafana` など） |
| `my_otelcol_version`, `my_tempo_version` とその `_sha256` | `0.167.0`、`3.1.2` とそのチェックサム | Collector と Tempo のリリースと、`amd64` と `arm64` のパッケージの SHA-256 |
| `my_tempo_retention` | `168h` | Tempo がトレースを保持する期間 |
| `my_postgres` | `false` | `true` でデータベースを SQLite ではなくホスト上の PostgreSQL で動かします（[PostgreSQL](#postgresql)） |
| `my_postgres_version` | `18` | インストールする PostgreSQL のメジャーバージョン |
| `my_postgres_database` | `my` | データベースの名前 |
| `my_gomemlimit` | なし | サーバーの各プロセスの `GOMEMLIMIT`。たとえば `512MiB`（[メモリの上限](running.md#memory-limit-gomemlimit)）。スワップのないホストでは、サーバーのプロセス、`my_valkey_maxmemory`、PostgreSQL のメモリが余裕を持って収まるように設定してください（[メモリ](production-checklist.md#operations)） |
| `my_environment` | `{}` | `MY_*` 以外のサーバーの環境変数（`GOOGLE_APPLICATION_CREDENTIALS`、`AWS_REGION`、`OTEL_EXPORTER_OTLP_ENDPOINT` など）。値にシングルクォートと改行は含められません |
| `my_credential_files` | `{}` | 名前ごとのファイル。`/etc/my/credentials/` に書き込まれ、`my` だけが読めます（Google のサービスアカウントの JSON キーなど）。中身は Ansible Vault に入れてください |
| `my_release_url` | `https://github.com/mycroblog/my/releases/download` | アーカイブと `SHA256SUMS` のダウンロード元。ミラーのためのものです |
| `my_user` | `my` | サーバーを動かすシステムユーザー |
| `my_install_dir` | `/opt/my` | リリースと、動いているリリースへのリンク `current` |
| `my_config_dir` | `/etc/my` | 設定、環境ファイル、シークレット |
| `my_data_dir` | `/var/lib/my` | 作業ディレクトリ。SQLite のデータベース `my.db` と、`blobs` のメディアがあります |
| `my_backup_dir` | `/var/backups/my` | アップグレードが最初に取る `my_data_dir` のアーカイブを書き込む場所 |
| `my_keep_releases` | `3` | アップグレードのあとに残すリリースの数と、バックアップを残すアップグレードの回数。`0` ですべて残します（[アップグレード](#upgrade)） |
| `my_upgrade_dry_run` | `false` | `true` で `my_version` へのアップグレードが何をするかを表示し、それ以外は何も変えません（[アップグレード](#upgrade)） |
| `my_upgrade_maintenance` | `false` | `true` で、必要のないアップグレードでもメンテナンスモードに入ります（[アップグレード](#upgrade)） |
| `my_upgrade_allow_destructive` | `false` | `true` にすると `my upgrade -allow-destructive` を実行します。計画が意図してテーブルや列を削除するアップグレードのためのものです（[アップグレード](#upgrade)） |
| `my_readyz_retries` | `60` | 実行が失敗するまでに、5 秒おきに `/readyz` に問い合わせる回数 |

playbook は、`host` を `my_host` から、`tls = acme`、`blob_fs_dir`、シークレットの `kek` と `database_url`（SQLite のファイル）を設定します。`my_config` と `my_secrets` はこれらより優先されます。`tls = acme` には `tls_acme_agree_terms: true` が必要で、これによって認証局の利用規約に同意します。これがないと、`my config check` が実行を止めます。

YAML では `"off"` と `"on"` を引用符で囲んでください。囲まないと YAML はこれらを真偽値として読み、`tls: off` は `my config check` で失敗します。

Let's Encrypt の制限を消費せずに playbook を試すには、そのステージング環境から始めてください（[ACME の認証局の証明書](running.md#certificates-from-an-acme-certificate-authority)）。

```yaml
my_config:
  tls_acme_agree_terms: true
  tls_acme_directory: https://acme-staging-v02.api.letsencrypt.org/directory
```

<!-- source: caddy faa0ba8bad82 -->
## Caddy

`my_caddy: true` にすると、実行は [Caddy の apt リポジトリ](https://caddyserver.com/docs/install#debian-ubuntu-raspbian)から Caddy をインストールします。Caddy は自分で取得・更新する証明書でポート 80 と 443 の `host` を提供し、`compose.caddy.yaml` と同じように、すべてのリクエストをサーバーに渡します。このときサーバーは `tls = off` で `127.0.0.1:8080` で待ち受け、転送されたクライアントのアドレスはループバックからのものだけを信頼します（`trusted_proxies`）。サーバー自身の HTTPS ではできないことのために Caddy を選んでください（[Caddy との比較](running.md#checks-and-running-it)）。アップグレード中も、Caddy はポート 443 でサーバーのメンテナンスページを返し続けます。

`my_config` の `media_origin` が、[メディアの前に置く CDN](cdn.md) 用の `https://media.example.org` のように別のホストを指しているときは、Caddy はそのホストも提供します。`/media/` はサーバーに渡し、それ以外のパスにはすべて `404` を返します。こうすると CDN は、Enterprise プランより下の Cloudflare がするように、その `Host` でリクエストを送れます。Caddy はそのホストの証明書も `host` と同じように取得するので、CDN はポート 80 の平文の HTTP をサーバーに渡す必要があります（Cloudflare では「Always Use HTTPS」をオフにしてください）。メディアのホストをこの Caddy 以外のものが提供するときは、`my_caddy_media: false` にしてください。

<!-- source: garage 35db33ebaad8 -->
## Garage

`my_garage: true` にすると、実行は [Garage](https://garagehq.deuxfleurs.fr/) を、ループバックで待ち受ける 1 つのノードとしてインストールします。`compose.s3.yaml` のプロファイル `garage` と同じです。`my_garage_version` のバイナリをダウンロードして `my_garage_sha256` と照合し、サービス `garage` として動かし、ノードに役割を与え、サーバーのキーをインポートし、バケットを作り、`blob = s3` と `blob_s3_*` の設定を行います。メディアは引き続きサーバー自身が提供するので、Garage にインターネットから届くことはありません。アップグレードは Garage を少しのあいだ止め、`my_garage_dir` を `my-<previous>-to-<new>-garage.tar.gz` としてアーカイブします。

Garage のバージョンを変える実行は、先にそのメタデータを `/var/backups/my` に `garage-<version>-meta.tar.gz` としてアーカイブします。Garage 2.5 以降は、古いバージョンには戻せません。`my` を前のリリースに戻すときも、`my_garage_version` はそのままにしてください。

これは最初の実行の前に選んでください。メディアはディレクトリからバケットへひとりでには移りません。ほかの場所のストア（Amazon S3、Cloudflare R2、MinIO など）を使うには、`my_garage` を false のままにして、`my_config` に `blob: s3` と `blob_s3_*` の設定を、`my_secrets` に `blob_s3_secret_access_key` を設定してください（[`blob`](../reference/configuration.md#blob)）。

<!-- source: valkey-and-meilisearch 091af286ee66 -->
## Valkey と Meilisearch

`my_valkey: true` にすると、実行は Valkey をディストリビューションからインストールし、TCP のポートを閉じて Unix ソケット `/run/valkey/valkey-server.sock` だけで待ち受けるようにし、ユーザー `my` をソケットを使えるグループに加え、`kv = valkey`、`stream = valkey`、`valkey_url` を設定します。パスワードはありません。実行は `my_valkey_maxmemory` と `my_valkey_maxmemory_policy` を `/etc/valkey/valkey.conf` に書き込み（このファイルのほかの行には手を触れません）、これらが変わったときに Valkey を再起動します。この上限があるので [MyValkeyMemoryNearMax](alerts.md#myvalkeymemorynearmax) が発火できます。`my_valkey_maxmemory: 0` で上限をなくせます。`noeviction` のままにしてください。サーバーは Valkey にリースやロックを置いており、キーを追い出すポリシーでは、保持している間にそれらが消えてしまいます。上限に達すると、Valkey はサーバーの書き込みを拒否し、エントリーが期限切れになるまで、書き込みはエラーで失敗します。

`my_meilisearch: true` にすると、実行は `my_meilisearch_version` のバイナリを `my_meilisearch_sha256` と照合してインストールし、サービス `meilisearch` として `127.0.0.1:7700` で、マスターキー付きの本番モードで動かします。サーバーのインデックスだけを使えるキーを作り（[Meilisearch](search-engines.md#meilisearch)）、そのキーで `search = meilisearch` を設定します。インデックスはデータベースから作り直せる（`sudo my search rebuild`、[全文検索](search.md)）ので、アップグレードはこれをバックアップしません。新しいバージョンの Meilisearch は、起動するときに自分のデータベースを更新します。古いバージョンに戻すには、`my_meilisearch_dir` を空にしてインデックスを作り直してください。

<!-- source: plugins d0319475b899 -->
## プラグイン

`my_plugins` には、Debian 13、Ubuntu 24.04、Ubuntu 26.04 で mycroblog/plugin の apt リポジトリ（<https://plugins.mycroblog.dev/>）からインストールする[公式プラグイン](plugins.md)を書きます。それぞれには、vault から書く `/etc/default/<plugin>` の環境変数か、`{}` を添えます。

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

`EXTRA_ARGS` は、ロールがプラグインの起動に使うフラグ（`-address` と `-socket-mode`）に、プラグインのフラグを足します。フラグは空白で区切り、フラグの値に空白は使えません。

```yaml
my_plugins:
  my-media-ffmpeg:
    EXTRA_ARGS: -hevc=false
```

実行はそれぞれの最新版をインストールし、`unix:///run/<plugin>/plugin.sock` で起動し、ユーザー `my` をプラグインのグループに加えます。サーバーにプラグインを使わせる設定は `my_config` に書いてください。プラグインは my のあるリリースのプロトコルを話します。`my_version` を変えたら `apt` でプラグインもアップグレードし、`sudo my plugin test --kind probe unix:///run/<plugin>/plugin.sock` で確かめてください。

<!-- source: postgresql 347122673a25 -->
## PostgreSQL

`my_postgres: true` にすると、実行は [PostgreSQL の apt リポジトリ](https://wiki.postgresql.org/wiki/Apt)から PostgreSQL をインストールします。これにより、サポートするどの OS にも同じバージョンが入ります。ロール `my` と、それが所有するデータベース `my` を作り、`database = postgres` を設定します。サーバーは Unix ソケットを通じて自分のユーザーのロールで接続するのでパスワードはなく、PostgreSQL は `localhost` だけで待ち受けたままです。アップグレードは、`my_data_dir` のアーカイブの隣に、データベースの `pg_dump --format=custom` も `my-<previous>-to-<new>.dump` として書き込みます。

これは最初の実行の前に選んでください。あとからインスタンスを SQLite から PostgreSQL に移すのは、変数を変えれば済むことではありません。代わりにほかの場所の PostgreSQL サーバーを使うには、`my_postgres` を false のままにして、`my_config` に `database: postgres` を、`my_secrets` に `database_url` を設定してください。そのデータベースは、アップグレードの前に毎回自分でバックアップしてください（[バックアップ](database.md#backing-up)）。

<!-- source: voice-chat 8bc3ca3fbef4 -->
## 音声チャット

`my_sfu: true` にすると、サーバーは同じバイナリと設定の 3 つのサービスとして動きます。`compose.sfu.yaml` と同じです（[音声チャット](voice.md)）。`127.0.0.1:8080` の `role = web` の `my`、`127.0.0.1:8081` の `role = worker` の `my-worker`、`127.0.0.1:8082` の `role = sfu` の `my-sfu` です。実行は `voice = sfu`、`voice_sfu_public_ip`、`stream = postgres` を設定し（`my_valkey` のときは `stream = valkey` のままにします）、Caddy は `/voice/sfu` をメディアノードに、それ以外のすべてのリクエストを `my` に渡します。`my_postgres` と `my_caddy` が必要で、これらがないと実行を拒否します。

80 と 443 のほかに、UDP 7882 と TCP 7881 をインターネットに開いてください（`voice_sfu_udp_port` と `voice_sfu_tcp_port`）。実行は最後にこれらのポートを表示します。ホストが NAT の内側にあるときや、デフォルトルートが公開アドレスでないときは、`my_sfu_public_ip` を設定してください。メンテナンスモードに入るアップグレードは 3 つのサービスすべてをメンテナンスモードにし、それぞれに停止までの 35 秒を与えます。これでメディアノードがルームを退避させる時間がまかなえます（[デプロイのためにノードを退避させる](voice.md#drain-a-node-for-a-deploy)）。`my_sfu` を再び off にすると、`my-worker` と `my-sfu` を止めて取り除きます。

<!-- source: monitoring 3ea8f30b2f48 -->
## 監視

それぞれが独立したオプションで、どれもループバックだけで待ち受けます。

- **`my_prometheus: true`** は、Prometheus をディストリビューションから `127.0.0.1:9090` にインストールし、`metrics_exporter = prometheus` を設定して、`my` の各サービスをジョブ `my` としてスクレイプします。アラートのルールは、リリースのタグの [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml) です（[アラート](alerts.md)）。発火しているアラートは Prometheus と Grafana に表示されます。`my_alertmanager` は、アラートを人に届けます。代わりに自分の Alertmanager を使うには、`- targets: ["alertmanager.internal:9093"]` のように `/etc/prometheus/alertmanagers.d/*.yml` のファイルに書いてください。Prometheus は再起動しなくても、このファイルを自分で読み直します。
  Prometheus は、自分で用意したスクレイプ設定を `/etc/prometheus/scrape.d/*.yml` から、ルールファイルを `/etc/prometheus/rules.d/*.yml` から読み込みます。ロールはこれらに手を触れません。Prometheus が受け付けないファイルがあると、実行は失敗します。Prometheus がこれらを読むのは再起動したとき（`sudo systemctl restart prometheus`）です。
- **`my_node_exporter`、`my_postgres_exporter`、`my_valkey_exporter: true`** は、ホストのエクスポーターを `127.0.0.1:9100` に、`my_postgres` の PostgreSQL のエクスポーターを `127.0.0.1:9187` に、`my_valkey` の Valkey のエクスポーターを `127.0.0.1:9121` にインストールします。Prometheus はそれぞれを、`node`、`postgres`、`valkey` という自分のジョブとしてスクレイプし、そのアラートのルールを使います（[アラート](alerts.md#the-alerts)）。`scrape.d` にある自分のスクレイプ設定が同じジョブ名を使うと、実行は失敗します。node エクスポーターと Redis エクスポーターはディストリビューションから、PostgreSQL エクスポーターはリリースのバイナリから入れます。PostgreSQL エクスポーターは `pg_monitor` のメンバーであるロール `prometheus` で接続し、`pg_stat_statements` を読みます。これは、実行が `shared_preload_libraries` に読み込ませ（そのとき PostgreSQL を 1 回再起動します）、データベースに作成します。
- **`my_alertmanager: true`** は、Alertmanager をディストリビューションから `127.0.0.1:9093` に、クラスターのポートなしでインストールし、`/etc/prometheus/alertmanagers.d/my.yml` に書きます。各アラートは、その重大度を受け付ける `my_alertmanager_receivers` の受信先に送られます。`page` はすぐに、その後 1 時間ごとに、`ticket` はまとめて、その後 1 日ごとに送ります（[重大度](alerts.md#prometheus-and-alertmanager)）。受信先は、`to` のアドレスへの `email`（`my_alertmanager_smtp_*` 経由）か、`url` への POST です。Slack または Mattermost の Incoming Webhook（`slack`）、Discord のもの（`discord`）、Alertmanager の JSON（`webhook`）が使えます。URL とパスワードは Ansible Vault に入れてください。ほかの受信先やルートが必要なら、自分の設定を `my_alertmanager_config` に入れてください。実行は `amtool check-config` でこれを検査し、ロールのものの代わりに書き込みます（`my_alertmanager_config: "{{ lookup('file', 'alertmanager.yml') }}"` など）。
- **`my_otlp: true`** は、OpenTelemetry Collector を `127.0.0.1:4318` にインストールし、`traces_exporter = otlp` を設定します（[トレース](running.md#traces)）。`my_otlp_endpoint` があると、Collector はトレースをその OTLP/HTTP のエンドポイント（トレースのサービスなど）に `my_otlp_headers` 付きで転送します。より多くを残すには、`my_config` の `traces_sample_ratio` を上げてください。
- **`my_grafana: true`** は、[Grafana の apt リポジトリ](https://grafana.com/docs/grafana/latest/setup-grafana/installation/debian/)から Grafana を `127.0.0.1:3000` にインストールし、Prometheus をデータソースに、[`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json) と各エクスポーターのものをダッシュボードにします。`my_otlp` もあれば、トレースを `my_tempo_retention` のあいだ保持する Tempo も、Grafana のトレースのデータソースとしてインストールします。サインアップと匿名のアクセスは無効です。`my_grafana_admin_password` は Grafana の最初の起動時に `admin` のパスワードになり、あとから変えるには `sudo grafana cli admin reset-admin-password` が必要です。

Grafana には SSH トンネル `ssh -L 3000:127.0.0.1:3000 social.example` を通じて、`http://localhost:3000` で接続してください。`my_caddy` と `my_grafana_path: /grafana` があると、代わりに Caddy が `https://social.example/grafana/` で提供します。このとき Grafana を守るのはそのサインインだけです。

Alertmanager にはサインインがないため、ループバックにとどまり、Caddy は決してこれを提供しません。メンテナンス中にアラートをサイレンスするための UI には、SSH トンネル `ssh -L 9093:127.0.0.1:9093 social.example` を通じて、`http://localhost:9093` で接続してください。

<!-- source: media-in-amazon-s3-or-google-cloud-storage 9dd7d9b69c1b -->
## Amazon S3 や Google Cloud Storage のメディア

クラウドのバケットには専用の変数は要りません。その設定は `my_config` と `my_secrets` で、クラウドの SDK が読むものは `my_environment` と `my_credential_files` で渡します。`my_garage` は false のままにしてください。

Amazon S3、または Cloudflare R2 などの S3 互換のストアを、アクセスキーで使う場合:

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

Google Cloud Storage をその JSON API（`blob = gcs`）で、バケットに書き込めるサービスアカウントのキーを Application Default Credentials として使う場合:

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

Google Cloud Storage は HMAC キーで S3 API にも応答します。`blob: s3`、`blob_s3_endpoint: https://storage.googleapis.com` とし、HMAC キーを `blob_s3_access_key_id` と `blob_s3_secret_access_key` に設定します（[`blob`](../reference/configuration.md#blob)）。バケットはクラウド自身のツールでバックアップしてください（[バケットのメディア](backup.md#media-in-a-bucket)）。アップグレードがアーカイブするのはホストのディレクトリだけです。

<!-- source: on-the-host eb581195c35a -->
## ホスト上のファイル

| パス | 内容 |
| --- | --- |
| `/etc/systemd/system/my.service` | サービス。`/opt/my/current/my serve` をユーザー `my` で動かします。このユーザーはポート 80 と 443 を開けて、`/var/lib/my` にだけ書き込めます。サーバーには停止までに 35 秒を与えます（[サーバーを止める](running.md#stop-the-server)） |
| `/etc/systemd/system/my.socket` | サービスのポート（v0.4.6 以降）。systemd が持つので、サービスの再起動中も接続は待ちます（[接続を拒否せずに再起動する](running.md#restart-without-refusing-connections)）。サービスと一緒に止めます: `sudo systemctl stop my.socket my` |
| `/etc/my/my.toml` | `my_config` の設定 |
| `/etc/my/my.env` | `MY_CONFIG`、`my_environment` の変数、各シークレットの `MY_<KEY>_FILE`。サービスが読み込みます |
| `/etc/my/secrets/` | シークレットごとに 1 つのファイル。`my` だけが読めます |
| `/etc/my/credentials/` | `my_credential_files` のファイル。`my` だけが読めます |
| `/usr/local/sbin/my` | サービスと同じユーザー、設定、作業ディレクトリで `my` のコマンドを実行します: `sudo my tls status`、`sudo my admin ...`（[管理 CLI](admin-cli.md)）。`MY_BINARY` で別のバイナリ（まだ動かしていないリリースなど）を指定できます |
| `/opt/my/releases/<version>/` | 直近にインストールしたリリースと、その隣にあるアーカイブ（`my_keep_releases`） |
| `/var/backups/my/` | 直近のアップグレードが取ったアーカイブとダンプ（`my_keep_releases`） |

サーバーはジャーナルにログを書きます: `journalctl -u my`（`my_sfu` のときは `-u my-worker`、`-u my-sfu` も）。

<!-- source: upgrade 8c05c91a3491 -->
## アップグレード

リリースノートを読んでから、`my_version` を新しいリリースに変え（飛ばしてよいリリースは[リリースを飛ばす](database.md#skipping-releases)にあります）、アップグレードが何をするかを確認します。次のコマンドは、インストール済みの設定で新しいリリースの `my upgrade -dry-run` を実行し、適用する SQL と実行するデータアップグレードの手順を表示して、それ以外は何も変えません。

```sh
ansible-playbook site.yml --ask-vault-pass -e '{"my_upgrade_dry_run": true}'
```

そのあと、いつもどおり playbook を実行します。`my_version` が動いているリリースと違うときは、[アップグレード](database.md#upgrading)の手順に従います。[メンテナンスモード](maintenance.md)に入るのは、動いているサーバーがアップグレードと並んで動き続けられないときだけです。次のどれが当てはまったか、あるいはどれも当てはまらなかったかを表示します。

- メジャーバージョンが変わる（`v0.x` から `v1.x` など）。
- `my_upgrade_maintenance` が `true` である。
- 新しいリリースの `my upgrade -dry-run` が、実行するデータアップグレードの手順か、テーブルや列を削除する計画を示す。または、それを判断できない。
- データベースが SQLite である。そのアーカイブと単一の書き手のために、サーバーを止める必要があります。

それでもメンテナンスモードに入るには、`my_upgrade_maintenance: true`（または `-e '{"my_upgrade_maintenance": true}'`）を設定します。そのあと実行は次のことをします。

1. メンテナンスモードのときだけ、systemd のドロップイン `/etc/systemd/system/my.service.d/maintenance.conf` を通じて、サーバーをメンテナンスモードで再起動します。このドロップインは再起動後も残ります。
2. SQLite のデータベースとメディアを含む `my_data_dir` を、`/var/backups/my/my-<previous>-to-<new>.tar.gz` としてアーカイブし、PostgreSQL をダンプします。メンテナンスモードでなくてもダンプは一貫しており、その間に消えたメディアのファイルはアーカイブに含まれません。
3. 新しいリリースの `my upgrade` を実行します。
4. `/opt/my/current` を新しいリリースに向け、ドロップインを取り除いて一度だけ再起動し、`/readyz` が `200` を返すまで待ちます。
5. 古いリリースと、古いアップグレードのバックアップを削除します。どちらも直近の 3 つが残り、そこには動作中のリリースとその 1 つ前のリリースが含まれます。`my_keep_releases` で数を変えられ、`0` ですべて残します。この手順より前に失敗した実行は何も削除しません。バックアップをもっと長く残すには、アップグレードの前に別の場所へコピーしてください。

メンテナンスモードは、`tls` の値にかかわらず、`listen`（`listen` が未設定なら `:8080`）で平文の HTTP を提供します。そのため `tls = acme` では、アップグレード中はポート 443 で何も応答しません（[サーバーから HTTPS を提供する](running.md#serving-https-from-the-server)）。[Caddy](#caddy) があれば、メンテナンスページが応答します。

計画が意図してテーブルや列を削除するリリースは、リリースノートにそう書いています。`my upgrade` は `-allow-destructive` が与えられない限り、そうした計画を拒否します。`my_upgrade_dry_run` で計画を読んでから、その1回のアップグレードだけを `-e '{"my_upgrade_allow_destructive": true}'` で実行してください。インベントリには設定しないでください。このアップグレードは、上と同じようにメンテナンスモードに入り、先にバックアップを取ります。

`my upgrade` が失敗すると、実行はその出力とバックアップの名前を示して止まり、サーバーは前のリリースのままです。アップグレードがメンテナンスモードに入っていればメンテナンスモードにとどまり、そうでなければこれまでどおり動き続けます。原因を直して、もう一度 playbook を実行してください。完了した手順には、やることが残っていません。`my_version` がすでに動いている実行は、サーバーに触れません。

<!-- source: rolling-back 442c4739c579 -->
### ロールバック

逆方向のマイグレーションはありません（[ロールバック](database.md#rolling-back)）。元に戻すには、アップグレードが取ったバックアップを復元し、前のリリースを動かします。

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

そのあと `my_version` を前のリリースに戻して、playbook を実行します。そのリリースへのアップグレードの手順を通りますが、復元したデータベースではどの手順もやることがなく、`/opt/my/current` を元に戻してサーバーを起動します。
