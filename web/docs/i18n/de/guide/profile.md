<!-- source: your-profile 3fda282279c9 -->
# Dein Profil

Dein Profil ist die Seite deines Kontos, die alle sehen, auch Personen, die nicht angemeldet sind. „Profil und Privatsphäre“ in den Einstellungen zeigt es klein, mit dem, was du darüber bestimmst: wie es aussieht, wer dir folgen darf und wie dein Konto gefunden wird.

<!-- source: editing-your-profile fc69eea3c2be -->
## Dein Profil bearbeiten

„Profil bearbeiten“, auf deinem eigenen Profil oder unter „Profil und Privatsphäre“ in den Einstellungen, öffnet das Formular. „Speichern“ speichert alles auf einmal, und andere Server, die dein Konto kennen, erhalten die Änderung. Wenn du das Formular mit nicht gespeicherten Änderungen verlässt, fragt es „Ohne Speichern verlassen?“.

- **„Bilder“**: das „Titelbild“, ein breiter Streifen, dreimal so breit wie hoch, und das „Profilbild“, das in einem Kreis angezeigt wird. „Bild auswählen“ wählt eines von deinem Gerät, das sofort so angezeigt wird, wie es aussehen wird; „Ersetzen“ und „Entfernen“ ändern es. Das Bild wird hochgeladen, wenn du speicherst. Das Profilbild wird quadratisch zugeschnitten.
- **„Name und Bio“**: der „Anzeigename“, bis zu 30 Zeichen in einer Zeile, und die „Bio“, bis zu 500 Zeichen. Links, Erwähnungen und Hashtags in der Bio werden zu Links, wie in einem Beitrag.
- **„Felder“**: bis zu vier Paare aus einer „Bezeichnung“ und ihrem „Inhalt“, etwa eine Website oder deine Pronomen, jeweils bis zu 255 Zeichen. „Feld hinzufügen“ fügt eines hinzu, und die Entfernen-Schaltfläche neben einem Paar entfernt es. Eine Webadresse im Inhalt wird zu einem Link.
- **„Nennung als Autor“**: die Websites, deren Seiten dich in Link-Vorschauen als Autorin oder Autor nennen dürfen, hier und auf anderen Servern, die das unterstützen. Schreibe unter „Websites“ eine Domain pro Zeile, bis zu 100; eine Domain schließt ihre Subdomains ein, und eine Webadresse wird auf ihre Domain gekürzt. Die Seite muss dich auch nennen, mit `<meta name="fediverse:creator" content="@you@example.com">`, mit deinem eigenen Handle statt `@you@example.com`. Die Liste ist öffentlich, und bereits erstellte Vorschauen ändern sich erst, wenn der Server die Seite erneut liest.

Die eigenen Emojis dieses Servers funktionieren im Anzeigenamen, in der Bio und in den Feldern. Wenn der Server eine Änderung ablehnt, sagt das Formular neben dem Abgelehnten, warum, und nichts wird gespeichert.

<!-- source: verifying-a-link 439bdc80a8df -->
## Einen Link verifizieren

Wenn der Inhalt eines Feldes genau eine Webadresse ist und die Seite dort auf dein Profil zurückverlinkt, steht unter dem Link „Verlinkt zurück auf dieses Profil“. Das zeigt, dass die Person, die die Seite verwaltet, dein Profil als ihres nennt, nicht, wer sie ist.

1. Setze auf die Seite einen Link zu deinem Profil mit `rel="me"`: `<a rel="me" href="https://example.com/@you">Mein Profil</a>`, mit der Adresse deines eigenen Profils. `<link rel="me" href="...">` im Head der Seite geht auch.
2. Gib die Adresse der Seite, beginnend mit `https://`, allein in den Inhalt eines Feldes ein und speichere. Stand sie schon dort, speichere dein Profil noch einmal.

Der Server liest die Seite kurz nach dem Speichern und danach etwa einmal pro Woche. Die Markierung verschwindet, wenn die Seite nicht mehr zurückverlinkt. Links in den Profilen von Konten anderer Server werden hier nicht geprüft.

Auch dein eigenes Profil verlinkt die Seiten in deinen Feldern mit `rel="me"`. So können andere Server wie Mastodon einen dortigen Link auf dein Profil verifizieren.

<!-- source: what-your-profile-shows cb24353a03e8 -->
## Was dein Profil zeigt

Der obere Teil eines Profils zeigt das Titelbild, das Profilbild, den Anzeigenamen und das Handle; das Schloss, das „Folgeanfragen müssen genehmigt werden“ bedeutet; „Bot“ bei einem Konto, das als Bot gekennzeichnet ist; die Abzeichen, die das Konto zeigt; die Bio und die Felder; wann das Konto beigetreten ist („Beigetreten am …“); und wie vielen Konten es folgt und wie viele ihm folgen („Folge ich“, „Follower“), jeweils mit einer Liste, die sich öffnet. Darunter kommen der Sprachchat-Raum, in dem das Konto spricht, falls einer offen ist, die nächsten drei Veranstaltungen, die es organisiert („Kommende Veranstaltungen“), und seine „Vorgestellten Hashtags“.

