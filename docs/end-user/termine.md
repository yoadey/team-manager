← [Zurück zur Übersicht](./README.md)

# Termine

Der Bereich *Termine* hat drei Ansichten, umschaltbar über die Tabs oben:

- **Liste** — anstehende und vergangene Termine (Archiv) untereinander,
  mit Filter „Nur offene Rückmeldungen".
- **Kalender** — Monatsansicht. Sie nutzt die gesamte Breite und Höhe des
  Bildschirms: Auf großen Bildschirmen werden die Wochenzeilen höher und
  jeder Tag zeigt entsprechend mehr Einträge, bevor „+n" weitere
  zusammenfasst. Hat ein Tag mehr Einträge, als in seine Zeile passen, wird
  nur diese Woche höher. Mit Schreibrecht könnt ihr per Doppelklick auf einen Tag
  direkt einen neuen Termin mit vorausgewähltem Datum anlegen.
- **Abwesend** — geplante Abwesenheiten (siehe unten).

## Zu-/Absagen

Zu jedem Termin, für den ihr **nominiert** seid, könnt ihr zurückmelden:

- **Zusagen**, **Unsicher** oder **Absagen** — dazu optional ein kurzer
  Kommentar. Absage-Kommentare sehen nur die Rollen, die dafür in den
  [Team-Einstellungen](./team-einstellungen.md) freigegeben wurden; euren
  eigenen Kommentar seht ihr immer selbst.
- Reagiert ihr nicht, gilt je nach Einstellung des Termins entweder
  automatisch „zugesagt" (Standard) oder der Termin bleibt „offen", bis ihr
  aktiv zusagt.
- Wenn in diesem Zeitraum eine **geplante Abwesenheit** von euch eingetragen
  ist, werdet ihr automatisch abgesagt — ihr könnt das für einzelne Termine
  aber manuell überschreiben.
- Seid ihr für einen Termin **nicht nominiert**, könnt ihr nicht zu-/absagen.

Termine können als **Pflichttermin** markiert sein und Teil einer
**wöchentlichen Serie** sein.

## Nominierung (nur mit Schreibrecht)

Wer im Modul *Termine* „Schreiben" hat, kann festlegen, welche Rollen zu
einem Termin nominiert werden — nur nominierte Mitglieder können
zu-/absagen. Termine anlegen, bearbeiten, absagen, aktivieren oder löschen
funktioniert ebenfalls nur mit „Schreiben". Bei Serienterminen wird bei
diesen Aktionen gefragt, ob nur der einzelne Termin oder die ganze Serie
betroffen sein soll — ein gelöschter Termin ist unwiderruflich weg, ein
**abgesagter** Termin bleibt dagegen sichtbar (Rückmeldungen sind dann
nicht mehr nötig) und kann später wieder aktiviert werden.

„Die ganze Serie" meint dabei immer nur die Termine **ab heute**. Bereits
stattgefundene Termine bleiben mit ihren Rückmeldungen und Kommentaren
erhalten — weder ein Löschen noch ein Absagen oder Bearbeiten der Serie
verändert sie nachträglich, damit die Statistik weiterhin abbildet, was
tatsächlich passiert ist. Nur der Termin, von dem aus ihr die Aktion
auslöst, ist immer betroffen, auch wenn er in der Vergangenheit liegt.

## Mehrtägige Termine

Beim Anlegen oder Bearbeiten eines nicht-wiederkehrenden Termins könnt ihr
zusätzlich zum Datum ein **Enddatum** angeben, z. B. für ein
Trainingslager oder eine mehrtägige Fahrt. Der Termin erscheint dann im
Kalender an jedem Tag des Zeitraums (mit Kennzeichnung „Tag 2/3" usw.) und
gilt so lange als „anstehend", bis der letzte Tag vorbei ist. Beginn und
Ende beziehen sich dann auf den ersten bzw. letzten Tag: ein Trainingslager
von Freitag 20:00 bis Sonntag 17:00 tragt ihr mit Beginn 20:00 und Ende
17:00 ein – das Ende darf also früher am Tag liegen als der Beginn. Ein
mehrtägiger Termin kann nicht gleichzeitig Teil einer wöchentlichen Serie
sein; um ihn wieder zu einem eintägigen Termin zu machen, das Enddatum-Feld
beim Bearbeiten einfach leeren.

## Termin duplizieren

Über den Button *Duplizieren* in der Detailansicht eines Termins (nur mit
Schreibrecht) öffnet sich das Anlegen-Formular, vorausgefüllt mit allen
Angaben des Termins (Titel, Ort, Zeiten, Notiz, mehrtägiger Zeitraum) —
Serienzugehörigkeit wird dabei nicht übernommen, der neue Termin ist immer
eigenständig. Datum (und ggf. Enddatum) sind vor dem Speichern noch
anzupassen.

## Geplante Abwesenheiten

Über *Abwesend → Eigene Abwesenheit eintragen* könnt ihr einen Zeitraum
(z. B. Urlaub) mit optionalem Grund hinterlegen. Für alle Termine in diesem
Zeitraum werdet ihr automatisch abgesagt; einzelne Termine könnt ihr davon
unabhängig manuell überschreiben.

## Kalender-Export

Über *Exportieren* auf der Kalender-Ansicht lassen sich eure Termine in
einen externen Kalender einbinden:

- **Kalenderdatei (.ics) herunterladen** — fügt die aktuell aktiven Termine
  einmalig eurem Kalender hinzu.
- **Automatisch abonnieren (Abo-Link)** — der Link hält euren Kalender in
  Google Kalender, Apple Kalender und Outlook automatisch aktuell; neue und
  geänderte Termine erscheinen ohne erneuten Export. Über *Link erneuern*
  könnt ihr den Link jederzeit widerrufen (der alte Link funktioniert danach
  nicht mehr).
- **Inhalt des Abos** — im selben Dialog legt ihr fest, welche Termintypen
  (Training, Wettkampf/Auftritt, Team-Event) und ob Geburtstage der
  Mitglieder im Abo enthalten sind. Die Auswahl gilt sofort für den
  bestehenden Abo-Link, ohne dass ihr euch neu anmelden müsst. Geburtstage
  erscheinen nur, wenn ihr auch in der App Mitglieder-Daten mit Leserechten
  einsehen dürft.

## Statistik

Wie regelmäßig Termine wahrgenommen werden, seht ihr im Bereich
[Statistik](./statistik.md).
