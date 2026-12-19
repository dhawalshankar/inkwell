import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { AdminKnockout, AdminPlayoffs, PlayoffTeam } from "./adminPlayoffs";
import { postJSON } from "./client";

// A dach2027 season's championship on /admin/playoffs: Liga 1's semis from its
// frozen table, the final from the semis' confirmed winners.

export type ChampionshipKnockout = AdminKnockout & {
  // The current result's revision, 0 without one.
  revision: number;
  decidedBy: "" | "tables" | "games" | "no_show" | "captain" | "ruling" | "pending_ruling" | "draw";
  started: boolean;
};

export type ChampionshipRow = PlayoffTeam & {
  rank: number;
  played: number;
  points: number;
  matchDiff: number;
  gameDiff: number;
  unresolved: boolean;
};

export type ChampionshipPairing = { home: PlayoffTeam; away: PlayoffTeam };

export type SeedBlock = "seeded" | "manual" | "no_finals" | "makeups" | "held" | "incomplete" | "ambiguous";

export type AdvanceBlock = "unseeded" | "advanced" | "open" | "undecided" | "seeding";

export type AdminChampionship = {
  seeded: boolean;
  frozenAt: string | null;
  // Dates in German time ("2027-11-27").
  semisOn: string | null;
  finalOn: string | null;
  makeupsEnd: string | null;
  // Liga 1 as frozen once seeded, else as it stands.
  table: ChampionshipRow[];
  held: number;
  open: number;
  // The semis the table gives now; null while it gives none.
  proposal: ChampionshipPairing[] | null;
  seedBlock: SeedBlock | null;
  semi1: ChampionshipKnockout | null;
  semi2: ChampionshipKnockout | null;
  final: ChampionshipKnockout | null;
  seedingChanged: boolean;
  finalStale: boolean;
  advanceBlock: AdvanceBlock | null;
  canSeed: boolean;
  canAdvance: boolean;
  canDiscard: boolean;
  champion: PlayoffTeam | null;
};

function useChampionshipMutation<V>(path: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (v: V) => postJSON<AdminPlayoffs>(`/api/admin/playoffs/championship/${path}`, v),
    onSuccess: () => void client.invalidateQueries(),
  });
}

// The pairings and revisions are the ones shown: the server refuses the step if they changed since.
export const useSeedChampionship = () =>
  useChampionshipMutation<{ season: number; pairings: { home: string; away: string }[] }>("seed");

export const useAdvanceChampionship = () =>
  useChampionshipMutation<{ season: number; semi1Revision: number; semi2Revision: number }>("advance");

export const useDiscardChampionship = () => useChampionshipMutation<{ season: number }>("discard");