Seine Beiträge stehen unter fünf Tabs: „Beiträge“, „Beiträge und Antworten“, „Medien“, „Links“ und „Artikel“. „Links“ listet die Beiträge, die auf eine Webseite verlinken. Die ersten beiden beginnen mit den an das Profil angehefteten Beiträgen, die „Angeheftet“ tragen.

„Mehr“ am Ende des Kopfes des Profils beginnt mit „Teilen“, das das Profil über das Share-Sheet deines Geräts an eine andere App übergibt oder, wo das Gerät keines hat, seinen Link kopiert.

<!-- source: pinning-posts 2930b805ced4 -->
## Beiträge anheften

Um einen deiner Beiträge an dein Profil anzuheften, wähle bei ihm unter „Mehr“ „Im Profil anheften“; „Im Profil lösen“ an derselben Stelle nimmt das wieder zurück. Du kannst bis zu fünf Beiträge anheften: Um einen weiteren anzuheften, löse zuerst einen. „Direkt“-Beiträge können nicht angeheftet werden.

<!-- source: featuring-hashtags 1b48d37a2ca8 -->
## Hashtags vorstellen

„Vorgestellte Hashtags“ unter „Profil und Privatsphäre“ in den Einstellungen setzt bis zu zehn Hashtags auf dein Profil, jeweils mit der Zahl deiner Beiträge, die ihn tragen: siehe [Vorgestellte Hashtags](following.md#featured-hashtags).

<!-- source: marking-the-account-as-a-bot 8165160ac01f -->
## Das Konto als Bot kennzeichnen

Schalte „Dieses Konto als Bot kennzeichnen“ unter „Dein Profil“ in den Einstellungen unter „Profil und Privatsphäre“ ein, bei einem Konto, von dem ein Programm postet. „Bot“ wird dann neben seinem Namen angezeigt.

<!-- source: showing-your-badges 730aa3da93a3 -->
## Deine Abzeichen zeigen

Die Moderatoren eines Servers können einem Konto Abzeichen geben. „Abzeichen“ unter „Profil und Privatsphäre“ in den Einstellungen listet deine auf, wenn du welche hast, mit je einem Schalter („… anzeigen“): Ein Abzeichen wird neben deinem Handle in deinem Profil angezeigt, solange er eingeschaltet ist.

<!-- source: approving-who-follows-you bb06b340dc1e -->
## Genehmigen, wer dir folgt

Schalte „Genehmigung zum Folgen verlangen“ unter „Folge ich und Follower“ ein, und Leute fragen an, ob sie dir folgen dürfen, statt dir sofort zu folgen: Du genehmigst oder lehnst jede Anfrage ab (siehe [Personen folgen](following.md#following)). Das Ausschalten genehmigt die Anfragen, die schon warten, nicht.

„Wer deine Listen „Folge ich“ und „Follower“ sehen kann“ im selben Abschnitt wird unter [Personen folgen](following.md#following) erklärt.

<!-- source: choosing-how-your-account-is-found 34f670577bf0 -->
## Festlegen, wie dein Konto gefunden wird

Der Abschnitt „Wie dein Konto gefunden wird“ enthält vier Schalter:

- **„In Vorschlägen und in der Suche nach Namen erscheinen“**: Wenn eingeschaltet, darf der Server dein Konto anderen vorschlagen, und die Suche findet es nach seinem Namen. Wenn ausgeschaltet, bleibt es aus den Vorschlägen heraus, und nur die Personen, die dir folgen, finden es nach dem Namen ([Nach Personen suchen](search.md#searching-for-people)).
- **„Dein Profil und deine öffentlichen Beiträge in die Suche aufnehmen“**: Wenn eingeschaltet, dürfen Suchmaschinen dein Profil und deine öffentlichen Beiträge auflisten, und die Beitragssuche dieses Servers, wo er eine hat, darf deine Beiträge zeigen. Manche Server weisen Suchmaschinen an, kein Konto aufzulisten; deine Wahl entscheidet trotzdem über die Beitragssuche dieses Servers und wird an andere Server gesendet, die sie für ihre eigene Suche nutzen können.
- **„KI-Training und -Nutzung ablehnen“**: Wenn eingeschaltet, weisen deine Seiten auf diesem Server KI-Crawler an, nicht damit zu trainieren oder sie zu nutzen. Andere Server und deine Mediendateien übernehmen das nicht. Ein Server, der KI-Training für jedes Konto bereits ablehnt, sagt das, und der Schalter fügt dann die Nutzung durch KI-Suche und Assistenten hinzu; ein Server, der beides für jedes Konto ablehnt, zeigt den Schalter eingeschaltet, und er lässt sich nicht ändern.
- **„Einen Atom-Feed deiner öffentlichen Beiträge anbieten“**: siehe [Im Feed-Reader folgen](following.md#following-in-a-feed-reader).

Jeder Schalter wird gespeichert, sobald du ihn änderst, ebenso wie die vorgestellten Hashtags und die Abzeichen.
