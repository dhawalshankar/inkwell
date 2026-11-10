import type { ReactNode } from "react";
import { NavLink, Outlet, useLocation, useNavigate } from "react-router";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { Select } from "../ui";

export type Section = { to: string; label: string };
export type SectionGroup = { label: string; sections: Section[] };

function SectionLink({ to, label, search }: Section & { search: string }) {
  return (
    <NavLink
      to={to + search}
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

type Props = {
  title: string;
  overview: Section;
  groups: SectionGroup[];
  // Kept on every section link, e.g. the team a manager is looking at.
  search?: string;
  tools?: ReactNode;
  context?: unknown;
};

// DashboardLayout frames a role dashboard: the sections as a grouped sidebar
// from lg up, below it one picker, whatever the number of sections, with the
// current one always in view.
export function DashboardLayout({ title, overview, groups, search = "", tools, context }: Props) {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const path = pathname.replace(/\/$/, "");
  const all = [overview, ...groups.flatMap((g) => g.sections)];
  // A section's subpages (/admin/ergebnisse/12) keep it as the current one.
  const current = all.find((s) => s !== overview && (path === s.to || path.startsWith(s.to + "/"))) ?? overview;
  const option = (s: Section) => ({ value: s.to, label: s.label });
  const pickerGroups = [{ label: title, options: [option(overview)] }, ...groups.map((g) => ({ label: g.label, options: g.sections.map(option) }))];
  return (
    <div className="flex gap-10">
      <nav aria-label={title} className="sticky top-24 hidden w-52 shrink-0 flex-col gap-5 self-start lg:flex">
        <SectionLink {...overview} search={search} />
        {groups.map((g) => (
          <div key={g.label} className="flex flex-col gap-0.5">
            <p className="label-caps px-3 pb-1 text-muted">{g.label}</p>
            {g.sections.map((s) => (
              <SectionLink key={s.to} {...s} search={search} />
            ))}
          </div>
        ))}
      </nav>
      <div className="flex min-w-0 flex-1 flex-col gap-6">
        <div className="flex flex-col gap-3">
          <p className="text-sm font-medium text-muted">{title}</p>
          <h1 className="-mt-2 text-3xl">{current.label}</h1>
          <div className="lg:hidden">
            <Select
              label={de.admin.sectionPicker}
              value={current.to}
              onValueChange={(to) => navigate(to + search)}
              className="w-full sm:w-64"
              groups={pickerGroups}
            />
          </div>
          {tools}
        </div>
        <Outlet context={context} />
      </div>
    </div>
  );
}
