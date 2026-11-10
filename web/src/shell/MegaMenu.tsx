import { ChevronDown } from "lucide-react";
import { NavigationMenu as N } from "radix-ui";
import { useState } from "react";
import { Link, useLocation } from "react-router";
import { useMatches } from "../api/matches";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatMatchDate } from "../lib/format";
import { useMyTeam } from "../lib/myTeam";
import { sectionFor, type NavSection } from "./nav";
import { useNav } from "./useNav";

const pill = "inline-flex h-10 items-center gap-1 rounded-full px-3.5 text-sm font-medium no-underline transition-colors duration-150";
const pillState = (current: boolean) =>
  current ? "bg-surface-2 text-text" : "text-muted hover:bg-surface-2 hover:text-text data-[state=open]:bg-surface-2 data-[state=open]:text-text";

function NextMatch() {
  const [slug] = useMyTeam();
  const { data } = useMatches();
  if (!slug) return null;
  const next = (data?.matches ?? [])
    .filter((m) => (m.slugA === slug || m.slugB === slug) && m.status === "scheduled" && m.scheduledAt)
    .sort((a, b) => a.scheduledAt!.localeCompare(b.scheduledAt!))[0];
  if (!next) return null;
  return (
    <N.Link asChild>
      <Link
        to={`/match/${next.id}`}
        className="frame hero-glow flex flex-col gap-1 self-start bg-surface p-4 text-text no-underline hover:[--frame-bg:var(--surface-2)] hover:bg-surface-2"
      >
        <span className="label-caps text-accent">{de.nav.nextMatch}</span>
        <span className="font-display text-lg leading-snug">{de.nav.versus(next.teamA, next.teamB)}</span>
        <span className="text-sm text-muted tabular-nums">{formatMatchDate(next.scheduledAt!)}</span>
      </Link>
    </N.Link>
  );
}

// A wide panel is placed against the header container, not its trigger, so it stays inside the viewport.
const wide = (s: NavSection) => (s.columns?.length ?? 0) > 1;

function Panel({ section }: { section: NavSection }) {
  const columns = section.columns ?? [];
  const { pathname } = useLocation();
  return (
    <N.Content
      className={cn(
        "absolute top-full z-40 mt-2 grid animate-pop-in items-start gap-4 rounded-2xl border border-border bg-surface p-4 shadow-card",
        wide(section) ? "left-4 w-[min(46rem,calc(100%-2rem))] grid-cols-[repeat(3,minmax(0,1fr))_minmax(0,14rem)]" : "left-0 w-80",
      )}
    >
      {columns.map((col, i) => (
        <div key={col.label ?? i} className="flex flex-col gap-1">
          {col.label && <p className="label-caps px-3 pb-1 text-muted">{col.label}</p>}
          <ul className="flex flex-col gap-0.5">
            {col.items.map((item) => (
              <li key={item.to}>
                <N.Link asChild active={pathname === item.to}>
                  <Link to={item.to} aria-current={pathname === item.to ? "page" : undefined} className="block rounded-xl px-3 py-2 text-text no-underline hover:bg-surface-2">
                    <span className="block text-sm font-semibold">{item.label}</span>
                    <span className="block text-sm text-muted">{item.description}</span>
                  </Link>
                </N.Link>
              </li>
            ))}
          </ul>
        </div>
      ))}
      {section.id === "league" && <NextMatch />}
    </N.Content>
  );
}

export function MegaMenu() {
  const { pathname } = useLocation();
  const current = sectionFor(pathname);
  const { sections } = useNav();
  // The open menu belongs to the path it was opened on, so any navigation closes it.
  const [open, setOpen] = useState({ value: "", on: pathname });
  const value = open.on === pathname ? open.value : "";
  return (
    <N.Root
      aria-label={de.nav.label}
      value={value}
      onValueChange={(v) => setOpen({ value: v, on: pathname })}
      className="hidden md:block [&>div]:static!"
    >
      <N.List className="flex items-center gap-1">
        {sections.map((s) => {
          const isCurrent = s.id === current?.id;
          return (
            <N.Item key={s.id} value={s.id} className={s.columns && !wide(s) ? "relative" : undefined}>
              {s.to ? (
                <N.Link asChild active={isCurrent}>
                  <Link to={s.to} aria-current={pathname === s.to ? "page" : isCurrent ? "true" : undefined} className={cn(pill, pillState(isCurrent))}>
                    {s.label}
                  </Link>
                </N.Link>
              ) : (
                <>
                  <N.Trigger aria-current={isCurrent ? "true" : undefined} className={cn(pill, pillState(isCurrent), "group")}>
                    {s.label}
                    <ChevronDown aria-hidden className="size-4 transition-transform duration-150 group-data-[state=open]:rotate-180" />
                  </N.Trigger>
                  <Panel section={s} />
                </>
              )}
            </N.Item>
          );
        })}
      </N.List>
    </N.Root>
  );
}
