<!-- source: apps-invites-and-your-data 0e80df3af27d -->
# Aplicaciones, invitaciones y tus datos

«Aplicaciones» e «Invitaciones», en «Inicio de sesión y acceso» de la configuración, enumeran las aplicaciones que pueden usar tu cuenta y las invitaciones que creaste. «Cuenta y datos», en «Cuenta», reúne tus datos y lo que ocurre con la cuenta.

<!-- source: allowing-an-app-to-use-your-account 7577fe7bbd20 -->
## Permitir que una aplicación use tu cuenta

Una aplicación de otro desarrollador, como un cliente para tu teléfono o un servicio que publica por ti, te pide permiso a través de este servidor. La página «Permitir que … use tu cuenta» indica de dónde viene la aplicación y el sitio web que declaró; una aplicación distinta de la propia del servidor lleva «Este servidor no ha verificado esta aplicación. Su nombre es una afirmación de la propia aplicación.». Enumera los permisos que pide la aplicación en tres grupos, el más delicado primero: «Permisos que requieren tu atención» (por ejemplo «Puede leer tus mensajes directos» o «Puede publicar, editar y eliminar publicaciones en tu nombre»), «Permisos que cambian cosas» y «Permisos que solo leen». «Permitiendo como» indica tu cuenta.

«Denegar» y «Permitir» esperan unos segundos después de que se abre la página, para que primero leas lo que pide la aplicación. Si la página avisa de que el acceso va a una dirección que cualquier aplicación de tu dispositivo puede reclamar, permite solo si iniciaste esto desde esa aplicación.

<!-- source: seeing-and-revoking-the-apps-you-allowed fe9937196272 -->
## Ver y revocar las aplicaciones que permitiste

«Aplicaciones autorizadas», en «Aplicaciones», enumera todas las aplicaciones que pueden usar tu cuenta, con su procedencia y cuándo usó tu cuenta por última vez. «La aplicación web de este servidor» es una de ellas. Abre una aplicación para ver cuándo la permitiste y los permisos que tiene, en los mismos grupos que cuando la permitiste.

«Revocar», en «Revocar acceso» de esa página, detiene la aplicación al instante: ya no puede leer ni cambiar nada con tu cuenta. Para volver a usarla, permítela de nuevo desde la aplicación. Revocar la propia aplicación web del servidor cierra tu sesión en todos los navegadores, también en este.

<!-- source: registering-an-app-of-your-own c639fd7ea9a4 -->
## Registrar una aplicación propia

«Tus aplicaciones» contiene las aplicaciones que registraste para un bot, un script o un cliente propio. Elige «Registrar una aplicación» y rellena:

- **Nombre**, que se muestra en la página donde las personas permiten la aplicación, y un **Sitio web** opcional.
- **URI de redirección**, una por línea: las direcciones a las que el servidor puede devolver el navegador después de que alguien permita la aplicación.
- **Ámbitos**, separados por espacios, como `read write:statuses`: lo máximo que la aplicación puede pedir. Una aplicación no puede tener `admin`, `admin:read`, `admin:write` ni `write:supporters`.
- **Tipo**: «Confidencial» para una aplicación que puede guardar un secreto, como un servidor o un bot, o «Pública» para una que no puede, como una aplicación en un teléfono o en un navegador. No puedes cambiarlo después.

La página muestra entonces el «ID de cliente» de la aplicación y, para una aplicación confidencial, su «Secreto de cliente», que se muestra solo esta vez: cópialo y guárdalo en un lugar seguro. Puedes registrar hasta 25 aplicaciones. Algunos servidores desactivan el registro de aplicaciones; las aplicaciones ya registradas siguen funcionando.

<!-- source: managing-an-app-you-registered 9ac37b61c8e7 -->
## Administrar una aplicación que registraste

Abre la aplicación en «Tus aplicaciones»:

