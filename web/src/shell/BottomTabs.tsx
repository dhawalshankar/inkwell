import { CalendarDays, Ellipsis, House, ListOrdered, Star, UsersRound, type LucideIcon } from "lucide-react";
import { useState } from "react";
import { Link, NavLink, useLocation } from "react-router";
import { useTeams } from "../api/teams";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { useMyTeam } from "../lib/myTeam";
import { Sheet, SheetContent, SheetTrigger } from "../ui";
import { pageSlugs, sectionItems, sections } from "./nav";
import { ThemeMenu } from "./ThemeMenu";

const tab =
  "flex min-h-14 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl px-1 text-xs font-medium no-underline transition-colors duration-150";
const tabState = (active: boolean) => (active ? "text-accent" : "text-muted hover:text-text");

function Tab({ to, label, Icon, end }: { to: string; label: string; Icon: LucideIcon; end?: boolean }) {
  return (
    <li className="flex flex-1">
      <NavLink to={to} end={end} className={({ isActive }) => cn(tab, tabState(isActive))}>
        <Icon aria-hidden className="size-5" />
        {label}
      </NavLink>
    </li>
  );
}

const sheetLink = "flex min-h-11 items-center rounded-xl px-3 text-base text-text no-underline hover:bg-surface-2";

function More() {
  // Open state is tied to the path it was opened on, so any navigation (link,
  // back gesture, history) closes the sheet.
  const { pathname } = useLocation();
  const [openOn, setOpenOn] = useState<string | null>(null);
  const open = openOn === pathname;
  const setOpen = (next: boolean) => setOpenOn(next ? pathname : null);
  const inSections = new Set(sections.flatMap((s) => sectionItems(s).map((i) => i.to)));
  const infoPages = pageSlugs.filter((slug) => !inSections.has(`/${slug}`));
  return (
    <li className="flex flex-1">
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetTrigger className={cn(tab, tabState(open))}>
          <Ellipsis aria-hidden className="size-5" />
          {de.nav.more}
        </SheetTrigger>
        <SheetContent title={de.nav.more}>
          <nav aria-label={de.nav.label} className="flex flex-col gap-5">
            {sections.map((s) =>
              s.to ? (
                <Link key={s.id} to={s.to} className={cn(sheetLink, "font-semibold")}>
                  {s.label}
                </Link>
              ) : (
                <div key={s.id}>
                  <p className="label-caps px-3 pb-1 text-muted">{s.label}</p>
                  <ul>
                    {sectionItems(s).map((i) => (
                      <li key={i.to}>
                        <Link to={i.to} className={sheetLink}>
                          {i.label}
                        </Link>
                      </li>
                    ))}
                  </ul>
                </div>
              ),
            )}
            <div>
              <p className="label-caps px-3 pb-1 text-muted">{de.nav.infoPages}</p>
              <ul>
                {infoPages.map((slug) => (
                  <li key={slug}>
                    <Link to={`/${slug}`} className={sheetLink}>
                      {de.pages.titles[slug]}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          </nav>
          <div className="mt-4 flex items-center justify-between border-t border-divider px-3 pt-3">
            <span className="text-sm text-muted">{de.theme.label}</span>
            <ThemeMenu />
          </div>
        </SheetContent>
      </Sheet>
    </li>
  );
}

const TeamsTab = () => <Tab to="/teamuebersicht" label={de.nav.teams} Icon={UsersRound} />;

function MyTeamTab({ slug }: { slug: string }) {
  const { data } = useTeams();
  if (data && !data.some((t) => t.slug === slug)) return <TeamsTab />;
  return <Tab to={`/team/${slug}`} label={de.myTeam.label} Icon={Star} />;
}

export function BottomTabs() {
  const [myTeam] = useMyTeam();
  return (
    <nav
      aria-label={de.nav.tabsLabel}
      className="fixed inset-x-0 bottom-0 z-30 border-t border-border bg-surface pb-[env(safe-area-inset-bottom)] md:hidden"
    >
      <ul className="mx-auto flex max-w-md items-stretch gap-1 px-2 py-1">
        <Tab to="/" end label={de.nav.home} Icon={House} />
        <Tab to="/tabelle" label={de.nav.table} Icon={ListOrdered} />
        <Tab to="/kalender" label={de.nav.calendar} Icon={CalendarDays} />
        {myTeam ? <MyTeamTab slug={myTeam} /> : <TeamsTab />}
        <More />
      </ul>
    </nav>
  );
}
