import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";
import type { DachIssue, DachMember } from "./managerDachRoster";

// The league officials' roster desk (/admin/kader) for dach2027 seasons:
// transfers, eligibility rulings and teams below six to review.

export type DachProvisional = "transfer_authority" | "departure_below_six";

export type DachSeason = { id: number; name: string; current: boolean };
export type DachRef = { slug: string; name: string };

export type AdminDachTeam = DachRef & {
  // 0 for a team entered only for the qualifier relegation.
  division: number;
  country: string | null;
  active: number;
  // Active players allowed to play in the page's nextSlot.
  eligible: number;
  additionsUsed: number;
  additionsLeft: number;
  managers: number;
  issues: DachIssue[];
  review: boolean;
  lastDeparture: string | null;
  players: { id: number; name: string; attested: boolean }[];
};

export type AdminDachChange = {
  membershipId: number;
  kind: "addition" | "transfer";
  player: DachRef;
  from: DachRef | null;
  to: DachRef;
  joinedAt: string;
  effective: number | null;
  // The first slot its registration day allows.
  earliest: number;
  ruling: string | null;
  leftAt: string | null;
  by: string | null;
  // Set once it was taken back as a mistake.
  voidedAt: string | null;
  voidReason: string | null;
};

export type AdminDachRosters = {
  seasons: DachSeason[];
  season: number | null;
  provisional: DachProvisional[];
  min: number;
  max: number;
  maxAdditions: number;
  minEligible: number;
  nextSlot: number;
  lastMatchday: number;
  teams: AdminDachTeam[];
  pending: { team: DachRef; member: DachMember }[];
  changes: AdminDachChange[];
};

export type AdminDachCandidate = {
  id: number;
  slug: string;
  name: string;
  nickname: string | null;
  attested: boolean;
  team: DachRef;
  division: number;
  // Still on that team's roster; false once released.
  active: boolean;
  // Only had entries that were taken back: nothing to transfer.
  voided: boolean;
};

const base = "/api/admin/dach-rosters";
const key = (season: number | undefined) => ["admin", "dach-rosters", season ?? null] as const;
const seasonQuery = (season: number | undefined) => (season ? `?season=${season}` : "");

export function useAdminDachRosters(season: number | undefined) {
  return useQuery({
    queryKey: key(season),
    queryFn: ({ signal }) => getJSON<AdminDachRosters>(`${base}${seasonQuery(season)}`, signal),
  });
}

export function useAdminDachCandidates(season: number, q: string, minQuery: number) {
  const text = q.trim();
  return useQuery({
    queryKey: ["admin", "dach-rosters", season, "candidates", text],
    queryFn: ({ signal }) => getJSON<AdminDachCandidate[]>(`${base}/candidates?season=${season}&q=${encodeURIComponent(text)}`, signal),
    enabled: text.length >= minQuery,
    placeholderData: keepPreviousData,
  });
}

// A roster change shows on manager, lineup and team pages too.
function useRosterMutation<V>(fn: (vars: V) => Promise<AdminDachRosters>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => void client.invalidateQueries({ predicate: (q) => q.queryKey[0] !== "auth" }),
  });
}

export const useAdminDachTransfer = () =>
  useRosterMutation((v: { season: number; player: number; team: string; departing: number | null; attestMinAge: boolean }) =>
    postJSON<AdminDachRosters>(`${base}/transfers`, v),
  );

export const useAdminDachRuling = () =>
  useRosterMutation((v: { season: number; membership: number; slot: number; ruling: string }) =>
    postJSON<AdminDachRosters>(`${base}/memberships/${v.membership}/ruling`, { season: v.season, slot: v.slot, ruling: v.ruling }),
  );

export const useAdminDachCorrectStart = () =>
  useRosterMutation((v: { season: number; membership: number; slot: number; reason: string }) =>
    postJSON<AdminDachRosters>(`${base}/memberships/${v.membership}/start`, { season: v.season, slot: v.slot, reason: v.reason }),
  );

export const useAdminDachVoid = () =>
  useRosterMutation((v: { season: number; membership: number; reason: string }) =>
    postJSON<AdminDachRosters>(`${base}/memberships/${v.membership}/void`, { season: v.season, reason: v.reason }),
  );

export const useAdminDachAttest = () =>
  useRosterMutation((v: { season: number; player: number }) => postJSON<AdminDachRosters>(`${base}/players/${v.player}/attest`, { season: v.season }));

export const useAdminDachWithdrawAttestation = () =>
  useRosterMutation((v: { season: number; player: number; reason: string }) =>
    postJSON<AdminDachRosters>(`${base}/players/${v.player}/attest/withdraw`, { season: v.season, reason: v.reason }),
  );
