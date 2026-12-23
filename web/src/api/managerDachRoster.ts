import { hashKey, keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postFile, postJSON } from "./client";
import type { RosterCandidate } from "./managerRoster";

export type DachMemberKind = "initial" | "addition" | "transfer";
export type DachCountry = "DE" | "AT" | "CH";
export type DachIssue = "below_minimum" | "below_minimum_review" | "above_maximum" | "no_manager" | "several_managers" | "no_country";

export type DachMember = {
  id: number;
  membershipId: number;
  slug: string;
  name: string;
  kind: DachMemberKind;
  joinedAt: string;
  // The first fixture slot the player may play: 0 from the season's start, a
  // matchday, or lastMatchday + 1 for the finals; null awaits an admin ruling.
  effective: number | null;
  ruling: string | null;
  leftAt: string | null;
  photoUrl: string | null;
  photoConsent: boolean;
  // Taken back by the league as a mistake; the addition no longer counts.
  voided: boolean;
  // null for a former player.
  attested: boolean | null;
};

export type DachRoster = {
  season: { id: number; name: string };
  // 0 for a team entered only for the qualifier relegation.
  division: number;
  country: DachCountry | null;
  min: number;
  max: number;
  maxAdditions: number;
  additionsUsed: number;
  additionsLeft: number;
  lastMatchday: number;
  active: DachMember[];
  former: DachMember[];
  issues: DachIssue[];
  canEdit: boolean;
  canSetCountry: boolean;
  canAttest: boolean;
};

export type DachCandidate = RosterCandidate & { attested: boolean };

export type DachJoinInput = { departing: number | null; attestMinAge: boolean };

const base = (slug: string) => `/api/manager/team/${encodeURIComponent(slug)}/dach-roster`;
const rosterKey = (slug: string) => ["manager", "team", slug, "dach-roster"] as const;

export function useDachRoster(slug: string, enabled = true) {
  return useQuery({
    queryKey: rosterKey(slug),
    queryFn: ({ signal }) => getJSON<DachRoster>(base(slug), signal),
    enabled,
  });
}

export function useDachCandidates(slug: string, q: string, minQuery: number) {
  const text = q.trim();
  return useQuery({
    queryKey: [...rosterKey(slug), "candidates", text],
    queryFn: ({ signal }) => getJSON<DachCandidate[]>(`${base(slug)}/candidates?q=${encodeURIComponent(text)}`, signal),
    enabled: text.length >= minQuery,
    placeholderData: keepPreviousData,
  });
}

// Every change answers with the roster, which replaces the cached one; the
// rest is refetched since other pages show the roster too.
function useDachMutation<V>(slug: string, fn: (path: string, vars: V) => Promise<DachRoster>) {
  const client = useQueryClient();
  const key = rosterKey(slug);
  return useMutation({
    mutationFn: (vars: V) => fn(base(slug), vars),
    onSuccess: (body) => {
      client.setQueryData(key, body);
      const hash = hashKey(key);
      void client.invalidateQueries({ predicate: (q) => q.queryHash !== hash && q.queryKey[0] !== "auth" });
    },
  });
}

export const useDachJoin = (slug: string) => useDachMutation(slug, (path, v: DachJoinInput & { player: number }) => postJSON<DachRoster>(`${path}/join`, v));

export const useDachCreatePlayer = (slug: string) =>
  useDachMutation(slug, (path, v: DachJoinInput & { name: string; nickname: string | null; discord: string | null }) =>
    postJSON<DachRoster>(`${path}/players`, v),
  );

export const useDachLeave = (slug: string) => useDachMutation(slug, (path, id: number) => postJSON<DachRoster>(`${path}/${id}/leave`, {}));

export const useDachUploadPhoto = (slug: string) =>
  useDachMutation(slug, (path, v: { id: number; file: File }) => postFile<DachRoster>(`${path}/${v.id}/photo`, v.file));

export const useDachDeletePhoto = (slug: string) => useDachMutation(slug, (path, id: number) => postJSON<DachRoster>(`${path}/${id}/photo/delete`, {}));

export const useDachPhotoConsent = (slug: string) =>
  useDachMutation(slug, (path, v: { id: number; consent: boolean }) =>
    postJSON<DachRoster>(`${path}/${v.id}/photo-consent`, { consent: v.consent, over16: v.consent }),
  );

export const useDachCountry = (slug: string) => useDachMutation(slug, (path, country: DachCountry) => postJSON<DachRoster>(`${path}/country`, { country }));
