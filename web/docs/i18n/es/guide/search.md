<!-- source: search d51a9db24d6f -->
# Buscar

Elige «Buscar» en la navegación. Encuentra personas, etiquetas y, en los servidores que tienen búsqueda de publicaciones, publicaciones. Los resultados aparecen mientras escribes, bajo «Personas», «Etiquetas» y «Publicaciones», cada tipo que haya encontrado algo. La búsqueda es para quienes han iniciado sesión: a los visitantes se les pide que inicien sesión.

Antes de que escribas, muestra personas que sugiere el servidor (consulta [Encontrar personas](following.md#finding-people)).

<!-- source: searching-for-people cc288bdbb1f2 -->
## Buscar personas

Escribe el comienzo de un nombre de usuario o de un identificador, o de una palabra de un nombre. La búsqueda encuentra las cuentas de este servidor y las cuentas de otros servidores que este servidor ya conoce. En las cuentas de este servidor, coincide cualquier parte del nombre de usuario o del nombre. Se enumeran hasta 20 cuentas, primero la coincidencia más cercana, cada una con su botón «Seguir».

No se encuentran las cuentas que bloqueas o silencias, las cuentas que te bloquean ni las cuentas suspendidas o desactivadas. Una persona de este servidor que desactivó «Aparecer en sugerencias y en la búsqueda por nombre» solo se encuentra por su nombre de usuario completo, salvo para las personas que la siguen (consulta [Elegir cómo se encuentra tu cuenta](profile.md#choosing-how-your-account-is-found)).

<!-- source: looking-up-an-account-of-another-server 086731e8092d -->
## Buscar una cuenta de otro servidor

Para encontrar una cuenta que este servidor aún no conoce, escribe su identificador, `@username@server`, o pega la dirección de su perfil. La búsqueda dice «Buscando ... en su servidor…» y, cuando la cuenta está allí, la enumera primero; si no, dice «No se encontró ninguna cuenta en .... Comprueba el alias.» Algunos servidores no buscan cuentas de otros servidores; solo encuentran las cuentas que ya conocen.

La búsqueda no abre una publicación por su dirección.

<!-- source: searching-hashtags d7f5c4198432 -->
## Buscar etiquetas

Escribe el comienzo de una etiqueta, con o sin `#`. La búsqueda enumera hasta 20 etiquetas, cada una con cuántas publicaciones la llevan; una etiqueta abre su página. Una etiqueta solo se encuentra mientras una publicación «Público», «Vecinos» o «Público discreto» la lleva.

<!-- source: searching-posts 23b5b23f1cb3 -->
## Buscar publicaciones

Quienes operan un servidor eligen si tiene búsqueda de publicaciones. Cuando la tiene, el campo lo dice («Personas por nombre o alias, etiquetas y publicaciones por sus palabras»), y «Publicaciones» enumera las publicaciones que contienen todas las palabras que escribes, las más recientes primero. La búsqueda mira el texto, la advertencia de contenido y las descripciones de los archivos adjuntos de la versión actual de una publicación. Cómo coinciden las palabras, en japonés por ejemplo, depende del servidor. Cuando escribes un identificador o una dirección, solo se buscan cuentas.

La búsqueda encuentra únicamente:

- Publicaciones «Público» y «Vecinos», las de las dos que el servidor elige buscar; nunca «Público discreto», «Solo seguidores» ni «Directo», ni siquiera las tuyas (consulta [Quién puede ver una publicación](posting.md#who-can-see-a-post)).
- Publicaciones de autores que activaron «Incluir tu perfil y tus publicaciones públicas en la búsqueda» ([Elegir cómo se encuentra tu cuenta](profile.md#choosing-how-your-account-is-found)), o la misma opción en su propio servidor. Que empiece activada para una cuenta nueva lo decide el servidor, así que en algunos servidores la búsqueda encuentra pocas publicaciones hasta que las personas la activan.
- Publicaciones que este servidor tiene: la búsqueda no obtiene publicaciones de otros servidores.

Se excluyen las publicaciones de cuentas y servidores que bloqueas o silencias, de cuentas que te bloquean y de cuentas que los moderadores limitaron o suspendieron.
