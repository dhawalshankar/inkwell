import type { Matchday } from "../api/matches";

// currentMatchday is the matchday running on day ("YYYY-MM-DD"), else the next
// one, else the last; undefined without dated matchdays.
export function currentMatchday(matchdays: Matchday[], day: string): Matchday | undefined {
  const dated = matchdays.filter((m) => m.dateFrom && m.dateTo).sort((a, b) => a.dateFrom!.localeCompare(b.dateFrom!));
  return dated.find((m) => m.dateTo! >= day) ?? dated.at(-1);
}
