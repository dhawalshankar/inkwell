import { useMutation } from "@tanstack/react-query";
import { dashboards, isDashboard, mayOpen, type MeResponse } from "../api/auth";
import { postJSON } from "../api/client";
import { useSite } from "../api/content";
import type { DemoLogin } from "../shell/nav";

// The test group picked last, so the menus offer its accounts.
const groupKey = "inkwell-demo-group";
export const demoGroup = {
  get() {
    try {
      return localStorage.getItem(groupKey);
    } catch {
      return null;
    }
  },
  set(name: string) {
    try {
      localStorage.setItem(groupKey, name);
    } catch {
      // Without storage the first group is offered.
    }
  },
};

export const demoAccountName = (l: DemoLogin) => (l.group ? l.name.replace(`${l.group} · `, "") : l.name);

export function demoGroups(logins: DemoLogin[]) {
  const names = [...new Set(logins.map((l) => l.group ?? ""))].sort();
  return names.map((name) => ({ name, logins: logins.filter((l) => (l.group ?? "") === name) }));
}

type LoginOptions = { onError?: (e: Error) => void; to?: string };

// useDemoLogins are the accounts a demo site offers for switching; none on any
// other. to is where to go afterwards, if the new account may. Without it, a page
// that isn't an area of one role stays open, and an area makes way for the new
// account's own.
export function useDemoLogins(to?: string) {
  const logins = useSite().data?.demoLogins ?? [];
  const { mutate, isPending, error } = useMutation({
    mutationFn: ({ email, password }: DemoLogin & { to?: string }) => postJSON<MeResponse>("/api/auth/login", { email, password }),
    // A real page load, so that nothing of the last account is left: cached
    // answers, open forms, the live connection of a draft room.
    onSuccess: ({ account }, login) => {
      if (login.group) demoGroup.set(login.group);
      const to = login.to;
      const { pathname } = window.location;
      if (!to && pathname !== "/login" && !isDashboard(pathname)) return window.location.reload();
      const roles = account?.roles ?? [];
      const own = dashboards.find((d) => roles.includes(d.role))?.to ?? "/konto";
      window.location.assign(to && mayOpen(to, roles) ? to : own);
    },
  });
  return {
    logins,
    login: (l: DemoLogin, o: LoginOptions = {}) => mutate({ ...l, to: o.to ?? to }, { onError: o.onError }),
    isPending,
    error,
  };
}
