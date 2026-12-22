import { Users } from "lucide-react";
import { Link } from "react-router";
import { useTeams, type TeamListItem } from "../api/teams";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { useTitle } from "../lib/useTitle";
import { Badge, EmptyState, Query, Skeleton } from "../ui";

const t = de.teams;

type Group = { key: string; title: string; hint?: string; teams: TeamListItem[] };

function groups(teams: TeamListItem[]): Group[] {
  const byDivision = new Map<number, TeamListItem[]>();
  const qualifier: TeamListItem[] = [];
  const archive: TeamListItem[] = [];
  for (const tm of teams) {
    if (tm.divisionNo === null) archive.push(tm);
    else if (tm.isQualifier) qualifier.push(tm);
    else byDivision.set(tm.divisionNo, [...(byDivision.get(tm.divisionNo) ?? []), tm]);
  }
  const out: Group[] = [...byDivision]
    .sort(([a], [b]) => a - b)
    .map(([d, list]) => ({ key: `division-${d}`, title: de.table.division(d), teams: list }));
  if (qualifier.length) out.push({ key: "qualifikation", title: t.qualifier, teams: qualifier });
  if (archive.length) out.push({ key: "archiv", title: t.archive, hint: t.archiveHint, teams: archive });
  return out;
}

function TeamTile({ team, archived }: { team: TeamListItem; archived: boolean }) {
  return (
    <Link
      to={`/team/${team.slug}`}
      className={cn(
        "flex items-center gap-3 rounded-lg border border-border bg-surface px-3 py-3 text-text no-underline transition-colors duration-150",
        "hover:bg-surface-2/60 focus-visible:outline-2 focus-visible:outline-accent",
      )}
    >
      <TeamCrest slug={team.slug} name={team.name} className={cn("size-11", archived && "opacity-70")} />
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium">{team.name}</span>
        <span className="flex flex-wrap items-center gap-x-2 text-xs text-muted">
          {team.short && <span>{team.short}</span>}
          {!archived && (
            <span className="inline-flex items-center gap-1">
              <Users aria-hidden className="size-3" />
              {t.players(team.players)}
            </span>
          )}
          {team.founded && <span>{t.founded(team.founded)}</span>}
        </span>
      </span>
      {team.active === 0 && <Badge>{t.inactive}</Badge>}
    </Link>
  );
}

function TeamGroups({ teams }: { teams: TeamListItem[] }) {
  if (teams.length === 0) return <EmptyState title={t.noTeams} />;
  return (
    <div className="space-y-8">
      {groups(teams).map((g) => (
        <section key={g.key} aria-labelledby={`${g.key}-title`}>
          <div className="mb-3 flex flex-wrap items-baseline gap-x-3">
            <h2 id={`${g.key}-title`} className="text-xl">
              {g.title}
            </h2>
            {g.hint && <span className="text-sm text-muted">{g.hint}</span>}
          </div>
          <ul className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {g.teams.map((tm) => (
              <li key={tm.slug}>
                <TeamTile team={tm} archived={g.key === "archiv"} />
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

function TeamsSkeleton() {
  return (
    <div aria-busy className="space-y-3">
      <span className="sr-only">{de.common.loading}</span>
      <Skeleton className="h-6 w-32" />
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {Array.from({ length: 9 }, (_, i) => (
          <Skeleton key={i} className="h-17 w-full" />
        ))}
      </div>
    </div>
  );
}

// The overview shows the current season; a team's earlier seasons are on its page.
export default function Teamuebersicht() {
  useTitle(t.title);
  const query = useTeams();
  return (
    <>
      <div className="mb-6">
        <h1 className="text-3xl">{t.title}</h1>
        <p className="mt-2 max-w-xl text-muted">{t.intro}</p>
      </div>
      <Query query={query} loading={<TeamsSkeleton />}>
        {(teams) => <TeamGroups teams={teams} />}
      </Query>
    </>
  );
}
