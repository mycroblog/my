<!-- source: the-servers-costs-and-income 4b52f81c50fa -->
# Die Kosten und Einnahmen des Servers

Ein Server kann veröffentlichen, was sein Betrieb kostet und was seine Unterstützer dazu zahlen. Seine Administratoren entscheiden, wie viel sie veröffentlichen, und viele Server veröffentlichen nichts. Die eigenen Zahlungen einer Person werden nie gezeigt, nur Summen.

<!-- source: where-to-find-them e99a8b6cdbf5 -->
## Wo du sie findest

„Kosten und Einnahmen“ öffnet sich über „Kosten und Finanzierung“ auf der Seite „Info“ des Servers, wo der Server seine Kosten, seine Einnahmen oder sein Finanzierungsbarometer veröffentlicht. Jeder kann diese Seite lesen, angemeldet oder nicht. Wo der Server sein Finanzierungsbarometer zeigt, führt auch „Finanzierung“ im Menü dorthin, und auf manchen Servern zeigt ein Abschnitt „Finanzierung“ neben der Timeline das Barometer auf breiten Bildschirmen.

Manche Personen dürfen mehr lesen: Personen, deren Rolle die Berechtigung hat, die Finanzen des Servers zu lesen, die ein Unterstützungsplan geben kann (siehe [Deinen Server unterstützen](supporters.md#what-a-plan-gives)). Für sie öffnet „Serverfinanzen“ in der Navigation dieselbe Monatsseite mit allem darauf, was auch immer der Server veröffentlicht. Alle anderen Angemeldeten, die sie öffnen, lesen „Nur Personen, die die Finanzen dieses Servers lesen dürfen, sehen diese Seite.“

<!-- source: this-months-funding d662709dbe98 -->
## Die Finanzierung dieses Monats

Das Finanzierungsbarometer, „Finanzierung dieses Monats“, zeigt, wie viel des Ziels dieses Monats die Einnahmen des Monats bisher decken, als Prozentzahl, und darunter, was das Ziel ist: „des monatlichen Ziels von 20.000 ¥“, ein Betrag, den die Administratoren festlegen, oder „der Kosten von November gedeckt, gezählt in JPY“ („November ist gedeckt, gezählt in JPY“, sobald es so weit ist). Ein Server, der nur die Prozentzahl zeigt, sagt nicht, welches von beiden gilt, und das Barometer nennt „des Finanzierungsziels für November“. Wo der Server die Beträge zeigt, nennt die Seite „Kosten und Einnahmen“ sie in dieser Zeile („12.000 ¥ des monatlichen Ziels von 20.000 ¥“). Es zählen nur die Einnahmen in der Währung des Ziels, es sei denn, der Server rechnet seine Summen in eine Währung um: Dann zählen die Einnahmen in jeder Währung, umgerechnet. „Die Kosten dieses Monats enthalten eine Schätzung, daher kann sich das noch ändern.“ bedeutet, dass ein Teil der Kosten noch nicht abgerechnet ist (siehe [Warum sich aktuelle Zahlen ändern](#why-recent-figures-change)).

<!-- source: reading-a-month 54f504cc6441 -->
## Einen Monat lesen

Die Seite zeigt einen Monat, zunächst den aktuellen („Bisher“). Die Pfeile neben dem Monat, der Monat selbst (eine Liste aller Monate) und die Liste „Alle Monate“ öffnen einen anderen, und die Adresse behält ihn, sodass ein Monat verlinkt werden kann. Der Monat liest sich als eine Aufstellung: „Einnahmen“, dann die Kosten nach Kategorie („Server“, „Datenbank“, „Speicher“, „Netzwerk“, „Domain“, „E-Mail“, „Software“, „Sonstiges“), mit jedem Anbieter, der bezahlten Firma, unter seiner Kategorie, wo der Server die Aufschlüsselung veröffentlicht, dann „Kosten gesamt“ und „Saldo“, die Einnahmen abzüglich der Kosten. Manche Server veröffentlichen nur die Kosten oder nur die Einnahmen, und die Seite sagt, was sie nicht veröffentlichen; der Saldo wird nur gezeigt, wo beides da ist. Personen, die die Finanzen des Servers lesen, sehen auch die Posten des Monats, auf manchen Servern mit dem Namen oder der Notiz der Administratoren zu jeder Kostenposition.

Eine Zahlung, die mehr als einen Monat abdeckt, wie eine Jahresrechnung oder ein Jahresabonnement, wird tageweise auf den abgedeckten Zeitraum aufgeteilt, um zu zeigen, was ein Monat kostet. „So werden diese Zahlen gezählt“ nennt die übrigen Regeln: Monate sind Kalendermonate ohne Zeitzone, und die Rechnungen und Zahlungen jedes Anbieters fallen auf ihre Daten in dessen Zeitzone.

„Alle Monate“ listet die Monate unter jedem Jahr auf, zuerst die Summe des Jahres; ein Monat öffnet seine Aufstellung.

<!-- source: income-from-supporters 1137168edc65 -->
## Einnahmen von Unterstützern

„Einnahmen“ ist das, was Unterstützer über den Zahlungsanbieter des Servers bezahlt haben, durch das Abonnieren eines Plans oder durch Trinkgelder, abzüglich der Gebühren des Anbieters. Eine Erstattung wird in dem Zeitraum abgezogen, in dem sie erfolgte. Wer was bezahlt hat, wird nie gezeigt.

Manche Server veröffentlichen auch „Mitglieder nach Plan“, wie viele Personen jeder Plan jetzt hat, nie, was jede zahlt. „Die Einnahmen enthalten Trinkgelder.“ darunter bedeutet, dass auch Trinkgelder in den Einnahmen sind; wie viel sie ausmachen, wird nicht gezeigt.

<!-- source: why-recent-figures-change c3bd04206d5a -->
## Warum sich aktuelle Zahlen ändern

Kosten, die ein Server von seinem Cloud-Anbieter importiert, sind Schätzungen, bis der Anbieter die Rechnung des Monats abschließt, sodass sich die Zahlen dieses und des letzten Monats noch ändern können. „Schätzung“ kennzeichnet sie in den Tabellen. Eine abgeschlossene Rechnung kann später noch korrigiert werden. Einnahmen erscheinen, sobald der Server die Zahlung vom Zahlungsanbieter zurückgelesen hat, und eine spätere Erstattung senkt die Einnahmen des Zeitraums, in dem sie erfolgte.

<!-- source: currencies 732b6573b402 -->
## Währungen

Jede Währung wird für sich gezählt: Ein Monat mit Kosten in US-Dollar und in Yen zeigt beides, untereinander, und jede Währung hat ihren eigenen Saldo. Hat der Server eine Basiswährung, werden die Beträge zusätzlich in diese umgerechnet gezeigt, als Schätzung mit „≈“ markiert, mit den ursprünglichen Beträgen darunter in der Aufstellung des Monats; die verwendeten Kurse stehen auf der Seite `/about/costs/rates`.
