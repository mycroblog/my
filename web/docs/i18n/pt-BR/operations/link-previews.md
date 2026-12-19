<!-- source: link-previews-ogp--x-card--fediversecreator 85d4b284637f -->
# Prévias de link (OGP / X Card / fediverse:creator)

As prévias que outros serviços mostram das páginas deste servidor, o que o servidor retorna para elas e os passos para verificá-las manualmente. Os cartões que este servidor mostra para os links nas próprias publicações
estão em [Cartões de links em publicações](#cards-of-links-in-posts) abaixo; como parar de buscá-los de um domínio está nas [configurações da instância](instance-settings.md#link-card-domains).

<!-- source: what-the-server-returns fe60560f1b91 -->
## O que o servidor retorna

`my serve` retorna o HTML da página inicial (`https://<host>/`), da página de informações da instância (`https://<host>/about`),
das páginas dos documentos publicados (`/about/terms`, `/about/privacy`, `/about/commerce`), da página sobre o rastreador de cartões de link (`/about/crawler`), dos perfis
(`https://<host>/@alice`) e das publicações (`https://<host>/@alice/status/<post ID>`), embutindo meta tags no shell do
cliente web.
Uma requisição de HTML é sempre tratada como sem login, então uma prévia mostra apenas o que um visitante sem login pode ver.

| Página | Resposta |
| --- | --- |
| A página inicial (`/`) e a página de informações da instância (`/about`) | 200. O shell com meta tags que apresentam a instância (veja "A página inicial" abaixo) |
| A página sobre o rastreador de cartões de link (`/about/crawler`) | 200. O shell com meta tags que apresentam a instância, com o título "Rastreador de cartões de link \| nome da instância" |
| As páginas dos documentos publicados (`/about/terms`, `/about/privacy`, `/about/commerce`) | 200. O shell com meta tags que apresentam a instância, com o título "nome do documento \| nome da instância". A página de um documento que não está publicado recebe o shell genérico |
| Uma publicação `public`, o perfil de uma conta local ativa | 200. O shell com meta tags |
| Uma publicação `unlisted` | 200. O shell com meta tags, mais `<meta name="robots" content="noindex, noarchive">` e `X-Robots-Tag: noindex, noarchive` |
| Uma publicação `local`, `private`, `direct`, excluída ou inexistente, e o perfil e as publicações de uma conta suspensa, desativada, excluída ou limitada | 404. O shell genérico e `X-Robots-Tag: noindex, noarchive`. O corpo e os cabeçalhos são iguais seja qual for o motivo |
| `/@<old username>/status/<post ID>` | 301, para a URL com o nome de usuário atual |
| A página de uma hashtag (`/tags/<tag>`) | 200. O shell genérico, com o link para o feed Atom da hashtag (veja "O shell genérico" abaixo) |
| Qualquer outra página do cliente web (explorar, as páginas públicas de custos e de apoiadores, login e assim por diante) | 200. O shell genérico, com as meta tags da instância (veja "O shell genérico" abaixo) |

Toda página também leva as declarações para mecanismos de busca e rastreadores de IA (meta tags como `noindex` e `noai`, e
`X-Robots-Tag`, `Content-Usage` e `tdm-reservation`), conforme as configurações da instância e as do dono
([mecanismos de busca e rastreadores de IA](crawlers.md)). O `noindex` da tabela acima é sempre adicionado, sejam quais forem as configurações.
`noindex` não impede as prévias de link.

Uma requisição com um `Accept` do ActivityPub não recebe o shell; o lado ActivityPub a responde (um perfil responde com o
`id` do ator, e uma publicação que um visitante sem login pode ver responde com um 302 para o seu `id`). Toda resposta leva `Vary: Accept`.

<!-- source: meta-tags 1a514282794e -->
### Meta tags

| Tag | Conteúdo |
| --- | --- |
| `og:title`, `<title>` | "Nome de exibição (@nome de usuário@domínio da conta)". O nome de usuário se o nome de exibição estiver vazio. Para um artigo, o título dele |
| `og:type` | `profile` para um perfil, `article` para uma publicação e um artigo |
| `og:url`, `<link rel="canonical">` | A URL canônica (a URL com o nome de usuário atual) |
| `og:description` | O texto simples do corpo da publicação (a bio, para um perfil) sem tags, cortado em 200 grafemas. Para uma publicação com aviso de conteúdo, apenas o texto do aviso de conteúdo. Para um artigo, o resumo dele, também quando está marcado como sensível; o corpo de um artigo nunca está na página |
| `og:image`, `og:image:alt` / `width` / `height` | A imagem escolhida na ordem abaixo |
| `og:site_name` | O nome da instância (o texto `name`, igual em todos os idiomas; `host` quando não há; [nome e domínio](instance-settings.md#name-and-domain)) |
| `og:locale`, `<html lang dir>` | O idioma da publicação. Quando não está definido (`und`), o idioma padrão de publicação do autor e, na falta dele, o `default_locale` da instância. Não muda com `Accept-Language`. `og:locale` tem a forma `language_TERRITORY`: um idioma sem região recebe a região usual dele (`ja` → `ja_JP`, `en` → `en_US`, `pt` → `pt_BR`), e `<html lang>` mantém a tag de idioma como está |
| `article:published_time`, `article:author` | Apenas publicações. O horário da publicação (UTC) e a URL do perfil do autor |
| `profile:username` | Apenas perfis. `username@account domain` |
| `twitter:card` | `summary_large_image` quando a imagem é mais larga que cerca de 2:1 (largura / altura >= 1,7) e tem pelo menos 300x157, caso contrário `summary` |
| `fediverse:creator` | `@username@account domain`. O Mastodon o mostra como "autor" |
| `<link rel="alternate" type="application/activity+json">` | O `id` do AP (o ator ou o objeto da publicação) |
| `<link rel="alternate" type="application/atom+xml">` | Apenas perfis que têm um feed Atom: o endereço do feed (`https://<host>/@<username>.atom`), com o título igual ao de `og:title`. Um perfil cujo dono desativou o feed, e uma conta limitada ou que se mudou, não têm nenhum |

As meta tags da página inicial apresentam a própria instância.

- `og:type` é `website`, `og:title`, `<title>` e `og:site_name` são o nome da instância, e `og:url` e
  `<link rel="canonical">` são `https://<host>/`.
- `og:description` é o texto da instância `short_description` cortado em 200 grafemas. É omitido quando não há.
- O idioma (`og:locale`, `<html lang dir>`) é o `default_locale` da instância. O nome e a descrição são o mesmo valor
  em todos os idiomas.
- `og:image` é a imagem da instância: o número 3 abaixo, ou o número 4, 5 ou 6 se não houver.
- Ela não pertence a uma conta, então `fediverse:creator` e o `alternate` do ActivityPub não são gerados.
- A página de informações da instância (`/about`) tem as mesmas meta tags. `og:title` e `<title>` são "Sobre {nome da instância}"
  (`server:preview.about_title`), e `og:url` e `<link rel="canonical">` são `https://<host>/about`.
- As páginas dos documentos publicados (`/about/terms`, `/about/privacy`, `/about/commerce`) também têm as mesmas meta tags.
  `og:title` e `<title>` são "{nome do documento} | {nome da instância}" (`server:preview.document_title`), e `og:url` e
  `<link rel="canonical">` são o endereço dessa página. A página de um documento que não está publicado recebe o shell genérico.
- A página sobre o rastreador de cartões de link (`/about/crawler`) tem as mesmas meta tags, com a mesma forma de título e de endereço.

O shell genérico, que toda outra página e o 404 de uma publicação oculta retornam, leva as mesmas tags da página inicial sem um endereço próprio: `og:type` `website`, o nome da instância como `og:site_name` e `og:title`, `short_description` como `og:description`, `og:locale`, a imagem da instância e `twitter:card`. Ele não tem `og:url` nem `<link rel="canonical">`, então uma única cópia serve todos os caminhos, e o 404 de uma publicação oculta continua idêntico ao de qualquer outra página.
A página de uma hashtag acrescenta apenas `<link rel="alternate" type="application/atom+xml">` para o feed da hashtag (`https://<host>/tags/<tag>.atom`), com o título "#tag em nome da instância" (`server:feed.tag_title`), tenha ou não uma publicação usado a hashtag ainda. Um link compartilhado para uma hashtag ou para a página pública de custos mostra o cartão da instância.

Os próprios feeds são documentos Atom 1.0 com as 20 publicações públicas locais mais recentes que não são respostas nem impulsos, com `ETag`, `Last-Modified` e `Cache-Control: public, max-age=60`. A entrada de um artigo é o título e o resumo dele, com o link para o artigo; o corpo fica na página do artigo. Cada perfil com feed também tem um feed apenas de artigos, `https://<host>/@<username>/articles.atom`, com o título "Artigos de nome (@handle)" (`server:feed.articles_title`), que segue as mesmas regras; a página do perfil aponta apenas para o feed principal. O servidor guarda cada feed renderizado no seu armazenamento chave-valor por um minuto, então uma mudança chega a um feed em cerca de um minuto. Um feed leva o mesmo `X-Robots-Tag` e as mesmas declarações de IA do perfil dele; o feed de uma hashtag é sempre `noindex` e declara a recusa de IA de qualquer um dos autores. Um perfil sem feed, e uma hashtag que nenhuma publicação usou, respondem 404.

`og:image` é escolhida nesta ordem.

1. A primeira imagem anexada à publicação, ou a capa de um artigo (o texto alternativo dela vai para `og:image:alt`). Não é usada para uma
   publicação ou um artigo marcado como sensível, nem para uma publicação com aviso de conteúdo.
2. A imagem de cabeçalho do perfil ou, na falta dela, o avatar (`og:image:alt` é "Imagem de cabeçalho de {name}" ou "Avatar de {name}").
3. A imagem de prévia da instância (a configuração da instância `preview_image`, em "Pré-visualizações de links" em Configurações → Geral da
   administração; `og:image:alt` é o texto `preview_image_alt`, ou "Imagem de {nome da instância}" se não houver).
4. A miniatura da instância (a configuração da instância `thumbnail`, a imagem da página Configurações → Geral; `og:image:alt` é o
   texto `thumbnail_alt`, ou "Imagem de {nome da instância}" se não houver).
5. A versão de prévia de link do logotipo da própria instância ([logotipo e ícone](instance-settings.md#logo-and-icon)), um PNG de 1200x630
   em `https://<host>/brand/<revision>/preview-1200x630.png` (`og:image:alt` é "Imagem de {nome da instância}").
6. A imagem padrão incluída (`https://<host>/preview-image.png`, um PNG de 1200x630 do logotipo do mycroblog sobre branco, sem o nome da
   instância; `og:image:alt` é "O logotipo do mycroblog").

Os números 3 a 6 são a imagem da instância. Assim, uma página que mostra uma prévia sempre tem `og:image` e `og:image:alt`.
As imagens de 1 a 4 são a variante `large` da mídia processada, e a largura e a altura são os valores do processamento.
Se `preview_image` não está definida, ainda está sendo processada, falhou no processamento ou não é uma imagem, usa-se a miniatura, depois o logotipo
e depois a imagem incluída. As configurações da instância são lidas a cada requisição, então `my instance set preview_image ...` entra em vigor
sem reiniciar (para o procedimento, veja as [configurações da instância](instance-settings.md)).

A imagem incluída faz parte do binário (cerca de 20 KB). Ela é servida com `Cache-Control: no-cache` e um ETag.

<!-- source: caching e6ace7ad3fd0 -->
### Cache

- A resposta leva `Cache-Control: public, max-age=60, stale-while-revalidate=300`. Uma exclusão, uma mudança de visibilidade ou a
  publicação ou despublicação de um documento permanece nos caches compartilhados por no máximo esse tempo.
- O ETag é montado a partir das versões do template, dos assets e das configurações da instância, do idioma, da versão
  (revisão) da publicação, da visibilidade efetiva, da versão do perfil e da imagem escolhida (para a página inicial, a página de
  informações, as páginas de documentos e a página sobre o rastreador: o endereço da página, o título, a descrição da instância e a imagem escolhida;
  para o shell genérico: o nome da instância, a descrição dela e a imagem da instância).
  `If-None-Match` recebe `304`.
- Se você colocar uma CDN na frente, inclua `Accept` na chave de cache (para que o JSON do AP e o HTML não se misturem).

<!-- source: manual-check bf2c7a86a5de -->
## Verificação manual

Verifique cada serviço em um dispositivo real após uma atualização ou uma mudança nas configurações de prévia. Você precisa de uma instância acessível de fora por HTTPS (os
bots de prévia não alcançam `localhost`).

<!-- source: preparation 9fd604dc1529 -->
### Preparação

1. Com uma conta de teste, prepare estas publicações.
   - Uma publicação `public` com uma imagem paisagem (por exemplo 1200x630) e texto alternativo
   - Uma publicação `public` sem imagem (de uma conta que tem imagem de cabeçalho)
   - Uma publicação `public` cujo corpo tem mais de 200 caracteres e contém emoji (como 👨‍👩‍👧‍👦)
   - Uma publicação `unlisted`
   - Uma publicação `private`
   - Uma publicação de uma conta cujo nome de exibição contém `"><script>alert(1)</script>`
2. Verifique o HTML de cada URL.

   ```sh
   curl -sS -D - -H 'Accept: text/html' https://<host>/@alice/status/<post ID>
   ```

   - O status é 200 e as meta tags da tabela acima estão lá. A publicação `unlisted` tem `noindex`.
   - Uma publicação `private` e um ID inexistente dão o mesmo corpo 404 com `X-Robots-Tag: noindex, noarchive` (e `noai,
     noimageai` também, quando as configurações recusam IA).

     ```sh
     diff <(curl -sS https://<host>/@alice/status/<private post ID>) <(curl -sS https://<host>/@alice/status/0192f3a4-7b1c-7d2e-9f00-1a2b3c4d5e6f)
     ```

   - O `<script>` no nome de exibição é escapado como `&lt;script&gt;`.

<!-- source: x 73a2dffdfdbb -->
### X

1. Cole a URL da publicação com imagem na tela de composição (ou em uma mensagem direta).
2. Verifique que o cartão de imagem grande (`summary_large_image`) mostra o título, o domínio e a imagem.
3. Para a URL da publicação sem imagem, verifique que o cartão mostra a imagem de cabeçalho. Para uma conta sem imagem de cabeçalho
   nem avatar, verifique que o cartão grande mostra a imagem padrão (`preview_image`, ou a imagem incluída quando ela
   não está definida).
4. Para uma conta com apenas um avatar quadrado, verifique que o cartão é o de imagem pequena (`summary`).

O X guarda cartões em cache. Para verificar uma mudança, cole a URL com uma query (como `?v=2`) para que ela conte como uma URL diferente.

<!-- source: mastodon 02868aebd430 -->
### Mastodon

1. A partir de uma conta em outra instância, faça uma publicação que contenha a URL da publicação com imagem.
2. Verifique que um cartão de prévia aparece sob a publicação com o título, a descrição e a imagem.
3. Verifique que a conta de teste (`fediverse:creator`) é mostrada como "autor" sob o cartão e que você consegue ir ao perfil
   dela.

O Mastodon guarda o cartão em cache em cada servidor que o buscou. Para gerá-lo de novo, publique com uma URL nova (com uma query).

<!-- source: discord 4df04642bb64 -->
### Discord

1. Cole a URL da publicação com imagem em um canal.
2. Verifique que o embed mostra o nome do site (o nome da instância), o título, a descrição e uma imagem grande.
3. Para uma publicação com mais de 200 caracteres, verifique que a descrição termina com `…` e que nenhum emoji é cortado no meio.

<!-- source: slack 9f1e524968f3 -->
### Slack

1. Cole a URL da publicação com imagem em um canal.
2. Verifique que a prévia expandida mostra o nome do site, o título, a descrição e a imagem.
3. Verifique que uma prévia também aparece para a URL de uma publicação `unlisted` (`noindex` é para mecanismos de busca e não impede
   as prévias).

O Slack também guarda prévias em cache. Para verificar uma mudança, adicione uma query à URL.

<!-- source: line ef9e1e682603 -->
### LINE

1. Envie a URL da publicação com imagem em um chat.
2. Verifique que aparece uma prévia com o título, a descrição e a imagem.

O LINE também guarda prévias em cache. Para verificar uma mudança, adicione uma query à URL.

<!-- source: what-must-not-be-visible 187905fe778d -->
### O que não deve ficar visível

Em todos os serviços, verifique que a URL de uma publicação `private` e a URL de uma publicação inexistente dão a mesma prévia genérica
(apenas o nome da instância, ou nada) e que nenhum corpo, nome de exibição ou imagem aparece.

<!-- source: cards-of-links-in-posts 1804b7f514e5 -->
## Cartões de links em publicações

Para mostrar um cartão para um link em uma publicação, o job deste servidor busca a página vinculada e a imagem dela, e obedece ao que o site vinculado diz a respeito.
Suas requisições são `my-linkcard/<version> (+https://<host>/)` para a página, sua resposta oEmbed, a imagem e o `robots.txt`. Toda outra requisição do servidor, inclusive a do proxy de mídia, continua `my/<version> (+https://<host>/)`.
As requisições não enviam cookies nem `Referer`, e nada diz qual conta ou publicação vinculou a página.

<!-- source: oembed bf1a40ce9c19 -->
### oEmbed

Quando os dados de Open Graph, X Card e JSON-LD de uma página não dão título ou não dão imagem, ou a página não pode ser buscada ou lida, o servidor pergunta sobre ela a um endpoint [oEmbed](https://oembed.com/). Alguns sites enviam a um servidor uma página sem esses dados e, mesmo assim, respondem ao oEmbed.

- O endpoint é o que a página indica, em `<link rel="alternate" type="application/json+oembed">` ou em um cabeçalho `Link`. Caso contrário, vem de uma lista incluída no binário, feita a partir do registro do oembed.com, pelo endereço do link ou da página a que ele levou. O servidor nunca baixa a lista.
- Só `title`, `author_name`, `provider_name`, `thumbnail_url` e o texto que o `html` cita são usados, e só para o que falta à página; o título vem antes do `<title>` da página. Nada do `html` é incorporado, como um player.
- Quando nenhum título diz mais que o nome do site, como em uma publicação do X, o título do cartão é o texto do `<blockquote>` do `html`, sem os links que são só um endereço. Sem esse texto, é o nome do autor.
- Uma resposta é lida até 64 KiB em 10 segundos. Uma que falha deixa o cartão com o que a página deu, ou sem cartão quando a página não deu título.
- A requisição respeita tudo o que vem abaixo, como a requisição de uma página: ações de domínio, regras em um domínio, `robots.txt` e os limites por host. Quando um deles interrompeu a página, o servidor não pergunta ao oEmbed no lugar dela.
- Uma página que proíbe a imagem dela nas suas diretivas também não recebe nenhuma do oEmbed, e `noimageindex` no `X-Robots-Tag` da resposta deixa de fora a miniatura. `nosnippet` em qualquer um dos dois deixa de fora o texto citado.

<!-- source: missing-images-and-refetches 36ac266ef951 -->
### Imagens ausentes e novas buscas

- Uma imagem que não pode ser buscada por um motivo passageiro (a conexão, um tempo esgotado ou um `5xx` diferente de `503`, que [pausa o host](#limits-per-host)) deixa o cartão sem ela no início. O job tenta só a imagem de novo após 1 minuto, 10 minutos e 1 hora, e então termina; ele não se torna um job com falha.
- Um cartão é buscado de novo quando uma nova publicação linka a URL dele 14 dias depois da última busca, ou 24 horas depois quando o cartão não tem imagem.
- Para buscar um cartão antes disso, [peça a busca](#fetching-a-card-again).

<!-- source: fetching-a-card-again 1eb947f81227 -->
### Buscando um cartão de novo

Quando um cartão saiu errado, ou um link não tem nenhum, uma pessoa cuja função tem `manage_domains` pode fazer o servidor buscar de novo, na hora, o cartão dessa URL.
No cliente web, abra “Administração” → “Nova busca de cartão de link” (`/admin/link-cards`), digite a URL e pressione “Buscar novamente”: a página mostra que a busca está na fila e, depois, o cartão novo, ou por que não há nenhum.
A API de administração é `POST /api/v1/admin/link_cards/refetch` com a `url`, e `GET /api/v1/admin/link_cards?url=<URL>` devolve o cartão e em que ponto está a nova busca.

- Só é aceita uma URL cujo cartão uma publicação guardada mostra: o link que o servidor escolheu da publicação, como está escrito nela. A visibilidade da publicação não importa. Para qualquer outra URL a resposta é 404, e o servidor não requisita nada.
- A busca ignora a idade do cartão e uma falha nas últimas 24 horas, e requisita a página de novo. Ela respeita todo o resto desta página: o `robots.txt` (como o servidor o leu nas últimas 24 horas), as regras em um domínio, as ações de domínio e os limites por host.
- Ela roda como o job `content.refetch_link_card`. Uma nova busca que um limite do host segura fica esperando, e `retry_at` diz até quando. Quando o `robots.txt` não pode ser lido, ela tenta de novo após uma hora, 3 vezes no total. Pedi-la de novo enquanto espera não muda nada.
- Uma busca que dá certo substitui o cartão de cada publicação que linka a URL. Os clientes conectados o veem na hora nas 100 mais recentes dessas publicações, e nas outras na próxima vez que são lidas. Quando só a imagem falha por um motivo passageiro, a nova busca deu certo, e a imagem sozinha é tentada de novo como acima.
- Uma busca que falha deixa o cartão como está e dá o motivo, exceto que uma página que o `robots.txt` dela recusa perde o cartão. A URL então fica lembrada como falha por 24 horas, como depois de qualquer falha da página.
- O servidor guarda em que ponto está uma nova busca por 24 horas. Cada uma é registrada no log de auditoria como `link_card_refetch_queued`, com a URL. Enquanto `link_cards` está desligado, a resposta é 422.

<!-- source: the-page-for-site-operators 08a157cd9eac -->
### A página para operadores de sites

`https://<host>/about/crawler` conta aos operadores dos sites vinculados o que o rastreador requisita, o que ele envia, com que frequência e como optar por sair, e que eles podem pedir que você pare de buscar do domínio deles. Qualquer pessoa pode lê-la sem uma conta. A seção "Mecanismos de busca e IA" da página de informações da instância (`/about`) liga a ela; o `User-Agent` nomeia apenas `https://<host>/`.

Ela diz o que este servidor faz, a partir de `link_cards` e `link_cards_ignore_robots_txt`, e mostra o contato da instância (`contact_account`, `contact_email`). Defina um contato, para que um site tenha a quem pedir: sem um, a página diz que este servidor não publica nenhum.
Com `link_cards_ignore_robots_txt` ativado, a página diz que um site não pode recusar este servidor no `robots.txt`.

<!-- source: robotstxt ecbae1d0d4a9 -->
### robots.txt

O nome em `robots.txt` é `my-linkcard`, em qualquer caixa. Sem um grupo com esse nome, o grupo `*` se aplica, como diz a RFC 9309. `Allow`, `Disallow`, `*` e `$` são lidos, com a correspondência mais longa vencendo e `Allow` vencendo um empate; `Crawl-delay` e outros registros não são lidos.
O `robots.txt` é lido até 512 KiB em 10 segundos, e o que foi lido de um arquivo maior é usado. O servidor guarda apenas as regras de `my-linkcard`, por origem (esquema, host e porta).

| Resposta para `robots.txt` | O que o servidor faz | Guardado por |
| --- | --- | --- |
| 200 | Obedece ao arquivo | 24 horas |
| 4xx exceto 429 | Sem arquivo: busca | 24 horas |
| 429, 5xx, uma falha de rede ou um redirecionamento que o servidor recusa | Não busca nada da origem | 1 hora |
| Mais de 5 redirecionamentos | Sem arquivo: busca | 24 horas |

- A URL da página é verificada antes de ser requisitada, qualquer que seja a visibilidade da publicação. O mesmo vale para cada URL para a qual ela redireciona, contra o `robots.txt` da origem dessa URL, e um redirecionamento para uma URL recusada termina ali: o servidor não a requisita e não cria cartão.
- Uma URL que o `robots.txt` proíbe não é buscada de novo por 24 horas, como qualquer outra falha de uma página. Quando o arquivo apenas não pôde ser lido, o servidor tenta a página de novo uma hora depois, até o limite de tentativas do job, e então deixa a publicação sem cartão. O erro do job informa o status ou a falha de rede.
- Uma imagem é verificada do mesmo modo contra a sua própria origem. Uma imagem proibida deixa um cartão sem imagem. Quando o arquivo apenas não pôde ser lido, uma imagem registrada antes permanece, e uma imagem nova fica de fora até a próxima nova busca.
- Uma [nova busca](#missing-images-and-refetches) remove o cartão quando o `robots.txt` proíbe a URL dele. Quando o arquivo apenas não pôde ser lido, o cartão permanece.
- O servidor não percorre os seus cartões para verificá-los de novo, então um site que muda as suas regras perde um cartão na próxima nova busca desse cartão.

`link_cards_ignore_robots_txt` ([configurações da instância](instance-settings.md#settings-one-key-one-value)) desativa tudo isso: o servidor não busca nem usa o `robots.txt`. Ele continua se identificando como `my-linkcard`, e os sites com link então não podem recusar as buscas com `robots.txt`: restam apenas as diretivas das suas páginas e um pedido a você de uma [regra no domínio deles](instance-settings.md#link-card-domains), como [a página para operadores de sites](#the-page-for-site-operators) informa a eles.

Para fazer o mesmo só com sites escolhidos, defina uma [regra no domínio deles](instance-settings.md#link-card-domains) com o modo `ignore_robots_txt`. Ela cobre o domínio e seus subdomínios, e cada URL é julgada pelo seu próprio host: um redirecionamento para um domínio sem essa regra, ou uma imagem hospedada nele, ainda precisa que o `robots.txt` desse domínio permita.
Uma URL que o `robots.txt` de um host coberto recusou nas últimas 24 horas é buscada na próxima vez que uma publicação precisar dela.

<!-- source: directives-of-a-page 6da80fc1cfc7 -->
### Diretivas de uma página

O servidor também lê as diretivas da página que buscou: `<meta name="robots">` e `<meta name="my-linkcard">` no `<head>`, e `X-Robots-Tag` sem o nome de um bot ou com `my-linkcard:`. Diretivas para outro bot não se aplicam. Quando há várias, vence a mais restritiva.
Elas se aplicam seja qual for o valor de `link_cards_ignore_robots_txt` e das regras em domínios.

| Diretiva | Cartão |
| --- | --- |
| `nosnippet`, `max-snippet:0` | Sem descrição, nem texto citado pelo [oEmbed](#oembed) |
| `noimageindex`, `max-image-preview:none` | Sem imagem, que não é buscada |
| `noindex`, `nofollow`, `noarchive`, `none` e as demais | Sem mudança |

O título, o nome do site e o autor permanecem em todas as diretivas; um site que não os quer recusa a busca no `robots.txt`.
As diretivas só são conhecidas depois que a página é buscada, então não impedem a requisição da página. Uma nova busca aplica as diretivas que a página tiver então.

<!-- source: limits-per-host c7e2c3fdd181 -->
### Limites por host

O rastreador é gentil com cada host, seja qual for o valor de `link_cards_ignore_robots_txt` e das regras em domínios. Um host é o nome na URL, sem a porta, então um site vinculado e o host de suas imagens têm limites separados.

- Ele faz uma busca por vez em um host, e a seguinte começa pelo menos 1 segundo depois que a última terminou. Uma busca é uma requisição com seus redirecionamentos e, quando precisa ser lido, o `robots.txt` de que precisa. Uma página, sua resposta oEmbed e sua imagem são buscas separadas, também em um só host.
- Um `429` ou um `503` interrompe as buscas no host que respondeu, também quando ele respondeu a um redirecionamento, a uma requisição oEmbed, a uma imagem ou ao `robots.txt`. Elas param pelo `Retry-After` dele, em segundos ou como data, por pelo menos 1 segundo e no máximo 1 hora. Um `Retry-After` ausente ou ilegível significa 1 minuto.
- Um job que precisa esperar a sua vez volta mais tarde. Nenhum worker espera, e ele não usa nenhuma das tentativas do job, então mesmo uma rajada de links para um só site termina com todos os cartões e nenhum job com falha. Os jobs de um host acordam cerca de um por segundo.
- Uma URL cujo host interrompeu o rastreador mantém o cartão, não é lembrada como falha e é buscada quando a pausa termina. Depois de 5 respostas assim para uma URL em 24 horas, a página conta como falha, como qualquer outra que não seja `200`, e uma resposta oEmbed ou uma imagem fica de fora do cartão.
- Um cartão que espera pela resposta oEmbed ou pela imagem guarda o que leu da página por até 2 horas, para que a página não seja requisitada de novo.
- As [regras em um domínio](instance-settings.md#link-card-domains) e as ações de domínio vêm primeiro: nada espera por um host do qual nada é buscado.

Os limites ficam no armazenamento chave-valor e todos expiram: um worker que para no meio de uma busca libera o host dele em 2 minutos.
Esses números não são configurações. Para ver os limites em ação:

- `my.link_card.host_pauses` conta as pausas pelo status que o host respondeu, e cada pausa registra `link card host paused` em `INFO` com `host`, `status` e `pause_seconds`.
- `my.job.duration` com `my.job.type="content.fetch_link_card"` e `my.outcome="postponed"` conta as execuções que voltaram mais tarde. Um número grande significa muitos links para poucos sites ou uma pausa longa, não uma falha.
