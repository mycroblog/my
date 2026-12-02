<!-- source: keeping-your-account-secure a4d565fdc86a -->
# Dein Konto sichern

„Sicherheit“ unter „Anmeldung und Zugriff“ in den Einstellungen enthält die Wege, auf denen du dich anmeldest, und die Browser, mit denen du angemeldet bist: „Anmeldung“ (dein Passwort und die Zwei-Faktor-Authentifizierung), „Passkeys“, „Verknüpfte Konten“ und „Angemeldete Browser“. Wie das Anmelden selbst funktioniert, steht unter [Registrieren und anmelden](signing-in.md#signing-in).

<!-- source: confirming-its-you 64b6e9a16e79 -->
## Bestätigen, dass du es bist

Wenn du dein Passwort änderst, festlegst oder entfernst, einen Passkey hinzufügst oder ein Konto verknüpfst, wirst du zuerst aufgefordert, zu „Bestätigen, dass du es bist“. Gib dein „Aktuelles Passwort“ ein und wähle „Bestätigen“, wähle „Passkey verwenden“ oder wähle „Weiter mit“ einem der Dienste, die du verknüpft hast: Du meldest dich dort erneut an, kehrst auf dieselbe Seite zurück und wiederholst, was du begonnen hast, diesmal ohne gefragt zu werden. „Stattdessen dein Passwort verwenden“, „Stattdessen einen Passkey verwenden“ und „Stattdessen mit … fortfahren“ wechseln zwischen den Wegen, die dein Konto hat.

<!-- source: changing-your-password 54e3fd93c121 -->
## Dein Passwort ändern

Wähle „Passwort“ unter „Anmeldung“. Gib das „Neues Passwort“ mit 8 bis 128 Zeichen ein und wähle „Passwort ändern“. Das meldet dich in deinen anderen Browsern und Apps ab; deine Passkeys und die Zwei-Faktor-Authentifizierung bleiben, wie sie sind. Ein Server, der E-Mails versendet, teilt dir mit, wenn dein Passwort geändert oder entfernt wird.

Wenn du dein Passwort vergessen hast, sendet „Passwort vergessen?“ auf der Anmeldeseite einen Link, der ein neues festlegt ([Anmelden](signing-in.md#signing-in)).

<!-- source: setting-a-password-or-removing-it e4d56de58e2a -->
## Ein Passwort festlegen oder entfernen

Ein Konto ohne Passwort, zum Beispiel eines, das mit einem Anmeldeanbieter erstellt wurde, zeigt unter „Passwort“ „Nicht festgelegt“. Öffne es und wähle „Passwort festlegen“: Es funktioniert wie das Ändern.

„Passwort entfernen“ lässt dich dich nur noch mit deinen Passkeys und verknüpften Konten anmelden. Es wird angeboten, solange du einen Passkey oder ein verknüpftes Konto zum Anmelden hast; andernfalls sagt die Zeile, dass dein Passwort deine einzige Möglichkeit ist, dich anzumelden. Du bestätigst, dass du es bist, mit einem Passkey oder einem verknüpften Konto, nicht mit dem Passwort, und das Entfernen meldet dich in deinen anderen Browsern und Apps ab. Um wieder ein Passwort zu haben, wähle „Passwort festlegen“ oder „Passwort vergessen?“ auf der Anmeldeseite.

Manche Server lassen dich dich nur mit einem Anmeldeanbieter anmelden. Dort kannst du kein Passwort festlegen und keinen Passkey hinzufügen („Auf diesem Server meldest du dich nur über einen anderen Dienst an“), aber die vorhandenen kannst du weiterhin entfernen.

<!-- source: adding-a-passkey 561b23787bb2 -->
## Einen Passkey hinzufügen

Ein Passkey meldet dich mit der Bildschirmsperre deines Geräts (einem Fingerabdruck, deinem Gesicht oder einer PIN) statt mit einem Passwort an. Wähle „Passkey hinzufügen“ unter „Passkeys“, gib ihm unter „Name“ einen Namen, der ihn von deinen anderen Passkeys unterscheidet, etwa das Gerät, auf dem er liegt (bis zu 64 Zeichen), und wähle „Passkey hinzufügen“. Nachdem du bestätigt hast, dass du es bist, fordert dich dein Browser auf, den Passkey zu erstellen. Du kannst bis zu 20 Passkeys haben.

Jeder Passkey wird mit seinem Namen und dem Tag aufgelistet, an dem er hinzugefügt wurde. Wähle dann auf der Anmeldeseite „Mit einem Passkey anmelden“. Wenn die Zwei-Faktor-Authentifizierung eingeschaltet ist, gibst du nach dem Passkey trotzdem einen Code ein.

<!-- source: removing-a-passkey a20cc8499f98 -->
## Einen Passkey entfernen

Wähle „Entfernen“ neben dem Passkey und bestätige. Du kannst dich dann nicht mehr damit anmelden; der Passkey bleibt auf deinem Gerät, bis du ihn dort löschst. Der Server weigert sich, deinen letzten Passkey zu entfernen, wenn du kein Passwort und kein verknüpftes Konto zum Anmelden hast.

<!-- source: turning-on-two-factor-authentication edc1da7f9147 -->
## Die Zwei-Faktor-Authentifizierung einschalten

Ist die Zwei-Faktor-Authentifizierung eingeschaltet, gibst du, auf welchem Weg du dich auch anmeldest, danach einen sechsstelligen Code aus einer Authenticator-App auf deinem Smartphone oder Computer ein. Solange sie ausgeschaltet ist, steht oben bei „Sicherheit“ „Die Zwei-Faktor-Authentifizierung ist deaktiviert“: Wähle „Einschalten“.

1. Scanne den QR-Code mit deiner Authenticator-App oder gib den „Einrichtungsschlüssel“ dort von Hand ein („Kopieren“ kopiert den Schlüssel).
2. Gib den „Authentifizierungscode“ ein, den die App jetzt anzeigt, und wähle „Einschalten“.
3. Deine 10 „Wiederherstellungscodes“ werden angezeigt, dieses eine Mal. Jeder meldet dich einmal an, wenn du deine Authenticator-App nicht nutzen kannst. Wähle „Kopieren“, bewahre sie sicher auf und wähle dann „Fertig“.

„Zwei-Faktor-Authentifizierung“ erscheint dann unter „Anmeldung“, mit dem Tag, an dem du sie eingeschaltet hast.

<!-- source: signing-in-with-a-code 017f8d663296 -->
## Mit einem Code anmelden

Nach deinem Passwort, Passkey oder verknüpften Konto fragt die Anmeldeseite nach dem „Authentifizierungscode“. Gib den Code ein, den deine Authenticator-App jetzt anzeigt, oder einen deiner Wiederherstellungscodes, und wähle „Bestätigen“. Ein Code funktioniert einmal. Brauchst du länger als fünf Minuten, beginnt die Anmeldung von vorn („Erneut anmelden“).

<!-- source: making-new-recovery-codes 0ee2db151cb2 -->
## Neue Wiederherstellungscodes erstellen

Die Zeile „Zwei-Faktor-Authentifizierung“ sagt, wie viele Wiederherstellungscodes übrig sind, sobald es drei oder weniger sind. Öffne sie und wähle „Neue Codes erstellen“, gib dann einen Code aus deiner Authenticator-App oder einen noch nicht verwendeten Wiederherstellungscode ein. Du erhältst 10 neue Codes, und die alten funktionieren nicht mehr.

<!-- source: when-you-have-neither-your-app-nor-your-recovery-codes e96c6e99b35a -->
## Wenn du weder deine App noch deine Wiederherstellungscodes hast

Du kannst dich nicht selbst anmelden. Frage die Administratoren des Servers: Sobald sie sicher sind, dass das Konto dir gehört, können sie die Zwei-Faktor-Authentifizierung davon entfernen, und du meldest dich ohne Code an. Schalte sie danach wieder ein.

<!-- source: turning-off-two-factor-authentication 410c19fd8190 -->
## Die Zwei-Faktor-Authentifizierung ausschalten

Öffne „Zwei-Faktor-Authentifizierung“ unter „Anmeldung“, wähle „Ausschalten“ unter „Zwei-Faktor-Authentifizierung deaktivieren“ und gib einen Code aus deiner Authenticator-App oder einen noch nicht verwendeten Wiederherstellungscode ein.

<!-- source: linking-an-account-of-a-login-provider f7196c25e26b -->
## Ein Konto eines Anmeldeanbieters verknüpfen

Wenn der Server Anmeldeanbieter anbietet, listet „Verknüpfte Konten“ sie auf. Wähle „Verknüpfen“ neben einem, bestätige, dass du es bist, und melde dich bei diesem Dienst an: Du kehrst zu „Sicherheit“ zurück, was sagt „Dein … -Konto ist verknüpft“. Du meldest dich dann auf der Anmeldeseite mit „Mit … anmelden“ an und kannst mit diesem Dienst bestätigen, dass du es bist. Du verknüpfst ein Konto pro Dienst, und ein Konto des Dienstes, das auf diesem Server mit jemand anderem verknüpft ist, kann nicht erneut verknüpft werden.

Ein verknüpftes Konto, dessen Dienst der Server nicht mehr anbietet, sagt „Dieser Dienst kann derzeit nicht zur Anmeldung verwendet werden“.

<!-- source: unlinking-an-account 2234958b4dc4 -->
## Die Verknüpfung eines Kontos aufheben

Wähle „Verknüpfung aufheben“ und bestätige. Du kannst dich dann nicht mehr damit anmelden, und du kannst es später erneut verknüpfen. Du behältst immer einen Weg zur Anmeldung: Der Server weigert sich, die Verknüpfung deines letzten verknüpften Kontos aufzuheben, wenn du kein Passwort und keinen Passkey hast. Auf einem Server, auf dem du dich nur mit Anmeldeanbietern anmeldest, kannst du die Verknüpfung deines letzten Kontos eines Anbieters, den er anbietet, nicht aufheben.

<!-- source: signing-out-other-browsers 348a89c658dc -->
## Andere Browser abmelden

„Angemeldete Browser“ listet jeden Browser auf, der in deinem Konto angemeldet ist: seinen Browser und sein System, „Dieser Browser“ für den, den du verwendest, wann und von welcher Adresse er sich angemeldet hat und wann er zuletzt verwendet wurde. „Abmelden“ neben einem Browser lässt ihn sich erneut anmelden, um dein Konto zu nutzen; „Alle anderen abmelden“ tut das für jeden Browser außer diesem. Dein Passwort, die Zwei-Faktor-Authentifizierung und deine Apps bleiben, wie sie sind.

Wenn du eine Anmeldung nicht erkennst, melde diesen Browser ab, ändere dein Passwort und prüfe, welche Apps dein Konto nutzen können („Deine Apps prüfen“, siehe [Apps, Einladungen und deine Daten](apps-and-data.md#seeing-and-revoking-the-apps-you-allowed)).
