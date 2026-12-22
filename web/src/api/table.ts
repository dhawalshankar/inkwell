import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";

export type Move = "" | "up" | "down" | "out" | "relegation" | "qualifier_relegation";
export type FormResult = "W" | "D" | "L";

export type TableRow = {
  team: string;
  slug: string;
  played: number;
  wins: number;
  draws: number;
  losses: number;
  gameWins: number;
  gameLosses: number;
  points: number;
  rank: number;
  logoSlug: string | null;
  form: FormResult[];
  playoffs: boolean;
  move: Move;
  // Already taken off points; 0 without a deduction.
  pointDeduction: number;
} & Partial<DachColumns>;

// A dach2027 row: wins, draws and losses count duels, a match is one of a
// duel's four tables.
export type DachColumns = {
  matchWins: number;
  matchDraws: number;
  matchLosses: number;
  matchDiff: number;
  gameDiff: number;
  noShows: number;
  // Level with a neighbour after playing, by every rule: the rank is shared until the league decides.
  unresolved: boolean;
};

export type TableFormat = "legacy" | "dach2027";

export type HeldReason = "no_show_margin";

// A published duel the table leaves out until the league decides how it counts.
export type HeldDuel = { matchId: number; teamA: string; teamB: string; reason: HeldReason };

// How a dach2027 table counts what the official rules leave open; noShow is
// null while the league has not decided.
export type TablePolicy = { noShow: NoShowPolicy | null };

// provisional: a stakeholder decision the league council has not sanctioned yet.
export type NoShowPolicy = { matches: number; games: number; provisional: boolean };

// dach2027 marks a season played in Liga 1 and Liga 2 instead of divisions.
export type SeasonOption = { id: number; name: string; current: boolean; dach2027?: boolean };

export type TableResponse = {
  division: string;
  divisionNo: number;
  rows: TableRow[];
  season: number | null;
  currentSeason: number | null;
  seasons: number[];
  seasonOptions: SeasonOption[];
  divisions: number[];
  generatedAt: number;
  format: TableFormat;
  held?: HeldDuel[];
  policy?: TablePolicy;
  // The division's newest matchday with a result; null before the first one.
  progress: MatchdayProgress | null;
};

export type MatchdayProgress = { matchday: number; matchdays: number; played: number; matches: number };

export function seasonQuery(season?: number) {
  return season === undefined ? "" : `?season=${season}`;
}

export function useTable(division: number, season?: number) {
  return useQuery({
    queryKey: ["table", division, season ?? null],
    queryFn: ({ signal }) => getJSON<TableResponse>(`/api/table/${division}${seasonQuery(season)}`, signal),
    placeholderData: keepPreviousData,
  });
}
