<!-- source: alerts-and-runbook 2c201450ab32 -->
# Alertas y guía de actuación

Sobre qué deberían avisarte las métricas del propio servidor, qué urgencia tiene cada alerta y qué comprobar
y hacer cuando salta una. La vigilancia del servidor desde fuera (monitores de disponibilidad y una página de estado) está en [Vigilar el servidor desde fuera](monitoring.md);
configúrala también, porque un servidor caído no envía ninguna métrica.

<!-- source: getting-the-metrics 58d8055fe44d -->
## Obtener las métricas

El servidor exporta sus métricas cuando `metrics_exporter` está definido ([referencia de configuración](../reference/configuration.md#metrics_exporter));
la [guía de ejecución](running.md) enumera todas las métricas y sus etiquetas. Las alertas siguientes están escritas para Prometheus, y los nombres son
los que ve Prometheus: los puntos se convierten en guiones bajos y se añaden los sufijos de unidad y de contador
(`my.queue.oldest_ready_age` es `my_queue_oldest_ready_age_seconds`, `my.delivery.attempts` es `my_delivery_attempts_total`).

| Destino | Configuración | Alertas |
| --- | --- | --- |
| Autoalojado (Docker Compose, Kubernetes, una VM) | `metrics_exporter = prometheus` | Prometheus consulta `GET /metrics` en `metrics_listen`, Alertmanager enruta las alertas. Las reglas de abajo funcionan tal cual |
| Cualquier destino con un OpenTelemetry Collector | `metrics_exporter = otlp` | El Collector reenvía al backend que elijas. Un backend compatible con Prometheus que añada los sufijos de unidad y de tipo (como hace por defecto el receptor OTLP del propio Prometheus) ve los mismos nombres |
| Google Cloud (Cloud Run) | `metrics_exporter = none` | Políticas de alertas de Cloud Monitoring sobre una comprobación de disponibilidad, las métricas de la plataforma y métricas basadas en registros (consulta [Cloud Run](#google-cloud-cloud-run)) |
| AWS (ECS) | `metrics_exporter = emf` | Alarmas de CloudWatch sobre las métricas que extrae CloudWatch Logs (consulta [AWS ECS](#aws-ecs)) |

<!-- source: prometheus-and-alertmanager 3f4a8e325bc3 -->
### Prometheus y Alertmanager

Las reglas están en [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml). Copia el archivo junto a tu
`prometheus.yml` y cárgalo:

```yaml
rule_files:
  - alerts.yml

scrape_configs:
  - job_name: my          # the rules expect this job name
    static_configs:
      - targets: ["my:9464"]
```

- `metrics_listen` vale por defecto `127.0.0.1:9464`, al que solo llega un Prometheus que esté en el mismo host. En Docker Compose o Kubernetes, define
  `MY_METRICS_LISTEN=0.0.0.0:9464` y mantén el puerto en la red privada: el listener no tiene autenticación.
- Consulta todos los procesos (cada proceso `role = web` y `role = worker` tiene su propio listener). Los indicadores de la cola, los archivos multimedia, el tamaño de la base de datos,
  los servidores remotos, la importación de facturación y la instantánea llevan el mismo valor para toda la instancia en cada proceso, así que las reglas toman su máximo.
- Cada regla tiene una etiqueta `severity`: **`page`** necesita a alguien ahora (hay usuarios afectados o los habrá pronto), **`ticket`** puede esperar al horario laboral.
  Enrútalas a receptores distintos en Alertmanager; el `my_alertmanager` del playbook de Ansible lo hace
  ([Monitorización](deploy-ansible.md#monitoring)). El `runbook_url` de cada regla apunta a su sección de abajo.
- Los umbrales son puntos de partida para un servidor pequeño. Observa los valores durante una semana y ajusta los umbrales y las duraciones `for` a tu tráfico.
  `MyRemoteMediaCacheOverLimit`, `MyMediaStorageLarge` y `MyDatabaseStorageLarge` llevan tamaños que debes ajustar a tus propios límites.
- Durante el modo de mantenimiento el servidor no sirve métricas y responde `503`, así que saltan `MyTargetDown` y las alertas de HTTP.
  Silencia las alertas en Alertmanager durante la ventana antes de empezar ([Mantenimiento](maintenance.md#steps)).

Las reglas del host, de PostgreSQL y de Valkey están en `node-alerts.yml`, `postgres-alerts.yml` y `valkey-alerts.yml`, junto a ese archivo,
para el node exporter, `postgres_exporter` y `redis_exporter`, que se consultan bajo los jobs `node`, `postgres` y `valkey`. El playbook de Ansible
instala estos exporters como opciones ([Monitorización](deploy-ansible.md#monitoring)).

Después de cambiar las reglas, comprueba los archivos y ejecuta sus pruebas unitarias (`*.test.yml`) con `promtool`, que viene con Prometheus:

```sh
cd deploy/monitoring/prometheus
promtool check rules alerts.yml node-alerts.yml postgres-alerts.yml valkey-alerts.yml
promtool test rules alerts.test.yml node-alerts.test.yml postgres-alerts.test.yml valkey-alerts.test.yml
```

<!-- source: grafana-dashboard 0f330435806c -->
### Panel de Grafana

[`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json) es un panel de Grafana de las mismas métricas de Prometheus:
la tasa de solicitudes, los códigos de estado y la latencia; las ejecuciones de trabajos, el tiempo de worker de cada tipo de trabajo y la cola; las entregas, las actividades de la bandeja de entrada
y los servidores remotos; y la CPU y la memoria de cada proceso. Impórtalo en Grafana (**Dashboards** → **New** → **Import**) y elige tu
origen de datos de Prometheus; su variable **Job** selecciona el trabajo de recopilación (`my` de forma predeterminada). `node.json`, `postgres.json` y `valkey.json`
junto a él muestran los exporters del host, de PostgreSQL (con las sentencias más lentas de `pg_stat_statements`) y de Valkey.

<!-- source: google-cloud-cloud-run 0db55ed9d56b -->
### Google Cloud (Cloud Run)

Con `metrics_exporter = none`, construye las alertas a partir de lo que Cloud Run y Cloud Logging ya tienen:

- **Errores HTTP y latencia**: el recuento de solicitudes de Cloud Run por clase de código de respuesta y la métrica de latencia de las solicitudes del servicio.
- **Errores**: las líneas `error report` van a Error Reporting, que las agrupa y puede avisarte de errores nuevos y recurrentes ([Informe de errores](error-reporting.md#google-cloud-cloud-run)).
- **Jobs y solicitudes**: el servidor escribe una línea de registro por solicitud HTTP (`msg` = `http request`) y por ejecución de job (`msg` = `job`), con las
  mismas etiquetas que las métricas. Crea métricas basadas en registros a partir de ellas, por ejemplo un contador de `jsonPayload.msg="job" AND jsonPayload."my.outcome"="dead"`
  para los jobs fallidos, o una distribución de `jsonPayload.duration_seconds` filtrada por `jsonPayload."my.surface"="client_api"` para la latencia.
  La línea de un POST a un inbox también tiene las etiquetas de `my.inbox.activities`: `activity.type`, `my.outcome` y `my.inbox.rejection`.
- **Cola acumulada y almacenamiento**: cada 15 minutos el job `metrics.snapshot` escribe una línea (`msg` = `metrics snapshot`) con los valores
  de toda la instancia, como `my.queue.oldest_ready_age` (por tipo de job), `my.queue.dead`, `my.db.size` y `my.media.stored_bytes` (por origen). Un filtro no puede
  comparar entre los campos de un grupo, así que la línea también tiene `my.queue.oldest_ready_age.max` y `my.media.stored_bytes.total`. Crea métricas basadas en registros
  a partir de sus campos; un hueco en estas líneas significa que el tick o la cola se detuvo. La métrica de profundidad de cola de Cloud Tasks cuenta las señales que esperan ser entregadas.
- **Adaptadores y el pool de la base de datos**: las líneas `http request` y `job` también llevan los campos de `MyAdapterErrors`, `MyDBPoolSaturated` y
  `MyDBPoolWaiting`: las operaciones de adaptador de la solicitud o del job, y el uso y las esperas del pool del proceso ([las líneas](running.md#start-the-server)).
- **Base de datos**: las métricas de utilización de disco y de conexiones de Cloud SQL, o las alertas de uso de tu proveedor de base de datos.
- **Coste**: un presupuesto de Cloud Billing con umbrales de alerta ([Coste y presupuesto](#cost-and-budget)).

La sección `monitoring` de [`mycroblog-gcp`](../../deploy/opentofu/README.md#sections) las crea como políticas con los nombres de la tabla de abajo, y [el README del módulo que hay detrás](../../deploy/opentofu/modules/internal/monitoring-gcp/README.md) enumera cada alerta que cubre de otra manera o que no puede expresar. Nunca se ha aplicado. Una métrica que solo produce el tráfico tiene huecos en un servicio que escala a cero, así que una alerta sobre su ausencia se dispara en falso; su comprobación de disponibilidad es lo que detecta un servidor inactivo caído.

<!-- source: aws-ecs 6d8196f47f39 -->
### AWS ECS

Con `metrics_exporter = emf`, CloudWatch Logs convierte las líneas del servidor en métricas en el espacio de nombres `metrics_emf_namespace`, con los
nombres con puntos (`my.job.duration`, `my.queue.oldest_ready_age`). Las métricas de duración de solicitudes y jobs proceden de las líneas de registro de solicitudes y jobs, y las
dimensiones son las etiquetas que enumeras en `metrics_emf_dimensions`; incluye `my.outcome` para alarmar sobre jobs fallidos y `http.response.status_code`
para alarmar sobre 5xx. Los indicadores de toda la instancia (cola, multimedia, tamaño de la base de datos, servidores remotos, importaciones de facturación, snapshot) los escribe el job periódico de snapshot. Las métricas del runtime de Go (`go.*`)
no se escriben en EMF; usa en su lugar las métricas de CPU y memoria del servicio ECS.

- **Errores HTTP**: las métricas de 5xx y de recuento de solicitudes del Application Load Balancer.
- **Cola acumulada**: `my.queue.oldest_ready_age`, que escribe el job de snapshot.
- **Base de datos**: las métricas de almacenamiento y conexiones de RDS o Aurora, o las alertas de uso de tu proveedor de base de datos.
- **Correo** (`mail = ses`): las métricas de reputación de SES (tasas de rebote y de quejas) en CloudWatch.
- **Coste**: un presupuesto de AWS Budgets con alertas ([Coste y presupuesto](#cost-and-budget)).

La sección `monitoring` de [`mycroblog-aws`](../../deploy/opentofu/README.md#sections) las crea como alarmas con los nombres de la tabla de abajo, y [el README del módulo que hay detrás](../../deploy/opentofu/modules/internal/monitoring-aws/README.md) tiene la misma lista.

<!-- source: the-alerts 75fb98a105e3 -->
## Las alertas

Gravedad: **page** = actuar ya, **ticket** = en horario laboral. «–» en la columna de reglas significa que aún no hay métrica para ella; compruébala como se describe.

| Área | Alerta | Señal | Umbral | Gravedad | Causas probables |
| --- | --- | --- | --- | --- | --- |
| Cola | [`MyQueueBacklog`](#myqueuebacklog) | `my_queue_oldest_ready_age_seconds` | más de 5 min durante 10 min | ticket | Pocos workers para una ráfaga (una publicación popular, un relay), jobs lentos, un worker que se detuvo |
| Cola | [`MyQueueStalled`](#myqueuestalled) | `my_queue_oldest_ready_age_seconds` | más de 30 min durante 5 min | page | Ningún worker en ejecución (se cayó, no se desplegó, solo `role = web`), ningún worker ejecuta un tipo de job, workers bloqueados en la base de datos |
| Cola | [`MyDeadJobsIncreasing`](#mydeadjobsincreasing) | `delta(my_queue_dead[1h])` | más de 10 por hora durante 15 min | ticket | Un error en un job, un adaptador mal configurado (correo, blob, facturación), un servicio remoto que rechaza |
| Cola | [`MyMetricsSnapshotStale`](#mymetricssnapshotstale) | `my_metrics_snapshot_age_seconds` | parte de cola más de 5 min, parte de totales más de 1 h, durante 15 min | ticket | El almacén KV es inalcanzable, las consultas a la base de datos del snapshot fallan o agotan el tiempo |
| Federación | [`MyDeliveryFailuresHigh`](#mydeliveryfailureshigh) | `my_delivery_attempts_total` con `my_outcome` `retry` o `failed` | más del 50 % de los intentos durante 30 min | ticket | Muchos seguidores en servidores caídos, un servidor grande caído, problemas de red de salida |
| Federación | [`MyDeliveryAllFailing`](#mydeliveryallfailing) | igual | más del 95 % de los intentos durante 15 min | page | Red de salida o DNS rotos, egreso bloqueado, claves o `host` del servidor incorrectos |
| Federación | [`MyRemoteServersPaused`](#myremoteserverspaused) | `my_federation_instances{my_federation_instance_state="unavailable"}` | 5 más que un día antes | ticket | Servidores que se cerraron o bloquean a este, un problema de red de este lado que duró días |
| Federación | [`MyInboxRejectionsHigh`](#myinboxrejectionshigh) | `my_inbox_activities_total{my_outcome="rejected"}` | más del 25 % de los POST durante 30 min | ticket | Fallo en la verificación de firmas (desfase del reloj, fallos al obtener claves), un spammer o un dominio suspendido que reintenta, límites de tasa |
| Federación | [`MyInboxSignatureFailures`](#myinboxsignaturefailures) | `my_inbox_activities_total{my_inbox_rejection="signature"}` | más del 10 % de los POST durante 30 min | ticket | El reloj del servidor está desajustado, falla la obtención de las claves de los remitentes, un servidor que cambió sus claves |
| Federación | [`MyInboxErrors`](#myinboxerrors) | `my_inbox_activities_total{my_outcome="error"}` | más del 5 % de los POST durante 15 min | ticket | La base de datos falla, un error en el inbox |
| Errores | [`MyErrorReportsIncreasing`](#myerrorreportsincreasing) | `my_errors_reported_total` | más de 10 en 15 min y 3 × la media del día anterior, durante 15 min | ticket | Un error nuevo de una versión, una dependencia que falla de una manera nueva, una configuración rota |
| HTTP | [`MyHTTPErrorsHigh`](#myhttperrorshigh) | 5xx de `http_server_request_duration_seconds_count` | más del 5 % durante 10 min | page | La base de datos o el KV caídos, una versión defectuosa, el modo de mantenimiento |
| HTTP | [`MyHTTPErrorsElevated`](#myhttperrorselevated) | igual | más del 1 % durante 30 min | ticket | Una ruta que falla, un adaptador que falla de vez en cuando |
| HTTP | [`MyAPILatencyHigh`](#myapilatencyhigh) | p95 de la API de cliente (`client_api`; los streams son su propia surface) | más de 300 ms durante 30 min | ticket | Base de datos saturada o lejana, una consulta lenta, poca CPU, arranques en frío |
| Recursos | [`MyTargetDown`](#mytargetdown) | `up{job="my"}` | 0 durante 5 min | page | El proceso está caído, en bucle de fallos o en modo de mantenimiento; la ruta de scrape está rota |
| Recursos | [`MyNotReady`](#mynotready) | `my_readiness_failures_total` | cualquier aumento durante 5 min | page | La base de datos es inalcanzable, o el esquema no está aplicado |
| Recursos | [`MyProcessRestarting`](#myprocessrestarting) | `resets(process_uptime_seconds[1h])` | 3 reinicios en una hora | ticket | Terminado por memoria (OOM), un panic, una sonda de liveness que falla |
| Recursos | [`MyMemoryNearLimit`](#mymemorynearlimit) | `go_memory_used_bytes` / `go_memory_limit_bytes` | más del 90 % durante 15 min | ticket | `GOMEMLIMIT` demasiado bajo para la carga, muchos streams abiertos, una fuga |
| Recursos | [`MyDBPoolSaturated`](#mydbpoolsaturated) | `db_client_connection_count{db_client_connection_state="used"}` / `db_client_connection_max` | más del 90 % durante 15 min | ticket | Pool demasiado pequeño para el tráfico, consultas lentas que retienen conexiones |
| Recursos | [`MyDBPoolWaiting`](#mydbpoolwaiting) | `db_client_connection_wait_time_seconds_total`, `my_db_client_connection_waits_total`, `db_client_connection_timeouts_total` | esperas de más de 50 ms cada una de media que suman más de 0,5 s por segundo, o cualquier timeout, durante 10 min | ticket | Igual que arriba; se alcanzó el límite de conexiones de la propia base de datos |
| Recursos | [`MyDatabaseStorageLarge`](#mydatabasestoragelarge) | `my_db_size_bytes` | más del límite de tu plan menos un margen (ejemplo 8 GiB) durante 1 h | ticket | Crecimiento de las publicaciones y del contenido remoto en caché; es hora de subir de plan o acortar la retención |
| Recursos | [`MyFileDescriptorsNearLimit`](#myfiledescriptorsnearlimit) | `process_unix_file_descriptor_count` / `my_process_file_descriptor_limit` | más del 80 % durante 15 min | ticket | Muchos streams y conexiones abiertos, un `ulimit -n` bajo |
| Recursos | [`MyAdapterErrors`](#myadaptererrors) | `my_adapter_operation_duration_seconds_count{my_outcome="error"}` | más del 5 % de las operaciones de un adaptador durante 15 min | ticket | Valkey, el directorio de blobs o el backend de streams fallan |
| Recursos | [`MyAdapterLatencyHigh`](#myadapterlatencyhigh) | media de `my_adapter_operation_duration_seconds` por adaptador y operación | blob por encima de 30 s, el resto por encima de 0,5 s, durante 5 min | ticket | Un enlace de subida congestionado hacia el almacén de blobs, un disco lento, Valkey o la base de datos sobrecargados |
| Recursos | [`MyRemoteMediaCacheOverLimit`](#myremotemediacacheoverlimit) | `my_media_stored_bytes{my_media_origin="remote_cache"}` | más de 1,2 × `remote_media_cache_max_bytes` durante 3 h | ticket | La limpieza horaria no se ejecuta o falla |
| Recursos | [`MyMediaStorageLarge`](#mymediastoragelarge) | `my_media_stored_bytes` | más del tamaño previsto (ejemplo 50 GiB) durante 1 h | ticket | Crecimiento de las subidas; es hora de subir de plan o de presupuesto |
| Correo | [`MyEmailFailing`](#myemailfailing) | `my_job_duration_seconds_count` de los jobs de correo con `my_outcome="dead"` | cualquiera en una hora | ticket | Ajustes de SMTP o SES incorrectos, una cuenta suspendida o sin cuota, direcciones rechazadas definitivamente |
| Correo | [`MyEmailRetrying`](#myemailretrying) | igual, `my_outcome="retry"` | más del 50 % de las ejecuciones durante 15 min | ticket | El servidor de correo es inalcanzable o rechaza el inicio de sesión, un límite de tasa de envío |
| TLS | [`MyTLSCertificateExpiring`](#mytlscertificateexpiring) | `my_tls_certificate_expiry_seconds` | menos de 7 días en cualquier proceso durante 15 min | page | Renovaciones que fallan durante semanas, un proceso que no carga el certificado renovado, archivos de certificado que nada renueva |
| TLS | [`MyTLSOrdersFailing`](#mytlsordersfailing) | `my_tls_order_consecutive_failures` | 3 o más durante 5 min | ticket | El DNS ya no apunta al servidor, puertos 80 y 443 bloqueados, límites de tasa o una caída de la autoridad de certificación |
| Coste | [`MyBillingImportFailing`](#mybillingimportfailing) | `my_billing_import_failing` | 1 durante 6 h | ticket | Permisos que faltan, la exportación de facturación sin configurar, se alcanzó el tope de solicitudes, el proveedor no disponible |
| Host | [`MyHostExporterDown`](#myhostexporterdown) | `up{job="node"}` | 0 durante 5 min | ticket | El node exporter se detuvo; las alertas del host de abajo no ven nada |
| Host | [`MyHostDiskAlmostFull`](#myhostdiskalmostfull) | `node_filesystem_avail_bytes` / `node_filesystem_size_bytes` | menos del 10 % durante 15 min | page | Crecimiento de la base de datos, de los archivos multimedia, de los registros o de las copias de seguridad de las actualizaciones |
| Host | [`MyHostDiskFillingUp`](#myhostdiskfillingup) | `predict_linear` de `node_filesystem_avail_bytes` sobre 6 h | lleno en 24 h, con menos del 40 % libre, durante 1 h | ticket | Igual; una ráfaga de contenido multimedia remoto, un registro que se desborda |
| Host | [`MyHostMemoryLow`](#myhostmemorylow) | `node_memory_MemAvailable_bytes` / `node_memory_MemTotal_bytes` | menos del 10 % durante 15 min | ticket | Un host demasiado pequeño para sus servicios, una fuga, Valkey sin `maxmemory` |
| Host | [`MyHostOOMKill`](#myhostoomkill) | `node_vmstat_oom_kill` | cualquier aumento en 15 min | ticket | Igual; un pico de memoria en un host sin swap |
| Host | [`MyHostSystemdUnitFailed`](#myhostsystemdunitfailed) | `node_systemd_unit_state{state="failed"}` | 1 durante 15 min | ticket | Un servicio que se cayó y dejó de reiniciarse, un timer cuyo trabajo falla |
| Host | [`MyHostTCPRetransmissionsHigh`](#myhosttcpretransmissionshigh) | `node_netstat_Tcp_RetransSegs` / `node_netstat_Tcp_OutSegs` en 10 min | más del 15 % durante 5 min | ticket | Un enlace de subida saturado por un pico de tráfico de federación o de multimedia, una ruta de red con pérdidas |
| PostgreSQL | [`MyPostgresExporterDown`](#mypostgresexporterdown) | `up{job="postgres"}`, `pg_up` | 0 durante 5 min | ticket | El exporter se detuvo, PostgreSQL está caído, el rol del exporter perdió su acceso |
| PostgreSQL | [`MyPostgresConnectionsHigh`](#mypostgresconnectionshigh) | `pg_stat_database_numbackends` / `pg_settings_max_connections` | más del 80 % durante 15 min | ticket | Pools de muchos procesos por encima de `max_connections`, conexiones que se quedan abiertas |
| PostgreSQL | [`MyPostgresDeadlocks`](#mypostgresdeadlocks) | `increase(pg_stat_database_deadlocks[1h])` | más de 5 en una hora | ticket | Transacciones que toman las mismas filas en órdenes distintos |
| PostgreSQL | [`MyPostgresLongTransaction`](#mypostgreslongtransaction) | `pg_stat_activity_max_tx_duration` | más de 1 h durante 5 min | ticket | Una sesión que se quedó inactiva dentro de una transacción, una consulta atascada, una operación manual larga |
| Valkey | [`MyValkeyExporterDown`](#myvalkeyexporterdown) | `up{job="valkey"}`, `redis_up` | 0 durante 5 min | ticket | El exporter se detuvo, Valkey está caído, el exporter perdió el acceso al socket |
| Valkey | [`MyValkeyMemoryNearMax`](#myvalkeymemorynearmax) | `redis_memory_used_bytes` / `redis_memory_max_bytes` | más del 90 % durante 15 min | ticket | `maxmemory` demasiado pequeño para los límites de tasa y las cachés del tráfico |
| Valkey | [`MyValkeyEvicting`](#myvalkeyevicting) | `redis_evicted_keys_total` | cualquier aumento durante 15 min | ticket | Igual; Valkey descarta claves para mantenerse por debajo de `maxmemory` |
| Valkey | [`MyValkeyRejectingConnections`](#myvalkeyrejectingconnections) | `redis_rejected_connections_total` | cualquier aumento en 15 min | ticket | `maxclients` alcanzado por demasiados procesos o por conexiones filtradas |
| Coste | Presupuesto superado | – | – | – | Tráfico, almacenamiento o una mala configuración que cuesta más de lo previsto ([abajo](#cost-and-budget)) |

<!-- source: leaving-an-alert-out b1d56e41649a -->
### Dejar fuera una alerta

Puede que conozcas la causa de una alerta y no puedas eliminarla por ahora, por ejemplo `MyAPILatencyHigh` en un host demasiado
pequeño para su tráfico. En ese caso puedes dejar fuera la alerta por su nombre. La alerta deja entonces de avisar de esa causa,
y tampoco avisa cuando la causa empeora. Revisa de vez en cuando la señal de la alerta en el panel.

- Ansible: `my_disabled_alerts: [MyAPILatencyHigh]`. Prometheus no evalúa esas reglas, y un nombre que no tiene
  ningún archivo de reglas del host detiene la ejecución ([variables](deploy-ansible.md#variables)).
- OpenTofu en AWS o Google Cloud: `disabled_alerts = ["MyAPILatencyHigh"]` en `monitoring` no crea ninguna alarma ni
  política para esos nombres. En AWS, un nombre deja fuera todas las alarmas de esa alerta, como la alarma de cada servicio de
  `MyMemoryNearLimit`.
- Tu propio Prometheus: elimina la regla de tu copia de los archivos de reglas.

<!-- source: where-to-look 4b34f865825e -->
## Dónde mirar

Estas herramientas reaparecen en la mayoría de las entradas del runbook de abajo.

- **La pantalla de jobs** (Administración → Jobs, `/admin/jobs`, necesita `manage_jobs`): los recuentos por estado (en cola, en ejecución, reintentando, fallidos) y tipo, y
  el job que más lleva esperando; su página **Jobs** (`/admin/jobs/list`) enumera los jobs de un estado, y la página de cada job tiene su último error y los intentos que no tuvieron éxito. Los jobs pendientes se enumeran solo para las colas que se guardan en la base de datos
  (`queue = db` y `cloudtasks`); los jobs fallidos y los intentos se enumeran para todas las colas.
- **El comando `my job`** en un host que tiene la configuración del servidor (`queue = db` y `cloudtasks`):
  `my job list` enumera los jobs fallidos, los más recientes primero; `my job retry <id>...` los devuelve a la cola; `my job delete <id>...` los descarta;
  `my job cancel <id>...` descarta un job pendiente, para que se ejecuten los jobs que van detrás de él en su clave de orden.
  Es seguro ejecutar los jobs de nuevo.
- **La pantalla de servidores remotos** (Moderación → Servidores remotos, `/moderation/instances`, necesita `manage_domains`): cada servidor que este servidor conoce, con su software y su estado;
  filtra por aquellos a los que las entregas no llegaron o por los que están en pausa. «Reanudar las entregas» marca un servidor como disponible de nuevo. «Abrir un servidor» abre la página de cualquier servidor por su dominio, figure o no en la lista.
- **Los registros**: líneas JSON en la salida de error estándar. Cada solicitud HTTP termina con una línea cuyo `msg` es `http request`, y cada ejecución de job con una línea cuyo `msg` es `job`
  (`INFO` si tiene éxito, `WARN` si se reintenta, `ERROR` para un job que falló definitivamente, con `error`, `job_id` y `my.job.type`).
  Las líneas dentro de una solicitud llevan su `request_id`, que el cliente ve como `X-Request-Id`.
  - La línea de una ejecución de `federation.deliver` también dice adónde fue la entrega y cómo terminó: `my.delivery.domain` (el dominio del servidor remoto),
    `activity.type` (por ejemplo `Create`), `my.delivery.outcome` (`succeeded`, `retryable_failure`, `permanent_failure` o `skipped`) y
    `http.response.status_code` (la respuesta del inbox, ausente cuando no dio ninguna o no se envió nada). `my.outcome` sigue siendo el resultado de la ejecución del job.
    La línea nunca nombra al remitente, la actividad ni la URL del inbox.
    Cloud Logging: `jsonPayload.msg="job" AND jsonPayload."my.job.type"="federation.deliver" AND jsonPayload."my.delivery.domain"="remote.example"`
  - Docker Compose: `docker compose logs my | jq -c 'select(.msg == "job" and ."my.outcome" == "dead")'`
  - Cloud Logging: `jsonPayload.msg="job" AND jsonPayload."my.outcome"="dead"`
  - CloudWatch Logs Insights: ``filter msg = "job" and `my.outcome` = "dead"``
- **Informes de errores**: las líneas `error report` y la pantalla Errores (Administración → Errores, `/admin/errors`, necesita `manage_errors`) ([Informe de errores](error-reporting.md)).
- **Trazas**, cuando `traces_exporter = otlp`: las líneas de registro llevan `trace_id`; ábrelo en tu backend de trazas para ver dónde pasó su tiempo una solicitud lenta.
- **El modo de mantenimiento** ([Mantenimiento](maintenance.md)): responde a cada solicitud con una página de mantenimiento y no toca ningún adaptador. Úsalo mientras reparas la base de datos
  o el almacén KV.

<!-- source: runbook e60e811fcff0 -->
## Guía de actuación

<!-- source: myqueuebacklog e625ad2bb49f -->
### MyQueueBacklog

Los trabajos (entregas, notificaciones, correos electrónicos, distribución a las líneas de tiempo) esperan más de 5 minutos a un worker.

Comprueba:

- La pantalla de trabajos: qué tipos están en cola y si muchos se están reintentando. Una ráfaga de un solo tipo (`federation.deliver` tras una publicación con muchos seguidores,
  actividades de relay) se despeja sola; comprueba que la antigüedad baja.
- Que los procesos worker se ejecutan (`role = all` o `role = worker`) y que sus registros muestran líneas `job`.
- `MyDBPoolSaturated` o `MyAPILatencyHigh` al mismo tiempo: los workers esperan a la base de datos.

Soluciona:

- Ejecuta más procesos worker (`role = worker`), o da más CPU a los existentes.
- Si un tipo de trabajo es lento, búscalo en las líneas de registro `job` (`duration_seconds`) y busca errores de ese tipo.

<!-- source: myqueuestalled b0794fc9efea -->
### MyQueueStalled

El trabajo listo más antiguo lleva esperando más de 30 minutos: no se está procesando nada, o casi nada. Un job que espera a otro anterior de su
clave de orden (uno que se está reintentando) no está listo; `my_queue_blocked` cuenta esos.

Comprueba:

- Que al menos un proceso se ejecuta con `role = all` o `role = worker`, y que no está en bucle de fallos (`MyProcessRestarting`).
- Los registros del worker, en busca de errores que se repiten en cada trabajo (base de datos, KV, un panic).
- `MyNotReady`: un worker que no puede llegar a la base de datos no puede tomar trabajos.
- `max by (my_job_type) (my_queue_oldest_ready_age_seconds)`: si un tipo espera y los demás no, comprueba que algún worker lo ejecuta ([Splitting workers by job type](running.md#splitting-workers-by-job-type)).

Soluciona:

- Inicia o reinicia los workers. Los trabajos que retenía un worker detenido vuelven a la cola cuando expira su concesión; se pueden ejecutar de nuevo sin riesgo.
- Si la causa es la base de datos, sigue [MyNotReady](#mynotready).

<!-- source: mydeadjobsincreasing b8e928621ac7 -->
### MyDeadJobsIncreasing

Más de 10 trabajos por hora fallan definitivamente: agotaron los reintentos, o el trabajo se negó a ejecutarse de nuevo.

Comprueba:

- La pantalla de trabajos, filtrada por Fallidos: los tipos y el último error. Los intentos de un trabajo muestran cada error por el camino.
- Los mismos errores en las líneas de registro `job` con `my.outcome` = `dead`.

Soluciona:

- Un error de configuración (correo, blob, importación de facturación, un destino de webhook): corrígelo y después vuelve a ejecutar los trabajos desde la pantalla de trabajos («Ejecutar de nuevo») o con `my job retry <id>...`.
- Las entregas a servidores que ya no existen fallan definitivamente tras unos 4 días de reintentos; es lo esperado y no requiere nada.
- Los trabajos fallidos que nadie reintenta se eliminan tras `dead_job_retention` (30 días por defecto). Elimina con `my job delete` los que no vayas a reintentar.
- Un error que parece un fallo del software: infórmalo con el tipo de trabajo y el error (no contiene datos personales).

<!-- source: mymetricssnapshotstale c74fe15e6934 -->
### MyMetricsSnapshotStale

Los indicadores de la cola y del almacenamiento proceden de una instantánea que los procesos comparten a través del almacén KV. Es antigua, así que las alertas de la cola y del almacenamiento
ven valores antiguos y pueden permanecer en silencio.

Comprueba:

- Los registros, en busca de errores sobre la instantánea de métricas o el almacén KV.
- `MyAdapterErrors` para `kv.valkey` o `kv.db`, y el estado de la base de datos.

Soluciona:

- Repara el almacén KV o la conexión con la base de datos. La instantánea se calcula de nuevo en la siguiente recolección; el trabajo periódico de instantánea también se ejecuta cada 15 minutos.

<!-- source: mydeliveryfailureshigh 709985dfbf2b -->
### MyDeliveryFailuresHigh

Más de la mitad de los intentos de entrega a otros servidores fallan. Algunos fallos son normales: los servidores desaparecen, y este servidor sigue reintentándolos durante unos 4 días.

Comprueba:

- La pantalla de servidores remotos: si los fallos se concentran en pocos servidores (están caídos; no hay nada que hacer) o se reparten entre muchos (sospecha de este servidor).
- `http_client_request_duration_seconds_count` por `error_type`: timeouts, errores de DNS o `forbidden_destination` (la protección SSRF rechazó el destino).

Soluciona:

- Fallos en pocos servidores: nada. Tras fallos en 7 días distintos, las entregas a ese servidor se ponen en pausa, y el servidor se sondea a diario para reanudarlas.
- Fallos en todas partes: sigue [MyDeliveryAllFailing](#mydeliveryallfailing).

<!-- source: mydeliveryallfailing c81fcf407cb9 -->
### MyDeliveryAllFailing

Casi todas las entregas fallan. Casi siempre es cosa de este lado del servidor.

Comprueba:

- Desde el host o el contenedor del servidor, que el HTTPS de salida funciona (DNS, cortafuegos de salida, NAT, un proxy).
- Las líneas de registro `job` de `federation.deliver` para ver el error: errores de TLS, timeouts o `401` de muchos servidores (no pueden verificar la firma de este servidor).
- Tras un cambio de dominio o de claves: `host` debe seguir igual una vez que el servidor se ha federado, y la KEK debe ser aquella con la que se sellaron las claves
  ([Gestión de la KEK](key-management.md)).

Soluciona:

- Repara la red de salida. Los intentos fallidos se reintentan con espera creciente (1 minuto, 5 minutos, 30 minutos, 2 horas, etc.), así que las entregas se ponen al día solas.
- Si las entregas agotaron los reintentos, vuelve a ejecutar los trabajos `federation.deliver` fallidos desde la pantalla de trabajos.
- Si se pusieron en pausa servidores remotos durante la interrupción, se reanudan con la siguiente entrega correcta, petición firmada o con el sondeo diario; también puedes pulsar
  «Reanudar envíos» en la pantalla de servidores remotos.

<!-- source: myremoteserverspaused 0f1e420b43eb -->
### MyRemoteServersPaused

Se pusieron en pausa las entregas a 5 o más servidores en el último día. Un servidor se pone en pausa cuando las entregas a él fallaron en 7 días distintos, así que unas pocas pausas a la semana
son normales: los servidores se cierran. Muchas a la vez significan que muchos servidores fallaron durante días al mismo tiempo. `my_federation_instances` con
`my_federation_instance_state` = `available` cuenta los servidores a los que todavía se entrega pero que fallaron algún día; un salto ahí precede a las pausas.

La métrica no tiene etiqueta por servidor (las etiquetas nunca llevan un dominio remoto). Comprueba:

- La pantalla de servidores remotos: el filtro «No disponibles» enumera los servidores en pausa; la página de cada servidor dice desde cuándo. Si comparten algo (un proveedor de alojamiento, un software)
  o están dispersos.
- `MyDeliveryFailuresHigh` y `MyDeliveryAllFailing` durante la última semana: un problema de red de este lado que duró días pone en pausa a muchos servidores.

Soluciona:

- Servidores que ya no existen: nada. Los servidores en pausa se sondean a diario y se reanudan solos cuando responden.
- Tras un problema de este lado: repáralo y después pulsa «Reanudar envíos» para los servidores que te importen, o espera al sondeo diario.
- Un servidor cuyo operador informa de que bloquea a este: nada de lo que hagas de este lado ayuda. Para dejar de federarte con un servidor a propósito, usa una acción sobre dominios
  (Moderación → Medidas de dominio).

<!-- source: myinboxrejectionshigh ee5a244ccf12 -->
### MyInboxRejectionsHigh

Se rechaza más de una cuarta parte de las actividades que otros servidores envían por POST a los buzones de entrada.

Comprueba:

- `my_inbox_activities_total{my_outcome="rejected"}` por `my_inbox_rejection`: `signature` (sigue [MyInboxSignatureFailures](#myinboxsignaturefailures)),
  `suspended` (un dominio suspendido que sigue reintentando), `federation_off` (la federación está desactivada), `rate_limited` (una IP de cliente o un servidor por encima del
  límite de frecuencia) o `invalid` (actividades sin un `id`, `type`, `actor` u `object` válidos).
- Las líneas de registro `http request` de las rutas del buzón de entrada (`my.surface` = `activitypub`) llevan la misma división por `http.response.status_code`
  (`401`, `403`, `429`, `400`) y la dirección del cliente, cuando necesitas saber de dónde vienen las peticiones.

Soluciona:

- Los rechazos de un dominio suspendido, o con la federación desactivada, no requieren nada: se rechazan según lo previsto.
- Peticiones limitadas por frecuencia de un solo servidor: un spammer o una ráfaga; suspende el dominio si continúa.
- Actividades no válidas de un solo servidor: el software de ese servidor envía algo que este servidor no lee; infórmalo con el software y la versión del servidor.

<!-- source: myinboxsignaturefailures 0314fb1b1e66 -->
### MyInboxSignatureFailures

Se rechaza más del 10% de las actividades que otros servidores envían por POST a los buzones de entrada porque falta su firma o su prueba de integridad o no se verifica,
o porque no se pudo obtener la clave del remitente.

Comprueba:

- El reloj del servidor: las firmas se rechazan fuera de una ventana de tiempo. Comprueba NTP en el host o en el runtime de contenedores.
- La obtención de las claves de los remitentes: `MyDeliveryAllFailing` y `http_client_request_duration_seconds_count{my_http_purpose="json"}` por `error_type`
  (la red de salida, DNS, la protección SSRF).
- Si los rechazos proceden de muchos servidores o de uno (las líneas `http request` con estado `401`): un servidor que cambió sus claves, o que firma
  de una forma que este servidor no acepta, afecta solo a ese servidor.
- El motivo: `my.inbox.rejection.reason` en las mismas líneas. `signature does not meet the policy` apunta a un reloj o a la forma de firmar del remitente,
  `public key unavailable` a la obtención de la clave, y `public key not found` suele ser una cuenta eliminada.

Soluciona:

- Corrige el reloj o la red de salida. Otros servidores reintentan sus entregas, así que no se pierde nada si se corrige en un día más o menos.
- Un servidor que falla: infórmalo al operador de ese servidor, o a este proyecto con el software y la versión del servidor.

<!-- source: myinboxerrors e3cf874c925e -->
### MyInboxErrors

El buzón de entrada responde `500` a más del 5% de las actividades. Los remitentes reintentan, pero las actividades llegan tarde.

**Comprueba** las líneas de registro `http request` y de errores de las rutas del buzón de entrada para ver el error, y el estado de la base de datos (`MyNotReady`, `MyDBPoolWaiting`).

**Soluciona** la base de datos o informa del error como un fallo del software. No hace falta reproducir nada: los remitentes reintentan.

<!-- source: myerrorreportsincreasing deed4980cc8c -->
### MyErrorReportsIncreasing

El servidor informa de errores (panics, los errores detrás de los 5xx, trabajos fallidos) a más del triple de su frecuencia habitual.

Comprueba:

- Las líneas `error report` de la última hora, agrupadas por `my.error.fingerprint`: las más frecuentes, su `my.error.where` y la línea de encabezado de `message`.
  En Cloud Run, Google Cloud Error Reporting muestra los mismos grupos.
- Si una versión, un cambio de configuración o una dependencia que falla (`MyNotReady`, `MyAdapterErrors`) empezaron al mismo tiempo.
- Las líneas de petición o de trabajo con el mismo `request_id` o `job_id`.

Soluciona:

- Una dependencia que falla o un error de configuración: corrígelo; los trabajos fallidos se pueden volver a ejecutar después desde la pantalla de trabajos.
- Una versión defectuosa: vuelve a la imagen anterior.
- Un fallo del software: infórmalo con el encabezado y la pila de la línea. Ambos están depurados de datos personales.

<!-- source: myhttperrorshigh dd55e9ba0dfd -->
### MyHTTPErrorsHigh

Más del 5% de todas las peticiones responden 5xx. Los usuarios ven errores.

Comprueba:

- Si estás en el modo de mantenimiento (se espera `503`; silencia la alerta la próxima vez).
- `MyNotReady` (la base de datos), `MyAdapterErrors` (KV, blob, flujos) y una versión reciente.
- Las líneas `http request` con `http.response.status_code` ≥ 500 por `http.route`, y las líneas de error con el mismo `request_id`.

Soluciona:

- Repara la dependencia que falla. Si la base de datos necesita trabajo, cambia al modo de mantenimiento para que los usuarios vean una página clara en lugar de errores.
- Una versión defectuosa: vuelve a la imagen anterior.
- Informa a los usuarios ([Informar a los usuarios de una incidencia](#telling-users-about-an-incident)) si se prolonga.

<!-- source: myhttperrorselevated 34d53d12ea4d -->
### MyHTTPErrorsElevated

Más del 1% de las peticiones responden 5xx durante media hora. Normalmente una ruta o un adaptador.

**Comprueba** las líneas `http request` con un 5xx por `http.route`, y las líneas de error de esas peticiones. **Soluciona** la dependencia, o informa del error como un fallo del software.

<!-- source: myapilatencyhigh 1cc8ac050f90 -->
### MyAPILatencyHigh

El percentil 95 de la API de cliente supera los 300 ms (el objetivo para una página de la línea de tiempo de inicio de 20 publicaciones, en caliente). Los streams son su propia surface, `streaming`, y no están incluidos.
Tampoco lo está el proxy de multimedia, que espera a otros servidores: ninguna alerta se dispara cuando las imágenes van lentas. Su percentil 95 es
`histogram_quantile(0.95, sum by (le) (rate(http_server_request_duration_seconds_bucket{http_route="/media/proxy/{media_id}/{variant}"}[10m])))`.

Comprueba:

- `http_server_request_duration_seconds` por `http_route`: una ruta lenta, o todas.
- La base de datos: `MyDBPoolWaiting`, la CPU de la base de datos y su registro de consultas lentas, la distancia de red entre el servidor y la base de datos.
- El proceso: limitación de CPU, `MyMemoryNearLimit` (un GC bajo presión de memoria), `go_schedule_duration_seconds` (goroutines que esperan una CPU).
- Las trazas de las peticiones lentas, si están activadas.

Soluciona:

- Da más recursos a la base de datos o al servidor, o colócalos más cerca.
- Los arranques en frío tras escalar a cero elevan el percentil en un servidor tranquilo; es lo esperado.

<!-- source: mytargetdown e0308f141452 -->
### MyTargetDown

Prometheus no puede consultar un proceso.

Comprueba:

- Que el proceso se ejecuta: `docker compose ps`, `kubectl get pods` o la consola de la plataforma. Sus últimas líneas de registro dicen por qué se detuvo.
- Si está en el modo de mantenimiento (no se sirven métricas; es lo esperado).
- Que `metrics_exporter = prometheus` y que `metrics_listen` es accesible desde Prometheus.

Soluciona:

- Inicia el proceso de nuevo. Si no arranca, el registro dice por qué: un error de configuración (`my config check` lo muestra), la base de datos inaccesible, un esquema sin aplicar.

<!-- source: mynotready 1092418fbba2 -->
### MyNotReady

Falla la comprobación de disponibilidad: la base de datos no es accesible, o sus tablas no coinciden con esta versión. El balanceador de carga deja de enviar tráfico al proceso,
y el endpoint de salud externo informa `unavailable`.

Comprueba:

- Las líneas de registro de la comprobación de disponibilidad: un error de conexión (red, credenciales, la base de datos caída o sin conexiones), o las tablas que faltan.
- La página de estado y la consola del proveedor de la base de datos: ¿está activa, sin almacenamiento o en mantenimiento?
- Tras una actualización: ¿se aplicó el esquema antes de que arrancara la nueva versión ([Inicializar la base de datos](database.md))?

Soluciona:

- Base de datos caída o inaccesible: restáurala, o haz una conmutación por error. Mientras trabajas, el modo de mantenimiento muestra a los usuarios una página clara.
- Base de datos sin almacenamiento: amplía el plan o libera espacio ([MyDatabaseStorageLarge](#mydatabasestoragelarge)).
- Esquema sin aplicar: ejecuta `my schema apply` de la misma versión, y los procesos pasan a estar listos por sí solos.
- Datos perdidos o dañados: restaura desde tu copia de seguridad y conserva la KEK con la que se sellaron las claves de la copia ([Gestión de la KEK](key-management.md)).

<!-- source: myprocessrestarting bd5fe2b3a64c -->
### MyProcessRestarting

Un proceso se reinició 3 veces en una hora.

Comprueba:

- Si lo reiniciaste tú: una actualización o un cambio de la configuración reinicia el servicio. Un reinicio planificado registra `shutting down` en `INFO` y luego `starting` con la nueva `version`; una caída no registra ninguno de los dos antes. Silencia la alerta durante ese trabajo, como en [el modo de mantenimiento](#prometheus-and-alertmanager).
- El motivo del reinicio según la plataforma: `OOMKilled` (memoria), una sonda de actividad fallida o el código de salida.
- Las últimas líneas de registro antes de cada reinicio, en busca de un panic o de un error fatal de configuración.

Soluciona:

- Sin memoria: define `GOMEMLIMIT` en torno al 90% del límite de memoria del contenedor, o da más memoria al contenedor ([MyMemoryNearLimit](#mymemorynearlimit)).
- Un panic: infórmalo con las líneas de registro que lo rodean.
- El registro dice que la base de datos pertenece a otro `host` o `account_domain`: define en la configuración los valores registrados, o apunta `database_url` a la base de datos correcta. Estos valores no se pueden cambiar ([Settings you cannot change later](production-checklist.md#settings-you-cannot-change-later)).

<!-- source: mymemorynearlimit e131a182d9bd -->
### MyMemoryNearLimit

El runtime de Go usa más del 90% de `GOMEMLIMIT`. Cerca del límite, el recolector de basura se ejecuta con mucha más frecuencia, lo que cuesta CPU y latencia,
y pasado el límite la plataforma puede terminar el proceso. Esta alerta necesita `GOMEMLIMIT`: mientras la consulta `go_memory_limit_bytes` no devuelva nada, la variable no está definida y la alerta nunca se dispara.
Defínela o vigila en su lugar las métricas de memoria del contenedor.

**Comprueba** `http_server_active_requests` y los flujos abiertos (`my_stream_connections`), y si la memoria sigue creciendo mientras la carga se mantiene estable (una fuga).

**Soluciona** aumentando la memoria del contenedor y `GOMEMLIMIT` con ella, o ejecutando más procesos. Informa de un crecimiento constante que no siga la carga.

<!-- source: mydbpoolsaturated a737e35a86f5 -->
### MyDBPoolSaturated

Más del 90% de las conexiones de base de datos de un proceso están en uso. Pronto las peticiones esperarán una conexión (`MyDBPoolWaiting`).

**Comprueba** si el tráfico creció o las consultas se volvieron más lentas (el registro de consultas lentas de la base de datos, `my_adapter_operation_duration_seconds`).

Soluciona:

- Aumenta el tamaño del pool en `database_url` (en PostgreSQL, `pool_max_conns`), manteniendo el total de todos los procesos por debajo del límite de conexiones de la base de datos.
- Pon un agrupador de conexiones delante de la base de datos si la comparten muchos procesos.

<!-- source: mydbpoolwaiting 47555dce25fd -->
### MyDBPoolWaiting

El trabajo espera más de 50 ms de media una conexión libre con la base de datos, o dejó de esperar tras [`database_acquire_timeout`](../reference/configuration.md#database_acquire_timeout) (los timeouts son solo de PostgreSQL): las peticiones responden `503` y los trabajos se ejecutan de nuevo más tarde.

**Comprueba** que la propia base de datos no ha alcanzado su límite de conexiones y si `db_client_connection_count` de `used` se mantiene cerca del máximo:

- Sí: el pool es demasiado pequeño o las consultas lo retienen. Sigue [MyDBPoolSaturated](#mydbpoolsaturated).
- Es bajo y `MyDBPoolSaturated` no se activa: mucho trabajo empieza en el mismo momento, y un `pool_max_conns` mayor no lo resuelve. Busca sentencias lentas en el registro de consultas lentas de la base de datos y reduce [`worker_job_concurrency`](../reference/configuration.md#worker_job_concurrency) si las esperas siguen a los trabajos.

<!-- source: mydatabasestoragelarge 2dd93b626b08 -->
### MyDatabaseStorageLarge

La base de datos ocupa más de lo que habías previsto. `my_db_size_bytes` es el tamaño de las tablas y los índices del esquema PostgreSQL de la instancia (los límites de almacenamiento
de los proveedores cuentan toda la base de datos) o del archivo SQLite (sin contar su registro de escritura anticipada). Esto es crecimiento, no un fallo. Define el umbral de la regla con un margen por debajo del límite de almacenamiento
de tu plan de base de datos, o del volumen que contiene el archivo SQLite, que también debe dejar espacio para el registro de escritura anticipada y para las copias de seguridad.

Soluciona:

- Amplía el plan o el volumen.
- Las publicaciones remotas se eliminan tras la configuración de la instancia `remote_status_retention_days`; reducirlo ralentiza el crecimiento.
- Las filas eliminadas liberan espacio que ambas bases de datos reutilizan, pero el tamaño rara vez baja: PostgreSQL conserva el espacio de sus tablas, y SQLite conserva las páginas
  libres en el archivo hasta un `VACUUM` (ejecútalo con `sqlite3` con el servidor detenido).

<!-- source: myfiledescriptorsnearlimit 8a3112c11968 -->
### MyFileDescriptorsNearLimit

El proceso tiene abiertos más del 80% de su límite de descriptores de archivo. Pasado el límite, las conexiones nuevas fallan.

**Soluciona** aumentando el límite (`ulimit -n`, el `nofile` del runtime de contenedores) o ejecutando más procesos. Comprueba `my_stream_connections` y
`http_client_open_connections` para ver qué los retiene.

<!-- source: myadaptererrors fcf1d91a0f01 -->
### MyAdapterErrors

Falla más del 5% de las operaciones de un adaptador: `kv.valkey` (Valkey), `kv.db` (la tabla KV), `blob.fs` (el directorio multimedia),
`queue.db` (la tabla de la cola) o un `stream.<backend>` (las notificaciones entre procesos).

**Comprueba** las líneas de error de ese adaptador y el servicio que hay detrás: Valkey activo y accesible, el volumen multimedia montado, con permiso de escritura y no lleno.

**Soluciona** el servicio. Las operaciones de trabajos fallidas se reintentan; las notificaciones de flujo fallidas solo retrasan las actualizaciones en directo.

<!-- source: myadapterlatencyhigh e2018325538a -->
### MyAdapterLatencyHigh

Las operaciones de un adaptador tardaron más de lo que permite su escala, en promedio durante 10 minutos: 30 s para un almacén de blobs (`blob.fs`, `blob.s3`,
`blob.gcs`), que mueve archivos completos, y 0,5 s para los demás (`kv.valkey`, `kv.db`, `queue.db`, un `stream.<backend>`), que responden en
milisegundos. En un servidor tranquilo, basta una operación por encima del umbral. Solo cuenta las operaciones hechas en la
ventana, así que un reinicio por sí solo, después del cual una operación que se ejecuta una vez por proceso aún no se ha vuelto a ejecutar, no la dispara.

Comprueba:

- `my_adapter_operation_duration_seconds` de ese adaptador por `my_operation`: una operación, o todas.
- Un almacén de blobs: el tráfico saliente del host y [MyHostTCPRetransmissionsHigh](#myhosttcpretransmissionshigh) (un enlace de subida congestionado), la
  página de estado del proveedor; con `blob.fs`, la espera de E/S del disco.
- Valkey: su CPU y `SLOWLOG GET`; los adaptadores de base de datos: [MyDBPoolWaiting](#mydbpoolwaiting) y el registro de consultas lentas de la base de datos.

Soluciona:

- La caché de multimedia remota escribe sus copias (`put`) después de la respuesta, así que ninguna petición las espera, pero comparten el enlace de subida con
  las descargas que esperan las peticiones y los trabajos. Los `put` lentos durante un pico de tráfico de federación terminan con el pico.
- Si la lentitud persiste: da más recursos al servicio que hay detrás del adaptador, o colócalo más cerca del servidor.

<!-- source: myremotemediacacheoverlimit dea5d39a7027 -->
### MyRemoteMediaCacheOverLimit

Las copias de archivos multimedia remotos se mantienen por encima de `remote_media_cache_max_bytes`. La limpieza horaria normalmente elimina las copias caducadas y las menos usadas recientemente.
Define el umbral de la regla con tu valor de `remote_media_cache_max_bytes`.

**Comprueba** en la pantalla de trabajos y en los registros los fallos de los trabajos de limpieza, y `MyAdapterErrors` para el almacenamiento de blobs.

**Soluciona** la causa de los fallos, o reduce el tamaño de la caché o la política de archivos multimedia remotos de la instancia.

<!-- source: mymediastoragelarge ff5e5906636c -->
### MyMediaStorageLarge

Los archivos multimedia ocupan más de lo que habías previsto. Esto es crecimiento, no un fallo. Define el umbral de la regla con lo que permitan tu plan de almacenamiento o tu presupuesto.

**Soluciona** ampliando el plan o el presupuesto, o reduciendo los límites de subida (`media_max_image_bytes`, `media_max_av_bytes`).

<!-- source: myemailfailing f7a0c64c5c60 -->
### MyEmailFailing

Hubo trabajos de correo electrónico que fallaron definitivamente en la última hora: verificación, restablecimiento de contraseña, avisos de contraseña, notificaciones o los correos de cierre.
Los usuarios que esperan un correo de verificación o de restablecimiento no pueden terminar.

**Comprueba** la pantalla de trabajos filtrada por los tipos de trabajo de correo (terminan en `_email`) y los últimos errores. [Envío de correo electrónico](email.md#look-at-send-failures)
enumera los errores y lo que significan.

Soluciona:

- Host, puerto o credenciales de SMTP incorrectos, o un problema de cuenta o de permisos de SES: corrígelo y después vuelve a ejecutar los trabajos fallidos.
  Los correos de verificación y de restablecimiento más antiguos que la vida útil de su enlace se completan sin enviarse cuando se reintentan, así que pide a esos usuarios que soliciten uno nuevo.
- Las direcciones rechazadas de forma definitiva se suprimen; no hay nada que hacer.

<!-- source: myemailretrying 40d3ed1a76f5 -->
### MyEmailRetrying

La mayoría de los envíos de correo electrónico fallan y esperan un reintento: el servidor de correo no es accesible, rechaza el inicio de sesión o limita la frecuencia. Los reintentos duran unos 15 minutos para
los correos transaccionales y unas 4 horas para las notificaciones antes de fallar definitivamente. Sigue [MyEmailFailing](#myemailfailing) antes de que lo hagan.

<!-- source: cost-and-budget 5a63bdd2754d -->
### Costos y presupuesto

El servidor no avisa sobre los costos. Define un presupuesto con alertas en el proveedor, que ve primero los cargos:

- AWS: un presupuesto de costos de AWS Budgets con alertas, por ejemplo, al 80% y al 100% del importe mensual, filtrado por la etiqueta de asignación de costos de este servidor.
- Google Cloud: un presupuesto de Cloud Billing para el proyecto, con umbrales de alerta al 50%, al 90% y al 100%. Las notificaciones del mismo presupuesto pueden alimentar la
  importación de costos ([Importar los cargos de uso de la nube](billing-import.md)).

Los cargos importados y la estimación del mes hasta la fecha aparecen en Administración → Costos → Importaciones de facturación. Las importaciones fallidas se registran allí y las reintenta la siguiente importación diaria;
[`MyBillingImportFailing`](#mybillingimportfailing) te avisa antes de que las cifras del mes queden obsoletas.

<!-- source: mybillingimportfailing fc199aaa760f -->
### MyBillingImportFailing

La importación más reciente de los cargos de uso de una fuente de facturación falló, y ninguna importación posterior ha tenido éxito en 6 horas. Las importaciones se ejecutan una vez al día; la limitación de tasa y
la falta de disponibilidad se reintentan en cuestión de horas, y los demás fallos esperan a la importación del día siguiente, así que la pantalla de costes muestra cifras más antiguas hasta entonces.

Comprueba:

- Administración → Costes → Importaciones de facturación: la última importación de la fuente y su error.
- `my_billing_imports_total{my_outcome="failed"}` por `error_type`, o la línea de registro `WARN` cuyo `msg` es `billing import failed`, con `source` y
  `error_kind`. [Importar los cargos de uso en la nube](billing-import.md) enumera los tipos y cómo arreglar cada uno.

Arréglalo:

- Corrige la causa (permisos, la exportación de facturación, el tope de solicitudes) y luego pulsa «Importar ahora» en Administración → Costes e ingresos → Importaciones de facturación en lugar de esperar al día siguiente.

Sin Prometheus (Cloud Run con `metrics_exporter = none`), crea en su lugar una alerta basada en registros sobre la línea `billing import failed`.

<!-- source: mytlscertificateexpiring 04321a12c086 -->
### MyTLSCertificateExpiring

Un proceso sirve un certificado que caduca en menos de 7 días. Con `tls = acme` el servidor renueva un certificado cuando le queda cerca de un tercio de su
vida, semanas antes de que caduque, así que esto significa que las renovaciones han fallado durante mucho tiempo, o que el proceso no cargó el certificado
renovado. Con `tls = files` significa que nada renovó los archivos.

Comprueba:

- La etiqueta `instance`: cuando otros procesos sirven un certificado más reciente para el mismo host, solo este proceso conservó el antiguo.
- `my tls status`: el certificado actual del host, cuándo se renueva y los últimos pedidos con sus errores.
- Las líneas de registro `the TLS certificate could not be obtained` con el motivo.

Arréglalo:

- Corrige la causa de los pedidos fallidos (consulta [MyTLSOrdersFailing](#mytlsordersfailing)) y luego ejecuta `my tls renew -host <host>` para pedirlo de inmediato
  en lugar de esperar al siguiente pedido.
- Un proceso que conserva un certificado antiguo mientras la base de datos tiene uno más reciente lo carga en 5 minutos; reinícialo si no lo hace.
- Con `tls = files`, renueva los archivos con la herramienta que los escribe (certbot); el servidor los carga en un minuto.

<!-- source: mytlsordersfailing a344584cde47 -->
### MyTLSOrdersFailing

Los últimos 3 o más pedidos del certificado de un host no obtuvieron ninguno. Tras el tercer fallo el servidor espera 100 minutos, y después un día,
entre pedidos, para mantenerse dentro de los límites de la autoridad de certificación. Mientras tanto el certificado actual sigue en servicio.

Comprueba:

- `my tls status`: los fallos y el error de cada pedido. Un error `rejectedIdentifier`, `dns`, `connection` o `unauthorized` significa que la
  autoridad de certificación no pudo llegar al servidor con su nombre; `rateLimited` significa que se alcanzaron sus límites.
- Que `host` resuelva al servidor, y que los puertos 443 y 80 sean accesibles desde internet.

Arréglalo:

- Corrige la causa y luego ejecuta `my tls renew -host <host>`: pide de inmediato sin esperar.

<!-- source: myhostexporterdown 67087535d498 -->
### MyHostExporterDown

Prometheus no puede consultar el node exporter, así que las alertas del host de abajo no pueden saltar.

**Comprueba** `systemctl status prometheus-node-exporter` y su registro (`journalctl -u prometheus-node-exporter`).

**Soluciona** iniciándolo de nuevo (`sudo systemctl restart prometheus-node-exporter`), o ejecuta otra vez el playbook.

<!-- source: myhostdiskalmostfull 2de7c1e5c168 -->
### MyHostDiskAlmostFull

Un sistema de archivos del host tiene libre menos del 10 % de su espacio. Cuando el disco se llena, PostgreSQL o SQLite dejan de escribir y
el servidor falla.

Comprueba:

- `sudo du -xh --max-depth=2 <mountpoint> | sort -h | tail`: qué ocupa el espacio.
- La base de datos (`my_db_size_bytes`), los archivos multimedia del directorio de datos, los registros (`journalctl --disk-usage`) y los
  archivos que las actualizaciones dejan en el directorio de copias de seguridad (`/var/backups/my` con el playbook de Ansible, que conserva por defecto los
  de las últimas 3 actualizaciones).

Soluciona:

- Borra los archivos de actualizaciones antiguas y los volcados que ya no necesites, y reduce el journal (`sudo journalctl --vacuum-size=500M`).
- Acorta la retención del contenido multimedia remoto ([MyRemoteMediaCacheOverLimit](#myremotemediacacheoverlimit)), o amplía el disco.

<!-- source: myhostdiskfillingup fe9bd5c6744e -->
### MyHostDiskFillingUp

Al ritmo de las últimas 6 horas, un sistema de archivos se llena en menos de un día. Sigue [MyHostDiskAlmostFull](#myhostdiskalmostfull) antes de que salte.

<!-- source: myhostmemorylow f3e5eec75f45 -->
### MyHostMemoryLow

Queda disponible menos del 10 % de la memoria del host. Más adelante, el kernel mata un proceso, a menudo el mayor: PostgreSQL, Valkey o el servidor.

**Comprueba** con `top` o `ps aux --sort=-rss | head` qué proceso retiene la memoria y si sigue creciendo mientras la carga es estable.

**Soluciona** dando más memoria al host, definiendo `maxmemory` en Valkey ([MyValkeyMemoryNearMax](#myvalkeymemorynearmax)) o reduciendo
`shared_buffers` y `work_mem` de PostgreSQL. Informa de un proceso del servidor que no deje de crecer.

<!-- source: myhostoomkill 38d8f10af26e -->
### MyHostOOMKill

El kernel mató un proceso porque el host se quedó sin memoria. En un host sin swap, un pico de memoria llega a ese punto en segundos, antes de que
`MyHostMemoryLow` se haya mantenido 15 minutos. systemd reinicia los servicios que mató; la alerta desaparece 15 minutos después.

**Comprueba** `sudo journalctl -k -g 'Killed process'`: qué proceso mató el kernel y cuánta memoria retenía. `systemctl --failed`
muestra un servicio que no volvió.

**Soluciona** como en [MyHostMemoryLow](#myhostmemorylow). Un archivo de swap hace que un pico ralentice el host en lugar de matar un proceso.

<!-- source: myhostsystemdunitfailed 7c4e1bc558ec -->
### MyHostSystemdUnitFailed

Una unidad de systemd está en estado failed: se cayó y dejó de reiniciarse, o falló un servicio oneshot, como el trabajo de un timer.

**Comprueba** `systemctl --failed` y `journalctl -u <unit>`.

**Soluciona** la causa que indique el registro y luego `sudo systemctl restart <unit>`, o `sudo systemctl reset-failed <unit>` para una unidad que ya no necesites.

<!-- source: myhosttcpretransmissionshigh 170d6a63af0f -->
### MyHostTCPRetransmissionsHigh

El host volvió a enviar más del 15 % de sus segmentos TCP en 10 minutos; un día normal se queda en torno al 2 %. Los segmentos se pierden por el camino: el
enlace de subida está saturado, o una red de la ruta los descarta. Las descargas de contenido remoto, las entregas y las escrituras de blobs se ralentizan o agotan el tiempo de espera.
Ningún estándar publicado da un umbral: el 15 % es unas diez veces un día normal, cuyos picos cortos lo superan durante uno o dos minutos.

Comprueba:

- El tráfico del host (`node_network_transmit_bytes_total`, `node_network_receive_bytes_total`) frente al ancho de banda de tu plan.
- Lo que se ejecutaba al mismo tiempo: los trabajos de federación en la cola (un pico de servidores remotos nuevos, un relay), las descargas salientes
  (`http_client_request_duration_seconds_count` por `error_type`) y las escrituras de blobs ([MyAdapterLatencyHigh](#myadapterlatencyhigh)).
- `ss -ti`: las retransmisiones de cada conexión, para ver si van a un mismo destino.

Soluciona:

- Un pico que termina solo no necesita nada. Uno que se repite necesita más ancho de banda, o menos trabajos a la vez
  ([`worker_job_concurrency`](../reference/configuration.md#worker_job_concurrency)).
- Las pérdidas hacia un mismo destino están en su red o en la ruta hacia él, no en este host.

<!-- source: mypostgresexporterdown 192c5740c3d6 -->
### MyPostgresExporterDown

Prometheus no puede consultar el exporter de PostgreSQL, o el exporter no puede llegar a PostgreSQL (`pg_up` vale 0). Mientras tanto, las alertas de PostgreSQL de abajo no pueden
saltar.

Comprueba:

- `systemctl status postgresql postgres-exporter` y `journalctl -u postgres-exporter`: PostgreSQL caído, o una conexión rechazada.
- Cuando PostgreSQL está caído, el servidor tampoco está listo ([MyNotReady](#mynotready)).

Soluciona:

- Inicia lo que se detuvo. Si el registro dice que el rol `prometheus` no puede conectarse, ejecuta otra vez el playbook, que lo crea.

<!-- source: mypostgresconnectionshigh 9142411fd2b0 -->
### MyPostgresConnectionsHigh

Se usa más del 80 % de `max_connections` de PostgreSQL. En el límite, las conexiones nuevas fallan y, con ellas, las solicitudes y los trabajos del servidor.

**Comprueba** con `SELECT usename, application_name, state, count(*) FROM pg_stat_activity GROUP BY 1, 2, 3 ORDER BY 4 DESC;` como `postgres`
qué procesos retienen las conexiones y cuántas están inactivas.

**Soluciona** reduciendo `pool_max_conns` en `database_url` para que los procesos juntos se queden por debajo del límite
([MyDBPoolSaturated](#mydbpoolsaturated)), o subiendo `max_connections` y reiniciando PostgreSQL.

<!-- source: mypostgresdeadlocks ff778cbfa613 -->
### MyPostgresDeadlocks

PostgreSQL detectó más de 5 deadlocks en una hora. Cancela una transacción de cada uno, así que una solicitud responde un error o un trabajo se ejecuta de nuevo más tarde.

**Comprueba** el registro de PostgreSQL (`/var/log/postgresql/` en Debian y Ubuntu): cada deadlock enumera las sentencias implicadas.

**Soluciona** informando de las sentencias junto con la versión del servidor. Los deadlocks ocasionales bajo carga se reintentan y no requieren ninguna acción.

<!-- source: mypostgreslongtransaction ece7398d6c64 -->
### MyPostgresLongTransaction

Una transacción lleva abierta más de una hora. Retiene el autovacuum, así que las tablas se hinchan, y puede mantener bloqueos que otros esperan.

**Comprueba** `SELECT pid, usename, application_name, state, now() - xact_start AS age, query FROM pg_stat_activity ORDER BY xact_start LIMIT 5;` como `postgres`.

**Soluciona** terminando una sesión que no necesites con `SELECT pg_terminate_backend(<pid>);`. Un `pg_dump` largo de la copia de seguridad de una actualización termina por sí solo.
Informa de una consulta del servidor que siga abierta.

<!-- source: myvalkeyexporterdown 8b68f1df57c3 -->
### MyValkeyExporterDown

Prometheus no puede consultar el exporter de Valkey, o el exporter no puede llegar a Valkey (`redis_up` vale 0). Mientras tanto, las alertas de Valkey de abajo no pueden saltar.

**Comprueba** `systemctl status valkey-server prometheus-redis-exporter` y `journalctl -u prometheus-redis-exporter`. Cuando Valkey está caído, las operaciones
KV del servidor también fallan ([MyAdapterErrors](#myadaptererrors)).

**Soluciona** iniciando lo que se detuvo. Si al exporter se le deniega el acceso al socket, ejecuta otra vez el playbook, que añade el usuario `prometheus` al grupo `valkey`.

<!-- source: myvalkeymemorynearmax fa8c65f31b70 -->
### MyValkeyMemoryNearMax

Valkey usa más del 90 % de su `maxmemory`. En el límite, expulsa claves o rechaza escrituras, según su `maxmemory-policy`. Esta alerta
necesita `maxmemory`, que Valkey deja sin definir por defecto; sin él, vigila la memoria del host ([MyHostMemoryLow](#myhostmemorylow)).

**Comprueba** el panel **Valkey**: si la memoria sigue el tráfico o crece sin parar, y el número de claves.

**Soluciona** subiendo `maxmemory` en `/etc/valkey/valkey.conf` dentro de la memoria del host, y reinicia Valkey; con el rol de
Ansible, sube `my_valkey_maxmemory` ([Valkey y Meilisearch](deploy-ansible.md#valkey-and-meilisearch)).

<!-- source: myvalkeyevicting ca029276acea -->
### MyValkeyEvicting

Valkey elimina claves para mantenerse por debajo de `maxmemory`. El servidor guarda allí sus límites de tasa y la memoria de las obtenciones fallidas, así que una clave
expulsada olvida antes de tiempo un límite o un fallo. Sigue [MyValkeyMemoryNearMax](#myvalkeymemorynearmax).

<!-- source: myvalkeyrejectingconnections a1a306cf7209 -->
### MyValkeyRejectingConnections

Valkey rechazó conexiones en `maxclients`, así que fallaron las operaciones KV y de streams del servidor.

**Comprueba** `sudo valkey-cli -s /run/valkey/valkey-server.sock info clients`, y cuántos procesos del servidor se ejecutan.

**Soluciona** subiendo `maxclients` en `/etc/valkey/valkey.conf` y reiniciando Valkey, o busca el proceso que filtra conexiones.

<!-- source: telling-users-about-an-incident e8cb0ca13fe8 -->
## Informar a los usuarios de una incidencia

1. **Confirma recepción** de la alerta para que los demás de guardia sepan que alguien se está ocupando.
2. **Publica en la página de estado** (`status_page_url`, consulta [Vigilar el servidor desde fuera](monitoring.md#a-status-page)) en cuanto haya usuarios afectados:
   qué está roto, desde cuándo y cuándo volverás a publicar. La página de estado sigue siendo accesible cuando este servidor no lo es, y el cliente web enlaza a ella.
3. **Publica un anuncio** si los usuarios aún pueden llegar al servidor (degradado, no caído): Administración → Anuncios, escribe el texto y publícalo.
   Los anuncios aparecen sobre la línea de tiempo de inicio de todos. Usa en su lugar el modo de mantenimiento con un `maintenance_message` si el servidor debe detenerse.
4. **Actualiza** ambos a la hora que prometiste, aunque no haya cambiado nada.
5. **Cierra**: marca la incidencia como resuelta en la página de estado, retira el anuncio (o publica un breve seguimiento) y anota lo que ocurrió
   y lo que cambiaste mientras lo tienes fresco.
