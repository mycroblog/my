<!-- source: deploying-on-a-vps-with-ansible 656b7d17e821 -->
# Auf einem VPS mit Ansible bereitstellen

So betreibst du `my` ohne Container auf einem Virtual Private Server: Ein Ansible-Playbook installiert die Binärdatei eines Releases
([Die Binärdatei beziehen](running.md#get-the-binary)) als systemd-Dienst. Die Standardwerte sind das kleinste Setup: ein Prozess
(`role = all`) auf einer SQLite-Datei, Mediendateien in einem Verzeichnis und HTTPS, das der Server selbst ausliefert, mit einem Zertifikat
von Let's Encrypt ([HTTPS vom Server aus ausliefern](running.md#serving-https-from-the-server)).

Du brauchst:

- **Den Host**: Debian 13 oder Ubuntu 24.04 oder 26.04 auf `amd64` oder `arm64`, den du per SSH als Nutzer erreichst, der `sudo` verwenden darf.
- **Den Steuerrechner**: `ansible-core` 2.15 oder neuer. Das Playbook nutzt nur dessen eingebaute Module.
- **Eine Domain**, deren DNS auf den Host zeigt, mit Ports 80 und 443, die zum Internet offen sind.

<!-- source: start-the-server c2a20462a8a3 -->
## Den Server starten

Das Playbook liegt im Quellcode unter [`deploy/ansible`](../../deploy/ansible/site.yml). Nimm es aus dem Tag des Releases,
das du betreibst:

```sh
git clone --depth 1 --branch v0.1.0 https://github.com/mycroblog/my.git
cd my/deploy/ansible
cp inventory.example.yml inventory.yml
# Set the host, my_version and my_host in inventory.yml, then the key encryption key:
ansible-vault encrypt_string "$(openssl rand -base64 32)" --name my_kek   # paste the output into inventory.yml
ansible-playbook site.yml --ask-vault-pass
```

Ein Lauf:

1. Lädt `my_<version>_linux_<arch>.tar.gz` von `my_version` herunter und prüft es gegen die `SHA256SUMS` des Releases. Ein
   Archiv, das nicht passt, beendet den Lauf, bevor etwas installiert wird.
2. Entpackt es in ein eigenes Verzeichnis unter `/opt/my/releases`, neben den früher installierten Releases.
3. Schreibt die Konfiguration und führt `my config check` mit der neuen Binärdatei aus. Ein Problem beendet den Lauf mit seiner Ausgabe,
   und der Server läuft weiter wie bisher.
4. Ist das Release nicht das laufende, führt es dessen `my upgrade` aus, das das Schema und die Datenupgrade-Schritte anwendet, und lässt dann `/opt/my/current` darauf zeigen. Beim ersten Lauf
   initialisiert das die Datenbank; bei einer installierten Instanz ist es ein [Upgrade](#upgrade).
5. Startet den Dienst neu, falls sich etwas geändert hat, und wartet, bis `/readyz` mit `200` antwortet.

Ein zweiter Lauf mit denselben Variablen ändert nichts. Das erste Zertifikat kommt meist innerhalb einer Minute nach dem ersten
Start; bis dahin fragt der Lauf weiter `/readyz` ab, standardmäßig 5 Minuten lang.

Bewahre den Key Encryption Key getrennt von den Datenbank-Backups auf, zusätzlich zum Vault: Eine wiederhergestellte Datenbank braucht ihn
([Den Schlüssel verwalten](key-management.md)).

<!-- source: variables f810b9ea5ce9 -->
## Variablen

`my_version`, `my_host` und `my_kek` sind erforderlich; ohne sie bricht der Lauf sofort ab.

| Variable | Standard | Was sie ist |
| --- | --- | --- |
| `my_version` | keiner | Das Release, das läuft, etwa `v0.1.0`. Es gibt kein `latest`: Jedes Upgrade ist eine Änderung dieser Variable |
| `my_host` | keiner | Die Einstellung [`host`](../reference/configuration.md#host), die Domain der Instanz |
| `my_kek` | keiner | Der Key Encryption Key, [`kek`](../reference/configuration.md#kek). Bewahre ihn in Ansible Vault auf |
| `my_config` | `{}` | Einstellungen der [Konfigurationsreferenz](../reference/configuration.md), die keine Secrets sind, nach ihren Schlüsseln, etwa `tls_acme_agree_terms: true`. Sie überschreiben die eigenen des Playbooks |
| `my_secrets` | `{}` | Geheime Einstellungen nach ihren Schlüsseln, etwa `mail_smtp_password` oder `vapid_private_key`. Jede kommt in eine Datei, die nur der Nutzer des Dienstes liest, benannt nach `MY_<KEY>_FILE`. Bewahre sie in Ansible Vault auf |
| `my_caddy` | `false` | `true` setzt Caddy vor den Server ([Caddy](#caddy)) |
| `my_caddy_media` | `true` | Mit `my_caddy`: liefert `/media/` auch auf dem Host von `media_origin` aus, wenn er nicht `my_host` ist ([Caddy](#caddy)). `false` überlässt diesen Host etwas anderem |
| `my_garage` | `false` | `true` hält die Medien in einem Bucket von Garage auf dem Host ([Garage](#garage)) |
| `my_garage_rpc_secret`, `my_garage_secret_key` | keiner | Mit `my_garage`: je 64 Hexadezimalziffern (`openssl rand -hex 32`). Bewahre sie in Ansible Vault auf |
| `my_garage_admin_token` | keiner | Mit `my_garage`: das Token der Admin-API von Garage (`openssl rand -base64 32`). Bewahre es in Ansible Vault auf |
| `my_garage_key_id` | keiner | Mit `my_garage`: die Zugriffsschlüssel-ID des Servers (`echo "GK$(openssl rand -hex 12)"`) |
| `my_garage_bucket` | `my-media` | Der Bucket der Medien |
| `my_garage_version`, `my_garage_sha256` | `v2.6.0` und seine Prüfsummen | Das Release von Garage und die SHA-256 seiner Binärdatei für `amd64` und `arm64` |
| `my_garage_dir` | `/var/lib/garage` | Die Metadaten und die Daten von Garage |
| `my_valkey` | `false` | `true` führt `kv` und `stream` auf Valkey auf dem Host aus ([Valkey und Meilisearch](#valkey-and-meilisearch)) |
| `my_valkey_maxmemory`, `my_valkey_maxmemory_policy` | `256mb` und `noeviction` | Mit `my_valkey`: `maxmemory` von Valkey, `0` für keine Grenze, und `maxmemory-policy` ([Valkey und Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch` | `false` | `true` führt die Volltextsuche auf Meilisearch auf dem Host aus ([Valkey und Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch_master_key` | keiner | Mit `my_meilisearch`: der Master-Key, mindestens 16 Bytes (`openssl rand -base64 32`). Bewahre ihn in Ansible Vault auf |
| `my_meilisearch_version`, `my_meilisearch_sha256` | `v1.60.2` und seine Prüfsummen | Das Release von Meilisearch und die SHA-256 seiner Binärdatei für `amd64` und `arm64` |
| `my_meilisearch_dir` | `/var/lib/meilisearch` | Die Datenbank von Meilisearch |
| `my_plugins` | `{}` | Die offiziellen Plugins, die installiert werden, jedes mit den Umgebungsvariablen seiner Datei in `/etc/default` ([Plugins](#plugins)) |
| `my_sfu` | `false` | `true` betreibt den Sprachchat mit dem eigenen Medienknoten des Servers ([Sprachchat](#voice-chat)). Braucht `my_postgres` und `my_caddy` |
| `my_sfu_public_ip` | die Adresse der Default-Route | Die öffentliche Adresse des Hosts, die der Medienknoten den Browsern nennt |
| `my_prometheus` | `false` | `true` installiert Prometheus mit den Alarmregeln ([Überwachung](#monitoring)) |
| `my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter` | `false` | `true` installiert den Exporter des Hosts, von PostgreSQL oder von Valkey, mit seinen Alarmregeln und seinem Dashboard. Jeder braucht `my_prometheus`, und die letzten beiden `my_postgres` bzw. `my_valkey` ([Überwachung](#monitoring)) |
| `my_postgres_exporter_version`, `my_postgres_exporter_sha256` | `0.21.1` und seine Prüfsummen | Das Release des PostgreSQL-Exporters und die SHA-256 seines Archivs für `amd64` und `arm64` |
| `my_disabled_alerts` | `[]` | Alarme, die ausgelassen werden, nach Namen, etwa `MyAPILatencyHigh` ([Einen Alarm auslassen](alerts.md#leaving-an-alert-out)) |
| `my_alertmanager` | `false` | `true` installiert Alertmanager, der die Alarme nach Schweregrad versendet. Braucht `my_prometheus` ([Überwachung](#monitoring)) |
| `my_alertmanager_receivers` | `[]` | Jeweils `{type: email, to: [...]}` oder `{type: slack, discord or webhook, url: ...}`, mit `severities`, standardmäßig `[page, ticket]`. Halte die URLs in Ansible Vault |
| `my_alertmanager_smtp_smarthost`, `_from`, `_username`, `_password`, `_require_tls` | keiner, und `true` | Mit einem `email`-Empfänger: der SMTP-Server (`host:port`), der Absender, die Zugangsdaten, falls er sie verlangt, und ob STARTTLS erforderlich ist. Halte das Passwort in Ansible Vault |
| `my_alertmanager_config` | keiner | Das YAML deiner eigenen Alertmanager-Konfiguration, an die Stelle der Konfiguration der Rolle geschrieben |
| `my_otlp` | `false` | `true` installiert den OpenTelemetry Collector und sendet ihm die Traces ([Überwachung](#monitoring)) |
| `my_otlp_endpoint`, `my_otlp_headers` | keiner | Wohin der Collector die Traces per OTLP/HTTP weiterleitet, und die Header dieser Anfragen. Bewahre die Header in Ansible Vault auf |
| `my_grafana` | `false` | `true` installiert Grafana mit dem Dashboard und, mit `my_otlp`, Tempo. Braucht `my_prometheus` ([Überwachung](#monitoring)) |
| `my_grafana_admin_password` | keiner | Mit `my_grafana`: das Passwort des Nutzers `admin`, mindestens 12 Zeichen. Bewahre es in Ansible Vault auf |
| `my_grafana_path` | keiner | Mit `my_grafana` und `my_caddy`: ein Pfad von `host`, etwa `/grafana`, unter dem Caddy Grafana ausliefert |
| `my_otelcol_version`, `my_tempo_version` und ihre `_sha256` | `0.167.0`, `3.1.2` und ihre Prüfsummen | Die Releases des Collectors und von Tempo und die SHA-256 ihrer Pakete für `amd64` und `arm64` |
| `my_tempo_retention` | `168h` | Wie lange Tempo die Traces aufbewahrt |
| `my_postgres` | `false` | `true` betreibt die Datenbank auf PostgreSQL auf dem Host statt auf SQLite ([PostgreSQL](#postgresql)) |
| `my_postgres_version` | `18` | Die Hauptversion von PostgreSQL, die installiert wird |
| `my_postgres_database` | `my` | Der Name der Datenbank |
| `my_gomemlimit` | keiner | `GOMEMLIMIT` jedes Prozesses des Servers, etwa `512MiB` ([Speicherlimit](running.md#memory-limit-gomemlimit)). Setze es auf einem Host ohne Swap so, dass die Prozesse des Servers, `my_valkey_maxmemory` und der Speicher von PostgreSQL mit Spielraum hineinpassen ([Speicher](production-checklist.md#operations)) |
| `my_environment` | `{}` | Umgebungsvariablen des Servers außer `MY_*`, etwa `GOOGLE_APPLICATION_CREDENTIALS`, `AWS_REGION` oder `OTEL_EXPORTER_OTLP_ENDPOINT`. Ein Wert enthält kein einfaches Anführungszeichen und keinen Zeilenumbruch |
| `my_credential_files` | `{}` | Dateien nach Namen, geschrieben nach `/etc/my/credentials/` und nur für `my` lesbar, etwa der JSON-Schlüssel eines Google-Dienstkontos. Bewahre ihren Inhalt in Ansible Vault auf |
| `my_release_url` | `https://github.com/mycroblog/my/releases/download` | Woher die Archive und `SHA256SUMS` heruntergeladen werden, für einen Mirror |
| `my_user` | `my` | Der Systemnutzer, der den Server ausführt |
| `my_install_dir` | `/opt/my` | Die Releases und der Link `current` auf das laufende |
| `my_config_dir` | `/etc/my` | Die Konfiguration, die Umgebungsdatei und die Secrets |
| `my_data_dir` | `/var/lib/my` | Das Arbeitsverzeichnis, mit der SQLite-Datenbank `my.db` und den Medien in `blobs` |
| `my_backup_dir` | `/var/backups/my` | Wohin ein Upgrade das Archiv von `my_data_dir` schreibt, das es zuerst erstellt |
| `my_keep_releases` | `3` | Wie viele Releases und die Backups wie vieler Upgrades nach einem Upgrade bleiben; `0` behält alle ([Upgrade](#upgrade)) |
| `my_upgrade_dry_run` | `false` | `true` gibt aus, was das Upgrade auf `my_version` tun würde, und ändert sonst nichts ([Upgrade](#upgrade)) |
| `my_upgrade_maintenance` | `false` | `true` wechselt für ein Upgrade in den Wartungsmodus, auch wenn es ihn nicht braucht ([Upgrade](#upgrade)) |
| `my_upgrade_allow_destructive` | `false` | `true` führt `my upgrade -allow-destructive` aus, für ein Upgrade, dessen Plan absichtlich eine Tabelle oder Spalte entfernt ([Upgrade](#upgrade)) |
| `my_readyz_retries` | `60` | Wie oft, im Abstand von 5 Sekunden, der Lauf `/readyz` abfragt, bevor er fehlschlägt |

Das Playbook setzt `host` aus `my_host`, `tls = acme` und `blob_fs_dir` sowie die Secrets `kek` und `database_url` (die
SQLite-Datei); `my_config` und `my_secrets` überschreiben sie. `tls = acme` braucht `tls_acme_agree_terms: true`, womit du
den Bedingungen der Zertifizierungsstelle zustimmst; ohne das beendet `my config check` den Lauf.

Setze `"off"` und `"on"` in YAML in Anführungszeichen: Ohne sie liest YAML sie als Booleans, und `tls: off` besteht `my config check` nicht.

Um das Playbook auszuprobieren, ohne die Limits von Let's Encrypt zu verbrauchen, beginne mit dessen Staging-Umgebung
([Zertifikate von einer ACME-Zertifizierungsstelle](running.md#certificates-from-an-acme-certificate-authority)):

```yaml
my_config:
  tls_acme_agree_terms: true
  tls_acme_directory: https://acme-staging-v02.api.letsencrypt.org/directory
```

<!-- source: caddy faa0ba8bad82 -->
## Caddy

Mit `my_caddy: true` installiert der Lauf Caddy aus [dessen apt-Repository](https://caddyserver.com/docs/install#debian-ubuntu-raspbian),
der `host` auf den Ports 80 und 443 mit einem Zertifikat ausliefert, das er selbst bezieht und erneuert, und jede Anfrage an
den Server weitergibt, wie es `compose.caddy.yaml` tut. Der Server lauscht dann auf `127.0.0.1:8080` mit `tls = off` und vertraut der
weitergeleiteten Client-Adresse nur vom Loopback aus (`trusted_proxies`). Wähle Caddy wegen dessen, worauf das eigene HTTPS des Servers
verzichtet ([Im Vergleich zu Caddy](running.md#checks-and-running-it)); bei einem Upgrade antwortet Caddy weiter auf Port 443 mit
der Wartungsseite des Servers.

Nennt `media_origin` in `my_config` einen anderen Host, etwa `https://media.example.org` für ein
[CDN vor den Medien](cdn.md), liefert Caddy auch diesen Host aus: Es gibt `/media/` an den Server weiter und antwortet auf
jeden anderen Pfad mit `404`. Das CDN kann seine Anfragen dann mit diesem `Host` senden, wie es Cloudflare unterhalb des Enterprise-Tarifs tut.
Caddy bezieht das Zertifikat dieses Hosts wie das von `host`, daher muss das CDN einfaches HTTP auf Port 80 an den Server weitergeben
(bei Cloudflare lasse „Always Use HTTPS“ aus). Setze `my_caddy_media: false`, wenn etwas anderes als dieses Caddy
den Medien-Host ausliefert.

<!-- source: garage 35db33ebaad8 -->
## Garage

Mit `my_garage: true` installiert der Lauf [Garage](https://garagehq.deuxfleurs.fr/) als einen Knoten, der auf dem
Loopback lauscht, wie es `compose.s3.yaml` mit dem Profil `garage` tut: Er lädt die Binärdatei von `my_garage_version` herunter, prüft sie
gegen `my_garage_sha256`, führt sie als Dienst `garage` aus, gibt dem Knoten seine Rolle, importiert den Schlüssel des Servers, legt
den Bucket an und setzt `blob = s3` und die `blob_s3_*`-Einstellungen. Der Server liefert die Medien weiterhin selbst aus, sodass Garage
nie aus dem Internet erreichbar ist. Ein Upgrade hält Garage kurz an und archiviert `my_garage_dir` als
`my-<previous>-to-<new>-garage.tar.gz`.

Ein Lauf, der die Version von Garage ändert, archiviert zuerst dessen Metadaten als `garage-<version>-meta.tar.gz` in `/var/backups/my`. Garage ab 2.5 kann nicht zu einer älteren Version zurück: Lass `my_garage_version` unverändert, wenn du `my` zurücksetzt.

Wähle es vor dem ersten Lauf: Die Medien ziehen nicht von selbst vom Verzeichnis in den Bucket um. Für einen Speicher
andernorts (Amazon S3, Cloudflare R2, MinIO, ...) lass `my_garage` auf false und setze `blob: s3` und die `blob_s3_*`-Einstellungen
in `my_config` und `blob_s3_secret_access_key` in `my_secrets` ([`blob`](../reference/configuration.md#blob)).

<!-- source: valkey-and-meilisearch 091af286ee66 -->
## Valkey und Meilisearch

Mit `my_valkey: true` installiert der Lauf Valkey aus der Distribution, schaltet
dessen TCP-Port ab, sodass es nur auf dem Unix-Socket `/run/valkey/valkey-server.sock` lauscht, fügt den Nutzer `my` der
Gruppe hinzu, die den Socket verwenden darf, und setzt `kv = valkey`, `stream = valkey` und `valkey_url`. Es gibt kein Passwort. Er schreibt `my_valkey_maxmemory` und `my_valkey_maxmemory_policy` in `/etc/valkey/valkey.conf`, dessen übrige Zeilen er unverändert lässt, und startet Valkey neu, wenn sie sich ändern. Durch die Grenze kann [MyValkeyMemoryNearMax](alerts.md#myvalkeymemorynearmax) auslösen; `my_valkey_maxmemory: 0` hebt sie auf. Behalte `noeviction`: Der Server legt Leases und Sperren in Valkey ab, die eine verdrängende Policy löschen würde, während sie gehalten werden. An der Grenze lehnt Valkey die Schreibzugriffe des Servers ab, die mit Fehlern scheitern, bis Einträge ablaufen.

Mit `my_meilisearch: true` installiert der Lauf die Binärdatei von `my_meilisearch_version`, geprüft gegen
`my_meilisearch_sha256`, als Dienst `meilisearch` auf `127.0.0.1:7700` im Produktionsmodus mit dem Master-Key, legt
einen Schlüssel an, der nur den Index des Servers verwenden kann ([Meilisearch](search-engines.md#meilisearch)), und setzt `search = meilisearch`
mit diesem Schlüssel. Der Index lässt sich aus der Datenbank neu aufbauen (`sudo my search rebuild`, [Volltextsuche](search.md)), daher
sichert ein Upgrade ihn nicht. Ein neueres Meilisearch aktualisiert seine Datenbank beim Start. Um zu einer älteren Version zurückzugehen, leere `my_meilisearch_dir` und baue den Index neu auf.

<!-- source: plugins d0319475b899 -->
## Plugins

`my_plugins` nennt die [offiziellen Plugins](plugins.md), die aus dem apt-Repository von mycroblog/plugin
(<https://plugins.mycroblog.dev/>) installiert werden, auf Debian 13, Ubuntu 24.04 oder Ubuntu 26.04. Jedes erhält die
Umgebungsvariablen seiner `/etc/default/<plugin>`, aus dem Vault geschrieben, oder `{}`:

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

`EXTRA_ARGS` ergänzt die Flags, mit denen die Rolle das Plugin startet (`-address` und `-socket-mode`), um weitere Flags
des Plugins, durch Leerzeichen getrennt; der Wert eines Flags kann keines enthalten:

```yaml
my_plugins:
  my-media-ffmpeg:
    EXTRA_ARGS: -hevc=false
```

Der Lauf installiert jeweils die neueste Version, startet sie auf `unix:///run/<plugin>/plugin.sock` und fügt den Nutzer
`my` der Gruppe des Plugins hinzu. Setze die Einstellungen, mit denen der Server es nutzt, in `my_config`. Ein
Plugin spricht das Protokoll eines Releases von my: Aktualisiere es mit `apt`, wenn du `my_version` änderst, und
prüfe es mit `sudo my plugin test --kind probe unix:///run/<plugin>/plugin.sock`.

<!-- source: postgresql 347122673a25 -->
## PostgreSQL

Mit `my_postgres: true` installiert der Lauf PostgreSQL aus dem
[apt-Repository von PostgreSQL](https://wiki.postgresql.org/wiki/Apt), sodass jedes unterstützte Betriebssystem dieselbe Version erhält,
legt die Rolle `my` und die Datenbank `my` an, die ihr gehört, und setzt `database = postgres`. Der Server verbindet sich über den
Unix-Socket als die Rolle seines eigenen Nutzers, es gibt also kein Passwort, und PostgreSQL lauscht weiterhin nur auf `localhost`.
Ein Upgrade schreibt außerdem ein `pg_dump --format=custom` der Datenbank neben das Archiv von `my_data_dir`, als
`my-<previous>-to-<new>.dump`.

Wähle es vor dem ersten Lauf: Eine Instanz später von SQLite auf PostgreSQL umzuziehen, ist nicht damit getan, die
Variable zu ändern. Um stattdessen einen PostgreSQL-Server andernorts zu nutzen, lass `my_postgres` auf false und setze `database: postgres` in
`my_config` und `database_url` in `my_secrets`; sichere diese Datenbank vor jedem Upgrade selbst
([Backup](database.md#backing-up)).

<!-- source: voice-chat 8bc3ca3fbef4 -->
## Sprachchat

Mit `my_sfu: true` läuft der Server als drei Dienste derselben Binärdatei und Konfiguration, wie es `compose.sfu.yaml`
tut ([Sprachchat](voice.md)): `my` mit `role = web` auf `127.0.0.1:8080`, `my-worker` mit `role = worker` auf
`127.0.0.1:8081` und `my-sfu` mit `role = sfu` auf `127.0.0.1:8082`. Der Lauf setzt `voice = sfu`,
`voice_sfu_public_ip` und `stream = postgres` (oder behält `stream = valkey` mit `my_valkey`), und Caddy gibt
`/voice/sfu` an den Medienknoten und jede andere Anfrage an `my` weiter. Er braucht `my_postgres` und `my_caddy` und weigert sich zu laufen,
wenn sie fehlen.

Öffne außer 80 und 443 auch UDP 7882 und TCP 7881 zum Internet (`voice_sfu_udp_port` und `voice_sfu_tcp_port`); der Lauf
gibt die Ports an seinem Ende aus. Liegt der Host hinter NAT oder ist seine Default-Route nicht seine öffentliche Adresse, setze
`my_sfu_public_ip`. Ein Upgrade, das in den Wartungsmodus wechselt, versetzt alle drei Dienste hinein, und jeder hat 35 Sekunden zum Stoppen, was das
Leeren der Räume durch den Medienknoten abdeckt ([Einen Knoten für ein Deployment leeren](voice.md#drain-a-node-for-a-deploy)).
Wird `my_sfu` wieder ausgeschaltet, werden `my-worker` und `my-sfu` gestoppt und entfernt.

<!-- source: monitoring 3ea8f30b2f48 -->
## Überwachung

Jeder Teil ist eine eigene Option, und jeder lauscht nur auf dem Loopback.

- **`my_prometheus: true`** installiert Prometheus aus der Distribution auf `127.0.0.1:9090`, setzt
  `metrics_exporter = prometheus` und fragt jeden Dienst von `my` unter dem Job `my` ab, mit den Alarmregeln von
  [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml) im Tag des Releases
  ([Alarme](alerts.md)). Prometheus und Grafana zeigen die ausgelösten Alarme; `my_alertmanager` sendet sie an Menschen. Um stattdessen
  einen eigenen Alertmanager zu verwenden, trage ihn in eine Datei von `/etc/prometheus/alertmanagers.d/*.yml` ein, etwa
  `- targets: ["alertmanager.internal:9093"]`; Prometheus liest sie von selbst neu, ohne Neustart.
  Prometheus liest außerdem deine eigenen Scrape-Konfigurationen aus `/etc/prometheus/scrape.d/*.yml` und Regeldateien aus
  `/etc/prometheus/rules.d/*.yml`, die die Rolle unangetastet lässt; ein Lauf schlägt fehl, wenn Prometheus eine davon ablehnen würde. Prometheus
  liest sie beim Neustart (`sudo systemctl restart prometheus`).
- **`my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter: true`** installieren die Exporter des Hosts auf
  `127.0.0.1:9100`, des PostgreSQL von `my_postgres` auf `127.0.0.1:9187` und des Valkey von `my_valkey` auf
  `127.0.0.1:9121`. Prometheus fragt jeden unter seinem eigenen Job ab, `node`, `postgres` oder `valkey`, mit seinen Alarmregeln
  ([Alarme](alerts.md#the-alerts)); eine eigene Scrape-Konfiguration in `scrape.d` mit demselben Job-Namen lässt den Lauf fehlschlagen. Der
  Node Exporter und der Redis-Exporter kommen aus der Distribution, der PostgreSQL-Exporter aus seiner Release-Binärdatei. Er verbindet sich als
  die Rolle `prometheus`, ein Mitglied von `pg_monitor`, und liest `pg_stat_statements`, das der Lauf in
  `shared_preload_libraries` lädt, wobei PostgreSQL einmal neu gestartet wird, und in der Datenbank anlegt.
- **`my_alertmanager: true`** installiert Alertmanager aus der Distribution auf `127.0.0.1:9093`, ohne seinen Cluster-Port,
  und trägt ihn in `/etc/prometheus/alertmanagers.d/my.yml` ein. Er sendet jeden Alarm an die Empfänger von
  `my_alertmanager_receivers`, die seinen Schweregrad annehmen: ein `page` sofort und danach jede Stunde erneut, ein `ticket` gruppiert und
  danach jeden Tag erneut ([Schweregrade](alerts.md#prometheus-and-alertmanager)). Ein Empfänger ist eine `email` an die Adressen von
  `to`, über `my_alertmanager_smtp_*`, oder ein POST an `url`: ein Incoming Webhook von Slack oder Mattermost (`slack`), von
  Discord (`discord`) oder das JSON von Alertmanager (`webhook`). Halte die URLs und das Passwort in Ansible Vault. Für
  andere Empfänger und Routen lege eine eigene Konfiguration in `my_alertmanager_config` ab, die der Lauf mit
  `amtool check-config` prüft und an die Stelle der Konfiguration der Rolle schreibt, etwa
  `my_alertmanager_config: "{{ lookup('file', 'alertmanager.yml') }}"`.
- **`my_otlp: true`** installiert den OpenTelemetry Collector auf `127.0.0.1:4318` und setzt `traces_exporter = otlp`
  ([Traces](running.md#traces)). Mit `my_otlp_endpoint` leitet der Collector die Traces an diesen OTLP/HTTP-Endpunkt weiter,
  etwa einen Tracing-Dienst, mit `my_otlp_headers`. Erhöhe `traces_sample_ratio` in `my_config`, um mehr davon zu behalten.
- **`my_grafana: true`** installiert Grafana aus [dessen apt-Repository](https://grafana.com/docs/grafana/latest/setup-grafana/installation/debian/)
  auf `127.0.0.1:3000`, mit Prometheus als Datenquelle und dem Dashboard von
  [`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json) sowie dem jedes Exporters. Mit `my_otlp` installiert es außerdem
  Tempo, das die Traces für `my_tempo_retention` aufbewahrt, als Trace-Datenquelle von Grafana. Registrierung und anonymer Zugriff
  sind aus; `my_grafana_admin_password` wird beim ersten Start von Grafana zum Passwort von `admin`, und spätere Änderungen
  brauchen `sudo grafana cli admin reset-admin-password`.

Erreiche Grafana über einen SSH-Tunnel, `ssh -L 3000:127.0.0.1:3000 social.example`, dann `http://localhost:3000`. Mit
`my_caddy` und `my_grafana_path: /grafana` liefert Caddy es stattdessen unter `https://social.example/grafana/` aus, wo
seine Anmeldung der einzige Schutz ist.

Alertmanager hat keine Anmeldung, daher bleibt er auf dem Loopback, und Caddy liefert ihn nie aus. Erreiche seine Oberfläche, um Alarme
während der Wartung stummzuschalten, über einen SSH-Tunnel, `ssh -L 9093:127.0.0.1:9093 social.example`, dann `http://localhost:9093`.

<!-- source: media-in-amazon-s3-or-google-cloud-storage 9dd7d9b69c1b -->
## Medien in Amazon S3 oder Google Cloud Storage

Ein Bucket einer Cloud braucht keine eigene Variable: Seine Einstellungen laufen über `my_config` und `my_secrets`, und was das
SDK der Cloud liest, über `my_environment` und `my_credential_files`. Lass `my_garage` auf false.

Amazon S3 oder ein anderer S3-kompatibler Speicher wie Cloudflare R2, mit einem Zugriffsschlüssel:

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

Google Cloud Storage über seine JSON-API (`blob = gcs`), mit dem Schlüssel eines Dienstkontos, das in den Bucket schreiben darf,
als Application Default Credentials:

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

Google Cloud Storage beantwortet auch die S3-API mit einem HMAC-Schlüssel: `blob: s3`, `blob_s3_endpoint: https://storage.googleapis.com`
und den HMAC-Schlüssel als `blob_s3_access_key_id` und `blob_s3_secret_access_key` ([`blob`](../reference/configuration.md#blob)).
Sichere einen Bucket mit den eigenen Werkzeugen der Cloud ([Medien in einem Bucket](backup.md#media-in-a-bucket)): Ein Upgrade archiviert nur
die Verzeichnisse des Hosts.

<!-- source: on-the-host eb581195c35a -->
## Auf dem Host

| Pfad | Was es ist |
| --- | --- |
| `/etc/systemd/system/my.service` | Der Dienst. Er führt `/opt/my/current/my serve` als Nutzer `my` aus, der die Ports 80 und 443 öffnen und nur nach `/var/lib/my` schreiben darf, und gibt dem Server 35 Sekunden zum Stoppen ([Den Server stoppen](running.md#stop-the-server)) |
| `/etc/systemd/system/my.socket` | Die Ports des Dienstes, ab v0.4.6: systemd hält sie, sodass Verbindungen warten, während der Dienst neu startet ([Neu starten, ohne Verbindungen abzulehnen](running.md#restart-without-refusing-connections)). Stoppe ihn zusammen mit dem Dienst: `sudo systemctl stop my.socket my` |
| `/etc/my/my.toml` | Die Einstellungen von `my_config` |
| `/etc/my/my.env` | `MY_CONFIG`, die Variablen von `my_environment` und das `MY_<KEY>_FILE` jedes Secrets, vom Dienst gelesen |
| `/etc/my/secrets/` | Eine Datei pro Secret, nur für `my` lesbar |
| `/etc/my/credentials/` | Die Dateien von `my_credential_files`, nur für `my` lesbar |
| `/usr/local/sbin/my` | Führt einen Befehl von `my` so aus wie der Dienst, mit dessen Nutzer, Konfiguration und Arbeitsverzeichnis: `sudo my tls status`, `sudo my admin ...` ([Admin-CLI](admin-cli.md)). `MY_BINARY` nennt eine andere Binärdatei, etwa ein Release, das noch nicht läuft |
| `/opt/my/releases/<version>/` | Die zuletzt installierten Releases, mit ihren Archiven daneben (`my_keep_releases`) |
| `/var/backups/my/` | Die Archive und Dumps, die die letzten Upgrades erstellt haben (`my_keep_releases`) |

Der Server loggt ins Journal: `journalctl -u my` (und `-u my-worker`, `-u my-sfu` mit `my_sfu`).

<!-- source: upgrade 8c05c91a3491 -->
## Upgrade

Lies die Release Notes, ändere dann `my_version` auf das neue Release ([Releases überspringen](database.md#skipping-releases)
sagt, welche du überspringen darfst) und prüfe, was das Upgrade tun würde. Das führt `my upgrade -dry-run` des neuen Releases mit
der installierten Konfiguration aus, gibt das SQL aus, das es anwenden würde, und die Datenupgrade-Schritte, die es ausführen würde,
und ändert sonst nichts:

```sh
ansible-playbook site.yml --ask-vault-pass -e '{"my_upgrade_dry_run": true}'
```

Führe dann das Playbook wie gewohnt aus. Unterscheidet sich `my_version` vom laufenden Release, folgt es
[Upgrade](database.md#upgrading). In den [Wartungsmodus](maintenance.md) wechselt es nur, wenn der laufende Server nicht
neben dem Upgrade weiterlaufen kann, und gibt aus, welche dieser Bedingungen zutraf, oder dass keine zutraf:

- die Hauptversion ändert sich, etwa von `v0.x` auf `v1.x`;
- `my_upgrade_maintenance` ist `true`;
- `my upgrade -dry-run` des neuen Releases listet einen auszuführenden Datenupgrade-Schritt oder einen Plan, der eine Tabelle
  oder Spalte löscht, oder kann es nicht sagen;
- die Datenbank ist SQLite, deren Archiv und einziger Schreiber einen gestoppten Server brauchen.

Setze `my_upgrade_maintenance: true` (oder `-e '{"my_upgrade_maintenance": true}'`), um trotzdem hineinzuwechseln. Der Lauf dann:

1. Nur mit dem Wartungsmodus: startet den Server darin neu, über das systemd-Drop-in
   `/etc/systemd/system/my.service.d/maintenance.conf`, das einen Neustart des Rechners übersteht.
2. Archiviert `my_data_dir`, mit der SQLite-Datenbank und den Medien, als
   `/var/backups/my/my-<previous>-to-<new>.tar.gz`, und erstellt einen Dump von PostgreSQL. Ohne den Wartungsmodus ist
   der Dump konsistent, und eine Mediendatei, die währenddessen verschwindet, fehlt im Archiv.
3. Führt `my upgrade` des neuen Releases aus.
4. Lässt `/opt/my/current` auf das neue Release zeigen, entfernt das Drop-in, startet einmal neu und wartet, bis `/readyz` mit `200` antwortet.
5. Entfernt die älteren Releases und die Backups der älteren Upgrades. Jeweils die letzten 3 bleiben, darunter das laufende Release und das davor; `my_keep_releases` legt eine andere Anzahl fest, und `0` behält alle. Ein Lauf, der vor diesem Schritt fehlschlägt, entfernt nichts. Um ein Backup länger zu behalten, kopiere es vor dem Upgrade an einen anderen Ort.

Der Wartungsmodus liefert reines HTTP auf `listen`, oder `:8080`, wenn `listen` nicht gesetzt ist, was auch immer `tls` sagt; mit
`tls = acme` antwortet also während des Upgrades nichts auf Port 443
([HTTPS vom Server aus ausliefern](running.md#serving-https-from-the-server)); mit [Caddy](#caddy) antwortet die Wartungsseite.

Ein Release, dessen Plan absichtlich eine Tabelle oder Spalte entfernt, sagt das in seinen Notes. `my upgrade` lehnt einen solchen Plan ab, sofern es nicht `-allow-destructive` erhält: Lies den Plan mit `my_upgrade_dry_run` und führe dann genau dieses eine Upgrade mit `-e '{"my_upgrade_allow_destructive": true}'` aus, statt es im Inventar zu setzen. Das Upgrade wechselt in den Wartungsmodus und erstellt zuerst die Sicherung, wie oben.

Schlägt `my upgrade` fehl, beendet sich der Lauf mit seiner Ausgabe, dem Namen des Backups und dem Server auf dem vorherigen Release:
im Wartungsmodus, wenn das Upgrade in ihn gewechselt ist, und sonst wie zuvor laufend. Behebe die Ursache und führe das Playbook erneut aus: Die abgeschlossenen Schritte finden nichts mehr zu tun. Ein Lauf,
dessen `my_version` bereits läuft, berührt den Server nicht.

<!-- source: rolling-back 442c4739c579 -->
### Zurückgehen

Es gibt keine Rückwärts-Migrationen ([Zurückgehen](database.md#rolling-back)). Um zurückzugehen, stelle das Backup wieder her, das das
Upgrade erstellt hat, und starte das vorherige Release:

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

Setze dann `my_version` zurück auf das vorherige Release und führe das Playbook aus. Es durchläuft das Upgrade auf dieses Release,
dessen Schritte auf der wiederhergestellten Datenbank nichts zu tun finden, lässt `/opt/my/current` zurückzeigen und startet den Server.
