<!-- source: the-app-and-how-it-looks 8d2edbed6e27 -->
# O app e sua aparência

Em um celular ou tablet, use o app para celular. O cliente web de um servidor mycroblog funciona em qualquer navegador recente, em um computador ou em um celular, e também pode ser instalado como app. “Exibição e publicação”, nas configurações dele, escolhe o idioma, o fuso horário, a aparência, a ordem da navegação e com o que uma nova publicação começa.

<!-- source: getting-the-mobile-app bdc758e04d83 -->
## Obtendo o app para celular

O app da mycroblog para iPhone, iPad e Android é a melhor forma de usar a mycroblog em um celular ou tablet. Ele está na App Store e no Google Play: [o site do app](https://mobile.mycroblog.dev/) tem os links das duas lojas e informa de quais versões do sistema ele precisa.

- Ele reúne suas contas em vários servidores, e você escolhe com qual publicar.
- Um chat de voz continua enquanto você usa outros apps.
- As notificações push chegam sem adicionar um site à Tela de Início.

Entre com o endereço do seu servidor ou escaneie o código QR da página de login dele (veja [Entrando](signing-in.md#signing-in)). Os planos de apoio e as gorjetas não estão no app: abra o seu servidor em um navegador para usá-los.

<!-- source: installing-the-web-app f50edb44762b -->
## Instalando o app web

Onde você não usa o app para celular, como em um computador, instale o cliente web como app. Ele é instalado pelo navegador, a partir do endereço do servidor, e o restante desta página trata dele.

- **Em um iPhone ou iPad**: abra o servidor no Safari, escolha Compartilhar e depois Adicionar à Tela de Início.
- **Em um celular Android**: abra o servidor no Chrome e escolha Adicionar à tela inicial, ou Instalar app, no menu dele.
- **Em um computador**: em um navegador que instala apps web, como o Chrome ou o Edge, escolha o botão de instalar na
  barra de endereço ou Instalar no menu.

O app assume o nome e o ícone do servidor e abre no primeiro lugar da sua navegação (sua linha do tempo inicial, a menos que o servidor a ordene de outra forma).

<!-- source: what-changes-once-it-is-installed f0846519da85 -->
## O que muda depois de instalado

O app instalado abre em uma janela própria, sem a barra de endereço e as abas do navegador. Onde o sistema mostra
selos, o ícone dele mostra quantas das suas notificações não foram lidas. Em um iPhone ou iPad, as notificações push só funcionam no
app instalado (veja [Escolhendo como elas chegam a você](notifications.md#choosing-how-they-reach-you)).

O resto funciona igual no navegador e no app instalado:

- **Offline**: depois que você entra na conta, o app guarda os próprios arquivos no dispositivo, então inicia mesmo quando o servidor não pode ser alcançado ou não
  responde em 3 segundos. Sem rede, ele diz “Você está offline. O que você vê pode estar desatualizado até que você se
  reconecte.”, e quando o servidor não responde, “O servidor não está respondendo. O que você vê pode estar desatualizado até que
  ele volte.” As imagens que você viu também ficam guardadas por um tempo. Sair da conta apaga o que o app guardou.
- **Atualizações**: quando o servidor tem uma versão mais nova do app, uma mensagem diz “Uma versão mais nova do app está pronta.”;
  “Atualizar” a carrega. Quando a sua versão não funciona mais com o servidor, a mensagem diz “Esta versão do app não
  funciona mais com o servidor. Atualize para continuar.” e fica até você atualizar.

<!-- source: choosing-the-language-and-the-time-zone ca9d6188dec1 -->
## Escolhendo o idioma e o fuso horário

Em “Idioma e região”:

- **“Idioma de exibição”**: “Igual ao navegador” ou um dos idiomas do app. Ele muda o app inteiro de uma vez,
  e também é usado para os e-mails e as notificações push enviados a você.
- **“Fuso horário”**: “Igual ao navegador” ou um fuso horário. O app mostra os horários nele, e você agenda publicações nele.

Esses dois ficam guardados com a sua conta, então todo dispositivo em que você entra os usa; “Igual ao navegador” segue o
navegador de cada dispositivo.

<!-- source: choosing-how-it-looks ba4b367387a9 -->
## Escolhendo a aparência

Em “Exibição”:

- **“Claro ou escuro”**: “Igual ao dispositivo”, “Claro” ou “Escuro”. Fica guardado só neste dispositivo, não na sua conta,
  então cada dispositivo pode ter o seu.
- **“Reduzir movimento”**: “Igual ao dispositivo”, “Reduzir” ou “Não reduzir”. Reduzido, as telas mudam sem se mover, e GIFs e emojis personalizados animados ficam parados, exceto enquanto o ponteiro está sobre a publicação; o avatar, a imagem de cabeçalho e os emojis de um perfil continuam se movendo. Como “Claro ou escuro”, fica guardado só neste dispositivo.
- **“Imagens e vídeos nas publicações”**: “Grande” ou “Pequeno”, que mostra cada um como um bloco pequeno que abre ao ser pressionado. Como “Claro ou escuro”, fica guardado só neste dispositivo.
- **“Prévias de links nas publicações”**: “Grande” ou “Pequena”, o tamanho do cartão que mostra um link em uma publicação.
- **“Manter o formulário de publicação nas linhas do tempo”**: em um tablet ou computador, o formulário de publicação fica no topo do Início, das listas e das outras linhas do tempo, também enquanto você lê mais abaixo. Em um celular, nada muda. Fica desativado até você ativar, e é guardado só neste dispositivo.

<!-- source: ordering-the-navigation 1fc5d0b56799 -->
## Ordenar a navegação

Em “Navegação”, “Ordem da navegação” lista os lugares da navegação e a linha “A partir daqui, no menu”. Mova um lugar arrastando a alça dele ou com “Mover para cima” e “Mover para baixo”. Os lugares acima da linha ficam sempre à vista, na barra lateral ou como abas de um celular (um celular tem cinco; “No menu no celular” marca o restante); os lugares abaixo dela ficam no menu. A navegação acompanha na hora.

A ordem fica guardada neste dispositivo, para a sua conta. Enquanto você não a mudar, e em outros dispositivos, a navegação segue o padrão do servidor. “Voltar ao padrão do servidor” volta a ele.

<!-- source: choosing-what-a-new-post-starts-with c225657ca399 -->
## Escolhendo com o que uma nova publicação começa

Em “Novas publicações”, uma nova publicação começa com:

- **“Quem pode ver”**: “Pública”, “Vizinhos”, “Pública discreta” ou “Somente seguidores” (veja
  [Quem pode ver uma publicação](posting.md#who-can-see-a-post)).
- **“Idioma da publicação”**: “Igual ao idioma de exibição” ou outro idioma.
- **“Exigir descrição da mídia”**: quando ativada, a mídia precisa de uma descrição antes de você publicá-la. Em um servidor que exige
  uma descrição para toda mídia, ela fica sempre ativada.

Em “Quem pode responder, impulsionar e citar”, “Quem pode responder”, “Quem pode impulsionar” e “Quem pode citar” aceitam as mesmas escolhas de
uma publicação avulsa (veja [Quem pode responder, impulsionar e citar](posting.md#who-can-reply-boost-and-quote)). Você pode mudar tudo
isso em cada publicação.

Em “Linhas do tempo”, “Idiomas a mostrar” e “Mostrar novas publicações assim que chegam” mudam o que suas linhas do tempo mostram (veja
[Linhas do tempo](following.md#timelines)).

Cada escolha é salva assim que você a faz: a linha abaixo do nome dela diz “Salvo” ou “Não foi possível salvar.” com
“Tentar novamente”.
