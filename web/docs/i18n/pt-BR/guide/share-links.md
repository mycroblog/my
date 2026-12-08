<!-- source: share-links-for-websites-and-apps 79c552428c10 -->
# Links de compartilhamento para sites e apps

Um botão de “compartilhar” em um site, um bookmarklet ou um app pode entregar uma publicação a uma pessoa que tem uma conta em um
servidor mycroblog. O link abre a página de compartilhamento do servidor, `/share`, que abre o formulário com a publicação já escrita. A
pessoa ainda a lê, altera se quiser e aperta “Publicar” por conta própria.

Um botão de compartilhar que já aponta para um servidor Misskey ou Mastodon funciona com um servidor mycroblog trocando o host: a página
de compartilhamento lê os mesmos nomes para as mesmas coisas.

<!-- source: the-share-link 8666c1636f6e -->
## O link de compartilhamento

```text
https://<server>/share?title=<title>&text=<text>&url=<address>
```

Toda parte da consulta é opcional, e cada valor deve ser codificado como URL. A página de compartilhamento lê estes nomes e nenhum
outro; ela ignora qualquer outro nome e, para um nome dado duas vezes, usa o último valor:

| Nome | O que faz |
| --- | --- |
| `title` | O título do que é compartilhado, como o título de uma página. |
| `text` | O texto da publicação. |
| `url` | O endereço do que é compartilhado. |
| `visibility` | Quem pode ver a publicação: `public`, `local`, `unlisted`, `private` ou `direct`. Qualquer outro valor é ignorado, e o formulário começa com o padrão da pessoa. |
| `replyId`, `replyUri` | A publicação a que esta responde: `replyId` pelo seu ID neste servidor, `replyUri` pelo seu endereço ou pelo seu ID ActivityPub em qualquer servidor. |
| `quoteId`, `quoteUri` | A publicação que esta cita, da mesma forma. `renoteId` e `renoteUri`, do Misskey, têm o mesmo significado. |

As visibilidades são as de [Quem pode ver uma publicação](posting.md#who-can-see-a-post): `public` é “Pública”, `local` “Vizinhos”,
`unlisted` “Pública discreta”, `private` “Somente seguidores” e `direct` “Direta”. A pessoa pode alterá-la antes de publicar. Uma resposta
a uma publicação “Somente seguidores” ou “Direta” nunca começa com um alcance maior que o dessa publicação.

<!-- source: how-the-post-is-written 205f7ad3a8d6 -->
## Como a publicação é escrita

O texto da publicação é feito do título, do texto e do endereço, nessa ordem, cada um em uma linha própria. Os espaços ao redor de cada
um são removidos, e um vazio é omitido. O título é omitido quando o texto já começa com ele.

Por exemplo, `?title=Walking%20the%20canal&text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal`
abre o formulário com:

```text
Walking the canal
Notes from a morning.
https://blog.example/canal
```

<!-- source: replies-and-quotes 3eb8b3eb22a6 -->
## Respostas e citações

Uma publicação é uma resposta ou uma citação. Quando o link nomeia as duas, ela é uma resposta. Quando ele nomeia uma publicação de
vários modos, vale o primeiro destes: `replyId`, depois `replyUri`; `quoteId`, depois `quoteUri`, `renoteId`, `renoteUri`.

A página de compartilhamento procura a publicação primeiro, buscando-a no servidor dela quando este servidor ainda não a conhece. Quando
a publicação não é encontrada (foi excluída, a pessoa não pode vê-la ou o servidor dela não responde), o formulário abre como uma nova
publicação com o mesmo texto e avisa isso acima do texto.

<!-- source: signed-out-and-after-posting 30c14b943b36 -->
## Sem sessão iniciada e depois de publicar

Uma pessoa que não está conectada entra primeiro e volta ao formulário com a publicação escrita.

Depois de publicar, a página de compartilhamento diz “Publicado” e oferece “Fechar janela” e “Ir para o Início”. Uma publicação salva como
rascunho ou agendada mostra “Salvo” com as mesmas opções. Fechar o formulário sem publicar mantém o que foi escrito até a janela ser
fechada, e “Voltar à sua publicação” a abre de novo. Um navegador fecha apenas uma janela que uma página abriu; por isso, abra a página
de compartilhamento em uma nova janela, como abaixo, para que “Fechar janela” funcione.

<!-- source: examples aefb5214b86f -->
## Exemplos

Um link, para uma página que conhece o servidor de quem a lê:

```html
<a href="https://social.example/share?text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal"
  >Share on mycroblog</a
>
```

Um botão que abre a página de compartilhamento em uma janela pequena:

```html
<button type="button" id="share">Share on mycroblog</button>
<script>
  document.getElementById("share").addEventListener("click", () => {
    const query = new URLSearchParams({ title: document.title, url: location.href });
    window.open(`https://social.example/share?${query}`, "share", "width=600,height=640");
  });
</script>
```

Um bookmarklet que compartilha a página aberta no navegador, para salvar como favorito com o seu servidor no lugar de
`social.example`:

```text
javascript:(()=>{const q=new URLSearchParams({title:document.title,url:location.href});window.open(`https://social.example/share?${q}`,"share","width=600,height=640")})()
```
