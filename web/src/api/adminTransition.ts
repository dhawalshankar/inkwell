import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

// The season transition (/admin/uebergang): frozen tables, qualifier ranking,
// relegation ties and the one-time publication of next season's divisions.

export type TransitionKind = "expansion_2027" | "regular";
export type TransitionLevel = "division1" | "division2" | "qualifier";
export type TieID = "division1_division2" | "division2_qualifier";
export type TransitionBlocker = "ambiguous" | "qualifier" | "ties" | "conflicts" | "stale" | "tie_stale";
export type TieMatchState = "open" | "ruling" | "ambiguous" | "teams" | "invalid" | "decided";
export type TransitionStaleReason = "changed" | "incomplete" | "held";

export type TransitionTeam = { slug: string; name: string };
export type TransitionSeason = {
  id: number;
  name: string;
  current: boolean;
  format?: string;
};
export type TransitionRow = TransitionTeam & {
  rank: number;
  played: number;
  points: number;
  gameWins: number;
  gameLosses: number;
};
export type TransitionPlacement = TransitionTeam & {
  level: TransitionLevel;
  position: number;
};

export type TieScore = {
  tablesUpper: number;
  tablesLower: number;
  gamesUpper: number;
  gamesLower: number;
  noShow?: string;
};

// The match that plays a tie. ambiguous and teams name no single match, so
// they come without id, format and revision.
export type TransitionTieMatch = {
  id?: number;
  format?: string;
  revision?: number;
  state: TieMatchState;
  // The recorded tie no longer agrees with the match.
  stale: boolean;
};

export type TransitionTie = {
  id: TieID;
  upper: TransitionPlacement;
  lower: TransitionPlacement;
  result: (TieScore & { winner: string; ruling: string | null; recordedAt: string }) | null;
  // Absent or null for a tie entered by hand.
  match?: TransitionTieMatch | null;
  // The tie can still get its dach2027 duel in the target season.
  canCreateFixture?: boolean;
};

export type AdminTransition = {
  id: number;
  kind: TransitionKind;
  from: TransitionSeason;
  to: TransitionSeason;
  frozenAt: string;
  division1: TransitionRow[];
  division2: TransitionRow[];
  qualifier: TransitionTeam[];
  needed: number;
  finalizedAt: string | null;
  preview: {
    division1: TransitionPlacement[];
    division2: TransitionPlacement[];
    out: TransitionPlacement[];
    ties: TransitionTie[];
  } | null;
  result: {
    division1: TransitionTeam[];
    division2: TransitionTeam[];
    out: TransitionTeam[];
  } | null;
  conflicts: string[];
  blockers: TransitionBlocker[];
  publishedAt: string | null;
  // Set when the source season's tables changed after the freeze.
  stale: { reason: TransitionStaleReason; teams: string[] } | null;
  // The target season's relegation duels, those of an earlier freeze with other ties included.
  fixtures: TransitionFixture[];
};

export type TransitionFixture = {
  tie: TieID;
  matchId: number;
  teamA: TransitionTeam;
  teamB: TransitionTeam;
  // Decks, room events, games or a result exist: the duel can't be deleted.
  started: boolean;
  pairsTie: boolean;
};

export type AdminTransitionPage = {
  seasons: TransitionSeason[];
  season: number | null;
  transition: AdminTransition | null;
  candidates: TransitionTeam[];
};

export function useAdminTransition(season: number | undefined) {
  return useQuery({
    queryKey: ["admin", "transition", season ?? null],
    queryFn: ({ signal }) => getJSON<AdminTransitionPage>(`/api/admin/transition${season ? `?season=${season}` : ""}`, signal),
  });
}

// Publishing enters teams into the next season, which most admin pages show.
function useTransitionMutation<V, R>(fn: (vars: V) => Promise<R>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => void client.invalidateQueries(),
  });
}

const base = (id: number) => `/api/admin/transition/${id}`;

export const useCreateTransition = () => useTransitionMutation((v: { from: number; to: number }) => postJSON<AdminTransition>("/api/admin/transition", v));

export const useSetTransitionQualifier = () =>
  useTransitionMutation((v: { id: number; teams: string[]; finalize: boolean }) =>
    postJSON<AdminTransition>(`${base(v.id)}/qualifier`, {
      teams: v.teams,
      finalize: v.finalize,
    }),
  );

export const useReopenTransitionQualifier = () => useTransitionMutation((id: number) => postJSON<AdminTransition>(`${base(id)}/qualifier/reopen`, {}));

export const useRecordTransitionTie = () =>
  useTransitionMutation((v: { id: number; tie: TieID; score: TieScore; ruling: { winner: string; reason: string } | null }) =>
    postJSON<AdminTransition>(`${base(v.id)}/ties/${v.tie}`, {
      ...v.score,
      ruling: v.ruling,
    }),
  );

export const useClearTransitionTie = () =>
  useTransitionMutation((v: { id: number; tie: TieID }) => postJSON<AdminTransition>(`${base(v.id)}/ties/${v.tie}/clear`, {}));

export const useSyncTransitionTie = () =>
  useTransitionMutation((v: { id: number; tie: TieID }) => postJSON<AdminTransition>(`${base(v.id)}/ties/${v.tie}/sync`, {}));

export const useRuleTransitionTie = () =>
  useTransitionMutation((v: { id: number; tie: TieID; revision: number; winner: string; note: string }) =>
    postJSON<AdminTransition>(`${base(v.id)}/ties/${v.tie}/ruling`, {
      revision: v.revision,
      winner: v.winner,
      note: v.note,
    }),
  );

export const useCreateTransitionFixture = () =>
  useTransitionMutation((v: { id: number; tie: TieID }) => postJSON<AdminTransition>(`${base(v.id)}/ties/${v.tie}/fixture`, {}));

export const useDeleteTransitionFixture = () =>
  useTransitionMutation((v: { id: number; tie: TieID }) => postJSON<AdminTransition>(`${base(v.id)}/ties/${v.tie}/fixture/delete`, {}));

export const useDiscardTransition = () => useTransitionMutation((id: number) => postJSON<{ ok: boolean }>(`${base(id)}/discard`, {}));

export const usePublishTransition = () =>
  useTransitionMutation((id: number) => postJSON<{ entered: number; kept: number; transition: AdminTransition }>(`${base(id)}/publish`, {}));
