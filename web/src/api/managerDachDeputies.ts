import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";
import type { ManagerTeamRef } from "./manager";

export type DachPermission = "lineup" | "result" | "roster" | "schedule";

export type DachDeputy = {
  accountId: number;
  playerId: number;
  name: string;
  permissions: DachPermission[];
  grantedAt: string;
  // False while the grant counts for nothing: off the roster, link revoked
  // or serving another team.
  active: boolean;
};

export type DachDeputyCandidate = { playerId: number; name: string; verified: boolean; disabled?: boolean };

export type DachDeputies = {
  season: { id: number; name: string };
  deputies: DachDeputy[];
  permissions: DachPermission[];
  // Only for whoever may grant.
  candidates: DachDeputyCandidate[];
  // The session's own rights when it comes in as a deputy.
  mine: DachPermission[];
  canEdit: boolean;
};

export type DachDeputyInput = { player: number; permissions: DachPermission[] };

const base = (slug: string) => `/api/manager/team/${encodeURIComponent(slug)}/dach-deputies`;
const deputiesKey = (slug: string) => ["manager", "team", slug, "dach-deputies"] as const;

export function useDachDeputies(slug: string) {
  return useQuery({
    queryKey: deputiesKey(slug),
    queryFn: ({ signal }) => getJSON<DachDeputies>(base(slug), signal),
  });
}

function useDeputyMutation<V>(slug: string, fn: (path: string, vars: V) => Promise<DachDeputies>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (vars: V) => fn(base(slug), vars),
    onSuccess: (body) => client.setQueryData(deputiesKey(slug), body),
  });
}

export const useGrantDeputy = (slug: string) => useDeputyMutation(slug, (path, v: DachDeputyInput) => postJSON<DachDeputies>(path, v));

export const useRevokeDeputy = (slug: string) => useDeputyMutation(slug, (path, accountId: number) => postJSON<DachDeputies>(`${path}/${accountId}/revoke`, {}));

// A team the session deputizes for, with the session's own rights there.
export type DeputyTeam = ManagerTeamRef & { permissions: DachPermission[] };

export function useDeputyTeams(enabled = true) {
  return useQuery({
    queryKey: ["deputy", "teams"],
    queryFn: ({ signal }) => getJSON<DeputyTeam[]>("/api/deputy/teams", signal),
    enabled,
  });
}
