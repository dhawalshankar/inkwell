import type { ResultRow } from "../../api/adminCommunity";
import { de } from "../../i18n/de";

const t = de.admin.community.parse;

type Column = keyof ResultRow;

const headers: Record<string, Column> = {
  name: "name",
  spieler: "name",
  spielerin: "name",
  player: "name",
  person: "name",
  platz: "place",
  place: "place",
  rang: "place",
  rank: "place",
  platzierung: "place",
  siege: "wins",
  wins: "wins",
  s: "wins",
  w: "wins",
  niederlagen: "losses",
  losses: "losses",
  n: "losses",
  l: "losses",
  unentschieden: "draws",
  draws: "draws",
  u: "draws",
  d: "draws",
  punkte: "points",
  points: "points",
  pkt: "points",
};

const positional: Column[] = ["place", "name", "wins", "losses", "draws", "points"];

type Raw = Partial<Record<Column, string>>;

function row(raw: Raw, line: number): { ok: true; row: ResultRow } | { ok: false; error: string } {
  const name = (raw.name ?? "").trim().replace(/\s+/g, " ");
  const place = Number((raw.place ?? "").trim());
  if (!Number.isInteger(place) || place < 1) return { ok: false, error: t.noPlace(line) };
  if (!name) return { ok: false, error: t.noName(line) };
  const num = (v: string | undefined) => {
    const s = (v ?? "").trim();
    if (s === "") return null;
    const n = Number(s);
    return Number.isInteger(n) && n >= 0 ? n : NaN;
  };
  const [wins, losses, draws, points] = [num(raw.wins), num(raw.losses), num(raw.draws), num(raw.points)];
  if ([wins, losses, draws, points].some((n) => Number.isNaN(n))) return { ok: false, error: t.badNumber(line) };
  return { ok: true, row: { name, place, wins: wins ?? 0, losses: losses ?? 0, draws: draws ?? 0, points } };
}

function fromJSON(text: string) {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    return { rows: [], errors: [t.json] };
  }
  const list = Array.isArray(data) ? data : (data as { results?: unknown })?.results;
  if (!Array.isArray(list)) return { rows: [], errors: [t.json] };
  const rows: ResultRow[] = [];
  const errors: string[] = [];
  list.forEach((item, i) => {
    const raw: Raw = {};
    for (const [k, v] of Object.entries((item ?? {}) as Record<string, unknown>)) {
      const col = headers[k.toLowerCase()];
      if (col && v !== null && v !== undefined) raw[col] = String(v);
    }
    const r = row(raw, i + 1);
    if (r.ok) rows.push(r.row);
    else errors.push(r.error);
  });
  return { rows, errors };
}

// parseResults reads a pasted results list: JSON (an array, or {results: [...]})
// or CSV/TSV split by ";", "," or tabs, with a header naming the columns or
// in the order place, name, wins, losses, draws, points.
export function parseResults(text: string): { rows: ResultRow[]; errors: string[] } {
  const trimmed = text.trim();
  if (trimmed.startsWith("[") || trimmed.startsWith("{")) return fromJSON(trimmed);
  const lines = text.split(/\r?\n/);
  let columns = positional;
  const rows: ResultRow[] = [];
  const errors: string[] = [];
  let first = true;
  lines.forEach((line, i) => {
    if (!line.trim()) return;
    const sep = line.includes("\t") ? "\t" : line.includes(";") ? ";" : ",";
    const cells = line.split(sep).map((c) => c.trim());
    if (first) {
      first = false;
      const named = cells.map((c) => headers[c.toLowerCase()]);
      if (named.includes("name") && named.includes("place")) {
        columns = named as Column[];
        return;
      }
    }
    const raw: Raw = {};
    cells.forEach((c, j) => {
      if (columns[j]) raw[columns[j]] = c;
    });
    const r = row(raw, i + 1);
    if (r.ok) rows.push(r.row);
    else errors.push(r.error);
  });
  return { rows, errors };
}
