import { Navigate, Outlet, useLocation, useOutletContext, useSearchParams } from "react-router";
import { useMe } from "../api/auth";
import { useDeputyTeams, type DeputyTeam } from "../api/managerDachDeputies";
import { managerDachDeputies } from "../i18n/de/managerDachDeputies";
import { useTitle } from "../lib/useTitle";
import { EmptyState, Query, Select, Skeleton } from "../ui";
import type { ManagerContext } from "./manager/context";
import { DachRoster } from "./manager/DachRoster";
import DeckMatch from "./manager/DeckMatch";
import Decks from "./manager/Decks";

const t = managerDachDeputies.page;

type DeputyContext = ManagerContext & { team: DeputyTeam };

// Stellvertretung is /stellvertretung: what an account may do for the teams
// it deputizes for in the current 2027 season (the roster, and the decks with
// the lineup right), without the manager role and without the rest of the
// team area. Its pages reuse the manager's through the outlet context.
export default function Stellvertretung() {
  useTitle(t.title);
  const { account, isPending } = useMe();
  const { pathname } = useLocation();
  const teams = useDeputyTeams(!!account);
  const [params, setParams] = useSearchParams();
  if (isPending) return <Skeleton className="h-64" />;
  if (!account) return <Navigate to={`/login?next=${encodeURIComponent(pathname)}`} replace />;
  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-3xl">{t.title}</h1>
      <Query query={teams} loading={<Skeleton className="h-64" />}>
        {(list) => {
          if (list.length === 0)
            return (
              <EmptyState title={t.none}>
                <p>{t.noneHint}</p>
              </EmptyState>
            );
          const asked = params.get("team");
          const team = list.find((x) => x.slug === asked) ?? list[0];
          const search = asked === team.slug ? `?team=${encodeURIComponent(team.slug)}` : "";
          const context: DeputyContext = { slug: team.slug, search, base: "/stellvertretung", team };
          return (
            <>
              <div className="flex flex-wrap items-end justify-between gap-3">
                <p className="max-w-prose text-sm text-muted">{t.intro}</p>
                {list.length > 1 && (
                  <Select
                    label={t.teamPicker}
                    value={team.slug}
                    onValueChange={(slug) => setParams({ team: slug })}
                    className="w-full sm:w-64"
                    options={list.map((x) => ({ value: x.slug, label: x.name }))}
                  />
                )}
              </div>
              <h2 className="text-xl font-semibold">{team.name}</h2>
              <Outlet key={team.slug} context={context} />
            </>
          );
        }}
      </Query>
    </div>
  );
}

const canLineup = (team: DeputyTeam) => team.permissions.includes("lineup");

export function StellvertretungStart() {
  const { slug, team } = useOutletContext<DeputyContext>();
  return (
    <div className="flex flex-col gap-8">
      <DachRoster slug={slug} />
      {canLineup(team) && (
        <section className="flex flex-col gap-4">
          <h2 className="text-xl font-semibold">{t.decksTitle}</h2>
          <Decks />
        </section>
      )}
    </div>
  );
}

export function StellvertretungDeckMatch() {
  const { search, team } = useOutletContext<DeputyContext>();
  if (!canLineup(team)) return <Navigate to={`/stellvertretung${search}`} replace />;
  return <DeckMatch />;
}
