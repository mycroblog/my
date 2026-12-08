<!-- source: share-links-for-websites-and-apps 79c552428c10 -->
# Enlaces para compartir en sitios web y aplicaciones

Un botón «Compartir» en un sitio web, un bookmarklet o una aplicación puede enviar una publicación a una persona que tenga una cuenta en un servidor de mycroblog. El enlace abre la página para compartir del servidor, `/share`, que abre el editor con la publicación ya escrita. La persona la lee, la cambia si quiere y pulsa «Publicar» por su cuenta.

Un botón para compartir que ya apunta a un servidor de Misskey o de Mastodon funciona con un servidor de mycroblog cambiando el host: la página para compartir lee los mismos nombres para las mismas cosas.

<!-- source: the-share-link 8666c1636f6e -->
## El enlace para compartir

```text
https://<server>/share?title=<title>&text=<text>&url=<address>
```

Todas las partes de la consulta son opcionales, y cada valor debe estar codificado como URL. La página para compartir lee estos nombres y ningún otro; ignora cualquier otro nombre y, de un nombre que se da dos veces, toma el último valor:

| Nombre | Qué hace |
| --- | --- |
| `title` | El título de lo que se comparte, como el título de una página. |
| `text` | El texto de la publicación. |
| `url` | La dirección de lo que se comparte. |
| `visibility` | Quién puede ver la publicación: `public`, `local`, `unlisted`, `private` o `direct`. Cualquier otro valor se ignora, y el editor empieza con el valor predeterminado de la persona. |
| `replyId`, `replyUri` | La publicación a la que responde esta: `replyId` por su ID en este servidor, `replyUri` por su dirección o su ID de ActivityPub en cualquier servidor. |
| `quoteId`, `quoteUri` | La publicación que cita esta, del mismo modo. `renoteId` y `renoteUri` de Misskey significan lo mismo. |

Las visibilidades son las de [Quién puede ver una publicación](posting.md#who-can-see-a-post): `public` es «Público», `local` «Vecinos», `unlisted` «Público discreto», `private` «Solo seguidores» y `direct` «Directo». La persona puede cambiarla antes de publicar. Una respuesta a una publicación de «Solo seguidores» o «Directo» nunca empieza con un alcance mayor que el de esa publicación.

<!-- source: how-the-post-is-written 205f7ad3a8d6 -->
## Cómo se escribe la publicación

El texto de la publicación se compone del título, el texto y la dirección, en ese orden, cada uno en su propia línea. Se quitan los espacios alrededor de cada uno y se omite el que esté vacío. El título se omite cuando el texto ya empieza con él.

Por ejemplo, `?title=Walking%20the%20canal&text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal` abre el editor con:

```text
Walking the canal
Notes from a morning.
https://blog.example/canal
```

<!-- source: replies-and-quotes 3eb8b3eb22a6 -->
## Respuestas y citas

Una publicación es una respuesta o una cita. Cuando el enlace nombra ambas, es una respuesta. Cuando nombra una publicación de varias maneras, cuenta la primera de estas: `replyId`, luego `replyUri`; `quoteId`, luego `quoteUri`, `renoteId`, `renoteUri`.

La página para compartir busca primero la publicación y la obtiene de su servidor cuando este servidor aún no la conoce. Cuando no se encuentra la publicación (se eliminó, la persona no puede verla o su servidor no responde), el editor se abre como una publicación nueva con el mismo texto, y lo dice sobre el texto.

<!-- source: signed-out-and-after-posting 30c14b943b36 -->
## Sin sesión iniciada y después de publicar

Una persona que no ha iniciado sesión lo hace primero y vuelve al editor con la publicación escrita.

Después de publicar, la página para compartir dice «Publicado» y ofrece «Cerrar ventana» e «Ir a Inicio». Una publicación guardada como borrador o programada muestra «Guardado» con las mismas opciones. Si se cierra el editor sin publicar, lo escrito se conserva hasta que se cierre la ventana, y «Volver a tu publicación» lo abre de nuevo. Un navegador solo cierra una ventana que abrió una página, así que abre la página para compartir en una ventana nueva, como se muestra a continuación, para que «Cerrar ventana» funcione.

<!-- source: examples aefb5214b86f -->
## Ejemplos

Un enlace, para una página que conoce el servidor de su lector:

```html
<a href="https://social.example/share?text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal"
  >Share on mycroblog</a
>
```

Un botón que abre la página para compartir en una ventana pequeña:

```html
<button type="button" id="share">Share on mycroblog</button>
<script>
  document.getElementById("share").addEventListener("click", () => {
    const query = new URLSearchParams({ title: document.title, url: location.href });
    window.open(`https://social.example/share?${query}`, "share", "width=600,height=640");
  });
</script>
```

Un bookmarklet que comparte la página abierta en el navegador, para guardarlo como marcador con tu servidor en lugar de `social.example`:

```text
javascript:(()=>{const q=new URLSearchParams({title:document.title,url:location.href});window.open(`https://social.example/share?${q}`,"share","width=600,height=640")})()
```
