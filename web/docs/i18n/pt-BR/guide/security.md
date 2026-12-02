<!-- source: keeping-your-account-secure a4d565fdc86a -->
# Mantendo sua conta segura

“Segurança”, em “Acesso e segurança” nas configurações, reúne as formas de entrar e os navegadores em que você está conectado:
“Login” (sua senha e a autenticação em duas etapas), “Chaves de acesso”, “Contas vinculadas” e “Navegadores conectados”.
Como entrar em si está em [Cadastro e login](signing-in.md#signing-in).

<!-- source: confirming-its-you 64b6e9a16e79 -->
## Confirmando que é você

Alterar, definir ou remover sua senha, adicionar uma chave de acesso e vincular uma conta primeiro pedem que você “Confirme que é
você”. Digite sua “Senha atual” e escolha “Confirmar”, escolha “Usar uma chave de acesso” ou escolha “Continuar com” um dos
serviços que você vinculou: você entra lá de novo, volta à mesma página e refaz o que tinha começado, desta vez
sem ser perguntado. “Usar minha senha”, “Usar uma chave de acesso” e “Continuar com …” alternam
entre as formas que a sua conta tem.

<!-- source: changing-your-password 54e3fd93c121 -->
## Alterando sua senha

Escolha “Senha” em “Login”. Digite a “Nova senha”, de 8 a 128 caracteres, e escolha “Alterar senha”.
Isso faz você sair dos seus outros navegadores e apps; suas chaves de acesso e a autenticação em duas etapas continuam como estão. Um
servidor que envia e-mails avisa você quando sua senha é alterada ou removida.

Se você esqueceu sua senha, “Esqueceu a senha?” na página de login envia um link que define uma nova ([Entrando](signing-in.md#signing-in)).

<!-- source: setting-a-password-or-removing-it e4d56de58e2a -->
## Definindo uma senha ou removendo-a

Uma conta que não tem senha, por exemplo uma criada com um provedor de login, mostra “Não definida” em “Senha”.
Abra-a e escolha “Definir uma senha”: funciona como alterar uma.

“Remover senha” permite entrar apenas com suas chaves de acesso e contas vinculadas. Ela é oferecida enquanto você tem uma chave de acesso
ou uma conta vinculada para entrar; caso contrário, a linha diz que sua senha é a sua única forma de entrar. Você
confirma que é você com uma chave de acesso ou uma conta vinculada, não com a senha, e removê-la faz você sair dos seus
outros navegadores e apps. Para ter uma senha de novo, escolha “Definir uma senha” ou “Esqueceu a senha?” na página de
login.

Alguns servidores permitem entrar apenas com um provedor de login. Neles, você não pode definir uma senha nem adicionar uma chave de acesso (“Neste
servidor, você entra somente com outro serviço”), mas ainda pode remover as que você tem.

<!-- source: adding-a-passkey 561b23787bb2 -->
## Adicionando uma chave de acesso

Uma chave de acesso permite entrar com o bloqueio de tela do seu dispositivo (uma impressão digital, seu rosto ou um PIN) no lugar de uma senha.
Escolha “Adicionar uma chave de acesso” em “Chaves de acesso”, dê a ela um “Nome” que a distinga das suas outras chaves de acesso, como o dispositivo em que
ela está (até 64 caracteres), e escolha “Adicionar uma chave de acesso”. Depois de você confirmar que é você, seu navegador pede que você crie
a chave de acesso. Você pode ter até 20 chaves de acesso.

Cada chave de acesso é listada pelo nome, com o dia em que foi adicionada. Depois, escolha “Entrar com uma chave de acesso” na página
de login. Se a autenticação em duas etapas está ativada, você ainda digita um código depois da chave de acesso.

<!-- source: removing-a-passkey a20cc8499f98 -->
## Removendo uma chave de acesso

Escolha “Remover” ao lado da chave de acesso e confirme. Você não pode mais entrar com ela; a chave de acesso continua no seu dispositivo
até você excluí-la lá. O servidor se recusa a remover sua última chave de acesso quando você não tem senha nem conta vinculada
para entrar.

<!-- source: turning-on-two-factor-authentication edc1da7f9147 -->
## Ativando a autenticação em duas etapas

Com a autenticação em duas etapas ativada, seja qual for a forma de entrar, você digita em seguida um código de seis dígitos de um app
autenticador no seu celular ou computador. Enquanto ela está desativada, o topo de “Segurança” diz “A autenticação em duas etapas está desativada”: escolha
“Ativar”.

1. Escaneie o código QR com seu app autenticador ou digite nele a “Chave de configuração” manualmente (“Copiar” copia a chave).
2. Digite o “Código de autenticação” que o app mostra agora e escolha “Ativar”.
3. Seus 10 “Códigos de recuperação” são mostrados, só desta vez. Cada um permite entrar uma vez quando você não puder usar seu app
   autenticador. Escolha “Copiar”, guarde-os em um lugar seguro e escolha “Concluir”.

“Autenticação em duas etapas” então aparece em “Login”, com o dia em que você a ativou.

<!-- source: signing-in-with-a-code 017f8d663296 -->
## Entrando com um código

Depois da sua senha, chave de acesso ou conta vinculada, a página de login pede o “Código de autenticação”. Digite o código
que seu app autenticador mostra agora, ou um dos seus códigos de recuperação, e escolha “Verificar”. Um código vale uma vez. Se você demorar
mais de cinco minutos, o login recomeça (“Entrar novamente”).

<!-- source: making-new-recovery-codes 0ee2db151cb2 -->
## Gerando novos códigos de recuperação

A linha “Autenticação em duas etapas” diz quantos códigos de recuperação restam quando restam três ou menos. Abra-a e escolha
“Gerar novos códigos”, e então digite um código do seu app autenticador ou um código de recuperação que você não usou. Você recebe 10 novos
códigos, e os antigos deixam de funcionar.

<!-- source: when-you-have-neither-your-app-nor-your-recovery-codes e96c6e99b35a -->
## Quando você não tem nem o app nem os códigos de recuperação

Você não consegue entrar sozinho. Fale com os administradores do servidor: quando tiverem certeza de que a conta é sua, eles podem
remover a autenticação em duas etapas dela, e você entra sem código. Ative-a de novo depois.

<!-- source: turning-off-two-factor-authentication 410c19fd8190 -->
## Desativando a autenticação em duas etapas

Abra “Autenticação em duas etapas” em “Login”, escolha “Desativar” em “Desativar a autenticação em duas etapas” e
digite um código do seu app autenticador ou um código de recuperação que você não usou.

<!-- source: linking-an-account-of-a-login-provider f7196c25e26b -->
## Vinculando uma conta de um provedor de login

Quando o servidor oferece provedores de login, “Contas vinculadas” os lista. Escolha “Vincular” ao lado de um, confirme que é você e
entre nesse serviço: você volta para “Segurança”, que diz “Sua conta do … foi vinculada”. Você então entra com
“Entrar com …” na página de login e pode confirmar que é você com esse serviço. Você vincula uma conta de cada
serviço, e uma conta do serviço que está vinculada a outra pessoa neste servidor não pode ser vinculada de novo.

Uma conta vinculada cujo serviço o servidor não oferece mais diz “Este serviço não pode ser usado para entrar agora”.

<!-- source: unlinking-an-account 2234958b4dc4 -->
## Desvinculando uma conta

Escolha “Desvincular” e confirme. Você não pode mais entrar com ela, e pode vinculá-la de novo depois. Você sempre mantém uma
forma de entrar: o servidor se recusa a desvincular sua última conta vinculada quando você não tem senha nem chave de acesso. Em um
servidor onde você entra apenas com provedores de login, você não pode desvincular sua última conta de um provedor que ele oferece.

<!-- source: signing-out-other-browsers 348a89c658dc -->
## Saindo de outros navegadores

“Navegadores conectados” lista cada navegador conectado à sua conta: o navegador e o sistema, “Este navegador” para o
que você usa, quando e de qual endereço ele entrou e quando foi usado pela última vez. “Sair” ao lado de um navegador faz com que ele
precise entrar de novo para usar sua conta; “Sair de todos os outros” faz isso com todos os navegadores, exceto este. Sua senha,
a autenticação em duas etapas e os apps continuam como estão.

Se você não reconhece um login, saia desse navegador, altere sua senha e verifique quais apps podem usar sua
conta (“Verificar seus apps”, veja
[Apps, convites e seus dados](apps-and-data.md#seeing-and-revoking-the-apps-you-allowed)).
