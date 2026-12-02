<!-- source: keeping-your-account-secure a4d565fdc86a -->
# Mantener tu cuenta segura

«Seguridad», en «Inicio de sesión y acceso» de la configuración, reúne las formas en que inicias sesión y los navegadores en los que has iniciado sesión: «Inicio de sesión» (tu contraseña y la autenticación en dos pasos), «Llaves de acceso», «Cuentas vinculadas» y «Navegadores con sesión iniciada». Cómo iniciar sesión se explica en [Registrarse e iniciar sesión](signing-in.md#signing-in).

<!-- source: confirming-its-you 64b6e9a16e79 -->
## Confirmar que eres tú

Cambiar, establecer o quitar tu contraseña, añadir una llave de acceso y vincular una cuenta te piden primero «Confirma que eres tú». Escribe tu «Contraseña actual» y elige «Confirmar», elige «Usar una llave de acceso» o elige «Continuar con» uno de los servicios que vinculaste: inicias sesión allí de nuevo, vuelves a la misma página y repites lo que habías empezado, esta vez sin que se te pida nada. «Usar tu contraseña en su lugar», «Usar una llave de acceso en su lugar» y «Continuar con … en su lugar» alternan entre las formas que tiene tu cuenta.

<!-- source: changing-your-password 54e3fd93c121 -->
## Cambiar tu contraseña

Elige «Contraseña» en «Inicio de sesión». Escribe la «Contraseña nueva», de 8 a 128 caracteres, y elige «Cambiar contraseña». Cierra tu sesión en tus otros navegadores y aplicaciones; tus llaves de acceso y la autenticación en dos pasos se mantienen como están. Un servidor que envía correo te avisa cuando se cambia o se quita tu contraseña.

Si olvidaste tu contraseña, «¿Has olvidado tu contraseña?» en la página de inicio de sesión envía un enlace que establece una nueva ([Iniciar sesión](signing-in.md#signing-in)).

<!-- source: setting-a-password-or-removing-it e4d56de58e2a -->
## Establecer una contraseña o quitarla

Una cuenta que no tiene contraseña, por ejemplo una creada con un proveedor de inicio de sesión, muestra «Sin establecer» en «Contraseña». Ábrela y elige «Establecer una contraseña»: funciona como cambiarla.

«Quitar contraseña» te permite iniciar sesión solo con tus llaves de acceso y tus cuentas vinculadas. Se ofrece mientras tengas una llave de acceso o una cuenta vinculada con la que iniciar sesión; si no, la fila dice que tu contraseña es tu única forma de iniciar sesión. Confirmas que eres tú con una llave de acceso o una cuenta vinculada, no con la contraseña, y quitarla cierra tu sesión en tus otros navegadores y aplicaciones. Para volver a tener una contraseña, elige «Establecer una contraseña», o «¿Has olvidado tu contraseña?» en la página de inicio de sesión.

Algunos servidores te permiten iniciar sesión solo con un proveedor de inicio de sesión. Allí no puedes establecer una contraseña ni añadir una llave de acceso («En este servidor solo se inicia sesión con otro servicio»), pero sí puedes quitar las que tienes.

<!-- source: adding-a-passkey 561b23787bb2 -->
## Añadir una llave de acceso

Una llave de acceso te permite iniciar sesión con el bloqueo de pantalla de tu dispositivo (una huella, tu rostro o un PIN) en lugar de una contraseña. Elige «Añadir una llave de acceso» en «Llaves de acceso», dale un «Nombre» que la distinga de tus otras llaves de acceso, como el dispositivo en el que está (hasta 64 caracteres), y elige «Añadir una llave de acceso». Después de que confirmes que eres tú, tu navegador te pide que crees la llave de acceso. Puedes tener hasta 20 llaves de acceso.

Cada llave de acceso aparece con su nombre y el día en que se añadió. Después elige «Iniciar sesión con una llave de acceso» en la página de inicio de sesión. Si la autenticación en dos pasos está activada, aún escribes un código después de la llave de acceso.

<!-- source: removing-a-passkey a20cc8499f98 -->
## Quitar una llave de acceso

Elige «Quitar» junto a la llave de acceso y confirma. Ya no puedes iniciar sesión con ella; la llave de acceso permanece en tu dispositivo hasta que la elimines allí. El servidor se niega a quitar tu última llave de acceso cuando no tienes contraseña ni cuenta vinculada con la que iniciar sesión.

<!-- source: turning-on-two-factor-authentication edc1da7f9147 -->
## Activar la autenticación en dos pasos

Con la autenticación en dos pasos activada, sea cual sea la forma en que inicies sesión, después escribes un código de seis dígitos de una aplicación de autenticación en tu teléfono o tu ordenador. Mientras está desactivada, la parte superior de «Seguridad» dice «La autenticación en dos pasos está desactivada»: elige «Activar».

1. Escanea el código QR con tu aplicación de autenticación, o escribe a mano la «Clave de configuración» en ella («Copiar» copia la clave).
2. Escribe el «Código de autenticación» que muestra ahora la aplicación y elige «Activar».
3. Se muestran tus 10 «Códigos de recuperación», esta única vez. Cada uno te permite iniciar sesión una vez cuando no puedes usar tu aplicación de autenticación. Elige «Copiar», guárdalos en un lugar seguro y elige «Terminar».

«Autenticación en dos pasos» aparece entonces en «Inicio de sesión», con el día en que la activaste.

<!-- source: signing-in-with-a-code 017f8d663296 -->
## Iniciar sesión con un código

Después de tu contraseña, llave de acceso o cuenta vinculada, la página de inicio de sesión pide el «Código de autenticación». Escribe el código que muestra ahora tu aplicación de autenticación, o uno de tus códigos de recuperación, y elige «Verificar». Un código funciona una sola vez. Si tardas más de cinco minutos, el inicio de sesión empieza de nuevo («Iniciar sesión de nuevo»).

<!-- source: making-new-recovery-codes 0ee2db151cb2 -->
## Generar nuevos códigos de recuperación

La fila «Autenticación en dos pasos» indica cuántos códigos de recuperación quedan cuando son tres o menos. Ábrela y elige «Generar códigos nuevos», y escribe un código de tu aplicación de autenticación o un código de recuperación que no hayas usado. Obtienes 10 códigos nuevos, y los anteriores dejan de funcionar.

<!-- source: when-you-have-neither-your-app-nor-your-recovery-codes e96c6e99b35a -->
## Cuando no tienes ni tu aplicación ni tus códigos de recuperación

No puedes iniciar sesión por ti mismo. Pregunta a los administradores del servidor: cuando estén seguros de que la cuenta es tuya, pueden quitarle la autenticación en dos pasos, y inicias sesión sin código. Actívala de nuevo después.

<!-- source: turning-off-two-factor-authentication 410c19fd8190 -->
## Desactivar la autenticación en dos pasos

Abre «Autenticación en dos pasos» en «Inicio de sesión», elige «Desactivar» en «Desactivar la autenticación en dos pasos» y escribe un código de tu aplicación de autenticación o un código de recuperación que no hayas usado.

<!-- source: linking-an-account-of-a-login-provider f7196c25e26b -->
## Vincular una cuenta de un proveedor de inicio de sesión

Cuando el servidor ofrece proveedores de inicio de sesión, «Cuentas vinculadas» los enumera. Elige «Vincular» junto a uno, confirma que eres tú e inicia sesión en ese servicio: vuelves a «Seguridad», que dice «Tu cuenta de … está vinculada». Después inicias sesión con «Iniciar sesión con …» en la página de inicio de sesión, y puedes confirmar que eres tú con ese servicio. Vinculas una cuenta de cada servicio, y una cuenta del servicio que está vinculada a otra persona en este servidor no se puede vincular de nuevo.

Una cuenta vinculada cuyo servicio el servidor ya no ofrece dice «Este servicio no se puede usar ahora para iniciar sesión».

<!-- source: unlinking-an-account 2234958b4dc4 -->
## Desvincular una cuenta

Elige «Desvincular» y confirma. Ya no puedes iniciar sesión con ella, y puedes vincularla de nuevo más tarde. Siempre conservas una forma de iniciar sesión: el servidor se niega a desvincular tu última cuenta vinculada cuando no tienes contraseña ni llave de acceso. En un servidor donde inicias sesión solo con proveedores de inicio de sesión, no puedes desvincular tu última cuenta de un proveedor que ofrece.

<!-- source: signing-out-other-browsers 348a89c658dc -->
## Cerrar la sesión de otros navegadores

«Navegadores con sesión iniciada» enumera todos los navegadores que han iniciado sesión en tu cuenta: su navegador y sistema, «Este navegador» para el que usas, cuándo y desde qué dirección inició sesión, y cuándo se usó por última vez. «Cerrar sesión» junto a un navegador hace que tenga que iniciar sesión de nuevo para usar tu cuenta; «Cerrar todas las demás sesiones» lo hace con todos los navegadores menos este. Tu contraseña, la autenticación en dos pasos y las aplicaciones se mantienen como están.

Si no reconoces un inicio de sesión, cierra la sesión de ese navegador, cambia tu contraseña y comprueba qué aplicaciones pueden usar tu cuenta («Revisar tus aplicaciones», consulta [Aplicaciones, invitaciones y tus datos](apps-and-data.md#seeing-and-revoking-the-apps-you-allowed)).
