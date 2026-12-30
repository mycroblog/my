<!-- source: voice-chat 2989ac98eeaa -->
# Chat de voz

O chat de voz permite que as pessoas de um servidor conversem em salas. Os operadores do servidor decidem se o chat de
voz está ativo: quando está desativado, “Chat de voz” não aparece na navegação e a página diz “Este servidor não oferece
chat de voz”. Só as pessoas com uma conta no servidor podem entrar nas salas dele, e para entrar é preciso um navegador
que suporte chamadas, em uma conexão segura (HTTPS).

<!-- source: finding-and-joining-a-room 3a4b5af9249d -->
## Encontrando e entrando em uma sala

Escolha “Chat de voz” na navegação. “Salas abertas” lista as salas que você pode ver, cada uma com seu anfitrião e com quantas pessoas estão nela. Uma sala aparece ali somente enquanto estiver aberta. Uma sala também pode ter um link em uma publicação ou em uma página de hashtag.

Abra uma sala e escolha “Entrar”. Se você puder falar, os controles da chamada então oferecem “Falar”, que também liga seu microfone. Seu navegador pede permissão para usar o microfone na primeira vez; se você recusou, permita nas configurações do site no navegador.
Ao entrar, seu nome fica listado para todos que podem ver a sala. Você pode estar em uma sala de cada vez: entrar em outra sala tira você da primeira (“Mudar para cá”).
Quando alguém que você bloqueia ou silencia está na sala, a página avisa antes de você entrar e enquanto você está nela, mas não diz quem nem quantos. Você ainda pode entrar, e a voz dessa pessoa não é desligada para você.

Em uma sala, as pessoas são “Quem fala” ou “Quem ouve”, e os papéis são Anfitrião, Coanfitrião, Falante e Ouvinte. Enquanto você fala, “Silenciar” desliga seu microfone e “Ativar o som” o liga de novo. “Levantar a mão” pede a palavra quando a sala não permite que todos falem, e “Sair” permite que você vá embora. Uma linha acima dos controles informa que sua mão está levantada, que agora você pode falar ou que sua mão foi recusada. “Parar de falar”, ao selecionar você mesmo entre quem fala, torna você ouvinte de novo.

Em “Som”, entre os controles, você escolhe o microfone e a saída de som, quando o navegador permite que a página a escolha. Enquanto você fala, uma barra ao lado de “Silenciar” mostra com que volume o microfone ouve você. Quem não pode falar e não está com a mão levantada vê ali apenas a saída de som. “Otimização do microfone” é o que o navegador faz com a sua voz antes que outras pessoas a ouçam: “Reduzir o ruído de fundo”, “Ajustar o volume automaticamente” e “Reduzir o eco”. Se a sua voz estiver abafada, desative “Reduzir o ruído de fundo”. Use fones de ouvido quando “Reduzir o eco” estiver desativado; caso contrário, outras pessoas podem ouvir a própria voz. Suas escolhas ficam salvas neste dispositivo. Um headset Bluetooth também pode soar abafado enquanto o microfone dele está em uso; experimente outro microfone.

Em um celular ou tablet, uma chamada no navegador ou no app web instalado termina quando você muda para outro app ou bloqueia a tela. Mantenha a página aberta durante a chamada. A primeira chamada no dispositivo avisa você disso. No [app para celular](app-and-display.md#getting-the-mobile-app), a chamada continua.

Se sua conexão cair, a chamada mostra “Reconectando…”. Uma chamada também termina quando você entra na mesma sala por outro dispositivo, quando um anfitrião remove você ou quando um bloqueio se interpõe entre você e o anfitrião ou um coanfitrião: a sala então diz apenas que você não pode mais estar nela.

<!-- source: starting-a-room 05c5660e3c16 -->
## Abrindo uma sala

“Abrir uma sala”, no fim da lista de salas, aparece para as pessoas que os operadores do servidor permitem que organizem salas.
O formulário pede:

- **Nome**, e um **Ícone** e uma **Descrição** opcionais.
- **Hashtags**: a sala aparece nas páginas das hashtags dela.
- **Quem pode ver a sala**: “Todos neste servidor”, “Seus seguidores”, “Pessoas que você segue”, “Pessoas que você segue e que seguem você de volta” ou “Apenas pessoas convidadas”.
- **Quem pode falar sem pedir**: “Todos na sala”, “Seus seguidores”, “Pessoas que você segue”, “Pessoas que você segue e que seguem você de volta” ou “Apenas pessoas autorizadas a falar”.
- **Publicação inicial**: uma publicação com o link da sala, para todos neste servidor ou apenas para seus seguidores, oferecida para
  uma sala que um deles pode ver. O texto dela começa com o nome da sala, e você pode alterá-lo.
  Em um servidor de uma só pessoa, a publicação sobre uma sala para todos neste servidor é para seus seguidores.

“Abrir e entrar” abre a sala, e você entra nela como anfitrião. “Gerenciar a sala”, no topo da sala, leva a
“Configurações da sala”, que a edita depois, e a “Convites”, onde você convida uma pessoa do seu servidor como ouvinte ou
palestrante; ela recebe uma notificação e pode ver a sala a partir daí, até você revogar o convite.

<!-- source: hosting f3fb68eee30b -->
## Organizando

O anfitrião e os coanfitriões gerenciam a sala. Selecionar um participante abre o que você pode fazer com ele: “Deixar falar” (o que também atende a uma mão levantada) ou “Recusar a mão levantada”, “Tornar ouvinte”, “Desligar o microfone” e “Remover da sala…”; o anfitrião também tem “Tornar coanfitrião”, “Remover como coanfitrião” e “Tornar anfitrião…”. Uma pessoa que você remove não pode ver a sala nem entrar nela de novo.

As mãos levantadas também aparecem acima dos controles, a primeira levantada em primeiro lugar, cada uma com “Permitir” e “Recusar”; “Mais 2” mostra as outras. Quem você deixa falar passa a ser quem fala ao tocar em “Falar”. Um som curto avisa o anfitrião e os coanfitriões de uma mão levantada, mesmo em outra página do app; desative-o neste dispositivo com “Tocar um som quando alguém levantar a mão” em “Som”. Enquanto você está em outra página, a barra da chamada informa quantas mãos estão levantadas.

Os coanfitriões também convidam pessoas; apenas o anfitrião altera as configurações ou encerra a sala.

Quando o anfitrião sai enquanto outras pessoas estão na sala, ele escolhe quem será o próximo anfitrião, ou “Encerrar a sala para todos”. “Encerrar a sala…” em “Gerenciar a sala”, ou no fim de “Configurações da sala”, a encerra para todos de uma vez. Uma sala também termina quando todos saem, quando o anfitrião é desconectado, quando ela atinge o limite de tempo do servidor ou quando um moderador a encerra. “Chats de voz que você criou” nas configurações lista as salas que você organizou, quando cada uma abriu e terminou, e por quê.

<!-- source: notifications 85197d3e939c -->
## Notificações

Você recebe uma notificação quando alguém abre uma sala ou convida você para uma, a menos que tenha desativado essas
notificações em “Chats de voz” nas configurações de notificação.
