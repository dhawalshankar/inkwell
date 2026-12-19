export const adminQualiRating = {
  qualiRating: {
    title: "Saisonbezug",
    provisionalBadge: "Vorläufig",
    provisional:
      "Vorläufig, bis der Ligarat entscheidet: Die Ligaleitung legt mit Begründung fest, für welche Saison-ELO die Einzel-Bo3s dieser Qualifikation zählen. Das legt weder das Turnierformat noch die Wertung fest.",
    decides: (season: string) => `Entscheidet die Relegation von ${season}`,
    decidesNone: "Entscheidet keine Saison-Relegation",
    rated: (season: string) => `Zählt für die ELO von ${season}`,
    ratedNone: "Zählt für keine Saison-ELO",
    format: (name: string) => `Regelwerk: ${name}`,
    assigned: (at: string, by: string | null) => `Zuletzt festgelegt am ${at}${by ? ` von ${by}` : ""}`,
    unassigned: "Noch nicht von der Ligaleitung festgelegt: Es gilt, was beim Anlegen galt.",
    locked: "Steht fest, seit das Turnier begonnen hat.",
    open: "Lässt sich nur vor der ersten Runde ändern.",
    change: "ELO-Saison festlegen",
    dialog: {
      title: "ELO-Saison festlegen",
      intro:
        "Die Relegationssaison bleibt, wie sie ist. Mit einer ELO-Saison läuft das Turnier nach Ligakonzept 2027; ohne fällt es auf das Regelwerk seiner Relegationssaison zurück.",
      ratingSeason: "Zählt für die ELO von",
      none: "Keiner Saison",
      hint: "Nur Saisons nach Ligakonzept 2027.",
      reason: "Begründung",
      reasonHint: "Pflicht, höchstens 500 Zeichen. Steht im Protokoll und hier im Turnier.",
      saved: "ELO-Saison gespeichert.",
    },
  },
};
