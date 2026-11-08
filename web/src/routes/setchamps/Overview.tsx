import { Link } from "react-router";
import { useSetChampsEvents, useSetChampsRanking, type SetChampsEvent } from "../../api/setChamps";
import { de } from "../../i18n/de";
import { dayInBerlin, formatDay } from "../../lib/format";
import { useTitle } from "../../lib/useTitle";
import { EmptyState, Query, Skeleton, StatTile } from "../../ui";
import { EventCard, eventWhere, PlayerName, SetChampsNav } from "./parts";

const t = de.setChamps;

// Overview is /set-champs: the current set's coming events, its latest
// results and the top of its ranking.
export default function Overview() {
  useTitle(t.title);
  const query = useSetChampsEvents();
  return (
    <div className="flex flex-col gap-8">
      <header className="flex flex-col gap-4">
        <h1 className="text-4xl">{t.title}</h1>
        <p className="max-w-prose text-muted">{t.intro}</p>
        <SetChampsNav />
      </header>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => {
          const current = data.sets[0];
          if (current === undefined) return <EmptyState title={t.empty} />;
          const today = dayInBerlin(new Date());
          const inSet = data.events.filter((e) => e.setNumber === current);
          const upcoming = data.events.filter((e) => e.eventDate >= today && e.top8.length === 0).sort((a, b) => a.eventDate.localeCompare(b.eventDate));
          const decided = inSet.filter((e) => e.top8.length > 0).slice(0, 4);
          const players = new Set(inSet.flatMap((e) => e.top8.map((p) => (p.gamertag ?? p.playerName).toLowerCase()))).size;
          return (
            <>
              <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <StatTile label={t.currentSet} value={t.set(current)} />
                <StatTile label={t.eventsTile} value={inSet.length} />
                <StatTile label={t.upcomingTile} value={upcoming.length} />
                <StatTile label={t.playersTile} value={players} />
              </dl>
              <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
                <section aria-labelledby="set-champs-recent" className="flex flex-col gap-4">
                  <div className="flex flex-wrap items-baseline justify-between gap-2">
                    <h2 id="set-champs-recent" className="text-2xl">
                      {t.recent}
                    </h2>
                    <Link to={`/set-champs/ergebnisse?set=${current}`}>{t.allResults}</Link>
                  </div>
                  {decided.length === 0 ? <p className="text-sm text-muted">{t.noRecent}</p> : decided.map((e) => <EventCard key={e.id} event={e} />)}
                </section>
                <div className="flex flex-col gap-6">
                  <Upcoming events={upcoming} />
                  <Leaders set={current} />
                </div>
              </div>
            </>
          );
        }}
      </Query>
    </div>
  );
}

function Upcoming({ events }: { events: SetChampsEvent[] }) {
  return (
    <section aria-labelledby="set-champs-upcoming" className="frame flex flex-col gap-3 bg-surface p-5">
      <h2 id="set-champs-upcoming" className="text-xl">
        {t.upcoming}
      </h2>
      {events.length === 0 ? (
        <p className="text-sm text-muted">{t.noUpcoming}</p>
      ) : (
        <ul className="divide-y divide-divider">
          {events.map((e) => (
            <li key={e.id} className="py-2">
              <p className="font-medium break-words">{e.name}</p>
              <p className="text-xs text-muted tabular-nums">{[formatDay(e.eventDate), eventWhere(e)].filter(Boolean).join(" · ")}</p>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Leaders({ set }: { set: number }) {
  const query = useSetChampsRanking(set);
  return (
    <section aria-labelledby="set-champs-leaders" className="frame flex flex-col gap-3 bg-surface p-5">
      <h2 id="set-champs-leaders" className="text-xl">
        {t.leaders}
      </h2>
      <Query query={query} loading={<Skeleton className="h-32" />}>
        {(data) =>
          data.players.length === 0 ? (
            <p className="text-sm text-muted">{t.noRanking}</p>
          ) : (
            <ol className="flex flex-col gap-2">
              {data.players.slice(0, 5).map((p) => (
                <li key={p.key} className="flex items-center gap-3">
                  <span className="w-6 shrink-0 font-display tabular-nums">{p.rank}.</span>
                  <span className="min-w-0 flex-1">
                    <PlayerName p={{ playerName: p.name, gamertag: p.gamertag }} />
                  </span>
                  <span className="font-semibold tabular-nums">{p.points}</span>
                </li>
              ))}
            </ol>
          )
        }
      </Query>
      <Link to={`/set-champs/rangliste?set=${set}`} className="text-sm">
        {t.fullRanking}
      </Link>
    </section>
  );
}
