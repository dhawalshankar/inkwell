export const de = {
  site: {
    name: "Inkwell",
    title: "Inkwell · Lorcana Teamliga",
    tagline: "Ink well, play well.",
    skipToContent: "Zum Inhalt springen",
  },
  nav: {
    label: "Hauptnavigation",
    home: "Start",
    table: "Tabelle",
    openMenu: "Menü öffnen",
    menu: "Menü",
  },
  footer: {
    disclaimer:
      "Inkwell ist ein inoffizielles Fanprojekt und steht in keiner Verbindung zu Disney oder Ravensburger. Disney Lorcana ist eine Marke von Disney und Ravensburger.",
  },
  theme: {
    label: "Farbschema",
    system: "System",
    light: "Hell",
    dark: "Dunkel",
  },
  common: {
    close: "Schließen",
    retry: "Erneut versuchen",
    reload: "Seite neu laden",
    loading: "Lädt …",
    notifications: "Benachrichtigungen ({hotkey})",
  },
  errors: {
    loadFailed: "Das konnte nicht geladen werden.",
    network: "Keine Verbindung zum Server.",
    badResponse: "Der Server hat unerwartet geantwortet.",
    crashTitle: "Hier ist etwas schiefgelaufen.",
    crashBody: "Die Seite hat einen Fehler. Lade sie neu oder versuch es später noch einmal.",
  },
  home: {
    intro: "Die Lorcana-Teamliga: Spieltage, Tabelle, Teams und Decklisten an einem Ort.",
    toTable: "Zur Tabelle",
  },
  table: {
    title: "Tabelle",
    noSeason: "Noch keine Saison angelegt.",
    noTeams: "Noch keine Teams in dieser Saison.",
    division: (n: number) => `Division ${n}`,
    cols: {
      rank: "#",
      team: "Team",
      played: ["Sp", "Spiele"],
      wins: ["S", "Siege"],
      draws: ["U", "Unentschieden"],
      losses: ["N", "Niederlagen"],
      games: "Games",
      diff: ["+/−", "Differenz"],
      points: ["Pkt", "Punkte"],
    },
  },
  notFound: {
    title: "Seite nicht gefunden",
    body: "Diese Seite gibt es nicht (mehr). Vielleicht hilft der Weg zurück.",
    home: "Zur Startseite",
  },
} as const;
