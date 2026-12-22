import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";
import type { SeasonOption, TableFormat } from "./table";

export type ComboStat = {
  combo: string;
  label: string;
  decks: number;
  games: number;
  wins: number;
  losses: number;
  draws: number;
  winrate: number; // percent
  inks: string[];
};

export type OvertimeByMatchday = { spieltag: number; totalGames: number; overtimeGames: number; percent: number };

export type StatsResponse = {
  division: string;
  spieltag: string;
  set: "all" | number;
  season: number | null;
  availableSeasons: number[];
  currentSeason: number | null;
  availableSpieltage: number[];
  availableSets: { setNumber: number; label: string; spieltage: number[] }[];
  summary: {
    publishedMatches: number;
    matchesWithInks: number;
    matchesWithoutInks: number;
    totalSingleGames: number;
    overtimeSingleGames: number;
    overtimePercent: number;
    drawnSingleGames: number;
    timedDraws: number;
  };
  inkCombos: ComboStat[];
  highlightCombo: ComboStat | null;
  highlightMinDecks: number;
  overtimeBySpieltag: OvertimeByMatchday[];
  seasonOptions: SeasonOption[];
  divisions: number[];
  format: TableFormat;
  generatedAt: number;
};

export type StatsFilters = { season?: number; division?: number; spieltag?: number; set?: number };

export function statsPath(f: StatsFilters) {
  const q = new URLSearchParams();
  for (const key of ["season", "division", "spieltag", "set"] as const) {
    if (f[key] !== undefined) q.set(key, String(f[key]));
  }
  const s = q.toString();
  return `/api/public/stats${s ? `?${s}` : ""}`;
}

export function useStats(f: StatsFilters) {
  return useQuery({
    queryKey: ["stats", f.season ?? null, f.division ?? null, f.spieltag ?? null, f.set ?? null],
    queryFn: ({ signal }) => getJSON<StatsResponse>(statsPath(f), signal),
    placeholderData: keepPreviousData,
  });
}
