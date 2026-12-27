<!-- source: apps-invites-and-your-data 0e80df3af27d -->
# Apps, convites e seus dados

“Apps” e “Convites”, em “Acesso e segurança” nas configurações, listam os apps que podem usar sua conta e os
convites que você criou. “Conta e dados”, em “Conta”, reúne seus dados e o que acontece com a conta.

<!-- source: allowing-an-app-to-use-your-account 7577fe7bbd20 -->
## Permitindo que um app use sua conta

Um app de outro desenvolvedor, como um cliente para o seu celular ou um serviço que publica por você, pede a sua permissão
por meio deste servidor. A página “Permitir que … use sua conta” diz de onde o app vem e o site que ele
declarou; um app que não seja o do próprio servidor traz “Este servidor não verificou este app. O nome dele é uma afirmação do próprio
app.” Ela lista as permissões que o app pede em três grupos, das mais pesadas para as mais leves: “Permissões que merecem sua
atenção” (por exemplo “Pode ler suas mensagens diretas” ou “Pode publicar, editar e excluir publicações como você”), “Permissões
que alteram coisas” e “Permissões que apenas leem”. “Permitindo como” indica a sua conta.

“Negar” e “Permitir” esperam alguns segundos depois que a página abre, para que você leia primeiro o que o app pede. Se a página
avisar que o acesso vai para um endereço que qualquer app no seu dispositivo pode reivindicar, permita apenas se você começou isso a partir desse app.

<!-- source: seeing-and-revoking-the-apps-you-allowed fe9937196272 -->
## Vendo e revogando os apps que você permitiu

“Apps autorizados”, em “Apps”, lista todos os apps que podem usar sua conta, com a origem de cada um e quando ele usou sua
conta pela última vez. “O app web deste servidor” é um deles. Abra um app para ver quando você o permitiu e as
permissões que ele tem, nos mesmos grupos de quando você o permitiu.

“Revogar”, em “Revogar acesso” nessa página, interrompe o app na hora: ele não pode mais ler nem alterar nada com a sua
conta. Para usá-lo de novo, permita-o novamente a partir do app. Revogar o app web do próprio servidor faz você sair de todos os navegadores,
inclusive este.

<!-- source: registering-an-app-of-your-own c639fd7ea9a4 -->
## Registrando um app seu

“Seus apps” reúne os apps que você registrou para um bot, um script ou um cliente seu. Escolha “Registrar um app” e
preencha:

- **Nome**, exibido na página em que as pessoas permitem o app, e um **Site** opcional.
- **URIs de redirecionamento**, uma por linha: os endereços para os quais o servidor pode devolver o navegador depois que alguém permite o app.
- **Escopos**, separados por espaços, como `read write:statuses`: o máximo que o app pode pedir. Um app não pode ter
  `admin`, `admin:read`, `admin:write` nem `write:supporters`.
- **Tipo**: “Confidencial” para um app que consegue guardar um segredo, como um servidor ou um bot, ou “Público” para um que não consegue,
  como um app em um celular ou em um navegador. Você não pode alterá-lo depois.

A página então mostra o “ID do cliente” do app e, para um app confidencial, o “Segredo do cliente”, que é mostrado só desta
vez: copie-o e guarde em um lugar seguro. Você pode registrar até 25 apps. Alguns servidores desativam o registro de apps; os
apps já registrados continuam funcionando.

<!-- source: managing-an-app-you-registered 9ac37b61c8e7 -->
## Gerenciando um app que você registrou

Abra o app em “Seus apps”:

- **Credenciais**: o “ID do cliente” dele e, para um app confidencial, “Gerar um novo segredo”: o segredo antigo para de funcionar
  imediatamente, e o app precisa do novo para renovar seus tokens. Os tokens que ele já tem continuam funcionando.
- **Emitir token**: um token de acesso e um token de atualização do app para a sua própria conta, sem a página que permite
  um app, para um bot ou um script. Você escolhe os escopos do token dentro dos do app; a página diz por quanto tempo o token de
  acesso funciona, e o token de atualização recebe um novo par uma vez. Um escopo de permissão como `admin:manage_invites` só pode estar em
  um token emitido aqui ou concedido por uma política de confiança, e só para uma permissão que a sua conta tem.
