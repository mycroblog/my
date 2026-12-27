<!-- source: events f9b49d649309 -->
# Eventos

Los eventos permiten a las personas de un servidor organizar una reunión: una fecha, un lugar de encuentro y quién va a asistir. Los eventos permanecen en el servidor
que los aloja: solo pueden verlos o unirse a ellos las personas con una cuenta en él, y nunca se envían a otros servidores.

<!-- source: finding-events aad251dc685d -->
## Encontrar eventos

Elige «Eventos» en la navegación. «Próximos eventos» muestra los eventos que puedes ver, los más cercanos primero. En pantallas anchas,
«Próximamente» en la columna lateral muestra los siguientes, y un perfil muestra los eventos que organiza esa persona. Nadie recibe
una notificación de un evento nuevo: te enteras de uno por estas listas, por una invitación o por un enlace que alguien comparte.

Cada evento muestra su fecha en tu zona horaria. Cuando el evento está en otra zona horaria, a continuación aparece su hora local y el lugar
que da nombre a esa zona horaria, como «sáb, 9:00 – 11:00 PM (Tokio)». Un evento cuyos organizadores aún están eligiendo
entre varias fechas candidatas dice «Fecha por decidir».

<!-- source: answering-an-event a582b3876b4b -->
## Responder a un evento

Abre un evento y elige «Asistiré», «Quizá» o «No asistiré» en «Tu respuesta». La respuesta se guarda al instante y
puedes cambiarla hasta que empiece el evento. Si respondes «Asistiré» o «Quizá», tu nombre aparece en la lista de «Asistentes», que
lee todo el que puede ver el evento. Cuando el evento tiene un aforo y está completo, todavía puedes responder «Quizá».

«Añadir al calendario (.ics)» guarda el evento como un archivo para importarlo en tu aplicación de calendario. Solo incluye los lugares que puedes
ver.

Hasta que empiece un evento, un bloqueo entre tú y su organizador o un coorganizador, sin importar quién bloqueó a quién, te saca de él: se retiran tu respuesta y tus votos sobre sus fechas, tu plaza queda libre y dejas de ver el evento. Recibes una notificación, sin motivo, salvo que el bloqueo lo hayas hecho tú. Desbloquear no recupera tu respuesta; puedes volver a responder si todavía ves el evento. Un bloqueo entre el organizador y un coorganizador también pone fin al rol de coorganizador, y entre dos coorganizadores, al de quien fue bloqueado.

Cuando alguien a quien bloqueas o silencias está entre los asistentes, o respondió a la encuesta de fechas, la página del evento lo indica sobre tu respuesta, pero no quién ni cuántas personas, y puedes responder igualmente. Cuando no se te puede mostrar a algunos asistentes, la página también lo indica, sin motivo.

<!-- source: choosing-a-date-together 9702b035d4d0 -->
## Elegir una fecha entre todos

Un evento cuya fecha aún no está fijada tiene una «Encuesta de fecha»: una tabla con las fechas candidatas, una por fila, con el número de
personas que «Pueden ir», que han respondido «Quizá» y que «No pueden ir». Elige tu respuesta en cada fila en «Tu respuesta»; se guarda al
instante y puedes cambiarla hasta que se fije la fecha. Tu nombre y tus respuestas se muestran a todos los que pueden ver el evento, y
«Quién respondió» las enumera para cada fecha. Cuando se fija una fecha, tu respuesta a ella pasa a ser tu respuesta para el evento («Pueden
ir» se convierte en «Asistiré», «Quizá» sigue siendo «Quizá»), que puedes cambiar en «Tu respuesta».

El organizador y los coorganizadores añaden una fecha en «Añadir una fecha candidata», «Retirar» una (una encuesta conserva al menos
una) y eligen «Fijar esta fecha» para fijar la fecha del evento. Entonces la encuesta deja de aceptar respuestas, y se notifica a las personas que
la respondieron y a las invitadas.

<!-- source: places 142a326683d9 -->
## Lugares

Un evento puede tener un lugar de encuentro presencial, un enlace en línea (una transmisión o una reunión en otro sitio) y una sala de chat de voz
en este servidor. De forma predeterminada, el lugar presencial y el enlace en línea solo se muestran a los asistentes que
aprueban los organizadores; hasta entonces la página indica que el lugar se muestra a los asistentes aprobados, y el lugar no se envía
a tu navegador en absoluto. Una sala de chat de voz se muestra a todos los que pueden ver el evento y se abre cuando este empieza:
a partir de ese momento, «Unirse a la sala de chat de voz» en la página del evento abre la sala, donde te unes a la llamada. Si la sala
no pudo abrirse, la página explica el motivo.

