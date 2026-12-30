<!-- source: signing-up-and-signing-in 9e2d1303756d -->
# Cadastro e login

Como criar uma conta em um servidor da mycroblog, um servidor que roda `my`, e entrar nela. Cada servidor é administrado
pelos seus próprios operadores, então o que um servidor oferece (quem pode se cadastrar, quais linhas do tempo os
visitantes podem ler, se o chat de voz está ativo) depende deles. A página “Sobre” do servidor e os documentos que ele
linka no cadastro informam as regras dele; este guia descreve apenas como o `my` se comporta.

Em um celular ou tablet, comece por [obter o app para celular](app-and-display.md#getting-the-mobile-app).

<!-- source: creating-an-account 6f66cdf29cd2 -->
## Criando uma conta

Escolha “Cadastrar-se” na navegação (ou “Criar conta” na página de entrada). O formulário pede:

- **Nome de usuário**: letras (a-z), dígitos e sublinhados. Seu identificador é `@username@this-server`, e você não pode mudar o nome de usuário depois.
- **Endereço de e-mail**: você entra com ele.
- **Senha**: o formulário mostra o tamanho permitido abaixo do campo.
- **Código de convite**, quando o servidor pede um ou aceita um.
- **Por que você quer entrar? (opcional)**, quando o servidor analisa as contas novas.
- Uma caixa para confirmar que você leu os termos e as políticas do servidor, quando o servidor publica algum.

Quais desses campos você vê depende de como o servidor aceita contas novas:

| O servidor | O que você faz |
| --- | --- |
| É aberto | Cadastre-se. Um código de convite é opcional. |
| Analisa as contas novas | Cadastre-se e diga por que quer entrar. Um moderador aprova a conta antes de você poder usá-la. Um código de convite permite usar a conta na hora. |
| Aceita apenas convites | Informe o código de convite que você recebeu, ou abra o link de convite, que o preenche. |
| É fechado | A página diz que o servidor não está aceitando contas novas. |
| Registra apenas por provedores de login | Você se cadastra com um provedor que o servidor oferece (por exemplo “Entrar com GitHub”) em vez de uma senha. |

Se o servidor envia e-mail, ele envia um link para confirmar seu endereço de e-mail. Abra-o e escolha “Confirmar e-mail”.
Até a conta ser aprovada e o endereço ser confirmado, você pode entrar, mas só vê o que está esperando
(“Sua conta ainda não está pronta”).

Depois do cadastro, uma etapa de boas-vindas pede um nome de exibição e um avatar, ambos opcionais (“Pular por enquanto”); enquanto você não segue ninguém, sua
linha do tempo inicial mostra as pessoas que o servidor sugere, se ele sugerir alguma.

<!-- source: signing-in ff14acb9b08d -->
## Entrando

Escolha “Entrar” na navegação. O cliente web envia você à página de login do servidor e traz você de volta já conectado.
Nessa página você pode:

- Informar seu endereço de e-mail e sua senha.
- Escolher “Entrar com uma chave de acesso”, depois de ter [adicionado uma chave de acesso](security.md#adding-a-passkey).
- Escolher um botão em “Ou entre com”, quando o servidor oferece provedores de login e você
  [vinculou uma conta](security.md#linking-an-account-of-a-login-provider) desse provedor.
- Escolher “Esqueceu a senha?” para receber um link que define uma nova senha. Definir uma nova senha desconecta você em todos os lugares. Um servidor que não envia e-mails não consegue enviar o link: peça aos administradores dele.

O código QR no rodapé da página é para o app móvel: escaneie-o com o app, e o app abre o login deste servidor sem que você digite o endereço dele. O código contém apenas o nome do servidor.
Se você não tem o app, “Ainda não tem o app? Veja o site dele”, abaixo do código, leva à página sobre ele.

Se você ativou a autenticação em duas etapas, a página então pede um código (
[Entrando com um código](security.md#signing-in-with-a-code)). Depois de muitas tentativas erradas, a página faz você esperar alguns minutos e
informa quanto tempo.

<!-- source: an-account-that-cannot-be-used-yet 8e6bc1791f14 -->
### Uma conta que ainda não pode ser usada

Depois de entrar, você pode ver uma página no lugar do aplicativo:

- Seu cadastro está aguardando a aprovação de um moderador, ou não foi aprovado.
- Você precisa confirmar seu endereço de e-mail. “Enviar o link de novo” envia um novo link.
- Sua conta está restrita por um moderador. A página lista as ações em vigor e permite contestar uma vez (“Contestar esta ação”). As mesmas ações aparecem em “Status da conta” nas configurações.
- Você desativou a conta. “Reativar sua conta” a traz de volta até a data em que ela seria excluída; “Excluir conta” a exclui na hora.

<!-- source: signing-out d7507a874e5d -->
## Saindo

Escolha “Sair…”, a última linha das configurações, e confirme com “Sair”. Isso encerra a sessão deste navegador; seus outros
navegadores e apps continuam conectados. Para sair dos seus outros navegadores, veja
[Saindo de outros navegadores](security.md#signing-out-other-browsers).

<!-- source: settings 8da7febba30d -->
## Configurações

“Configurações” na navegação abre as configurações, em quatro grupos. Algumas entradas aparecem apenas onde se aplicam.

- “Geral”: “Perfil e privacidade” ([Seu perfil](profile.md)); “Exibição e publicação” ([O app e sua aparência](app-and-display.md));
  “Atalhos de teclado”, que ativa ou desativa os atalhos com teclas de caracteres neste dispositivo e permite escolher a tecla de cada um; “Notificações” ([Notificações](notifications.md)); “Chats de voz que você criou” (
  [Chat de voz](voice-chat.md#hosting)); “Lembretes de eventos” ([Eventos](events.md#organizing-an-event)); “Emojis personalizados”
  ([Pedindo emojis personalizados](custom-emoji.md)); e “Planos de apoio e gorjetas” (
  [Apoiando seu servidor](supporters.md)).
- “Pessoas e filtros”: “Bloqueios, silenciados e hashtags”, que lista as contas que você bloqueia e silencia, os servidores que você silencia
  e as hashtags que você segue, cada uma com o botão que desfaz a ação ([Bloquear e silenciar](safety.md)); e “Filtros de palavras-chave”
  ([Filtros de palavras-chave](keyword-filters.md)).
- “Acesso e segurança”: “Segurança” ([Mantendo sua conta segura](security.md)); “Apps” e “Convites”
  ([Apps, convites e seus dados](apps-and-data.md)).
- “Conta”: “Conta e dados”, que reúne “Status da conta”
  ([Quando um moderador age sobre a sua conta](reporting.md#when-a-moderator-acts-on-your-account)), seus dados e publicações,
  e a mudança, a desativação ou a exclusão da conta ([Mudando sua conta](moving-your-account.md)).
