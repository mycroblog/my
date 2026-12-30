<!-- source: your-profile 3fda282279c9 -->
# Seu perfil

Seu perfil é a página da sua conta que todos veem, inclusive quem não entrou na conta. “Perfil e privacidade” nas
configurações o mostra em tamanho pequeno, com o que você escolhe sobre ele: como ele aparece, quem pode seguir você e como sua conta é
encontrada.

<!-- source: editing-your-profile fc69eea3c2be -->
## Editando seu perfil

“Editar perfil”, no seu próprio perfil ou em “Perfil e privacidade” nas configurações, abre o formulário. “Salvar” salva tudo de uma vez,
e os outros servidores que conhecem a sua conta recebem a mudança. Se você sair com alterações que não salvou, o formulário pergunta
“Sair sem salvar?”.

- **“Imagens”**: a “Imagem de cabeçalho”, uma faixa larga com três vezes a largura da altura, e o “Avatar”, mostrado em um círculo.
  “Escolher uma imagem” escolhe uma do seu dispositivo, que aparece na hora como vai ficar; “Substituir” e “Remover” a mudam.
  A imagem é enviada quando você salva. O avatar é cortado em um quadrado.
- **“Nome e bio”**: o “Nome de exibição”, até 30 caracteres em uma linha, e a “Bio”, até 500 caracteres. Links,
  menções e hashtags na bio viram links, como em uma publicação.
- **“Campos”**: até quatro pares de um “Rótulo” e seu “Conteúdo”, como um site ou seus pronomes, cada um com até 255
  caracteres. “Adicionar um campo” adiciona um, e o botão de remover ao lado de um par o remove. Um endereço web no conteúdo
  vira um link.
- **“Crédito de autoria”**: os sites cujas páginas podem citar você como autor nas prévias de links, aqui e em outros servidores
  que oferecem esse suporte. Escreva um domínio por linha em “Sites”, até 100; um domínio inclui seus subdomínios, e um endereço web
  é encurtado para o domínio dele. A página também precisa citar você, com
  `<meta name="fediverse:creator" content="@you@example.com">`, com o seu próprio identificador no lugar de `@you@example.com`.
  A lista é pública, e as prévias que já foram feitas mudam só quando o servidor lê a página de novo.

Os emojis personalizados deste servidor funcionam no nome de exibição, na bio e nos campos. Se o servidor recusa uma mudança, o formulário
diz por quê ao lado do que ele recusou, e nada é salvo.

<!-- source: verifying-a-link 439bdc80a8df -->
## Verificar um link

Quando o conteúdo de um campo é um único endereço web e a página tem um link de volta para o seu perfil, “Tem um link de volta para este perfil” aparece sob o link. Isso mostra que quem controla a página indica o seu perfil como próprio, não quem a pessoa é.

1. Coloque na página um link para o seu perfil com `rel="me"`: `<a rel="me" href="https://example.com/@you">Meu perfil</a>`, com o endereço do seu próprio perfil. `<link rel="me" href="...">` no head da página também funciona.
2. Digite o endereço da página, começando com `https://`, sozinho no conteúdo de um campo e salve. Se ele já estava lá, salve o perfil de novo.

O servidor lê a página logo depois que você salva e, depois, cerca de uma vez por semana. A marca some quando a página deixa de ter o link de volta. Os links dos perfis de contas de outros servidores não são verificados aqui.

O seu próprio perfil também aponta para as páginas dos seus campos com `rel="me"`, então outros servidores, como o Mastodon, podem verificar um link para o seu perfil colocado lá.

<!-- source: what-your-profile-shows cb24353a03e8 -->
## O que seu perfil mostra

O topo de um perfil mostra a imagem de cabeçalho, o avatar, o nome de exibição e o identificador; o cadeado que significa
“Pedidos para seguir precisam de aprovação”; “Bot” para uma conta marcada como bot; os selos que a conta mostra; a bio e os
campos; quando a conta entrou (“Entrou em …”); e quantas contas ela segue e quantas a seguem (“Seguindo”,
“Seguidores”), cada um abrindo a sua lista. Abaixo vêm a sala de chat de voz em que a conta fala, se houver uma aberta, os
próximos três eventos que ela organiza (“Próximos eventos”) e suas “Hashtags em destaque”.

