export const adminDuelConfirmations = {
  section: "Admin-Bestätigungen",
  intro: (season: string) =>
    `Ergebnisse, die die Ligaleitung in ${season} stellvertretend für ein Team bestätigt hat, mit Begründung. Neueste zuerst.`,
  provisional:
    "Vorläufige Regelung, vom Ligarat noch nicht beschlossen: Eine Admin-Bestätigung ist eine Ausnahme und braucht immer eine Begründung. Nach einer Ergebniskorrektur gilt sie nicht mehr.",
  noSeason: "Gerade läuft keine Saison.",
  empty: "In dieser Saison hat die Ligaleitung noch kein Ergebnis für ein Team bestätigt.",
  whenCol: "Zeitpunkt",
  matchCol: "Begegnung",
  teamCol: "Für Team",
  adminCol: "Admin",
  reasonCol: "Begründung",
  matchday: (n: number) => `Spieltag ${n}`,
  revision: (n: number) => `Stand ${n}`,
  unnamedAdmin: (id: number | null) => (id === null ? "Gelöschtes Konto" : `Konto #${id}`),
};
