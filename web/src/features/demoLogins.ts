import { useMutation } from "@tanstack/react-query";
import { dashboards, isDashboard, mayOpen, type MeResponse } from "../api/auth";
import { postJSON } from "../api/client";
import { useSite } from "../api/content";
import type { DemoLogin } from "../shell/nav";

// useDemoLogins are the accounts a demo site offers for switching; none on any
// other. to is where to go afterwards, if the new account may. Without it, a page
// that isn't an area of one role stays open, and an area makes way for the new
// account's own.
export function useDemoLogins(to?: string) {
  const logins = useSite().data?.demoLogins ?? [];
  const { mutate, isPending, error } = useMutation({
    mutationFn: ({ email, password }: DemoLogin) => postJSON<MeResponse>("/api/auth/login", { email, password }),
    // A real page load, so that nothing of the last account is left: cached
    // answers, open forms, the live connection of a draft room.
    onSuccess: ({ account }) => {
      const { pathname } = window.location;
      if (!to && pathname !== "/login" && !isDashboard(pathname)) return window.location.reload();
      const roles = account?.roles ?? [];
      const own = dashboards.find((d) => roles.includes(d.role))?.to ?? "/konto";
      window.location.assign(to && mayOpen(to, roles) ? to : own);
    },
  });
  return { logins, login: (l: DemoLogin, onError?: (e: Error) => void) => mutate(l, { onError }), isPending, error };
}