- **Credenciales**: su «ID de cliente» y, para una aplicación confidencial, «Generar un secreto nuevo»: el secreto anterior deja de funcionar al instante, y la aplicación necesita el nuevo para renovar sus tokens. Los tokens que ya tiene siguen funcionando.
- **Emitir token**: un token de acceso y un token de actualización de la aplicación para tu propia cuenta, sin la página que permite una aplicación, para un bot o un script. Eliges los ámbitos del token dentro de los de la aplicación; la página indica cuánto tiempo funciona el token de acceso, y el token de actualización da un par nuevo una vez. Un ámbito de permiso como `admin:manage_invites` solo puede estar en un token emitido aquí o dado por una política de confianza, y solo para un permiso que tu cuenta tenga.
- **Políticas de confianza OIDC**: qué jobs de GitHub Actions, GitLab CI u otra plataforma obtienen un token de la aplicación para tu propia cuenta, de modo que no guardan ningún secreto. «Añadir una política de confianza» indica qué jobs y qué ámbitos reciben. Quien pueda ejecutar uno de esos jobs puede actuar como tú con esos ámbitos hasta que elimines la política de confianza, lo que acaba con sus tokens de inmediato. Su página muestra los intentos recientes y por qué se rechazó alguno.
  [Cómo obtiene un job su token](../developers/authentication.md#automations-without-a-stored-secret).
- **Configuración de la aplicación**: «Guardar cambios» se aplica desde la próxima vez que alguien permita la aplicación; los tokens ya emitidos conservan sus ámbitos.
- **Eliminar aplicación**: todos los tokens de la aplicación dejan de funcionar al instante, también para las otras personas que la permitieron.

Cuando los administradores del servidor desactivan una aplicación, su página lo dice: sus tokens dejan de funcionar para siempre, y hasta que la activen de nuevo nadie puede permitirla y no recibe tokens nuevos. Aún puedes cambiar sus ajustes o eliminarla, y generar un secreto nuevo para una aplicación confidencial.

<!-- source: inviting-people 39cdaf1d5502 -->
## Invitar a personas

«Invitaciones» crea enlaces que permiten a las personas crear una cuenta en este servidor. Quién puede crearlos depende del servidor: todo el mundo, o solo algunas cuentas. Nadie puede mientras el servidor no acepta cuentas nuevas, ni tampoco una cuenta cuyo registro aún no está aprobado o a la que una acción de un moderador se lo impide. Un servidor gestionado por una sola persona no tiene invitaciones. Cuando no puedes, el menú no enumera «Invitaciones», y su página dice por qué.

Elige «Crear invitación» y elige:

- **Personas que pueden registrarse** con ella, hasta el número que permite el servidor.
- **Válida durante**: cuánto tiempo funciona, hasta lo máximo que permite el servidor.

El formulario empieza en una persona y siete días, o menos donde el servidor permite menos. Solo puedes tener a la vez tantas invitaciones utilizables como permita el servidor; «Invitaciones» indica cuántas más puedes crear.

La página de la nueva invitación muestra su «Enlace de invitación»: elige «Copiar enlace» y envíalo a la persona que invitas. También puede escribir su código en la página de registro.

<!-- source: what-the-invited-person-sees bca8f41bae94 -->
## Qué ve la persona invitada

El enlace abre la página de registro con el código de invitación ya rellenado ([Crear una cuenta](signing-in.md#creating-an-account)). En un servidor que revisa las cuentas nuevas, una cuenta creada con una invitación se puede usar al instante. Una invitación funciona solo mientras puedes crear invitaciones: cuando ya no puedes, dice «No utilizable mientras no puedas crear invitaciones», y vuelve a funcionar, hasta que caduque, cuando puedas.

<!-- source: revoking-an-invite 8d8d1f2c5e19 -->
## Revocar una invitación

«Tus invitaciones» enumera tus invitaciones, las más recientes primero, cada una con su código, su estado («Utilizable hasta …», «Revocada», «Caducó …» o «Agotada») y cuántas veces se usó. Abre una y elige «Revocar invitación» y luego «Revocar»: su enlace y su código dejan de funcionar al instante, para siempre. Las personas que se registraron con ella conservan sus cuentas.

<!-- source: your-account-and-data 4d977df647d2 -->
## Tu cuenta y tus datos

«Cuenta y datos» contiene:

- «Estado de la cuenta»: las acciones de los moderadores sobre tu cuenta ([Cuando un moderador actúa sobre tu cuenta](reporting.md#when-a-moderator-acts-on-your-account)).
- En «Datos y publicaciones», «Exportar»: un archivo de tu cuenta y archivos CSV de lo que sigues, bloqueas, silencias y guardas en marcadores; e «Importar» esos archivos ([Llevarte lo que sigues](moving-your-account.md#taking-your-follows-with-you)).
- «Eliminar publicaciones antiguas automáticamente» ([Eliminar publicaciones antiguas automáticamente](posting.md#deleting-old-posts-automatically)).
- «Alias», el traslado a otra cuenta y la desactivación o eliminación de esta cuenta ([Mover tu cuenta](moving-your-account.md)).
