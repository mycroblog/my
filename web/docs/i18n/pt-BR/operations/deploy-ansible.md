<!-- source: deploying-on-a-vps-with-ansible 656b7d17e821 -->
# Implantando em um VPS com Ansible

Como executar o `my` em um servidor privado virtual sem contêineres: um playbook do Ansible instala o binário de uma versão
([Obter o binário](running.md#get-the-binary)) como um serviço do systemd. Os padrões são a configuração mais enxuta: um processo
(`role = all`) sobre um arquivo SQLite, os arquivos de mídia em um diretório e HTTPS servido pelo próprio servidor com um certificado
do Let's Encrypt ([Servindo HTTPS pelo servidor](running.md#serving-https-from-the-server)).

Você precisa de:

- **O host**: Debian 13, ou Ubuntu 24.04 ou 26.04, em `amd64` ou `arm64`, que você acessa por SSH como um usuário que pode usar `sudo`.
- **A máquina de controle**: `ansible-core` 2.15 ou posterior. O playbook usa apenas os módulos integrados dele.
- **Um domínio** cujo DNS aponte para o host, com as portas 80 e 443 abertas para a internet.

<!-- source: start-the-server c2a20462a8a3 -->
## Iniciar o servidor

O playbook está em [`deploy/ansible`](../../deploy/ansible/site.yml) do código-fonte. Pegue-o da tag da versão
que você executa:

```sh
git clone --depth 1 --branch v0.1.0 https://github.com/mycroblog/my.git
cd my/deploy/ansible
cp inventory.example.yml inventory.yml
# Set the host, my_version and my_host in inventory.yml, then the key encryption key:
ansible-vault encrypt_string "$(openssl rand -base64 32)" --name my_kek   # paste the output into inventory.yml
ansible-playbook site.yml --ask-vault-pass
```

Uma execução:

1. Baixa `my_<version>_linux_<arch>.tar.gz` de `my_version` e o confere com o `SHA256SUMS` da versão. Um
   arquivo que não confere interrompe a execução antes de instalar qualquer coisa.
2. Descompacta-o em um diretório próprio sob `/opt/my/releases`, ao lado das versões instaladas antes.
3. Grava a configuração e executa `my config check` com o novo binário. Um problema interrompe a execução com a saída dele,
   e o servidor continua rodando como estava.
4. Quando a versão não é a que está em execução, executa o `my upgrade` dela, que aplica o esquema e as etapas de atualização dos
   dados, e então aponta `/opt/my/current` para ela. Na primeira execução isso inicializa o banco de dados; em uma instância instalada
   é uma [atualização](#upgrade).
5. Reinicia o serviço se algo mudou e espera até `/readyz` responder `200`.

Uma segunda execução com as mesmas variáveis não muda nada. O primeiro certificado costuma chegar em até um minuto após a primeira
inicialização; até lá, a execução continua consultando `/readyz`, por 5 minutos por padrão.

Guarde a chave de criptografia de chaves separada dos backups do banco de dados, além de no vault: um banco de dados restaurado precisa dela
([Gerenciando a chave](key-management.md)).

<!-- source: variables f810b9ea5ce9 -->
## Variáveis

`my_version`, `my_host` e `my_kek` são obrigatórias; sem elas a execução para de imediato.

| Variável | Padrão | O que é |
| --- | --- | --- |
| `my_version` | nenhum | A versão a executar, como `v0.1.0`. Não existe `latest`: cada atualização é uma mudança desta variável |
| `my_host` | nenhum | A configuração [`host`](../reference/configuration.md#host), o domínio da instância |
| `my_kek` | nenhum | A chave de criptografia de chaves, [`kek`](../reference/configuration.md#kek). Guarde-a no Ansible Vault |
| `my_config` | `{}` | Configurações da [referência de configuração](../reference/configuration.md) além dos segredos, pelas suas chaves, como `tls_acme_agree_terms: true`. Elas substituem as do próprio playbook |
| `my_secrets` | `{}` | Configurações secretas pelas suas chaves, como `mail_smtp_password` ou `vapid_private_key`. Cada uma vai para um arquivo que só o usuário do serviço lê, nomeado por `MY_<KEY>_FILE`. Guarde-as no Ansible Vault |
| `my_caddy` | `false` | `true` coloca o Caddy na frente do servidor ([Caddy](#caddy)) |
| `my_caddy_media` | `true` | Com `my_caddy`: serve também `/media/` no host de `media_origin`, quando não é `my_host` ([Caddy](#caddy)). `false` deixa esse host para outra coisa |
| `my_garage` | `false` | `true` guarda a mídia em um bucket do Garage no host ([Garage](#garage)) |
| `my_garage_rpc_secret`, `my_garage_secret_key` | nenhum | Com `my_garage`: 64 dígitos hexadecimais cada um (`openssl rand -hex 32`). Guarde-os no Ansible Vault |
| `my_garage_admin_token` | nenhum | Com `my_garage`: o token da API de administração do Garage (`openssl rand -base64 32`). Guarde-o no Ansible Vault |
| `my_garage_key_id` | nenhum | Com `my_garage`: o ID da chave de acesso do servidor (`echo "GK$(openssl rand -hex 12)"`) |
| `my_garage_bucket` | `my-media` | O bucket da mídia |
| `my_garage_version`, `my_garage_sha256` | `v2.6.0` e seus checksums | A versão do Garage e o SHA-256 do binário dela para `amd64` e `arm64` |
| `my_garage_dir` | `/var/lib/garage` | Os metadados e os dados do Garage |
| `my_valkey` | `false` | `true` executa `kv` e `stream` no Valkey do host ([Valkey e Meilisearch](#valkey-and-meilisearch)) |
| `my_valkey_maxmemory`, `my_valkey_maxmemory_policy` | `256mb` e `noeviction` | Com `my_valkey`: o `maxmemory` do Valkey, `0` para nenhum limite, e a sua `maxmemory-policy` ([Valkey e Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch` | `false` | `true` executa a busca de texto completo no Meilisearch do host ([Valkey e Meilisearch](#valkey-and-meilisearch)) |
| `my_meilisearch_master_key` | nenhum | Com `my_meilisearch`: a chave mestra, de pelo menos 16 bytes (`openssl rand -base64 32`). Guarde-a no Ansible Vault |
| `my_meilisearch_version`, `my_meilisearch_sha256` | `v1.60.2` e seus checksums | A versão do Meilisearch e o SHA-256 do binário dela para `amd64` e `arm64` |
| `my_meilisearch_dir` | `/var/lib/meilisearch` | O banco de dados do Meilisearch |
| `my_plugins` | `{}` | Os plugins oficiais a instalar, cada um com as variáveis de ambiente do seu arquivo em `/etc/default` ([Plugins](#plugins)) |
| `my_sfu` | `false` | `true` executa o chat de voz com o nó de mídia próprio do servidor ([Chat de voz](#voice-chat)). Precisa de `my_postgres` e `my_caddy` |
| `my_sfu_public_ip` | o endereço da rota padrão | O endereço público do host, que o nó de mídia entrega aos navegadores |
| `my_prometheus` | `false` | `true` instala o Prometheus com as regras de alerta ([Monitoramento](#monitoring)) |
| `my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter` | `false` | `true` instala o exporter do host, do PostgreSQL ou do Valkey, com as suas regras de alerta e o seu painel. Cada um precisa de `my_prometheus`, e os dois últimos de `my_postgres` ou `my_valkey` ([Monitoramento](#monitoring)) |
| `my_postgres_exporter_version`, `my_postgres_exporter_sha256` | `0.21.1` e seus checksums | A versão do exporter do PostgreSQL e o SHA-256 do arquivo dela para `amd64` e `arm64` |
| `my_disabled_alerts` | `[]` | Alertas a deixar de fora, por nome, como `MyAPILatencyHigh` ([Deixar um alerta de fora](alerts.md#leaving-an-alert-out)) |
| `my_alertmanager` | `false` | `true` instala o Alertmanager, que envia os alertas por severidade. Precisa de `my_prometheus` ([Monitoramento](#monitoring)) |
| `my_alertmanager_receivers` | `[]` | Cada um `{type: email, to: [...]}` ou `{type: slack, discord or webhook, url: ...}`, com `severities`, `[page, ticket]` por padrão. Guarde as URLs no Ansible Vault |
| `my_alertmanager_smtp_smarthost`, `_from`, `_username`, `_password`, `_require_tls` | nenhum, e `true` | Com um receptor `email`: o servidor SMTP (`host:port`), o remetente, as credenciais se ele as pedir e se o STARTTLS é exigido. Guarde a senha no Ansible Vault |
| `my_alertmanager_config` | nenhum | O YAML da sua própria configuração do Alertmanager, gravado no lugar da configuração do role |
| `my_otlp` | `false` | `true` instala o OpenTelemetry Collector e envia a ele os traces ([Monitoramento](#monitoring)) |
| `my_otlp_endpoint`, `my_otlp_headers` | nenhum | Para onde o Collector encaminha os traces por OTLP/HTTP, e os cabeçalhos dessas requisições. Guarde os cabeçalhos no Ansible Vault |
| `my_grafana` | `false` | `true` instala o Grafana com o painel, e o Tempo com `my_otlp`. Precisa de `my_prometheus` ([Monitoramento](#monitoring)) |
| `my_grafana_admin_password` | nenhum | Com `my_grafana`: a senha do usuário `admin`, de pelo menos 12 caracteres. Guarde-a no Ansible Vault |
| `my_grafana_path` | nenhum | Com `my_grafana` e `my_caddy`: um caminho de `host`, como `/grafana`, sob o qual o Caddy serve o Grafana |
| `my_otelcol_version`, `my_tempo_version` e seus `_sha256` | `0.167.0`, `3.1.2` e seus checksums | As versões do Collector e do Tempo, e o SHA-256 dos pacotes deles para `amd64` e `arm64` |
| `my_tempo_retention` | `168h` | Por quanto tempo o Tempo guarda os traces |
| `my_postgres` | `false` | `true` executa o banco de dados no PostgreSQL do host em vez do SQLite ([PostgreSQL](#postgresql)) |
| `my_postgres_version` | `18` | A versão maior do PostgreSQL a instalar |
| `my_postgres_database` | `my` | O nome do banco de dados |
| `my_gomemlimit` | nenhum | `GOMEMLIMIT` de cada processo do servidor, como `512MiB` ([Limite de memória](running.md#memory-limit-gomemlimit)). Em um host sem swap, defina-o de modo que os processos do servidor, `my_valkey_maxmemory` e a memória do PostgreSQL caibam com folga ([Memória](production-checklist.md#operations)) |
| `my_environment` | `{}` | Variáveis de ambiente do servidor além de `MY_*`, como `GOOGLE_APPLICATION_CREDENTIALS`, `AWS_REGION` ou `OTEL_EXPORTER_OTLP_ENDPOINT`. Um valor não contém aspas simples nem quebras de linha |
| `my_credential_files` | `{}` | Arquivos por nome, gravados em `/etc/my/credentials/` e legíveis só por `my`, como a chave JSON de uma conta de serviço do Google. Guarde o conteúdo deles no Ansible Vault |
| `my_release_url` | `https://github.com/mycroblog/my/releases/download` | De onde os arquivos e o `SHA256SUMS` são baixados, para um espelho |
| `my_user` | `my` | O usuário do sistema que executa o servidor |
| `my_install_dir` | `/opt/my` | As versões, e o link `current` para a que está em execução |
| `my_config_dir` | `/etc/my` | A configuração, o arquivo de ambiente e os segredos |
| `my_data_dir` | `/var/lib/my` | O diretório de trabalho, com o banco de dados SQLite `my.db` e a mídia em `blobs` |
| `my_backup_dir` | `/var/backups/my` | Onde uma atualização grava o arquivo de `my_data_dir` que ela faz primeiro |
| `my_keep_releases` | `3` | Quantas versões, e os backups de quantas atualizações, permanecem após uma atualização; `0` mantém todos ([Atualização](#upgrade)) |
| `my_upgrade_dry_run` | `false` | `true` mostra o que a atualização para `my_version` faria e não muda mais nada ([Atualização](#upgrade)) |
| `my_upgrade_maintenance` | `false` | `true` entra no modo de manutenção numa atualização que não precisa dele ([Atualização](#upgrade)) |
| `my_upgrade_allow_destructive` | `false` | `true` executa `my upgrade -allow-destructive`, para uma atualização cujo plano remove de propósito uma tabela ou uma coluna ([Atualização](#upgrade)) |
| `my_readyz_retries` | `60` | Quantas vezes, com 5 segundos de intervalo, a execução consulta `/readyz` antes de falhar |

O playbook define `host` a partir de `my_host`, `tls = acme` e `blob_fs_dir`, e os segredos `kek` e `database_url` (o
arquivo SQLite); `my_config` e `my_secrets` os substituem. `tls = acme` precisa de `tls_acme_agree_terms: true`, com o qual você
aceita os termos da autoridade certificadora; `my config check` interrompe a execução sem ele.

Coloque `"off"` e `"on"` entre aspas no YAML: sem aspas, o YAML os lê como booleanos, e `tls: off` falha em `my config check`.

Para experimentar o playbook sem gastar os limites do Let's Encrypt, comece pelo ambiente de staging dele
([Certificados de uma autoridade certificadora ACME](running.md#certificates-from-an-acme-certificate-authority)):

```yaml
my_config:
  tls_acme_agree_terms: true
  tls_acme_directory: https://acme-staging-v02.api.letsencrypt.org/directory
```

<!-- source: caddy faa0ba8bad82 -->
## Caddy

Com `my_caddy: true`, a execução instala o Caddy a partir do [repositório apt dele](https://caddyserver.com/docs/install#debian-ubuntu-raspbian),
que serve `host` nas portas 80 e 443 com um certificado que ele mesmo obtém e renova, e repassa cada requisição ao
servidor, como faz o `compose.caddy.yaml`. O servidor então escuta em `127.0.0.1:8080` com `tls = off`, e confia no
endereço de cliente encaminhado apenas a partir do loopback (`trusted_proxies`). Escolha o Caddy pelo que o HTTPS do próprio servidor
não oferece ([Comparação com o Caddy](running.md#checks-and-running-it)); durante uma atualização, o Caddy continua respondendo na porta 443 com
a página de manutenção do servidor.

Quando `media_origin` em `my_config` nomeia outro host, como `https://media.example.org` para uma
[CDN na frente da mídia](cdn.md), o Caddy serve esse host também: ele repassa `/media/` ao servidor e responde `404` a
qualquer outro caminho. A CDN pode então enviar as suas requisições com esse `Host`, como o Cloudflare faz abaixo do plano Enterprise.
O Caddy obtém o certificado desse host como faz com o de `host`, então a CDN deve repassar HTTP simples na porta 80 ao servidor
(no Cloudflare, deixe “Always Use HTTPS” desativado). Defina `my_caddy_media: false` quando algo diferente deste Caddy
servir o host da mídia.

<!-- source: garage 35db33ebaad8 -->
## Garage

Com `my_garage: true`, a execução instala o [Garage](https://garagehq.deuxfleurs.fr/) como um nó que escuta no
loopback, como faz o `compose.s3.yaml` com o perfil `garage`: baixa o binário de `my_garage_version`, conferido
com `my_garage_sha256`, executa-o como o serviço `garage`, dá ao nó o papel dele, importa a chave do servidor, cria
o bucket e define `blob = s3` e as configurações `blob_s3_*`. O servidor continua servindo a mídia ele mesmo, então o Garage
nunca fica acessível pela internet. Uma atualização interrompe o Garage por um instante e arquiva `my_garage_dir` como
`my-<previous>-to-<new>-garage.tar.gz`.

Uma execução que muda a versão do Garage primeiro arquiva os metadados dele como `garage-<version>-meta.tar.gz` em `/var/backups/my`. O Garage 2.5 e posteriores não podem voltar a uma versão anterior: deixe `my_garage_version` como está quando reverter o `my`.

Escolha isso antes da primeira execução: a mídia não passa sozinha do diretório para o bucket. Para um armazenamento
em outro lugar (Amazon S3, Cloudflare R2, MinIO, ...), deixe `my_garage` como false e defina `blob: s3` e as configurações `blob_s3_*`
em `my_config`, e `blob_s3_secret_access_key` em `my_secrets` ([`blob`](../reference/configuration.md#blob)).

<!-- source: valkey-and-meilisearch 091af286ee66 -->
## Valkey e Meilisearch

Com `my_valkey: true`, a execução instala o Valkey a partir da distribuição, desativa
a porta TCP dele para que escute apenas no socket Unix `/run/valkey/valkey-server.sock`, adiciona o usuário `my` ao
grupo que pode usar o socket e define `kv = valkey`, `stream = valkey` e `valkey_url`. Não há senha. Ela grava `my_valkey_maxmemory` e `my_valkey_maxmemory_policy` em `/etc/valkey/valkey.conf`, cujas outras linhas não altera, e reinicia o Valkey quando eles mudam. O limite permite que [MyValkeyMemoryNearMax](alerts.md#myvalkeymemorynearmax) dispare; `my_valkey_maxmemory: 0` o remove. Mantenha `noeviction`: o servidor guarda no Valkey concessões e travas, que uma política de expulsão apagaria enquanto estão em uso. No limite, o Valkey recusa as gravações do servidor, que falham com erros, até que entradas expirem.

Com `my_meilisearch: true`, a execução instala o binário de `my_meilisearch_version`, conferido com
`my_meilisearch_sha256`, como o serviço `meilisearch` em `127.0.0.1:7700` em modo de produção com a chave mestra, cria
uma chave que só pode usar o índice do servidor ([Meilisearch](search-engines.md#meilisearch)) e define `search = meilisearch`
com essa chave. O índice pode ser reconstruído a partir do banco de dados (`sudo my search rebuild`, [Busca de texto completo](search.md)), então
uma atualização não faz backup dele. Um Meilisearch mais novo atualiza o próprio banco de dados ao iniciar. Para voltar a uma versão anterior, esvazie `my_meilisearch_dir` e reconstrua o índice.

<!-- source: plugins d0319475b899 -->
## Plugins

`my_plugins` nomeia os [plugins oficiais](plugins.md) a instalar a partir do repositório apt do mycroblog/plugin
(<https://plugins.mycroblog.dev/>), no Debian 13, no Ubuntu 24.04 ou no Ubuntu 26.04. Cada um recebe as variáveis de
ambiente do seu `/etc/default/<plugin>`, escritas a partir do vault, ou `{}`:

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

`EXTRA_ARGS` acrescenta opções do plugin às que a role usa para iniciá-lo (`-address` e `-socket-mode`), separadas por
espaços; o valor de uma opção não pode conter nenhum:

```yaml
my_plugins:
  my-media-ffmpeg:
    EXTRA_ARGS: -hevc=false
```

A execução instala a versão mais recente de cada um, inicia-o em `unix:///run/<plugin>/plugin.sock` e adiciona o
usuário `my` ao grupo do plugin. Defina em `my_config` as configurações que fazem o servidor usá-lo. Um plugin fala o
protocolo de uma versão do my: atualize-o com `apt` quando mudar `my_version`, e verifique-o com
`sudo my plugin test --kind probe unix:///run/<plugin>/plugin.sock`.

<!-- source: postgresql 347122673a25 -->
## PostgreSQL

Com `my_postgres: true`, a execução instala o PostgreSQL a partir do
[repositório apt do PostgreSQL](https://wiki.postgresql.org/wiki/Apt), para que todo sistema operacional compatível receba a mesma versão,
cria o papel `my` e o banco de dados `my` que ele possui, e define `database = postgres`. O servidor se conecta pelo
socket Unix com o papel do próprio usuário, então não há senha, e o PostgreSQL continua escutando apenas em `localhost`.
Uma atualização também grava um `pg_dump --format=custom` do banco de dados ao lado do arquivo de `my_data_dir`, como
`my-<previous>-to-<new>.dump`.

Escolha isso antes da primeira execução: mover uma instância do SQLite para o PostgreSQL depois não é questão de mudar a
variável. Para usar em vez disso um servidor PostgreSQL em outro lugar, deixe `my_postgres` como false e defina `database: postgres` em
`my_config` e `database_url` em `my_secrets`; faça você mesmo o backup desse banco de dados antes de cada atualização
([Fazendo backup](database.md#backing-up)).

<!-- source: voice-chat 8bc3ca3fbef4 -->
## Chat de voz

Com `my_sfu: true`, o servidor roda como três serviços do mesmo binário e da mesma configuração, como faz o `compose.sfu.yaml`
([Chat de voz](voice.md)): `my` com `role = web` em `127.0.0.1:8080`, `my-worker` com `role = worker` em
`127.0.0.1:8081` e `my-sfu` com `role = sfu` em `127.0.0.1:8082`. A execução define `voice = sfu`,
`voice_sfu_public_ip` e `stream = postgres` (ou mantém `stream = valkey` com `my_valkey`), e o Caddy repassa
`/voice/sfu` ao nó de mídia e toda outra requisição a `my`. Ele exige `my_postgres` e `my_caddy`, e se recusa a rodar
sem eles.

Abra a UDP 7882 e a TCP 7881 para a internet além da 80 e da 443 (`voice_sfu_udp_port` e `voice_sfu_tcp_port`); a execução
mostra as portas no fim. Quando o host está atrás de NAT, ou a rota padrão dele não é o endereço público, defina
`my_sfu_public_ip`. Uma atualização que entra no modo de manutenção coloca nele os três serviços, e cada um tem 35 segundos para parar, o que
cobre o esvaziamento das salas pelo nó de mídia ([Esvaziar um nó para uma implantação](voice.md#drain-a-node-for-a-deploy)).
Desativar `my_sfu` de novo para e remove `my-worker` e `my-sfu`.

<!-- source: monitoring 3ea8f30b2f48 -->
## Monitoramento

Cada parte é uma opção própria, e todas escutam apenas no loopback.

- **`my_prometheus: true`** instala o Prometheus da distribuição em `127.0.0.1:9090`, define
  `metrics_exporter = prometheus` e faz o scrape de cada serviço do `my` sob o job `my`, com as regras de alerta de
  [`deploy/monitoring/prometheus/alerts.yml`](../../deploy/monitoring/prometheus/alerts.yml) na tag da versão
  ([alertas](alerts.md)). O Prometheus e o Grafana mostram as que estão disparando; o `my_alertmanager` as envia a pessoas. Para usar
  em vez dele um Alertmanager próprio, liste-o em um arquivo de `/etc/prometheus/alertmanagers.d/*.yml`, como
  `- targets: ["alertmanager.internal:9093"]`, que o Prometheus lê de novo sozinho, sem reiniciar.
  O Prometheus também lê as suas próprias configurações de scrape de `/etc/prometheus/scrape.d/*.yml` e arquivos de regras de
  `/etc/prometheus/rules.d/*.yml`, que o role deixa em paz; uma execução falha quando o Prometheus recusaria um deles. O Prometheus
  os lê quando reinicia (`sudo systemctl restart prometheus`).
- **`my_node_exporter`, `my_postgres_exporter`, `my_valkey_exporter: true`** instalam os exporters do host em
  `127.0.0.1:9100`, do PostgreSQL de `my_postgres` em `127.0.0.1:9187` e do Valkey de `my_valkey` em
  `127.0.0.1:9121`. O Prometheus faz o scrape de cada um sob o seu próprio job, `node`, `postgres` ou `valkey`, com as suas regras de alerta
  ([alertas](alerts.md#the-alerts)); uma configuração de scrape sua em `scrape.d` com o mesmo nome de job faz a execução falhar. Os
  exporters do node e do Redis vêm da distribuição, o do PostgreSQL do binário da versão dele. Ele se conecta como
  a role `prometheus`, membro de `pg_monitor`, e lê `pg_stat_statements`, que a execução carrega em
  `shared_preload_libraries`, reiniciando o PostgreSQL uma vez, e cria no banco de dados.
- **`my_alertmanager: true`** instala o Alertmanager da distribuição em `127.0.0.1:9093`, sem a porta de cluster dele,
  e o lista em `/etc/prometheus/alertmanagers.d/my.yml`. Ele envia cada alerta aos receptores de
  `my_alertmanager_receivers` que aceitam a severidade dele: um `page` na hora e de novo a cada hora, um `ticket` agrupado e
  de novo a cada dia ([severidades](alerts.md#prometheus-and-alertmanager)). Um receptor é um `email` para os endereços de
  `to`, por meio de `my_alertmanager_smtp_*`, ou um POST para `url`: um webhook de entrada do Slack ou do Mattermost (`slack`), do
  Discord (`discord`) ou o JSON do Alertmanager (`webhook`). Guarde as URLs e a senha no Ansible Vault. Para
  outros receptores e rotas, coloque uma configuração própria em `my_alertmanager_config`, que a execução verifica com
  `amtool check-config` e grava no lugar da configuração do role, como
  `my_alertmanager_config: "{{ lookup('file', 'alertmanager.yml') }}"`.
- **`my_otlp: true`** instala o OpenTelemetry Collector em `127.0.0.1:4318` e define `traces_exporter = otlp`
  ([Traces](running.md#traces)). Com `my_otlp_endpoint`, o Collector encaminha os traces a esse endpoint OTLP/HTTP,
  como um serviço de tracing, com `my_otlp_headers`. Aumente `traces_sample_ratio` em `my_config` para manter mais deles.
- **`my_grafana: true`** instala o Grafana a partir do [repositório apt dele](https://grafana.com/docs/grafana/latest/setup-grafana/installation/debian/)
  em `127.0.0.1:3000`, com o Prometheus como fonte de dados e o painel de
  [`deploy/monitoring/grafana/my.json`](../../deploy/monitoring/grafana/my.json), e o de cada exporter. Com
  `my_otlp` também, instala ainda o Tempo, que guarda os traces por `my_tempo_retention`, como fonte de dados de traces do Grafana.
  O cadastro e o acesso anônimo ficam desativados; `my_grafana_admin_password` passa a ser a senha de `admin` quando o Grafana
  inicia pela primeira vez, e mudanças posteriores precisam de `sudo grafana cli admin reset-admin-password`.

Acesse o Grafana por um túnel SSH, `ssh -L 3000:127.0.0.1:3000 social.example`, e depois `http://localhost:3000`. Com
`my_caddy` e `my_grafana_path: /grafana`, o Caddy o serve em vez disso em `https://social.example/grafana/`, onde
o login dele é tudo o que o protege.

O Alertmanager não tem login, então fica apenas no loopback e o Caddy nunca o serve. Acesse a interface dele, para silenciar alertas
durante a manutenção, por um túnel SSH, `ssh -L 9093:127.0.0.1:9093 social.example`, e depois `http://localhost:9093`.

<!-- source: media-in-amazon-s3-or-google-cloud-storage 9dd7d9b69c1b -->
## Mídia no Amazon S3 ou no Google Cloud Storage

Um bucket de uma nuvem não precisa de nenhuma variável própria: as configurações dele passam por `my_config` e `my_secrets`, e o que o
SDK da nuvem lê, por `my_environment` e `my_credential_files`. Deixe `my_garage` como false.

Amazon S3, ou outro armazenamento compatível com S3 como o Cloudflare R2, com uma chave de acesso:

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

Google Cloud Storage pela API JSON dele (`blob = gcs`), com a chave de uma conta de serviço que pode gravar no bucket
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

O Google Cloud Storage também responde à API do S3 com uma chave HMAC: `blob: s3`, `blob_s3_endpoint: https://storage.googleapis.com`
e a chave HMAC como `blob_s3_access_key_id` e `blob_s3_secret_access_key` ([`blob`](../reference/configuration.md#blob)).
Faça o backup de um bucket com as ferramentas da própria nuvem ([mídia em um bucket](backup.md#media-in-a-bucket)): uma atualização arquiva apenas
os diretórios do host.

<!-- source: on-the-host eb581195c35a -->
## No host

| Caminho | O que é |
| --- | --- |
| `/etc/systemd/system/my.service` | O serviço. Executa `/opt/my/current/my serve` como o usuário `my`, que pode abrir as portas 80 e 443 e gravar apenas em `/var/lib/my`, e dá ao servidor 35 segundos para parar ([Parar o servidor](running.md#stop-the-server)) |
| `/etc/systemd/system/my.socket` | As portas do serviço, a partir da v0.4.6: o systemd as mantém, então as conexões esperam enquanto o serviço reinicia ([Reiniciar sem recusar conexões](running.md#restart-without-refusing-connections)). Pare-o junto com o serviço: `sudo systemctl stop my.socket my` |
| `/etc/my/my.toml` | As configurações de `my_config` |
| `/etc/my/my.env` | `MY_CONFIG`, as variáveis de `my_environment` e o `MY_<KEY>_FILE` de cada segredo, lidos pelo serviço |
| `/etc/my/secrets/` | Um arquivo por segredo, legível apenas por `my` |
| `/etc/my/credentials/` | Os arquivos de `my_credential_files`, legíveis apenas por `my` |
| `/usr/local/sbin/my` | Executa um comando do `my` como o serviço faz, com o usuário, a configuração e o diretório de trabalho dele: `sudo my tls status`, `sudo my admin ...` ([CLI de administração](admin-cli.md)). `MY_BINARY` nomeia outro binário, como uma versão que ainda não está em execução |
| `/opt/my/releases/<version>/` | As últimas versões instaladas, com os arquivos delas ao lado (`my_keep_releases`) |
| `/var/backups/my/` | Os arquivos e dumps que as últimas atualizações fizeram (`my_keep_releases`) |

O servidor grava os logs no journal: `journalctl -u my` (e `-u my-worker`, `-u my-sfu` com `my_sfu`).

<!-- source: upgrade 8c05c91a3491 -->
## Atualizar

Leia as notas da versão, depois mude `my_version` para a nova versão ([Pulando versões](database.md#skipping-releases)
diz quais você pode pular) e confira o que a atualização faria. Isto executa `my upgrade -dry-run` da nova versão com
a configuração instalada, mostra o SQL que aplicaria e as etapas de atualização de dados que executaria, e não muda mais nada:

```sh
ansible-playbook site.yml --ask-vault-pass -e '{"my_upgrade_dry_run": true}'
```

Depois execute o playbook como de costume. Quando `my_version` difere da versão em execução, ele segue
[Atualizando](database.md#upgrading). Ele só entra no [modo de manutenção](maintenance.md) quando o servidor em execução
não consegue continuar rodando ao lado da atualização, e mostra qual destas condições valeu, ou que nenhuma valeu:

- a versão principal muda, como de `v0.x` para `v1.x`;
- `my_upgrade_maintenance` é `true`;
- o `my upgrade -dry-run` da nova versão lista uma etapa de atualização de dados a executar ou um plano que apaga uma
  tabela ou uma coluna, ou não permite saber;
- o banco de dados é SQLite, cujo arquivo e único gravador exigem o servidor parado.

Defina `my_upgrade_maintenance: true` (ou `-e '{"my_upgrade_maintenance": true}'`) para entrar nele mesmo assim. Em seguida, a
execução:

1. Só com o modo de manutenção: reinicia o servidor nele, por meio do drop-in do systemd
   `/etc/systemd/system/my.service.d/maintenance.conf`, que uma reinicialização da máquina mantém.
2. Arquiva `my_data_dir`, com o banco de dados SQLite e a mídia, como
   `/var/backups/my/my-<previous>-to-<new>.tar.gz`, e faz um dump do PostgreSQL. Sem o modo de manutenção, o dump é
   consistente, e um arquivo de mídia que some nesse meio-tempo fica de fora.
3. Executa o `my upgrade` da nova versão.
4. Aponta `/opt/my/current` para a nova versão, remove o drop-in, reinicia uma única vez e espera até `/readyz` responder `200`.
5. Remove as versões mais antigas e os backups das atualizações mais antigas. Os 3 últimos de cada permanecem, entre eles a versão em execução e a anterior; `my_keep_releases` define outro número, e `0` mantém todos. Uma execução que falha antes deste passo não remove nada. Para manter um backup por mais tempo, copie-o para outro lugar antes da atualização.

O modo de manutenção serve HTTP simples em `listen`, ou em `:8080` quando `listen` não está definido, seja qual for o valor de `tls`, então com
`tls = acme` nada responde na porta 443 durante a atualização
([Servindo HTTPS pelo servidor](running.md#serving-https-from-the-server)); com o [Caddy](#caddy), a página de manutenção responde.

Uma versão cujo plano remove de propósito uma tabela ou uma coluna diz isso em suas notas. `my upgrade` recusa esse plano a menos que receba `-allow-destructive`: leia o plano com `my_upgrade_dry_run` e então execute essa única atualização com `-e '{"my_upgrade_allow_destructive": true}'`, em vez de defini-lo no inventário. A atualização entra no modo de manutenção e faz primeiro o backup, como acima.

Se `my upgrade` falhar, a execução para com a saída dele, o nome do backup e o servidor na versão anterior: em modo de
manutenção quando a atualização entrou nele, e rodando como antes caso contrário. Corrija a causa e execute o playbook de novo: as etapas que foram concluídas não encontram mais nada a fazer. Uma execução
cujo `my_version` já está em execução não toca no servidor.

<!-- source: rolling-back 442c4739c579 -->
### Voltando atrás

Não há migrações reversas ([Voltando atrás](database.md#rolling-back)). Para voltar, restaure o backup que a
atualização fez e execute a versão anterior:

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

Depois defina `my_version` de volta para a versão anterior e execute o playbook. Ele passa pela atualização para essa versão,
cujas etapas não encontram nada a fazer no banco de dados restaurado, aponta `/opt/my/current` de volta e inicia o servidor.
