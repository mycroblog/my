<!-- source: share-links-for-websites-and-apps 79c552428c10 -->
# Teilen-Links für Websites und Apps

Ein Teilen-Button auf einer Website, ein Bookmarklet oder eine App kann einen Beitrag an eine Person übergeben, die ein Konto auf einem mycroblog-Server hat. Der Link öffnet die Teilen-Seite des Servers, `/share`, die das Formular mit dem bereits geschriebenen Beitrag öffnet. Die Person liest ihn weiterhin selbst, ändert ihn nach Belieben und wählt „Beitrag veröffentlichen“ selbst.

Ein Teilen-Button, der bereits auf einen Misskey- oder Mastodon-Server zeigt, funktioniert mit einem mycroblog-Server, wenn du den Host änderst: Die Teilen-Seite liest für dieselben Dinge dieselben Namen.

<!-- source: the-share-link 8666c1636f6e -->
## Der Teilen-Link

```text
https://<server>/share?title=<title>&text=<text>&url=<address>
```

Jeder Teil der Query ist optional, und jeder Wert muss URL-kodiert sein. Die Teilen-Seite liest diese Namen und keine anderen; sie ignoriert jeden anderen Namen und bei einem doppelt angegebenen Namen jeweils alle außer dem letzten Wert:

| Name | Was er bewirkt |
| --- | --- |
| `title` | Der Titel dessen, was geteilt wird, etwa der Titel einer Seite. |
| `text` | Der Text des Beitrags. |
| `url` | Die Adresse dessen, was geteilt wird. |
| `visibility` | Wer den Beitrag sehen kann: `public`, `local`, `unlisted`, `private` oder `direct`. Jeder andere Wert wird ignoriert, und das Formular beginnt mit dem Standard der Person. |
| `replyId`, `replyUri` | Der Beitrag, auf den dieser antwortet: `replyId` über seine ID auf diesem Server, `replyUri` über seine Adresse oder seine ActivityPub-ID auf einem beliebigen Server. |
| `quoteId`, `quoteUri` | Der Beitrag, den dieser zitiert, auf die gleiche Weise. Misskeys `renoteId` und `renoteUri` bedeuten dasselbe. |

Die Sichtbarkeiten sind die aus [Wer einen Beitrag sehen kann](posting.md#who-can-see-a-post): `public` ist „Öffentlich“, `local` „Nachbarn“, `unlisted` „Still öffentlich“, `private` „Nur Follower“ und `direct` „Direkt“. Die Person kann sie vor dem Veröffentlichen ändern. Eine Antwort auf einen Beitrag mit „Nur Follower“ oder „Direkt“ beginnt nie mit einer größeren Sichtbarkeit als dieser Beitrag.

<!-- source: how-the-post-is-written 205f7ad3a8d6 -->
## So entsteht der Beitrag

Der Text des Beitrags besteht aus dem Titel, dem Text und der Adresse, in dieser Reihenfolge, jeweils in einer eigenen Zeile. Leerzeichen um jeden Teil werden entfernt, und ein leerer Teil entfällt. Der Titel entfällt, wenn der Text bereits mit ihm beginnt.

Zum Beispiel öffnet `?title=Walking%20the%20canal&text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal` das Formular mit:

```text
Walking the canal
Notes from a morning.
https://blog.example/canal
```

<!-- source: replies-and-quotes 3eb8b3eb22a6 -->
## Antworten und Zitate

Ein Beitrag ist entweder eine Antwort oder ein Zitat. Nennt der Link beides, ist er eine Antwort. Nennt er einen Beitrag auf mehrere Arten, zählt jeweils die erste dieser Angaben: `replyId`, dann `replyUri`; `quoteId`, dann `quoteUri`, `renoteId`, `renoteUri`.

Die Teilen-Seite sucht den Beitrag zuerst heraus und holt ihn von seinem Server, wenn dieser Server ihn noch nicht kennt. Wenn der Beitrag nicht gefunden wird (er wurde gelöscht, die Person darf ihn nicht sehen, oder sein Server antwortet nicht), öffnet sich das Formular als neuer Beitrag mit demselben Text und sagt das über dem Text.

<!-- source: signed-out-and-after-posting 30c14b943b36 -->
## Abgemeldet und nach dem Veröffentlichen

Eine Person, die nicht angemeldet ist, meldet sich zuerst an und kehrt mit dem geschriebenen Beitrag zum Formular zurück.

Nach dem Veröffentlichen zeigt die Teilen-Seite „Veröffentlicht“ und bietet „Fenster schließen“ und „Zu Start“ an. Ein Beitrag, der als Entwurf gespeichert oder geplant wurde, zeigt „Gespeichert“ mit denselben Möglichkeiten. Wird das Formular geschlossen, ohne zu veröffentlichen, bleibt das Geschriebene erhalten, bis das Fenster geschlossen wird, und „Zurück zu deinem Beitrag“ öffnet es wieder. Ein Browser schließt nur ein Fenster, das eine Seite geöffnet hat. Öffne die Teilen-Seite also wie unten gezeigt in einem neuen Fenster, damit „Fenster schließen“ funktioniert.

<!-- source: examples aefb5214b86f -->
## Beispiele

Ein Link für eine Seite, die den Server ihrer Lesenden kennt:

```html
<a href="https://social.example/share?text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal"
  >Share on mycroblog</a
>
```

Ein Button, der die Teilen-Seite in einem kleinen Fenster öffnet:

```html
<button type="button" id="share">Share on mycroblog</button>
<script>
  document.getElementById("share").addEventListener("click", () => {
    const query = new URLSearchParams({ title: document.title, url: location.href });
    window.open(`https://social.example/share?${query}`, "share", "width=600,height=640");
  });
</script>
```

Ein Bookmarklet, das die im Browser geöffnete Seite teilt, das du als Lesezeichen speicherst, mit deinem Server anstelle von `social.example`:

```text
javascript:(()=>{const q=new URLSearchParams({title:document.title,url:location.href});window.open(`https://social.example/share?${q}`,"share","width=600,height=640")})()
```
