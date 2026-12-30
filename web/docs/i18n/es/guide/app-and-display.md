<!-- source: the-app-and-how-it-looks 8d2edbed6e27 -->
# La aplicación y su aspecto

En un teléfono o una tableta, usa la aplicación móvil. El cliente web de un servidor mycroblog funciona en cualquier navegador reciente, en un equipo de escritorio o en un teléfono, y también se puede instalar como una aplicación. «Visualización y publicación», en su configuración, elige su idioma, su zona horaria, su aspecto, el orden de su navegación y con qué empieza una publicación nueva.

<!-- source: getting-the-mobile-app bdc758e04d83 -->
## Obtener la aplicación móvil

La aplicación de mycroblog para iPhone, iPad y Android es la mejor forma de usar mycroblog en un teléfono o una tableta. Está en App Store y en Google Play: [el sitio de la aplicación](https://mobile.mycroblog.dev/) enlaza ambas tiendas e indica qué versiones del sistema necesita.

- Reúne tus cuentas de varios servidores, y eliges desde cuál publicar.
- Un chat de voz continúa mientras usas otras aplicaciones.
- Las notificaciones push llegan sin añadir un sitio a la pantalla de inicio.

Inicia sesión con la dirección de tu servidor, o escanea el código QR de su página de inicio de sesión (consulta [Iniciar sesión](signing-in.md#signing-in)). Los planes para mecenas y las propinas no están en la aplicación: abre tu servidor en un navegador para usarlos.

<!-- source: installing-the-web-app f50edb44762b -->
## Instalar la aplicación web

Donde no uses la aplicación móvil, por ejemplo en un equipo de escritorio, instala el cliente web como aplicación. Se instala desde el navegador, desde la dirección del servidor, y el resto de esta página trata de él.

- **En un iPhone o iPad**: abre el servidor en Safari, elige Compartir y luego Añadir a pantalla de inicio.
- **En un teléfono Android**: abre el servidor en Chrome y elige Añadir a la pantalla de inicio, o Instalar aplicación, en su menú.
- **En un ordenador**: en un navegador que instale aplicaciones web, como Chrome o Edge, elige el botón de instalar de la barra de direcciones o Instalar en el menú.

La aplicación toma el nombre y el icono del servidor, y se abre en el primer lugar de tu navegación (tu cronología de inicio, salvo que el servidor la ordene de otro modo).

<!-- source: what-changes-once-it-is-installed f0846519da85 -->
## Qué cambia una vez instalada

La aplicación instalada se abre en una ventana propia, sin la barra de direcciones ni las pestañas del navegador. Donde el sistema muestra globos, su icono indica cuántas de tus notificaciones están sin leer. En un iPhone o iPad, las notificaciones push solo funcionan en la aplicación instalada (consulta [Elegir cómo te llegan](notifications.md#choosing-how-they-reach-you)).

Lo demás funciona igual en el navegador y en la aplicación instalada:

- **Sin conexión**: una vez que has iniciado sesión, la aplicación guarda sus propios archivos en el dispositivo, así que se inicia aunque no se pueda llegar al servidor o este no responda en 3 segundos. Sin red dice «Sin conexión. Lo que ves puede estar desactualizado hasta que vuelvas a conectarte.», y cuando el servidor no responde, «El servidor no responde. Lo que ves puede estar desactualizado hasta que vuelva.» Las imágenes que has visto también se conservan un tiempo. Cerrar sesión elimina lo que guardó la aplicación.
- **Actualizaciones**: cuando el servidor tiene una versión más reciente de la aplicación, un mensaje dice «Hay una versión más reciente de la aplicación lista.»; «Actualizar» la carga. Cuando tu versión ya no funciona con el servidor, el mensaje dice «Esta versión de la aplicación ya no funciona con el servidor. Actualízala para continuar.» y se queda hasta que actualices.

<!-- source: choosing-the-language-and-the-time-zone ca9d6188dec1 -->
## Elegir el idioma y la zona horaria

En «Idioma y región»:

- **«Idioma de la interfaz»**: «Igual que el navegador», o uno de los idiomas de la aplicación. Cambia toda la aplicación a la vez, y también se usa para los correos y las notificaciones push que se te envían.
- **«Zona horaria»**: «Igual que el navegador», o una zona horaria. La aplicación muestra las horas en ella, y programas las publicaciones en ella.

Estas dos se guardan con tu cuenta, así que todos los dispositivos en los que inicias sesión las usan; «Igual que el navegador» sigue el navegador de cada dispositivo.

<!-- source: choosing-how-it-looks ba4b367387a9 -->
## Elegir su aspecto

En «Visualización»:

- **«Claro u oscuro»**: «Igual que el dispositivo», «Claro» u «Oscuro». Se guarda solo en este dispositivo, no en tu cuenta, así que cada dispositivo puede tener el suyo.
- **«Reducir el movimiento»**: «Igual que el dispositivo», «Reducir» o «No reducir». Al reducirlo, las pantallas cambian sin moverse, y los GIF y los emojis personalizados animados se quedan quietos, salvo mientras el puntero está sobre su publicación; el avatar, la imagen de cabecera y los emojis de un perfil siguen moviéndose. Como «Claro u oscuro», se guarda solo en este dispositivo.
- **«Imágenes y videos en las publicaciones»**: «Grandes» o «Pequeños», que muestra cada uno como un mosaico pequeño que se abre al pulsarlo. Como «Claro u oscuro», se guarda solo en este dispositivo.
- **«Vistas previas de enlaces en las publicaciones»**: «Grandes» o «Pequeñas», el tamaño de la tarjeta que muestra un enlace en una publicación.
- **«Mantener el formulario de publicación en las cronologías»**: en una tableta o un equipo, el formulario de publicación permanece en la parte superior de Inicio, las listas y las demás cronologías, también mientras lees más abajo. En un dispositivo móvil no cambia nada. Está desactivado hasta que lo actives, y se guarda solo en este dispositivo.

<!-- source: ordering-the-navigation 1fc5d0b56799 -->
## Ordenar la navegación

Bajo «Navegación», «Orden de la navegación» lista los sitios de la navegación y la línea «Desde aquí, en el menú». Mueve un sitio arrastrando su asa o con «Subir» y «Bajar». Los sitios sobre la línea están siempre a la vista, en la barra lateral o como pestañas de un móvil (un móvil tiene cinco; «En el menú en el móvil» marca el resto); los sitios bajo ella están en el menú. La navegación cambia al instante.

El orden se guarda en este dispositivo para tu cuenta. Mientras no lo cambies, y en otros dispositivos, la navegación sigue el orden predeterminado del servidor. «Restablecer al valor del servidor» vuelve a él.

<!-- source: choosing-what-a-new-post-starts-with c225657ca399 -->
## Elegir con qué empieza una publicación nueva

En «Publicaciones nuevas», una publicación nueva empieza con:

- **«Quién puede verla»**: «Público», «Vecinos», «Público discreto» o «Solo seguidores» (consulta [Quién puede ver una publicación](posting.md#who-can-see-a-post)).
- **«Idioma de la publicación»**: «Igual que el idioma de la interfaz», u otro idioma.
- **«Exigir descripciones en los archivos multimedia»**: cuando está activado, los archivos multimedia necesitan una descripción antes de poder publicarlos. En un servidor que exige una descripción en todos los archivos multimedia, siempre está activado.

En «Quién puede responder, impulsar y citar», «Quién puede responder», «Quién puede impulsar» y «Quién puede citar» admiten las mismas opciones que una sola publicación (consulta [Quién puede responder, impulsar y citar](posting.md#who-can-reply-boost-and-quote)). Puedes cambiar todo esto en cada publicación.

En «Cronologías», «Idiomas que mostrar» y «Mostrar las publicaciones nuevas a medida que llegan» cambian lo que muestran tus cronologías (consulta [Cronologías](following.md#timelines)).

Cada elección se guarda en cuanto la haces: la línea bajo su nombre dice «Guardado», o «No se pudo guardar.» con «Reintentar».
