<!-- source: requesting-custom-emoji cb3a840f6120 -->
# Solicitar emojis personalizados

Los emojis personalizados son las imágenes propias del servidor, que se escriben `:shortcode:` en publicaciones, perfiles y reacciones (consulta [Publicar](posting.md#after-posting) para usarlos). En algunos servidores puedes solicitar otros nuevos, y un administrador aprueba o rechaza cada solicitud.

<!-- source: who-can-request 4c5af71948f2 -->
## Quién puede solicitar

Puedes solicitar emojis personalizados cuando tu rol tiene el permiso para ello, que un administrador puede darte o puede dar un plan de apoyo (consulta [Apoyar a tu servidor](supporters.md#what-a-plan-gives)). «Emojis personalizados» aparece entonces en «General» de la configuración. Los administradores que gestionan los emojis del servidor los añaden directamente y no lo ven.

<!-- source: sending-a-request 6f009f8aef1e -->
## Enviar una solicitud

En «Emojis personalizados», elige «Solicitar un emoji» y rellena «Emoji nuevo»:

- **Código corto**: de 2 a 30 letras (A a Z, a a z), dígitos y `_`, sin los dos puntos. Se distinguen mayúsculas y minúsculas, y no se puede cambiar después. Un código corto se rechaza cuando un emoji de este servidor lo tiene o alguien ya lo solicitó.
- **Imagen**: un PNG, GIF o WebP, de no más de 1024 píxeles en su lado más largo. El servidor fija lo grande que puede ser el archivo. Los archivos pequeños llegan a más servidores, ya que algunos no obtienen emojis de más de 100 KiB. Un PNG animado se convierte en una imagen fija.

Elige «Enviar solicitud». Nadie ve el emoji hasta que se aprueba, y hasta entonces su código corto se reserva para ti.

<!-- source: the-monthly-limit 58f1c911b3a5 -->
## El límite mensual

Cuando tu permiso viene de un plan de apoyo, el plan fija cuántos emojis puedes solicitar cada mes. «Este mes», en «Emojis personalizados», indica cuántos solicitaste de tu límite, cuántos de ellos esperan una decisión y el día en que el recuento empieza de nuevo. Sin tal límite dice «No tienes límite mensual.»

El recuento contiene las solicitudes que enviaste este mes que esperan o se aprobaron. Las solicitudes rechazadas y retiradas devuelven su lugar; eliminar un emoji no. Una solicitud cuenta en el mes en que la enviaste, aunque se apruebe en el siguiente. El recuento empieza de nuevo a las 00:00 UTC del primer día de cada mes, que la página muestra como una fecha en tu zona horaria. Cuando alcanzas el límite, «Solicitar un emoji» deja paso a «Has solicitado todos los emojis que puedes este mes. Podrás volver a solicitar desde el …».

<!-- source: following-your-requests 0649b5fd5ba3 -->
## Seguir tus solicitudes

«Tus solicitudes» enumera tus solicitudes, las más recientes primero, cada una con el día en que la hiciste y en qué situación está:

- «En espera de una decisión»: «Retirar» la retira y libera su código corto. Si un administrador la decidió mientras tanto, no se retira.
- «Aprobada»: el emoji ya es uno de los del servidor, y todos pueden usarlo.
- «No aprobada»: con «Motivo: …» cuando el administrador escribió uno. Su código corto vuelve a estar libre.
- «Retirada»: la retiraste.
- «Ya no es válida: el emoji se eliminó»: una solicitud de una imagen nueva para un emoji que se eliminó mientras tanto. Las aplicaciones pueden pedir una imagen nueva para uno de tus emojis; la configuración no lo ofrece, y no cuenta para tu límite.

Cuando un administrador aprueba o rechaza una solicitud, recibes una notificación («Los administradores de … revisaron tu solicitud de emoji personalizado»).

<!-- source: your-emoji 8c5f532842b6 -->
## Tus emojis

«Tus emojis» enumera los emojis que creaste. Elige uno para cambiar cómo lo ofrece el selector:

- **Categoría**: el grupo en el que el selector lo muestra, hasta 64 caracteres, o vacío para ninguno.
- **Alias**: otros nombres por los que el selector lo encuentra, separados por espacios, hasta 10, cada uno de 2 a 30 letras, dígitos y `_`.
- **Ofrecerlo en el selector**: «No» lo deja fuera del selector, pero escribir su `:shortcode:` lo sigue mostrando.

Elige «Guardar». El código corto y la imagen no cambian aquí.

«Eliminar el emoji» lo elimina para siempre, tras preguntar: las publicaciones y los perfiles que lo usaban muestran su `:shortcode:` como texto, y la solicitud que gastó este mes no vuelve.

Un administrador puede desactivar uno de tus emojis; entonces dice «Desactivado», y su `:shortcode:` se queda como texto en todas partes. Los administradores también pueden cambiar o eliminar cualquier emoji. Solo puedes cambiar tus emojis mientras puedas solicitar emojis; cuando pierdes ese permiso, por ejemplo cuando termina tu plan, tus emojis se quedan.
