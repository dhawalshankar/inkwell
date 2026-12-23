import { hashKey, keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postFile, postJSON } from "./client";
import type { RosterRole } from "./teams";

export type ManagerRosterPlayer = {
  id: number;
  slug: string;
  name: string;
  nickname: string | null;
  discord: string | null;
  photoUrl: string | null;
  photoConsent: boolean;
  role: RosterRole;
  // Has played or submitted a deck this season.
  played: boolean;
  canRemove: boolean;
};

export type ManagerRoster = {
  season: { id: number; name: string } | null;
  // "dach2027": the season's roster is kept through managerDachRoster instead.
  format?: "legacy" | "dach2027";
  entered: boolean;
  // Regelwerk §1.2 (3): no additions or removals once the season runs.
  locked: boolean;
  // The first matchday's first day, when that locked it (YYYY-MM-DD).
  lockedSince: string | null;
  captainChangeUsed: boolean;
  min: number;
  max: number;
  players: ManagerRosterPlayer[];
};

export type RosterCandidate = {
  id: number;
  slug: string;
  name: string;
  nickname: string | null;
  lastTeam: { slug: string; name: string } | null;
};

export type RosterPlayerInput = { name: string; nickname: string | null; discord: string | null; role: RosterRole };

export const minCandidateQuery = 2;

const base = (slug: string) => `/api/manager/team/${encodeURIComponent(slug)}/roster`;
const rosterKey = (slug: string) => ["manager", "team", slug, "roster"] as const;

export function useManagerRoster(slug: string) {
  return useQuery({
    queryKey: rosterKey(slug),
    queryFn: ({ signal }) => getJSON<ManagerRoster>(base(slug), signal),
  });
}

export function useRosterCandidates(slug: string, q: string) {
  const text = q.trim();
  return useQuery({
    queryKey: [...rosterKey(slug), "candidates", text],
    queryFn: ({ signal }) => getJSON<RosterCandidate[]>(`${base(slug)}/candidates?q=${encodeURIComponent(text)}`, signal),
    enabled: text.length >= minCandidateQuery,
    placeholderData: keepPreviousData,
  });
}

// Every change answers with the roster, which replaces the cached one. The
// dashboard and the public pages show the roster too, so the rest is refetched.
function useRosterMutation<V>(slug: string, fn: (path: string, vars: V) => Promise<ManagerRoster>) {
  const client = useQueryClient();
  const key = rosterKey(slug);
  return useMutation({
    // One after another, so that no older answer replaces a newer roster.
    scope: { id: `roster:${slug}` },
    mutationFn: (vars: V) => fn(base(slug), vars),
    onSuccess: (body) => {
      client.setQueryData(key, body);
      const hash = hashKey(key);
      void client.invalidateQueries({ predicate: (q) => q.queryHash !== hash && q.queryKey[0] !== "auth" });
    },
  });
}

export const useCreateRosterPlayer = (slug: string) =>
  useRosterMutation(slug, (path, v: RosterPlayerInput) => postJSON<ManagerRoster>(`${path}/players`, v));

export const useAddRosterPlayer = (slug: string) =>
  useRosterMutation(slug, (path, v: { player: number; role: RosterRole }) => postJSON<ManagerRoster>(`${path}/add`, v));

export const useUpdateRosterPlayer = (slug: string) =>
  useRosterMutation(slug, (path, { id, ...v }: RosterPlayerInput & { id: number }) => postJSON<ManagerRoster>(`${path}/${id}`, v));

export const useRemoveRosterPlayer = (slug: string) => useRosterMutation(slug, (path, id: number) => postJSON<ManagerRoster>(`${path}/${id}/remove`, {}));

export const useUploadRosterPhoto = (slug: string) =>
  useRosterMutation(slug, (path, v: { id: number; file: File }) => postFile<ManagerRoster>(`${path}/${v.id}/photo`, v.file));

export const useRosterPhotoConsent = (slug: string) =>
  useRosterMutation(slug, (path, v: { id: number; consent: boolean }) =>
    postJSON<ManagerRoster>(`${path}/${v.id}/photo-consent`, { consent: v.consent, over16: v.consent }),
  );

export const useDeleteRosterPhoto = (slug: string) => useRosterMutation(slug, (path, id: number) => postJSON<ManagerRoster>(`${path}/${id}/photo/delete`, {}));