- **Políticas de confiança OIDC**: quais jobs no GitHub Actions, no GitLab CI ou em outra plataforma recebem um token do app para a sua própria conta, sem precisar guardar nenhum segredo. “Adicionar política de confiança” define quais jobs e os escopos que eles recebem. Quem puder executar um desses jobs pode agir como você com esses escopos até você excluir a política de confiança, o que encerra os tokens dela imediatamente. A página dela mostra as tentativas recentes e por que uma delas foi recusada.
  [Como um job recebe seu token](../developers/authentication.md#automations-without-a-stored-secret).
- **Configurações do app**: “Salvar alterações” vale a partir da próxima vez que alguém permitir o app; os tokens já emitidos mantêm
  os escopos deles.
- **Excluir app**: todos os tokens do app param de funcionar imediatamente, inclusive para as outras pessoas que o permitiram.

Quando os administradores do servidor desativam um app, a página dele diz isso: os tokens dele param de funcionar para sempre e, até
o ativarem de novo, ninguém pode permiti-lo e ele não recebe novos tokens. Você ainda pode alterar as configurações dele ou excluí-lo e
gerar um novo segredo para um app confidencial.

<!-- source: inviting-people 39cdaf1d5502 -->
## Convidando pessoas

“Convites” cria links que permitem às pessoas criar uma conta neste servidor. Quem pode criá-los depende do servidor:
todos, ou só algumas contas. Ninguém pode enquanto o servidor não aceita novas contas, nem uma conta cujo
cadastro ainda não foi aprovado ou que uma ação de moderador impede disso. Um servidor administrado por uma só pessoa não tem
convites. Quando você não pode, o menu não lista “Convites”, e a página dele diz por quê.

Escolha “Criar convite” e escolha:

- **Pessoas que podem se cadastrar** com ele, até o número que o servidor permite.
- **Vale por**: por quanto tempo ele funciona, até o máximo que o servidor permite.

O formulário começa em uma pessoa e sete dias, ou menos onde o servidor permite menos. Você só pode ter ao mesmo tempo tantos
convites utilizáveis quantos o servidor permite; “Convites” diz quantos mais você pode criar.

A página do novo convite mostra o “Link do convite”: escolha “Copiar link” e envie à pessoa que você convida. Ela também pode
digitar o código dele na página de cadastro.

<!-- source: what-the-invited-person-sees bca8f41bae94 -->
## O que a pessoa convidada vê

O link abre a página de cadastro com o código do convite preenchido (
[Criando uma conta](signing-in.md#creating-an-account)). Em um servidor que analisa as contas novas, uma conta criada com um convite
pode ser usada na hora. Um convite só funciona enquanto você pode criar convites: quando você não pode mais, ele diz “Inutilizável
enquanto você não pode criar convites”, e volta a funcionar, até expirar, quando você puder.

<!-- source: revoking-an-invite 8d8d1f2c5e19 -->
## Revogando um convite

“Seus convites” lista seus convites, do mais novo ao mais antigo, cada um com o código, o estado (“Utilizável até …”, “Revogado”,
“Expirou em …” ou “Esgotado”) e quantas vezes foi usado. Abra um e escolha “Revogar convite” e depois “Revogar”: o
link e o código dele param de funcionar imediatamente, para sempre. As pessoas que se cadastraram com ele mantêm as contas.

<!-- source: your-account-and-data 4d977df647d2 -->
## Sua conta e seus dados

“Conta e dados” reúne:

- “Status da conta”: as ações dos moderadores sobre a sua conta (
  [Quando um moderador age sobre a sua conta](reporting.md#when-a-moderator-acts-on-your-account)).
- Em “Dados e publicações”, “Exportar”: um arquivo da sua conta e arquivos CSV do que você segue, bloqueia, silencia e
  salva; e “Importar” desses arquivos ([Levando quem você segue com você](moving-your-account.md#taking-your-follows-with-you)).
- “Excluir publicações antigas automaticamente” ([Excluindo publicações antigas automaticamente](posting.md#deleting-old-posts-automatically)).
- “Aliases”, a mudança para outra conta e a desativação ou exclusão desta conta ([Mudando sua conta](moving-your-account.md)).
