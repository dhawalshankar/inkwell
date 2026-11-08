import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

export type Penalty = "warning" | "game_loss" | "match_loss" | "point_deduction" | "disqualification" | "team_ban";

export type Ref = { id: number; name: string };

export type CategorySettings = {
  name: string;
  description: string;
  penalty: Penalty;
  // Set exactly for a point deduction: the points it suggests.
  points: number | null;
  sortOrder: number;
  active: boolean;
};

export type WarningCategory = CategorySettings & { id: number; uses: number };

export type Warning = {
  id: number;
  team: Ref;
  // Null for a warning to the whole team.
  player: Ref | null;
  match: number | null;
  category: Ref;
  penalty: Penalty;
  note: string;
  issuedBy: string | null;
  issuedAt: string;
  revokedAt: string | null;
  deduction: { id: number; points: number } | null;
  // Only shortly after issuing; later it can only be revoked.
  deletable: boolean;
};

export type PointDeduction = {
  id: number;
  team: Ref;
  points: number;
  reason: string;
  warning: number | null;
  createdBy: string | null;
  createdAt: string;
};

export type WarningTeam = { id: number; name: string; slug: string; division: number; players: Ref[] };

export type WarningMatch = { id: number; matchday: number | null; stage: string; teamA: number; teamB: number; scheduledAt: string | null };

export type AdminWarnings = {
  // The season shown; null only while there is no season.
  season: { id: number; name: string; current: boolean } | null;
  seasons: { id: number; name: string; current: boolean }[];
  penalties: Penalty[];
  categories: WarningCategory[];
  // Newest first.
  warnings: Warning[];
  deductions: PointDeduction[];
  teams: WarningTeam[];
  matches: WarningMatch[];
  deleteHours: number;
};

export type WarningSettings = { team: number; player: number | null; match: number | null; category: number; note: string };

export type DeductionSettings = { team: number; points: number; reason: string };

export function useAdminWarnings(season: number | undefined) {
  return useQuery({
    queryKey: ["admin", "warnings", season ?? null],
    queryFn: ({ signal }) => getJSON<AdminWarnings>(`/api/admin/warnings${season ? `?season=${season}` : ""}`, signal),
  });
}

// Deductions change the public table, so everything is refetched.
function useWarningMutation<V, R>(fn: (vars: V) => Promise<R>) {
  const client = useQueryClient();
  return useMutation({ mutationFn: fn, onSuccess: () => void client.invalidateQueries() });
}

export const useCreateWarning = () =>
  useWarningMutation((v: WarningSettings & { season: number; deduction: { points: number; reason: string } | null }) =>
    postJSON<Warning>("/api/admin/warnings", v),
  );

export const useUpdateWarning = () =>
  useWarningMutation(({ id, ...settings }: WarningSettings & { id: number }) => postJSON<Warning>(`/api/admin/warnings/${id}`, settings));

export const useRevokeWarning = () =>
  useWarningMutation(({ id, withDeduction }: { id: number; withDeduction: boolean }) =>
    postJSON<Warning>(`/api/admin/warnings/${id}/revoke`, { withDeduction }),
  );

export const useRestoreWarning = () => useWarningMutation((id: number) => postJSON<Warning>(`/api/admin/warnings/${id}/restore`, {}));

export const useDeleteWarning = () =>
  useWarningMutation(({ id, withDeduction }: { id: number; withDeduction: boolean }) =>
    postJSON<null>(`/api/admin/warnings/${id}/delete`, { withDeduction }),
  );

export const useCreateDeduction = () =>
  useWarningMutation((v: DeductionSettings & { season: number }) => postJSON<PointDeduction>("/api/admin/point-deductions", v));

export const useUpdateDeduction = () =>
  useWarningMutation(({ id, ...settings }: DeductionSettings & { id: number }) => postJSON<PointDeduction>(`/api/admin/point-deductions/${id}`, settings));

export const useDeleteDeduction = () => useWarningMutation((id: number) => postJSON<null>(`/api/admin/point-deductions/${id}/delete`, {}));

export const useCreateCategory = () => useWarningMutation((v: CategorySettings) => postJSON<WarningCategory>("/api/admin/warning-categories", v));

export const useUpdateCategory = () =>
  useWarningMutation(({ id, ...settings }: CategorySettings & { id: number }) => postJSON<WarningCategory>(`/api/admin/warning-categories/${id}`, settings));

export const useDeleteCategory = () => useWarningMutation((id: number) => postJSON<null>(`/api/admin/warning-categories/${id}/delete`, {}));
