<!-- source: deploying-on-a-vps-with-ansible 656b7d17e821 -->
# Desplegar en un VPS con Ansible

Cómo ejecutar `my` en un servidor privado virtual sin contenedores: un playbook de Ansible instala el binario de una versión
([Obtener el binario](running.md#get-the-binary)) como servicio de systemd. Los valores por defecto son la configuración más pequeña: un proceso
(`role = all`) sobre un archivo SQLite, los archivos multimedia en un directorio y HTTPS servido por el propio servidor con un certificado
de Let's Encrypt ([Servir HTTPS desde el servidor](running.md#serving-https-from-the-server)).

Necesitas:

- **El host**: Debian 13, o Ubuntu 24.04 o 26.04, en `amd64` o `arm64`, al que accedes por SSH como un usuario que puede usar `sudo`.
- **La máquina de control**: `ansible-core` 2.15 o posterior. El playbook usa solo sus módulos integrados.
- **Un dominio** cuyo DNS apunte al host, con los puertos 80 y 443 abiertos a internet.

<!-- source: start-the-server c2a20462a8a3 -->
## Iniciar el servidor

El playbook está en [`deploy/ansible`](../../deploy/ansible/site.yml) del código fuente. Tómalo de la etiqueta de la versión
que ejecutas:

```sh
git clone --depth 1 --branch v0.1.0 https://github.com/mycroblog/my.git
cd my/deploy/ansible
cp inventory.example.yml inventory.yml
# Set the host, my_version and my_host in inventory.yml, then the key encryption key:
ansible-vault encrypt_string "$(openssl rand -base64 32)" --name my_kek   # paste the output into inventory.yml
ansible-playbook site.yml --ask-vault-pass
```

Una ejecución:

1. Descarga `my_<version>_linux_<arch>.tar.gz` de `my_version` y lo comprueba con el `SHA256SUMS` de la versión. Un
   archivo que no coincide detiene la ejecución antes de instalar nada.
2. Lo descomprime en un directorio propio bajo `/opt/my/releases`, junto a las versiones instaladas antes.
3. Escribe la configuración y ejecuta `my config check` con el binario nuevo. Un problema detiene la ejecución con su salida,
   y el servidor sigue funcionando como estaba.
4. Cuando la versión no es la que se está ejecutando, ejecuta su `my upgrade`, que aplica el esquema y los pasos de actualización de
   datos, y luego apunta `/opt/my/current` a ella. En la primera ejecución esto inicializa la base de datos; en una instancia instalada
   es una [actualización](#upgrade).
5. Reinicia el servicio si algo cambió y espera hasta que `/readyz` responde `200`.

Una segunda ejecución con las mismas variables no cambia nada. El primer certificado suele llegar en el minuto siguiente al primer
inicio; hasta entonces, la ejecución sigue consultando `/readyz`, durante 5 minutos por defecto.

Guarda la clave de cifrado de claves aparte de las copias de seguridad de la base de datos además de en el vault: una base de datos restaurada la necesita
([Gestionar la clave](key-management.md)).

<!-- source: variables f810b9ea5ce9 -->
## Variables

`my_version`, `my_host` y `my_kek` son obligatorias; sin ellas la ejecución se detiene de inmediato.

| Variable | Valor por defecto | Qué es |
| --- | --- | --- |
| `my_version` | ninguno | La versión que se ejecuta, como `v0.1.0`. No existe `latest`: cada actualización es un cambio de esta variable |
| `my_host` | ninguno | El ajuste [`host`](../reference/configuration.md#host), el dominio de la instancia |
| `my_kek` | ninguno | La clave de cifrado de claves, [`kek`](../reference/configuration.md#kek). Guárdala en Ansible Vault |
| `my_config` | `{}` | Ajustes de la [referencia de configuración](../reference/configuration.md) distintos de los secretos, por sus claves, como `tls_acme_agree_terms: true`. Sustituyen a los del propio playbook |
| `my_secrets` | `{}` | Ajustes secretos por sus claves, como `mail_smtp_password` o `vapid_private_key`. Cada uno va a un archivo que solo lee el usuario del servicio, nombrado por `MY_<KEY>_FILE`. Guárdalos en Ansible Vault |
| `my_caddy` | `false` | `true` pone Caddy delante del servidor ([Caddy](#caddy)) |
| `my_caddy_media` | `true` | Con `my_caddy`: sirve también `/media/` en el host de `media_origin`, cuando no es `my_host` ([Caddy](#caddy)). `false` deja ese host a otra cosa |
| `my_garage` | `false` | `true` guarda los archivos multimedia en un bucket de Garage en el host ([Garage](#garage)) |
| `my_garage_rpc_secret`, `my_garage_secret_key` | ninguno | Con `my_garage`: 64 dígitos hexadecimales cada uno (`openssl rand -hex 32`). Guárdalos en Ansible Vault |
| `my_garage_admin_token` | ninguno | Con `my_garage`: el token de la API de administración de Garage (`openssl rand -base64 32`). Guárdalo en Ansible Vault |
| `my_garage_key_id` | ninguno | Con `my_garage`: el ID de la clave de acceso del servidor (`echo "GK$(openssl rand -hex 12)"`) |
| `my_garage_bucket` | `my-media` | El bucket de los archivos multimedia |
| `my_garage_version`, `my_garage_sha256` | `v2.6.0` y sus sumas de comprobación | La versión de Garage y el SHA-256 de su binario para `amd64` y `arm64` |
| `my_garage_dir` | `/var/lib/garage` | Los metadatos y los datos de Garage |
| `my_valkey` | `false` | `true` ejecuta `kv` y `stream` sobre Valkey en el host ([Valkey y Meilisearch](#valkey-and-meilisearch)) |
| `my_valkey_maxmemory`, `my_valkey_maxmemory_policy` | `256mb` y `noeviction` | Con `my_valkey`: el `maxmemory` de Valkey, `0` para no poner límite, y su `maxmemory-policy` ([Valkey y Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch` | `false` | `true` ejecuta la búsqueda de texto completo sobre Meilisearch en el host ([Valkey y Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch_master_key` | ninguno | Con `my_meilisearch`: la clave maestra, de al menos 16 bytes (`openssl rand -base64 32`). Guárdala en Ansible Vault |
| `my_meilisearch_version`, `my_meilisearch_sha256` | `v1.60.2` y sus sumas de comprobación | La versión de Meilisearch y el SHA-256 de su binario para `amd64` y `arm64` |
| `my_meilisearch_dir` | `/var/lib/meilisearch` | La base de datos de Meilisearch |
| `my_plugins` | `{}` | Los plugins oficiales que se instalan, cada uno con las variables de entorno de su archivo de `/etc/default` ([Plugins](#plugins)) |
| `my_sfu` | `false` | `true` ejecuta el chat de voz con el nodo multimedia propio del servidor ([Chat de voz](#voice-chat)). Necesita `my_postgres` y `my_caddy` |
| `my_sfu_public_ip` | la dirección de la ruta por defecto | La dirección pública del host, que el nodo multimedia da a los navegadores |
| `my_prometheus` | `false` | `true` instala Prometheus con las reglas de alerta ([Monitorización](#monitoring)) |
| `my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter` | `false` | `true` instala el exporter del host, de PostgreSQL o de Valkey, con sus reglas de alerta y su panel. Cada uno necesita `my_prometheus`, y los dos últimos `my_postgres` o `my_valkey` ([Monitorización](#monitoring)) |
| `my_postgres_exporter_version`, `my_postgres_exporter_sha256` | `0.21.1` y sus sumas de comprobación | La versión del exporter de PostgreSQL y el SHA-256 de su archivo para `amd64` y `arm64` |
| `my_disabled_alerts` | `[]` | Alertas que se dejan fuera, por nombre, como `MyAPILatencyHigh` ([Dejar fuera una alerta](alerts.md#leaving-an-alert-out)) |
| `my_alertmanager` | `false` | `true` instala Alertmanager, que envía las alertas según su severidad. Necesita `my_prometheus` ([Monitorización](#monitoring)) |
| `my_alertmanager_receivers` | `[]` | Cada uno `{type: email, to: [...]}` o `{type: slack, discord or webhook, url: ...}`, con `severities`, `[page, ticket]` por defecto. Guarda las URL en Ansible Vault |
| `my_alertmanager_smtp_smarthost`, `_from`, `_username`, `_password`, `_require_tls` | ninguno, y `true` | Con un receptor `email`: el servidor SMTP (`host:port`), el remitente, las credenciales si las pide y si se exige STARTTLS. Guarda la contraseña en Ansible Vault |
| `my_alertmanager_config` | ninguno | El YAML de tu propia configuración de Alertmanager, escrito en lugar de la del rol |
| `my_otlp` | `false` | `true` instala el OpenTelemetry Collector y le envía las trazas ([Monitorización](#monitoring)) |
| `my_otlp_endpoint`, `my_otlp_headers` | ninguno | A dónde reenvía el Collector las trazas por OTLP/HTTP y las cabeceras de esas solicitudes. Guarda las cabeceras en Ansible Vault |
| `my_grafana` | `false` | `true` instala Grafana con el panel, y Tempo con `my_otlp`. Necesita `my_prometheus` ([Monitorización](#monitoring)) |
| `my_grafana_admin_password` | ninguno | Con `my_grafana`: la contraseña del usuario `admin`, de al menos 12 caracteres. Guárdala en Ansible Vault |
| `my_grafana_path` | ninguno | Con `my_grafana` y `my_caddy`: una ruta de `host`, como `/grafana`, bajo la que Caddy sirve Grafana |
| `my_otelcol_version`, `my_tempo_version` y sus `_sha256` | `0.167.0`, `3.1.2` y sus sumas de comprobación | Las versiones del Collector y de Tempo, y el SHA-256 de sus paquetes para `amd64` y `arm64` |
| `my_tempo_retention` | `168h` | Cuánto tiempo conserva Tempo las trazas |
| `my_postgres` | `false` | `true` ejecuta la base de datos sobre PostgreSQL en el host en lugar de SQLite ([PostgreSQL](#postgresql)) |
| `my_postgres_version` | `18` | La versión mayor de PostgreSQL que se instala |
| `my_postgres_database` | `my` | El nombre de la base de datos |
| `my_gomemlimit` | ninguno | `GOMEMLIMIT` de cada proceso del servidor, como `512MiB` ([Límite de memoria](running.md#memory-limit-gomemlimit)). En un host sin swap, establécelo de modo que los procesos del servidor, `my_valkey_maxmemory` y la memoria de PostgreSQL quepan con margen ([Memoria](production-checklist.md#operations)) |
| `my_environment` | `{}` | Variables de entorno del servidor distintas de `MY_*`, como `GOOGLE_APPLICATION_CREDENTIALS`, `AWS_REGION` o `OTEL_EXPORTER_OTLP_ENDPOINT`. Un valor no contiene comillas simples ni saltos de línea |
| `my_credential_files` | `{}` | Archivos por nombre, escritos en `/etc/my/credentials/` y legibles solo por `my`, como la clave JSON de una cuenta de servicio de Google. Guarda su contenido en Ansible Vault |
| `my_release_url` | `https://github.com/mycroblog/my/releases/download` | De dónde se descargan los archivos y `SHA256SUMS`, para un espejo |
| `my_user` | `my` | El usuario del sistema que ejecuta el servidor |
| `my_install_dir` | `/opt/my` | Las versiones y el enlace `current` a la que se está ejecutando |
| `my_config_dir` | `/etc/my` | La configuración, el archivo de entorno y los secretos |
| `my_data_dir` | `/var/lib/my` | El directorio de trabajo, con la base de datos SQLite `my.db` y los archivos multimedia en `blobs` |
| `my_backup_dir` | `/var/backups/my` | Donde una actualización escribe el archivo de `my_data_dir` que toma primero |
| `my_keep_releases` | `3` | Cuántas versiones, y las copias de seguridad de cuántas actualizaciones, se conservan tras una actualización; `0` las conserva todas ([Actualización](#upgrade)) |
| `my_upgrade_dry_run` | `false` | `true` muestra lo que haría la actualización a `my_version` y no cambia nada más ([Actualización](#upgrade)) |
| `my_upgrade_maintenance` | `false` | `true` entra en el modo de mantenimiento para una actualización que no lo necesita ([Actualización](#upgrade)) |
| `my_upgrade_allow_destructive` | `false` | `true` ejecuta `my upgrade -allow-destructive`, para una actualización cuyo plan elimina a propósito una tabla o una columna ([Actualización](#upgrade)) |
| `my_readyz_retries` | `60` | Cuántas veces, con 5 segundos de separación, consulta la ejecución `/readyz` antes de fallar |

El playbook define `host` a partir de `my_host`, `tls = acme` y `blob_fs_dir`, y los secretos `kek` y `database_url` (el
archivo SQLite); `my_config` y `my_secrets` los sustituyen. `tls = acme` necesita `tls_acme_agree_terms: true`, con el que
aceptas los términos de la autoridad de certificación; `my config check` detiene la ejecución sin él.

Entrecomilla `"off"` y `"on"` en YAML: sin comillas, YAML los lee como booleanos, y `tls: off` falla en `my config check`.

Para probar el playbook sin gastar los límites de Let's Encrypt, empieza con su entorno de pruebas
([Certificados de una autoridad de certificación ACME](running.md#certificates-from-an-acme-certificate-authority)):

```yaml
my_config:
  tls_acme_agree_terms: true
  tls_acme_directory: https://acme-staging-v02.api.letsencrypt.org/directory
```

<!-- source: caddy faa0ba8bad82 -->
## Caddy

Con `my_caddy: true`, la ejecución instala Caddy desde [su repositorio apt](https://caddyserver.com/docs/install#debian-ubuntu-raspbian),
que sirve `host` en los puertos 80 y 443 con un certificado que obtiene y renueva por sí mismo, y pasa cada solicitud al
servidor, como hace `compose.caddy.yaml`. El servidor escucha entonces en `127.0.0.1:8080` con `tls = off`, y confía en la
dirección de cliente reenviada solo desde el loopback (`trusted_proxies`). Elige Caddy por lo que el HTTPS propio del servidor
no ofrece ([Comparación con Caddy](running.md#checks-and-running-it)); durante una actualización, Caddy sigue respondiendo en el puerto 443 con
la página de mantenimiento del servidor.

Cuando `media_origin` en `my_config` nombra otro host, como `https://media.example.org` para una
[CDN delante de los archivos multimedia](cdn.md), Caddy sirve también ese host: pasa `/media/` al servidor y responde `404` a
cualquier otra ruta. La CDN puede entonces enviar sus solicitudes con ese `Host`, como hace Cloudflare por debajo del plan Enterprise.
Caddy obtiene el certificado de ese host igual que el de `host`, así que la CDN debe pasar HTTP sin cifrar por el puerto 80 al servidor
(en Cloudflare, deja desactivado «Always Use HTTPS»). Define `my_caddy_media: false` cuando otra cosa distinta de este Caddy
sirva el host de los archivos multimedia.

<!-- source: garage 35db33ebaad8 -->
## Garage

Con `my_garage: true`, la ejecución instala [Garage](https://garagehq.deuxfleurs.fr/) como un nodo que escucha en el
loopback, como hace `compose.s3.yaml` con el perfil `garage`: descarga el binario de `my_garage_version`, comprobado
con `my_garage_sha256`, lo ejecuta como el servicio `garage`, da al nodo su rol, importa la clave del servidor, crea
el bucket y establece `blob = s3` y los ajustes `blob_s3_*`. El servidor sigue sirviendo el contenido multimedia él mismo, así que Garage
nunca es accesible desde internet. Una actualización detiene Garage un momento y archiva `my_garage_dir` como
`my-<previous>-to-<new>-garage.tar.gz`.

Una ejecución que cambia la versión de Garage archiva primero sus metadatos como `garage-<version>-meta.tar.gz` en `/var/backups/my`. Garage 2.5 y posteriores no pueden volver a una versión anterior: deja `my_garage_version` como está cuando vuelvas atrás con `my`.

Elígelo antes de la primera ejecución: el contenido multimedia no pasa por sí solo del directorio al bucket. Para un almacén
en otro lugar (Amazon S3, Cloudflare R2, MinIO, ...), deja `my_garage` en false y establece `blob: s3` y los ajustes `blob_s3_*`
en `my_config`, y `blob_s3_secret_access_key` en `my_secrets` ([`blob`](../reference/configuration.md#blob)).

<!-- source: valkey-and-meilisearch 091af286ee66 -->
## Valkey y Meilisearch

Con `my_valkey: true`, la ejecución instala Valkey desde la distribución, desactiva
su puerto TCP para que escuche solo en el socket Unix `/run/valkey/valkey-server.sock`, añade al usuario `my` al
grupo que puede usar el socket y establece `kv = valkey`, `stream = valkey` y `valkey_url`. No hay contraseña. Escribe `my_valkey_maxmemory` y `my_valkey_maxmemory_policy` en `/etc/valkey/valkey.conf`, cuyas demás líneas no toca, y reinicia Valkey cuando cambian. El límite permite que [MyValkeyMemoryNearMax](alerts.md#myvalkeymemorynearmax) se dispare; `my_valkey_maxmemory: 0` lo quita. Mantén `noeviction`: el servidor guarda en Valkey arrendamientos y bloqueos, que una política de expulsión eliminaría mientras están tomados. En el límite, Valkey rechaza las escrituras del servidor, que fallan con errores, hasta que expiran entradas.

Con `my_meilisearch: true`, la ejecución instala el binario de `my_meilisearch_version`, comprobado con
`my_meilisearch_sha256`, como el servicio `meilisearch` en `127.0.0.1:7700` en modo de producción con la clave maestra, crea
una clave que solo puede usar el índice del servidor ([Meilisearch](search-engines.md#meilisearch)) y establece `search = meilisearch`
con esa clave. El índice puede reconstruirse a partir de la base de datos (`sudo my search rebuild`, [Búsqueda de texto completo](search.md)), así que
una actualización no hace copia de seguridad de él. Un Meilisearch más reciente actualiza su base de datos al iniciarse. Para volver a uno anterior, vacía `my_meilisearch_dir` y reconstruye el índice.

<!-- source: plugins d0319475b899 -->
## Plugins

`my_plugins` nombra los [plugins oficiales](plugins.md) que se instalan desde el repositorio apt de mycroblog/plugin
(<https://plugins.mycroblog.dev/>), en Debian 13, Ubuntu 24.04 o Ubuntu 26.04. Cada uno recibe las variables de entorno
de su `/etc/default/<plugin>`, escritas desde el vault, o `{}`:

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

`EXTRA_ARGS` añade opciones del plugin a las que el rol usa para iniciarlo (`-address` y `-socket-mode`), separadas por
espacios; el valor de una opción no puede contener ninguno:

```yaml
my_plugins:
  my-media-ffmpeg:
    EXTRA_ARGS: -hevc=false
```

La ejecución instala la versión más reciente de cada uno, lo inicia en `unix:///run/<plugin>/plugin.sock` y añade al
usuario `my` al grupo del plugin. Escribe en `my_config` los ajustes que hacen que el servidor lo use. Un plugin habla el
protocolo de una versión de my: actualízalo con `apt` cuando cambies `my_version`, y compruébalo con
`sudo my plugin test --kind probe unix:///run/<plugin>/plugin.sock`.

<!-- source: postgresql 347122673a25 -->
## PostgreSQL

Con `my_postgres: true`, la ejecución instala PostgreSQL desde el
[repositorio apt de PostgreSQL](https://wiki.postgresql.org/wiki/Apt), para que todos los sistemas operativos admitidos obtengan la misma versión,
crea el rol `my` y la base de datos `my` de la que es propietario, y establece `database = postgres`. El servidor se conecta por el
socket Unix con el rol de su propio usuario, así que no hay contraseña, y PostgreSQL sigue escuchando solo en `localhost`.
Una actualización también escribe un `pg_dump --format=custom` de la base de datos junto al archivo de `my_data_dir`, como
`my-<previous>-to-<new>.dump`.

Elígelo antes de la primera ejecución: pasar una instancia de SQLite a PostgreSQL más tarde no consiste en cambiar la
variable. Para usar en cambio un servidor PostgreSQL en otro lugar, deja `my_postgres` en false y establece `database: postgres` en
`my_config` y `database_url` en `my_secrets`; haz tú mismo la copia de seguridad de esa base de datos antes de cada actualización
([Copias de seguridad](database.md#backing-up)).

<!-- source: voice-chat 8bc3ca3fbef4 -->
## Chat de voz

Con `my_sfu: true`, el servidor se ejecuta como tres servicios del mismo binario y la misma configuración, como hace `compose.sfu.yaml`
([Chat de voz](voice.md)): `my` con `role = web` en `127.0.0.1:8080`, `my-worker` con `role = worker` en
`127.0.0.1:8081` y `my-sfu` con `role = sfu` en `127.0.0.1:8082`. La ejecución establece `voice = sfu`,
`voice_sfu_public_ip` y `stream = postgres` (o mantiene `stream = valkey` con `my_valkey`), y Caddy pasa
`/voice/sfu` al nodo multimedia y todas las demás solicitudes a `my`. Necesita `my_postgres` y `my_caddy`, y se niega a ejecutarse
sin ellos.

Abre el puerto UDP 7882 y el TCP 7881 a internet además del 80 y el 443 (`voice_sfu_udp_port` y `voice_sfu_tcp_port`); la ejecución
muestra los puertos al final. Cuando el host está detrás de NAT, o su ruta predeterminada no es su dirección pública, establece
`my_sfu_public_ip`. Una actualización que entra en el modo de mantenimiento pone en él los tres servicios, y cada uno tiene 35 segundos para detenerse, lo que
cubre el drenaje de sus salas por el nodo multimedia ([Drenar un nodo para un despliegue](voice.md#drain-a-node-for-a-deploy)).
Volver a desactivar `my_sfu` detiene y elimina `my-worker` y `my-sfu`.

<!-- source: monitoring 3ea8f30b2f48 -->
## Monitorización

Cada parte es una opción propia, y todas escuchan solo en el loopback.

- **`my_prometheus: true`** instala Prometheus desde la distribución en `127.0.0.1:9090`, define
  `metrics_exporter = prometheus` y consulta cada servicio de `my` bajo el job `my`, con las reglas de alerta de
  [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml) en la etiqueta de la versión
  ([alertas](alerts.md)). Prometheus y Grafana muestran las que están saltando; `my_alertmanager` las envía a personas. Para usar
  en su lugar un Alertmanager propio, añádelo a un archivo de `/etc/prometheus/alertmanagers.d/*.yml`, como
  `- targets: ["alertmanager.internal:9093"]`, que Prometheus vuelve a leer por sí mismo, sin reiniciarse.
  Prometheus lee además tus propias configuraciones de scrape de `/etc/prometheus/scrape.d/*.yml` y archivos de reglas de
  `/etc/prometheus/rules.d/*.yml`, que el rol deja intactos; una ejecución falla cuando Prometheus rechazaría uno. Prometheus
  los lee al reiniciarse (`sudo systemctl restart prometheus`).
- **`my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter: true`** instalan los exporters del host en
  `127.0.0.1:9100`, del PostgreSQL de `my_postgres` en `127.0.0.1:9187` y del Valkey de `my_valkey` en
  `127.0.0.1:9121`. Prometheus consulta cada uno bajo su propio job, `node`, `postgres` o `valkey`, con sus reglas de alerta
  ([alertas](alerts.md#the-alerts)); una configuración de scrape propia en `scrape.d` con el mismo nombre de job hace fallar la ejecución. Los
  exporters de node y de Redis vienen de la distribución, el de PostgreSQL de su binario de la versión. Se conecta como
  el rol `prometheus`, miembro de `pg_monitor`, y lee `pg_stat_statements`, que la ejecución carga en
  `shared_preload_libraries`, reiniciando PostgreSQL una vez, y crea en la base de datos.
- **`my_alertmanager: true`** instala Alertmanager desde la distribución en `127.0.0.1:9093`, sin su puerto de clúster,
  y lo añade a `/etc/prometheus/alertmanagers.d/my.yml`. Envía cada alerta a los receptores de
  `my_alertmanager_receivers` que aceptan su severidad: un `page` de inmediato y otra vez cada hora, un `ticket` agrupado y
  otra vez cada día ([severidades](alerts.md#prometheus-and-alertmanager)). Un receptor es un `email` a las direcciones de
  `to`, a través de `my_alertmanager_smtp_*`, o un POST a `url`: un webhook entrante de Slack o Mattermost (`slack`), de
  Discord (`discord`) o el JSON de Alertmanager (`webhook`). Guarda las URL y la contraseña en Ansible Vault. Para
  otros receptores y rutas, pon una configuración propia en `my_alertmanager_config`, que la ejecución comprueba con
  `amtool check-config` y escribe en lugar de la del rol, como
  `my_alertmanager_config: "{{ lookup('file', 'alertmanager.yml') }}"`.
- **`my_otlp: true`** instala el OpenTelemetry Collector en `127.0.0.1:4318` y define `traces_exporter = otlp`
  ([Trazas](running.md#traces)). Con `my_otlp_endpoint`, el Collector reenvía las trazas a ese endpoint OTLP/HTTP,
  como un servicio de trazado, con `my_otlp_headers`. Sube `traces_sample_ratio` en `my_config` para conservar más.
- **`my_grafana: true`** instala Grafana desde [su repositorio apt](https://grafana.com/docs/grafana/latest/setup-grafana/installation/debian/)
  en `127.0.0.1:3000`, con Prometheus como origen de datos y el panel de
  [`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json), y el de cada exporter. Con
  `my_otlp` también, instala además Tempo, que conserva las trazas durante `my_tempo_retention`, como origen de datos de trazas de Grafana.
  El registro de usuarios y el acceso anónimo están desactivados; `my_grafana_admin_password` se convierte en la contraseña de `admin` cuando Grafana
  arranca por primera vez, y los cambios posteriores necesitan `sudo grafana cli admin reset-admin-password`.

Accede a Grafana mediante un túnel SSH, `ssh -L 3000:127.0.0.1:3000 social.example`, y luego `http://localhost:3000`. Con
`my_caddy` y `my_grafana_path: /grafana`, Caddy la sirve en su lugar en `https://social.example/grafana/`, donde
su inicio de sesión es lo único que la protege.

Alertmanager no tiene inicio de sesión, así que se queda en el loopback y Caddy nunca lo sirve. Accede a su interfaz, para silenciar alertas
durante el mantenimiento, mediante un túnel SSH, `ssh -L 9093:127.0.0.1:9093 social.example`, y luego `http://localhost:9093`.

<!-- source: media-in-amazon-s3-or-google-cloud-storage 9dd7d9b69c1b -->
## Multimedia en Amazon S3 o Google Cloud Storage

Un bucket de una nube no necesita ninguna variable propia: sus ajustes pasan por `my_config` y `my_secrets`, y lo que lee el
SDK de la nube, por `my_environment` y `my_credential_files`. Deja `my_garage` en false.

Amazon S3, u otro almacén compatible con S3 como Cloudflare R2, con una clave de acceso:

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

Google Cloud Storage mediante su API JSON (`blob = gcs`), con la clave de una cuenta de servicio que puede escribir en el bucket
como Application Default Credentials:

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

Google Cloud Storage también responde a la API de S3 con una clave HMAC: `blob: s3`, `blob_s3_endpoint: https://storage.googleapis.com`
y la clave HMAC como `blob_s3_access_key_id` y `blob_s3_secret_access_key` ([`blob`](../reference/configuration.md#blob)).
Haz la copia de seguridad de un bucket con las herramientas propias de la nube ([multimedia en un bucket](backup.md#media-in-a-bucket)): una actualización archiva solo
los directorios del host.

<!-- source: on-the-host eb581195c35a -->
## En el host

| Ruta | Qué es |
| --- | --- |
| `/etc/systemd/system/my.service` | El servicio. Ejecuta `/opt/my/current/my serve` como el usuario `my`, que puede abrir los puertos 80 y 443 y escribir solo en `/var/lib/my`, y da al servidor 35 segundos para detenerse ([Detener el servidor](running.md#stop-the-server)) |
| `/etc/systemd/system/my.socket` | Los puertos del servicio, desde v0.4.6: systemd los mantiene, de modo que las conexiones esperan mientras el servicio se reinicia ([Reiniciar sin rechazar conexiones](running.md#restart-without-refusing-connections)). Detenlo junto con el servicio: `sudo systemctl stop my.socket my` |
| `/etc/my/my.toml` | Los ajustes de `my_config` |
| `/etc/my/my.env` | `MY_CONFIG`, las variables de `my_environment` y el `MY_<KEY>_FILE` de cada secreto, leídos por el servicio |
| `/etc/my/secrets/` | Un archivo por secreto, legible solo por `my` |
| `/etc/my/credentials/` | Los archivos de `my_credential_files`, legibles solo por `my` |
| `/usr/local/sbin/my` | Ejecuta un comando de `my` como lo hace el servicio, con su usuario, configuración y directorio de trabajo: `sudo my tls status`, `sudo my admin ...` ([CLI de administración](admin-cli.md)). `MY_BINARY` nombra otro binario, como una versión que aún no se ejecuta |
| `/opt/my/releases/<version>/` | Las últimas versiones instaladas, con sus archivos al lado (`my_keep_releases`) |
| `/var/backups/my/` | Los archivos y volcados que tomaron las últimas actualizaciones (`my_keep_releases`) |

El servidor escribe sus registros en el journal: `journalctl -u my` (y `-u my-worker`, `-u my-sfu` con `my_sfu`).

<!-- source: upgrade 8c05c91a3491 -->
## Actualizar

Lee las notas de la versión y luego cambia `my_version` a la versión nueva ([Saltarse versiones](database.md#skipping-releases)
indica cuáles puedes saltarte) y comprueba lo que haría la actualización. Esto ejecuta `my upgrade -dry-run` de la versión nueva con
la configuración instalada, muestra el SQL que aplicaría y los pasos de actualización de datos que ejecutaría, y no cambia nada más:

```sh
ansible-playbook site.yml --ask-vault-pass -e '{"my_upgrade_dry_run": true}'
```

Después ejecuta el playbook como de costumbre. Cuando `my_version` difiere de la versión en ejecución, sigue
[Actualizar](database.md#upgrading). Solo entra en el [modo de mantenimiento](maintenance.md) cuando el servidor en
ejecución no puede seguir funcionando junto a la actualización, y muestra cuál de estas condiciones se cumplió, o que
no se cumplió ninguna:

- cambia la versión mayor, por ejemplo de `v0.x` a `v1.x`;
- `my_upgrade_maintenance` es `true`;
- el `my upgrade -dry-run` de la versión nueva lista un paso de actualización de datos por ejecutar o un plan que elimina
  una tabla o una columna, o no permite saberlo;
- la base de datos es SQLite, cuyo archivo y único escritor necesitan el servidor detenido.

Establece `my_upgrade_maintenance: true` (o `-e '{"my_upgrade_maintenance": true}'`) para entrar de todos modos. Después, la
ejecución:

1. Solo con el modo de mantenimiento: reinicia el servidor en él, mediante el drop-in de systemd
   `/etc/systemd/system/my.service.d/maintenance.conf`, que un reinicio de la máquina conserva.
2. Archiva `my_data_dir`, con la base de datos SQLite y el contenido multimedia, como
   `/var/backups/my/my-<previous>-to-<new>.tar.gz`, y hace un volcado de PostgreSQL. Sin el modo de mantenimiento, el
   volcado es coherente, y un archivo multimedia que desaparece mientras tanto queda fuera.
3. Ejecuta `my upgrade` de la versión nueva.
4. Apunta `/opt/my/current` a la versión nueva, elimina el drop-in, reinicia una sola vez y espera hasta que `/readyz` responde `200`.
5. Elimina las versiones más antiguas y las copias de seguridad de las actualizaciones más antiguas. Se conservan las 3 últimas de cada tipo, entre ellas la versión en ejecución y la anterior; `my_keep_releases` define otro número, y `0` las conserva todas. Una ejecución que falla antes de este paso no elimina nada. Para conservar una copia de seguridad más tiempo, cópiala en otro lugar antes de la actualización.

El modo de mantenimiento sirve HTTP sin cifrar en `listen`, o en `:8080` cuando `listen` no está definido, diga lo que diga `tls`, así que con
`tls = acme` nada responde en el puerto 443 durante la actualización
([Servir HTTPS desde el servidor](running.md#serving-https-from-the-server)); con [Caddy](#caddy), la página de mantenimiento sí.

Una versión cuyo plan elimina a propósito una tabla o una columna lo dice en sus notas. `my upgrade` rechaza ese plan si no recibe `-allow-destructive`: lee el plan con `my_upgrade_dry_run` y luego ejecuta esa única actualización con `-e '{"my_upgrade_allow_destructive": true}'`, en lugar de definirlo en el inventario. La actualización entra en el modo de mantenimiento y hace primero la copia de seguridad, como arriba.

Si `my upgrade` falla, la ejecución se detiene con su salida, el nombre de la copia de seguridad y el servidor con la versión anterior:
en modo de mantenimiento si la actualización entró en él, y funcionando como antes si no. Corrige la causa y ejecuta el playbook de nuevo: los pasos que se completaron no encuentran nada que hacer. Una ejecución
cuyo `my_version` ya se está ejecutando no toca el servidor.

<!-- source: rolling-back 442c4739c579 -->
### Volver atrás

No hay migraciones inversas ([Volver atrás](database.md#rolling-back)). Para volver, restaura la copia de seguridad que tomó la
actualización y ejecuta la versión anterior:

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

Luego establece `my_version` de nuevo en la versión anterior y ejecuta el playbook. Pasa por la actualización a esa versión,
cuyos pasos no encuentran nada que hacer en la base de datos restaurada, apunta `/opt/my/current` de nuevo y arranca el servidor.
