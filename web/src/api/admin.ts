import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { Role } from "./auth";
import { getJSON, postJSON } from "./client";

export type AccountState = "invited" | "active" | "disabled";

export type AdminAccount = {
  id: number;
  email: string;
  name: string;
  roles: Role[];
  state: AccountState;
  createdAt: string;
};

export type AdminAccounts = { accounts: AdminAccount[]; roles: Role[]; mail: boolean };

// An invite or reset link the admin may have to pass on by hand.
export type AdminLink = { account: AdminAccount; link: string; mailed: boolean };

export type AuditEntry = {
  id: number;
  at: string;
  actor: { id: number; email: string; name: string } | null;
  action: string;
  target: string | null;
  detail: Record<string, unknown> | null;
};

export type AuditPage = { entries: AuditEntry[]; next: number | null };

const accountsKey = ["admin", "accounts"] as const;

export function useAdminAccounts() {
  return useQuery({
    queryKey: accountsKey,
    queryFn: ({ signal }) => getJSON<AdminAccounts>("/api/admin/accounts", signal),
  });
}

// Every account change refetches the list and the activity log it wrote to.
function useAccountMutation<V, R>(fn: (vars: V) => Promise<R>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => void client.invalidateQueries({ queryKey: ["admin"] }),
  });
}

export const useInvite = () =>
  useAccountMutation((v: { email: string; roles: Role[] }) => postJSON<AdminLink>("/api/admin/accounts/invite", v));

export const useSetRoles = () =>
  useAccountMutation((v: { id: number; roles: Role[] }) =>
    postJSON<AdminAccount>(`/api/admin/accounts/${v.id}/roles`, { roles: v.roles }),
  );

export const useSetDisabled = () =>
  useAccountMutation((v: { id: number; disabled: boolean }) =>
    postJSON<AdminAccount>(`/api/admin/accounts/${v.id}/disabled`, { disabled: v.disabled }),
  );

export const useNewLink = () =>
  useAccountMutation((id: number) => postJSON<AdminLink>(`/api/admin/accounts/${id}/reset`, {}));

export function useAudit(hideLogins: boolean) {
  return useInfiniteQuery({
    queryKey: ["admin", "audit", { hideLogins }],
    queryFn: ({ pageParam, signal }) => {
      const q = new URLSearchParams();
      if (pageParam) q.set("before", String(pageParam));
      if (hideLogins) q.set("logins", "0");
      const qs = q.toString();
      return getJSON<AuditPage>(`/api/admin/audit${qs ? `?${qs}` : ""}`, signal);
    },
    initialPageParam: 0,
    getNextPageParam: (last) => last.next ?? undefined,
  });
}
