<!-- source: your-profile 3fda282279c9 -->
# Tu perfil

Tu perfil es la página de tu cuenta que ve todo el mundo, también las personas que no han iniciado sesión. «Perfil y privacidad» en la configuración lo muestra en pequeño, con lo que eliges sobre él: su aspecto, quién puede seguirte y cómo se encuentra tu cuenta.

<!-- source: editing-your-profile fc69eea3c2be -->
## Editar tu perfil

«Editar perfil», en tu propio perfil o en «Perfil y privacidad» de la configuración, abre el formulario. «Guardar» guarda todo a la vez, y los otros servidores que conocen tu cuenta reciben el cambio. Si sales con cambios sin guardar, el formulario pregunta «¿Salir sin guardar?».

- **«Imágenes»**: la «Imagen de cabecera», una franja ancha tres veces más ancha que alta, y el «Avatar», que se muestra en un círculo. «Elegir una imagen» elige una de tu dispositivo, que se muestra al instante tal como se verá; «Reemplazar» y «Quitar» la cambian. La imagen se sube cuando guardas. El avatar se recorta a un cuadrado.
- **«Nombre y biografía»**: el «Nombre visible», hasta 30 caracteres en una sola línea, y la «Biografía», hasta 500 caracteres. Los enlaces, las menciones y las etiquetas de la biografía se convierten en enlaces, como en una publicación.
- **«Campos»**: hasta cuatro pares de una «Etiqueta» y su «Contenido», como un sitio web o tus pronombres, cada uno de hasta 255 caracteres. «Añadir un campo» añade uno, y el botón de quitar junto a un par lo quita. Una dirección web en el contenido se convierte en un enlace.
- **«Mención de autoría»**: los sitios web cuyas páginas pueden nombrarte como su autor en las vistas previas de enlaces, aquí y en otros servidores que lo admiten. Escribe un dominio por línea en «Sitios web», hasta 100; un dominio incluye sus subdominios, y una dirección web se acorta a su dominio. La página también debe nombrarte, con `<meta name="fediverse:creator" content="@you@example.com">`, con tu propio identificador en lugar de `@you@example.com`. La lista es pública, y las vistas previas que ya se hicieron cambian solo cuando el servidor vuelve a leer la página.

Los emojis personalizados de este servidor funcionan en el nombre visible, la biografía y los campos. Si el servidor rechaza un cambio, el formulario dice por qué junto a lo que rechazó, y no se guarda nada.

<!-- source: verifying-a-link 439bdc80a8df -->
## Verificar un enlace

Cuando el contenido de un campo es una sola dirección web y la página enlaza de vuelta a tu perfil, bajo el enlace aparece «Enlaza de vuelta a este perfil». Indica que quien controla la página señala tu perfil como suyo, no quién es.

1. Pon en la página un enlace a tu perfil con `rel="me"`: `<a rel="me" href="https://example.com/@you">My profile</a>`, con la dirección de tu propio perfil. También sirve `<link rel="me" href="...">` en el head de la página.
2. Escribe la dirección de la página, que empiece por `https://`, sola en el contenido de un campo, y guarda. Si ya estaba, vuelve a guardar tu perfil.

El servidor lee la página poco después de que guardes y, luego, más o menos una vez por semana. La marca desaparece cuando la página deja de enlazar de vuelta. Los enlaces de los perfiles de cuentas de otros servidores no se comprueban aquí.

Tu propio perfil también enlaza con `rel="me"` a las páginas de tus campos, así que otros servidores, como Mastodon, pueden verificar un enlace a tu perfil puesto allí.

<!-- source: what-your-profile-shows cb24353a03e8 -->
## Lo que muestra tu perfil

La parte superior de un perfil muestra la imagen de cabecera, el avatar, el nombre visible y el identificador; el candado que significa «Las solicitudes de seguimiento requieren aprobación»; «Bot» para una cuenta marcada como bot; las insignias que muestra la cuenta; la biografía y los campos; cuándo se unió la cuenta («Se unió el …»); y cuántas cuentas sigue y cuántas la siguen («Siguiendo», «Seguidores»), cada una de las cuales abre su lista. Debajo vienen la sala de chat de voz donde habla la cuenta, si hay una abierta, los próximos tres eventos que organiza («Próximos eventos») y sus «Etiquetas destacadas».

