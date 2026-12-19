import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

export type PlayerAccount = {
  accountId: number;
  email: string;
  name: string;
  disabled: boolean;
  reason: string;
  verifiedAt: string;
  verifiedBy: string | null;
};

export type PlayerAccountLink = { account: PlayerAccount | null };

const path = (player: number) => `/api/admin/players/${player}/account`;
const key = (player: number) => ["admin", "players", player, "account"] as const;

export function usePlayerAccount(player: number) {
  return useQuery({ queryKey: key(player), queryFn: ({ signal }) => getJSON<PlayerAccountLink>(path(player), signal) });
}

function useLinkMutation<V>(player: number, fn: (vars: V) => Promise<PlayerAccountLink>) {
  const client = useQueryClient();
  return useMutation({ mutationFn: fn, onSuccess: (body) => client.setQueryData(key(player), body) });
}

export const useVerifyPlayerAccount = (player: number) =>
  useLinkMutation(player, (v: { email: string; reason: string }) => postJSON<PlayerAccountLink>(path(player), v));

export const useRevokePlayerAccount = (player: number) =>
  useLinkMutation(player, (v: { accountId: number; reason: string }) => postJSON<PlayerAccountLink>(`${path(player)}/revoke`, v));
