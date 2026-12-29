<!-- source: alerts-and-runbook 2c201450ab32 -->
# Alertes et runbook

Sur quoi les métriques propres du serveur doivent vous alerter, quelle est l’urgence de chaque alerte, et ce qu’il faut vérifier
et faire lorsque l’une se déclenche. La surveillance du serveur de l’extérieur (moniteurs de disponibilité et page d’état) est décrite dans [Surveiller le serveur de l’extérieur](monitoring.md) ;
mettez-la aussi en place, car aucune métrique n’arrive d’un serveur arrêté.

<!-- source: getting-the-metrics 58d8055fe44d -->
## Obtenir les métriques

Le serveur exporte ses métriques lorsque `metrics_exporter` est défini ([référence de configuration](../reference/configuration.md#metrics_exporter)) ;
le [guide d’exploitation](running.md) liste chaque métrique et ses étiquettes. Les alertes ci-dessous sont écrites pour Prometheus, et les noms sont
ceux que Prometheus voit : les points deviennent des tirets bas, et les suffixes d’unité et de compteur sont ajoutés
(`my.queue.oldest_ready_age` devient `my_queue_oldest_ready_age_seconds`, `my.delivery.attempts` devient `my_delivery_attempts_total`).

| Cible | Paramètre | Alertes |
| --- | --- | --- |
| Autohébergé (Docker Compose, Kubernetes, une VM) | `metrics_exporter = prometheus` | Prometheus collecte `GET /metrics` sur `metrics_listen`, Alertmanager achemine les alertes. Les règles ci-dessous fonctionnent telles quelles |
| Toute cible avec un OpenTelemetry Collector | `metrics_exporter = otlp` | Le Collector transmet au backend de votre choix. Un backend compatible Prometheus qui ajoute les suffixes d’unité et de type (comme le fait par défaut le récepteur OTLP de Prometheus) voit les mêmes noms |
| Google Cloud (Cloud Run) | `metrics_exporter = none` | Politiques d’alerte Cloud Monitoring sur un contrôle de disponibilité, les métriques de la plateforme et des métriques basées sur les journaux (voir [Cloud Run](#google-cloud-cloud-run)) |
| AWS (ECS) | `metrics_exporter = emf` | Alarmes CloudWatch sur les métriques que CloudWatch Logs extrait (voir [AWS ECS](#aws-ecs)) |

<!-- source: prometheus-and-alertmanager 3f4a8e325bc3 -->
### Prometheus et Alertmanager

Les règles se trouvent dans [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml). Copiez le fichier à côté de votre
`prometheus.yml` et chargez-le :

```yaml
rule_files:
  - alerts.yml

scrape_configs:
  - job_name: my          # the rules expect this job name
    static_configs:
      - targets: ["my:9464"]
```

- `metrics_listen` vaut par défaut `127.0.0.1:9464`, que seul un Prometheus sur le même hôte atteint. Dans Docker Compose ou Kubernetes, définissez
  `MY_METRICS_LISTEN=0.0.0.0:9464` et gardez le port sur le réseau privé : l’écouteur n’a aucune authentification.
- Collectez chaque processus (chaque processus `role = web` et `role = worker` a son propre écouteur). Les jauges de la file, des médias, de la taille de la base de données,
  des serveurs distants, de l’import de facturation et de l’instantané portent la même valeur pour toute l’instance dans chaque processus : les règles en prennent donc le maximum.
- Chaque règle a une étiquette `severity` : **`page`** exige quelqu’un immédiatement (des utilisateurs sont affectés ou le seront bientôt), **`ticket`** peut attendre les heures ouvrées.
  Acheminez-les vers des destinataires différents dans Alertmanager ; le `my_alertmanager` du playbook Ansible le fait
  ([Surveillance](deploy-ansible.md#monitoring)). Le `runbook_url` de chaque règle renvoie à sa section ci-dessous.
- Les seuils sont des points de départ pour un petit serveur. Observez les valeurs pendant une semaine et ajustez les seuils et les durées `for` à votre trafic.
  `MyRemoteMediaCacheOverLimit`, `MyMediaStorageLarge` et `MyDatabaseStorageLarge` portent des tailles que vous devez régler selon vos propres limites.
- Pendant le mode maintenance, le serveur ne sert aucune métrique et répond `503` : `MyTargetDown` et les alertes HTTP se déclenchent donc.
  Mettez les alertes en sourdine dans Alertmanager pour la durée de la fenêtre avant de commencer ([Maintenance](maintenance.md#steps)).

Les règles de l’hôte, de PostgreSQL et de Valkey se trouvent dans `node-alerts.yml`, `postgres-alerts.yml` et `valkey-alerts.yml`, à côté,
pour le node exporter, `postgres_exporter` et `redis_exporter`, collectés sous les jobs `node`, `postgres` et `valkey`. Le playbook Ansible
installe ces exporters en option ([Surveillance](deploy-ansible.md#monitoring)).

Après avoir modifié les règles, vérifiez les fichiers et exécutez leurs tests unitaires (`*.test.yml`) avec `promtool`, fourni avec Prometheus :

```sh
cd deploy/monitoring/prometheus
promtool check rules alerts.yml node-alerts.yml postgres-alerts.yml valkey-alerts.yml
promtool test rules alerts.test.yml node-alerts.test.yml postgres-alerts.test.yml valkey-alerts.test.yml
```

<!-- source: grafana-dashboard 0f330435806c -->
### Tableau de bord Grafana

[`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json) est un tableau de bord Grafana des mêmes métriques Prometheus :
le débit de requêtes, les codes d’état et la latence ; les exécutions de tâches, le temps de travail de chaque type de tâche et la file ; les envois, les activités de la boîte de réception
et les serveurs distants ; ainsi que le CPU et la mémoire de chaque processus. Importez-le dans Grafana (**Dashboards** → **New** → **Import**) et choisissez votre
source de données Prometheus ; sa variable **Job** sélectionne le job de collecte (`my` par défaut). `node.json`, `postgres.json` et `valkey.json`
à côté montrent les exporters de l’hôte, de PostgreSQL (avec les requêtes les plus lentes de `pg_stat_statements`) et de Valkey.

<!-- source: google-cloud-cloud-run 0db55ed9d56b -->
### Google Cloud (Cloud Run)

Avec `metrics_exporter = none`, construisez les alertes à partir de ce que Cloud Run et Cloud Logging offrent déjà :

- **Erreurs HTTP et latence** : le nombre de requêtes de Cloud Run par classe de code de réponse et la métrique de latence des requêtes du service.
- **Erreurs** : les lignes `error report` vont dans Error Reporting, qui les regroupe et peut vous notifier des erreurs nouvelles et récurrentes ([Signalement des erreurs](error-reporting.md#google-cloud-cloud-run)).
- **Jobs et requêtes** : le serveur écrit une ligne de journal par requête HTTP (`msg` = `http request`) et par exécution de job (`msg` = `job`), avec les
  mêmes étiquettes que les métriques. Faites-en des métriques basées sur les journaux, par exemple un compteur de `jsonPayload.msg="job" AND jsonPayload."my.outcome"="dead"`
  pour les jobs en échec, ou une distribution de `jsonPayload.duration_seconds` filtrée sur `jsonPayload."my.surface"="client_api"` pour la latence.
  La ligne d’un POST vers une boîte de réception porte aussi les étiquettes de `my.inbox.activities` : `activity.type`, `my.outcome` et `my.inbox.rejection`.
- **Arriéré de la file et stockage** : toutes les 15 minutes, le job `metrics.snapshot` écrit une ligne (`msg` = `metrics snapshot`) avec les valeurs
  de toute l’instance, comme `my.queue.oldest_ready_age` (par type de job), `my.queue.dead`, `my.db.size` et `my.media.stored_bytes` (par origine). Un filtre ne peut pas
  comparer les champs d’un groupe entre eux ; la ligne porte donc aussi `my.queue.oldest_ready_age.max` et `my.media.stored_bytes.total`. Faites-en des métriques basées sur les journaux
  à partir de ses champs ; un trou dans ces lignes signifie que le tick ou la file s’est arrêté. La métrique de profondeur de file de Cloud Tasks compte les signaux en attente de livraison.
- **Adaptateurs et pool de la base de données** : les lignes `http request` et `job` portent aussi les champs de `MyAdapterErrors`, `MyDBPoolSaturated` et
  `MyDBPoolWaiting` : les opérations d’adaptateur de la requête ou du job, et l’utilisation du pool du processus et ses attentes ([les lignes](running.md#start-the-server)).
- **Base de données** : les métriques d’utilisation du disque et de connexions de Cloud SQL, ou les alertes d’utilisation de votre fournisseur de base de données.
- **Coût** : un budget Cloud Billing avec des seuils d’alerte ([Coût et budget](#cost-and-budget)).

La section `monitoring` de [`mycroblog-gcp`](../../deploy/opentofu/README.md#sections) les crée sous forme de politiques portant les noms du tableau ci-dessous, et [le README du module qui la sous-tend](../../deploy/opentofu/modules/internal/monitoring-gcp/README.md) liste chaque alerte qu’il couvre autrement ou ne peut pas exprimer. Elle n’a jamais été appliquée. Une métrique que seul le trafic produit a des trous sur un service qui se met à l’échelle jusqu’à zéro ; une alerte sur son absence se déclenche donc à tort, et c’est son contrôle de disponibilité qui remarque un serveur inactif mort.

<!-- source: aws-ecs 6d8196f47f39 -->
### AWS ECS

Avec `metrics_exporter = emf`, CloudWatch Logs transforme les lignes du serveur en métriques dans l’espace de noms `metrics_emf_namespace`, avec les noms
à points (`my.job.duration`, `my.queue.oldest_ready_age`). Les métriques de durée des requêtes et des jobs proviennent des lignes de journal des requêtes et des jobs, et les
dimensions sont les étiquettes que vous listez dans `metrics_emf_dimensions` ; incluez `my.outcome` pour déclencher une alarme sur les jobs en échec et `http.response.status_code`
pour une alarme sur les 5xx. Les jauges de toute l’instance (file, médias, taille de la base de données, serveurs distants, imports de facturation, instantané) sont écrites par le job d’instantané périodique. Les métriques du runtime Go (`go.*`)
ne sont pas écrites en EMF ; utilisez à la place les métriques de CPU et de mémoire du service ECS.

- **Erreurs HTTP** : les métriques de 5xx et de nombre de requêtes de l’Application Load Balancer.
- **Arriéré de la file** : `my.queue.oldest_ready_age`, que le job d’instantané écrit.
- **Base de données** : les métriques de stockage et de connexions de RDS ou Aurora, ou les alertes d’utilisation de votre fournisseur de base de données.
- **E-mail** (`mail = ses`) : les métriques de réputation de SES (taux de rebond et de plainte) dans CloudWatch.
- **Coût** : un budget AWS Budgets avec des alertes ([Coût et budget](#cost-and-budget)).

La section `monitoring` de [`mycroblog-aws`](../../deploy/opentofu/README.md#sections) les crée sous forme d’alarmes portant les noms du tableau ci-dessous, et [le README du module qui la sous-tend](../../deploy/opentofu/modules/internal/monitoring-aws/README.md) contient la même liste.

<!-- source: the-alerts 75fb98a105e3 -->
## Les alertes

Gravité : **page** = agir tout de suite, **ticket** = pendant les heures de travail. « – » dans la colonne de la règle signifie qu’il n’existe pas encore de métrique pour elle ; vérifiez-la comme décrit.

| Domaine | Alerte | Signal | Seuil | Gravité | Causes probables |
| --- | --- | --- | --- | --- | --- |
| File | [`MyQueueBacklog`](#myqueuebacklog) | `my_queue_oldest_ready_age_seconds` | plus de 5 min pendant 10 min | ticket | Trop peu de workers pour un pic (une publication populaire, un relais), des jobs lents, un worker arrêté |
| File | [`MyQueueStalled`](#myqueuestalled) | `my_queue_oldest_ready_age_seconds` | plus de 30 min pendant 5 min | page | Aucun worker ne tourne (planté, non déployé, `role = web` uniquement), aucun worker n’exécute un type de job, des workers bloqués sur la base de données |
| File | [`MyDeadJobsIncreasing`](#mydeadjobsincreasing) | `delta(my_queue_dead[1h])` | plus de 10 par heure pendant 15 min | ticket | Un bug dans un job, un adaptateur mal configuré (e-mail, blob, facturation), un service distant qui refuse |
| File | [`MyMetricsSnapshotStale`](#mymetricssnapshotstale) | `my_metrics_snapshot_age_seconds` | partie file plus de 5 min, partie totaux plus de 1 h, pendant 15 min | ticket | Le magasin KV est inaccessible, les requêtes de base de données de l’instantané échouent ou expirent |
| Fédération | [`MyDeliveryFailuresHigh`](#mydeliveryfailureshigh) | `my_delivery_attempts_total` avec `my_outcome` `retry` ou `failed` | plus de 50 % des tentatives pendant 30 min | ticket | De nombreux abonnés sur des serveurs hors service, un gros serveur hors service, des problèmes de réseau sortant |
| Fédération | [`MyDeliveryAllFailing`](#mydeliveryallfailing) | idem | plus de 95 % des tentatives pendant 15 min | page | Réseau sortant ou DNS en panne, sortie bloquée, clés du serveur ou `host` erronés |
| Fédération | [`MyRemoteServersPaused`](#myremoteserverspaused) | `my_federation_instances{my_federation_instance_state="unavailable"}` | 5 de plus que la veille | ticket | Des serveurs qui ont fermé ou qui bloquent celui-ci, un problème de réseau de ce côté qui a duré des jours |
| Fédération | [`MyInboxRejectionsHigh`](#myinboxrejectionshigh) | `my_inbox_activities_total{my_outcome="rejected"}` | plus de 25 % des POST pendant 30 min | ticket | Vérification des signatures qui échoue (décalage d’horloge, récupérations de clés en échec), un spammeur ou un domaine suspendu qui réessaie, des limites de débit |
| Fédération | [`MyInboxSignatureFailures`](#myinboxsignaturefailures) | `my_inbox_activities_total{my_inbox_rejection="signature"}` | plus de 10 % des POST pendant 30 min | ticket | L’horloge du serveur est décalée, la récupération des clés des expéditeurs échoue, un serveur qui a changé ses clés |
| Fédération | [`MyInboxErrors`](#myinboxerrors) | `my_inbox_activities_total{my_outcome="error"}` | plus de 5 % des POST pendant 15 min | ticket | La base de données en échec, un bug dans la boîte de réception |
| Erreurs | [`MyErrorReportsIncreasing`](#myerrorreportsincreasing) | `my_errors_reported_total` | plus de 10 en 15 min et 3 × la moyenne de la veille, pendant 15 min | ticket | Un nouveau bug d’une version, une dépendance qui échoue d’une nouvelle façon, une configuration cassée |
| HTTP | [`MyHTTPErrorsHigh`](#myhttperrorshigh) | 5xx de `http_server_request_duration_seconds_count` | plus de 5 % pendant 10 min | page | La base de données ou le KV en panne, une mauvaise version, le mode maintenance |
| HTTP | [`MyHTTPErrorsElevated`](#myhttperrorselevated) | idem | plus de 1 % pendant 30 min | ticket | Une route en échec, un adaptateur qui échoue de temps en temps |
| HTTP | [`MyAPILatencyHigh`](#myapilatencyhigh) | p95 de l’API cliente (`client_api` ; les flux sont leur propre surface) | plus de 300 ms pendant 30 min | ticket | Base de données saturée ou éloignée, une requête lente, trop peu de CPU, démarrages à froid |
| Ressources | [`MyTargetDown`](#mytargetdown) | `up{job="my"}` | 0 pendant 5 min | page | Le processus est arrêté, redémarre en boucle ou est en mode maintenance ; le chemin de collecte est cassé |
| Ressources | [`MyNotReady`](#mynotready) | `my_readiness_failures_total` | toute augmentation pendant 5 min | page | La base de données est inaccessible, ou le schéma n’est pas appliqué |
| Ressources | [`MyProcessRestarting`](#myprocessrestarting) | `resets(process_uptime_seconds[1h])` | 3 redémarrages en une heure | ticket | Tué pour manque de mémoire (OOM), un panic, une sonde de vivacité en échec |
| Ressources | [`MyMemoryNearLimit`](#mymemorynearlimit) | `go_memory_used_bytes` / `go_memory_limit_bytes` | plus de 90 % pendant 15 min | ticket | `GOMEMLIMIT` trop bas pour la charge, de nombreux flux ouverts, une fuite |
| Ressources | [`MyDBPoolSaturated`](#mydbpoolsaturated) | `db_client_connection_count{db_client_connection_state="used"}` / `db_client_connection_max` | plus de 90 % pendant 15 min | ticket | Pool trop petit pour le trafic, des requêtes lentes qui retiennent des connexions |
| Ressources | [`MyDBPoolWaiting`](#mydbpoolwaiting) | `db_client_connection_wait_time_seconds_total`, `my_db_client_connection_waits_total`, `db_client_connection_timeouts_total` | attentes de plus de 50 ms chacune en moyenne, qui totalisent plus de 0,5 s par seconde, ou tout délai dépassé, pendant 10 min | ticket | Idem ; la limite de connexions de la base de données elle-même est atteinte |
| Ressources | [`MyDatabaseStorageLarge`](#mydatabasestoragelarge) | `my_db_size_bytes` | plus de la limite de votre formule moins une marge (exemple 8 Gio) pendant 1 h | ticket | Croissance des publications et du contenu distant en cache ; il est temps de relever la formule ou de raccourcir la rétention |
| Ressources | [`MyFileDescriptorsNearLimit`](#myfiledescriptorsnearlimit) | `process_unix_file_descriptor_count` / `my_process_file_descriptor_limit` | plus de 80 % pendant 15 min | ticket | De nombreux flux et connexions ouverts, un `ulimit -n` bas |
| Ressources | [`MyAdapterErrors`](#myadaptererrors) | `my_adapter_operation_duration_seconds_count{my_outcome="error"}` | plus de 5 % des opérations d’un adaptateur pendant 15 min | ticket | Valkey, le répertoire de blobs ou le backend de flux en échec |
| Ressources | [`MyAdapterLatencyHigh`](#myadapterlatencyhigh) | moyenne de `my_adapter_operation_duration_seconds` par adaptateur et opération | blob au-dessus de 30 s, les autres au-dessus de 0,5 s, pendant 5 min | ticket | Une liaison montante encombrée vers le stockage de blobs, un disque lent, Valkey ou la base de données surchargés |
| Ressources | [`MyRemoteMediaCacheOverLimit`](#myremotemediacacheoverlimit) | `my_media_stored_bytes{my_media_origin="remote_cache"}` | plus de 1,2 × `remote_media_cache_max_bytes` pendant 3 h | ticket | Le nettoyage horaire ne s’exécute pas ou échoue |
| Ressources | [`MyMediaStorageLarge`](#mymediastoragelarge) | `my_media_stored_bytes` | plus de la taille prévue (exemple 50 Gio) pendant 1 h | ticket | Croissance des téléversements ; il est temps de relever la formule ou le budget |
| E-mail | [`MyEmailFailing`](#myemailfailing) | `my_job_duration_seconds_count` des jobs d’e-mail avec `my_outcome="dead"` | un seul en une heure | ticket | Mauvais paramètres SMTP ou SES, un compte suspendu ou sans quota, des adresses refusées définitivement |
| E-mail | [`MyEmailRetrying`](#myemailretrying) | idem, `my_outcome="retry"` | plus de 50 % des exécutions pendant 15 min | ticket | Le serveur de messagerie est inaccessible ou refuse la connexion, une limite de débit d’envoi |
| TLS | [`MyTLSCertificateExpiring`](#mytlscertificateexpiring) | `my_tls_certificate_expiry_seconds` | moins de 7 jours dans un processus quelconque pendant 15 min | page | Des renouvellements qui échouent depuis des semaines, un processus qui ne charge pas le certificat renouvelé, des fichiers de certificat que rien ne renouvelle |
| TLS | [`MyTLSOrdersFailing`](#mytlsordersfailing) | `my_tls_order_consecutive_failures` | 3 ou plus pendant 5 min | ticket | Le DNS ne pointe plus vers le serveur, les ports 80 et 443 sont bloqués, les limites de débit ou une panne de l’autorité de certification |
| Coût | [`MyBillingImportFailing`](#mybillingimportfailing) | `my_billing_import_failing` | 1 pendant 6 h | ticket | Permissions manquantes, l’export de facturation n’est pas configuré, le plafond de requêtes est atteint, le fournisseur est indisponible |
| Hôte | [`MyHostExporterDown`](#myhostexporterdown) | `up{job="node"}` | 0 pendant 5 min | ticket | Le node exporter s’est arrêté ; les alertes de l’hôte ci-dessous ne voient rien |
| Hôte | [`MyHostDiskAlmostFull`](#myhostdiskalmostfull) | `node_filesystem_avail_bytes` / `node_filesystem_size_bytes` | moins de 10 % pendant 15 min | page | Croissance de la base de données, des médias, des journaux ou des sauvegardes des mises à niveau |
| Hôte | [`MyHostDiskFillingUp`](#myhostdiskfillingup) | `predict_linear` de `node_filesystem_avail_bytes` sur 6 h | plein dans les 24 h, moins de 40 % libre, pendant 1 h | ticket | Idem ; un afflux de médias distants, un journal qui déborde |
| Hôte | [`MyHostMemoryLow`](#myhostmemorylow) | `node_memory_MemAvailable_bytes` / `node_memory_MemTotal_bytes` | moins de 10 % pendant 15 min | ticket | Un hôte trop petit pour ses services, une fuite, Valkey sans `maxmemory` |
| Hôte | [`MyHostOOMKill`](#myhostoomkill) | `node_vmstat_oom_kill` | toute hausse en 15 min | ticket | Idem ; un pic de mémoire sur un hôte sans swap |
| Hôte | [`MyHostSystemdUnitFailed`](#myhostsystemdunitfailed) | `node_systemd_unit_state{state="failed"}` | 1 pendant 15 min | ticket | Un service qui a planté et ne redémarre plus, un timer dont le job échoue |
| Hôte | [`MyHostTCPRetransmissionsHigh`](#myhosttcpretransmissionshigh) | `node_netstat_Tcp_RetransSegs` / `node_netstat_Tcp_OutSegs` sur 10 min | plus de 15 % pendant 5 min | ticket | Une liaison montante saturée par un pic de trafic de fédération ou de médias, un chemin réseau qui perd des paquets |
| PostgreSQL | [`MyPostgresExporterDown`](#mypostgresexporterdown) | `up{job="postgres"}`, `pg_up` | 0 pendant 5 min | ticket | L’exporter s’est arrêté, PostgreSQL est hors service, le rôle de l’exporter a perdu son accès |
| PostgreSQL | [`MyPostgresConnectionsHigh`](#mypostgresconnectionshigh) | `pg_stat_database_numbackends` / `pg_settings_max_connections` | plus de 80 % pendant 15 min | ticket | Les pools de nombreux processus dépassent `max_connections`, des connexions laissées ouvertes |
| PostgreSQL | [`MyPostgresDeadlocks`](#mypostgresdeadlocks) | `increase(pg_stat_database_deadlocks[1h])` | plus de 5 en une heure | ticket | Des transactions qui prennent les mêmes lignes dans des ordres différents |
| PostgreSQL | [`MyPostgresLongTransaction`](#mypostgreslongtransaction) | `pg_stat_activity_max_tx_duration` | plus de 1 h pendant 5 min | ticket | Une session laissée inactive dans une transaction, une requête bloquée, une longue opération manuelle |
| Valkey | [`MyValkeyExporterDown`](#myvalkeyexporterdown) | `up{job="valkey"}`, `redis_up` | 0 pendant 5 min | ticket | L’exporter s’est arrêté, Valkey est hors service, l’exporter a perdu l’accès au socket |
| Valkey | [`MyValkeyMemoryNearMax`](#myvalkeymemorynearmax) | `redis_memory_used_bytes` / `redis_memory_max_bytes` | plus de 90 % pendant 15 min | ticket | `maxmemory` trop petit pour les limites de débit et les caches du trafic |
| Valkey | [`MyValkeyEvicting`](#myvalkeyevicting) | `redis_evicted_keys_total` | toute augmentation pendant 15 min | ticket | Idem ; Valkey supprime des clés pour rester sous `maxmemory` |
| Valkey | [`MyValkeyRejectingConnections`](#myvalkeyrejectingconnections) | `redis_rejected_connections_total` | toute augmentation en 15 min | ticket | `maxclients` atteint à cause de trop de processus ou de connexions qui fuient |
| Coût | Budget dépassé | – | – | – | Trafic, stockage ou une mauvaise configuration qui coûte plus que prévu ([ci-dessous](#cost-and-budget)) |

<!-- source: leaving-an-alert-out b1d56e41649a -->
### Laisser une alerte de côté

Vous pouvez connaître la cause d’une alerte sans pouvoir la supprimer pour le moment, par exemple `MyAPILatencyHigh` sur un hôte trop petit pour son trafic. Dans ce cas, vous pouvez laisser l’alerte de côté par son nom. L’alerte n’avertit alors plus de cette cause, et elle n’avertit pas non plus lorsque la cause s’aggrave. Vérifiez de temps en temps le signal de l’alerte sur le tableau de bord.

- Ansible : `my_disabled_alerts: [MyAPILatencyHigh]`. Prometheus n’évalue pas ces règles, et un nom qu’aucun fichier de règles de l’hôte ne contient arrête l’exécution ([variables](deploy-ansible.md#variables)).
- OpenTofu sur AWS ou Google Cloud : `disabled_alerts = ["MyAPILatencyHigh"]` dans `monitoring` ne crée ni alarme ni politique pour ces noms. Sur AWS, un nom laisse de côté chaque alarme de cette alerte, comme l’alarme de chaque service pour `MyMemoryNearLimit`.
- Votre propre Prometheus : supprimez la règle de votre copie des fichiers de règles.

<!-- source: where-to-look 4b34f865825e -->
## Où regarder

Ces outils reviennent dans la plupart des entrées du guide d’exploitation ci-dessous.

- **L’écran des jobs** (Administration → Jobs, `/admin/jobs`, exige `manage_jobs`) : les nombres par état (en file, en cours, en nouvelle tentative, en échec) et par type, ainsi que
  le plus ancien job en attente ; sa page **Jobs** (`/admin/jobs/list`) liste les jobs d’un état, et la page de chaque job contient sa dernière erreur et les tentatives qui n’ont pas abouti. Les jobs en attente ne sont listés que pour les files conservées dans la base de données
  (`queue = db` et `cloudtasks`) ; les jobs en échec et les tentatives sont listés pour toutes les files.
- **La commande `my job`** sur un hôte qui dispose de la configuration du serveur (`queue = db` et `cloudtasks`) :
  `my job list` liste les jobs en échec, les plus récents en premier ; `my job retry <id>...` les remet dans la file ; `my job delete <id>...` les abandonne ;
  `my job cancel <id>...` abandonne un job en attente, afin que les jobs derrière lui dans sa clé d’ordre s’exécutent.
  Les jobs peuvent être réexécutés sans risque.
- **L’écran des serveurs distants** (Modération → Serveurs distants, `/moderation/instances`, exige `manage_domains`) : chaque serveur que ce serveur connaît, avec son logiciel et son état ;
  filtrez pour ne garder que ceux que les livraisons n’ont pas pu atteindre ou ceux dont les livraisons sont suspendues. « Reprendre les livraisons » marque de nouveau un serveur comme disponible. « Ouvrir un serveur » ouvre la page de n’importe quel serveur par son domaine, listé ou non.
- **Les journaux** : des lignes JSON sur l’erreur standard. Chaque requête HTTP se termine par une ligne dont le `msg` est `http request`, chaque exécution de job par une ligne dont le `msg` est `job`
  (`INFO` pour un succès, `WARN` pour une nouvelle tentative, `ERROR` pour un job définitivement en échec, avec `error`, `job_id` et `my.job.type`).
  Les lignes à l’intérieur d’une requête portent son `request_id`, que le client voit sous la forme `X-Request-Id`.
  - La ligne d’une exécution `federation.deliver` indique aussi où est allée la livraison et comment elle s’est terminée : `my.delivery.domain` (le domaine du serveur distant),
    `activity.type` (par exemple `Create`), `my.delivery.outcome` (`succeeded`, `retryable_failure`, `permanent_failure` ou `skipped`), et
    `http.response.status_code` (la réponse de la boîte de réception, absente lorsqu’elle n’en a pas donné ou que rien n’a été envoyé). `my.outcome` reste le résultat de l’exécution du job.
    La ligne ne nomme jamais l’expéditeur, l’activité ni l’URL de la boîte de réception.
    Cloud Logging : `jsonPayload.msg="job" AND jsonPayload."my.job.type"="federation.deliver" AND jsonPayload."my.delivery.domain"="remote.example"`
  - Docker Compose : `docker compose logs my | jq -c 'select(.msg == "job" and ."my.outcome" == "dead")'`
  - Cloud Logging : `jsonPayload.msg="job" AND jsonPayload."my.outcome"="dead"`
  - CloudWatch Logs Insights : ``filter msg = "job" and `my.outcome` = "dead"``
- **Les signalements d’erreurs** : les lignes `error report` et l’écran Erreurs (Administration → Erreurs, `/admin/errors`, exige `manage_errors`) ([Signalement des erreurs](error-reporting.md)).
- **Les traces**, lorsque `traces_exporter = otlp` : les lignes de journal portent `trace_id` ; ouvrez-le dans votre backend de traces pour voir où une requête lente a passé son temps.
- **Le mode maintenance** ([Maintenance](maintenance.md)) : répond à chaque requête par une page de maintenance et ne touche à aucun adaptateur. Utilisez-le pendant que vous réparez la base de données
  ou le magasin KV.

<!-- source: runbook e60e811fcff0 -->
## Runbook

<!-- source: myqueuebacklog e625ad2bb49f -->
### MyQueueBacklog

Des tâches (envois, notifications, e-mails, diffusion sur les fils) attendent un worker pendant plus de 5 minutes.

À vérifier :

- L’écran des tâches : quels types sont en file, et si beaucoup sont en nouvelle tentative. Un pic d’un seul type (`federation.deliver` après une publication avec beaucoup d’abonnés,
  activités de relais) se résorbe de lui-même ; vérifiez que l’âge diminue.
- Que les processus worker tournent (`role = all` ou `role = worker`) et que leurs journaux montrent des lignes `job`.
- `MyDBPoolSaturated` ou `MyAPILatencyHigh` en même temps : les workers attendent la base de données.

Correctif :

- Exécutez davantage de processus worker (`role = worker`), ou donnez plus de CPU à ceux qui existent.
- Si un type de tâche est lent, trouvez-le dans les lignes de journal `job` (`duration_seconds`) et cherchez les erreurs de ce type.

<!-- source: myqueuestalled b0794fc9efea -->
### MyQueueStalled

La plus ancienne tâche prête attend depuis plus de 30 minutes : rien n’est traité, ou presque rien. Une tâche qui attend une tâche antérieure de sa
clé d’ordre (une qui est relancée) n’est pas prête ; `my_queue_blocked` les compte.

À vérifier :

- Qu’au moins un processus tourne avec `role = all` ou `role = worker`, et qu’il n’est pas en boucle de plantage (`MyProcessRestarting`).
- Les journaux du worker pour des erreurs qui se répètent à chaque tâche (base de données, KV, un panic).
- `MyNotReady` : un worker qui ne peut pas atteindre la base de données ne peut pas prendre de tâches.
- `max by (my_job_type) (my_queue_oldest_ready_age_seconds)` : si un type attend et pas les autres, vérifiez qu’un worker l’exécute ([Répartir les workers par type de tâche](running.md#splitting-workers-by-job-type)).

Correctif :

- Démarrez ou redémarrez les workers. Les tâches qu’un worker arrêté détenait retournent dans la file lorsque leur bail expire ; elles peuvent être réexécutées sans risque.
- Si la base de données est la cause, suivez [MyNotReady](#mynotready).

<!-- source: mydeadjobsincreasing b8e928621ac7 -->
### MyDeadJobsIncreasing

Plus de 10 tâches par heure échouent définitivement : elles ont épuisé leurs tentatives, ou la tâche a refusé de s’exécuter de nouveau.

À vérifier :

- L’écran des tâches, filtré sur En échec : les types et la dernière erreur. Les tentatives d’une tâche montrent chaque erreur en chemin.
- Les mêmes erreurs dans les lignes de journal `job` avec `my.outcome` = `dead`.

Correctif :

- Une erreur de configuration (e-mail, blob, import de facturation, destination d’un webhook) : corrigez-la, puis relancez les tâches depuis l’écran des tâches (« Relancer ») ou avec `my job retry <id>...`.
- Les envois vers des serveurs disparus échouent définitivement après environ 4 jours de tentatives ; c’est attendu et ne demande rien.
- Les tâches en échec que personne ne relance sont supprimées après `dead_job_retention` (30 jours par défaut). Supprimez celles que vous ne relancerez pas avec `my job delete`.
- Une erreur qui ressemble à un bug : signalez-la avec le type de tâche et l’erreur (elle ne contient aucune donnée personnelle).

<!-- source: mymetricssnapshotstale c74fe15e6934 -->
### MyMetricsSnapshotStale

Les jauges de la file et du stockage proviennent d’un instantané unique que les processus partagent par le magasin KV. Il est ancien : les alertes de la file et du stockage
voient donc d’anciennes valeurs et peuvent rester silencieuses.

À vérifier :

- Les journaux pour des erreurs concernant l’instantané des métriques ou le magasin KV.
- `MyAdapterErrors` pour `kv.valkey` ou `kv.db`, et la santé de la base de données.

Correctif :

- Réparez le magasin KV ou la connexion à la base de données. L’instantané est recalculé à la prochaine collecte ; la tâche périodique d’instantané s’exécute aussi toutes les 15 minutes.

<!-- source: mydeliveryfailureshigh 709985dfbf2b -->
### MyDeliveryFailuresHigh

Plus de la moitié des tentatives d’envoi vers d’autres serveurs échouent. Certains échecs sont normaux : des serveurs disparaissent, et le serveur continue de les réessayer pendant environ 4 jours.

À vérifier :

- L’écran des serveurs distants : si les échecs se concentrent sur quelques serveurs (ils sont arrêtés ; rien à faire) ou sont répartis sur beaucoup (soupçonnez ce serveur).
- `http_client_request_duration_seconds_count` par `error_type` : délais dépassés, erreurs DNS ou `forbidden_destination` (la protection SSRF a refusé la destination).

Correctif :

- Échecs sur quelques serveurs : aucun. Après des échecs sur 7 jours différents, les envois vers ce serveur sont suspendus, et le serveur est sondé chaque jour pour les reprendre.
- Échecs partout : suivez [MyDeliveryAllFailing](#mydeliveryallfailing).

<!-- source: mydeliveryallfailing c81fcf407cb9 -->
### MyDeliveryAllFailing

Presque chaque envoi échoue. C’est presque toujours du côté de ce serveur.

À vérifier :

- Depuis l’hôte ou le conteneur du serveur, que le HTTPS sortant fonctionne (DNS, pare-feu sortant, NAT, un proxy).
- Les lignes de journal `job` de `federation.deliver` pour l’erreur : erreurs TLS, délais dépassés ou `401` de nombreux serveurs (ils ne peuvent pas vérifier la signature de ce serveur).
- Après un changement de domaine ou de clé : `host` doit rester le même une fois que le serveur s’est fédéré, et la KEK doit être celle avec laquelle les clés ont été scellées
  ([gestion de la KEK](key-management.md)).

Correctif :

- Réparez le réseau sortant. Les tentatives échouées sont réessayées avec un backoff (1 minute, 5 minutes, 30 minutes, 2 heures, etc.) : les envois se rattrapent donc d’eux-mêmes.
- Si des envois ont épuisé leurs tentatives, relancez les tâches `federation.deliver` en échec depuis l’écran des tâches.
- Si des serveurs distants ont été suspendus pendant la panne, ils reprennent au prochain envoi réussi, à la prochaine requête signée ou au sondage quotidien ; vous pouvez aussi appuyer sur
  « Reprendre les envois » dans l’écran des serveurs distants.

<!-- source: myremoteserverspaused 0f1e420b43eb -->
### MyRemoteServersPaused

Les livraisons vers 5 serveurs ou plus ont été suspendues au cours du dernier jour. Un serveur est suspendu après que les livraisons vers lui ont échoué sur 7 jours différents : quelques suspensions par semaine
sont donc normales, car des serveurs ferment. Beaucoup à la fois signifient que beaucoup de serveurs ont échoué pendant des jours en même temps. `my_federation_instances` avec
`my_federation_instance_state` = `available` compte les serveurs vers lesquels on livre encore mais qui ont échoué un jour ou l’autre ; un saut à cet endroit précède les suspensions.

La métrique n’a pas d’étiquette par serveur (les étiquettes ne portent jamais un domaine distant). À vérifier :

- L’écran des serveurs distants : le filtre « Indisponibles » liste les serveurs suspendus ; la page de chaque serveur indique depuis quand. S’ils ont quelque chose en commun (un hébergeur, un logiciel)
  ou s’ils sont dispersés.
- `MyDeliveryFailuresHigh` et `MyDeliveryAllFailing` sur la dernière semaine : un problème de réseau de ce côté qui a duré des jours suspend beaucoup de serveurs.

Correctif :

- Serveurs disparus : rien. Les serveurs suspendus sont sondés chaque jour et reprennent d’eux-mêmes lorsqu’ils répondent.
- Après un problème de ce côté : réparez-le, puis appuyez sur « Reprendre les livraisons » pour les serveurs qui vous importent, ou attendez le sondage quotidien.
- Un serveur dont l’opérateur signale qu’il bloque celui-ci : rien de ce côté ne peut aider. Pour cesser volontairement de se fédérer avec un serveur, utilisez une mesure sur le domaine
  (Modération → Mesures sur les domaines).

<!-- source: myinboxrejectionshigh ee5a244ccf12 -->
### MyInboxRejectionsHigh

Plus d’un quart des activités que d’autres serveurs envoient en POST aux boîtes de réception sont refusées.

À vérifier :

- `my_inbox_activities_total{my_outcome="rejected"}` par `my_inbox_rejection` : `signature` (suivez [MyInboxSignatureFailures](#myinboxsignaturefailures)),
  `suspended` (un domaine suspendu qui continue de réessayer), `federation_off` (la fédération est désactivée), `rate_limited` (une IP cliente ou un serveur au-delà de la
  limite de débit) ou `invalid` (des activités sans `id`, `type`, `actor` ou `object` valide).
- Les lignes de journal `http request` des routes de la boîte de réception (`my.surface` = `activitypub`) portent la même répartition par `http.response.status_code`
  (`401`, `403`, `429`, `400`) et l’adresse du client, lorsque vous avez besoin de savoir d’où viennent les requêtes.

Correctif :

- Les refus d’un domaine suspendu, ou avec la fédération désactivée, ne demandent rien : ils sont refusés comme prévu.
- Requêtes limitées en débit venant d’un seul serveur : un spammeur ou un pic ; suspendez le domaine si cela continue.
- Activités invalides venant d’un seul serveur : le logiciel de ce serveur envoie quelque chose que ce serveur ne lit pas ; signalez-le avec le logiciel et la version du serveur.

<!-- source: myinboxsignaturefailures 0314fb1b1e66 -->
### MyInboxSignatureFailures

Plus de 10 % des activités que d’autres serveurs envoient en POST aux boîtes de réception sont refusées parce que leur signature ou leur preuve d’intégrité est absente ou ne se vérifie pas,
ou parce que la clé de l’expéditeur n’a pas pu être récupérée.

À vérifier :

- L’horloge du serveur : les signatures sont refusées en dehors d’une fenêtre de temps. Vérifiez NTP sur l’hôte ou le runtime de conteneurs.
- La récupération des clés des expéditeurs : `MyDeliveryAllFailing` et `http_client_request_duration_seconds_count{my_http_purpose="json"}` par `error_type`
  (le réseau sortant, le DNS, la protection SSRF).
- Si les refus viennent de nombreux serveurs ou d’un seul (les lignes `http request` avec le statut `401`) : un serveur qui a changé ses clés, ou qui signe
  d’une façon que ce serveur n’accepte pas, n’affecte que ce serveur.
- La raison : `my.inbox.rejection.reason` sur les mêmes lignes. `signature does not meet the policy` évoque une horloge ou la façon de signer de l’expéditeur,
  `public key unavailable` la récupération de la clé, et `public key not found` est souvent un compte supprimé.

Correctif :

- Corrigez l’horloge ou le réseau sortant. Les autres serveurs réessaient leurs envois : rien n’est donc perdu si c’est corrigé en un jour environ.
- Un seul serveur en échec : signalez-le à l’opérateur de ce serveur, ou à ce projet avec le logiciel et la version du serveur.

<!-- source: myinboxerrors e3cf874c925e -->
### MyInboxErrors

La boîte de réception répond `500` à plus de 5 % des activités. Les expéditeurs réessaient, mais les activités arrivent en retard.

**Vérifiez** les lignes de journal `http request` et d’erreur des routes de la boîte de réception pour l’erreur, et la santé de la base de données (`MyNotReady`, `MyDBPoolWaiting`).

**Corrigez** la base de données ou signalez l’erreur comme un bug. Rien n’est à rejouer : les expéditeurs réessaient.

<!-- source: myerrorreportsincreasing deed4980cc8c -->
### MyErrorReportsIncreasing

Le serveur signale des erreurs (panics, erreurs derrière les 5xx, tâches en échec) à plus de trois fois son rythme habituel.

À vérifier :

- Les lignes `error report` de la dernière heure, regroupées par `my.error.fingerprint` : les plus fréquentes, leur `my.error.where` et la ligne d’en-tête de `message`.
  Sur Cloud Run, Google Cloud Error Reporting montre les mêmes groupes.
- Si une version, un changement de configuration ou une dépendance défaillante (`MyNotReady`, `MyAdapterErrors`) a commencé en même temps.
- Les lignes de requête ou de tâche avec le même `request_id` ou `job_id`.

Correctif :

- Une dépendance défaillante ou une erreur de configuration : corrigez-la ; les tâches en échec peuvent ensuite être relancées depuis l’écran des tâches.
- Une mauvaise version : revenez à l’image précédente.
- Un bug : signalez-le avec l’en-tête et la pile de la ligne. Les deux sont expurgés des données personnelles.

<!-- source: myhttperrorshigh dd55e9ba0dfd -->
### MyHTTPErrorsHigh

Plus de 5 % de toutes les requêtes répondent 5xx. Les utilisateurs voient des erreurs.

À vérifier :

- Si vous êtes en mode maintenance (`503` attendu ; mettez l’alerte en sourdine la prochaine fois).
- `MyNotReady` (la base de données), `MyAdapterErrors` (KV, blob, flux) et une version récente.
- Les lignes `http request` avec `http.response.status_code` ≥ 500 par `http.route`, et les lignes d’erreur avec le même `request_id`.

Correctif :

- Réparez la dépendance défaillante. Si la base de données demande une intervention, passez en mode maintenance pour que les utilisateurs voient une page claire plutôt que des erreurs.
- Une mauvaise version : revenez à l’image précédente.
- Informez les utilisateurs ([Informer les utilisateurs d’un incident](#telling-users-about-an-incident)) si cela dure.

<!-- source: myhttperrorselevated 34d53d12ea4d -->
### MyHTTPErrorsElevated

Plus de 1 % des requêtes répondent 5xx sur une demi-heure. Généralement une route ou un adaptateur.

**Vérifiez** les lignes `http request` avec un 5xx par `http.route`, et les lignes d’erreur de ces requêtes. **Corrigez** la dépendance, ou signalez l’erreur comme un bug.

<!-- source: myapilatencyhigh 1cc8ac050f90 -->
### MyAPILatencyHigh

Le 95e centile de l’API cliente dépasse 300 ms (l’objectif pour une page de fil d’accueil de 20 publications, à chaud). Les flux sont leur propre surface, `streaming`, et n’y sont pas inclus.
Le proxy de médias, qui attend d’autres serveurs, n’y est pas inclus non plus : aucune alerte ne se déclenche lorsque les images sont lentes. Son 95e centile est
`histogram_quantile(0.95, sum by (le) (rate(http_server_request_duration_seconds_bucket{http_route="/media/proxy/{media_id}/{variant}"}[10m])))`.

À vérifier :

- `http_server_request_duration_seconds` par `http_route` : une route lente, ou toutes.
- La base de données : `MyDBPoolWaiting`, le CPU de la base de données et son journal des requêtes lentes, la distance réseau entre le serveur et la base de données.
- Le processus : la limitation du CPU, `MyMemoryNearLimit` (un GC sous pression mémoire), `go_schedule_duration_seconds` (des goroutines qui attendent un CPU).
- Les traces des requêtes lentes, si elles sont activées.

Correctif :

- Donnez plus de ressources à la base de données ou au serveur, ou rapprochez-les.
- Les démarrages à froid après une descente à zéro augmentent le centile sur un serveur calme ; c’est attendu.

<!-- source: mytargetdown e0308f141452 -->
### MyTargetDown

Prometheus ne peut pas collecter un processus.

À vérifier :

- Que le processus tourne : `docker compose ps`, `kubectl get pods` ou la console de la plateforme. Ses dernières lignes de journal disent pourquoi il s’est arrêté.
- S’il est en mode maintenance (aucune métrique n’est servie ; attendu).
- Que `metrics_exporter = prometheus` et que `metrics_listen` est joignable depuis Prometheus.

Correctif :

- Redémarrez le processus. S’il ne démarre pas, le journal dit pourquoi : une erreur de configuration (`my config check` l’indique), la base de données injoignable, un schéma non appliqué.

<!-- source: mynotready 1092418fbba2 -->
### MyNotReady

Le contrôle de disponibilité échoue : la base de données est injoignable, ou ses tables ne correspondent pas à cette version. Le répartiteur de charge cesse d’envoyer du trafic au processus,
et le point d’accès de santé externe signale `unavailable`.

À vérifier :

- Les lignes de journal du contrôle de disponibilité : une erreur de connexion (réseau, identifiants, base de données arrêtée ou à court de connexions), ou les tables manquantes.
- La page d’état et la console du fournisseur de base de données : est-elle en service, à court de stockage ou en maintenance ?
- Après une mise à niveau : le schéma a-t-il été appliqué avant le démarrage de la nouvelle version ([Initialiser la base de données](database.md)) ?

Correctif :

- Base de données arrêtée ou injoignable : rétablissez-la, ou basculez. Pendant votre intervention, le mode maintenance montre aux utilisateurs une page claire.
- Base de données à court de stockage : relevez la formule ou libérez de l’espace ([MyDatabaseStorageLarge](#mydatabasestoragelarge)).
- Schéma non appliqué : exécutez `my schema apply` de la même version, puis les processus deviennent prêts d’eux-mêmes.
- Données perdues ou corrompues : restaurez depuis votre sauvegarde, et gardez la KEK avec laquelle les clés de la sauvegarde ont été scellées ([gestion de la KEK](key-management.md)).

<!-- source: myprocessrestarting bd5fe2b3a64c -->
### MyProcessRestarting

Un processus a redémarré 3 fois en une heure.

À vérifier :

- Si c'est vous qui l'avez redémarré : une mise à niveau ou un changement de la configuration redémarre le service. Un redémarrage prévu journalise `shutting down` au niveau `INFO`, puis `starting` avec la nouvelle `version` ; un plantage ne journalise ni l'un ni l'autre avant. Mettez l'alerte en sourdine pendant ce travail, comme pour [le mode maintenance](#prometheus-and-alertmanager).
- La raison du redémarrage indiquée par la plateforme : `OOMKilled` (mémoire), une sonde de liveness en échec, ou le code de sortie.
- Les dernières lignes de journal avant chaque redémarrage, pour un panic ou une erreur de configuration fatale.

Correctif :

- Mémoire insuffisante : définissez `GOMEMLIMIT` à environ 90 % de la limite de mémoire du conteneur, ou donnez plus de mémoire au conteneur ([MyMemoryNearLimit](#mymemorynearlimit)).
- Un panic : signalez-le avec les lignes de journal qui l’entourent.
- Le journal dit que la base de données appartient à un autre `host` ou `account_domain` : définissez dans la configuration les valeurs enregistrées, ou faites pointer `database_url` vers la bonne base de données. Ces valeurs ne peuvent pas changer ([Paramètres impossibles à modifier ensuite](production-checklist.md#settings-you-cannot-change-later)).

<!-- source: mymemorynearlimit e131a182d9bd -->
### MyMemoryNearLimit

Le runtime Go utilise plus de 90 % de `GOMEMLIMIT`. Près de la limite, le ramasse-miettes s’exécute beaucoup plus souvent, ce qui coûte du CPU et de la latence,
et au-delà, la plateforme peut tuer le processus. Cette alerte nécessite `GOMEMLIMIT` : tant que la requête `go_memory_limit_bytes` ne renvoie rien, la variable n’est pas définie et l’alerte ne se déclenche jamais.
Définissez-la, ou surveillez plutôt les métriques de mémoire du conteneur.

**Vérifiez** `http_server_active_requests` et les flux ouverts (`my_stream_connections`), et si la mémoire continue de croître alors que la charge est stable (une fuite).

**Corrigez** en augmentant la mémoire du conteneur et `GOMEMLIMIT` avec elle, ou en exécutant davantage de processus. Signalez une croissance régulière qui ne suit pas la charge.

<!-- source: mydbpoolsaturated a737e35a86f5 -->
### MyDBPoolSaturated

Plus de 90 % des connexions de base de données d’un processus sont utilisées. Les requêtes vont bientôt attendre une connexion (`MyDBPoolWaiting`).

**Vérifiez** si le trafic a augmenté ou si les requêtes sont devenues plus lentes (le journal des requêtes lentes de la base de données, `my_adapter_operation_duration_seconds`).

Correctif :

- Augmentez la taille du pool dans `database_url` (pour PostgreSQL, `pool_max_conns`), en gardant le total de tous les processus sous la limite de connexions de la base de données.
- Placez un pooler de connexions devant la base de données si beaucoup de processus la partagent.

<!-- source: mydbpoolwaiting 47555dce25fd -->
### MyDBPoolWaiting

Du travail attend en moyenne plus de 50 ms une connexion de base de données libre, ou a renoncé à attendre après [`database_acquire_timeout`](../reference/configuration.md#database_acquire_timeout) (les délais d’attente ne concernent que PostgreSQL) : les requêtes répondent `503`, et les tâches s’exécutent de nouveau plus tard.

**Vérifiez** que la base de données elle-même n’est pas à sa limite de connexions, et si `db_client_connection_count` pour `used` reste proche du maximum :

- Oui : le pool est trop petit, ou des requêtes le retiennent. Suivez [MyDBPoolSaturated](#mydbpoolsaturated).
- La valeur est basse et `MyDBPoolSaturated` ne se déclenche pas : beaucoup de travail démarre au même moment, et un `pool_max_conns` plus grand n’y met pas fin. Cherchez les instructions lentes dans le journal des requêtes lentes de la base de données, et réduisez [`worker_job_concurrency`](../reference/configuration.md#worker_job_concurrency) si les attentes suivent les tâches.

<!-- source: mydatabasestoragelarge 2dd93b626b08 -->
### MyDatabaseStorageLarge

La base de données occupe plus que prévu. `my_db_size_bytes` est la taille des tables et des index du schéma PostgreSQL de l’instance (les limites de stockage
des fournisseurs comptent toute la base de données) ou du fichier SQLite (son journal d’écriture anticipée exclu). C’est de la croissance, pas une panne. Fixez le seuil de la règle avec une marge sous la limite de stockage
de votre offre de base de données, ou du volume qui contient le fichier SQLite, qui doit aussi garder de la place pour le journal d’écriture anticipée et pour les sauvegardes.

Correctif :

- Augmentez l’offre ou le volume.
- Les publications distantes sont supprimées après le réglage d’instance `remote_status_retention_days` ; le diminuer ralentit la croissance.
- Les lignes supprimées libèrent de l’espace que les deux bases de données réutilisent, mais la taille baisse rarement : PostgreSQL conserve l’espace de ses tables, et SQLite conserve les pages
  libres dans le fichier jusqu’à un `VACUUM` (à exécuter avec `sqlite3` pendant que le serveur est arrêté).

<!-- source: myfiledescriptorsnearlimit 8a3112c11968 -->
### MyFileDescriptorsNearLimit

Le processus a ouvert plus de 80 % de sa limite de descripteurs de fichiers. Au-delà, les nouvelles connexions échouent.

**Corrigez** en relevant la limite (`ulimit -n`, le `nofile` du runtime de conteneurs), ou en exécutant davantage de processus. Vérifiez `my_stream_connections` et
`http_client_open_connections` pour savoir ce qui les retient.

<!-- source: myadaptererrors fcf1d91a0f01 -->
### MyAdapterErrors

Plus de 5 % des opérations d’un adaptateur échouent : `kv.valkey` (Valkey), `kv.db` (la table KV), `blob.fs` (le répertoire des médias),
`queue.db` (la table de la file) ou un `stream.<backend>` (les notifications entre processus).

**Vérifiez** les lignes d’erreur de cet adaptateur, et le service qui se trouve derrière : Valkey en service et joignable, le volume des médias monté, accessible en écriture et non plein.

**Corrigez** le service. Les opérations de tâches échouées sont réessayées ; les notifications de flux échouées ne retardent que les mises à jour en direct.

<!-- source: myadapterlatencyhigh e2018325538a -->
### MyAdapterLatencyHigh

Les opérations d’un adaptateur ont pris plus de temps que leur échelle ne le permet, en moyenne sur 10 minutes : 30 s pour un stockage de blobs (`blob.fs`, `blob.s3`,
`blob.gcs`), qui déplace des fichiers entiers, et 0,5 s pour les autres (`kv.valkey`, `kv.db`, `queue.db`, un `stream.<backend>`), qui répondent en
millisecondes. Sur un serveur calme, une seule opération au-dessus du seuil suffit. Elle ne compte que les opérations effectuées dans la fenêtre ; un simple redémarrage, après lequel une opération exécutée une fois par processus ne s’est pas encore relancée, ne la déclenche donc pas.

À vérifier :

- `my_adapter_operation_duration_seconds` de cet adaptateur par `my_operation` : une opération, ou toutes.
- Un stockage de blobs : le trafic sortant de l’hôte et [MyHostTCPRetransmissionsHigh](#myhosttcpretransmissionshigh) (une liaison montante encombrée), la
  page d’état du fournisseur ; avec `blob.fs`, l’attente d’E/S du disque.
- Valkey : son CPU et `SLOWLOG GET` ; les adaptateurs de base de données : [MyDBPoolWaiting](#mydbpoolwaiting) et le journal des requêtes lentes de la base de données.

Correctif :

- Le cache des médias distants écrit ses copies (`put`) après la réponse, si bien qu’aucune requête ne les attend, mais elles partagent la liaison montante avec
  les récupérations qu’attendent les requêtes et les jobs. Les `put` lents pendant un pic de trafic de fédération prennent fin avec le pic.
- Si la lenteur persiste : donnez plus de ressources au service derrière l’adaptateur, ou rapprochez-le du serveur.

<!-- source: myremotemediacacheoverlimit dea5d39a7027 -->
### MyRemoteMediaCacheOverLimit

Les copies de médias distants restent au-dessus de `remote_media_cache_max_bytes`. Le nettoyage horaire supprime normalement les copies expirées et les moins récemment utilisées.
Fixez le seuil de la règle à votre valeur de `remote_media_cache_max_bytes`.

**Vérifiez** l’écran des tâches et les journaux pour des échecs des tâches de nettoyage, et `MyAdapterErrors` pour le stockage de blobs.

**Corrigez** la cause des échecs, ou réduisez la taille du cache ou la politique de médias distants de l’instance.

<!-- source: mymediastoragelarge ff5e5906636c -->
### MyMediaStorageLarge

Les fichiers médias occupent plus que prévu. C’est de la croissance, non une panne. Fixez le seuil de la règle à ce que permettent votre formule de stockage ou votre budget.

**Corrigez** en relevant la formule ou le budget, ou en abaissant les limites de téléversement (`media_max_image_bytes`, `media_max_av_bytes`).

<!-- source: myemailfailing f7a0c64c5c60 -->
### MyEmailFailing

Des tâches d’e-mail ont définitivement échoué au cours de la dernière heure : vérification, réinitialisation du mot de passe, avis de mot de passe, notifications ou e-mails de fermeture.
Les utilisateurs qui attendent un e-mail de vérification ou de réinitialisation ne peuvent pas terminer.

**Vérifiez** l’écran des tâches filtré sur les types de tâches d’e-mail (ils se terminent par `_email`), et les dernières erreurs. [Envoi d’e-mails](email.md#look-at-send-failures)
liste les erreurs et leur signification.

Correctif :

- Hôte, port ou identifiants SMTP erronés, ou problème de compte ou de permission SES : corrigez-le, puis relancez les tâches en échec.
  Les e-mails de vérification et de réinitialisation plus anciens que la durée de vie de leur lien se terminent sans envoi lorsqu’ils sont réessayés : demandez donc à ces utilisateurs d’en demander un nouveau.
- Les adresses refusées définitivement sont supprimées ; rien à faire.

<!-- source: myemailretrying 40d3ed1a76f5 -->
### MyEmailRetrying

La plupart des envois d’e-mails échouent et attendent une nouvelle tentative : le serveur de messagerie est injoignable, refuse la connexion ou limite le débit. Les nouvelles tentatives durent environ 15 minutes pour
les e-mails transactionnels et environ 4 heures pour les notifications avant d’échouer définitivement. Suivez [MyEmailFailing](#myemailfailing) avant qu’elles n’échouent.

<!-- source: cost-and-budget 5a63bdd2754d -->
### Coût et budget

Le serveur n’alerte pas sur le coût. Définissez un budget avec des alertes chez le fournisseur, qui voit les charges en premier :

- AWS : un budget de coût AWS Budgets avec des alertes, par exemple à 80 % et 100 % du montant mensuel, filtré par le tag d’allocation des coûts de ce serveur.
- Google Cloud : un budget Cloud Billing pour le projet, avec des seuils d’alerte à 50 %, 90 % et 100 %. Les notifications du même budget peuvent alimenter
  l’import des coûts ([Importer les charges d’utilisation du cloud](billing-import.md)).

Les charges importées et l’estimation du mois en cours apparaissent dans Administration → Coûts → Imports de facturation. Les imports échoués y sont consignés et réessayés par l’import quotidien suivant ;
[`MyBillingImportFailing`](#mybillingimportfailing) vous prévient avant que les chiffres du mois ne deviennent périmés.

<!-- source: mybillingimportfailing fc199aaa760f -->
### MyBillingImportFailing

Le dernier import des frais d’utilisation d’une source de facturation a échoué, et aucun import ultérieur n’a réussi depuis 6 heures. Les imports s’exécutent une fois par jour ; la limitation de débit et
l’indisponibilité sont réessayées dans les heures qui suivent, et les autres échecs attendent l’import du lendemain, si bien que l’écran des coûts affiche des chiffres plus anciens jusque-là.

À vérifier :

- Administration → Coûts → Imports de facturation : le dernier import de la source et son erreur.
- `my_billing_imports_total{my_outcome="failed"}` par `error_type`, ou la ligne de journal `WARN` dont le `msg` est `billing import failed`, avec la `source` et le
  `error_kind`. [Importer les frais d’utilisation du cloud](billing-import.md) liste les types et la façon de corriger chacun.

Correction :

- Corrigez la cause (permissions, export de facturation, plafond de requêtes), puis appuyez sur « Importer maintenant » dans Administration → Coûts et revenus → Imports de facturation au lieu d’attendre le lendemain.

Sans Prometheus (Cloud Run avec `metrics_exporter = none`), créez plutôt une alerte basée sur les journaux pour la ligne `billing import failed`.

<!-- source: mytlscertificateexpiring 04321a12c086 -->
### MyTLSCertificateExpiring

Un processus sert un certificat qui expire dans les 7 jours. Avec `tls = acme`, le serveur renouvelle un certificat lorsqu’il reste environ un tiers de sa
durée de vie, des semaines avant son expiration ; cela signifie donc que les renouvellements échouent depuis longtemps, ou que le processus n’a pas chargé le certificat
renouvelé. Avec `tls = files`, cela signifie que rien n’a renouvelé les fichiers.

À vérifier :

- L’étiquette `instance` : lorsque d’autres processus servent un certificat plus récent pour le même hôte, seul ce processus a gardé l’ancien.
- `my tls status` : le certificat actuel de l’hôte, la date de son renouvellement et les dernières commandes avec leurs erreurs.
- Les lignes de journal `the TLS certificate could not be obtained` avec la raison.

Correction :

- Corrigez la cause des commandes en échec (voir [MyTLSOrdersFailing](#mytlsordersfailing)), puis exécutez `my tls renew -host <host>` pour commander aussitôt
  au lieu d’attendre la prochaine commande.
- Un processus qui conserve un ancien certificat alors que la base de données en contient un plus récent le charge en 5 minutes ; redémarrez-le s’il ne le fait pas.
- Avec `tls = files`, renouvelez les fichiers avec l’outil qui les écrit (certbot) ; le serveur les charge en une minute.

<!-- source: mytlsordersfailing a344584cde47 -->
### MyTLSOrdersFailing

Les 3 dernières commandes de certificat d’un hôte, ou davantage, n’en ont obtenu aucun. Après le troisième échec, le serveur attend 100 minutes, puis un jour,
entre les commandes, afin de rester dans les limites de l’autorité de certification. Le certificat actuel reste en service entre-temps.

À vérifier :

- `my tls status` : les échecs et l’erreur de chaque commande. Une erreur `rejectedIdentifier`, `dns`, `connection` ou `unauthorized` signifie que l’
  autorité de certification n’a pas pu joindre le serveur sous son nom ; `rateLimited` signifie que ses limites ont été atteintes.
- Que `host` se résout vers le serveur, et que les ports 443 et 80 sont accessibles depuis Internet.

Correction :

- Corrigez la cause, puis exécutez `my tls renew -host <host>` : il commande aussitôt, sans attendre.

<!-- source: myhostexporterdown 67087535d498 -->
### MyHostExporterDown

Prometheus ne peut pas collecter le node exporter : les alertes de l’hôte ci-dessous ne peuvent donc pas se déclencher.

**Vérifiez** `systemctl status prometheus-node-exporter` et son journal (`journalctl -u prometheus-node-exporter`).

**Corrigez** en le redémarrant (`sudo systemctl restart prometheus-node-exporter`), ou en exécutant de nouveau le playbook.

<!-- source: myhostdiskalmostfull 2de7c1e5c168 -->
### MyHostDiskAlmostFull

Un système de fichiers de l’hôte a moins de 10 % d’espace libre. Quand le disque est plein, PostgreSQL ou SQLite cesse d’écrire et
le serveur tombe en panne.

À vérifier :

- `sudo du -xh --max-depth=2 <mountpoint> | sort -h | tail` : ce qui occupe l’espace.
- La base de données (`my_db_size_bytes`), les médias sous le répertoire de données, les journaux (`journalctl --disk-usage`) et les
  archives que les mises à niveau laissent dans le répertoire de sauvegarde (`/var/backups/my` avec le playbook Ansible, qui conserve par défaut
  celles des 3 dernières mises à niveau).

Correction :

- Supprimez les anciennes archives de mise à niveau et les dumps dont vous n’avez plus besoin, et réduisez le journal (`sudo journalctl --vacuum-size=500M`).
- Raccourcissez la rétention des médias distants ([MyRemoteMediaCacheOverLimit](#myremotemediacacheoverlimit)), ou agrandissez le disque.

<!-- source: myhostdiskfillingup fe9bd5c6744e -->
### MyHostDiskFillingUp

Au rythme des 6 dernières heures, un système de fichiers est plein d’ici un jour. Suivez [MyHostDiskAlmostFull](#myhostdiskalmostfull) avant qu’elle ne se déclenche.

<!-- source: myhostmemorylow f3e5eec75f45 -->
### MyHostMemoryLow

Moins de 10 % de la mémoire de l’hôte est disponible. Plus loin, le noyau tue un processus, souvent le plus gros : PostgreSQL, Valkey ou le serveur.

**Vérifiez** avec `top` ou `ps aux --sort=-rss | head` quel processus retient la mémoire, et s’il continue de grossir alors que la charge est stable.

**Corrigez** en donnant plus de mémoire à l’hôte, en définissant `maxmemory` pour Valkey ([MyValkeyMemoryNearMax](#myvalkeymemorynearmax)), ou en abaissant
`shared_buffers` et `work_mem` de PostgreSQL. Signalez un processus du serveur qui ne cesse de grossir.

<!-- source: myhostoomkill 38d8f10af26e -->
### MyHostOOMKill

Le noyau a tué un processus parce que l’hôte manquait de mémoire. Sur un hôte sans swap, un pic de mémoire y arrive en quelques secondes, avant que
`MyHostMemoryLow` ait duré 15 minutes. systemd redémarre les services tués ; l’alerte disparaît 15 minutes après.

**Vérifiez** avec `sudo journalctl -k -g 'Killed process'` quel processus le noyau a tué et combien de mémoire il retenait. `systemctl --failed`
montre un service qui n’est pas revenu.

**Corrigez** comme pour [MyHostMemoryLow](#myhostmemorylow). Un fichier de swap fait qu’un pic ralentit l’hôte au lieu de tuer un processus.

<!-- source: myhostsystemdunitfailed 7c4e1bc558ec -->
### MyHostSystemdUnitFailed

Une unité systemd est à l’état failed : elle a planté et ne redémarre plus, ou un service oneshot, comme le job d’un timer, a échoué.

**Vérifiez** avec `systemctl --failed` et `journalctl -u <unit>`.

**Corrigez** la cause indiquée dans le journal, puis `sudo systemctl restart <unit>`, ou `sudo systemctl reset-failed <unit>` pour une unité dont vous n’avez plus besoin.

<!-- source: myhosttcpretransmissionshigh 170d6a63af0f -->
### MyHostTCPRetransmissionsHigh

L’hôte a renvoyé plus de 15 % de ses segments TCP sur 10 minutes ; une journée normale reste autour de 2 %. Des segments se perdent en route : la
liaison montante est saturée, ou un réseau sur le chemin les rejette. Les récupérations de contenu distant, les livraisons et les écritures de blobs ralentissent ou expirent.
Aucune norme publiée ne donne de seuil : 15 % représente environ dix fois une journée normale, dont les pics brefs le dépassent pendant une ou deux minutes.

À vérifier :

- Le trafic de l’hôte (`node_network_transmit_bytes_total`, `node_network_receive_bytes_total`) par rapport à la bande passante de votre offre.
- Ce qui tournait au même moment : les jobs de fédération dans la file (un pic de nouveaux serveurs distants, un relais), les récupérations sortantes
  (`http_client_request_duration_seconds_count` par `error_type`) et les écritures de blobs ([MyAdapterLatencyHigh](#myadapterlatencyhigh)).
- `ss -ti` : les retransmissions de chaque connexion, pour voir si elles vont vers un même pair.

Correctif :

- Un pic qui s’arrête de lui-même ne demande rien. Un pic qui se répète demande plus de bande passante, ou moins de jobs à la fois
  ([`worker_job_concurrency`](../reference/configuration.md#worker_job_concurrency)).
- Les pertes vers un même pair se situent sur son réseau ou sur le chemin qui y mène, pas sur cet hôte.

<!-- source: mypostgresexporterdown 192c5740c3d6 -->
### MyPostgresExporterDown

Prometheus ne peut pas collecter l’exporter PostgreSQL, ou l’exporter ne peut pas joindre PostgreSQL (`pg_up` vaut 0). Les alertes PostgreSQL ci-dessous ne peuvent
pas se déclencher entre-temps.

À vérifier :

- `systemctl status postgresql postgres-exporter` et `journalctl -u postgres-exporter` : PostgreSQL hors service, ou une connexion refusée.
- Quand PostgreSQL est hors service, le serveur n’est pas prêt non plus ([MyNotReady](#mynotready)).

Correction :

- Redémarrez ce qui s’est arrêté. Si le journal indique que le rôle `prometheus` ne peut pas se connecter, exécutez de nouveau le playbook, qui le crée.

<!-- source: mypostgresconnectionshigh 9142411fd2b0 -->
### MyPostgresConnectionsHigh

Plus de 80 % des `max_connections` de PostgreSQL sont utilisées. À la limite, les nouvelles connexions échouent, et avec elles les requêtes et les jobs du serveur.

**Vérifiez** avec `SELECT usename, application_name, state, count(*) FROM pg_stat_activity GROUP BY 1, 2, 3 ORDER BY 4 DESC;` en tant que `postgres` :
quels processus retiennent les connexions, et combien sont inactives.

**Corrigez** en abaissant `pool_max_conns` dans `database_url` pour que l’ensemble des processus reste sous la limite
([MyDBPoolSaturated](#mydbpoolsaturated)), ou en relevant `max_connections` et en redémarrant PostgreSQL.

<!-- source: mypostgresdeadlocks ff778cbfa613 -->
### MyPostgresDeadlocks

PostgreSQL a détecté plus de 5 interblocages (deadlocks) en une heure. Il annule une transaction de chacun : une requête répond donc par une erreur, ou un job s’exécute de nouveau plus tard.

**Vérifiez** le journal de PostgreSQL (`/var/log/postgresql/` sur Debian et Ubuntu) : chaque interblocage liste les instructions impliquées.

**Corrigez** en signalant les instructions avec la version du serveur. Les interblocages occasionnels sous charge sont réessayés et n’exigent aucune action.

<!-- source: mypostgreslongtransaction ece7398d6c64 -->
### MyPostgresLongTransaction

Une transaction est ouverte depuis plus d’une heure. Elle retient l’autovacuum, si bien que les tables gonflent, et elle peut détenir des verrous que d’autres attendent.

**Vérifiez** avec `SELECT pid, usename, application_name, state, now() - xact_start AS age, query FROM pg_stat_activity ORDER BY xact_start LIMIT 5;` en tant que `postgres`.

**Corrigez** en terminant une session dont vous n’avez pas besoin avec `SELECT pg_terminate_backend(<pid>);`. Un long `pg_dump` de la sauvegarde d’une mise à niveau se termine tout seul.
Signalez une requête du serveur qui reste ouverte.

<!-- source: myvalkeyexporterdown 8b68f1df57c3 -->
### MyValkeyExporterDown

Prometheus ne peut pas collecter l’exporter Valkey, ou l’exporter ne peut pas joindre Valkey (`redis_up` vaut 0). Les alertes Valkey ci-dessous ne peuvent pas se déclencher entre-temps.

**Vérifiez** `systemctl status valkey-server prometheus-redis-exporter` et `journalctl -u prometheus-redis-exporter`. Quand Valkey est hors service, les opérations KV du serveur
échouent aussi ([MyAdapterErrors](#myadaptererrors)).

**Corrigez** en redémarrant ce qui s’est arrêté. Si l’accès au socket est refusé à l’exporter, exécutez de nouveau le playbook, qui ajoute l’utilisateur `prometheus` au groupe `valkey`.

<!-- source: myvalkeymemorynearmax fa8c65f31b70 -->
### MyValkeyMemoryNearMax

Valkey utilise plus de 90 % de son `maxmemory`. À la limite, il évince des clés ou refuse les écritures, selon sa `maxmemory-policy`. Cette alerte
exige `maxmemory`, que Valkey laisse non défini par défaut ; sans lui, surveillez la mémoire de l’hôte ([MyHostMemoryLow](#myhostmemorylow)).

**Vérifiez** le tableau de bord **Valkey** : si la mémoire suit le trafic ou continue de croître, et le nombre de clés.

**Corrigez** en relevant `maxmemory` dans `/etc/valkey/valkey.conf` dans la limite de la mémoire de l’hôte, puis en redémarrant Valkey ;
avec le rôle Ansible, relevez `my_valkey_maxmemory` ([Valkey et Meilisearch](deploy-ansible.md#valkey-and-meilisearch)).

<!-- source: myvalkeyevicting ca029276acea -->
### MyValkeyEvicting

Valkey supprime des clés pour rester sous `maxmemory`. Le serveur y garde ses limites de débit et la mémoire des récupérations échouées : une clé
évincée oublie donc trop tôt une limite ou un échec. Suivez [MyValkeyMemoryNearMax](#myvalkeymemorynearmax).

<!-- source: myvalkeyrejectingconnections a1a306cf7209 -->
### MyValkeyRejectingConnections

Valkey a refusé des connexions à `maxclients`, si bien que les opérations KV et de flux du serveur ont échoué.

**Vérifiez** avec `sudo valkey-cli -s /run/valkey/valkey-server.sock info clients`, et combien de processus du serveur tournent.

**Corrigez** en relevant `maxclients` dans `/etc/valkey/valkey.conf` et en redémarrant Valkey, ou en trouvant le processus qui laisse fuir des connexions.

<!-- source: telling-users-about-an-incident e8cb0ca13fe8 -->
## Informer les utilisateurs d’un incident

1. **Accusez réception** de l’alerte pour que les autres personnes d’astreinte sachent que quelqu’un s’en occupe.
2. **Publiez sur la page d’état** (`status_page_url`, voir [Surveiller le serveur de l’extérieur](monitoring.md#a-status-page)) dès que des utilisateurs sont affectés :
   ce qui est en panne, depuis quand, et quand vous publierez de nouveau. La page d’état reste accessible lorsque ce serveur ne l’est pas, et le client web y renvoie.
3. **Publiez une annonce** si les utilisateurs peuvent encore atteindre le serveur (dégradé, non arrêté) : Administration → Annonces, rédigez le texte et publiez-le.
   Les annonces s’affichent au-dessus du fil d’accueil de chacun. Utilisez plutôt le mode maintenance avec un `maintenance_message` si le serveur doit s’arrêter.
4. **Mettez à jour** les deux à l’heure promise, même si rien n’a changé.
5. **Clôturez** : marquez l’incident comme résolu sur la page d’état, retirez l’annonce (ou publiez un court suivi), et notez ce qui s’est passé
   et ce que vous avez changé pendant que c’est frais.
