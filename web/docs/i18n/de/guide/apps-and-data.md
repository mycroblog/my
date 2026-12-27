<!-- source: apps-invites-and-your-data 0e80df3af27d -->
# Apps, Einladungen und deine Daten

„Apps“ und „Einladungen“ unter „Anmeldung und Zugriff“ in den Einstellungen listen die Apps auf, die dein Konto nutzen können, und die Einladungen, die du erstellt hast. „Konto und Daten“ unter „Konto“ enthält deine Daten und das, was aus dem Konto wird.

<!-- source: allowing-an-app-to-use-your-account 7577fe7bbd20 -->
## Einer App erlauben, dein Konto zu verwenden

Eine App eines anderen Herstellers, etwa ein Client für dein Smartphone oder ein Dienst, der für dich postet, bittet dich über diesen Server um Erlaubnis. Die Seite „… erlauben, dein Konto zu verwenden“ sagt, woher die App kommt und welche Website sie angegeben hat; eine andere App als die des Servers selbst trägt „Dieser Server hat diese App nicht verifiziert. Ihr Name ist die eigene Angabe der App.“ Sie listet die Berechtigungen, die die App anfordert, in drei Gruppen auf, die schwerwiegendste zuerst: „Berechtigungen, die deine Aufmerksamkeit brauchen“ (zum Beispiel „Kann deine Direktnachrichten lesen“ oder „Kann in deinem Namen Beiträge veröffentlichen, bearbeiten und löschen“), „Berechtigungen, die etwas ändern“ und „Berechtigungen, die nur lesen“. „Erlauben als“ nennt dein Konto.

„Ablehnen“ und „Erlauben“ warten einige Sekunden, nachdem die Seite geöffnet wurde, damit du zuerst liest, was die App anfordert. Wenn die Seite warnt, dass der Zugriff an eine Adresse geht, die jede App auf deinem Gerät beanspruchen kann, erlaube nur, wenn du das von dieser App aus gestartet hast.

<!-- source: seeing-and-revoking-the-apps-you-allowed fe9937196272 -->
## Die erlaubten Apps ansehen und widerrufen

„Autorisierte Apps“ unter „Apps“ listet jede App auf, die dein Konto nutzen kann, mit ihrer Herkunft und damit, wann sie dein Konto zuletzt verwendet hat. „Die eigene Web-App dieses Servers“ ist eine davon. Öffne eine App, um zu sehen, wann du sie erlaubt hast und welche Berechtigungen sie hat, in denselben Gruppen wie bei der Erlaubnis.

„Widerrufen“ unter „Zugriff widerrufen“ auf dieser Seite stoppt die App sofort: Sie kann mit deinem Konto nichts mehr lesen oder ändern. Um sie wieder zu verwenden, erlaube sie erneut in der App. Das Widerrufen der Web-App des Servers meldet dich in jedem Browser ab, auch in diesem.

<!-- source: registering-an-app-of-your-own c639fd7ea9a4 -->
## Eine eigene App registrieren

„Deine Apps“ enthält die Apps, die du für einen Bot, ein Skript oder einen eigenen Client registriert hast. Wähle „App registrieren“ und fülle aus:

- **Name**, angezeigt auf der Seite, auf der Personen die App erlauben, und eine optionale **Website**.
- **Redirect-URIs**, eine pro Zeile: die Adressen, zu denen der Server den Browser zurückschicken darf, nachdem jemand die App erlaubt hat.
- **Scopes**, durch Leerzeichen getrennt, etwa `read write:statuses`: das Meiste, was die App anfordern darf. Eine App kann weder `admin`, `admin:read`, `admin:write` noch `write:supporters` haben.
- **Typ**: „Vertraulich“ für eine App, die ein Secret geheim halten kann, wie ein Server oder ein Bot, oder „Öffentlich“ für eine, die das nicht kann, wie eine App auf einem Smartphone oder in einem Browser. Du kannst ihn später nicht ändern.

Die Seite zeigt dann die „Client-ID“ der App und, bei einer vertraulichen App, ihr „Client-Secret“, das nur dieses eine Mal angezeigt wird: Kopiere es und bewahre es sicher auf. Du kannst bis zu 25 Apps registrieren. Manche Server schalten die App-Registrierung ab; die bereits registrierten Apps funktionieren weiter.

<!-- source: managing-an-app-you-registered 9ac37b61c8e7 -->
## Eine registrierte App verwalten

Öffne die App unter „Deine Apps“:

