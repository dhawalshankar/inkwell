import { useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";

export type Team = { slug: string; name: string };

export type StandingRow = {
  rank: number;
  team: Team;
  played: number;
  wins: number;
  draws: number;
  losses: number;
  gameWins: number;
  gameLosses: number;
  points: number;
};

export type TableResponse = {
  season: { id: number; name: string } | null;
  divisions: { division: number; rows: StandingRow[] }[];
};

export function useTable() {
  return useQuery({
    queryKey: ["table"],
    queryFn: ({ signal }) => getJSON<TableResponse>("/api/public/table", signal),
  });
}
