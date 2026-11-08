import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

// Playoffs and relegation (/admin/playoffs).

export type KnockoutStage = "semi1" | "semi2" | "final" | "third" | "div1_relegation" | "qualifier_relegation";

export type PlayoffTeam = { slug: string; name: string };

export type PlayoffSeed = PlayoffTeam & { rank: number; points: number };

export type AdminKnockout = {
  id: number;
  stage: KnockoutStage;
  teamA: PlayoffTeam;
  teamB: PlayoffTeam;
  scheduledAt: string | null;
  // The same moment in German time, as a datetime-local value ("2026-01-31T19:30").
  localDate: string | null;
  isLive: boolean;
  hasResult: boolean;
  published: boolean;
  scoreA: number | null;
  scoreB: number | null;
  winner: "a" | "b" | null;
  deciders: number;
  games: number;
  imported: boolean;
  // Why it can't be deleted; null if it can.
  blocked: "result" | "next" | null;
};

export type PlayoffDivision = {
  division: number;
  complete: boolean;
  openMatches: number;
  seeds: PlayoffSeed[];
  semi1: AdminKnockout | null;
  semi2: AdminKnockout | null;
  final: AdminKnockout | null;
  third: AdminKnockout | null;
  canSeed: boolean;
  canAdvance: boolean;
  advanceBlocked: "unpublished" | null;
};

export type AdminRelegation = {
  available: boolean;
  complete: boolean;
  openMatches: number;
  directMoves: number;
  div1: { upper: PlayoffSeed | null; lower: PlayoffSeed | null; match: AdminKnockout | null; canCreate: boolean };
  qualifier: { team: PlayoffSeed | null; qualifiers: PlayoffTeam[]; match: AdminKnockout | null; canCreate: boolean };
};

export type AdminPlayoffs = {
  season: { id: number; name: string; current: boolean } | null;
  seasons: { id: number; name: string; current: boolean }[];
  divisions: PlayoffDivision[];
  relegation: AdminRelegation;
};

export type RelegationKind = "div1" | "qualifier";

export function useAdminPlayoffs(season: number | undefined) {
  return useQuery({
    queryKey: ["admin", "playoffs", season ?? null],
    queryFn: ({ signal }) => getJSON<AdminPlayoffs>(`/api/admin/playoffs${season ? `?season=${season}` : ""}`, signal),
  });
}

// Postseason matches show on the public bracket, calendar and match pages, so everything is refetched.
function usePlayoffsMutation<V, R>(fn: (vars: V) => Promise<R>) {
  const client = useQueryClient();
  return useMutation({ mutationFn: fn, onSuccess: () => void client.invalidateQueries() });
}

export const useSeedPlayoffs = () =>
  usePlayoffsMutation((v: { season: number; division: number }) => postJSON<AdminPlayoffs>("/api/admin/playoffs/seed", v));

export const useAdvancePlayoffs = () =>
  usePlayoffsMutation((v: { season: number; division: number }) => postJSON<AdminPlayoffs>("/api/admin/playoffs/advance", v));

export const useCreateRelegation = () =>
  usePlayoffsMutation((v: { season: number; kind: RelegationKind }) => postJSON<AdminPlayoffs>("/api/admin/playoffs/relegation", v));

export const useScheduleKnockout = () =>
  usePlayoffsMutation((v: { id: number; scheduledAt: string | null }) =>
    postJSON<AdminKnockout>(`/api/admin/playoffs/${v.id}`, { scheduledAt: v.scheduledAt }),
  );

export const useDeleteKnockout = () => usePlayoffsMutation((id: number) => postJSON<null>(`/api/admin/playoffs/${id}/delete`, {}));
