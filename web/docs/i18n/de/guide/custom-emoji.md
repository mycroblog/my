<!-- source: requesting-custom-emoji cb3a840f6120 -->
# Eigene Emojis anfragen

Eigene Emojis sind die Bilder des Servers selbst, in Beiträgen, Profilen und Reaktionen als `:shortcode:` geschrieben (zu ihrer Verwendung siehe [Beiträge verfassen](posting.md#after-posting)). Auf manchen Servern kannst du neue anfragen, und ein Administrator genehmigt oder lehnt jede Anfrage ab.

<!-- source: who-can-request 4c5af71948f2 -->
## Wer anfragen kann

Du kannst eigene Emojis anfragen, wenn deine Rolle die Berechtigung dazu hat, die ein Administrator dir geben kann oder ein Unterstützungsplan (siehe [Deinen Server unterstützen](supporters.md#what-a-plan-gives)). „Eigene Emojis“ erscheint dann in den Einstellungen unter „Allgemein“. Administratoren, die die Emojis des Servers verwalten, fügen sie direkt hinzu und sehen es nicht.

<!-- source: sending-a-request 6f009f8aef1e -->
## Eine Anfrage senden

Wähle unter „Eigene Emojis“ „Emoji anfragen“ und fülle dann „Neues Emoji“ aus:

- **Kurzcode**: 2 bis 30 Buchstaben (A bis Z, a bis z), Ziffern und `_`, ohne die Doppelpunkte. Groß- und Kleinschreibung zählt, und der Kurzcode lässt sich später nicht ändern. Ein Kurzcode wird abgelehnt, wenn ein Emoji dieses Servers ihn hat oder jemand ihn schon angefragt hat.
- **Bild**: ein PNG, GIF oder WebP mit höchstens 1.024 Pixeln an der längeren Seite. Der Server legt fest, wie groß die Datei sein darf. Kleine Dateien erreichen mehr Server, da manche keine Emojis über 100 KiB abrufen. Ein animiertes PNG wird zu einem Standbild.

Wähle „Anfrage senden“. Niemand sieht das Emoji, bevor es genehmigt ist, und bis dahin ist sein Kurzcode für dich reserviert.

<!-- source: the-monthly-limit 58f1c911b3a5 -->
## Das Monatslimit

Wenn deine Berechtigung von einem Unterstützungsplan kommt, legt der Plan fest, wie viele Emojis du pro Monat anfragen kannst. „Diesen Monat“ unter „Eigene Emojis“ sagt, wie viele du von deinem Limit angefragt hast, wie viele davon auf eine Entscheidung warten und an welchem Tag die Zählung von vorn beginnt. Ohne ein solches Limit sagt es „Für dich gibt es kein Monatslimit.“

Die Zählung enthält die Anfragen, die du in diesem Monat gesendet hast und die warten oder genehmigt wurden. Abgelehnte und zurückgezogene Anfragen geben ihren Platz zurück; das Löschen eines Emojis tut das nicht. Eine Anfrage zählt in dem Monat, in dem du sie gesendet hast, auch wenn sie im nächsten genehmigt wird. Die Zählung beginnt am ersten Tag jedes Monats um 00:00 UTC von vorn, was die Seite als Datum in deiner Zeitzone zeigt. Sobald du das Limit erreichst, weicht „Emoji anfragen“ dem Satz „Du hast diesen Monat alle Emoji angefragt, die du darfst. Ab dem … kannst du wieder anfragen.“

<!-- source: following-your-requests 0649b5fd5ba3 -->
## Deine Anfragen verfolgen

„Deine Anfragen“ listet deine Anfragen auf, die neueste zuerst, jeweils mit dem Tag, an dem du angefragt hast, und dem Stand:

- „Wartet auf eine Entscheidung“: „Zurückziehen“ nimmt sie zurück und gibt ihren Kurzcode frei. Wenn ein Administrator inzwischen entschieden hat, wird sie nicht zurückgezogen.
- „Genehmigt“: Das Emoji gehört jetzt zu denen des Servers, und alle können es verwenden.
- „Nicht genehmigt“: mit „Grund: …“, wenn der Administrator einen geschrieben hat. Ihr Kurzcode ist wieder frei.
- „Zurückgezogen“: Du hast sie zurückgenommen.
- „Nicht mehr gültig: Das Emoji wurde gelöscht“: eine Anfrage für ein neues Bild eines Emojis, das inzwischen gelöscht wurde. Apps können ein neues Bild für eines deiner Emojis anfragen; die Einstellungen bieten das nicht an, und es zählt nicht zu deinem Limit.

Wenn ein Administrator eine Anfrage genehmigt oder ablehnt, wirst du benachrichtigt („Die Administratoren von … haben deine Anfrage für ein eigenes Emoji geprüft“).

<!-- source: your-emoji 8c5f532842b6 -->
## Deine Emojis

„Deine Emoji“ listet die Emojis auf, die du erstellt hast. Wähle eines, um zu ändern, wie die Auswahl es anbietet:

- **Kategorie**: die Gruppe, in der die Auswahl es zeigt, bis zu 64 Zeichen, oder leer für keine.
- **Aliasse**: andere Namen, unter denen die Auswahl es findet, durch Leerzeichen getrennt, bis zu 10, jeweils 2 bis 30 Buchstaben, Ziffern und `_`.
- **In der Auswahl anbieten**: „Aus“ lässt es aus der Auswahl weg, aber wenn du seinen `:shortcode:` schreibst, wird es weiterhin angezeigt.

Wähle „Speichern“. Der Kurzcode und das Bild ändern sich hier nicht.

„Emoji löschen“ löscht es für immer, nach einer Rückfrage: Beiträge und Profile, die es verwendet haben, zeigen seinen `:shortcode:` als Text, und die Anfrage, die es in diesem Monat gekostet hat, kommt nicht zurück.

Ein Administrator kann eines deiner Emojis deaktivieren; es sagt dann „Deaktiviert“, und sein `:shortcode:` bleibt überall Text. Administratoren können auch jedes Emoji ändern oder löschen. Du kannst deine Emojis nur ändern, solange du Emojis anfragen kannst; wenn du diese Berechtigung verlierst, zum Beispiel wenn dein Plan endet, bleiben deine Emojis.
