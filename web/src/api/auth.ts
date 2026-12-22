import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useLocation } from "react-router";
import { getJSON, postJSON } from "./client";

export type Role = "admin" | "manager" | "judge" | "streamer";

export type Account = { id: number; email: string; name: string; roles: Role[] };

// The role dashboards. An admin passes every role check, so sees them all.
export const dashboards: { role: Role; to: string }[] = [
  { role: "manager", to: "/manager" },
  { role: "judge", to: "/judge" },
  { role: "streamer", to: "/streamer" },
  { role: "admin", to: "/admin" },
];

const dashboardOf = (path: string) => dashboards.find((d) => path.split(/[?#]/)[0] === d.to || path.startsWith(`${d.to}/`));

export const isDashboard = (path: string) => !!dashboardOf(path);

export function mayOpen(path: string, roles: readonly Role[]) {
  const d = dashboardOf(path);
  return !d || roles.includes("admin") || roles.includes(d.role);
}

export type MeResponse = { account: Account | null };

export type LinkKind = "invite" | "reset";

// teams are the ones a manager invite is for; empty for any other link.
export type LinkResponse = { kind: LinkKind; email: string; name: string; teams: { slug: string; name: string }[] };

const meKey = ["auth", "me"] as const;

// useLinkToken is the token of an invite or reset link. It sits in the URL's
// fragment (/passwort-reset#<token>), which browsers don't send, so it never
// shows up in a server or proxy log; only the API calls carry it, in the body.
export function useLinkToken(): string {
  return useLocation().hash.replace(/^#/, "");
}

// useMe is the logged-in account, null for a visitor. A failed request counts as
// logged out rather than breaking the page around it.
export function useMe() {
  const q = useQuery({
    queryKey: meKey,
    queryFn: ({ signal }) => getJSON<MeResponse>("/api/auth/me", signal),
    staleTime: 60_000,
    retry: false,
  });
  return { account: q.data?.account ?? null, isPending: q.isPending };
}

// Every call that logs in or out answers with the new state, which replaces
// the cached one; queries that depend on the account refetch.
function useAuthMutation<V>(path: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (vars: V) => postJSON<MeResponse>(path, vars),
    onSuccess: (me) => {
      client.setQueryData(meKey, me);
      void client.invalidateQueries({ predicate: (q) => q.queryKey[0] !== "auth" });
    },
  });
}

export const useLogin = () => useAuthMutation<{ email: string; password: string }>("/api/auth/login");
export const useLogout = () => useAuthMutation<Record<string, never>>("/api/auth/logout");
export const useChangePassword = () => useAuthMutation<{ current: string; password: string }>("/api/auth/password");
export const useSignup = () => useAuthMutation<{ token: string; name: string; password: string }>("/api/auth/signup");
export const useReset = () => useAuthMutation<{ token: string; password: string }>("/api/auth/reset");

export function useResetRequest() {
  return useMutation({ mutationFn: (email: string) => postJSON<null>("/api/auth/reset-request", { email }) });
}

// useLink checks an invite or reset link. It's a POST so the token stays out of
// URLs the server logs, but it changes nothing, so it's a query.
export function useLink(kind: LinkKind, token: string) {
  return useQuery({
    queryKey: ["auth", "link", kind, token],
    queryFn: () => postJSON<LinkResponse>("/api/auth/link", { kind, token }),
    retry: false,
    staleTime: Infinity,
  });
}

// safeNext is the path to return to after logging in: only a path on this site.
// The browser's own parser decides, since it drops tabs and resolves dots.
export function safeNext(next: string | null) {
  if (!next?.startsWith("/")) return "/konto";
  try {
    const url = new URL(next, window.location.origin);
    const path = url.pathname + url.search + url.hash;
    return url.origin === window.location.origin && !path.startsWith("//") ? path : "/konto";
  } catch {
    return "/konto";
  }
}
