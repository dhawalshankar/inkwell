import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { SeasonOption } from "./table";
import { getJSON, postJSON } from "./client";
import type { DuelDecision, Matchday, Stage } from "./matches";

export type ResultStatus = "alle" | "offen" | "unveroeffentlicht";

type Season = SeasonOption;
export type ResultTeam = { id: number; name: string; slug: string };

export type ResultRow = {
  id: number;
  stage: Stage;
  stageLabel: string | null;
  matchdayNo: number | null;
  division: number;
  teamA: ResultTeam;
  teamB: ResultTeam;
  scheduledAt: string | null;
  published: boolean;
  hasResult: boolean;
  isLive: boolean;
  inReview?: boolean;
  imported: boolean;
  gamesA: number;
  gamesB: number;
  official: boolean;
  decidedBy?: DuelDecision;
  todo: "open" | "unpublished" | null;
};

export type AdminResults = {
  season: Season | null;
  seasons: Season[];
  status: ResultStatus;
  counts: { open: number; unpublished: number; all: number };
  matches: ResultRow[];
};

export type Winner = "a" | "b" | "draw";

export type ResultGame = { gameNo: number; winner: Winner; overtime: boolean; awarded: boolean; aOnPlay: boolean | null };

export type ResultTable = {
  tableNo: number;
  playerA: number | null;
  playerB: number | null;
  inkA: string | null;
  inkB: string | null;
  deckA: number | null;
  deckB: number | null;
  games: ResultGame[];
};

export type RosterRole = "captain" | "player" | "sub" | "";
export type ResultPlayer = { id: number; name: string; role: RosterRole };
export type ResultDeck = { id: number; slot: number; playerId: number; player: string; name: string | null; inks: string };

export type AdminResult = {
  id: number;
  season: { id: number; name: string };
  stage: Stage;
  stageLabel: string | null;
  knockout: boolean;
  matchday: Matchday | null;
  division: number;
  scheduledAt: string | null;
  teamA: ResultTeam & { players: ResultPlayer[] };
  teamB: ResultTeam & { players: ResultPlayer[] };
  published: boolean;
  hasResult: boolean;
  isLive: boolean;
  inReview?: boolean;
  imported: boolean;
  scoreA: number | null;
  scoreB: number | null;
  tables: ResultTable[];
  decks: { a: ResultDeck[]; b: ResultDeck[] };
  // The draft room seated the tables: only a complete result or a reset here.
  roomSeated: boolean;
  // A semi the final and third place match were made from: its winner stays.
  followed: boolean;
  // A dach2027 match's result comes from its duel room; here it can only be
  // reopened, by its current revision.
  format: "legacy" | "dach2027";
  dachRevision: number | null;
  dachCorrection: boolean;
};

export type ResultInput = { tables: ResultTable[]; scoreA: number | null; scoreB: number | null; complete: boolean };

export function useAdminResults(season: number | undefined, status: ResultStatus) {
  return useQuery({
    queryKey: ["admin", "results", season ?? null, status],
    queryFn: ({ signal }) => {
      const q = new URLSearchParams();
      if (season) q.set("season", String(season));
      if (status !== "alle") q.set("status", status);
      const qs = q.toString();
      return getJSON<AdminResults>(`/api/admin/results${qs ? `?${qs}` : ""}`, signal);
    },
  });
}

const resultKey = (id: number) => ["admin", "result", id] as const;

export function useAdminResult(id: number) {
  return useQuery({
    queryKey: resultKey(id),
    queryFn: ({ signal }) => getJSON<AdminResult>(`/api/admin/results/${id}`, signal),
  });
}

// A result shows on every public page, so everything else is refetched; the
// editor takes the answer as it is, so a refetch doesn't reset its form.
function useResultMutation<V>(id: number, fn: (vars: V) => Promise<AdminResult>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (m) => {
      client.setQueryData(resultKey(id), m);
      void client.invalidateQueries({ predicate: (q) => q.queryKey[0] !== "admin" || q.queryKey[1] !== "result" });
    },
  });
}

export const useSaveResult = (id: number) => useResultMutation(id, (v: ResultInput) => postJSON<AdminResult>(`/api/admin/results/${id}`, v));

export const usePublishResult = (id: number) =>
  useResultMutation(id, (published: boolean) => postJSON<AdminResult>(`/api/admin/results/${id}/publish`, { published }));

export const useLiveResult = (id: number) => useResultMutation(id, (live: boolean) => postJSON<AdminResult>(`/api/admin/results/${id}/live`, { live }));

export const useResetResult = (id: number) => useResultMutation(id, () => postJSON<AdminResult>(`/api/admin/results/${id}/reset`, {}));

// After a refusal the editor shows the match as it stands, so a reopen names
// the revision the admin has seen.
export function useReopenResult(id: number) {
  const client = useQueryClient();
  const reopen = useResultMutation(id, (v: { revision: number; reason: string }) => postJSON<AdminResult>(`/api/admin/results/${id}/reopen`, v));
  return {
    ...reopen,
    mutate: (v: { revision: number; reason: string }, onSuccess: () => void) =>
      reopen.mutate(v, { onSuccess, onError: () => void client.invalidateQueries({ queryKey: resultKey(id) }) }),
  };
}
