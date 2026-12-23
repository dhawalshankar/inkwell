import { hashKey, keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postFile, postJSON } from "./client";
import { minCandidateQuery, type RosterCandidate } from "./managerRoster";
import type { DeckCheck, DeckProblem } from "./managerDecks";
import type { Standing, Tournament } from "./quali";

export type QualiPlayer = { id: number; slug: string; name: string; nickname: string | null; photoUrl: string | null; photoConsent: boolean; hasDeck: boolean; editable: boolean };

export type QualiDeck = {
  slot: number;
  id: number;
  player: { id: number; slug: string; name: string };
  name: string | null;
  ink: string;
  inks: string[];
  cardCount: number;
  valid: boolean;
  problems: DeckProblem[];
  list: string;
  submittedAt: string;
};

export type SideReport = { gamesFor: number; gamesAgainst: number; intentionalDraw: boolean; at: string };

export type QualiMatch = {
  pairingId: number;
  round: number;
  table: number | null;
  opponent: { slug: string; name: string } | null;
  isA: boolean;
  status: "pending" | "reported" | "conflict" | "confirmed";
  current: boolean;
  result: SideReport | null;
  own: SideReport | null;
  theirsIn: boolean;
  theirs: SideReport | null;
};

export type ManagerQuali = {
  tournament: Tournament | null;
  participant: { id: number; seed: number; checkedInAt: string | null; droppedAt: string | null } | null;
  standing: Standing | null;
  canCheckIn: boolean;
  rosterEditable: boolean;
  decksEditable: boolean;
  canForce: boolean;
  minPlayers: number;
  maxPlayers: number;
  format: { legalSets: string[] | null; bannedCards: string[] | null };
  players: QualiPlayer[];
  decks: QualiDeck[];
  matches: QualiMatch[];
};

export type QualiReport = { pairing: number; gamesFor: number; gamesAgainst: number; intentionalDraw: boolean };

const key = (slug: string) => ["manager", "quali", slug] as const;
const base = (slug: string) => `/api/manager/team/${encodeURIComponent(slug)}/quali`;

export function useManagerQuali(slug: string) {
  return useQuery({
    queryKey: key(slug),
    queryFn: ({ signal }) => getJSON<ManagerQuali>(base(slug), signal),
    refetchInterval: (q) => (q.state.data?.tournament?.status === "running" ? 15_000 : false),
  });
}

export function useQualiCandidates(slug: string, q: string) {
  const text = q.trim();
  return useQuery({
    queryKey: [...key(slug), "candidates", text],
    queryFn: ({ signal }) => getJSON<RosterCandidate[]>(`${base(slug)}/candidates?q=${encodeURIComponent(text)}`, signal),
    enabled: text.length >= minCandidateQuery,
    placeholderData: keepPreviousData,
  });
}

export function useQualiDeckCheck(slug: string, list: string) {
  return useQuery({
    queryKey: ["manager", "quali", "deckCheck", slug, list],
    queryFn: () => postJSON<DeckCheck>(`${base(slug)}/decks/check`, { list }),
    enabled: list.trim() !== "",
    placeholderData: keepPreviousData,
    staleTime: Infinity,
  });
}

function useQualiMutation<V>(slug: string, fn: (path: string, vars: V) => Promise<ManagerQuali>) {
  const client = useQueryClient();
  return useMutation({
    // One after another, so that no older answer replaces a newer roster.
    scope: { id: `quali:${slug}` },
    mutationFn: (vars: V) => fn(base(slug), vars),
    onSuccess: (body) => {
      client.setQueryData(key(slug), body);
      const hash = hashKey(key(slug));
      void client.invalidateQueries({ predicate: (q) => q.queryHash !== hash && q.queryKey[0] !== "auth" });
    },
  });
}

export const useQualiCheckIn = (slug: string) => useQualiMutation(slug, (p, checkedIn: boolean) => postJSON<ManagerQuali>(`${p}/checkin`, { checkedIn }));

export const useQualiAddPlayer = (slug: string) =>
  useQualiMutation(slug, (p, v: { name: string; nickname: string | null }) => postJSON<ManagerQuali>(`${p}/players`, v));

export const useQualiAddKnownPlayer = (slug: string) =>
  useQualiMutation(slug, (p, player: number) => postJSON<ManagerQuali>(`${p}/add`, { player }));

export const useQualiUpdatePlayer = (slug: string) =>
  useQualiMutation(slug, (p, { id, ...v }: { id: number; name: string; nickname: string | null }) => postJSON<ManagerQuali>(`${p}/players/${id}`, v));

export const useQualiRemovePlayer = (slug: string) => useQualiMutation(slug, (p, id: number) => postJSON<ManagerQuali>(`${p}/players/${id}/delete`, {}));

export const useQualiUploadPhoto = (slug: string) =>
  useQualiMutation(slug, (p, { id, file }: { id: number; file: File }) => postFile<ManagerQuali>(`${p}/players/${id}/photo`, file));

export const useQualiDeletePhoto = (slug: string) => useQualiMutation(slug, (p, id: number) => postJSON<ManagerQuali>(`${p}/players/${id}/photo/delete`, {}));

export const useQualiPhotoConsent = (slug: string) =>
  useQualiMutation(slug, (p, v: { id: number; consent: boolean }) =>
    postJSON<ManagerQuali>(`${p}/players/${v.id}/photo-consent`, { consent: v.consent, over16: v.consent }),
  );

export const useQualiSaveDeck = (slug: string) =>
  useQualiMutation(slug, (p, { slot, ...v }: { slot: number; player: number; name: string; list: string; force?: boolean }) =>
    postJSON<ManagerQuali>(`${p}/decks/${slot}`, v),
  );

export const useQualiDeleteDeck = (slug: string) => useQualiMutation(slug, (p, slot: number) => postJSON<ManagerQuali>(`${p}/decks/${slot}/delete`, {}));

export const useQualiReport = (slug: string) => useQualiMutation(slug, (p, v: QualiReport) => postJSON<ManagerQuali>(`${p}/report`, v));
