<!-- source: search d51a9db24d6f -->
# Buscar

Escolha “Buscar” na navegação. Ela encontra pessoas, hashtags e, em servidores com busca de publicações, publicações. Os resultados
aparecem enquanto você digita, em “Pessoas”, “Hashtags” e “Publicações”, cada tipo que encontrou algo. A busca é para quem
entrou na conta: os visitantes são convidados a entrar.

Antes de você digitar, ela mostra as pessoas que o servidor sugere (veja [Encontrando pessoas](following.md#finding-people)).

<!-- source: searching-for-people cc288bdbb1f2 -->
## Buscando pessoas

Digite o começo de um nome de usuário ou identificador, ou de uma palavra de um nome. A busca encontra as contas deste servidor e as
contas de outros servidores que este servidor já conhece. Nas contas deste servidor, qualquer parte do nome de usuário ou do
nome corresponde. São listadas até 20 contas, a correspondência mais próxima primeiro, cada uma com seu botão “Seguir”.

Contas que você bloqueia ou silencia, contas que bloqueiam você e contas suspensas ou desativadas não são encontradas. Uma pessoa
deste servidor que desativou “Aparecer em sugestões e na busca por nome” só é encontrada pelo nome de usuário inteiro, exceto
pelas pessoas que a seguem (veja [Escolhendo como sua conta é encontrada](profile.md#choosing-how-your-account-is-found)).

<!-- source: looking-up-an-account-of-another-server 086731e8092d -->
## Procurando uma conta de outro servidor

Para encontrar uma conta que este servidor ainda não conhece, digite o identificador dela, `@username@server`, ou cole o endereço do
perfil dela. A busca diz “Procurando ... no servidor dela…” e, quando a conta está lá, a lista primeiro; caso contrário, diz
“Nenhuma conta foi encontrada em .... Verifique o identificador.” Alguns servidores não procuram contas de outros servidores; eles encontram apenas
as contas que já conhecem.

A busca não abre uma publicação pelo endereço dela.

<!-- source: searching-hashtags d7f5c4198432 -->
## Buscando hashtags

Digite o começo de uma hashtag, com ou sem `#`. A busca lista até 20 hashtags, cada uma com quantas publicações a usam; uma
hashtag abre a página dela. Uma hashtag só é encontrada enquanto uma publicação “Pública”, para “Vizinhos” ou “Pública discreta” a usa.

<!-- source: searching-posts 23b5b23f1cb3 -->
## Buscando publicações

Os operadores de um servidor escolhem se ele tem busca de publicações. Quando tem, o campo diz isso (“Pessoas por nome ou
identificador, hashtags e publicações pelas palavras”), e “Publicações” lista as publicações que contêm todas as palavras que você digita, das mais novas
para as mais antigas. A busca olha o texto, o aviso de conteúdo e as descrições dos anexos da versão atual de uma
publicação. Como as palavras correspondem, em japonês por exemplo, depende do servidor. Quando você digita um identificador ou um
endereço, só contas são buscadas.

A busca encontra apenas:

- Publicações “Pública” e para “Vizinhos”, as das duas que o servidor escolhe buscar; nunca “Pública discreta”, “Somente
  seguidores” ou “Direta”, nem mesmo as suas (veja [Quem pode ver uma publicação](posting.md#who-can-see-a-post)).
- Publicações de autores que ativaram “Incluir seu perfil e suas publicações públicas na busca”
  ([Escolhendo como sua conta é encontrada](profile.md#choosing-how-your-account-is-found)), ou a mesma escolha no servidor
  deles. Se ela começa ativada em uma conta nova é escolha do servidor, então em alguns
  servidores a busca encontra poucas publicações até as pessoas a ativarem.
- Publicações que este servidor tem: a busca não traz publicações de outros servidores.

Publicações de contas e servidores que você bloqueia ou silencia, de contas que bloqueiam você e de contas que os moderadores limitaram
ou suspenderam ficam de fora.
