import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

export type QualiBo3Status = "completed" | "forfeit" | "conceded";
export type QualiBo3Winner = "a" | "b" | "draw";
export type QualiBo3ForfeitBy = "a" | "b" | "both";

export type QualiBo3Table = {
  table: number;
  kind?: "table";
  status: QualiBo3Status;
  playerA: number | null;
  playerB: number | null;
  gamesA: number;
  gamesB: number;
  winner?: QualiBo3Winner;
  forfeitBy?: QualiBo3ForfeitBy;
};

export type QualiBo3Revision = {
  revision: number;
  reason: string | null;
  enteredBy: number | null;
  enteredAt: string;
  tables: QualiBo3Table[];
};

export type QualiSide = {
  participant: number;
  teamId: number;
  teamName: string;
  roster: { id: number; name: string }[];
};

export type QualiBo3s = {
  pairing: number;
  tournament: number;
  seasonId: number | null;
  ratingSeasonId?: number | null;
  // "dach2027" is captured per Bo3; anything else keeps the team result only.
  format: string;
  round: number;
  status: string;
  gamesA: number | null;
  gamesB: number | null;
  a: QualiSide;
  b: QualiSide | null;
  currentRevision: number;
  revisions: QualiBo3Revision[];
  revision?: number;
  created?: boolean;
};

export type QualiBo3Entry = {
  tournamentId: number;
  baseRevision: number;
  reason: string;
  tables: QualiBo3Table[];
};

export const qualiBo3sKey = (pairing: number) => ["admin", "quali", "bo3s", pairing] as const;

const fetchBo3s = (pairing: number, signal?: AbortSignal) => getJSON<QualiBo3s>(`/api/admin/quali/pairings/${pairing}/bo3s`, signal);

export function useQualiBo3s(pairing: number | null) {
  return useQuery({
    queryKey: qualiBo3sKey(pairing ?? 0),
    queryFn: ({ signal }) => fetchBo3s(pairing!, signal),
    enabled: pairing !== null,
    staleTime: 30_000,
  });
}

export function useQualiBo3sMany(pairings: number[]) {
  return useQueries({
    queries: pairings.map((p) => ({
      queryKey: qualiBo3sKey(p),
      queryFn: ({ signal }: { signal: AbortSignal }) => fetchBo3s(p, signal),
      staleTime: 30_000,
    })),
  });
}

export function useSubmitQualiBo3s(pairing: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (entry: QualiBo3Entry) => postJSON<QualiBo3s>(`/api/admin/quali/pairings/${pairing}/bo3s`, entry),
    onSuccess: (body) => {
      client.setQueryData(qualiBo3sKey(pairing), body);
      void client.invalidateQueries({ queryKey: ["elo"] });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
    },
  });
}
