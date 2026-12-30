<!-- source: running-the-server-start-stop-and-health-checks 5164430b3203 -->
# Executando o servidor: iniciar, parar e verificações de saúde

Como iniciar e parar o servidor, obter a imagem dele e acompanhá-lo enquanto roda: métricas, traces, a fila de jobs e verificações de saúde.

<!-- source: start-the-server c19e1ea32f07 -->
## Iniciando o servidor

```sh
my config check   # report every configuration problem at once
my config check -instance   # also warn about instance settings that are not set (opens the database)
my serve          # start according to the configured role (-config <file> reads a TOML file)
my version        # print the version of the binary
```

`my serve` valida a configuração, constrói os adaptadores de banco de dados, de fila de jobs e de gerenciamento de chaves, e aceita HTTP em `listen`.
Com `tls = off`, o padrão, ele fala HTTP/1.1 simples ali: coloque na frente um proxy reverso ou balanceador de carga que termine o HTTPS (e HTTP/2 ou HTTP/3 para os clientes) e encaminhe por HTTP/1.1.
Para servir HTTPS sem um proxy, veja [Servindo HTTPS pelo servidor](#serving-https-from-the-server).
As atualizações em tempo real (`GET /api/v1/streaming`, os streams das linhas do tempo local e federada e os streams das salas de chat de voz) são respostas de longa duração que enviam um comentário de heartbeat a cada 30 segundos (15 em uma sala de voz) e permanecem abertas enquanto ociosas.
O proxy não deve armazenar essas respostas em buffer (nginx: o servidor envia `X-Accel-Buffering: no`), e o timeout de ociosidade ou de leitura dele precisa ser maior que o intervalo do heartbeat.
Ele não aplica o esquema nem executa as etapas de atualização de dados: execute `my schema apply` e depois `my db upgrade` antes de iniciar (veja [Banco de dados](database.md); as atualizações executam os dois como parte de [Atualizando](database.md#upgrading)). Até `my db upgrade` ter registrado todas as etapas da versão, `/readyz` responde `503`.
Na configuração do Docker Compose (`deploy/docker/compose.yaml`; veja [Implantando com Docker Compose](deploy-docker-compose.md)), os serviços avulsos `schema` e `upgrade` executam `my schema apply` e `my db upgrade` antes de o servidor iniciar.
Se o esquema não foi aplicado, o processo ainda inicia e a prontidão retorna 503, e ele não serve mais nada até o esquema existir.

O primeiro `my serve` ou comando `my` que usa o banco de dados grava `host` e `account_domain` nele. Quando a configuração difere dos valores gravados, `my serve` registra `start failed` com os dois pares de valores e termina com o código 1, e os comandos imprimem o mesmo erro. As exceções são `my schema apply` e `my db backup`, que não verificam, e o modo de manutenção, que não lê o banco de dados. `my config check -instance` e `my db upgrade -check` verificam, mas não gravam nada.
Um processo que não pôde ler o banco de dados quando iniciou não está pronto até poder, e até lá ele não executa jobs e responde `503` com `Retry-After` a toda requisição, exceto as verificações de saúde (`/healthz`, `/readyz`, `/health/live`, `/health/ready`, `/api/v1/instance/health`). Isso também é o que acontece com um servidor iniciado antes de `my schema apply`. Se ele então encontrar valores diferentes, ele para com o mesmo erro.

No perfil `production`, `my config check` também verifica se as configurações válidas servem a uma instância de produção: erros, como um `host` que outros servidores não alcançam ou uma KEK que não é aleatória, fazem-no terminar com 1, e avisos, como `mail = none`, não.
`my serve` registra os dois como avisos quando inicia, mas inicia mesmo assim, então execute `my config check` como uma etapa da implantação.
A [lista de verificação de produção](production-checklist.md) lista as verificações e o que conferir à mão antes de entrar no ar.

| `role` | HTTP | Worker de jobs |
| --- | --- | --- |
| `all` (padrão) | Todas as rotas | Executa |
| `web` | Todas as rotas | Não executa |
| `worker` | Apenas verificações de saúde (para sondas da plataforma) | Executa |
| `sfu` | Verificações de saúde e o WebSocket do nó de mídia de `voice = sfu`, que recebe o áudio nas próprias portas UDP e TCP ([Chat de voz](voice.md#run-media-nodes)) | Não executa |

Os logs vão para a saída de erro padrão como JSON Lines. Toda linha tem `level` (`DEBUG`, `INFO`, `WARN`, `ERROR`) e `severity`, o mesmo nível na forma que o Cloud Logging lê (`DEBUG`, `INFO`, `WARNING`, `ERROR` e `CRITICAL` para um erro que para o processo).
Os logs gravados ao tratar uma requisição trazem um `request_id`, e o mesmo ID é retornado no cabeçalho de resposta `X-Request-Id`.
Se o `X-Request-Id` da requisição tem no máximo 128 caracteres de letras, dígitos e `-_.:`, ele é usado como está, como o ID atribuído por um balanceador de carga.
Os logs dentro de um trace (requisições e jobs) também trazem `trace_id` e `span_id` (veja [Traces](#traces)).
Com `logs_exporter = gcp`, para o Cloud Run, as linhas também trazem os campos do Cloud Logging que vinculam uma linha ao seu trace no Cloud Trace, e cada linha de acesso a sua requisição como `httpRequest`; os demais campos ficam como estão.

Com `logs_exporter = otlp`, o servidor envia as linhas como registros de log do OpenTelemetry por OTLP/HTTP ao receptor em `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` ou `OTEL_EXPORTER_OTLP_ENDPOINT` (padrão `http://localhost:4318`), com `OTEL_EXPORTER_OTLP_HEADERS`.
Cada registro traz os campos da sua linha como atributos e o trace e o span da sua linha, então um OpenTelemetry Collector para o qual cada host envia reúne os logs de todos eles em um só lugar, ao lado dos seus traces (`traces_exporter = otlp`).
As linhas escritas antes de o servidor iniciar, e os registros que o receptor não aceitou, continuam indo para a saída de erro padrão, seguidos de uma linha `otlp logs export failed`.
Uma rajada de mais de 2.048 linhas enquanto o receptor está lento descarta as linhas que não cabem na fila de envio.
Um pipeline mínimo do Collector para os logs:

```yaml
receivers:
  otlp:
    protocols:
      http:
        endpoint: 0.0.0.0:4318
exporters:
  otlphttp:
    endpoint: http://loki:3100/otlp # any receiver of OTLP logs, such as Loki
service:
  pipelines:
    logs:
      receivers: [otlp]
      exporters: [otlphttp]
```

Cada requisição HTTP e cada execução de job grava uma linha quando termina. A linha tem os mesmos nomes e valores dos rótulos das [métricas](#metrics) abaixo,
então, com `metrics_exporter = none`, uma plataforma pode criar métricas baseadas em logs (contadores e distribuições) a partir dessas linhas.

| Linha (`msg`) | Campos |
| --- | --- |
| `http request` (`INFO`; as verificações de saúde usam `DEBUG`) | `http.request.method`, `http.route`, `my.surface` e `http.response.status_code` (um número) têm os mesmos valores dos rótulos de `http.server.request.duration`. Também `duration_seconds` (um número de segundos), `url.path` (o caminho sem a query string), `http.response.body.size` e `request_id`. `http.route` e `my.surface` ficam ausentes em requisições que não chegaram a uma rota (verificações de saúde, requisições recusadas antes do roteamento), e a métrica não as conta. Uma requisição cujo cliente saiu antes de o servidor poder responder tem o status `499` em vez de um 5xx, a menos que um handler tenha entrado em panic; o cliente não recebeu nada, então ela não conta como erro do servidor |
| `job` (`INFO` em caso de sucesso e para `postponed`, `WARN` para `retry`, `ERROR` para `dead`) | `my.job.type` e `my.outcome` têm os mesmos valores dos rótulos de `my.job.duration`. Também `duration_seconds` (`my.job.duration`), `wait_seconds` (`my.job.wait`), `job_id`, `attempt` e `error` em caso de falha |
| `error report` (`ERROR`; `CRITICAL` para uma falha que para o processo) | Uma linha por erro relatado ([Relatórios de erros](#error-reports)) |

Com `metrics_exporter = none`, as linhas `http request` e `job` também trazem as [métricas do sistema](#system-metrics) dos adaptadores e do pool do banco de dados.
Quando a requisição ou o job executou operações de fila, de armazenamento chave-valor, de stream ou de blobs: `my.adapter.operations.total`, `my.adapter.errors.total` e
`my.adapter.errors`, os erros por `my.adapter` (como `{"kv.valkey": 2}`). `db.client.connection.usage`, as conexões usadas sobre o máximo do pool,
quando ele tem um. Quando não é zero, `my.db.client.connection.waits`, `db.client.connection.wait_time` (segundos) e `db.client.connection.timeouts`: o aumento
desde a linha anterior do processo, então a soma deles nas linhas é o total do processo.

<!-- source: error-reports 0228af7c33dd -->
### Relatórios de erro

O guia [Relatório de erros](error-reporting.md) explica onde ler essas linhas em cada plataforma, a tela Erros, as notificações e o envio de relatórios a um rastreador de erros.

O servidor relata os erros que precisam da atenção do operador como uma linha `error report` cada um:

- um panic em um handler HTTP, um job ou uma tarefa em segundo plano;
- um erro por trás de uma resposta 5xx da API de cliente, da API de administração, das páginas de login, do ActivityPub, do OAuth ou da mídia;
- um job que falha de vez (`dead`): esgotou as tentativas ou se recusou a executar de novo. As entregas que desistiram porque o outro servidor continuava falhando não são relatadas;
- uma falha ao iniciar: uma configuração inválida, ou um banco de dados ou adaptador que não pode ser configurado.

Respostas 4xx, novas tentativas de jobs, o modo de manutenção, verificações de prontidão que falharam, requisições cujo cliente foi embora e falhas causadas por outros servidores não são relatadas; as métricas e as demais linhas de log cobrem esses casos.

Quando o cliente de uma requisição vai embora, as outras linhas de erro do servidor para essa requisição são escritas em `INFO` em vez de `WARN` ou `ERROR`, já que a maioria só diz que a requisição foi cancelada.

A linha está na forma que o Google Cloud Error Reporting lê: no Cloud Run, os relatórios aparecem no Error Reporting agrupados como erros sem nenhuma configuração. Em outras plataformas é uma linha JSON simples:

| Campo | Valor |
| --- | --- |
| `@type`, `serviceContext` | O tipo de evento do Error Reporting, e `{"service": "my", "version": "<version>"}` |
| `my.error.fingerprint` | 32 dígitos hexadecimais iguais para toda ocorrência do mesmo erro: construídos a partir da origem, do lugar, do tipo do erro e das funções do servidor na pilha, sem números de linha |
| `my.error.source`, `my.error.kind` | `server` (ou `web`), e `panic` ou `error` |
| `my.error.where` | Onde aconteceu: `<surface> <method> <route>` para uma requisição (como `client_api GET /api/v1/statuses/{id}`), o tipo de job para um job, o nome da tarefa para uma tarefa em segundo plano, `startup` para uma falha ao iniciar |
| `my.role`, `deployment.environment.name` | O `role` do processo e `errors_environment` |
| `request_id`, `job_id`, `attempt`, `trace_id`, `span_id` | Os IDs para encontrar as linhas da requisição ou do job do mesmo erro, quando ele os tem |
| `context.httpRequest` | Para um erro de uma requisição: `method`, `url` (a rota, como `/api/v1/statuses/{id}`, nunca o caminho que o cliente pediu) e `responseStatusCode`, o status respondido (500) |
| `message` | No fim da linha: `<type>: <message>`, uma quebra de linha e a pilha do Go |

Antes de um relatório sair do processo, na mensagem as URLs, os endereços de e-mail, os identificadores `@user@host`, os endereços IP, os UUIDs e ULIDs e os números de 10 dígitos ou mais são substituídos por `<url>`, `<email>`, `<acct>`, `<ip>`, `<id>` e `<n>`, e ela é cortada em 1 KiB.
A pilha mantém as posições de arquivo mas não os valores dos argumentos das suas linhas de função (eles aparecem como `(...)`), e é cortada em 16 KiB. Nenhum relatório carrega corpo de requisição, cabeçalho, query, cookie, conta, nome de usuário, endereço IP ou User-Agent.
Nenhuma outra linha carrega uma pilha, então o Error Reporting encontra apenas as pilhas dessas linhas.

O nome de um campo é uma chave única que contém `.`; ele não é aninhado. Coloque-o entre aspas em filtros e extrações do Cloud Logging (por exemplo `jsonPayload."http.route"`, e `EXTRACT(jsonPayload.duration_seconds)` para um valor de distribuição).
Os campos usados como rótulos recebem valores de um conjunto finito apenas; `url.path`, `request_id` e `job_id` nunca são rótulos.

Com `metrics_exporter = emf`, essas duas linhas são as próprias linhas EMF. A linha `http request` carrega o valor de `http.server.request.duration`, e a linha `job` carrega os valores de `my.job.duration` e `my.job.wait` (chaves com o nome das métricas),
além da diretiva `_aws`, `service.name`, `service.version`, `my.role` e `service.namespace` (o `host`). Essas três métricas não são escritas em nenhuma outra linha. Os campos que você escolhe em `metrics_emf_dimensions` são escritos como strings, como o EMF exige (por exemplo a dimensão `http.response.status_code` é `"200"`).
Os logs vão para a saída de erro padrão e as outras linhas EMF vão para a saída padrão. O driver de log `awslogs` do ECS envia ambas ao CloudWatch Logs, então as métricas são extraídas das duas.

<!-- source: docker-compose-files 097a7e58f3b1 -->
## Arquivos do Docker Compose

`deploy/docker/` guarda o que implanta uma instância. `compose.yaml` executa sozinho, e os outros arquivos se sobrepõem a ele.

| Arquivo | Adiciona | Use quando |
| --- | --- | --- |
| `compose.yaml` | O servidor e seus serviços avulsos de banco de dados, em SQLite e arquivos de mídia no volume `data` | Sempre |
| `compose.postgres.yaml` | PostgreSQL em um contêiner, no volume `postgres` | Você quer PostgreSQL nesta máquina. Para um servidor PostgreSQL em outro lugar, deixe-o de fora e defina `MY_DATABASE` e `MY_DATABASE_URL` em `.env` |
| `compose.s3.yaml` | Mídia em um bucket compatível com S3; com `COMPOSE_PROFILES=garage` também um armazenamento [Garage](https://garagehq.deuxfleurs.fr/) de um nó no volume `garage` | A mídia ultrapassa um disco, ou você a quer em um bucket. Sem o perfil, o armazenamento é o externo das configurações `MY_BLOB_S3_*` |
| `compose.caddy.yaml` | Caddy, com certificados TLS nas portas 80 e 443 | `MY_HOST` é um domínio público e nada mais termina o TLS nesta máquina |
| `compose.sfu.yaml` | Chat de voz com um nó de mídia: o servidor se divide em `role = web`, `worker` e `sfu`, e o Caddy envia o WebSocket do nó ao nó. Exige `compose.postgres.yaml` e `compose.caddy.yaml` | Você quer `voice = sfu` ([Chat de voz](voice.md#docker-compose)) |
| `compose.build.yaml` | Constrói a imagem a partir de um checkout | Você executa o seu próprio build |

Escolha o banco de dados e o armazenamento de mídia antes da primeira inicialização: os dados não se movem sozinhos quando os arquivos mudam
([Backup](backup.md) mostra o que precisa ser movido).

**Sobreponha os arquivos** com opções `-f` nessa ordem, ou nomeie-os uma vez em `.env`, para que todo comando `docker compose` posterior
(`exec`, `logs`, `pull` e os dos outros guias) use os mesmos arquivos:

```sh
cd deploy/docker
cp example.env .env
# In .env: COMPOSE_FILE=compose.yaml:compose.postgres.yaml:compose.caddy.yaml
```

Um arquivo chamado `compose.override.yaml` no diretório é lido apenas quando nem `-f` nem `COMPOSE_FILE` nomeiam arquivos. Com
eles, liste-o também.

**Configurações.** Copie `example.env` para `.env`. O Compose lê `.env` para preencher as variáveis dos seus arquivos e entrega o arquivo
inteiro aos contêineres do servidor, então toda configuração da [referência de configuração](../reference/configuration.md) funciona
sendo definida ali. O modelo lista todas, com uma frase sobre cada uma.

- A chave de criptografia de chaves fica fora de `.env`, no arquivo `secrets/kek`, e os contêineres a leem como o segredo do Docker
  `/run/secrets/my_kek`, então ela nunca vira uma variável de ambiente. Uma linha `MY_KEK` em `.env` para o servidor, que
  recusa `MY_KEK` e `MY_KEK_FILE` juntos ([gerenciando a chave](key-management.md)).
- O servidor executa como o usuário `65532`, e o Compose monta o arquivo com as permissões que ele tem, então o arquivo precisa ser
  legível por outros. Guarde-o em um diretório em que só você entra, como fazem os comandos em `example.env`.
- Os outros segredos chegam aos contêineres como variáveis de ambiente. Para passar um como arquivo no lugar, monte-o com um segredo
  em um `compose.override.yaml` seu e defina o `<NAME>_FILE` dele, como o `compose.yaml` faz para a chave.
- `.env` guarda segredos: `chmod 600 .env`, e guarde uma cópia com os seus backups.
- `MY_LISTEN` continua `:8080`, já que os arquivos se conectam a essa porta, a menos que o servidor sirva HTTPS por conta própria
  ([Servindo HTTPS pelo servidor](#serving-https-from-the-server)).

**TLS com o Caddy.** Defina `MY_HOST` como um domínio cujo DNS aponta para a máquina, com as portas 80 e 443 acessíveis pela
internet, e remova `MY_WEB_ORIGIN` de `.env`. O Caddy obtém e renova o certificado por conta própria na primeira requisição.
O servidor confia no `X-Forwarded-For` dos pools de endereços padrão do Docker; defina `MY_TRUSTED_PROXIES` se os seus forem diferentes.

**Enquanto o servidor reinicia**, o Caddy segura as requisições por até 30 segundos e as repassa quando o servidor escuta, em vez de responder `502`. Se o servidor continuar parado,
um visitante espera esses 30 segundos até o erro.

**O Garage incluído.** `compose.s3.yaml` com `COMPOSE_PROFILES=garage` precisa dos valores que `example.env` lista no topo.
O serviço avulso `garage-init` prepara o armazenamento a cada `up`. Ele fica dentro da rede do Compose, já que o servidor
serve a mídia por conta própria. Um nó é um disco: faça backup do volume `garage` ou do bucket ([Backup](backup.md#media-in-a-bucket)).

<!-- source: serving-https-from-the-server 7b583c946805 -->
## Servindo HTTPS pelo servidor

O `my` pode servir HTTPS por conta própria, para que uma máquina pequena execute o servidor inteiro como um binário com um domínio e as portas 80 e 443,
sem um proxy reverso. Com `tls = acme`, ele obtém os certificados de uma autoridade certificadora ACME, como o Let's
Encrypt. Com `tls = files`, ele serve um certificado e uma chave que você fornece e mantém atualizados com outra ferramenta, como
o certbot.

```sh
MY_TLS=acme
MY_TLS_ACME_AGREE_TERMS=true            # you agree to the terms of service of the certificate authority
# MY_TLS_ACME_EMAIL=ops@social.example  optional contact of the account
# MY_LISTEN=:443          the default with tls other than off
# MY_TLS_HTTP_LISTEN=:80  the default; empty opens no port 80
```

```sh
MY_TLS=files
MY_TLS_CERT_FILE=/etc/letsencrypt/live/social.example/fullchain.pem
MY_TLS_KEY_FILE=/etc/letsencrypt/live/social.example/privkey.pem
```

- **Portas.** O servidor serve HTTPS em `listen` (`:443` por padrão quando `tls` não é `off`). Em `tls_http_listen` (`:80`
  por padrão) ele redireciona requisições `GET` e `HEAD` para o mesmo caminho em `https` com `301`, e responde `400` a qualquer outro
  método, para que nenhum corpo de requisição trafegue em texto simples.
- **Hosts.** O servidor serve `host` e o host de `web_origin` quando for diferente. Um handshake para qualquer outro nome
  falha sem um certificado, e nunca faz o servidor pedir um.
- **Conexões.** TLS 1.2 ou posterior com as suítes de cifras padrão do Go, HTTP/2 e HTTP/1.1, no máximo 64 KiB de cabeçalhos
  de requisição e no máximo 100 streams simultâneos em uma conexão HTTP/2. Os timeouts são os do HTTP simples. O servidor
  ainda adiciona `Strict-Transport-Security` a toda resposta ([Cabeçalhos de segurança](#security-headers)).
- **Papéis.** Apenas os papéis `web`, `all` e `sfu` escutam com TLS. Um nó de mídia (`role = sfu`) serve o host de
  `voice_sfu_public_url` em vez de `host`. Um `worker` serve as verificações de saúde em HTTP simples em
  `listen` (`:8080` por padrão) e não abre a porta 80.
- **Endereços de cliente.** Sem um proxy na frente, o par da conexão é o cliente: deixe `trusted_proxies` vazio.
  Defina-o apenas quando uma CDN na frente se conecta ao servidor por `https`.
- **Modo de manutenção.** `my serve -maintenance` não lê nem `tls` nem os certificados e responde em HTTP simples em
  `listen` (`:8080`, a menos que você o defina), então aponte `MY_LISTEN` e o seu firewall para essa porta enquanto ele executa, ou mantenha um
  proxy reverso para a manutenção.

<!-- source: certificates-from-an-acme-certificate-authority 52037a75d641 -->
### Certificados de uma autoridade certificadora ACME

Com `tls = acme`, o servidor pede um certificado para cada um dos seus hosts que não tem um, à autoridade certificadora
em `tls_acme_directory` (Let's Encrypt por padrão).

- **Antes de começar.** `host` precisa ser um nome DNS que aponta para o servidor, e as portas 443 e 80 precisam estar acessíveis pela
  internet: a autoridade certificadora verifica que o servidor controla o nome conectando-se a ele. Ela responde em
  `listen` (o desafio TLS-ALPN-01) ou em `tls_http_listen` (o desafio HTTP-01), então um `tls_http_listen` vazio
  ainda funciona só com a porta 443. Certificados curinga e validação por registros DNS não estão disponíveis.
- **Primeira inicialização.** O servidor começa a escutar sem esperar um certificado e depois os pede. Até um host ter o
  certificado dele, um handshake para ele falha; com o Let's Encrypt os primeiros certificados costumam chegar em um minuto. O log
  diz `obtained a TLS certificate` para cada host e `the TLS certificate could not be obtained` com o motivo quando um
  pedido falha.
- **Renovações.** O servidor renova cada certificado no momento que a autoridade certificadora sugere para ele (ACME Renewal
  Information): ele escolhe uma vez um horário aleatório dentro da janela sugerida, o mantém enquanto a janela continua e pergunta de novo
  como o `Retry-After` da autoridade diz, ao menos a cada 12 horas, para que uma autoridade que precise substituir certificados
  antes possa mover a janela. Quando a autoridade não oferece essa janela, o servidor renova depois de dois terços da
  vida do certificado, ou depois da metade dela para um certificado válido por menos de 10 dias. Uma renovação informa à
  autoridade qual certificado ela substitui, o que a mantém fora dos limites de taxa do Let's Encrypt. O certificado atual
  continua em serviço até a renovação chegar, e uma renovação que falha espera como um primeiro pedido.
- **Pedidos com falha.** Depois de um pedido com falha, o servidor espera antes do próximo para o mesmo host: 1 minuto depois da
  primeira falha, 10 minutos depois da segunda, 100 minutos depois da terceira e depois um dia, para ficar dentro dos
  limites da autoridade certificadora. A espera é guardada no banco de dados e sobrevive a reinícios. Corrija a causa (DNS, um firewall,
  uma porta) e o próximo pedido sai quando a espera termina.
- **Onde eles são guardados.** A conta com a autoridade certificadora, os certificados e o registro de cada pedido
  são guardados no banco de dados; as chaves privadas são seladas com a chave de criptografia de chaves, como os outros segredos
  ([gerenciamento de chaves](key-management.md)). Um backup do banco de dados os inclui, e um servidor reiniciado serve os
  certificados guardados na hora, sem pedir. Trocar a chave de criptografia de chaves os envolve de novo; isso não pede novos
  certificados.
- **Vários processos.** Os processos que compartilham o banco de dados e o armazenamento `kv` se coordenam: um pede o certificado de
  um host enquanto os outros esperam e depois o carregam, e o processo a que a autoridade certificadora se conectar responde à
  verificação dela. Use `kv = db` ou `kv = valkey`; `kv = memory` é recusado, a menos que um processo execute tudo (`role = all`).
  O processo que obtém um certificado avisa os outros pelo broker de [`stream`](../reference/configuration.md#stream), e eles o servem em
  segundos; cada processo `web` com `tls = acme` portanto continua escutando no broker. Com `stream = hub`, ou quando um
  aviso se perde, todo processo ainda lê os certificados atuais do banco de dados a cada 5 minutos, e a cada
  minuto depois que o certificado dele chegou ao horário de renovação, então uma renovação chega a eles bem antes de o certificado antigo
  expirar.
- **Perfis.** `tls_acme_profile` escolhe um perfil que a autoridade certificadora oferece, como `shortlived` no Let's
  Encrypt. Vazio usa o padrão dela. Depois de uma mudança de perfil, a próxima renovação o segue, e o certificado que ela traz
  é servido mesmo quando expira antes do que ele substitui.

Para experimentar sem gastar os limites do ambiente de produção do Let's Encrypt, comece pelo ambiente de staging dele,
que emite certificados em que os navegadores não confiam, com limites muito mais altos:

```sh
MY_TLS_ACME_DIRECTORY=https://acme-staging-v02.api.letsencrypt.org/directory
```

Quando o log disser que os certificados foram obtidos e `curl -kv https://social.example/` mostrar um certificado de
`(STAGING)`, remova a configuração e reinicie. O servidor registra uma nova conta no ambiente de produção e
pede os certificados dele ali; os de staging ficam no banco de dados e deixam de ser servidos.

<!-- source: certificates-from-files 35f16ea23b33 -->
### Certificados de arquivos

Com `tls = files`, `tls_cert_file` guarda primeiro o certificado do servidor e depois os intermediários dele (o
`fullchain.pem` do certbot); `tls_key_file` guarda a chave dele. O certificado precisa cobrir `host`, e ele também serve o host de
`web_origin` quando for diferente e o certificado o cobrir.

O servidor olha os horários de modificação dos dois arquivos a cada minuto e os carrega de novo quando qualquer um muda, sem
reiniciar. Um par que ainda não corresponde (um certificado novo antes da chave nova) mantém o certificado anterior em
serviço até a próxima verificação, e o log diz o motivo.

<!-- source: commands-and-metrics de97a3993e6b -->
### Comandos e métricas

`my tls` mostra e controla os certificados com a configuração do servidor, a partir de qualquer máquina que alcance o
banco de dados (a [CLI de administração](admin-cli.md#tls-certificates)):

```sh
my tls status                                          # each host: certificate, renewal, latest orders
my tls renew -host social.example                      # order now, without waiting
my tls revoke -host social.example -reason key_compromise
```

- **`status`** mostra, para cada host, o certificado atual (o número de série, o emissor e a validade), quando ele é renovado (a
  janela da autoridade certificadora, ou o horário derivado da vida dele), quantos pedidos seguidos não obtiveram nenhum e
  os últimos pedidos com seus erros. Com `tls = files` ele mostra o certificado de `tls_cert_file`.
- **`renew`** pede um certificado agora, ignorando o horário de renovação e a espera depois de pedidos com falha: execute-o depois de
  corrigir a causa dos pedidos com falha. O servidor em execução responde à verificação da autoridade certificadora, então ele precisa estar
  no ar, e os processos dele servem o novo certificado em segundos, ou em 5 minutos com `stream = hub`.
- **`revoke`** primeiro pede um certificado que substitui o atual e depois pede à autoridade certificadora que revogue
  o atual e o registra; todo processo deixa de servir o certificado revogado em segundos, ou em 5
  minutos com `stream = hub`. Use `key_compromise` quando a chave privada pode ser conhecida por outros, `superseded` ou
  `operator` caso contrário. Quando o substituto não pode ser pedido, a revogação segue em frente: os processos servem o
  certificado anterior do host se ele não foi revogado, ou nada até o servidor obter um novo.
- `renew` e `revoke` exigem `tls = acme` e um `kv` diferente de `memory`, já que os processos a que a autoridade
  certificadora se conecta leem as respostas às verificações dela do armazenamento `kv`. Com `tls = files` eles são recusados: renove
  ou revogue o certificado com a ferramenta que grava os arquivos.

Com [`metrics_exporter`](#metrics) definido, crie alertas para `my.tls.certificate.expiry` abaixo de 7 dias e para
`my.tls.order.consecutive_failures` de 3 ou mais ([alertas](alerts.md#mytlscertificateexpiring)): uma renovação com falha aparece
semanas antes de o certificado expirar.

<!-- source: checks-and-running-it 983028d27675 -->
### Verificações e execução

Com `tls = acme`, `my config check` relata como erros termos com os quais não se concordou, um `host` que é um endereço IP, `localhost`
ou um nome sem ponto, um `tls_acme_directory` que não é uma URL `https` e `kv = memory` com um `role` diferente de
`all`. Com `tls = files`, ele relata como erros um certificado ou uma chave que não pode ser lido, uma chave que não corresponde ao
certificado e um certificado que não cobre `host`, expirou ou ainda não é válido, e avisa quando
restam menos de 14 dias. Ele avisa quando `trusted_proxies` está definido com `tls` diferente de `off`. Com `tls = off` ele avisa
quando `listen` é a porta 80 ou 443 em um endereço diferente de loopback, já que nada parece terminar o TLS na frente do
servidor; o servidor registra o mesmo aviso uma vez por inicialização quando um servidor assim, com `trusted_proxies` vazio, recebe uma requisição
HTTP simples de um endereço diferente de loopback.

**systemd.** Portas abaixo de 1024 exigem uma capability para um usuário diferente de root. Dê-a ao serviço e a mais nada:

```ini
[Service]
User=my
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
```

Com `tls = files`, o usuário também precisa ler os arquivos de certificado. Com o certbot, os diretórios `live` e `archive` dele
são legíveis apenas pelo root: dê ao grupo do serviço acesso (`chgrp` e `chmod g+rx` nos diretórios, `g+r` nas
chaves), ou copie os arquivos em um deploy hook para um diretório que o serviço leia.

**Docker.** O Docker 20.10 e posteriores deixam um contêiner abrir portas abaixo de 1024 sem uma capability, então a imagem funciona como
está. A imagem define `MY_LISTEN=:8080`, então defina `MY_LISTEN=:443` em `.env` e publique as duas portas em um
`compose.override.yaml` (`ports: ["80:80", "443:443"]`). Com `tls = files`, monte os arquivos de certificado somente para leitura
onde `MY_TLS_CERT_FILE` e `MY_TLS_KEY_FILE` apontam; o servidor executa como o usuário `65532`, que precisa poder lê-los.
Com `tls = acme` não há nada a montar: os certificados ficam no banco de dados.
Deixe de fora `compose.caddy.yaml`, que tomaria as mesmas portas. Isso não vale com `network_mode: host`, em que
o contêiner compartilha a rede da máquina e precisa da mesma capability que um serviço fora de um contêiner.

**Em comparação com o Caddy.** Servir HTTPS pelo `my` abre mão do HTTP/3, da compressão das respostas (o servidor envia os arquivos do
cliente web comprimidos e não comprime mais nada), de um log de acesso próprio (as linhas de log `http request` do servidor continuam) e de certificados validados por
DNS, inclusive certificados curinga. Mantenha `compose.caddy.yaml`, ou outro proxy, quando precisar de qualquer um destes.

<!-- source: get-the-image 123f0112b538 -->
## Obter a imagem

A imagem do servidor é `ghcr.io/mycroblog/my`, pública, para `linux/amd64` e `linux/arm64`, com todos os adaptadores.

| Tag | Aponta para | Use para |
| --- | --- | --- |
| `0.1.0` | Essa versão, para sempre | Nomear uma versão |
| `0.1` | O patch mais recente da `v0.1` | Docker Compose, que aplica o schema a cada `up` |
| `0.1.0-rc.1` | Essa pré-versão | Testar uma versão antes de ela sair |
| `nightly` | O commit mais recente de `main` que passou nos testes noturnos, movido a cada noite em que muda | Experimentar mudanças antes de uma pré-versão, em uma instância que você possa descartar |

Não há `latest` nem `0`: ambos atravessariam uma versão menor, e cada atualização para uma nova versão menor precisa passar [pela anterior](database.md#skipping-releases). Nomeie uma versão em todo comando; `docker pull ghcr.io/mycroblog/my` sozinho falha com `manifest unknown`.
Uma versão de patch também pode precisar de `my schema apply` e `my db upgrade`; portanto, fora do Docker Compose, siga [Atualizando](database.md#upgrading) para cada versão. Em produção, fixe o digest que as notas da versão informam:

```text
ghcr.io/mycroblog/my:0.1.0@sha256:...
```

**`nightly` não tem caminho de atualização.** As atualizações são prometidas apenas entre versões publicadas: de uma imagem `nightly` para a
seguinte, ou de `nightly` para uma versão, o schema e os passos de dados de `my db upgrade` podem mudar de formas pelas quais nenhuma
versão passa, então espere recriar o banco de dados dela. Nunca a execute em produção. `my version` exibe qual commit ela é, como em
`v0.1.0-rc.5.0.20261109182600.g7a789720a1b2`: uma versão posterior à última versão publicada (`v0.1.0-rc.5`), o horário do commit em UTC e os
12 primeiros caracteres do commit depois de `g`. Para manter uma compilação, fixe o digest dela (`ghcr.io/mycroblog/my:nightly@sha256:...`): uma compilação mais antiga perde
a tag, mas continua disponível para pull pelo digest.

Onde executá-la:

- **Docker Compose**: `deploy/docker/compose.yaml` executa a imagem de `MY_VERSION` em `.env` ([Arquivos do Docker Compose](#docker-compose-files)). Para compilá-la a partir de um checkout, adicione a sobreposição `compose.build.yaml` (`docker compose -f compose.yaml -f compose.build.yaml up -d --build`) e defina `MY_VERSION` com um nome seu, pois ele nomeia a sua imagem local e é o que `my version` exibe.
- **Kubernetes**: baixe-a do `ghcr.io` como está.
- **Google Cloud e AWS**: os módulos do OpenTofu executam a imagem do `ghcr.io` como está, a release que o `ref` deles nomeia ([Implantar com o OpenTofu](deploy-opentofu.md#the-root-modules)).

<!-- source: verify-an-image 76b9a1293edb -->
### Verificar uma imagem

Cada imagem publicada tem uma proveniência assinada pelo Sigstore, que liga o digest ao workflow e ao commit que a compilaram, e um SBOM. Com a [GitHub CLI](https://cli.github.com/), e com login no `ghcr.io` se o comando pedir:

```sh
gh attestation verify oci://ghcr.io/mycroblog/my@sha256:... -R mycroblog/my \
  --signer-workflow mycroblog/my/.github/workflows/release.yml
docker buildx imagetools inspect ghcr.io/mycroblog/my@sha256:... --format '{{ json .SBOM }}'
```

O primeiro comando falha, a menos que a imagem tenha sido compilada pelo workflow de release deste repositório. Para uma imagem `nightly`, verifique-a com
`--signer-workflow mycroblog/my/.github/workflows/nightly.yml`. Ele exibe o commit, que é o commit da tag da versão; o rótulo `org.opencontainers.image.revision` da imagem nomeia o mesmo.

<!-- source: get-the-binary 2608f7bdd54d -->
## Obter o binário

Para executar o `my` sem contêiner, cada release anexa o binário da imagem, para `linux/amd64` e `linux/arm64`,
como `my_<version>_linux_<arch>.tar.gz`. É um único binário estático com o cliente web dentro; o arquivo também contém
`LICENSE`, os avisos de licença em `licenses/` e um README. Não há build para outros sistemas operacionais.

```sh
curl -fsSLO https://github.com/mycroblog/my/releases/download/v0.1.0/my_v0.1.0_linux_amd64.tar.gz
tar xzf my_v0.1.0_linux_amd64.tar.gz my
./my version
```

Configure-o como a imagem é configurada ([referência de configuração](../reference/configuration.md)) e siga
[Atualizar](database.md#upgrading) a cada versão: nada aplica o esquema por você.

<!-- source: verify-a-binary 03daabe0c940 -->
### Verificar um binário

Cada arquivo tem uma procedência assinada por meio do Sigstore, como uma imagem, e a release lista o SHA-256 dos arquivos em `SHA256SUMS`:

```sh
gh attestation verify my_v0.1.0_linux_amd64.tar.gz -R mycroblog/my \
  --signer-workflow mycroblog/my/.github/workflows/release.yml
sha256sum --ignore-missing -c SHA256SUMS
```

<!-- source: publish-the-source-code-agpl-30 2e87c44ffb2f -->
## Publicar o código-fonte (AGPL-3.0)

`my` é licenciado sob a AGPL-3.0-only. A seção 13 da AGPL-3.0 exige que quem executa o servidor e permite que usuários interajam com ele por uma rede
ofereça a esses usuários uma forma de obter o código-fonte correspondente do programa em execução. Isso vale para todos que interagem com o servidor, não apenas para quem tem uma conta.

Indique onde o código-fonte é publicado com a configuração `source_url` (variável de ambiente `MY_SOURCE_URL`; veja a [referência de configuração](../reference/configuration.md#source_url)).

| Valor | Significado |
| --- | --- |
| Não definido | O padrão, `https://github.com/mycroblog/my`. Use-o quando executar o `my` sem modificações: o `GET /instance` de uma versão então nomeia o código-fonte dessa versão, `https://github.com/mycroblog/my/tree/v0.1.0`, e o NodeInfo o repositório |
| Uma URL `https:` | Um lugar onde o código-fonte pode ser lido (o repositório de um fork, a tag ou o arquivo de uma versão específica, e assim por diante) |
| Um URI `mailto:` | Um endereço de e-mail para pedir o código-fonte (por exemplo `mailto:source@example.org`; `?subject=...` é permitido) |

Qualquer outro valor (`http:`, `git@...`, um caminho relativo, uma URL com informações de usuário ou um `#`, um `mailto:` sem endereço, e assim por diante) faz `my config check` falhar, e o servidor não inicia.

O valor aparece nestes lugares:

- `source_url` no `GET /instance` da API de cliente
- A seção “Código-fonte” da página de informações da instância do cliente web (`/about`) e um link na página de apresentação (`/`)
- `metadata.sourceCode` no NodeInfo (`/nodeinfo/2.1`). Uma URL `https:` também é publicada como `software.repository`
  (o schema do NodeInfo 2.1 permite apenas uma URL `http(s)` em `software.repository`, de modo que um valor `mailto:` aparece somente em `metadata.sourceCode`)

A imagem traz a licença do `my` em `/usr/share/doc/my/LICENSE`, e os avisos de licença do código e dos dados de terceiros que estão no binário em `/usr/share/doc/my/licenses/`:
`go-modules.md` para os módulos Go, `npm-packages.md` e `npm-packages-sw.md` para os pacotes npm do cliente web, e as licenças dos seus dados e fontes embutidos.
Se você distribui a imagem ou o binário, entregue estes arquivos junto com ele.

<!-- source: when-you-fork-or-modify-my be83256fe6a3 -->
### Quando você faz um fork ou modifica o `my`

Se você executa um `my` modificado (aplica patches, compila um fork ou troca dependências), a URL padrão deixa de apontar para o código-fonte do que está em execução.
Altere `source_url` para onde o código-fonte da versão em execução, com as suas modificações, pode ser encontrado. Apontar para o commit, a tag ou o arquivo que corresponde à versão em execução, em vez do estado mais recente de um repositório, permite que os usuários obtenham o mesmo código-fonte de forma confiável.
Se você executa uma versão oficial sem modificações, mantenha o padrão.

<!-- source: when-you-use-mailto 11155a8b71ed -->
### Quando você usa `mailto:`

- Esteja pronto para entregar o código-fonte correspondente (incluindo os scripts necessários para compilá-lo) prontamente quando alguém pedir. Apenas nomear um endereço, sem estar preparado para entregar, não cumpre a obrigação.
- Use um endereço que continue funcionando depois que você parar de operar o servidor ou que a pessoa responsável mudar. Um endereço compartilhado de operações é melhor que uma caixa de entrada pessoal.
- Garanta que o filtro de spam não descarte os pedidos.
- Use um endereço que você aceite tornar público: qualquer pessoa pode vê-lo na página de informações, na página de apresentação e no NodeInfo.

<!-- source: metrics 9e6473981dbd -->
## Métricas

A configuração `metrics_exporter` (padrão `none`) exporta as métricas do serviço. As configurações relacionadas a ela estão na [referência de configuração](../reference/configuration.md).

| `metrics_exporter` | Caminho | Indicado para |
| --- | --- | --- |
| `none` | Nada é exportado. A instrumentação custa quase nada. Os valores da instância inteira ainda vão para uma linha de log `metrics snapshot` a cada 15 minutos, e os dos adaptadores e do pool vão para as linhas de requisição e de job | Google Cloud, onde as métricas da plataforma e as métricas baseadas em logs tomam o lugar dele ([Implantar no Google Cloud](deploy-google-cloud.md#monitoring-and-alerts)) |
| `prometheus` | `GET /metrics` em `metrics_listen` (padrão `127.0.0.1:9464`). É um listener separado do `listen` público, sem autenticação, e executa para todo `role` | Auto-hospedado (coletado por um servidor compatível com Prometheus ou pelo KEDA) |
| `otlp` | Enviado a um OpenTelemetry Collector por OTLP/HTTP. O destino vem das variáveis de ambiente padrão do OTel, como `OTEL_EXPORTER_OTLP_ENDPOINT` | Configurações em que você pode executar um coletor |
| `emf` | Linhas JSON no CloudWatch Embedded Metric Format. As métricas de requisições e de jobs vão nas linhas de log de encerramento acima; as outras são gravadas na saída padrão, uma linha por conjunto de rótulos, quando uma requisição ou um job termina | AWS ([Implantar na AWS](deploy-aws.md#monitoring-and-alerts)) |

As métricas estão listadas abaixo. No Prometheus, `.` em um nome vira `_` e um sufixo de unidade (`_seconds`, e `_total` para um contador) é adicionado.

| Métrica | Tipo | Rótulos |
| --- | --- | --- |
| `http.server.request.duration` | Histograma, segundos | `http.request.method`, `http.route` (o caminho do padrão da rota; `other` quando nenhum corresponde), `http.response.status_code`, `my.surface` (`client_api` / `streaming` (os streams de eventos da API do cliente) / `admin` / `activitypub` / `oauth` / `media` / `web` / `payments` / `voice` / `queue`) |
| `http.server.active_requests` | UpDownCounter | `my.surface` |
| `my.inbox.activities` | Contador | `activity.type` (um tipo de Activity conhecido, ou `other`), `my.outcome` (`accepted` / `duplicate` / `rejected` / `ignored` / `error`), `my.inbox.rejection` (apenas com `rejected`: `signature` para uma assinatura ou prova de integridade ausente, inválida ou que não verifica, ou cuja chave não pôde ser buscada; `suspended` para um domínio suspenso; `federation_off`; `rate_limited`; `invalid` para uma atividade sem `id`, `type`, `actor` ou `object` válido) |
| `my.relay.activities` | Contador | `my.outcome` (`admitted` / `over_limit` / `restricted` / `not_receiving`: se uma atividade trazida por um relay foi ingerida, e por que foi descartada; veja [Relays de federação](relays.md)) |
| `my.move.activities` | Contador | `my.outcome` (`recorded` / `duplicate` / `not_own_actor` / `same_account` / `target_unavailable` / `alias_missing` / `target_moved` / `suspended` / `too_soon`: se um `Move` recebido foi registrado, e por que foi descartado) |
| `my.follow_sync.repairs` | Contador | `my.outcome` (`ended` / `accepted` / `undone`: um seguimento reparado a partir da lista de seguidores do servidor de quem é seguido, porque a lista não o tem, porque ele ainda estava pendente aqui, ou porque só esse servidor o tinha) |
| `my.delivery.attempts` | Contador | `my.outcome` (`success` / `retry` / `gone` / `failed`; `gone` cobre um 410 e as entregas ignoradas porque o servidor está indisponível ou suspenso) |
| `my.delivery.duration` | Histograma, segundos | `my.outcome` |
| `my.ux.duration` | Histograma, segundos | `my.ux.metric` (`lcp` / `inp` / `long_frame` / `transition` / `press` / `call_rtt` / `call_jitter`), `my.ux.name` (a rota, o tipo de interação, a ação ou o transporte da chamada; [medições de UX](error-reporting.md#ux-measurements)) |
| `my.ux.call.packet_loss` | Histograma, porcentagem | `my.ux.name` (o transporte da chamada) |
| `my.plugin.failures` | Contador | `my.plugin.kind` (um tipo de [plugin](plugins.md)), `my.plugin.code` (o código Connect da falha) |
| `my.plugin.slot_wait` | Histograma, segundos | `my.plugin.kind` (quanto tempo uma chamada esperou a vez entre as chamadas desse tipo que executam ao mesmo tempo) |
| `my.hook.decisions` | Contador | `hook`, `mode`, `outcome` (as decisões que um [gancho de decisão](decision-hooks.md) registrou) |
| `my.hook.failures` | Contador | `hook`, `outcome` (`timeout`, `error`, `invalid` ou `breaker_open`) |
| `my.hook.duration` | Histograma | `hook` (segundos por chamada do plugin) |
| `my.job.duration` | Histograma, segundos | `my.job.type` (um tipo de job registrado, ou `other`), `my.outcome` (`success` / `retry` / `dead` / `postponed`: `postponed` é uma execução que não fez trabalho e não usa nenhuma das tentativas do job, como a busca de um cartão de link que espera pelo host dele) |
| `my.job.wait` | Histograma, segundos | `my.job.type` |
| `my.link_card.host_pauses` | Contador | `http.response.status_code` (`429` / `503`). Um por pausa das buscas de cartões de link de um host; veja [Pré-visualizações de links](link-previews.md#limits-per-host) |
| `my.projection.drifts` | Contador | `my.projection` (o nome de uma projeção). Um por verificação agendada que encontrou a projeção divergente; veja [Verificar e reconstruir projeções](database.md#checking-and-rebuilding-projections) |
| `my.translation.requests` | Contador | `my.outcome` (`author` / `cache` / `provider` / `no_provider` / `limit` / `unsupported` / `failed`). Um por pedido para traduzir uma publicação que o visitante pode ver, ou uma publicação ou um comentário de denúncia que um moderador pede: respondido com as próprias palavras do autor, com uma tradução guardada ou por um provedor, ou recusado porque nenhum provedor pode receber a publicação, um limite mensal foi atingido, nenhum provedor traduz o idioma ou nenhum provedor devolveu uma tradução utilizável. |
| `my.translation.lock_waits` | Contador | Nenhum. Um por pedido que esperou outro pedido traduzindo a mesma publicação para o mesmo idioma, em vez de perguntar a um provedor |
| `my.translation.characters` | Contador | `my.provider` (o ID de um provedor de tradução). Os caracteres de publicações e de comentários de denúncia enviados ao provedor, sem marcadores, inclusive chamadas que falham. É o que os [limites mensais](instance-settings.md#admin-screens-and-the-client-api) contam, e pode diferir do que o provedor cobra |
| `my.timeline.delivery.lag` | Histograma, segundos | Nenhum (da criação de uma publicação local até a gravação dela nas linhas do tempo iniciais e a notificação aos streams) |
| `my.stream.connections` | UpDownCounter | `my.stream.kind` (`user`, `timeline` para os streams das linhas do tempo local e federada, `voice` para os streams das salas de chat de voz) |
| `my.stream.signals` | Contador | `my.stream.kind` (`user` / `timeline`). Um por sinal que um stream aberto tratou, tenha ou não enviado algo ao cliente |
| `my.accounts.registered` | Contador | Nenhum |
| `my.statuses.created` | Contador | `my.visibility` |
| `my.billing.imports` | Contador | `my.billing.source` (`aws` / `gcp` / `plugin`), `my.outcome` (`success` / `failed`), `error.type` (apenas com `failed`: o tipo de falha, como em [Importando custos de uso da nuvem](billing-import.md)). Toda tentativa conta, inclusive as novas tentativas e as falhas que esperam a próxima importação diária |
| `my.supporter.tip_checkouts` | Contador | `my.outcome` (`started` / `rate_limited` / `paid` / `expired`). Um por início de uma gorjeta que recebeu a página do provedor, por início que os limites recusaram e por gorjeta que foi paga ou terminou sem pagamento; veja [gorjetas](supporters.md#tips) para os alertas a que ela serve |
| `my.voice.turn.credentials` | Contador | `my.voice.turn` (`coturn` / `cloudflare`), `my.outcome` (`issued` / `reused` / `failed`). Um por credencial TURN que um participante de chat de voz pediu ao entrar em uma sala ou renovar a conexão: `reused` significa que as credenciais da Cloudflare emitidas antes para a mesma conexão foram devolvidas de novo, e `failed` significa que a Cloudflare não pôde ser alcançada ou recusou, então o participante recebeu um erro e não pôde se conectar |
| `my.voice.sfu.rooms`, `my.voice.sfu.sessions` | Medidor | Nenhum (por nó de mídia de `voice = sfu`: as salas com conexões no nó e as sessões conectadas a ele) |
| `my.voice.sfu.capacity.reserved`, `my.voice.sfu.capacity.connected` | Medidor | Nenhum (por nó de mídia: a soma dos máximos das salas colocadas nele e as sessões conectadas a ele, ambas em relação a `voice_sfu_node_capacity`) |
| `my.voice.sfu.packets` | Contador | `my.outcome` (`forwarded`, um por participante a quem um pacote de áudio foi enviado; ou o motivo de um pacote ter sido descartado: `silent`, `not_allowed` para um participante que não pode falar ou está silenciado, `queue_full` para um participante cuja conexão não conseguiu acompanhar) |
| `my.voice.sfu.bytes` | Contador, bytes | Nenhum (o áudio que o nó de mídia encaminhou) |
| `my.voice.sfu.renegotiations`, `my.voice.sfu.ice_restarts`, `my.voice.sfu.migrations` | Contador | Nenhum (novas offers depois da primeira, porque quem fala mudou; reinícios de ICE que os clientes pediram após uma mudança de rede; sessões que um nó em parada enviou a outro nó) |
| `my.voice.sfu.ticket_refusals` | Contador | `my.voice.sfu.reason` (`invalid` para um tíquete expirado, usado ou desconhecido, `other_node` para um tíquete de outro nó) |
| `my.voice.sfu.client.rtt` | Histograma, segundos | Nenhum (o tempo de ida e volta até os participantes, a partir dos relatórios RTCP deles) |
| `my.voice.sfu.client.packet_loss` | Histograma, porcentagem | Nenhum (a perda no caminho até os participantes, a partir dos relatórios RTCP deles) |
| `my.voice.sfu.offer.wait` | Histograma, segundos | Nenhum (o tempo desde a entrada de um participante até a primeira offer do nó de mídia) |
| `my.errors.exported` | Contador | `my.outcome` (`success` / `dropped` / `failed`: um por relatório de erro para o serviço de `errors_exporter`. `dropped` significa que o relatório não foi enviado porque 1.000 relatórios já estavam esperando ou o serviço pediu ao servidor que desacelerasse, e o servidor espera o tempo que o serviço pede antes de enviar de novo; `failed` significa que o serviço não pôde ser alcançado ou recusou o relatório. Um relatório é enviado uma vez e nunca repetido, e os relatórios que ainda esperam 2 segundos depois do início de um desligamento são perdidos) |
| `my.queue.ready` | Medidor | `my.job.type` (o número de jobs da fila do banco de dados que um worker poderia executar agora) |
| `my.queue.blocked` | Medidor | `my.job.type` (o número de jobs vencidos que esperam por um job anterior da sua chave de ordenação; nenhum alerta o lê) |
| `my.queue.oldest_ready_age` | Medidor, segundos | `my.job.type` (quanto tempo esperou o job mais antigo de cada tipo que um worker poderia executar agora; um tipo sem esse job não tem valor) |
| `my.queue.dead` | Medidor | Nenhum |
| `my.instance.users`, `my.instance.statuses` | Medidor | Nenhum (as contagens de usuários locais e de publicações, como no NodeInfo) |
| `my.media.stored_bytes` | Medidor, bytes | `my.media.origin` (`local` / `remote_cache`) |
| `my.db.size` | Medidor, bytes | Nenhum (o tamanho do banco de dados: as relações do esquema atual para PostgreSQL; o arquivo do banco de dados sem o write-ahead log para SQLite) |
| `my.billing.import.failing` | Medidor | `my.billing.source` (1 quando a importação mais recente da fonte falhou, 0 caso contrário) |
| `my.federation.instances` | Medidor | `my.federation.instance.state` (`available`: servidores a que as entregas ainda vão, mas que falharam em pelo menos um dia desde a última vez que responderam; `unavailable`: servidores cujas entregas estão pausadas) |
| `my.metrics.snapshot.age` | Medidor, segundos | `my.metrics.snapshot.part` (`queue` / `totals`) |
| `my.errors.reported` | Contador | `my.error.source` (`server` / `web`), `my.error.kind` (`panic` / `error`). Um por [relatório de erro](#error-reports) |
| `my.tls.certificate.expiry` | Medidor, segundos | `host` (o tempo até a expiração do certificado que este processo serve para um dos seus hosts, com `tls = acme` ou `tls = files`; cada processo informa o seu, então um processo que ficou com um certificado antigo aparece. Veja [Comandos e métricas](#commands-and-metrics)) |
| `my.tls.order.attempts` | Contador | `host`, `result` (`issued` / `failed`). Um por pedido de um certificado à autoridade certificadora ACME, pelo processo que o fez, `my tls renew` e `my tls revoke` inclusive |
| `my.tls.order.consecutive_failures` | Medidor | `host` (os pedidos desde o certificado atual do host que não obtiveram nenhum: a contagem que define a espera antes do próximo pedido) |
| `my.tls.rounds` | Contador | Nenhum. Um por rodada do gerenciador de certificados sobre os hosts dele com `tls = acme`; uma contagem que para de crescer significa que o gerenciador parou |

As verificações de saúde (`/healthz`, `/readyz`, `/health/live`, `/health/ready`) não são medidas. Nenhum rótulo contém um domínio remoto, uma conta, uma URL nem um IP de cliente.
`my.queue.*`, `my.instance.*`, `my.media.stored_bytes`, `my.db.size`, `my.federation.instances` e `my.billing.import.failing` são valores da instância inteira: todo processo informa o mesmo valor a partir de um snapshot guardado no armazenamento chave-valor.

<!-- source: system-metrics f50759db9439 -->
### Métricas do sistema

As métricas do processo, do runtime do Go e das conexões com recursos são exportadas pelo mesmo `metrics_exporter`.
A CPU, a memória, a contagem de instâncias e as requisições de entrada do contêiner ficam por conta das métricas da plataforma; estas cobrem a saturação dentro do processo, que a plataforma não enxerga.
Não as use para disparar o escalonamento; use-as para alertas e para estimar o teto de instâncias.

| Métrica | Tipo | Rótulos |
| --- | --- | --- |
| `go.memory.used`, `go.memory.limit`, `go.memory.gc.goal` | Gauge, bytes | Só `go.memory.used` tem `go.memory.type` (`stack` / `other`). `go.memory.limit` aparece apenas quando `GOMEMLIMIT` está definido |
| `go.memory.allocated`, `go.memory.allocations` | Counter | Nenhum |
| `go.goroutine.count`, `go.processor.limit`, `go.config.gogc` | Gauge | Nenhum |
| `go.schedule.duration`, `go.memory.gc.pause.duration` | Histogram, segundos | Nenhum (a espera desde que se torna executável até executar, e as pausas do GC) |
| `go.memory.gc.cycles` | Counter | Nenhum |
| `process.cpu.time` | Observable Counter, segundos (total desde o início) | `cpu.mode` (`user` / `system`) |
| `process.memory.usage` | Gauge, bytes | Nenhum (memória residente, RSS) |
| `process.unix.file_descriptor.count`, `my.process.file_descriptor.limit` | Gauge | Nenhum (descritores de arquivo abertos e o limite) |
| `process.uptime` | Gauge, segundos | Nenhum |
| `db.client.connection.count` | Gauge | `db.client.connection.pool.name` (`postgres` / `sqlite`), `db.client.connection.state` (`idle` / `used`) |
| `db.client.connection.max` | Gauge | `db.client.connection.pool.name` |
| `db.client.connection.wait_time`, `my.db.client.connection.waits`, `db.client.connection.timeouts` | Observable Counter (total desde o início; segundos ou quantidade) | `db.client.connection.pool.name`. `timeouts` é só do PostgreSQL |
| `my.adapter.operation.duration` | Histogram, segundos | `my.adapter` (`queue.db` / `kv.db` / `kv.memory` / `kv.valkey` / `stream.<stream>` / `blob.fs` / `blob.s3` / `blob.gcs`), `my.operation`, `my.outcome` (`success` / `error`). Os limites vão até 5 minutos |
| `my.adapter.operation.size` | Histogram, bytes | Como `my.adapter.operation.duration`, para o `put` de blob que teve sucesso e o `get` que encontrou o blob: o tamanho do blob. Divida a taxa de `my_adapter_operation_duration_seconds_sum` pela de `my_adapter_operation_size_bytes_sum`, ambas com `my_operation="put",my_outcome="success"`, para ler os segundos por byte do armazenamento de blobs; um `get` mede só o tempo até o blob poder ser lido |
| `my.adapter.connections` | UpDownCounter | `my.adapter` (conexões do `valkey` e assinantes de `stream.<stream>`) |
| `my.adapter.reconnects` | Counter | `my.adapter` |
| `http.client.request.duration` | Histogram, segundos | `my.http.purpose` (`json` / `html` / `image` / `video` / `human_check` / `web_push` / `webhook` / `client_metadata` / `login_provider` / `robots` / `domain_list` / `oembed`), `http.request.method`, `my.http.status_class` (`2xx` e assim por diante), `error.type` (`forbidden_destination` é uma recusa da proteção contra SSRF). Uma requisição dura até que seu corpo seja lido até o fim, falhe ou seja fechado, então um corpo grande ou lento conta |
| `http.client.open_connections` | UpDownCounter | Nenhum |
| `my.readiness.failures` | Counter | Nenhum |
| `my.readiness.shared` | Counter | Nenhum. Um por requisição de prontidão que aproveitou o resultado de uma verificação já em andamento em vez de iniciar uma |
| `my.http.origin_refused` | Counter | Nenhum. Um por requisição recusada por não ter passado pela CDN ([`origin_secret`](cdn.md#refuse-requests-that-did-not-come-through-the-cdn)). Sondagens ao endereço da origem o aumentam devagar; um salto enquanto o tráfego para significa que a CDN deixou de enviar o cabeçalho. O modo de manutenção não mede nada, então só o log de acesso dele as mostra |

- As métricas do runtime do Go (`go.*`) só são exportadas por `prometheus` e `otlp`. Com `emf`, um job periódico de snapshot grava os gauges e os observable counters do processo e do pool de conexões.
- As esperas do pool e o tempo de CPU são Observable Counters: o pool e o kernel guardam totais desde o início, e eles são lidos na hora da coleta. No Prometheus são contadores `_total` (como `process_cpu_time_seconds_total`), no OTLP são somas monotônicas, e você vê o crescimento deles com `rate()` do PromQL.
  O `emf` não tem contadores totais, então grava o aumento desde a gravação anterior (some-os com a estatística Sum do CloudWatch).
- O cache de mídia remota grava suas cópias no armazenamento de blobs depois da resposta, então ninguém espera pelo tempo desses `put`s: um `blob.s3 put` que lidera `my.adapter.operation.duration` consome banda até o armazenamento e goroutines, e o tempo que os usuários esperam está em `http.server.request.duration`.
- O `claim` da fila só é medido quando pega um job ou falha. A sondagem de um worker em espera não registra nada.
- `db.client.connection.pending_requests` não é exportado: as estatísticas do pgx e do `database/sql` não informam quantas estão esperando, então o número e a duração das esperas o substituem.
- Alerte sobre a razão entre a soma de `go.memory.used` e `go.memory.limit`, e sobre o crescimento de `db.client.connection.wait_time` (o limite do pool está sendo atingido).

<!-- source: memory-limit-gomemlimit 315ff2e70d15 -->
### Limite de memória (`GOMEMLIMIT`)

`GOMEMLIMIT` é uma variável de ambiente do runtime do Go que o operador define; a aplicação não a escolhe.
Sem ela, o Go roda com o padrão (sem limite), e o heap não é coletado com antecedência ao se aproximar do limite de memória do contêiner.
Com um limite de memória do contêiner, defina-a para cerca de 90% desse limite (por exemplo `GOMEMLIMIT=460MiB` para um contêiner de 512 MiB). Os módulos do OpenTofu a definem assim para cada serviço, a partir do tamanho dele, e o role do Ansible a define a partir de `my_gomemlimit`.
Não defina `GOMAXPROCS`: o padrão do Go acompanha o limite de CPU do contêiner.

<!-- source: traces f0b08845ed3e -->
## Traces

A configuração `traces_exporter` (padrão `none`) exporta traces distribuídos. As configurações relacionadas estão na [referência de configuração](../reference/configuration.md).

| Span | Nome | Atributos |
| --- | --- | --- |
| Requisição HTTP (servidor) | `<method> <http.route>` (`<method>` para uma requisição que não chegou a uma rota) | `http.request.method`, `http.route`, `http.response.status_code`, `my.surface`. Um 5xx é uma falha |
| Execução de job (consumer) | O tipo do job (`my.job.type`) | `my.job.type`, `my.job.attempt`, `my.outcome`. Cada nova tentativa é um span separado |
| Transação | `my.db.transaction` | `db.system.name`. Cada nova tentativa é um span separado |
| Consulta (cliente) | O nome da consulta do sqlc (como `InsertJobs`; senão a primeira palavra do SQL, como `BEGIN`) | `db.system.name`, `db.operation.name` |
| Entrega (`my.delivery`) | `my.delivery` | `activity.type`, `my.outcome` |
| Variante pequena de uma imagem remota (o redimensionamento do proxy de mídia, dentro da requisição ou do job que busca a imagem antecipadamente) | `my.media.preview` | `my.media.bytes`, `my.media.width`, `my.media.height` (o tamanho e as dimensões da entrada), `my.media.type` (como `image/png`) |
| HTTP de saída (cliente) | `<method>` | `http.request.method`, `server.address` (só o nome do host de destino), `http.response.status_code`. Um 4xx ou 5xx é uma falha |
| Operação de fila, chave-valor, stream e blob (cliente) | `<my.adapter> <my.operation>` (como `blob.s3 put`) | `my.adapter`, `my.operation` |
| Chamada de plugin (cliente) | O procedimento (como `my.media.v1.MediaService/Process`) | `my.plugin.kind`. Uma falha tem o código Connect dela como `error.type` |
| Trabalho em segundo plano | `my.queue.poll` (`my.job.type` do job que pegou), `my.queue.schedule`, `my.metrics.collect`, `my.stream.heartbeat`, `my.diagnostics.flush`, `my.readiness`, `my.instance.verify_domains`, `my.startup` (a preparação depois que os domínios são verificados) | A raiz das consultas do trabalho que nenhuma requisição ou job executa |

Um span com falha tem `error.type` (um nome finito como `timeout`, ou um código de status). Os atributos nunca contêm IDs de conta, de post ou de job, URLs, caminhos ou queries, IPs de clientes, valores de User-Agent, texto SQL nem strings de erro.
`server.address` deixa os nomes de host dos servidores remotos com o receptor, então você decide por quanto tempo o receptor os guarda e quem pode vê-los. As verificações de saúde (exceto a verificação de prontidão delas, `my.readiness`) e as requisições recusadas por `origin_secret` não criam nenhum span.

- A execução de um job não é filha do span que o enfileirou (normalmente uma requisição HTTP). Ela é a **raiz de um novo trace** com um link para o span que a enfileirou. Em um visualizador, siga o link a partir do trace da requisição.
- Um `traceparent` de entrada se torna o pai apenas quando o par que se conecta está em `trusted_proxies` e, com [`origin_secret`](cdn.md#refuse-requests-that-did-not-come-through-the-cdn), a requisição carrega o segredo. Caso contrário ele é descartado e um novo trace começa. `tracestate` é sempre descartado. O HTTP de saída (federação, WebFinger, mídia, Web Push e assim por diante) não carrega `traceparent`.
- Amostragem: uma requisição é registrada se o pai dela, vindo de um proxy confiável, foi registrado, ou se o destino do link de um job foi registrado; caso contrário é registrada na razão `traces_sample_ratio` (padrão 0,01). Reduzir a razão nunca deixa os jobs que continuam uma requisição registrada sem o seu trace.

| Destino | Configurações | Caminho |
| --- | --- | --- |
| Padrão, autohospedado pequeno | `traces_exporter = none` | Nenhum span é exportado. Siga `request_id` e `job_id` nos logs. Se um proxy confiável fornecer um `traceparent`, o `trace_id` e o `span_id` dele são adicionados aos logs |
| Autohospedado (Jaeger, Tempo, um OpenTelemetry Collector e assim por diante) | `traces_exporter = otlp`, `traces_flush = batch` | Enviado por OTLP/HTTP ao receptor em `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` (ou `OTEL_EXPORTER_OTLP_ENDPOINT`, padrão `http://localhost:4318`). Os cabeçalhos de autenticação vão em `OTEL_EXPORTER_OTLP_HEADERS`. Para manter com confiabilidade os erros e os traces lentos, use o tail sampling do Collector |
| Google Cloud | `traces_exporter = none`, ou `otlp` com `traces_flush = unit` e `otlp_auth = google` | O Cloud Trace mostra o trace que o Cloud Run registra de cada requisição e, com `otlp`, os spans do servidor dentro dele, enviados para `https://telemetry.googleapis.com` com o token da conta de serviço: [Implantação no Google Cloud](deploy-google-cloud.md#traces) |
| AWS | `traces_exporter = otlp`, para um collector em cada tarefa | X-Ray: [Traces para o X-Ray](deploy-aws.md#traces-to-x-ray) |

<!-- source: profiles d19dd2bf22e2 -->
## Profiles

As [métricas do sistema](#system-metrics) dizem quanta memória e CPU um processo usa; um profile do runtime do Go diz o que as usa.
`pprof_listen` nomeia o endereço de um listener que serve os profiles em `/debug/pprof/`, para todo `role`. Ele vem vazio por padrão, o que não abre nenhum listener.

```sh
MY_PPROF_LISTEN=127.0.0.1:6060 my serve

go tool pprof -sample_index=inuse_space http://127.0.0.1:6060/debug/pprof/heap   # what holds the heap now
go tool pprof -sample_index=alloc_space http://127.0.0.1:6060/debug/pprof/heap   # what has allocated since the start
go tool pprof 'http://127.0.0.1:6060/debug/pprof/profile?seconds=30'             # where the CPU goes, for 30 seconds
curl 'http://127.0.0.1:6060/debug/pprof/goroutine?debug=1'                       # every goroutine, by where it waits
go tool pprof 'http://127.0.0.1:6060/debug/pprof/mutex?seconds=30'               # where goroutines wait on locks, for 30 seconds
curl 'http://127.0.0.1:6060/debug/pprof/heap?debug=1' | grep '^# '               # the runtime's memory statistics
```

O listener não tem autenticação, um profile mostra os detalhes internos do processo, e tirar um custa CPU: mantenha-o no loopback e chegue a ele por um túnel (`ssh -L 6060:127.0.0.1:6060 <host>`, `kubectl port-forward`), e remova a configuração quando terminar.
O profile do heap cobre apenas o heap do Go. A memória residente do processo também guarda as páginas do binário que foram lidas, as pilhas e as estruturas do próprio runtime; as estatísticas de memória mostram essas.
Os profiles de block e de mutex só amostram enquanto uma requisição com `seconds` os coleta, e ficam vazios sem ela.

<!-- source: stop-the-server 72d71a40815a -->
## Parar o servidor

Ao receber SIGTERM ou SIGINT, o servidor desliga de forma ordenada.

1. Ele para de aceitar novas conexões e de pegar jobs.
2. Espera até 25 segundos para as requisições em andamento e os jobs em execução terminarem.
3. Após 25 segundos, cancela o contexto das requisições e jobs restantes e fecha as conexões.
   Em seguida, dá a um job cancelado até mais 3 segundos para registrar o resultado e termina com código 1 (no máximo 28 segundos no total, dentro do período de tolerância padrão de 30 segundos do Kubernetes e do ECS).
   Um job cancelado é repetido. Um job que não para nesses 3 segundos, ou que é encerrado no meio, é abandonado e retomado por um worker quando o lease dele expira; portanto, pode executar duas vezes.

Um processo que executa um nó de mídia de `voice = sfu` (`role = sfu`, ou `all`) primeiro o esvazia: deixa de aceitar salas,
move suas salas para outros nós e avisa os clientes delas para se reconectarem lá, e espera até 20 dos 25 segundos que
eles saiam antes de esperar as requisições. Dê a ele o mesmo período de carência de pelo menos 30 segundos (o padrão do Docker é 10:
defina `stop_grace_period` ou use `docker stop -t 30`). Veja [Chat de voz](voice.md#drain-a-node-for-a-deploy).

Um pânico em uma das tarefas em segundo plano do servidor inicia o mesmo desligamento, para que o servidor nunca continue rodando em um estado quebrado.
A linha de log `serve failed` nomeia a tarefa, e o processo termina com código 1 para que a plataforma ou o gerenciador de processos o reinicie.

Para trabalhos no banco de dados, no armazenamento chave-valor ou na fila, reinicie em modo de manutenção (`MY_MAINTENANCE=true`) em vez de parar. Veja [Manutenção](maintenance.md).

<!-- source: restart-without-refusing-connections a270f8f66fba -->
### Reiniciar sem recusar conexões

Entre o processo antigo e o novo, ninguém escuta, e as conexões são recusadas: por cerca de um segundo, ou mais enquanto o processo antigo espera
suas requisições. O systemd pode manter a porta no lugar dele, e uma conexão espera até o novo processo recebê-la. Ao lado de `my.service`, adicione um socket com o mesmo nome:

```ini
# /etc/systemd/system/my.socket
[Socket]
ListenStream=127.0.0.1:8080
FreeBind=true

[Install]
WantedBy=sockets.target
```

Um socket só abre enquanto o serviço dele está parado, então faça isto uma vez:

```sh
sudo systemctl daemon-reload
sudo systemctl stop my
sudo systemctl enable --now my.socket
sudo systemctl start my
```

Dê a cada endereço o seu `ListenStream`: o de `listen` e, se `tls` não for `off`, também o de `tls_http_listen` (`443` e `80` por padrão). O servidor
reconhece os sockets pelas portas e para com um erro quando uma porta não é nenhuma das duas. Não há nada a configurar no `my`.

- Pare as duas unidades com `sudo systemctl stop my.socket my`: enquanto o socket está aberto, a próxima conexão inicia o serviço de novo.
- No modo de manutenção, se `tls` não for `off`, o servidor escuta em outra porta. Pare `my.socket` durante esse tempo.
- Os fluxos de eventos abertos continuam sendo encerrados e se reconectam.

<!-- source: the-job-queue-and-failed-dead-jobs 5a589ef66b44 -->
## A fila de jobs e os jobs com falha (dead)

[Jobs](../reference/jobs.md) lista todos os tipos de job: o que ele faz, o que o inicia, como ele tenta de novo e o que executá-lo de novo faz.

A página de jobs da administração (Administração → Jobs, `/admin/jobs`, permissão `manage_jobs`) tem três páginas:

- **Estado da fila** (`/admin/jobs`): quantos jobs falharam, primeiro, com um link para eles; a contagem por estado (na fila, em execução, aguardando nova tentativa, com falha), cada uma levando aos jobs nesse estado; quanto tempo o job vencido mais antigo esperou; e uma tabela das contagens por tipo e estado com quanto tempo cada tipo mantém um job esperando.
- **Lista de jobs** (`/admin/jobs/list`): os jobs que não terminaram (na fila, em execução, aguardando nova tentativa), ou de um estado, e de um tipo, uma página por vez, com o tipo, o número de tentativas, o horário em que vence ou falhou, o estado e a primeira linha do último erro. Sobre os jobs com falha, **Excluir todas as tarefas com falha**, ou **Excluir todas as tarefas com falha deste tipo** quando a lista está filtrada por um tipo, exclui todos sem executá-los e pede confirmação antes.
- **Um job** (`/admin/jobs/<id>`, a partir do tipo na lista): **Executar de novo** para um job com falha, que pede confirmação antes, já que uma execução pode repetir o que o job fez antes de falhar, e **Excluir**, que o exclui sem executá-lo e também pede confirmação antes; todos os dados do job, o ID e as chaves dele, cada um com um botão de copiar; o último erro e o payload, cada um com um botão de copiar; uma tabela das tentativas sem sucesso, as mais novas primeiro (resultado, horário de término, worker e o erro); e um link para os jobs do tipo dele.

A API de administração é `GET /api/v1/admin/queue`, `GET /api/v1/admin/jobs?state=&type=`, `GET /api/v1/admin/jobs/{id}`, `GET /api/v1/admin/jobs/{id}/attempts`, `POST /api/v1/admin/jobs/{id}/retry`, `DELETE /api/v1/admin/jobs/{id}` e `DELETE /api/v1/admin/jobs?state=dead&type=&failed_before=`.
As duas requisições `DELETE` removem apenas jobs com falha, nunca um job na fila, em execução ou aguardando nova tentativa. Limpar remove os jobs que falharam antes de `failed_before` (o horário da requisição, se omitido), até 20.000 por requisição:
enquanto a resposta tiver `more: true`, envie a requisição de novo com o `failed_before` da resposta, para que os jobs que falharem nesse meio-tempo permaneçam.
Um job concluído não está mais na fila, então a página dele não é encontrada.

- Os jobs em espera, em execução e aguardando nova tentativa só podem ser listados para as filas cujos jobs o servidor guarda: `queue = db`, `queue = cloudtasks` (os jobs também estão no banco de dados) e `queue = inline`. Os jobs com falha e o histórico de tentativas estão no banco de dados da aplicação para toda fila, então sempre podem ser listados.
- O histórico de tentativas guarda apenas as tentativas sem sucesso (novas tentativas e a tentativa que por fim falhou). Acompanhe uma execução bem-sucedida pela linha de log estruturada `job` (que traz `job_id`).
  O histórico é removido pela limpeza de hora em hora depois que `job_attempt_retention` (padrão 30 dias; veja a [configuração](../reference/configuration.md#job_attempt_retention)) passou desde o término da tentativa.
  O histórico não guarda payload nem log do handler, e uma mensagem de erro é cortada nos primeiros 2.000 bytes. Os handlers de jobs mantêm endereços de e-mail, endereços IP, tokens e corpos de publicações fora das mensagens de erro.
  Para uma visão limitada aos tipos de job de e-mail, veja [Enviando e-mail](email.md).

Um job cujo handler decidiu que falhou definitivamente, e um job que esgotou as novas tentativas, vira um job dead na fila do banco de dados (`queue = db` e `queue = cloudtasks`).
`my job` os lista, repete e exclui. O estado “Com falha” da página de jobs e a API de administração também podem listá-los, repeti-los e excluí-los.

```sh
my job list                  # newest failures first: ID, type, run count, time of failure, last error (-limit sets the count, default 50)
my job retry <id> [<id>...]  # reset the attempt count and put the job back in the queue to run immediately
my job delete <id> [<id>...] # remove without running
my job cancel <id> [<id>...] # remove a queued or retrying job without running it
my job types                 # print every job type of this release
```

`my job cancel` recebe o ID de um job pendente da página de jobs; os jobs atrás dele na sua chave de ordenação passam então a ser executados. Ele recusa um job que um worker está executando.

- Se um job com a mesma chave de idempotência já está esperando, esse job substitui o repetido. Os handlers de jobs são idempotentes, então colocar o mesmo job de volta qualquer número de vezes é seguro.
- Um ID desconhecido é impresso e o comando termina com o código 1; os outros IDs ainda são processados. O código de saída 2 significa um erro de uso.
- Um job dead que ninguém repete nem exclui é removido pela limpeza de hora em hora depois que `dead_job_retention` (padrão 30 dias; veja a [configuração](../reference/configuration.md#dead_job_retention)) passou desde a falha.
- Os jobs dead de `queue = inline` ficam na memória do processo do servidor, então `my job` não consegue tratá-los (código de saída 1).

<!-- source: splitting-workers-by-job-type 7fd7e7eec7ad -->
### Dividindo workers por tipo de job

Por padrão, todo worker executa todo tipo de job, na ordem em que os jobs venceram, um job por vez em cada processo (veja [Executando vários jobs ao mesmo tempo](#running-several-jobs-at-once)). Uma rajada de entregas então atrasa o e-mail e as notificações, e qualquer worker que você adicionar divide o tempo dele entre todos eles. Com `queue = db`, você pode dar a alguns tipos os próprios workers:

- [`worker_job_types`](../reference/configuration.md#worker_job_types): este processo executa apenas estes tipos.
- [`worker_job_types_except`](../reference/configuration.md#worker_job_types_except): este processo executa todos os tipos, menos estes.

Cada uma é uma lista separada por vírgulas de [tipos de job](../reference/jobs.md) (`my job types` os exibe; `my config check` recusa um nome que não corresponde a nenhum), escritos como um nome (`federation.deliver`) ou um prefixo (`federation.*`). Defina-as por processo, por exemplo com `MY_WORKER_JOB_TYPES`. Não é possível definir as duas em um mesmo processo. Um nome ou prefixo que não corresponde a nenhum tipo de job impede o início, o que também detecta um tipo que uma versão renomeou, ou um tipo que só existe com uma configuração que você não definiu. Elas não funcionam com `role = web`, nem com `queue = cloudtasks` ou `inline`, em que o início também falha: ali um sinal nomeia o job a executar, então um processo não pode escolher os seus jobs.

No início, um processo com uma das configurações registra no log os tipos que ignora. Ele não enxerga as configurações dos outros processos, então **garanta que algum processo execute todos os tipos**, ou esses jobs esperarão para sempre. A limpeza periódica e o e-mail também são tipos de job. Todo processo ainda inicia os jobs periódicos; qual processo os executa depende dessas configurações.

Decida o que dividir a partir das métricas, não dos nomes dos tipos. `my.job.wait` (Prometheus: `my_job_wait_seconds`) mostra quanto tempo os jobs esperaram por tipo antes de começar:

```promql
histogram_quantile(0.95, sum by (my_job_type, le) (rate(my_job_wait_seconds_bucket[15m])))
```

`sum by (my_job_type) (rate(my_job_duration_seconds_sum[1h]))` mostra o tempo de worker que cada tipo usa, que também é aproximadamente quantos processos ele precisa. Um tipo que usa a maior parte do tempo e faz os outros esperarem é o que deve ser movido.

Quatro layouts comuns, com o número de processos à sua escolha:

| Layout | Processos |
| --- | --- |
| Evitar que as entregas atrasem o resto | `worker_job_types = federation.fanout,federation.deliver` para as entregas, e `worker_job_types_except = federation.fanout,federation.deliver` para todo o resto. Adicione processos ao primeiro grupo durante uma rajada. |
| Evitar que um backend de busca atrase o resto | `worker_job_types = search.*` para os jobs de busca, e `worker_job_types_except = search.*` para todo o resto ([Evitando que a busca atrase outros jobs](search.md#keeping-search-from-delaying-other-jobs)). |
| Evitar que imagens remotas lentas atrasem o resto | `worker_job_types = media.probe_remote_image,media.prefetch_remote_image` para as imagens, e `worker_job_types_except = media.probe_remote_image,media.prefetch_remote_image` para todo o resto. Um processo que executa um job por vez espera por um servidor que não responde: até 10 segundos em `media.prefetch_remote_image` e até 30 segundos em `media.probe_remote_image`. Com um plugin de `media_video` que cria imagens de prévia, acrescente `media.make_remote_poster` às duas listas: cada execução baixa um vídeo inteiro e espera pelo plugin. |
| Manter o e-mail e as notificações rápidos | `worker_job_types = identity.verification_email,identity.password_reset_email,identity.password_notice_email,identity.closure_email,identity.deactivation_email,notification.email,notification.moderator_email,notification.supporter_email,notification.push,notification.post_subscribers,instance.notify_announcement,voice.notify_started` para esses, e um worker sem configuração para todos, o que também ajuda com esses tipos quando está livre. Deixe de fora os tipos de configurações que você não definiu, ou o início falha: `notification.push` precisa de `vapid_private_key`, e `notification.email`, `notification.moderator_email` e `notification.supporter_email` precisam de `mail`. Veja [Jobs que dependem de configurações](../reference/jobs.md#jobs-that-depend-on-settings). |

Um prefixo como `identity.*` é o módulo de código que possui os tipos, não um tipo de trabalho. `identity.*` também pega exportações de dados, importações e jobs de expiração, e não pega `instance.notify_announcement` nem `voice.notify_started`; portanto, um layout para um tipo de trabalho nomeia cada tipo.

Mantenha estes juntos, em workers com a mesma configuração. Os jobs de uma mesma chave de ordenação executam em ordem, qualquer que seja o tipo; assim, se nada executa o job anterior, o posterior também espera, e se o grupo do job anterior está congestionado, o job posterior espera por ele:

| Tipos | O que mantêm em ordem |
| --- | --- |
| `federation.fanout`, `federation.deliver` | As entregas de um like e do desfazer dele |
| `supporters.sync`, `supporters.command` | As mudanças de uma assinatura |
| `media.probe_remote_image`, `media.prefetch_remote_image` | As buscas de uma mesma imagem remota, para que a segunda use a cópia da primeira |

Ao atualizar:

- Um processo com `worker_job_types` não executa os tipos que uma nova versão adiciona. Confira as notas da versão e os tipos ignorados no log. Um processo com `worker_job_types_except` os executa, o que o torna o lugar mais seguro para todo o resto.
- Um tipo renomeado impede o início, então leia primeiro as notas da versão.

Para implantar uma divisão, inicie primeiro os novos workers e depois adicione a configuração aos antigos. Para desfazê-la, remova a configuração de um grupo antes de parar o outro. Os jobs permanecem na fila, então nada se perde, e um tipo que ninguém executa por um tempo apenas espera.

**Detectando um tipo que nada executa.** Os jobs desse tipo esperam, então `my.queue.oldest_ready_age` cresce para ele, e os alertas `MyQueueBacklog` e `MyQueueStalled` disparam para o tipo que espera há mais tempo. Para ver qual é, ou para criar alertas por tipo:

```promql
max by (my_job_type) (my_queue_oldest_ready_age_seconds) > 1800
```

A página de jobs da administração mostra a mesma espera por tipo. Um worker com uma das configurações também deixa de lado um job cujo tipo não tem nenhum handler (ele conta como `other` na métrica); assim, sem nenhum worker sem configuração, esse job espera em vez de virar um job dead.

<!-- source: running-several-jobs-at-once 2a1137a12e8f -->
### Executando vários jobs ao mesmo tempo

[`worker_job_concurrency`](../reference/configuration.md#worker_job_concurrency) define quantos jobs um processo executa ao mesmo tempo, de 1 a 128. Ele funciona com `queue = db`; com o Cloud Tasks a plataforma decide. O padrão é um job por vez, e uma configuração de 1 se comporta do mesmo modo.

Aumente-o para jobs que passam o tempo esperando por outros servidores, como `federation.deliver`. Esses usam pouca memória e poucas conexões de banco de dados por job, então um processo faz o trabalho de muitos: em um teste local em que um job só esperava 200 ms por uma resposta, um processo com 32 slots igualou 32 processos com um slot cada, usando uma pequena parte da memória. Esses jobs não faziam mais nada, então meça a sua própria instância. Combine-o com `worker_job_types` e dê a cada tipo de job um processo com o número próprio.

Tenha estes limites em mente:

- **Conexões de banco de dados**: um job precisa de uma conexão para ser reivindicado, para o próprio trabalho e para registrar o resultado. A configuração precisa ficar abaixo do máximo do pool, ou o servidor não inicia. O máximo é `pool_max_conns` em `database_url`, por padrão o maior entre 4 e a contagem de CPUs, então uma vCPU permite 3 até você aumentá-lo. Confira se o seu banco de dados ou pooler de conexões aceita as conexões de todos os seus processos.
- **SQLite**: ele grava uma transação por vez, e em um teste local ficou mais lento com 128 do que com 32.
- **Jobs pesados de CPU**: os slots compartilham a CPU e a memória de um processo. `media.process` espera a vez em um limite de metade das CPUs por padrão, e a espera conta contra o lease de 5 minutos do job, então um processo cheio de `media.process` pode passar do lease e recomeçar. Dê a esses jobs um processo com poucos slots.
- **Um servidor por vez**: um processo faz no máximo 8 conexões com qualquer host, então um processo entrega a um único servidor não mais rápido do que 8 conexões permitem, não importa quantos slots tenha. Onde a maioria das entregas vai para alguns servidores grandes, mais processos ajudam onde mais slots não ajudam.
- **Um servidor travado segura slots**: os slots esperando um servidor lento não ficam livres para outros jobs, então mantenha as entregas separadas do e-mail e das notificações.
- **Implantações gastam tentativas**: quando o servidor para, os jobs ainda em execução depois de `ShutdownTimeout` (25 segundos por padrão) são cancelados, e cada job cancelado gasta uma tentativa. Quanto mais slots executam jobs lentos, mais tentativas cada implantação gasta. Um job cancelado cujo resultado não é registrado a tempo espera o lease expirar antes de executar de novo.
- **Uma queda leva todos os slots junto**: se o processo fica sem memória, todos os jobs dele esperam os leases expirarem.

Para decidir se vale aumentá-lo, leia `my.job.wait` por `my.job.type`: se os jobs de um tipo esperam muito enquanto `my.job.duration` é em grande parte tempo gasto esperando outros servidores e a CPU e a memória continuam baixas, mais slots devem ajudar. Se as esperas continuam altas depois de aumentá-lo, olhe as conexões de banco de dados e o limite por host acima antes de aumentá-lo de novo.

Enquanto nenhum job está vencido, um slot faz polling e os outros esperam, então um processo ocioso custa ao banco de dados o que um processo de um job custa.

<!-- source: waiting-for-a-database-connection 795c0fd7f769 -->
### Esperando uma conexão de banco de dados

Com `database = postgres`, cada instrução e transação primeiro espera uma conexão livre do pool do processo.
[`database_acquire_timeout`](../reference/configuration.md#database_acquire_timeout) (padrão `60s`) limita essa espera, e nada além dela: uma consulta ou
transação longa que já tem a sua conexão continua, por mais que demore. `0` espera sem limite. O SQLite não tem limite de conexões a esperar, então defini-la ali falha na inicialização.

Quando a espera acaba:

- Uma requisição é respondida com `503 Service Unavailable` e `Retry-After: 5`.
- Um job executa de novo 30 segundos depois e não consome nenhuma tentativa, de modo que um banco de dados ocupado nunca transforma um job em um job dead.
- A métrica `db.client.connection.timeouts` a conta, e o alerta [`MyDBPoolWaiting`](alerts.md#mydbpoolwaiting) dispara.

O padrão é o timeout de escrita de 60 segundos do servidor: uma requisição que esperou mais não poderia enviar a resposta de qualquer forma, então o padrão não faz falhar nenhuma requisição que ainda poderia ter dado certo.
Escolha um valor conforme o funcionamento da sua instância:

- **Reduza-o** para descartar carga rapidamente: os clientes tentam de novo após `Retry-After` em vez de manter as requisições abertas. Mantenha-o maior que as suas transações normais mais lentas, ou uma rajada curta passa a responder `503`.
- **Dimensione o pool primeiro.** Um processo precisa de aproximadamente tantas conexões quanto o trabalho que executa ao mesmo tempo. `pool_max_conns` em `database_url` tem como padrão o maior entre 4 e o número de CPUs, e todos os processos juntos devem ficar abaixo do limite de conexões do banco de dados.
  - Com [`worker_job_concurrency`](#running-several-jobs-at-once), os slots também esperam conexões, e a configuração deve ficar abaixo do máximo do pool.
  - No Google Cloud, uma instância aceita muitas requisições ao mesmo tempo: [Um PostgreSQL externo](deploy-google-cloud.md#an-external-postgresql) dimensiona o pool dela.
- **`503` frequentes ou `db.client.connection.timeouts`** significam que o pool é pequeno demais ou que as consultas ficaram mais lentas; um timeout maior apenas esconde isso. Siga [`MyDBPoolSaturated`](alerts.md#mydbpoolsaturated).

<!-- source: cloud-tasks f14d9721ba24 -->
### Cloud Tasks

[Implantar no Google Cloud](deploy-google-cloud.md) configura tudo o que está abaixo com módulos do OpenTofu.

Com `queue = cloudtasks`, os jobs permanecem no banco de dados (`database = postgres`), e o Google Cloud Tasks apenas acorda o servidor para cada um deles:

- Para cada job que guarda, repete ou recoloca na fila, o servidor cria uma task em `queue_cloudtasks_queue` depois que a transação é confirmada. A task chama
  `POST {queue_cloudtasks_url}/_internal/jobs` no horário em que o job vence, com o ID do job como corpo e um token de ID OIDC de
  `queue_cloudtasks_service_account`. Um job que vence com mais de 30 dias de antecedência é sinalizado aos 30 dias, e de novo quando essa task chega.
- O processo que recebe a task executa o job e responde `204` assim que o resultado é registrado, também quando o job já executou ou não está vencido.
  Um job que falha é repetido pelo servidor no próximo horário de tentativa dele, não pelo Cloud Tasks. O Cloud Tasks repete uma task apenas quando a
  resposta é `5xx` (o banco de dados não pôde ser alcançado) ou `401` (um token que o servidor recusou), então o `retryConfig` dele não precisa de ajuste.
- Nenhum processo faz polling da tabela e nenhum processo executa os jobs periódicos por conta própria. Um job do Cloud Scheduler chama
  `POST {queue_cloudtasks_url}/_internal/tick`, por padrão a cada minuto (`* * * * *`), com um token OIDC da mesma conta de serviço (e a audiência de
  `queue_cloudtasks_audience`, quando definida). Cada tick enfileira os jobs periódicos cujo período chegou, uma vez para a instância inteira (os períodos são reivindicados no KV,
  então `kv` deve ser `db` ou `valkey`), e sinaliza de novo os jobs que estão vencidos há mais de 2 minutos sem executar, o que recupera um sinal perdido.
- `/_internal/jobs` e `/_internal/tick` são servidos pelos processos com `role = all` ou `worker`, e aceitam apenas um token assinado pelo Google para
  `queue_cloudtasks_service_account` com um e-mail verificado, cuja única audiência é `queue_cloudtasks_audience` ou, por padrão, a URL chamada. Qualquer outra requisição recebe `401`.
- Uma entrega executa um job, por no máximo o lease de 5 minutos. Mantenha `queue_cloudtasks_dispatch_deadline` (padrão 10 minutos) e o timeout de requisição do
  serviço do Cloud Run maiores que isso.
- A própria conta de serviço do servidor precisa de `roles/cloudtasks.enqueuer` na fila e de `roles/iam.serviceAccountUser` em `queue_cloudtasks_service_account`.
  Ela se autentica com as Application Default Credentials.

<!-- source: how-late-periodic-jobs-run 775fb52d1df8 -->
### Com que atraso os jobs periódicos executam

Um job periódico executa até um período do seu gatilho depois do horário dele, mais o tempo que a plataforma leva para iniciá-lo. É isso que
decide com que atraso chegam os lembretes e as notificações de início dos eventos e abrem as salas de chat de voz deles, já que `gathering.queue_due` os inicia: um lembrete
se atrasa em até o intervalo da tabela. Os valores são os que o código do agendador e o gatilho de cada plataforma dão; eles
não foram medidos em um servidor em execução.

| Plataforma | O que inicia os jobs periódicos | Atraso esperado de um lembrete ou início de evento |
| --- | --- | --- |
| Hospedagem própria e [Docker Compose](deploy-docker-compose.md) (`queue = db`) | O agendador em cada processo com `role = all` ou `worker` verifica uma vez por minuto, a partir de quando o processo iniciou, e enfileira cada job uma vez por período para o servidor inteiro | Até 1 minuto, mais cerca de um segundo para um worker pegar o job |
| [AWS](deploy-aws.md) (`queue = db`) | O mesmo agendador, em cada task | Até 1 minuto, mais cerca de um segundo |
| [Google Cloud](deploy-google-cloud.md) (`queue = cloudtasks`) | O Cloud Scheduler chama `/_internal/tick` em `queue.tick_schedule`, a cada minuto por padrão; o Cloud Tasks então acorda o servidor para cada job | Até 1 minuto, mais o início de uma instância quando nenhuma está em execução (um cold start, em geral alguns segundos). Com um `tick_schedule` mais longo, até esse intervalo ([Onde o cuidado reduz isso](deploy-google-cloud.md#where-care-reduces-it)) |

Um lembrete que chegaria depois de o evento começar não é enviado, e uma notificação de início também não depois de o evento terminar.
Então, com um tick maior que 5 minutos, os lembretes mais curtos podem se perder.

<!-- source: routing-job-types-to-their-own-queues f4098db6215c -->
### Direcionando tipos de job para filas próprias

Com `queue = cloudtasks`, um worker não pode escolher os jobs que executa: `worker_job_types` funciona apenas com `queue = db`, porque a plataforma decide quem recebe um sinal.
Para dar a alguns tipos de job capacidade própria, envie os sinais deles para uma fila própria e defina a capacidade dessa fila na plataforma.
Nada muda a menos que você defina uma rota.

[`queue_cloudtasks_routes`](../reference/configuration.md#queue_cloudtasks_routes): `federation.*=projects/p/locations/l/queues/my-federation@https://federation-worker.example.com,notification.email=projects/p/locations/l/queues/my-mail`.
Uma rota sem `@` e uma URL chama `queue_cloudtasks_url`.

O lado esquerdo é um tipo de job da [referência de jobs](../reference/jobs.md) ou um prefixo. Um nome vence um prefixo, e um prefixo mais longo vence um mais curto.
Os tipos que não correspondem a nenhuma rota, incluindo os que uma versão futura adicionar, usam a fila padrão (`queue_cloudtasks_queue`), então continuam executando.
`my config check` verifica o formato das rotas; um lado esquerdo que não corresponde a nenhum tipo de job impede `my serve` de iniciar.

**Dê as mesmas rotas a todos os processos, `role = web` inclusive.** Um sinal é enviado pelo processo que guarda o job: um processo web para a maior parte do que os usuários fazem, como o
primeiro job de uma publicação, e um worker para os jobs que um job guarda, as novas tentativas, o próximo job de uma chave de ordenação e a varredura de sinais perdidos.
No Google Cloud, `workers` dá a cada worker a própria fila e o próprio serviço, e a cada serviço as mesmas rotas e permissões:
[Dividir jobs em workers](deploy-opentofu.md#splitting-jobs-into-workers).

Um processo com outras rotas não gera erro e não perde nenhum job: os sinais dele vão para outra fila, e os jobs executam lá, fora da capacidade que você definiu.
`my.queue.oldest_ready_age` não mostra isso, porque esses jobs não esperam. Para comparar os processos, cada um registra no log ao iniciar uma linha com as suas `routes` e o `routes_hash` delas:
o hash tem de ser o mesmo em todos os lugares. Para ver para onde os sinais vão, leia as métricas da própria plataforma de cada fila.

**Permissões.** As credenciais de cada processo precisam enviar para toda fila das rotas: `roles/cloudtasks.enqueuer`.
Um envio que falha é registrado no log e não é tentado em outra fila, para que um tipo que você limita não transborde para os outros. Esses jobs começam atrasados, quando a varredura envia os sinais deles de novo após 2 minutos.

**Capacidade.** Qualquer receptor executa qualquer job, então você escolhe até onde separá-los:

| Plataforma | Um receptor | Receptores separados |
| --- | --- | --- |
| Google Cloud | Um serviço. Cada fila tem os próprios `maxConcurrentDispatches` e `maxDispatchesPerSecond`; o limite de instâncias do serviço é compartilhado | Um serviço por fila, nomeado pela URL na rota, cada um com o próprio limite de instâncias e concorrência. Cada um define `queue_cloudtasks_url` com a própria URL |

Uma fila precisa da mesma configuração que a padrão: a função na fila.
Apenas a fila padrão precisa do tick.

**O que uma fila acrescenta.** Cada fila é mais uma coisa para criar, acompanhar e pagar, e o quanto isso importa depende do tamanho da sua instância.
Divida o que você viu esperando em `my.job.wait`, não tudo.

**A varredura.** A cada minuto, a varredura procura jobs vencidos há mais de 2 minutos sem executar, até 500 por rota e 500 para a fila padrão, e os sinaliza de novo.
Assim, uma fila que não dá conta recebe até 500 sinais duplicados por minuto. Eles não executam um job duas vezes, mas são mensagens que você paga, e cessam quando o acúmulo se esgota.

**As chaves de ordenação** continuam valendo: o banco de dados decide o que pode executar. Os jobs de uma chave podem estar em filas diferentes, mas uma fila parada também atrasa os jobs posteriores das suas chaves.

**Adicionando, movendo e removendo uma fila.**

1. Crie a fila e o receptor dela, e dê a todos os processos permissão para enviar a ela.
2. Altere as rotas em todos os processos. Enquanto elas diferem, os sinais vão para qualquer uma das filas e os jobs executam nos dois lugares.
3. Para remover uma fila, tire-a das rotas em todos os lugares primeiro, e espere até que esteja vazia antes de excluí-la. Um sinal em uma fila excluída se perde, mas não o job: a varredura sinaliza o job de novo quando ele estiver vencido há 2 minutos.
   Uma task do Cloud Tasks pode guardar o sinal de um job com até 30 dias de antecedência, então um job que vence depois da espera é simplesmente sinalizado pela varredura quando chega a hora dele.

<!-- source: health-checks 570a77196796 -->
## Verificações de saúde

| Caminho | Tipo | Quando retorna 200 |
| --- | --- | --- |
| `GET /healthz`, `GET /health/live` | liveness | O processo consegue responder HTTP. Ele não olha dependências como o banco de dados (para que um banco de dados lento não reinicie o processo) |
| `GET /readyz`, `GET /health/ready` | readiness | O banco de dados está acessível e o schema foi aplicado |
| `GET /api/v1/instance/health` | Monitoramento de disponibilidade, páginas de status e clientes (servido pela função `web`) | O mesmo que a readiness. O resultado fica em cache no processo por 60 segundos |

- O Cloud Run reserva alguns caminhos que terminam em `z`, entre eles `/healthz`, e os responde ele mesmo com um `404`; atrás dele, chame `/health/live` e `/health/ready`, que respondem o mesmo.
- Um 200 de qualquer um deles tem o corpo `{"status":"ok"}`.
- `/readyz` verifica o banco de dados a cada requisição, e requisições simultâneas compartilham uma verificação.
- `/api/v1/instance/health` retorna 200 e `{"status":"ok","checked_at":"<RFC 3339>"}` quando está saudável, e 503 e `{"status":"unavailable","checked_at":...}` em caso de falha (`Cache-Control: no-store`).
  Cada processo toca o banco de dados no máximo uma vez por minuto, não importa a frequência com que é monitorado ou requisitado, e não olha nem o token de acesso nem o limite de taxa. Aponte os monitores de disponibilidade para este endpoint, não para a sonda (`/readyz` ou `/health/ready`).
  Para a configuração de cada serviço, o intervalo de monitoramento e o custo, e como a manutenção é tratada, veja o [guia de monitoramento de disponibilidade](monitoring.md).
- Todos os três registram no nível Debug no log de acesso e não criam nenhum span de requisição; uma verificação de prontidão é um span `my.readiness`.
- Quando a prontidão não é atendida, a resposta é 503 com um corpo `application/problem+json` da RFC 9457.
  O `title` dele é traduzido conforme `Accept-Language` e não contém nenhum detalhe interno. A causa (um erro de conexão, ou os nomes das tabelas ausentes) vai para o log.
- Uma verificação de prontidão é interrompida após 3 segundos.
- A prontidão também exige que o banco de dados contenha o `host` e o `account_domain` configurados, ou que o processo tenha conseguido gravá-los.
- **Schema aplicado** significa que existe toda tabela que os arquivos de schema do banco de dados (`schema/<NN>-<module>/<dialect>.sql`) declaram com `CREATE TABLE`
  (o SQLite é verificado por `sqlite_schema`, o PostgreSQL por `current_schema()` da conexão). `my schema apply` aplica o schema inteiro, então uma tabela ausente significa que o schema não foi aplicado ou é mais antigo que o binário.
  Diferenças de colunas e índices não são verificadas; `my schema apply -dry-run` mostra o que mudaria.

<!-- source: requests-that-bypass-the-cdn 2cca4127af07 -->
## Requisições que contornam a CDN

Quando o servidor está atrás de uma CDN e o próprio endereço dele continua público, defina `origin_secret` e `origin_secret_header` para que ele recuse o que não passou pela CDN. As verificações de saúde continuam acessíveis. Veja [Recusar requisições que não passaram pela CDN](cdn.md#refuse-requests-that-did-not-come-through-the-cdn).

<!-- source: security-headers 8c5e82848149 -->
## Cabeçalhos de segurança

Toda resposta traz `Strict-Transport-Security`, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`, `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy: same-site` e `X-Frame-Options`,
e, para as respostas que não são documentos, `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'; base-uri 'none'`.
Um handler os substitui nas respostas que precisam de outros valores, como o JSON do ActivityPub e a mídia pública.
`Permissions-Policy` nega a câmera, a geolocalização, o pagamento e o USB. Nega também o microfone, exceto enquanto o chat de voz está ativado (`voice` não é `off`):
então ela permite o microfone apenas para as páginas da própria origem do servidor (`microphone=(self)`), para que os navegadores possam falar em uma chamada.
O HTML do cliente web recebe uma CSP de documento que não usa nonce (`script-src 'self'` e assim por diante).
Ela exige Trusted Types (`require-trusted-types-for 'script'`) e limita as políticas que podem ser criadas às duas do cliente (`trusted-types my-server-sanitized-html my-service-worker`).

<!-- source: web-client 0a0b62acc010 -->
## Cliente web

Um processo cujo `role` é `web` ou `all` serve o cliente web embutido no binário.

| Caminho | Conteúdo | `Cache-Control` |
| --- | --- | --- |
| Qualquer `GET` que nenhuma outra rota atende (`/`, `/@alice`, `/@alice/status/{id}`, `/settings` e assim por diante) | O shell HTML do SPA. As configurações da instância são passadas em `<script type="application/json" id="config">` | `public, max-age=60, stale-while-revalidate=300`, ETag |
| `GET /assets/*` | Arquivos de build com nomes com hash | `public, max-age=31536000, immutable`, ETag |
| `GET /manifest.webmanifest` | O manifesto do web app construído a partir das configurações da instância | `public, max-age=60, stale-while-revalidate=300`, ETag |
| `GET /sw.js`, `/icon.svg` e outros arquivos diretamente sob o build | Servidos como estão | `no-cache`, ETag |
| `GET /licenses/*` | As licenças do que o build empacota (avisos dos pacotes npm, e `LICENSE-Unicode.txt` e `OFL.txt` para dados não npm empacotados). Servidos como `text/plain; charset=utf-8` seja qual for a extensão | `no-cache`, ETag |
| `GET /robots.txt`, `/.well-known/tdmrep.json`, `/.well-known/security.txt` | Construídos a partir das configurações da instância (veja [Mecanismos de busca e rastreadores de IA](crawlers.md)) | `public, max-age=3600`, ETag |

- Os caminhos sob `/api`, `/oauth`, `/auth`, `/.well-known`, `/nodeinfo`, `/ap`, `/media`, `/uploads`, `/theme` (a folha de estilo do tema do servidor) e `/licenses`, e `/robots.txt`, nunca retornam o shell; se nenhuma outra rota os atende, retornam um problema 404.
- O shell é servido depois da negociação de conteúdo do ActivityPub. Requisitar um caminho do shell com um `Accept` do ActivityPub retorna 404 (as páginas de publicação redirecionam, como descrito abaixo).
  O shell sempre traz `Vary: Accept`. Quando você coloca uma CDN na frente, inclua o tipo de `Accept` (ActivityPub ou HTML) na chave de cache, ou exclua o shell, `/ap/*` e `/@*` do cache.
  Sirva apenas `/assets/*` pela CDN.
- Os arquivos de texto do build (scripts, folhas de estilo, imagens SVG, avisos de licença) são embutidos apenas comprimidos. Uma requisição que aceita Brotli os recebe com `Content-Encoding: br`, uma que aceita gzip com `Content-Encoding: gzip`, e qualquer outra requisição os recebe descomprimidos, sempre com `Vary: Accept-Encoding` e um ETag para cada codificação.
  Um proxy na frente não precisa de compressão própria para eles, e uma CDN precisa manter `Vary: Accept-Encoding` (ou a codificação) na chave de cache de `/assets/*`.
- O shell e as telas de login trazem cabeçalhos `Link` que nomeiam as folhas de estilo e o script de entrada que a página carrega primeiro, a partir dos quais uma CDN como a Cloudflare (o recurso Early Hints dela) pode fazer early hints próprios.
  Com [`web_early_hints`](../reference/configuration.md#web_early_hints) = `true`, o servidor também os envia primeiro em uma resposta `103 Early Hints`, para que o navegador busque os arquivos enquanto o servidor prepara a página. Ele vem desativado por padrão, já que um proxy que não consegue repassar um 103 pode fazer a requisição falhar:
  - Um Application Load Balancer externo do Google Cloud responde 502 ou 503 (`backend_interim_response_not_supported`): deixe desativado atrás de um, como faz a implantação no Cloud Run.
  - O nginx o repassa a partir da 1.29.0, com `early_hints` definido.
  - O `reverse_proxy` do Caddy o repassa; uma diretiva `encode` o descarta em versões anteriores à 2.8.
  - Os navegadores usam um 103 apenas para uma página a que navegam, e o Chrome e o Edge apenas por HTTP/2 e HTTP/3.
- Um binário construído sem o cliente web (um simples `go build`, sem construir o cliente antes) registra um aviso na inicialização e serve um shell sem scripts.

<!-- source: federation-endpoints 7aaee8c9da42 -->
## Endpoints de federação

Um processo cujo `role` é `web` ou `all` responde a estes endpoints, que outros servidores do fediverso usam para encontrar e exibir as suas contas.

| Caminho | Conteúdo |
| --- | --- |
| `GET /.well-known/webfinger` | WebFinger (RFC 7033). `resource` é `acct:alice@{account_domain}` (`acct:alice@{host}` também funciona), o `id` de um Actor ou a URL `/@alice`. `subject` é sempre o handle do lado do `account_domain` |
| `GET /.well-known/host-meta`, `/.well-known/host-meta.json` | O modelo de URI do WebFinger (XRD / JRD) |
| `GET /.well-known/nodeinfo`, `GET /nodeinfo/2.1` | NodeInfo 2.1. `metadata.sourceCode` é a configuração `source_url`, e `software.repository` também é definido para uma URL `https:` (veja [Publicar o código-fonte](#publish-the-source-code-agpl-30)) |
| `GET /ap/actors/{uuid}` | O Actor (`publicKey` é o `#main-key` RSA). Uma requisição que prefere HTML recebe um 303 para `/@{username}` |
| `GET /ap/actors/{uuid}/{outbox,followers,following,featured,featured-tags}` | Coleções |
| `POST /ap/actors/{uuid}/inbox`, `POST /ap/inbox` | A inbox de cada actor local e a inbox compartilhada. As requisições devem ter assinatura HTTP |
| `GET /@{username}` | Um 302 para o `id` do Actor com um `Accept` do ActivityPub; caso contrário, o HTML do cliente web (veja abaixo) |
| `GET /@{username}/status/{uuid}` | Com um `Accept` do ActivityPub, um 302 para o `id` (`/ap/objects/{uuid}`) da publicação se um visitante sem login pode vê-la, e 404 se não. Caso contrário, o HTML do cliente web |

- O handle do Actor da instância é `{account_domain}@{account_domain}` (a mesma forma do Mastodon).
- Uma conta que não existe ou não pode ser exibida (suspensa, desativada, excluída ou remota) sempre recebe o mesmo 404 (`Cache-Control: no-store`).
- As respostas anônimas trazem `Cache-Control: public, max-age=60`. As respostas que variam por `Accept` trazem `Vary: Accept`.
  Para uma CDN que não consegue tratar `Vary: Accept`, exclua do cache `/ap/*` e `/@*`.

<!-- source: separate-handle-and-delivery-domains b1c23d994d0e -->
### Domínios separados para handle e entrega

Quando `account_domain` difere de `host`, as requisições a `/.well-known/webfinger`, `/.well-known/host-meta` e `/.well-known/nodeinfo` do lado do `account_domain` são redirecionadas para `host` com um 301 (com `Access-Control-Allow-Origin: *`).
Se você encaminha as requisições de `account_domain` para este servidor, o próprio servidor devolve esse redirecionamento.
Se outro servidor ou proxy reverso responde no lugar, redirecione para `https://{host}` mantendo o caminho e a query string.