- **Zugangsdaten**: ihre „Client-ID“ und, bei einer vertraulichen App, „Neues Secret erstellen“: Das alte Secret funktioniert sofort nicht mehr, und die App braucht das neue, um ihre Tokens zu erneuern. Die Tokens, die sie hält, funktionieren weiter.
- **Token ausstellen**: ein Zugriffstoken und ein Aktualisierungstoken der App für dein eigenes Konto, ohne die Seite, auf der eine App erlaubt wird, für einen Bot oder ein Skript. Du wählst die Scopes des Tokens innerhalb derer der App; die Seite sagt, wie lange das Zugriffstoken funktioniert, und das Aktualisierungstoken liefert einmal ein neues Paar. Ein Berechtigungs-Scope wie `admin:manage_invites` kann nur in einem Token enthalten sein, das hier ausgestellt oder von einer Vertrauensrichtlinie vergeben wird, und nur für eine Berechtigung, die dein Konto hat.
- **OIDC-Vertrauensrichtlinien**: welche Jobs auf GitHub Actions, GitLab CI oder einer anderen Plattform ein Token der App für dein eigenes Konto erhalten, sodass sie kein Secret aufbewahren müssen. „Vertrauensrichtlinie hinzufügen“ legt fest, welche Jobs es sind und welche Scopes sie bekommen. Wer einen solchen Job ausführen kann, kann mit diesen Scopes als du handeln, bis du die Vertrauensrichtlinie löschst, was ihre Tokens sofort beendet. Ihre Seite zeigt die letzten Versuche und warum einer abgelehnt wurde. [Wie ein Job sein Token erhält](../developers/authentication.md#automations-without-a-stored-secret).
- **App-Einstellungen**: „Änderungen speichern“ gilt ab dem nächsten Mal, wenn jemand die App erlaubt; bereits ausgestellte Tokens behalten ihre Scopes.
- **App löschen**: Jedes Token der App funktioniert sofort nicht mehr, auch für die anderen Personen, die sie erlaubt haben.

Wenn die Administratoren des Servers eine App deaktivieren, sagt ihre Seite das: Ihre Tokens funktionieren nie wieder, und bis sie sie wieder aktivieren, kann niemand sie erlauben, und sie erhält keine neuen Tokens. Du kannst weiterhin ihre Einstellungen ändern oder sie löschen und für eine vertrauliche App ein neues Secret erstellen.

<!-- source: inviting-people 39cdaf1d5502 -->
## Leute einladen

„Einladungen“ erstellt Links, mit denen Leute auf diesem Server ein Konto erstellen können. Wer sie erstellen darf, entscheidet der Server: alle oder nur manche Konten. Niemand kann es, solange der Server keine neuen Konten annimmt, ebenso kein Konto, dessen Registrierung noch nicht genehmigt ist oder das eine Maßnahme eines Moderators daran hindert. Ein Server, den eine einzelne Person betreibt, hat keine Einladungen. Wenn du es nicht darfst, listet das Menü „Einladungen“ nicht auf, und seine Seite sagt, warum.

Wähle „Einladung erstellen“ und wähle:

- **Personen, die sich registrieren können**, bis zu der Zahl, die der Server erlaubt.
- **Gültig für**: wie lange sie funktioniert, bis zur längsten Dauer, die der Server erlaubt.

Das Formular beginnt bei einer Person und sieben Tagen oder weniger, wo der Server weniger erlaubt. Du kannst nur so viele nutzbare Einladungen gleichzeitig haben, wie der Server erlaubt; „Einladungen“ sagt, wie viele du noch erstellen kannst.

Die Seite der neuen Einladung zeigt ihren „Einladungslink“: Wähle „Link kopieren“ und sende ihn an die Person, die du einlädst. Sie kann auch ihren Code auf der Registrierungsseite eingeben.

<!-- source: what-the-invited-person-sees bca8f41bae94 -->
## Was die eingeladene Person sieht

Der Link öffnet die Registrierungsseite mit eingetragenem Einladungscode ([Ein Konto erstellen](signing-in.md#creating-an-account)). Auf einem Server, der neue Konten prüft, kann ein mit einer Einladung erstelltes Konto sofort genutzt werden. Eine Einladung funktioniert nur, solange du Einladungen erstellen darfst: Wenn du es nicht mehr kannst, sagt sie „Nicht nutzbar, solange du keine Einladungen erstellen kannst“, und sie funktioniert wieder, bis sie abläuft, sobald du es kannst.

<!-- source: revoking-an-invite 8d8d1f2c5e19 -->
## Eine Einladung widerrufen

„Deine Einladungen“ listet deine Einladungen auf, die neueste zuerst, jeweils mit ihrem Code, ihrem Zustand („Nutzbar bis …“, „Widerrufen“, „Abgelaufen …“ oder „Aufgebraucht“) und damit, wie oft sie verwendet wurde. Öffne eine und wähle „Einladung widerrufen“, dann „Widerrufen“: Ihr Link und ihr Code funktionieren sofort nicht mehr, für immer. Personen, die sich damit registriert haben, behalten ihre Konten.

<!-- source: your-account-and-data 4d977df647d2 -->
## Dein Konto und deine Daten

„Konto und Daten“ enthält:

- „Kontostatus“: die Maßnahmen der Moderatoren gegen dein Konto ([Wenn ein Moderator gegen dein Konto vorgeht](reporting.md#when-a-moderator-acts-on-your-account)).
- Unter „Daten und Beiträge“ „Export“: ein Archiv deines Kontos und CSV-Dateien dessen, dem du folgst, was du blockierst, stummschaltest und mit einem Lesezeichen versiehst; und „Import“ dieser Dateien ([Deine Follows mitnehmen](moving-your-account.md#taking-your-follows-with-you)).
- „Alte Beiträge automatisch löschen“ ([Alte Beiträge automatisch löschen](posting.md#deleting-old-posts-automatically)).
- „Aliasse“, der Umzug zu einem anderen Konto sowie das Deaktivieren oder Löschen dieses Kontos ([Dein Konto umziehen](moving-your-account.md)).