Los enlaces a mapas, a reuniones en línea y los enlaces de una descripción se abren en una pestaña nueva e indican el sitio al que llevan: salen
de este servidor, que nunca los comprueba.

<!-- source: organizing-an-event b95928f35baf -->
## Organizar un evento

Elige «Crear un evento» en la lista de eventos. El editor pide:

- **Título** y, opcionalmente, una **Descripción** (texto sin formato; sus enlaces se vuelven pulsables).
- **Zona horaria del evento**, **Comienza** y **Termina**. Las horas son las de la zona horaria del evento, que al principio es
  la tuya. Un evento dura como máximo 7 días y empieza dentro de un año. Para que las personas elijan la fecha, elige «Pedir a las personas que
  respondan a fechas candidatas» e introduce hasta 20 candidatas, cada una con su inicio y su fin.
- **Lugares**: «Encuentro presencial» (un nombre, una dirección y un enlace de mapa opcional) y «Enlace en línea» (un nombre y una URL),
  y **Quién ve el lugar y el enlace**: «Solo los asistentes que apruebes» (donde «Aprobar a todas las personas que respondan “Asistiré” o “Quizá”» los aprueba a medida que
  responden) o «Todos los que ven el evento». Cuando
  el chat de voz está activado y puedes iniciar salas, «Sala de chat de voz» abre una sala para el evento al comenzar este, con **Quién puede
  hablar sin pedirlo**.
- **Quién ve el evento**: todos en este servidor, los seguidores del organizador, las personas a las que sigue el organizador, los seguimientos
  mutuos del organizador o solo las personas invitadas. Las personas que invitas y las que han respondido siempre lo ven.
- **Quién puede escribir en el tablón**: solo tú, tú y los coorganizadores (lo predeterminado) o todos los que leen el tablón.
- **Aforo**, cuántas personas pueden responder «Asistiré»; déjalo vacío para no poner límite.

En la página del evento, el organizador y los coorganizadores aprueban asistentes («Aprobar» y «Revocar aprobación»). El menú
«Más» del evento tiene «Compartir» para todos; para ellos también tiene «Cambiar el evento» e «Invitaciones», para invitar
a personas de este servidor. Solo el organizador cambia quién ve el evento y quién puede escribir en el tablón, nombra hasta tres
«Coorganizadores» y cancela el evento con «Cancelar el evento…», opcionalmente con un motivo que el evento muestra a continuación. Un evento
cancelado sigue siendo legible, pero ya no acepta respuestas.

Los moderadores del servidor también pueden cancelar un evento; su página lo indica entonces, con el motivo. Algunos servidores permiten que solo algunas
personas creen eventos: cuando no puedes, al intentar crear uno aparece «No puedes crear eventos en este servidor».

Si respondiste «Asistiré» o «Quizá», recibes recordatorios un día y una hora antes de que empiece el evento. «Recordatorios de eventos» en
la configuración los cambia: hasta tres, cada uno de 5 minutos a 7 días antes del comienzo, o «Ninguno»; «Restablecer los valores
predeterminados» recupera los dos. Para ver todas las notificaciones de eventos (invitaciones, cambios, cancelaciones, recordatorios y publicaciones nuevas en el tablón), consulta [Notificaciones](notifications.md).

<!-- source: the-board 074b939b2717 -->
## El tablón

Cada evento tiene un tablón para lo que las personas necesitan saber antes y durante el evento. El organizador, los coorganizadores y las
personas que respondieron «Asistiré» o «Quizá» ven la página del evento como dos pestañas, «Detalles» y «Tablón»; el resto no ve
ningún tablón. En el tablón, «Escribir en el tablón» abre el editor, y la publicación va solo al tablón: nunca se
muestra en una cronología, un perfil ni una búsqueda, nunca se envía a otros servidores y no se puede impulsar ni citar. Las publicaciones del
tablón se editan, se eliminan, se responden, se marcan como favoritas y se reaccionan como cualquier publicación. Quién puede escribir lo decide el organizador;
cuando no puedes, el tablón indica quién puede. Cuando el evento se cancela, o 7 días después de que termine, el tablón pasa a ser de solo lectura.
Una publicación nueva en el tablón notifica a sus lectores, y la notificación abre el tablón.
