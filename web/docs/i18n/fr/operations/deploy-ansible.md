<!-- source: deploying-on-a-vps-with-ansible 656b7d17e821 -->
# Déployer sur un VPS avec Ansible

Comment faire tourner `my` sur un serveur privé virtuel sans conteneurs : un playbook Ansible installe le binaire d’une version
([Obtenir le binaire](running.md#get-the-binary)) comme service systemd. Les valeurs par défaut donnent la configuration la plus petite : un seul processus
(`role = all`) sur un fichier SQLite, les fichiers médias dans un répertoire, et un HTTPS servi par le serveur lui-même avec un certificat
de Let’s Encrypt ([Servir le HTTPS depuis le serveur](running.md#serving-https-from-the-server)).

Vous avez besoin de :

- **L’hôte** : Debian 13, ou Ubuntu 24.04 ou 26.04, sur `amd64` ou `arm64`, que vous joignez en SSH avec un utilisateur qui peut utiliser `sudo`.
- **La machine de contrôle** : `ansible-core` 2.15 ou plus récent. Le playbook n’utilise que ses modules intégrés.
- **Un domaine** dont le DNS pointe vers l’hôte, avec les ports 80 et 443 ouverts à Internet.

<!-- source: start-the-server c2a20462a8a3 -->
## Démarrer le serveur

Le playbook se trouve dans [`deploy/ansible`](../../deploy/ansible/site.yml) des sources. Prenez-le sur le tag de la version
que vous exécutez :

```sh
git clone --depth 1 --branch v0.1.0 https://github.com/mycroblog/my.git
cd my/deploy/ansible
cp inventory.example.yml inventory.yml
# Set the host, my_version and my_host in inventory.yml, then the key encryption key:
ansible-vault encrypt_string "$(openssl rand -base64 32)" --name my_kek   # paste the output into inventory.yml
ansible-playbook site.yml --ask-vault-pass
```

Une exécution :

1. Télécharge `my_<version>_linux_<arch>.tar.gz` de `my_version` et le vérifie avec le `SHA256SUMS` de la version. Une
   archive qui ne correspond pas arrête l’exécution avant que quoi que ce soit soit installé.
2. La décompresse dans un répertoire à part sous `/opt/my/releases`, à côté des versions installées auparavant.
3. Écrit la configuration et exécute `my config check` avec le nouveau binaire. Un problème arrête l’exécution avec sa sortie,
   et le serveur continue de tourner comme avant.
4. Quand la version n’est pas celle qui tourne, exécute son `my upgrade`, qui applique le schéma et les étapes de mise à niveau des données, puis fait pointer `/opt/my/current` vers elle. À la première exécution, cela
   initialise la base de données ; sur une instance installée, c’est une [mise à niveau](#upgrade).
5. Redémarre le service si quelque chose a changé, et attend que `/readyz` réponde `200`.

Une deuxième exécution avec les mêmes variables ne change rien. Le premier certificat arrive en général dans la minute qui suit le premier
démarrage ; en attendant, l’exécution continue d’interroger `/readyz`, pendant 5 minutes par défaut.

Conservez la clé de chiffrement de clés à part des sauvegardes de la base de données, en plus du coffre : une base restaurée en a besoin
([Gérer la clé](key-management.md)).

<!-- source: variables f810b9ea5ce9 -->
## Variables

`my_version`, `my_host` et `my_kek` sont obligatoires ; l’exécution s’arrête aussitôt sans elles.

| Variable | Par défaut | Ce que c’est |
| --- | --- | --- |
| `my_version` | aucune | La version à exécuter, comme `v0.1.0`. Il n’y a pas de `latest` : chaque mise à niveau est un changement de cette variable |
| `my_host` | aucune | Le paramètre [`host`](../reference/configuration.md#host), le domaine de l’instance |
| `my_kek` | aucune | La clé de chiffrement de clés, [`kek`](../reference/configuration.md#kek). Gardez-la dans Ansible Vault |
| `my_config` | `{}` | Paramètres de la [référence de la configuration](../reference/configuration.md) autres que les secrets, par leurs clés, comme `tls_acme_agree_terms: true`. Ils remplacent ceux du playbook |
| `my_secrets` | `{}` | Paramètres secrets par leurs clés, comme `mail_smtp_password` ou `vapid_private_key`. Chacun va dans un fichier que seul l’utilisateur du service lit, nommé par `MY_<KEY>_FILE`. Gardez-les dans Ansible Vault |
| `my_caddy` | `false` | `true` place Caddy devant le serveur ([Caddy](#caddy)) |
| `my_caddy_media` | `true` | Avec `my_caddy` : sert aussi `/media/` sur l’hôte de `media_origin`, quand ce n’est pas `my_host` ([Caddy](#caddy)). `false` laisse cet hôte à autre chose |
| `my_garage` | `false` | `true` garde les médias dans un bucket de Garage sur l’hôte ([Garage](#garage)) |
| `my_garage_rpc_secret`, `my_garage_secret_key` | aucune | Avec `my_garage` : 64 chiffres hexadécimaux chacune (`openssl rand -hex 32`). Gardez-les dans Ansible Vault |
| `my_garage_admin_token` | aucune | Avec `my_garage` : le jeton de l’API d’administration de Garage (`openssl rand -base64 32`). Gardez-le dans Ansible Vault |
| `my_garage_key_id` | aucune | Avec `my_garage` : l’identifiant de la clé d’accès du serveur (`echo "GK$(openssl rand -hex 12)"`) |
| `my_garage_bucket` | `my-media` | Le bucket des médias |
| `my_garage_version`, `my_garage_sha256` | `v2.6.0` et ses sommes de contrôle | La version de Garage, et le SHA-256 de son binaire pour `amd64` et `arm64` |
| `my_garage_dir` | `/var/lib/garage` | Les métadonnées et les données de Garage |
| `my_valkey` | `false` | `true` exécute `kv` et `stream` sur Valkey sur l’hôte ([Valkey et Meilisearch](#valkey-and-meilisearch)) |
| `my_valkey_maxmemory`, `my_valkey_maxmemory_policy` | `256mb` et `noeviction` | Avec `my_valkey` : le `maxmemory` de Valkey, `0` pour aucune limite, et sa `maxmemory-policy` ([Valkey et Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch` | `false` | `true` exécute la recherche en texte intégral sur Meilisearch sur l’hôte ([Valkey et Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch_master_key` | aucune | Avec `my_meilisearch` : la clé maître, d’au moins 16 octets (`openssl rand -base64 32`). Gardez-la dans Ansible Vault |
| `my_meilisearch_version`, `my_meilisearch_sha256` | `v1.60.2` et ses sommes de contrôle | La version de Meilisearch, et le SHA-256 de son binaire pour `amd64` et `arm64` |
| `my_meilisearch_dir` | `/var/lib/meilisearch` | La base de données de Meilisearch |
| `my_plugins` | `{}` | Les plugins officiels à installer, chacun avec les variables d’environnement de son fichier dans `/etc/default` ([Plugins](#plugins)) |
| `my_sfu` | `false` | `true` exécute le chat vocal avec le nœud média propre au serveur ([Chat vocal](#voice-chat)). Nécessite `my_postgres` et `my_caddy` |
| `my_sfu_public_ip` | l’adresse de la route par défaut | L’adresse publique de l’hôte, que le nœud média donne aux navigateurs |
| `my_prometheus` | `false` | `true` installe Prometheus avec les règles d’alerte ([Surveillance](#monitoring)) |
| `my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter` | `false` | `true` installe l’exporter de l’hôte, de PostgreSQL ou de Valkey, avec ses règles d’alerte et son tableau de bord. Chacun nécessite `my_prometheus`, et les deux derniers `my_postgres` ou `my_valkey` ([Surveillance](#monitoring)) |
| `my_postgres_exporter_version`, `my_postgres_exporter_sha256` | `0.21.1` et ses sommes de contrôle | La version de l’exporter PostgreSQL, et le SHA-256 de son archive pour `amd64` et `arm64` |
| `my_disabled_alerts` | `[]` | Alertes à laisser de côté, par nom, comme `MyAPILatencyHigh` ([Laisser une alerte de côté](alerts.md#leaving-an-alert-out)) |
| `my_alertmanager` | `false` | `true` installe Alertmanager, qui envoie les alertes selon leur gravité. Nécessite `my_prometheus` ([Surveillance](#monitoring)) |
| `my_alertmanager_receivers` | `[]` | Chacun `{type: email, to: [...]}` ou `{type: slack, discord or webhook, url: ...}`, avec `severities`, `[page, ticket]` par défaut. Gardez les URL dans Ansible Vault |
| `my_alertmanager_smtp_smarthost`, `_from`, `_username`, `_password`, `_require_tls` | aucune, et `true` | Avec un destinataire `email` : le serveur SMTP (`host:port`), l’expéditeur, les identifiants s’il en demande, et si STARTTLS est obligatoire. Gardez le mot de passe dans Ansible Vault |
| `my_alertmanager_config` | aucune | Le YAML de votre propre configuration d’Alertmanager, écrit à la place de celle du rôle |
| `my_otlp` | `false` | `true` installe l’OpenTelemetry Collector et lui envoie les traces ([Surveillance](#monitoring)) |
| `my_otlp_endpoint`, `my_otlp_headers` | aucune | Où le Collector transmet les traces en OTLP/HTTP, et les en-têtes de ces requêtes. Gardez les en-têtes dans Ansible Vault |
| `my_grafana` | `false` | `true` installe Grafana avec le tableau de bord, et Tempo avec `my_otlp`. Nécessite `my_prometheus` ([Surveillance](#monitoring)) |
| `my_grafana_admin_password` | aucune | Avec `my_grafana` : le mot de passe de l’utilisateur `admin`, d’au moins 12 caractères. Gardez-le dans Ansible Vault |
| `my_grafana_path` | aucune | Avec `my_grafana` et `my_caddy` : un chemin de `host`, comme `/grafana`, sous lequel Caddy sert Grafana |
| `my_otelcol_version`, `my_tempo_version`, et leurs `_sha256` | `0.167.0`, `3.1.2`, et leurs sommes de contrôle | Les versions du Collector et de Tempo, et le SHA-256 de leurs paquets pour `amd64` et `arm64` |
| `my_tempo_retention` | `168h` | Combien de temps Tempo conserve les traces |
| `my_postgres` | `false` | `true` exécute la base de données sur PostgreSQL sur l’hôte au lieu de SQLite ([PostgreSQL](#postgresql)) |
| `my_postgres_version` | `18` | La version majeure de PostgreSQL à installer |
| `my_postgres_database` | `my` | Le nom de la base de données |
| `my_gomemlimit` | aucun | `GOMEMLIMIT` de chaque processus du serveur, comme `512MiB` ([Limite de mémoire](running.md#memory-limit-gomemlimit)). Sur un hôte sans swap, définissez-la pour que les processus du serveur, `my_valkey_maxmemory` et la mémoire de PostgreSQL tiennent avec de la marge ([Mémoire](production-checklist.md#operations)) |
| `my_environment` | `{}` | Variables d’environnement du serveur autres que `MY_*`, comme `GOOGLE_APPLICATION_CREDENTIALS`, `AWS_REGION` ou `OTEL_EXPORTER_OTLP_ENDPOINT`. Une valeur ne contient ni apostrophe droite ni saut de ligne |
| `my_credential_files` | `{}` | Fichiers par nom, écrits dans `/etc/my/credentials/` et lisibles seulement par `my`, comme la clé JSON d’un compte de service Google. Gardez leur contenu dans Ansible Vault |
| `my_release_url` | `https://github.com/mycroblog/my/releases/download` | D’où les archives et `SHA256SUMS` sont téléchargés, pour un miroir |
| `my_user` | `my` | L’utilisateur système qui exécute le serveur |
| `my_install_dir` | `/opt/my` | Les versions, et le lien `current` vers celle qui tourne |
| `my_config_dir` | `/etc/my` | La configuration, le fichier d’environnement et les secrets |
| `my_data_dir` | `/var/lib/my` | Le répertoire de travail, avec la base SQLite `my.db` et les médias dans `blobs` |
| `my_backup_dir` | `/var/backups/my` | Où une mise à niveau écrit l’archive de `my_data_dir` qu’elle prend d’abord |
| `my_keep_releases` | `3` | Combien de versions, et les sauvegardes de combien de mises à niveau, restent après une mise à niveau ; `0` conserve tout ([Mettre à niveau](#upgrade)) |
| `my_upgrade_dry_run` | `false` | `true` affiche ce que la mise à niveau vers `my_version` ferait et ne change rien d’autre ([Mettre à niveau](#upgrade)) |
| `my_upgrade_maintenance` | `false` | `true` passe en mode maintenance pour une mise à niveau qui n’en a pas besoin ([Mettre à niveau](#upgrade)) |
| `my_upgrade_allow_destructive` | `false` | `true` exécute `my upgrade -allow-destructive`, pour une mise à niveau dont le plan supprime volontairement une table ou une colonne ([Mise à niveau](#upgrade)) |
| `my_readyz_retries` | `60` | Combien de fois, à 5 secondes d’intervalle, l’exécution interroge `/readyz` avant d’échouer |

Le playbook définit `host` à partir de `my_host`, `tls = acme` et `blob_fs_dir`, ainsi que les secrets `kek` et `database_url` (le
fichier SQLite) ; `my_config` et `my_secrets` les remplacent. `tls = acme` exige `tls_acme_agree_terms: true`, par lequel vous
acceptez les conditions de l’autorité de certification ; sans lui, `my config check` arrête l’exécution.

Mettez `"off"` et `"on"` entre guillemets en YAML : sans guillemets, YAML les lit comme des booléens, et `tls: off` échoue à `my config check`.

Pour essayer le playbook sans consommer les limites de Let’s Encrypt, commencez par son environnement de test
([Certificats d’une autorité de certification ACME](running.md#certificates-from-an-acme-certificate-authority)) :

```yaml
my_config:
  tls_acme_agree_terms: true
  tls_acme_directory: https://acme-staging-v02.api.letsencrypt.org/directory
```

<!-- source: caddy faa0ba8bad82 -->
## Caddy

Avec `my_caddy: true`, l’exécution installe Caddy depuis [son dépôt apt](https://caddyserver.com/docs/install#debian-ubuntu-raspbian),
qui sert `host` sur les ports 80 et 443 avec un certificat qu’il obtient et renouvelle lui-même, et transmet chaque requête au
serveur, comme le fait `compose.caddy.yaml`. Le serveur écoute alors sur `127.0.0.1:8080` avec `tls = off`, et ne fait confiance à
l’adresse du client transmise que depuis la boucle locale (`trusted_proxies`). Choisissez Caddy pour ce à quoi le HTTPS propre du serveur
renonce ([Comparé à Caddy](running.md#checks-and-running-it)) ; pendant une mise à niveau, Caddy continue de répondre sur le port 443 avec
la page de maintenance du serveur.

Quand `media_origin` dans `my_config` désigne un autre hôte, comme `https://media.example.org` pour un
[CDN devant les médias](cdn.md), Caddy sert aussi cet hôte : il transmet `/media/` au serveur et répond `404` à
tout autre chemin. Le CDN peut alors envoyer ses requêtes avec ce `Host`, comme le fait Cloudflare en dessous de la formule Enterprise.
Caddy obtient le certificat de cet hôte comme il obtient celui de `host`, si bien que le CDN doit transmettre du HTTP simple sur le port 80 au serveur
(sur Cloudflare, laissez « Always Use HTTPS » désactivé). Définissez `my_caddy_media: false` quand autre chose que ce Caddy
sert l’hôte des médias.

<!-- source: garage 35db33ebaad8 -->
## Garage

Avec `my_garage: true`, l’exécution installe [Garage](https://garagehq.deuxfleurs.fr/) comme un seul nœud qui écoute sur la
boucle locale, comme le fait `compose.s3.yaml` avec le profil `garage` : elle télécharge le binaire de `my_garage_version`, vérifié
avec `my_garage_sha256`, l’exécute comme le service `garage`, donne son rôle au nœud, importe la clé du serveur, crée
le bucket et définit `blob = s3` et les paramètres `blob_s3_*`. Le serveur continue de servir lui-même les médias, de sorte que Garage
n’est jamais joignable depuis Internet. Une mise à niveau arrête Garage un instant et archive `my_garage_dir` sous le nom
`my-<previous>-to-<new>-garage.tar.gz`.

Une exécution qui change la version de Garage archive d’abord ses métadonnées sous le nom `garage-<version>-meta.tar.gz` dans `/var/backups/my`. Garage 2.5 et les versions suivantes ne peuvent pas revenir à une version antérieure : laissez `my_garage_version` tel quel quand vous revenez en arrière avec `my`.

Choisissez-le avant la première exécution : les médias ne passent pas d’eux-mêmes du répertoire au bucket. Pour un stockage
ailleurs (Amazon S3, Cloudflare R2, MinIO, ...), laissez `my_garage` à false et définissez `blob: s3` et les paramètres `blob_s3_*`
dans `my_config`, et `blob_s3_secret_access_key` dans `my_secrets` ([`blob`](../reference/configuration.md#blob)).

<!-- source: valkey-and-meilisearch 091af286ee66 -->
## Valkey et Meilisearch

Avec `my_valkey: true`, l’exécution installe Valkey depuis la distribution, désactive
son port TCP afin qu’il n’écoute que sur le socket Unix `/run/valkey/valkey-server.sock`, ajoute l’utilisateur `my` au
groupe autorisé à utiliser le socket, et définit `kv = valkey`, `stream = valkey` et `valkey_url`. Il n’y a pas de mot de passe. Elle écrit `my_valkey_maxmemory` et `my_valkey_maxmemory_policy` dans `/etc/valkey/valkey.conf`, dont elle laisse les autres lignes intactes, et redémarre Valkey quand ils changent. Cette limite permet à [MyValkeyMemoryNearMax](alerts.md#myvalkeymemorynearmax) de se déclencher ; `my_valkey_maxmemory: 0` la supprime. Gardez `noeviction` : le serveur conserve dans Valkey des baux et des verrous, qu’une politique d’éviction supprimerait pendant qu’ils sont détenus. À la limite, Valkey refuse les écritures du serveur, qui échouent avec des erreurs, jusqu’à ce que des entrées expirent.

Avec `my_meilisearch: true`, l’exécution installe le binaire de `my_meilisearch_version`, vérifié avec
`my_meilisearch_sha256`, comme le service `meilisearch` sur `127.0.0.1:7700` en mode production avec la clé maître, crée
une clé qui ne peut utiliser que l’index du serveur ([Meilisearch](search-engines.md#meilisearch)), et définit `search = meilisearch`
avec cette clé. L’index peut être reconstruit à partir de la base de données (`sudo my search rebuild`, [Recherche en texte intégral](search.md)), si bien
qu’une mise à niveau ne le sauvegarde pas. Un Meilisearch plus récent met à niveau sa base de données à son démarrage. Pour revenir à une version antérieure, videz `my_meilisearch_dir` et reconstruisez l’index.

<!-- source: plugins d0319475b899 -->
## Plugins

`my_plugins` nomme les [plugins officiels](plugins.md) à installer depuis le dépôt apt de mycroblog/plugin
(<https://plugins.mycroblog.dev/>), sur Debian 13, Ubuntu 24.04 ou Ubuntu 26.04. Chacun reçoit les variables
d’environnement de son `/etc/default/<plugin>`, écrites depuis le vault, ou `{}` :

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

`EXTRA_ARGS` ajoute des options du plugin à celles avec lesquelles le rôle le démarre (`-address` et `-socket-mode`),
séparées par des espaces ; la valeur d’une option ne peut pas en contenir :

```yaml
my_plugins:
  my-media-ffmpeg:
    EXTRA_ARGS: -hevc=false
```

L’exécution installe la version la plus récente de chacun, le démarre sur `unix:///run/<plugin>/plugin.sock` et ajoute
l’utilisateur `my` au groupe du plugin. Définissez dans `my_config` les réglages qui font que le serveur l’utilise. Un
plugin parle le protocole d’une version de my : mettez-le à jour avec `apt` quand vous changez `my_version`, et
vérifiez-le avec `sudo my plugin test --kind probe unix:///run/<plugin>/plugin.sock`.

<!-- source: postgresql 347122673a25 -->
## PostgreSQL

Avec `my_postgres: true`, l’exécution installe PostgreSQL depuis le
[dépôt apt de PostgreSQL](https://wiki.postgresql.org/wiki/Apt), afin que chaque système pris en charge obtienne la même version,
crée le rôle `my` et la base de données `my` dont il est propriétaire, et définit `database = postgres`. Le serveur se connecte par le
socket Unix sous le rôle de son propre utilisateur, il n’y a donc pas de mot de passe, et PostgreSQL continue de n’écouter que sur `localhost`.
Une mise à niveau écrit aussi un `pg_dump --format=custom` de la base de données à côté de l’archive de `my_data_dir`, sous le nom
`my-<previous>-to-<new>.dump`.

Choisissez-le avant la première exécution : faire passer plus tard une instance de SQLite à PostgreSQL ne se résume pas à changer la
variable. Pour utiliser plutôt un serveur PostgreSQL ailleurs, laissez `my_postgres` à false et définissez `database: postgres` dans
`my_config` et `database_url` dans `my_secrets` ; sauvegardez vous-même cette base avant chaque mise à niveau
([Sauvegarder](database.md#backing-up)).

<!-- source: voice-chat 8bc3ca3fbef4 -->
## Chat vocal

Avec `my_sfu: true`, le serveur tourne en trois services du même binaire et de la même configuration, comme le fait `compose.sfu.yaml`
([Chat vocal](voice.md)) : `my` avec `role = web` sur `127.0.0.1:8080`, `my-worker` avec `role = worker` sur
`127.0.0.1:8081` et `my-sfu` avec `role = sfu` sur `127.0.0.1:8082`. L’exécution définit `voice = sfu`,
`voice_sfu_public_ip` et `stream = postgres` (ou garde `stream = valkey` avec `my_valkey`), et Caddy transmet
`/voice/sfu` au nœud média et toute autre requête à `my`. Il nécessite `my_postgres` et `my_caddy`, et refuse de s’exécuter
sans eux.

Ouvrez à Internet l’UDP 7882 et le TCP 7881 en plus des ports 80 et 443 (`voice_sfu_udp_port` et `voice_sfu_tcp_port`) ; l’exécution
affiche les ports à la fin. Quand l’hôte est derrière un NAT, ou que sa route par défaut n’est pas son adresse publique, définissez
`my_sfu_public_ip`. Une mise à niveau qui passe en mode maintenance y met les trois services, et chacun a 35 secondes pour s’arrêter, ce qui
couvre le drainage de ses salons par le nœud média ([Drainer un nœud avant un déploiement](voice.md#drain-a-node-for-a-deploy)).
Désactiver à nouveau `my_sfu` arrête et supprime `my-worker` et `my-sfu`.

<!-- source: monitoring 3ea8f30b2f48 -->
## Surveillance

Chaque élément est une option à part, et tous n’écoutent que sur la boucle locale.

- **`my_prometheus: true`** installe Prometheus depuis la distribution sur `127.0.0.1:9090`, définit
  `metrics_exporter = prometheus` et interroge chaque service de `my` sous le job `my`, avec les règles d’alerte de
  [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml) au tag de la version
  ([alertes](alerts.md)). Prometheus et Grafana montrent celles qui se déclenchent ; `my_alertmanager` les envoie à des personnes. Pour utiliser
  plutôt votre propre Alertmanager, indiquez-le dans un fichier de `/etc/prometheus/alertmanagers.d/*.yml`, comme
  `- targets: ["alertmanager.internal:9093"]`, que Prometheus relit de lui-même, sans redémarrage.
  Prometheus lit aussi vos propres configurations de collecte dans `/etc/prometheus/scrape.d/*.yml` et vos fichiers de règles dans
  `/etc/prometheus/rules.d/*.yml`, auxquels le rôle ne touche pas ; une exécution échoue quand Prometheus en refuserait un. Prometheus
  les lit à son redémarrage (`sudo systemctl restart prometheus`).
- **`my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter: true`** installent les exporters de l’hôte sur
  `127.0.0.1:9100`, du PostgreSQL de `my_postgres` sur `127.0.0.1:9187` et du Valkey de `my_valkey` sur
  `127.0.0.1:9121`. Prometheus collecte chacun sous son propre job, `node`, `postgres` ou `valkey`, avec ses règles d’alerte
  ([alertes](alerts.md#the-alerts)) ; une configuration de collecte à vous dans `scrape.d` avec le même nom de job fait échouer l’exécution. Les
  exporters node et Redis viennent de la distribution, celui de PostgreSQL de son binaire de version. Il se connecte avec
  le rôle `prometheus`, membre de `pg_monitor`, et lit `pg_stat_statements`, que l’exécution charge dans
  `shared_preload_libraries`, en redémarrant PostgreSQL une fois, et crée dans la base de données.
- **`my_alertmanager: true`** installe Alertmanager depuis la distribution sur `127.0.0.1:9093`, sans son port de cluster,
  et l’indique dans `/etc/prometheus/alertmanagers.d/my.yml`. Il envoie chaque alerte aux destinataires de
  `my_alertmanager_receivers` qui acceptent sa gravité : une `page` aussitôt et de nouveau chaque heure, un `ticket` groupé et
  de nouveau chaque jour ([gravités](alerts.md#prometheus-and-alertmanager)). Un destinataire est un `email` aux adresses de
  `to`, par `my_alertmanager_smtp_*`, ou un POST vers `url` : un webhook entrant de Slack ou Mattermost (`slack`), de
  Discord (`discord`), ou le JSON d’Alertmanager (`webhook`). Gardez les URL et le mot de passe dans Ansible Vault. Pour
  d’autres destinataires et routes, mettez votre propre configuration dans `my_alertmanager_config`, que l’exécution vérifie avec
  `amtool check-config` et écrit à la place de celle du rôle, comme
  `my_alertmanager_config: "{{ lookup('file', 'alertmanager.yml') }}"`.
- **`my_otlp: true`** installe l’OpenTelemetry Collector sur `127.0.0.1:4318` et définit `traces_exporter = otlp`
  ([Traces](running.md#traces)). Avec `my_otlp_endpoint`, le Collector transmet les traces à ce point de terminaison OTLP/HTTP,
  comme un service de traçage, avec `my_otlp_headers`. Augmentez `traces_sample_ratio` dans `my_config` pour en garder davantage.
- **`my_grafana: true`** installe Grafana depuis [son dépôt apt](https://grafana.com/docs/grafana/latest/setup-grafana/installation/debian/)
  sur `127.0.0.1:3000`, avec Prometheus comme source de données, le tableau de bord de
  [`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json) et celui de chaque exporter. Avec
  `my_otlp` aussi, il installe également Tempo, qui conserve les traces pendant `my_tempo_retention`, comme source de données de traces de Grafana.
  L’inscription et l’accès anonyme sont désactivés ; `my_grafana_admin_password` devient le mot de passe de `admin` au premier démarrage de Grafana,
  et les changements ultérieurs passent par `sudo grafana cli admin reset-admin-password`.

Accédez à Grafana par un tunnel SSH, `ssh -L 3000:127.0.0.1:3000 social.example`, puis `http://localhost:3000`. Avec
`my_caddy` et `my_grafana_path: /grafana`, Caddy le sert plutôt à `https://social.example/grafana/`, où sa
connexion est la seule protection.

Alertmanager n’a pas de connexion : il reste sur la boucle locale et Caddy ne le sert jamais. Accédez à son interface, pour mettre
des alertes en sourdine pendant une maintenance, par un tunnel SSH, `ssh -L 9093:127.0.0.1:9093 social.example`, puis `http://localhost:9093`.

<!-- source: media-in-amazon-s3-or-google-cloud-storage 9dd7d9b69c1b -->
## Médias dans Amazon S3 ou Google Cloud Storage

Un bucket d’un cloud n’a besoin d’aucune variable propre : ses paramètres passent par `my_config` et `my_secrets`, et ce que lit le
SDK du cloud passe par `my_environment` et `my_credential_files`. Laissez `my_garage` à false.

Amazon S3, ou un autre stockage compatible S3 comme Cloudflare R2, avec une clé d’accès :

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

Google Cloud Storage par son API JSON (`blob = gcs`), avec la clé d’un compte de service autorisé à écrire dans le bucket,
comme Application Default Credentials :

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

Google Cloud Storage répond aussi à l’API S3 avec une clé HMAC : `blob: s3`, `blob_s3_endpoint: https://storage.googleapis.com`,
et la clé HMAC comme `blob_s3_access_key_id` et `blob_s3_secret_access_key` ([`blob`](../reference/configuration.md#blob)).
Sauvegardez un bucket avec les outils du cloud ([médias dans un bucket](backup.md#media-in-a-bucket)) : une mise à niveau n’archive que
les répertoires de l’hôte.

<!-- source: on-the-host eb581195c35a -->
## Sur l’hôte

| Chemin | Ce que c’est |
| --- | --- |
| `/etc/systemd/system/my.service` | Le service. Il exécute `/opt/my/current/my serve` sous l’utilisateur `my`, qui peut ouvrir les ports 80 et 443 et n’écrire que dans `/var/lib/my`, et laisse 35 secondes au serveur pour s’arrêter ([Arrêter le serveur](running.md#stop-the-server)) |
| `/etc/systemd/system/my.socket` | Les ports du service, à partir de v0.4.6 : systemd les garde, si bien que les connexions attendent pendant que le service redémarre ([Redémarrer sans refuser de connexions](running.md#restart-without-refusing-connections)). Arrêtez-le avec le service : `sudo systemctl stop my.socket my` |
| `/etc/my/my.toml` | Les paramètres de `my_config` |
| `/etc/my/my.env` | `MY_CONFIG`, les variables de `my_environment` et le `MY_<KEY>_FILE` de chaque secret, lus par le service |
| `/etc/my/secrets/` | Un fichier par secret, lisible seulement par `my` |
| `/etc/my/credentials/` | Les fichiers de `my_credential_files`, lisibles seulement par `my` |
| `/usr/local/sbin/my` | Exécute une commande de `my` comme le fait le service, avec son utilisateur, sa configuration et son répertoire de travail : `sudo my tls status`, `sudo my admin ...` ([CLI d’administration](admin-cli.md)). `MY_BINARY` désigne un autre binaire, comme une version qui ne tourne pas encore |
| `/opt/my/releases/<version>/` | Les dernières versions installées, avec leurs archives à côté (`my_keep_releases`) |
| `/var/backups/my/` | Les archives et les dumps pris par les dernières mises à niveau (`my_keep_releases`) |

Le serveur écrit ses logs dans le journal : `journalctl -u my` (et `-u my-worker`, `-u my-sfu` avec `my_sfu`).

<!-- source: upgrade 8c05c91a3491 -->
## Mettre à niveau

Lisez les notes de version, puis changez `my_version` pour la nouvelle version ([Sauter des versions](database.md#skipping-releases)
indique lesquelles vous pouvez sauter) et vérifiez ce que la mise à niveau ferait. Cela exécute `my upgrade -dry-run` de la nouvelle version avec
la configuration installée, affiche le SQL qu’elle appliquerait et les étapes de mise à niveau des données qu’elle exécuterait, et ne
change rien d’autre :

```sh
ansible-playbook site.yml --ask-vault-pass -e '{"my_upgrade_dry_run": true}'
```

Exécutez ensuite le playbook comme d’habitude. Quand `my_version` diffère de la version qui tourne, il suit
[Mettre à niveau](database.md#upgrading). Il ne passe en [mode maintenance](maintenance.md) que lorsque le serveur qui
tourne ne peut pas continuer à côté de la mise à niveau, et affiche laquelle de ces conditions était remplie, ou qu’aucune
ne l’était :

- la version majeure change, par exemple de `v0.x` à `v1.x` ;
- `my_upgrade_maintenance` vaut `true` ;
- le `my upgrade -dry-run` de la nouvelle version liste une étape de mise à niveau des données à exécuter ou un plan qui
  supprime une table ou une colonne, ou ne permet pas de le savoir ;
- la base de données est SQLite, dont l’archive et l’écrivain unique exigent l’arrêt du serveur.

Définissez `my_upgrade_maintenance: true` (ou `-e '{"my_upgrade_maintenance": true}'`) pour y passer malgré tout. L’exécution,
ensuite :

1. Seulement avec le mode maintenance : redémarre le serveur dans ce mode, par le drop-in systemd
   `/etc/systemd/system/my.service.d/maintenance.conf`, qui survit à un redémarrage de la machine.
2. Archive `my_data_dir`, avec la base SQLite et les médias, sous le nom
   `/var/backups/my/my-<previous>-to-<new>.tar.gz`, et fait un dump de PostgreSQL. Sans le mode maintenance, le dump est
   cohérent, et un fichier média supprimé entre-temps est laissé de côté.
3. Exécute `my upgrade` de la nouvelle version.
4. Fait pointer `/opt/my/current` vers la nouvelle version, supprime le drop-in, redémarre une seule fois, et attend que `/readyz` réponde `200`.
5. Supprime les versions plus anciennes et les sauvegardes des mises à niveau plus anciennes. Les 3 dernières de chaque restent, dont la version en cours d’exécution et la précédente ; `my_keep_releases` fixe un autre nombre, et `0` conserve tout. Une exécution qui échoue avant cette étape ne supprime rien. Pour conserver une sauvegarde plus longtemps, copiez-la ailleurs avant la mise à niveau.

Le mode maintenance sert du HTTP simple sur `listen`, ou sur `:8080` quand `listen` n’est pas défini, quelle que soit la valeur de `tls` ; avec
`tls = acme`, rien ne répond donc sur le port 443 pendant la mise à niveau
([Servir le HTTPS depuis le serveur](running.md#serving-https-from-the-server)) ; avec [Caddy](#caddy), c’est la page de maintenance qui répond.

Une version dont le plan supprime volontairement une table ou une colonne le dit dans ses notes. `my upgrade` refuse un tel plan s'il ne reçoit pas `-allow-destructive` : lisez le plan avec `my_upgrade_dry_run`, puis lancez cette seule mise à niveau avec `-e '{"my_upgrade_allow_destructive": true}'` plutôt que de le définir dans l'inventaire. La mise à niveau entre dans le mode maintenance et fait d'abord la sauvegarde, comme ci-dessus.

Si `my upgrade` échoue, l’exécution s’arrête avec sa sortie, le nom de la sauvegarde, et le serveur sur la version précédente :
en mode maintenance quand la mise à niveau y est passée, et tournant comme avant sinon. Corrigez la cause et exécutez de nouveau le playbook : les étapes terminées n’ont plus rien à faire. Une exécution
dont `my_version` tourne déjà ne touche pas au serveur.

<!-- source: rolling-back 442c4739c579 -->
### Revenir en arrière

Il n’y a pas de migrations inverses ([Revenir en arrière](database.md#rolling-back)). Pour revenir en arrière, restaurez la sauvegarde que la
mise à niveau a prise, et exécutez la version précédente :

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

Remettez ensuite `my_version` à la version précédente et exécutez le playbook. Il passe par la mise à niveau vers cette version,
dont les étapes n’ont rien à faire sur la base restaurée, refait pointer `/opt/my/current` et démarre le serveur.