Sus publicaciones están en cinco pestañas: «Publicaciones», «Publicaciones y respuestas», «Multimedia», «Enlaces» y «Artículos». «Enlaces» muestra las publicaciones que enlazan a una página web. Las dos primeras empiezan con las publicaciones fijadas en el perfil, marcadas «Fijada».

«Más», al final de la cabecera del perfil, empieza con «Compartir», que entrega el perfil a otra aplicación mediante la hoja para compartir de tu dispositivo, o copia su enlace cuando el dispositivo no tiene una.

<!-- source: pinning-posts 2930b805ced4 -->
## Fijar publicaciones

Para fijar una de tus publicaciones en tu perfil, elige «Fijar en el perfil» en «Más» de esa publicación; «Dejar de fijar en el perfil» en el mismo lugar lo deshace. Puedes fijar hasta cinco publicaciones: para fijar otra, primero deja de fijar una. Las publicaciones «Directo» no se pueden fijar.

<!-- source: featuring-hashtags 1b48d37a2ca8 -->
## Destacar etiquetas

«Etiquetas destacadas», en «Perfil y privacidad» de la configuración, pone hasta diez etiquetas en tu perfil, cada una con cuántas de tus publicaciones la llevan: consulta [Etiquetas destacadas](following.md#featured-hashtags).

<!-- source: marking-the-account-as-a-bot 8165160ac01f -->
## Marcar la cuenta como bot

Activa «Marcar esta cuenta como bot», en «Tu perfil» dentro de la configuración de «Perfil y privacidad», para una cuenta desde la que publica un programa. «Bot» aparece entonces junto a su nombre.

<!-- source: showing-your-badges 730aa3da93a3 -->
## Mostrar tus insignias

Los moderadores de un servidor pueden dar insignias a una cuenta. «Insignias», en «Perfil y privacidad» de la configuración, enumera las tuyas, cuando tienes alguna, con un interruptor cada una («Mostrar ...»): una insignia aparece junto a tu identificador en tu perfil mientras está activada.

<!-- source: approving-who-follows-you bb06b340dc1e -->
## Aprobar quién te sigue

Activa «Exigir aprobación para seguirte», en «Seguidos y seguidores», y las personas piden seguirte en lugar de seguirte al instante: apruebas o rechazas cada solicitud (consulta [Seguir](following.md#following)). Desactivarlo no aprueba las solicitudes que ya están en espera.

«Quién puede ver tus listas de seguidos y seguidores», en la misma sección, se explica en [Seguir](following.md#following).

<!-- source: choosing-how-your-account-is-found 34f670577bf0 -->
## Elegir cómo se encuentra tu cuenta

La sección «Cómo se encuentra tu cuenta» contiene cuatro interruptores:

- **«Aparecer en sugerencias y en la búsqueda por nombre»**: cuando está activado, el servidor puede sugerir tu cuenta a otras personas, y la búsqueda la encuentra por su nombre. Cuando está desactivado, queda fuera de las sugerencias, y solo las personas que te siguen la encuentran por su nombre ([Buscar personas](search.md#searching-for-people)).
- **«Incluir tu perfil y tus publicaciones públicas en la búsqueda»**: cuando está activado, los motores de búsqueda pueden listar tu perfil y tus publicaciones públicas, y la búsqueda de publicaciones de este servidor, donde la tiene, puede mostrar tus publicaciones. Algunos servidores piden a los motores de búsqueda que no listen ninguna cuenta; tu elección sigue decidiendo la búsqueda de publicaciones de este servidor, y se envía a otros servidores, que pueden usarla para su propia búsqueda.
- **«Rechazar el entrenamiento y el uso por IA»**: cuando está activado, tus páginas en este servidor indican a los rastreadores de IA que no entrenen con ellas ni las usen. Otros servidores y tus archivos multimedia no lo llevan. Un servidor que ya rechaza el entrenamiento de IA para todas las cuentas lo dice, y el interruptor añade entonces el uso por la búsqueda y los asistentes de IA; un servidor que rechaza ambos para todas las cuentas muestra el interruptor activado, y no se puede cambiar.
- **«Ofrecer un feed Atom de tus publicaciones públicas»**: consulta [Seguir en un lector de feeds](following.md#following-in-a-feed-reader).

Cada interruptor se guarda en cuanto lo cambias, igual que las etiquetas destacadas y las insignias.
