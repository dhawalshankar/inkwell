import { Navigate, NavLink, Outlet, useLocation, useNavigate } from "react-router";
import { useMe } from "../../api/auth";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { useTitle } from "../../lib/useTitle";
import { EmptyState, Select, Skeleton } from "../../ui";

const t = de.admin;

// The sections in groups, as the dashboard layout has them.
type Section = { to: string; label: string };
const overview: Section = { to: "/admin", label: t.sections.overview };
const groups: { label: string; sections: Section[] }[] = [
  {
    label: t.sectionGroups.league,
    sections: [
      { to: "/admin/saisons", label: t.sections.seasons },
      { to: "/admin/spieltage", label: t.sections.matchdays },
      { to: "/admin/teams", label: t.sections.teams },
      { to: "/admin/spieler", label: t.sections.players },
    ],
  },
  {
    label: t.sectionGroups.play,
    sections: [
      { to: "/admin/spielplan", label: t.sections.schedule },
      { to: "/admin/ergebnisse", label: t.sections.results },
      { to: "/admin/playoffs", label: t.sections.playoffs },
      { to: "/admin/verwarnungen", label: t.sections.warnings },
    ],
  },
  {
    label: t.sectionGroups.content,
    sections: [
      { to: "/admin/seiten", label: t.sections.pages },
      { to: "/admin/news", label: t.sections.newsAdmin },
    ],
  },
  {
    label: t.sectionGroups.system,
    sections: [
      { to: "/admin/konten", label: t.sections.accounts },
      { to: "/admin/aktivitaet", label: t.sections.activity },
      { to: "/admin/postfach", label: t.sections.inbox },
      { to: "/admin/analyse", label: t.sections.analytics },
    ],
  },
];
const all = [overview, ...groups.flatMap((g) => g.sections)];
const option = (s: Section) => ({ value: s.to, label: s.label });
const pickerGroups = [
  { label: t.title, options: [option(overview)] },
  ...groups.map((g) => ({ label: g.label, options: g.sections.map(option) })),
];

function SectionLink({ to, label }: { to: string; label: string }) {
  return (
    <NavLink
      to={to}
      end
      className={({ isActive }) =>
        cn(
          "block rounded-lg px-3 py-2 text-sm font-medium no-underline transition-colors duration-150",
          isActive ? "bg-surface-2 text-text shadow-[inset_3px_0_0_var(--accent)]" : "text-muted hover:bg-surface-2 hover:text-text",
        )
      }
    >
      {label}
    </NavLink>
  );
}

// Sidebar is the section list from lg up.
function Sidebar() {
  return (
    <nav aria-label={t.title} className="sticky top-24 hidden w-52 shrink-0 flex-col gap-5 self-start lg:flex">
      <SectionLink {...overview} />
      {groups.map((g) => (
        <div key={g.label} className="flex flex-col gap-0.5">
          <p className="label-caps px-3 pb-1 text-muted">{g.label}</p>
          {g.sections.map((s) => (
            <SectionLink key={s.to} {...s} />
          ))}
        </div>
      ))}
    </nav>
  );
}

// SectionPicker replaces the sidebar below lg: one control, whatever the
// number of sections, with the current one always in view.
function SectionPicker({ current }: { current: string }) {
  const navigate = useNavigate();
  return (
    <div className="lg:hidden">
      <Select
        label={t.sectionPicker}
        value={current}
        onValueChange={(to) => navigate(to)}
        className="w-full sm:w-64"
        groups={pickerGroups}
      />
    </div>
  );
}

// AdminLayout frames /admin/*: only the league's admins get past it. The API
// checks the role on every call; this only keeps others from a page of errors.
export default function AdminLayout() {
  useTitle(t.title);
  const { account, isPending } = useMe();
  const { pathname } = useLocation();
  if (isPending) return <Skeleton className="h-64" />;
  if (!account) return <Navigate to={`/login?next=${encodeURIComponent(pathname)}`} replace />;
  if (!account.roles.includes("admin")) return <EmptyState title={t.forbidden} titleAs="h1" />;
  const path = pathname.replace(/\/$/, "");
  // A section's subpages (/admin/ergebnisse/12) keep it as the current one.
  const current = all.find((s) => s !== overview && (path === s.to || path.startsWith(s.to + "/"))) ?? overview;
  return (
    <div className="flex gap-10">
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col gap-6">
        <div className="flex flex-col gap-3">
          <p className="text-sm font-medium text-muted">{t.title}</p>
          <h1 className="-mt-2 text-3xl">{current.label}</h1>
          <SectionPicker current={current.to} />
        </div>
        <Outlet />
      </div>
    </div>
  );
}
