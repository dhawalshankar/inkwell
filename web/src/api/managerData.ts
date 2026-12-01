import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";
import type { Address, Kit } from "./judge";

// A team's shipping and billing address (/manager/versand) and the link to
// the export of everything stored about the account and the team.

export type AddressKind = "shipping" | "billing";

export type TeamAddress = { address: Address | null; updatedAt: string | null };

// enabled is false on a server without the secret key, which stores no addresses.
export type TeamAddresses = { enabled: boolean; shipping: TeamAddress; billing: TeamAddress };

const base = (slug: string) => `/api/manager/team/${encodeURIComponent(slug)}`;
const key = (slug: string) => ["manager", "team", slug, "addresses"] as const;

export const exportPath = (slug: string) => `${base(slug)}/export`;

export function useTeamAddresses(slug: string) {
  return useQuery({ queryKey: key(slug), queryFn: ({ signal }) => getJSON<TeamAddresses>(`${base(slug)}/addresses`, signal) });
}

// asKit is one of the addresses as the shared address form takes it.
export const asKit = (all: TeamAddresses, kind: AddressKind): Kit => ({ enabled: all.enabled, ...all[kind], shippedAt: null });

function useAddressMutation<V>(slug: string, kind: AddressKind, path: string, body: (vars: V) => unknown) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (vars: V) => {
      const all = await postJSON<TeamAddresses>(`${base(slug)}/addresses/${kind}${path}`, body(vars));
      client.setQueryData(key(slug), all);
      return asKit(all, kind);
    },
  });
}

export const useSaveTeamAddress = (slug: string, kind: AddressKind) => useAddressMutation(slug, kind, "", (a: Address) => a);

export const useDeleteTeamAddress = (slug: string, kind: AddressKind) => useAddressMutation<void>(slug, kind, "/delete", () => ({}));

// For admins (/admin/teams): reading them is recorded, so it is a POST made on request.
export function useRevealTeamAddresses() {
  return useMutation({ mutationFn: (teamId: number) => postJSON<TeamAddresses>(`/api/admin/teams/${teamId}/addresses`, {}) });
}
