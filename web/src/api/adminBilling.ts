import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";
import type { TableFormat } from "./table";

export type BillingStatus = "open" | "invoiced" | "paid" | "waived";

export type TeamBilling = {
  team: { id: number; slug: string; name: string };
  division: number;
  status: BillingStatus;
  amountCents: number;
  defaultAmountCents: number;
  // The amount an admin set; null while the division's fee applies.
  amountSetCents: number | null;
  paidOn: string | null;
  note: string | null;
  updatedAt: string | null;
  overdue: boolean;
};

export type AdminBilling = {
  season: { id: number; name: string; current: boolean } | null;
  format: TableFormat;
  seasons: { id: number; name: string; current: boolean }[];
  dueOn: string | null;
  teams: TeamBilling[];
};

export type BillingSettings = { status: BillingStatus; amountCents: number | null; paidOn: string | null; note: string | null };

export function useAdminBilling(season: number | undefined) {
  return useQuery({
    queryKey: ["admin", "billing", season ?? null],
    queryFn: ({ signal }) => getJSON<AdminBilling>(`/api/admin/billing${season ? `?season=${season}` : ""}`, signal),
  });
}

export function useSetBilling() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ season, team, ...settings }: BillingSettings & { season: number; team: number }) =>
      postJSON<TeamBilling>(`/api/admin/billing/${season}/${team}`, settings),
    onSuccess: () => void client.invalidateQueries({ queryKey: ["admin", "billing"] }),
  });
}
