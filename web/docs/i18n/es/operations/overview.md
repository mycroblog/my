<!-- source: overview-of-a-mycroblog-server ce703d24935f -->
# Visión general de un servidor de mycroblog

La primera página que conviene leer antes de poner en marcha un servidor. mycroblog es un microblog que federa con el
resto del fediverso mediante ActivityPub; `my` es su software de servidor, un único binario que contiene el servidor, el
procesador de trabajos, el cliente web y los comandos que se ocupan de ellos. Esta página muestra de qué se compone un
servidor, qué eliges mediante la configuración, cómo un servidor pequeño crece hasta uno grande y qué leer a
continuación.

<!-- source: what-a-server-is-made-of 51fb6c4e4a24 -->
## De qué se compone un servidor

![La arquitectura de un servidor de mycroblog: los clientes llegan a los procesos my por HTTPS; los procesos usan las partes elegidas por configuración y los servicios externos al servidor que activas. Las secciones de abajo describen cada parte.](images/architecture.svg)

De arriba abajo en el diagrama:

- **Quién se conecta.** Las personas usan el cliente web en su navegador (puede instalarse como aplicación), las aplicaciones y los bots usan la
  API de cliente, y otros servidores del fediverso entregan y obtienen publicaciones por ActivityPub. Todos llegan al servidor por
  HTTPS.
