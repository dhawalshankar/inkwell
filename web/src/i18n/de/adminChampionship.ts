const date = (day: string) => new Intl.DateTimeFormat("de-DE", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" }).format(new Date(`${day}T00:00:00Z`));

export const adminChampionship = {
  title: "Meisterschaft Liga 1",
  intro:
    "Nur Liga 1 spielt um die Meisterschaft. Nach der Nachholwoche frierst du die vollständige Tabelle ein: 1 gegen 4 und 2 gegen 3 am ersten Tag des Finalwochenendes, die Sieger am zweiten. Ein Spiel um Platz 3 gibt es nicht. Steht ein Halbfinale oder das Finale nach Tischen und Spielen gleich, entscheidet ein Bo1 der Kapitäne.",
  weekend: (semis: string, final: string) => `Halbfinals am ${date(semis)}, Finale am ${date(final)}.`,
  tableTitle: (frozen: boolean) => (frozen ? "Eingefrorene Tabelle" : "Tabelle, wie sie jetzt steht"),
  row: (rank: number, name: string, points: number, matchDiff: number, gameDiff: number) =>
    `${rank}. ${name} · ${points} ${points === 1 ? "Punkt" : "Punkte"} · Matches ${matchDiff > 0 ? "+" : ""}${matchDiff} · Spiele ${gameDiff > 0 ? "+" : ""}${gameDiff}`,
  unresolved: "Gleichstand, den die Liga klären muss",
  seedBlock: {
    seeded: "",
    manual: "In dieser Saison gibt es schon Halbfinal- oder Finalspiele, die nicht hier gesetzt wurden. Lösche sie, bevor du die Halbfinals setzt.",
    no_finals: "Der Kalender der Saison hat kein zweitägiges Finalwochenende. Leg es unter Saisonkalender an.",
    makeups: (end: string) => `Die Tabelle wird erst nach der Nachholwoche eingefroren (bis ${date(end)}).`,
    held: (n: number) => `${n === 1 ? "Ein Duell wartet" : `${n} Duelle warten`} auf eine Entscheidung der Liga.`,
    incomplete: (n: number) =>
      n > 0 ? `In Liga 1 ${n === 1 ? "fehlt noch ein Ergebnis" : `fehlen noch ${n} Ergebnisse`}.` : "In Liga 1 hat noch nicht jedes Team gegen jedes gespielt.",
    ambiguous: "Die Tabelle entscheidet die Plätze 1 bis 5 nicht eindeutig. Die Liga muss sie zuerst klären.",
  },
  advanceBlock: {
    unseeded: "",
    advanced: "",
    open: "Das Finale wartet auf die bestätigten Ergebnisse beider Halbfinals.",
    undecided: "Ein Halbfinale hat kein Ergebnis mit Sieger.",
    seeding: "Nach einer Korrektur ergibt die Tabelle andere Halbfinals. Die Liga muss entscheiden, bevor das Finale angesetzt wird.",
  },
  seedingChanged: "Achtung: Nach einer späteren Korrektur ergibt die Tabelle heute andere Halbfinals als die eingefrorene.",
  finalStale: "Achtung: Ein Halbfinale wurde korrigiert, der Sieger steht nicht mehr im Finale. Lösche das Finale, solange es nicht begonnen hat, und setze es neu.",
  champion: (name: string) => `Meister: ${name}`,
  captain: "per Kapitäns-Bo1",
  seedButton: "Tabelle einfrieren und Halbfinals setzen",
  advanceButton: "Finale setzen",
  discardButton: "Halbfinals zurückziehen",
  seedConfirm: "Tabelle einfrieren und Halbfinals setzen?",
  seedHint: "Die Tabelle wird so eingefroren, wie sie jetzt steht. Ändert sie sich bis zum Klick, wird nichts gesetzt.",
  advanceConfirm: "Finale setzen?",
  advanceHint: "Aus den bestätigten Ergebnissen der Halbfinals. Wird eins bis zum Klick korrigiert, wird nichts gesetzt.",
  discardConfirm: "Halbfinals zurückziehen?",
  discardHint: "Beide Halbfinals und die eingefrorene Tabelle werden gelöscht. Danach kannst du neu setzen.",
  seeded: "Halbfinals gesetzt",
  advanced: "Finale gesetzt",
  discarded: "Halbfinals zurückgezogen",
  semi: (n: 1 | 2, home: string, away: string) => `Halbfinale ${n}: ${home} – ${away}`,
  final: (a: string, b: string) => `Finale: ${a} – ${b}`,
};
