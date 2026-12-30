<!-- source: deploying-on-a-vps-with-ansible 656b7d17e821 -->
# 用 Ansible 部署到 VPS

本頁說明如何不使用容器，在虛擬私人伺服器上執行 `my`：由一份 Ansible playbook 把某個版本的二進位檔（[取得二進位檔](running.md#get-the-binary)）安裝為 systemd 服務。預設值是最小的配置：一個程序（`role = all`）搭配一個 SQLite 檔案，媒體檔案放在一個目錄中，由伺服器自己提供 HTTPS，憑證來自 Let's Encrypt（[由伺服器提供 HTTPS](running.md#serving-https-from-the-server)）。

你需要：

- **主機**：Debian 13，或 Ubuntu 24.04 或 26.04，架構為 `amd64` 或 `arm64`，你透過 SSH 以一位可以 `sudo` 的使用者連線到它。
- **控制端機器**：`ansible-core` 2.15 或更新版本。playbook 只使用它的內建模組。
- **一個網域**：其 DNS 指向該主機，且 80 和 443 連接埠對網際網路開放。

<!-- source: start-the-server c2a20462a8a3 -->
## 啟動伺服器

playbook 位於原始碼的 [`deploy/ansible`](../../deploy/ansible/site.yml)。請從你所執行版本的標籤取得它：

```sh
git clone --depth 1 --branch v0.1.0 https://github.com/mycroblog/my.git
cd my/deploy/ansible
cp inventory.example.yml inventory.yml
# Set the host, my_version and my_host in inventory.yml, then the key encryption key:
ansible-vault encrypt_string "$(openssl rand -base64 32)" --name my_kek   # paste the output into inventory.yml
ansible-playbook site.yml --ask-vault-pass
```

一次執行會：

1. 下載 `my_version` 對應的 `my_<version>_linux_<arch>.tar.gz`，並用該版本的 `SHA256SUMS` 驗證。如果壓縮檔不相符，執行會在安裝任何東西之前停止。
2. 把它解壓縮到 `/opt/my/releases` 底下它自己的目錄，與先前安裝的版本並列。
3. 寫入設定，並用新的二進位檔執行 `my config check`。發生問題時，執行會連同其輸出一起停止，伺服器則維持原樣繼續執行。
4. 如果該版本不是正在執行的版本，就執行它的 `my upgrade`，它會套用結構描述與資料升級步驟，然後讓 `/opt/my/current` 指向它。第一次執行時，這會初始化資料庫；在已安裝的實例上，這就是[升級](#upgrade)。
5. 只要有任何內容改變，就重新啟動服務，並等到 `/readyz` 回應 `200`。

用相同變數再執行一次，不會改變任何東西。第一張憑證通常在第一次啟動後一分鐘內就會取得；在那之前，執行會持續詢問 `/readyz`，預設最長 5 分鐘。

金鑰加密金鑰除了放在 vault 中，也要與資料庫備份分開保存：還原後的資料庫需要它（[管理金鑰加密金鑰](key-management.md)）。

<!-- source: variables f810b9ea5ce9 -->
## 變數

`my_version`、`my_host` 和 `my_kek` 是必要的；缺少它們時，執行會立即停止。

| 變數 | 預設值 | 說明 |
| --- | --- | --- |
| `my_version` | 無 | 要執行的版本，例如 `v0.1.0`。沒有 `latest`：每次升級都是對這個變數的一次變更 |
| `my_host` | 無 | 設定 [`host`](../reference/configuration.md#host)，也就是實例的網域 |
| `my_kek` | 無 | 金鑰加密金鑰，也就是 [`kek`](../reference/configuration.md#kek)。請把它存放在 Ansible Vault 中 |
| `my_config` | `{}` | [設定參考](../reference/configuration.md)中除機密以外的設定，以其鍵名給出，例如 `tls_acme_agree_terms: true`。它們會覆寫 playbook 自己的設定 |
| `my_secrets` | `{}` | 機密設定，以其鍵名給出，例如 `mail_smtp_password` 或 `vapid_private_key`。每一項都會寫入一個只有服務的使用者能讀取的檔案，由 `MY_<KEY>_FILE` 指定。請把它們存放在 Ansible Vault 中 |
| `my_caddy` | `false` | `true` 會在伺服器前面放置 Caddy（[Caddy](#caddy)） |
| `my_caddy_media` | `true` | 搭配 `my_caddy`：當 `media_origin` 的主機不是 `my_host` 時，也在該主機上提供 `/media/`（[Caddy](#caddy)）。`false` 會把那個主機留給其他東西處理 |
| `my_garage` | `false` | `true` 會把媒體存放在主機上 Garage 的一個 bucket 中（[Garage](#garage)） |
| `my_garage_rpc_secret`, `my_garage_secret_key` | 無 | 搭配 `my_garage`：各為 64 位十六進位數字（`openssl rand -hex 32`）。請把它們存放在 Ansible Vault 中 |
| `my_garage_admin_token` | 無 | 搭配 `my_garage`：Garage 管理 API 的權杖（`openssl rand -base64 32`）。請把它存放在 Ansible Vault 中 |
| `my_garage_key_id` | 無 | 搭配 `my_garage`：伺服器的存取金鑰 ID（`echo "GK$(openssl rand -hex 12)"`） |
| `my_garage_bucket` | `my-media` | 媒體的 bucket |
| `my_garage_version`, `my_garage_sha256` | `v2.6.0` 與其檢查碼 | Garage 的版本，以及它在 `amd64` 和 `arm64` 上的二進位檔的 SHA-256 |
| `my_garage_dir` | `/var/lib/garage` | Garage 的中繼資料與資料 |
| `my_valkey` | `false` | `true` 會在主機上以 Valkey 執行 `kv` 和 `stream`（[Valkey 與 Meilisearch](#valkey-and-meilisearch)） |
| `my_valkey_maxmemory`, `my_valkey_maxmemory_policy` | `256mb` 和 `noeviction` | 搭配 `my_valkey`：Valkey 的 `maxmemory`（`0` 表示不設上限）與 `maxmemory-policy`（[Valkey 與 Meilisearch](#valkey-and-meilisearch)） |
| `my_meilisearch` | `false` | `true` 會在主機上以 Meilisearch 執行全文檢索（[Valkey 與 Meilisearch](#valkey-and-meilisearch)） |
| `my_meilisearch_master_key` | 無 | 搭配 `my_meilisearch`：主金鑰，至少 16 位元組（`openssl rand -base64 32`）。請把它存放在 Ansible Vault 中 |
| `my_meilisearch_version`, `my_meilisearch_sha256` | `v1.60.2` 與其檢查碼 | Meilisearch 的版本，以及它在 `amd64` 和 `arm64` 上的二進位檔的 SHA-256 |
| `my_meilisearch_dir` | `/var/lib/meilisearch` | Meilisearch 的資料庫 |
| `my_plugins` | `{}` | 要安裝的官方外掛，每個都附上它的 `/etc/default` 檔案中的環境變數（[外掛](#plugins)） |
| `my_sfu` | `false` | `true` 會以伺服器自己的媒體節點執行語音聊天（[語音聊天](#voice-chat)）。需要 `my_postgres` 和 `my_caddy` |
| `my_sfu_public_ip` | 預設路由的位址 | 主機的公開位址，媒體節點會把它提供給瀏覽器 |
| `my_prometheus` | `false` | `true` 會安裝附有警示規則的 Prometheus（[監控](#monitoring)） |
| `my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter` | `false` | `true` 會安裝主機、PostgreSQL 或 Valkey 的 exporter，並附上它的警示規則與儀表板。每個都需要 `my_prometheus`，後兩者還分別需要 `my_postgres` 或 `my_valkey`（[監控](#monitoring)） |
| `my_postgres_exporter_version`, `my_postgres_exporter_sha256` | `0.21.1` 與其檢查碼 | PostgreSQL exporter 的版本，以及它的壓縮檔在 `amd64` 和 `arm64` 上的 SHA-256 |
| `my_disabled_alerts` | `[]` | 要略過的警報，依名稱給出，例如 `MyAPILatencyHigh`（[略過某個警報](alerts.md#leaving-an-alert-out)） |
| `my_alertmanager` | `false` | `true` 會安裝依嚴重程度送出警示的 Alertmanager。需要 `my_prometheus`（[監控](#monitoring)） |
| `my_alertmanager_receivers` | `[]` | 每一項為 `{type: email, to: [...]}` 或 `{type: slack, discord or webhook, url: ...}`，並可附上 `severities`，預設為 `[page, ticket]`。請把網址存放在 Ansible Vault 中 |
| `my_alertmanager_smtp_smarthost`, `_from`, `_username`, `_password`, `_require_tls` | 無，以及 `true` | 搭配 `email` 接收者：SMTP 伺服器（`host:port`）、寄件者、伺服器要求時的認證資訊，以及是否要求 STARTTLS。請把密碼存放在 Ansible Vault 中 |
| `my_alertmanager_config` | 無 | 你自己的 Alertmanager 設定的 YAML，會寫入角色設定所在的位置 |
| `my_otlp` | `false` | `true` 會安裝 OpenTelemetry Collector，並把追蹤資料傳送給它（[監控](#monitoring)） |
| `my_otlp_endpoint`, `my_otlp_headers` | 無 | Collector 透過 OTLP/HTTP 轉送追蹤資料的目的地，以及這些請求的標頭。請把標頭存放在 Ansible Vault 中 |
| `my_grafana` | `false` | `true` 會安裝附有儀表板的 Grafana，搭配 `my_otlp` 時還會安裝 Tempo。需要 `my_prometheus`（[監控](#monitoring)） |
| `my_grafana_admin_password` | 無 | 搭配 `my_grafana`：使用者 `admin` 的密碼，至少 12 個字元。請把它存放在 Ansible Vault 中 |
| `my_grafana_path` | 無 | 搭配 `my_grafana` 和 `my_caddy`：`host` 底下的一個路徑，例如 `/grafana`，Caddy 會在該路徑下提供 Grafana |
| `my_otelcol_version`, `my_tempo_version`, 及其 `_sha256` | `0.167.0`、`3.1.2` 與其檢查碼 | Collector 和 Tempo 的版本，以及它們的套件在 `amd64` 和 `arm64` 上的 SHA-256 |
| `my_tempo_retention` | `168h` | Tempo 保留追蹤資料多久 |
| `my_postgres` | `false` | `true` 會在主機上以 PostgreSQL 而不是 SQLite 執行資料庫（[PostgreSQL](#postgresql)） |
| `my_postgres_version` | `18` | 要安裝的 PostgreSQL 主版本 |
| `my_postgres_database` | `my` | 資料庫的名稱 |
| `my_gomemlimit` | 無 | 伺服器每個處理程序的 `GOMEMLIMIT`，例如 `512MiB`（[記憶體限制](running.md#memory-limit-gomemlimit)）。在沒有 swap 的主機上，請把它設得讓伺服器的各個處理程序、`my_valkey_maxmemory` 和 PostgreSQL 的記憶體都能容下並留有餘裕（[記憶體](production-checklist.md#operations)） |
| `my_environment` | `{}` | 伺服器的 `MY_*` 以外的環境變數，例如 `GOOGLE_APPLICATION_CREDENTIALS`、`AWS_REGION` 或 `OTEL_EXPORTER_OTLP_ENDPOINT`。值中不可含有單引號和換行 |
| `my_credential_files` | `{}` | 以名稱給出的檔案，寫入 `/etc/my/credentials/`，只有 `my` 能讀取，例如 Google 服務帳戶的 JSON 金鑰。請把它們的內容存放在 Ansible Vault 中 |
| `my_release_url` | `https://github.com/mycroblog/my/releases/download` | 下載壓縮檔和 `SHA256SUMS` 的位址，可用於映像站 |
| `my_user` | `my` | 執行伺服器的系統使用者 |
| `my_install_dir` | `/opt/my` | 各個版本，以及指向執行中版本的連結 `current` |
| `my_config_dir` | `/etc/my` | 設定、環境檔和機密 |
| `my_data_dir` | `/var/lib/my` | 工作目錄，其中有 SQLite 資料庫 `my.db` 和 `blobs` 中的媒體 |
| `my_backup_dir` | `/var/backups/my` | 升級時先為 `my_data_dir` 製作的封存檔的存放位置 |
| `my_keep_releases` | `3` | 升級後保留多少個版本，以及多少次升級的備份；`0` 表示全部保留（[升級](#upgrade)） |
| `my_upgrade_dry_run` | `false` | `true` 會印出升級到 `my_version` 將會做的事，不做其他任何變更（[升級](#upgrade)） |
| `my_upgrade_maintenance` | `false` | `true` 會讓不需要維護模式的升級也進入維護模式（[升級](#upgrade)） |
| `my_upgrade_allow_destructive` | `false` | 設為 `true` 時執行 `my upgrade -allow-destructive`，用於計畫刻意刪除資料表或欄位的升級（[升級](#upgrade)） |
| `my_readyz_retries` | `60` | 執行在失敗之前詢問 `/readyz` 的次數，每次間隔 5 秒 |

playbook 會依 `my_host` 設定 `host`，還會設定 `tls = acme`、`blob_fs_dir`，以及機密 `kek` 和 `database_url`（SQLite 檔案）；`my_config` 和 `my_secrets` 會覆寫它們。`tls = acme` 需要 `tls_acme_agree_terms: true`，代表你同意憑證授權單位的條款；沒有它時，`my config check` 會讓執行停止。

在 YAML 中請為 `"off"` 和 `"on"` 加上引號：不加引號時，YAML 會把它們讀成布林值，`tls: off` 無法通過 `my config check`。

如果想在試用 playbook 時不耗用 Let's Encrypt 的額度，請先使用它的測試環境（[來自 ACME 憑證授權單位的憑證](running.md#certificates-from-an-acme-certificate-authority)）：

```yaml
my_config:
  tls_acme_agree_terms: true
  tls_acme_directory: https://acme-staging-v02.api.letsencrypt.org/directory
```

<!-- source: caddy faa0ba8bad82 -->
## Caddy

設定 `my_caddy: true` 後，執行會從[它的 apt 儲存庫](https://caddyserver.com/docs/install#debian-ubuntu-raspbian)安裝 Caddy。Caddy 在 80 和 443 連接埠上提供 `host`，憑證由它自己取得與更新，並把每個請求交給伺服器，就像 `compose.caddy.yaml` 所做的一樣。此時伺服器在 `127.0.0.1:8080` 上監聽，`tls = off`，並且只信任來自迴路位址的轉送用戶端位址（`trusted_proxies`）。如果需要伺服器自己的 HTTPS 所不具備的功能，請選擇 Caddy（[與 Caddy 的比較](running.md#checks-and-running-it)）；升級期間，Caddy 會繼續在 443 連接埠上回應，並顯示伺服器的維護頁面。

當 `my_config` 中的 `media_origin` 指向另一個主機時，例如為[媒體前方的 CDN](cdn.md) 設定的 `https://media.example.org`，Caddy 也會提供該主機：它把 `/media/` 交給伺服器，對其他所有路徑則回應 `404`。這樣 CDN 就能以該 `Host` 送出請求，Cloudflare 在 Enterprise 方案以下就是這樣做的。Caddy 取得該主機憑證的方式與 `host` 相同，所以 CDN 必須把 80 連接埠上的純 HTTP 轉交給伺服器（在 Cloudflare 上，請讓「Always Use HTTPS」保持關閉）。如果提供媒體主機的是這個 Caddy 以外的東西，請設定 `my_caddy_media: false`。

<!-- source: garage 35db33ebaad8 -->
## Garage

設定 `my_garage: true` 後，執行會把 [Garage](https://garagehq.deuxfleurs.fr/) 安裝為監聽迴路位址的單一節點，就像 `compose.s3.yaml` 搭配 `garage` profile 所做的一樣：它下載 `my_garage_version` 的二進位檔並以 `my_garage_sha256` 驗證，作為服務 `garage` 執行，為節點指定角色，匯入伺服器的金鑰，建立 bucket，並設定 `blob = s3` 和 `blob_s3_*` 設定。媒體仍由伺服器自己提供，所以網際網路永遠連不到 Garage。升級會讓 Garage 短暫停止，並把 `my_garage_dir` 封存為 `my-<previous>-to-<new>-garage.tar.gz`。

變更 Garage 版本的執行會先把它的中繼資料封存為 `/var/backups/my` 中的 `garage-<version>-meta.tar.gz`。Garage 2.5 及更新版本無法退回舊版本：將 `my` 退回時，請維持 `my_garage_version` 不變。

請在第一次執行之前決定：媒體不會自己從目錄搬到 bucket。如果要用別處的儲存服務（Amazon S3、Cloudflare R2、MinIO 等），請讓 `my_garage` 維持 false，在 `my_config` 中設定 `blob: s3` 和 `blob_s3_*` 設定，並在 `my_secrets` 中設定 `blob_s3_secret_access_key`（[`blob`](../reference/configuration.md#blob)）。

<!-- source: valkey-and-meilisearch 091af286ee66 -->
## Valkey 與 Meilisearch

設定 `my_valkey: true` 後，執行會從發行版安裝 Valkey，關閉它的 TCP 連接埠，讓它只監聽 Unix socket `/run/valkey/valkey-server.sock`，把使用者 `my` 加入可以使用該 socket 的群組，並設定 `kv = valkey`、`stream = valkey` 和 `valkey_url`。沒有密碼。執行會把 `my_valkey_maxmemory` 與 `my_valkey_maxmemory_policy` 寫入 `/etc/valkey/valkey.conf`，不更動該檔案的其他行，並在它們變更時重新啟動 Valkey。有了這個上限，[MyValkeyMemoryNearMax](alerts.md#myvalkeymemorynearmax) 才能觸發；`my_valkey_maxmemory: 0` 會移除上限。請維持 `noeviction`：伺服器在 Valkey 中保存租約與鎖，逐出鍵的策略會在它們被持有時把它們刪掉。到達上限時，Valkey 會拒絕伺服器的寫入，這些寫入會以錯誤失敗，直到項目過期。

設定 `my_meilisearch: true` 後，執行會安裝 `my_meilisearch_version` 的二進位檔並以 `my_meilisearch_sha256` 驗證，把它作為服務 `meilisearch` 以含主金鑰的正式環境模式執行在 `127.0.0.1:7700` 上，建立一把只能使用伺服器索引的金鑰（[Meilisearch](search-engines.md#meilisearch)），並用該金鑰設定 `search = meilisearch`。索引可以從資料庫重建（`sudo my search rebuild`，[全文檢索](search.md)），所以升級不會備份它。較新的 Meilisearch 會在啟動時升級自己的資料庫。要退回舊版本，請清空 `my_meilisearch_dir` 並重建索引。

<!-- source: plugins d0319475b899 -->
## 外掛

`my_plugins` 列出要在 Debian 13、Ubuntu 24.04 或 Ubuntu 26.04 上從 mycroblog/plugin 的 apt 套件庫（<https://plugins.mycroblog.dev/>）安裝的[官方外掛](plugins.md)。每個外掛附上它的 `/etc/default/<plugin>` 中的環境變數（從 vault 寫入），或是 `{}`：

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

`EXTRA_ARGS` 會在 role 啟動外掛所用的旗標（`-address` 和 `-socket-mode`）之外，再加上外掛的其他旗標，以空格分隔；旗標的值不能含有空格：

```yaml
my_plugins:
  my-media-ffmpeg:
    EXTRA_ARGS: -hevc=false
```

執行會安裝每個外掛的最新版本，在 `unix:///run/<plugin>/plugin.sock` 上啟動它，並把使用者 `my` 加入外掛的群組。讓伺服器使用外掛的設定請寫在 `my_config` 中。外掛說的是 my 某個版本的協定：變更 `my_version` 時，請用 `apt` 升級外掛，並以 `sudo my plugin test --kind probe unix:///run/<plugin>/plugin.sock` 檢查它。

<!-- source: postgresql 347122673a25 -->
## PostgreSQL

設定 `my_postgres: true` 後，執行會從 [PostgreSQL apt 儲存庫](https://wiki.postgresql.org/wiki/Apt)安裝 PostgreSQL，讓每個支援的作業系統得到相同的版本，建立角色 `my` 和由它擁有的資料庫 `my`，並設定 `database = postgres`。伺服器透過 Unix socket，以它自己使用者的角色連線，所以沒有密碼，PostgreSQL 也只監聽 `localhost`。升級時還會在 `my_data_dir` 的封存檔旁寫入資料庫的 `pg_dump --format=custom`，檔名為 `my-<previous>-to-<new>.dump`。

請在第一次執行之前決定：之後再把實例從 SQLite 搬到 PostgreSQL，並不是改一下變數就行。如果要改用別處的 PostgreSQL 伺服器，請讓 `my_postgres` 維持 false，在 `my_config` 中設定 `database: postgres`，在 `my_secrets` 中設定 `database_url`；每次升級之前請自行備份該資料庫（[備份](database.md#backing-up)）。

<!-- source: voice-chat 8bc3ca3fbef4 -->
## 語音聊天

設定 `my_sfu: true` 後，伺服器會以同一個二進位檔和同一份設定作為三個服務執行，就像 `compose.sfu.yaml` 所做的一樣（[語音聊天](voice.md)）：`my` 以 `role = web` 執行在 `127.0.0.1:8080`，`my-worker` 以 `role = worker` 執行在 `127.0.0.1:8081`，`my-sfu` 以 `role = sfu` 執行在 `127.0.0.1:8082`。執行會設定 `voice = sfu`、`voice_sfu_public_ip` 和 `stream = postgres`（搭配 `my_valkey` 時則維持 `stream = valkey`），Caddy 把 `/voice/sfu` 交給媒體節點，其餘每個請求交給 `my`。它需要 `my_postgres` 和 `my_caddy`，缺少它們時會拒絕執行。

除了 80 和 443，還要向網際網路開放 UDP 7882 和 TCP 7881（`voice_sfu_udp_port` 和 `voice_sfu_tcp_port`）；執行結束時會印出這些連接埠。當主機在 NAT 後面，或它的預設路由不是它的公開位址時，請設定 `my_sfu_public_ip`。進入維護模式的升級會讓三個服務都進入維護模式，每個服務有 35 秒的時間停止，足以讓媒體節點把它的房間排空（[為部署排空一個節點](voice.md#drain-a-node-for-a-deploy)）。再次關閉 `my_sfu` 會停止並移除 `my-worker` 和 `my-sfu`。

<!-- source: monitoring 3ea8f30b2f48 -->
## 監控

每個部分都是各自獨立的選項，而且都只監聽迴路位址。

- **`my_prometheus: true`** 會從發行版安裝 Prometheus，監聽 `127.0.0.1:9090`，設定 `metrics_exporter = prometheus`，並以工作名稱 `my` 抓取 `my` 的每個服務，警示規則取自該版本標籤下的 [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml)（[警示](alerts.md)）。Prometheus 和 Grafana 會顯示正在觸發的警示；`my_alertmanager` 會把它們送給相關的人。若要改用你自己的 Alertmanager，請把它列在 `/etc/prometheus/alertmanagers.d/*.yml` 中的檔案裡，例如 `- targets: ["alertmanager.internal:9093"]`；Prometheus 會自行重新讀取，不需要重新啟動。
  Prometheus 也會從 `/etc/prometheus/scrape.d/*.yml` 讀取你自己的抓取設定，從 `/etc/prometheus/rules.d/*.yml` 讀取規則檔，角色不會更動它們；如果 Prometheus 會拒絕其中某個檔案，執行就會失敗。Prometheus 在重新啟動時（`sudo systemctl restart prometheus`）讀取它們。
- **`my_node_exporter`、`my_postgres_exporter`、`my_valkey_exporter: true`** 會分別安裝主機的 exporter（`127.0.0.1:9100`）、`my_postgres` 的 PostgreSQL 的 exporter（`127.0.0.1:9187`），以及 `my_valkey` 的 Valkey 的 exporter（`127.0.0.1:9121`）。Prometheus 以各自的工作名稱 `node`、`postgres` 或 `valkey` 抓取它們，並附上它們的警示規則（[警示](alerts.md#the-alerts)）；你在 `scrape.d` 中自己的抓取設定若使用相同的工作名稱，會讓執行失敗。node 和 Redis exporter 來自發行版，PostgreSQL exporter 來自它的發行版二進位檔。它以角色 `prometheus`（`pg_monitor` 的成員）連線，並讀取 `pg_stat_statements`；執行會把它載入 `shared_preload_libraries`（為此重新啟動 PostgreSQL 一次），並在資料庫中建立它。
- **`my_alertmanager: true`** 會從發行版安裝 Alertmanager，監聽 `127.0.0.1:9093`，不開放它的叢集連接埠，並把它列在 `/etc/prometheus/alertmanagers.d/my.yml` 中。它會把每個警示送給 `my_alertmanager_receivers` 中接受該嚴重程度的接收者：`page` 立即送出，之後每小時再送一次；`ticket` 會分組，之後每天再送一次（[嚴重程度](alerts.md#prometheus-and-alertmanager)）。接收者可以是寄到 `to` 中各位址的 `email`（透過 `my_alertmanager_smtp_*`），或是對 `url` 的 POST：Slack 或 Mattermost 的傳入 webhook（`slack`）、Discord 的（`discord`），或 Alertmanager 的 JSON（`webhook`）。請把網址和密碼存放在 Ansible Vault 中。若需要其他接收者和路由，請把你自己的設定放進 `my_alertmanager_config`；執行會用 `amtool check-config` 檢查它，並寫入角色設定所在的位置，例如 `my_alertmanager_config: "{{ lookup('file', 'alertmanager.yml') }}"`。
- **`my_otlp: true`** 會安裝監聽 `127.0.0.1:4318` 的 OpenTelemetry Collector，並設定 `traces_exporter = otlp`（[追蹤](running.md#traces)）。設定了 `my_otlp_endpoint` 時，Collector 會帶著 `my_otlp_headers` 把追蹤資料轉送到該 OTLP/HTTP 端點，例如某個追蹤服務。如果想保留更多追蹤資料，請在 `my_config` 中調高 `traces_sample_ratio`。
- **`my_grafana: true`** 會從[它的 apt 儲存庫](https://grafana.com/docs/grafana/latest/setup-grafana/installation/debian/)安裝 Grafana，監聽 `127.0.0.1:3000`，以 Prometheus 為資料來源，並附有 [`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json) 的儀表板，以及每個 exporter 的儀表板。同時設定了 `my_otlp` 時，還會安裝 Tempo，它依 `my_tempo_retention` 保留追蹤資料，作為 Grafana 的追蹤資料來源。註冊和匿名存取都是關閉的；`my_grafana_admin_password` 會在 Grafana 第一次啟動時成為 `admin` 的密碼，之後要變更需要 `sudo grafana cli admin reset-admin-password`。

請透過 SSH 通道連到 Grafana：`ssh -L 3000:127.0.0.1:3000 social.example`，然後開啟 `http://localhost:3000`。設定了 `my_caddy` 和 `my_grafana_path: /grafana` 時，Caddy 會改為在 `https://social.example/grafana/` 提供它，此時保護它的只有它自己的登入。

Alertmanager 沒有登入機制，因此它只留在迴路位址上，Caddy 也絕不會提供它。若要在維護期間為警示設定靜音，請透過 SSH 通道連到它的介面：`ssh -L 9093:127.0.0.1:9093 social.example`，然後開啟 `http://localhost:9093`。

<!-- source: media-in-amazon-s3-or-google-cloud-storage 9dd7d9b69c1b -->
## Amazon S3 或 Google Cloud Storage 中的媒體

雲端上的 bucket 不需要專用的變數：它的設定透過 `my_config` 和 `my_secrets` 提供，雲端的 SDK 所讀取的內容則透過 `my_environment` 和 `my_credential_files` 提供。請讓 `my_garage` 維持 false。

Amazon S3，或 Cloudflare R2 這類其他相容 S3 的儲存服務，使用存取金鑰：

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

透過 JSON API 使用 Google Cloud Storage（`blob = gcs`），把可以寫入該 bucket 的服務帳戶金鑰作為 Application Default Credentials：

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

Google Cloud Storage 也能以 HMAC 金鑰回應 S3 API：`blob: s3`、`blob_s3_endpoint: https://storage.googleapis.com`，並把 HMAC 金鑰用作 `blob_s3_access_key_id` 和 `blob_s3_secret_access_key`（[`blob`](../reference/configuration.md#blob)）。請用雲端自己的工具備份 bucket（[bucket 中的媒體](backup.md#media-in-a-bucket)）：升級只會封存主機上的目錄。

<!-- source: on-the-host eb581195c35a -->
## 在主機上

| 路徑 | 說明 |
| --- | --- |
| `/etc/systemd/system/my.service` | 服務。它以使用者 `my` 執行 `/opt/my/current/my serve`，該使用者可以開啟 80 和 443 連接埠，並且只能寫入 `/var/lib/my`，伺服器有 35 秒的時間停止（[停止伺服器](running.md#stop-the-server)） |
| `/etc/systemd/system/my.socket` | 服務的連接埠（v0.4.6 起）：由 systemd 持有，因此服務重新啟動時連線會等待（[重新啟動時不拒絕連線](running.md#restart-without-refusing-connections)）。請與服務一起停止：`sudo systemctl stop my.socket my` |
| `/etc/my/my.toml` | `my_config` 的設定 |
| `/etc/my/my.env` | `MY_CONFIG`、`my_environment` 的變數，以及每個機密的 `MY_<KEY>_FILE`，由服務讀取 |
| `/etc/my/secrets/` | 每個機密一個檔案，只有 `my` 能讀取 |
| `/etc/my/credentials/` | `my_credential_files` 的檔案，只有 `my` 能讀取 |
| `/usr/local/sbin/my` | 像服務那樣執行 `my` 的指令，使用它的使用者、設定和工作目錄：`sudo my tls status`、`sudo my admin ...`（[管理員 CLI](admin-cli.md)）。`MY_BINARY` 可以指定另一個二進位檔，例如尚未執行的版本 |
| `/opt/my/releases/<version>/` | 最近安裝的版本，壓縮檔就在它們旁邊（`my_keep_releases`） |
| `/var/backups/my/` | 最近幾次升級所製作的封存檔和傾印檔（`my_keep_releases`） |

伺服器把日誌寫入 journal：`journalctl -u my`（搭配 `my_sfu` 時還有 `-u my-worker` 和 `-u my-sfu`）。

<!-- source: upgrade 8c05c91a3491 -->
## 升級

請閱讀版本說明，然後把 `my_version` 改為新版本（[略過版本](database.md#skipping-releases)說明哪些版本可以略過），並檢查升級會做什麼。下面的指令會用已安裝的設定執行新版本的 `my upgrade -dry-run`，印出它將套用的 SQL 與將執行的資料升級步驟，不做其他任何變更：

```sh
ansible-playbook site.yml --ask-vault-pass -e '{"my_upgrade_dry_run": true}'
```

然後照常執行 playbook。當 `my_version` 與執行中的版本不同時，它會依照[升級](database.md#upgrading)進行。只有在執行中的伺服器無法與升級並行繼續執行時，它才會進入[維護模式](maintenance.md)，並印出下列哪些條件成立，或者都不成立：

- 主版本號改變，例如從 `v0.x` 到 `v1.x`；
- `my_upgrade_maintenance` 為 `true`；
- 新版本的 `my upgrade -dry-run` 列出要執行的資料升級步驟，或會刪除資料表或欄位的計畫，或者無法判斷；
- 資料庫是 SQLite，它的封存與單一寫入者需要停止伺服器。

設定 `my_upgrade_maintenance: true`（或 `-e '{"my_upgrade_maintenance": true}'`）可以強制進入維護模式。之後執行會：

1. 僅在維護模式下：透過 systemd drop-in `/etc/systemd/system/my.service.d/maintenance.conf`，以維護模式重新啟動伺服器；該檔案在重新開機後仍會保留。
2. 把 `my_data_dir`（含 SQLite 資料庫與媒體）封存為 `/var/backups/my/my-<previous>-to-<new>.tar.gz`，並傾印 PostgreSQL。不進入維護模式時，傾印仍然一致，而在這段期間被刪除的媒體檔案不會被封存。
3. 執行新版本的 `my upgrade`。
4. 讓 `/opt/my/current` 指向新版本，移除 drop-in，重新啟動一次，並等到 `/readyz` 回應 `200`。
5. 刪除較舊的版本和較早升級的備份。兩者各保留最近 3 個，其中包括執行中的版本和它的前一個版本；`my_keep_releases` 可設定其他數量，`0` 表示全部保留。在這一步之前失敗的執行不會刪除任何內容。要更久地保留某個備份，請在升級前將它複製到別處。

不論 `tls` 如何設定，維護模式都會在 `listen`（未設定 `listen` 時為 `:8080`）上提供純 HTTP，所以在 `tls = acme` 時，升級期間 443 連接埠上沒有任何回應（[由伺服器提供 HTTPS](running.md#serving-https-from-the-server)）；使用 [Caddy](#caddy) 時，則由維護頁面回應。

計畫刻意刪除資料表或欄位的版本會在其發行說明中寫明。除非給出 `-allow-destructive`，`my upgrade` 會拒絕這樣的計畫：先用 `my_upgrade_dry_run` 閱讀計畫，然後只對這一次升級使用 `-e '{"my_upgrade_allow_destructive": true}'` 執行，而不要在清單中設定它。該升級會像上面一樣進入維護模式，並先進行備份。

如果 `my upgrade` 失敗，執行會連同它的輸出和備份的名稱一起停止，伺服器仍執行著先前的版本：升級進入了維護模式時，它仍處於維護模式，否則照常執行。請排除原因後再次執行 playbook：已經完成的步驟會發現沒有事情可做。如果 `my_version` 已經在執行，這次執行不會動到伺服器。

<!-- source: rolling-back 442c4739c579 -->
### 回復

沒有反向遷移（[回復](database.md#rolling-back)）。要回到先前的版本，請還原升級所製作的備份，並執行先前的版本：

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

然後把 `my_version` 改回先前的版本並執行 playbook。它會經歷升級到該版本的過程，其步驟在還原後的資料庫上發現沒有事情可做，然後讓 `/opt/my/current` 指回去，並啟動伺服器。
