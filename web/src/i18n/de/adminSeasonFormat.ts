export const adminSeasonFormat = {
  seasonFormat: {
    menu: "Deckformat",
    title: (season: string) => `Deckformat der ${season}`,
    intro: "Welche Karten in den Decks der Saison legal sind. Das Regelwerk legt kein Format fest; ohne Auswahl gilt das Kernformat von Lorcast.",
    introDach:
      "Welche Karten in den Decks der Saison legal sind. Das Ligakonzept 2027 legt Core Constructed fest (§4.1); ohne Auswahl gilt das Kernformat von Lorcast.",
    mode: "Legal sind",
    core: "Karten des Kernformats (Lorcast)",
    coreHint: "Was Lorcast im Kernformat als legal führt; dort gebannte Karten sind gebannt.",
    sets: "Karten ausgewählter Sets",
    setsHint: "Eine Karte ist legal, wenn sie in einem der Sets gedruckt wurde, auch als Nachdruck.",
    setsLegend: "Legale Sets",
    noSets: "Es sind noch keine Karten synchronisiert.",
    setLabel: (code: string, name: string) => `${name} (${code})`,
    banned: "Zusätzlich gebannte Karten",
    bannedHint: "Eine Karte pro Zeile, wie in Decklisten: „Name - Version“.",
    pickSets: "Wähle mindestens ein Set.",
    saved: "Deckformat gespeichert.",
    summaryCore: "Kernformat",
    summarySets: (n: number) => (n === 1 ? "1 Set" : `${n} Sets`),
    summaryBanned: (n: number) => `${n} gebannt`,
  },
} as const;
