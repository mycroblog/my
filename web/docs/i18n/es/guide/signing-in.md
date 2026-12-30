<!-- source: signing-up-and-signing-in 9e2d1303756d -->
# Registrarse e iniciar sesión

Cómo crear una cuenta en un servidor de mycroblog, un servidor que ejecuta `my`, e iniciar sesión en él. Cada servidor lo
gestionan sus propios operadores, así que lo que ofrece un servidor (quién puede registrarse, qué cronologías pueden leer
los visitantes, si el chat de voz está activado) depende de ellos. La página «Acerca de» del servidor y los documentos
que enlaza al registrarte te indican sus reglas; esta guía solo describe cómo se comporta `my`.

En un teléfono o una tableta, empieza por [obtener la aplicación móvil](app-and-display.md#getting-the-mobile-app).

<!-- source: creating-an-account 6f66cdf29cd2 -->
## Crear una cuenta

Elige «Registrarse» en la navegación (o «Crear una cuenta» en la página de inicio de sesión). El formulario pide:

- **Nombre de usuario**: letras (a-z), dígitos y guiones bajos. Tu identificador es `@username@this-server`, y no puedes cambiar el nombre de usuario después.
- **Correo electrónico**: inicias sesión con él.
- **Contraseña**: el formulario muestra la longitud permitida bajo el campo.
- **Código de invitación**, cuando el servidor lo pide o lo acepta.
- **¿Por qué quieres unirte? (opcional)**, cuando el servidor revisa las cuentas nuevas.
- Una casilla para confirmar que has leído los términos y las políticas del servidor, cuando el servidor publica alguno.

Cuáles de estos campos ves depende de cómo acepta el servidor las cuentas nuevas:

| El servidor | Qué haces |
| --- | --- |
| Es abierto | Te registras. Un código de invitación es opcional. |
| Revisa las cuentas nuevas | Te registras y dices por qué quieres unirte. Un moderador aprueba la cuenta antes de que puedas usarla. Un código de invitación te permite usar la cuenta de inmediato. |
| Acepta solo invitaciones | Escribes el código de invitación que te dieron, o abres el enlace de invitación, que lo rellena. |
| Está cerrado | La página dice que el servidor no acepta cuentas nuevas. |
| Registra solo mediante proveedores de inicio de sesión | Te registras con un proveedor que ofrece el servidor (por ejemplo «Iniciar sesión con GitHub») en lugar de una contraseña. |

Si el servidor envía correo, te envía un enlace para confirmar tu dirección de correo. Ábrelo y elige «Confirmar correo electrónico».
Hasta que la cuenta se apruebe y la dirección se confirme, puedes iniciar sesión pero solo ves aquello que estás esperando
(«Tu cuenta aún no está lista»).

Después del registro, un paso de bienvenida pide un nombre para mostrar y un avatar, ambos opcionales («Omitir por ahora»); mientras no sigues a nadie, tu
cronología de inicio muestra entonces personas que el servidor sugiere, si sugiere alguna.

<!-- source: signing-in ff14acb9b08d -->
## Iniciar sesión

Elige «Iniciar sesión» en la navegación. El cliente web te lleva a la página de inicio de sesión del servidor y te
devuelve con la sesión iniciada. En esa página puedes:

- Escribir tu dirección de correo electrónico y tu contraseña.
- Elegir «Iniciar sesión con una llave de acceso», una vez que hayas [añadido una llave de acceso](security.md#adding-a-passkey).
- Elegir un botón de «O inicia sesión con», cuando el servidor ofrece proveedores de inicio de sesión y has
  [vinculado una cuenta](security.md#linking-an-account-of-a-login-provider) de ese proveedor.
- Elegir «¿Has olvidado tu contraseña?» para recibir un enlace que establece una contraseña nueva. Establecer una contraseña nueva cierra tus sesiones en todas partes. Un servidor que no envía correo electrónico no puede enviar el enlace: pregunta a sus administradores.

El código QR al pie de la página es para la app móvil: escanéalo con la app y esta abre el inicio de sesión de este servidor sin que escribas su dirección. El código solo contiene el nombre del servidor.
Si no tienes la app, «¿Aún no tienes la app? Visita su sitio», debajo del código, lleva a la página que la presenta.

Si activaste la autenticación en dos pasos, la página te pide entonces un código (
[Iniciar sesión con un código](security.md#signing-in-with-a-code)). Tras demasiados intentos fallidos, la página te hace esperar unos
minutos e indica cuánto.

<!-- source: an-account-that-cannot-be-used-yet 8e6bc1791f14 -->
### Una cuenta que aún no se puede usar

Después de iniciar sesión puede que veas una página en lugar de la aplicación:

- Tu registro está esperando la aprobación de un moderador, o no fue aprobado.
- Tienes que confirmar tu dirección de correo electrónico. «Enviar el enlace de nuevo» envía un enlace nuevo.
- Un moderador ha restringido tu cuenta. La página lista las acciones vigentes y te permite apelar una vez («Apelar esta acción»). Las mismas acciones aparecen en «Estado de la cuenta», en la configuración.
- Desactivaste la cuenta. «Reactivar tu cuenta» la recupera hasta la fecha en que se elimina; «Eliminar cuenta» la elimina de inmediato.

<!-- source: signing-out d7507a874e5d -->
## Cerrar sesión

Elige «Cerrar sesión…», la última fila de la configuración, y confirma con «Cerrar sesión». Cierra la sesión de este navegador; tus otros
navegadores y aplicaciones siguen con la sesión iniciada. Para cerrar la sesión de tus otros navegadores, consulta
[Cerrar la sesión de otros navegadores](security.md#signing-out-other-browsers).

<!-- source: settings 8da7febba30d -->
## Configuración

«Configuración», en la navegación, abre la configuración, en cuatro grupos. Algunas entradas solo se muestran donde se aplican.

- «General»: «Perfil y privacidad» ([Tu perfil](profile.md)); «Visualización y publicación» (
  [La aplicación y su aspecto](app-and-display.md)); «Atajos de teclado», que activa o desactiva los atajos con teclas de caracteres en este dispositivo y te deja elegir la tecla de cada uno; «Notificaciones» ([Notificaciones](notifications.md)); «Chats de voz que organizaste» (
  [Chat de voz](voice-chat.md#hosting)); «Recordatorios de eventos» ([Eventos](events.md#organizing-an-event)); «Emojis personalizados»
  ([Solicitar emojis personalizados](custom-emoji.md)); y «Planes de apoyo y propinas» (
  [Apoyar a tu servidor](supporters.md)).
- «Personas y filtros»: «Bloqueos, silenciados y etiquetas», que enumera las cuentas que bloqueas y silencias, los servidores que silencias
  y las etiquetas que sigues, cada una con el botón que lo deshace ([Bloquear y silenciar](safety.md)); y «Filtros de palabras
  clave» ([Filtros de palabras clave](keyword-filters.md)).
- «Inicio de sesión y acceso»: «Seguridad» ([Mantener tu cuenta segura](security.md)); «Aplicaciones» e «Invitaciones»
  ([Aplicaciones, invitaciones y tus datos](apps-and-data.md)).
- «Cuenta»: «Cuenta y datos», que contiene «Estado de la cuenta»
  ([Cuando un moderador actúa sobre tu cuenta](reporting.md#when-a-moderator-acts-on-your-account)), tus datos y publicaciones,
  y mover, desactivar o eliminar la cuenta ([Mover tu cuenta](moving-your-account.md)).