- **Delante del servidor.** Por defecto `my` habla HTTP sin cifrar, así que un proxy inverso o un balanceador de carga termina HTTPS delante de él.
  En una sola máquina, `my` puede servir HTTPS por sí mismo en su lugar ([servir HTTPS desde el servidor](running.md#serving-https-from-the-server)).
  Una CDN delante de los archivos multimedia es opcional.
- **Los procesos `my`.** Cada proceso ejecuta `my serve`, y su [`role`](../reference/configuration.md#role) dice lo que
  ejecuta: `web` el servidor HTTP, `worker` el worker de jobs, que entrega publicaciones, obtiene de otros servidores, envía correo,
  procesa multimedia y ejecuta los jobs periódicos, y `all`, el valor predeterminado, ambos en un solo proceso.
- **Las partes que eliges.** Cada parte en el centro del diagrama tiene un ajuste que elige su adaptador, enumerado en
  [la sección siguiente](#parts-you-choose-by-configuration).
- **Servicios externos al servidor.** El CAPTCHA, el chat de voz, los pagos, los plugins y la importación de costes de la nube permanecen desactivados
  hasta que los configuras, y el servidor llama entonces al servicio que nombras.

<!-- source: parts-you-choose-by-configuration 28ec5643412a -->
## Partes que eliges por configuración

Cada parte es un ajuste de la [referencia de configuración](../reference/configuration.md), definido en un archivo TOML o como
variable de entorno (`MY_` y la clave en mayúsculas, como `MY_DATABASE`). La primera opción de cada lista es el valor predeterminado.
Donde una parte guarda datos, elígela antes del primer arranque: los datos no se mueven solos cuando cambia el ajuste.

| Parte | Ajuste | Opciones | Sigue leyendo |
| --- | --- | --- | --- |
| Base de datos | [`database`](../reference/configuration.md#database) | `sqlite` (un archivo), `postgres` (PostgreSQL y servicios compatibles) | [Base de datos](database.md), [copia de seguridad](backup.md) |
| Cola de jobs | [`queue`](../reference/configuration.md#queue) | `db` (una tabla en la base de datos), `inline` (ejecuta cada job de inmediato en el mismo proceso, para pruebas y desarrollo), `cloudtasks` (Google Cloud Tasks despierta al servidor para cada job; necesita PostgreSQL) | [La cola de jobs](running.md#the-job-queue-and-failed-dead-jobs) |
| Almacén clave-valor, para cachés, límites de tasa y las respuestas guardadas durante un día para escrituras reenviadas | [`kv`](../reference/configuration.md#kv) | `db` (una tabla en la base de datos), `memory` (cada proceso por su cuenta), `valkey` (Valkey u otro servidor con protocolo Redis, compartido por todos los procesos) | [`kv`](../reference/configuration.md#kv) |
| Almacenamiento de multimedia | [`blob`](../reference/configuration.md#blob) | `fs` (un directorio), `s3` (Amazon S3, Cloudflare R2, MinIO, Garage y otros almacenes compatibles con S3), `gcs` (Google Cloud Storage) | [Archivos de Docker Compose](running.md#docker-compose-files), [copia de seguridad de la multimedia](backup.md#media-in-a-bucket) |
| Procesamiento de multimedia | [`media_image`](../reference/configuration.md#media_image), [`media_video`](../reference/configuration.md#media_video), [`media_audio`](../reference/configuration.md#media_audio), uno para cada tipo de archivo | `native` (en el servidor), `plugin` (un plugin tuyo convierte los archivos de ese tipo) | [Convertir multimedia](plugins.md#converting-media) |
| Stream en tiempo real entre procesos | [`stream`](../reference/configuration.md#stream) | `hub` (dentro de un proceso), `postgres` (`LISTEN` / `NOTIFY`), `valkey`, `nats` (NATS básico), `sns` (Amazon SNS y SQS), `pubsub` (Google Cloud Pub/Sub) | [`stream`](../reference/configuration.md#stream) |
| Gestor de claves, que cifra las claves privadas de las cuentas | [`key_manager`](../reference/configuration.md#key_manager) | `local` (una clave de cifrado de claves que guardas tú), `gcpkms` (Google Cloud KMS), `awskms` (AWS KMS), `plugin` | [Gestionar la clave](key-management.md) |
| Correo | [`mail`](../reference/configuration.md#mail) | `none`, `smtp`, `ses` (Amazon SES), `plugin` | [Enviar correo](email.md) |
| CAPTCHA | [`captcha`](../reference/configuration.md#captcha) | `none`, `turnstile` (Cloudflare Turnstile), `hcaptcha`, `recaptcha` (Google reCAPTCHA v2) | [CAPTCHA](captcha.md) |
| Chat de voz | [`voice`](../reference/configuration.md#voice) | `off`, `p2p` (de navegador a navegador), `sfu` (los nodos multimedia del servidor), cada uno con TURN de `voice_turn`: `none`, `coturn` o `cloudflare` | [Chat de voz](voice.md) |
| Pagos de mecenas | [`payments`](../reference/configuration.md#payments) | `none`, `stripe`, `payjp` (PAY.JP) | [Mecenas](supporters.md), [Stripe](payments-stripe.md), [PAY.JP](payments-payjp.md) |
| Plugins | `plugin_<kind>_address` | ninguno por defecto; una dirección para cada tipo: `translator`, `search`, `billing`, `exchange_rate`, `mailer`, `media_image`, `media_video`, `media_audio`, `key_manager` y los hooks de decisión `inbound.status`, `local.status`, `inbound.follow`, `signup.check`, `media.check`, `inbound.actor`, `local.profile` | [Plugins](plugins.md), [hooks de decisión](decision-hooks.md) |
| Traducción de publicaciones | `translator_<provider>_*`, [`plugin_translator_address`](../reference/configuration.md#plugin_translator_address) | ninguno (solo la traducción del propio navegador); `libretranslate`, `deepl`, `google` (Google Cloud Translation), `aws` (Amazon Translate) o un plugin tuyo delante del servicio que elijas | [Traducir publicaciones](translation.md), [un plugin traductor](plugins.md#translating-posts) |
| Búsqueda de texto completo de publicaciones | [`search`](../reference/configuration.md#search) | `none`; o `elasticsearch`, `opensearch` o `meilisearch` ([motores de búsqueda](search-engines.md)); o `plugin`, un plugin tuyo delante de otro motor | [Búsqueda de texto completo](search.md), [un plugin de búsqueda](plugins.md#searching-posts) |
| CDN para multimedia | [`media_origin`](../reference/configuration.md#media_origin) | sin definir (el servidor sirve la multimedia desde su propio origen), o el origen de tu CDN | [Servir multimedia mediante una CDN](cdn.md) |
| Costes de la nube | [`billing_sources`](../reference/configuration.md#billing_sources) | ninguno, o cualquiera de `aws` (AWS Cost Explorer), `gcp` (la exportación de facturación o el presupuesto de Google Cloud), `cloudflare` (los cargos de uso de Cloudflare), `plugin` | [Importar los costes de la nube](billing-import.md) |
| Tipos de cambio | [`exchange_rates`](../reference/configuration.md#exchange_rates) | `native` (los introducen las personas que gestionan las finanzas), o `plugin` (se obtienen cada día) | [Plugins](plugins.md) |
| Registros | [`logs_exporter`](../reference/configuration.md#logs_exporter) | `stderr` (líneas JSON), `gcp` (las mismas líneas con los campos de Cloud Logging), `otlp` (OpenTelemetry) | [Iniciar el servidor](running.md#start-the-server) |
| Métricas | [`metrics_exporter`](../reference/configuration.md#metrics_exporter) | `none`, `prometheus`, `otlp` (OpenTelemetry), `emf` (CloudWatch) | [Métricas](running.md#metrics), [alertas](alerts.md) |
| Trazas | [`traces_exporter`](../reference/configuration.md#traces_exporter) | `none`, `otlp` | [Trazas](running.md#traces) |
| Informes de errores | [`errors_exporter`](../reference/configuration.md#errors_exporter) | `none` (solo la línea de registro y los grupos de errores), `sentry` (Sentry, GlitchTip, Datadog), `otlp` | [Informe de errores](error-reporting.md) |

El binario publicado y la imagen de contenedor contienen todos los adaptadores de la tabla.

`my config check` informa de todos los problemas de la configuración a la vez, antes de que inicies el servidor
([lista de comprobación de producción](production-checklist.md)).

<!-- source: from-a-small-server-to-a-large-one 35ab62eb814c -->
## De un servidor pequeño a uno grande

![Tres pasos de un servidor pequeño a uno grande: un proceso con SQLite y el sistema de archivos, luego PostgreSQL y almacenamiento de objetos detrás de una CDN, y luego procesos web y worker separados con un broker de streams. La lista de abajo describe cada paso.](images/growth.svg)

1. **Empieza pequeño.** Un proceso con `role = all`, con SQLite, con la multimedia en el sistema de archivos y los valores predeterminados para
   el resto: la cola y el almacén clave-valor en la base de datos, y el stream en tiempo real dentro del proceso. Los archivos de Docker
   Compose de `deploy/docker` inician esta configuración en una máquina ([desplegar con Docker Compose](deploy-docker-compose.md)).
   Sirve para un servidor personal o pequeño. `stream = hub` llega solo al proceso en el que se ejecuta, así que esta configuración se queda en un
   proceso.
2. **Saca los datos.** PostgreSQL para la base de datos, un bucket compatible con S3 o Google Cloud Storage para la multimedia,
   y una CDN delante de la multimedia. El servidor sigue siendo un proceso, pero ya no depende de un disco, y los
   procesos del paso siguiente pueden compartir los datos. Decide esto antes del primer arranque si puedes: mover los datos
   desde SQLite y el sistema de archivos después es un trabajo aparte ([qué copiar](backup.md#what-to-back-up) enumera
   lo que hay que mover).
3. **Escala horizontalmente.** Ejecuta procesos con `role = web` para las solicitudes y `role = worker` para los jobs, tantos como necesite cada
   uno, y divide los workers por tipo de job ([dividir los workers](running.md#splitting-workers-by-job-type)).
   Con más de un proceso, el stream en tiempo real necesita un broker que llegue a todos los procesos (`postgres`, `valkey`,
   `nats`, `sns` o `pubsub`), y el almacén clave-valor debería compartirse (`db` o `valkey`), ya que `memory` mantiene separados los límites
   de tasa y las respuestas a escrituras reenviadas de cada proceso. `postgres` no necesita nada más, pero serializa
   cada `NOTIFY` al confirmar la transacción; `valkey` envía todas las señales por un solo canal, que un clúster de Valkey no reparte;
   `nats` sirve para muchos procesos, ya que un clúster de NATS reparte la difusión entre sus nodos. La cola de jobs permanece en
   PostgreSQL, o pasa a Google Cloud Tasks ([Cloud Tasks](running.md#cloud-tasks)).

<!-- source: ways-to-deploy 29f149be6aef -->
## Formas de desplegar

- **[Docker Compose](deploy-docker-compose.md)** en una máquina: el primer paso, o el segundo con PostgreSQL y un bucket.
- **[Ansible](deploy-ansible.md)** en un VPS sin contenedores: el binario de la versión como servicio de systemd.
- **[Google Cloud](deploy-google-cloud.md)**: `role = all` en Cloud Run, PostgreSQL como Neon, multimedia en Cloud Storage, Cloud
  Tasks para los jobs y Pub/Sub para el stream, sin ninguna instancia en ejecución mientras nadie usa el servidor.
- **[AWS](deploy-aws.md)**: `role = all` en ECS Fargate, PostgreSQL como Neon, multimedia en S3, los jobs en la base de datos y SNS
  para el stream.

En ambas nubes un módulo de OpenTofu crea todo el despliegue: [Desplegar con OpenTofu](deploy-opentofu.md) tiene los pasos que comparten.

<!-- source: where-to-go-next 48f37c91b820 -->
## A dónde ir a continuación

Lee las guías para operadores en este orden:

1. **Primeros pasos:** [ejecuta el servidor](running.md) y [despliégalo](#ways-to-deploy), y repasa después la [lista de comprobación para producción](production-checklist.md) antes de abrirlo a los usuarios.
2. **Configura la instancia:** sus [configuraciones](instance-settings.md), el [registro](registration.md), los [proveedores de inicio de sesión externos](login-providers.md), el [correo electrónico](email.md), [CAPTCHA](captcha.md), [la CDN](cdn.md), las [vistas previas de enlaces](link-previews.md) y los [motores de búsqueda y rastreadores de IA](crawlers.md).
3. **Activa funciones:** la [moderación](moderation.md), los [relés](relays.md), los [webhooks](webhooks.md), los [complementos](plugins.md) y los [ganchos de decisión](decision-hooks.md), el [chat de voz](voice.md), la [búsqueda de texto completo](search.md), los [mecenas](supporters.md) y sus pagos, y la [importación de costos de la nube](billing-import.md).
4. **Mantenlo en el día a día:** la [monitorización](monitoring.md), las [alertas](alerts.md), los [informes de errores](error-reporting.md), el [mantenimiento](maintenance.md), la [copia de seguridad](backup.md), [la base de datos](database.md), [la clave de cifrado de claves](key-management.md) y los [administradores y roles](admin-cli.md).
5. **Aspectos legales y cierre:** las plantillas de [política de privacidad](privacy-policy-template.md) y de [registro de tratamiento](processing-record-template.md), y [cerrar el servicio](service-closure.md).

La [referencia de configuración](../reference/configuration.md) enumera todos las configuraciones, y la [referencia de trabajos](../reference/jobs.md)
todos los trabajos que ejecutan los procesos de trabajo.
