import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

export type DachStaffRole = "staff" | "deputy";

export type DachStaffMember = {
  accountId: number;
  role: DachStaffRole;
  name: string;
  designatedAt: string;
};

export type DachStaff = {
  season: { id: number; name: string };
  staff: DachStaffMember[];
  canEdit: boolean;
};

export type DachStaffInput = { email: string; role: DachStaffRole; name: string };

const base = (slug: string) => `/api/manager/team/${encodeURIComponent(slug)}/dach-staff`;
const staffKey = (slug: string) => ["manager", "team", slug, "dach-staff"] as const;

export function useDachStaff(slug: string) {
  return useQuery({
    queryKey: staffKey(slug),
    queryFn: ({ signal }) => getJSON<DachStaff>(base(slug), signal),
  });
}

function useStaffMutation<V>(slug: string, fn: (path: string, vars: V) => Promise<DachStaff>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (vars: V) => fn(base(slug), vars),
    onSuccess: (body) => client.setQueryData(staffKey(slug), body),
  });
}

export const useDesignateStaff = (slug: string) => useStaffMutation(slug, (path, v: DachStaffInput) => postJSON<DachStaff>(path, v));

export const useRevokeStaff = (slug: string) => useStaffMutation(slug, (path, accountId: number) => postJSON<DachStaff>(`${path}/${accountId}/revoke`, {}));