As publicações dela ficam em cinco abas: “Publicações”, “Publicações e respostas”, “Mídia”, “Links” e “Artigos”. “Links” lista as
publicações que apontam para uma página da web. As duas primeiras começam com as publicações fixadas no perfil, marcadas como “Fixada”.

“Mais”, no fim do cabeçalho do perfil, começa com “Compartilhar”, que entrega o perfil a outro aplicativo pela folha de compartilhamento do seu dispositivo, ou copia o link dele quando o dispositivo não tem uma.

<!-- source: pinning-posts 2930b805ced4 -->
## Fixando publicações

Para fixar uma das suas publicações no seu perfil, escolha “Fixar no perfil” em “Mais” nela; “Desafixar do perfil” no mesmo lugar desfaz isso. Você pode fixar até cinco publicações: para fixar outra, desafixe uma antes. Publicações “Direta” não podem ser fixadas.

<!-- source: featuring-hashtags 1b48d37a2ca8 -->
## Destacando hashtags

“Hashtags em destaque”, em “Perfil e privacidade” nas configurações, coloca até dez hashtags no seu perfil, cada uma com quantas das
suas publicações a usam: veja [Hashtags em destaque](following.md#featured-hashtags).

<!-- source: marking-the-account-as-a-bot 8165160ac01f -->
## Marcando a conta como bot

Ative “Marcar esta conta como bot”, em “Seu perfil” nas configurações de “Perfil e privacidade”, para uma conta da qual um programa
publica. “Bot” então aparece ao lado do nome dela.

<!-- source: showing-your-badges 730aa3da93a3 -->
## Mostrando seus selos

Os moderadores de um servidor podem dar selos a uma conta. “Selos”, em “Perfil e privacidade” nas configurações, lista os seus, quando você
tem algum, com uma chave para cada um (“Mostrar ...”): um selo aparece ao lado do seu identificador no seu perfil enquanto estiver ativado.

<!-- source: approving-who-follows-you bb06b340dc1e -->
## Aprovando quem segue você

Ative “Exigir aprovação para seguir você”, em “Seguindo e seguidores”, e as pessoas pedem para seguir você em vez de
seguir de imediato: você aprova ou recusa cada pedido (veja [Seguindo](following.md#following)). Desativar isto
não aprova os pedidos que já estão esperando.

“Quem pode ver suas listas de seguindo e seguidores”, na mesma seção, é explicado em
[Seguindo](following.md#following).

<!-- source: choosing-how-your-account-is-found 34f670577bf0 -->
## Escolhendo como sua conta é encontrada

A seção “Como sua conta é encontrada” tem quatro chaves:

- **“Aparecer em sugestões e na busca por nome”**: quando ativada, o servidor pode sugerir sua conta a outras pessoas, e a busca
  a encontra pelo nome. Quando desativada, ela fica fora das sugestões, e só quem segue você a encontra pelo nome
  ([Buscando pessoas](search.md#searching-for-people)).
- **“Incluir seu perfil e suas publicações públicas na busca”**: quando ativada, os mecanismos de busca podem listar seu perfil e suas publicações
  públicas, e a busca de publicações deste servidor, onde houver uma, pode mostrar suas publicações. Alguns servidores dizem aos mecanismos de busca para não
  listar nenhuma conta; sua escolha ainda decide a busca de publicações deste servidor e é enviada a outros servidores, que
  podem usá-la na própria busca.
- **“Recusar treinamento e uso por IA”**: quando ativada, suas páginas neste servidor dizem aos rastreadores de IA para não treinar com elas nem usá-las.
  Outros servidores e seus arquivos de mídia não levam isso. Um servidor que já recusa o treinamento de IA para todas as
  contas diz isso, e a chave então acrescenta o uso por busca e assistentes de IA; um servidor que recusa os dois para todas as
  contas mostra a chave ativada, e ela não pode ser alterada.
- **“Oferecer um feed Atom das suas publicações públicas”**: veja
  [Seguindo em um leitor de feeds](following.md#following-in-a-feed-reader).

Cada chave é salva assim que você a muda, assim como as hashtags em destaque e os selos.
