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
};

export type SeasonOption = { id: number; name: string; current: boolean };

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
};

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
