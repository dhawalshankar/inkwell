import { Navigate, NavLink, Outlet, useLocation } from "react-router";
import { useMe } from "../../api/auth";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { useTitle } from "../../lib/useTitle";
import { EmptyState, Skeleton } from "../../ui";

const t = de.admin;

const sections = [
  { to: "/admin/konten", label: t.sections.accounts },
  { to: "/admin/saisons", label: t.sections.seasons },
  { to: "/admin/spieltage", label: t.sections.matchdays },
  { to: "/admin/teams", label: t.sections.teams },
  { to: "/admin/spieler", label: t.sections.players },
  { to: "/admin/aktivitaet", label: t.sections.activity },
];

// AdminLayout frames /admin/*: only the league's admins get past it. The API
// checks the role on every call; this only keeps others from a page of errors.
export default function AdminLayout() {
  useTitle(t.title);
  const { account, isPending } = useMe();
  const { pathname } = useLocation();
  if (isPending) return <Skeleton className="h-64" />;
  if (!account) return <Navigate to={`/login?next=${encodeURIComponent(pathname)}`} replace />;
  if (!account.roles.includes("admin")) return <EmptyState title={t.forbidden} titleAs="h1" />;
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <h1 className="text-3xl">{t.title}</h1>
        <nav aria-label={t.title} className="inline-flex max-w-full gap-1 self-start overflow-x-auto rounded-lg bg-surface-2 p-1">
          {sections.map((s) => (
            <NavLink
              key={s.to}
              to={s.to}
              className={({ isActive }) =>
                cn(
                  "shrink-0 rounded-md px-3 py-1.5 text-sm font-medium no-underline transition duration-150",
                  isActive ? "bg-surface text-text shadow-card" : "text-muted hover:text-text",
                )
              }
            >
              {s.label}
            </NavLink>
          ))}
        </nav>
      </div>
      <Outlet />
    </div>
  );
}
