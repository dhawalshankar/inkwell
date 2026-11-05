import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";
import type { SeasonOption } from "./table";
import { seasonQuery } from "./table";

export type EloPlayer = {
  playerId: number;
  name: string;
  teamName: string;
  slug: string;
  division: string;
  imageUrl: string | null;
  elo: number;
  games: number;
  wins: number;
  losses: number;
  peak: number;
  logoSlug: string | null;
  rank: number;
  draws: number;
  teamSlug: string;
  divisionNo: number;
  prize: number | null;
};

export type EloDivision = { division: string; divisionNo: number; players: EloPlayer[] };

export type EloResponse = {
  season: number | null;
  currentSeason: number | null;
  isCurrent: boolean;
  availableSeasons: number[];
  startElo: number;
  kFactor: number;
  prizes: number[] | null;
  includesPlayoffs: boolean;
  divisions: EloDivision[];
  seasonOptions: SeasonOption[];
  generatedAt: number;
};

export function useElo(season?: number) {
  return useQuery({
    queryKey: ["elo", season ?? null],
    queryFn: ({ signal }) => getJSON<EloResponse>(`/api/public/elo${seasonQuery(season)}`, signal),
    placeholderData: keepPreviousData,
  });
}
