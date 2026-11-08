export const overlay = {
  title: { scoreboard: "Overlay: Spielstand", decks: "Overlay: Decks", lore: "Overlay: Lore" },
  invalid: "Overlay-Link ungültig",
  noMatch: "Kein Match aktiv",
  score: (a: number, b: number) => `${a} zu ${b}`,
  gameMarks: (table: string, a: number, b: number) => `${table}: ${a} zu ${b}`,
  seatedLater: "Aufstellung folgt",
  inksLater: "Inks folgen",
  lore: (who: string, n: number) => `${who}: ${n} Lore`,
};
