import type { AdminResult, ResultInput, ResultTable, Winner } from "../../../api/adminResults";

export type GameSlot = { winner: Winner | ""; overtime: boolean; awarded: boolean; aOnPlay: boolean | null };

export type FormTable = {
  tableNo: number;
  playerA: number | null;
  playerB: number | null;
  inkA: string[];
  inkB: string[];
  deckA: number | null;
  deckB: number | null;
  games: GameSlot[];
};

export type ResultForm = { tables: FormTable[]; scoreA: string; scoreB: string; complete: boolean };

export const isDecider = (tableNo: number) => tableNo > 3;

const emptyGame = (): GameSlot => ({ winner: "", overtime: false, awarded: false, aOnPlay: null });

export function emptyTable(tableNo: number): FormTable {
  return { tableNo, playerA: null, playerB: null, inkA: [], inkB: [], deckA: null, deckB: null, games: isDecider(tableNo) ? [emptyGame()] : [emptyGame(), emptyGame()] };
}

const inks = (combo: string | null) => (combo ? combo.split("_") : []);

function fromTable(t: ResultTable): FormTable {
  const table = emptyTable(t.tableNo);
  table.playerA = t.playerA;
  table.playerB = t.playerB;
  table.inkA = inks(t.inkA);
  table.inkB = inks(t.inkB);
  table.deckA = t.deckA;
  table.deckB = t.deckB;
  t.games.forEach((g, i) => {
    if (i < table.games.length) table.games[i] = { winner: g.winner, overtime: g.overtime, awarded: g.awarded, aOnPlay: g.aOnPlay };
  });
  return table;
}

// fromMatch is the editor's form for a match: tables 1-3 always, then its deciders.
export function fromMatch(m: AdminResult): ResultForm {
  const byNo = new Map(m.tables.map((t) => [t.tableNo, t]));
  const tables = [1, 2, 3].map((no) => (byNo.has(no) ? fromTable(byNo.get(no)!) : emptyTable(no)));
  for (const t of m.tables) if (isDecider(t.tableNo)) tables.push(fromTable(t));
  return { tables, scoreA: m.scoreA == null ? "" : String(m.scoreA), scoreB: m.scoreB == null ? "" : String(m.scoreB), complete: m.hasResult };
}

const played = (t: FormTable) => t.games.filter((g) => g.winner !== "");

const blank = (t: FormTable) =>
  t.playerA == null && t.playerB == null && t.inkA.length === 0 && t.inkB.length === 0 && t.deckA == null && t.deckB == null && played(t).length === 0;

const combo = (inks: string[]) => (inks.length ? [...inks].sort().join("_") : null);

const scoreValue = (s: string) => (s.trim() === "" ? null : Number(s));

// toBody is what the server gets; a table with nothing entered is left out.
// index maps each table sent back to the form's table, for field errors.
export function toBody(form: ResultForm): { body: ResultInput; index: number[] } {
  const index: number[] = [];
  const tables: ResultTable[] = [];
  form.tables.forEach((t, i) => {
    if (blank(t)) return;
    index.push(i);
    tables.push({
      tableNo: t.tableNo,
      playerA: t.playerA,
      playerB: t.playerB,
      inkA: combo(t.inkA),
      inkB: combo(t.inkB),
      deckA: t.deckA,
      deckB: t.deckB,
      games: played(t).map((g, j) => ({ gameNo: j + 1, winner: g.winner as Winner, overtime: g.overtime, awarded: g.awarded, aOnPlay: g.aOnPlay })),
    });
  });
  return { body: { tables, scoreA: scoreValue(form.scoreA), scoreB: scoreValue(form.scoreB), complete: form.complete }, index };
}

export function tableScore(t: FormTable): [number, number] {
  let a = 0;
  let b = 0;
  for (const g of t.games) {
    if (g.winner === "a") a++;
    if (g.winner === "b") b++;
  }
  return [a, b];
}

export function gamesScore(tables: FormTable[]): [number, number] {
  return tables.reduce<[number, number]>(
    ([a, b], t) => {
      const [x, y] = tableScore(t);
      return [a + x, b + y];
    },
    [0, 0],
  );
}

export function score(form: ResultForm): { a: number; b: number; official: boolean } {
  const a = scoreValue(form.scoreA);
  const b = scoreValue(form.scoreB);
  if (a != null && b != null && !Number.isNaN(a) && !Number.isNaN(b)) return { a, b, official: true };
  const [x, y] = gamesScore(form.tables);
  return { a: x, b: y, official: false };
}

// canAddDecider: a knockout match level in games after something was played,
// whose last decider (if any) has been played too.
export function canAddDecider(form: ResultForm, knockout: boolean) {
  if (!knockout || form.tables.length >= 9) return false;
  const [a, b] = gamesScore(form.tables);
  const last = form.tables.at(-1)!;
  const anyPlayed = form.tables.some((t) => played(t).length > 0);
  return a === b && anyPlayed && (!isDecider(last.tableNo) || played(last).length > 0);
}

export const sameForm = (x: ResultForm, y: ResultForm) => JSON.stringify(toBody(x).body) === JSON.stringify(toBody(y).body);
