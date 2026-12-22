import { ArrowRight, Medal, Trophy } from "lucide-react";
import type { ReactNode } from "react";
import { Link, useSearchParams } from "react-router";
import { useRecap, type RecapDivision, type RecapResponse, type RecapTeam } from "../api/content";
import type { ComboStat } from "../api/stats";
import { InkPair } from "../features/InkPair";
import { MatchCard } from "../features/MatchCard";
import { TeamLink } from "../features/NameLink";
import { PlayerAvatar } from "../features/PlayerAvatar";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { useTitle } from "../lib/useTitle";
import { Button, Card, CardBody, CardHeader, CardTitle, EmptyState, Query, Select, Skeleton, StatTile } from "../ui";

const t = de.recap;

function positiveInt(value: string | null) {
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : undefined;
}

function RecapSkeleton() {
  return (
    <div aria-busy className="space-y-4">
      <span className="sr-only">{de.common.loading}</span>
      <div className="grid gap-4 md:grid-cols-2">
        <Skeleton className="h-64" />
        <Skeleton className="h-64" />
      </div>
      <Skeleton className="h-24" />
    </div>
  );
}

function Podium({ label, team, icon, className }: { label: string; team: RecapTeam; icon: ReactNode; className?: string }) {
  return (
    <div className={cn("flex items-center gap-3", className)}>
      <TeamCrest slug={team.slug} name={team.team} className="size-10" />
      <div className="min-w-0">
        <p className="flex items-center gap-1 text-xs font-medium text-muted">
          {icon}
          {label}
        </p>
        <TeamLink slug={team.slug} className="block truncate font-display text-lg font-semibold">
          {team.team}
        </TeamLink>
      </div>
    </div>
  );
}

function DivisionCard({ d, complete, dach }: { d: RecapDivision; complete: boolean; dach: boolean }) {
  return (
    <Card role="region" aria-label={d.division}>
      <CardHeader>
        <CardTitle>{d.division}</CardTitle>
      </CardHeader>
      <CardBody className="space-y-5">
        {d.champion ? (
          <div className="space-y-3">
            <Podium label={t.champion} team={d.champion} icon={<Trophy aria-hidden className="size-3.5 text-ink-amber" />} />
            {dach && <p className="pl-1 text-sm text-muted">{t.trophy}</p>}
            <div className="flex flex-wrap gap-x-6 gap-y-3 pl-1">
              {d.runnerUp && <Podium label={t.runnerUp} team={d.runnerUp} icon={<Medal aria-hidden className="size-3.5 text-ink-steel" />} />}
              {d.third && <Podium label={t.third} team={d.third} icon={<Medal aria-hidden className="size-3.5 text-ink-ruby" />} />}
            </div>
          </div>
        ) : (
          d.hasPlayoffs && <p className="text-sm text-muted">{t.noChampion}</p>
        )}
        {d.leader && (
          <div className="rounded-lg border border-border px-3 py-2.5">
            <p className="text-xs font-medium text-muted">{complete ? t.leader : t.leaderSoFar}</p>
            <div className="mt-1 flex items-center gap-2">
              <TeamCrest slug={d.leader.slug} name={d.leader.team} className="size-6" />
              <TeamLink slug={d.leader.slug} className="truncate font-medium">
                {d.leader.team}
              </TeamLink>
            </div>
            <p className="mt-1 text-xs text-muted tabular-nums">{t.leaderRecord(d.leader)}</p>
          </div>
        )}
        <div>
          <h3 className="mb-2 text-sm font-medium text-muted">{t.topPlayers}</h3>
          {d.topPlayers.length === 0 ? (
            <p className="text-sm text-muted">{t.noPlayers}</p>
          ) : (
            <ol className="space-y-2">
              {d.topPlayers.map((p) => (
                <li key={p.slug} className="flex items-center gap-3">
                  <span className="w-4 text-center text-sm font-semibold text-muted tabular-nums">{p.rank}</span>
                  <PlayerAvatar slug={p.slug} name={p.name} image={p.imageUrl} className="size-8" />
                  <span className="min-w-0">
                    <Link to={`/player/${p.slug}`} className="block truncate font-medium">
                      {p.name}
                    </Link>
                    <span className="block truncate text-xs text-muted">
                      {p.teamName} · {(dach ? t.eloBo3 : t.elo)(p.elo, p.games)}
                    </span>
                  </span>
                </li>
              ))}
            </ol>
          )}
        </div>
      </CardBody>
    </Card>
  );
}

function Combo({ label, hint, combo }: { label: string; hint?: string; combo: ComboStat }) {
  return (
    <div className="rounded-lg border border-border px-3 py-2.5">
      <p className="text-xs font-medium text-muted">
        {label}
        {hint && <span className="font-normal"> ({hint})</span>}
      </p>
      <InkPair combo={combo.combo} className="mt-1.5 text-sm text-text" />
      <p className="mt-1 text-xs text-muted tabular-nums">{t.comboLine(combo.decks, combo.winrate)}</p>
    </div>
  );
}

function Recap({ data }: { data: RecapResponse }) {
  if (data.season === null) return <EmptyState title={t.noSeason} />;
  const tot = data.totals;
  return (
    <div className="space-y-8">
      {!data.complete && data.seasonName && <p className="rounded-lg bg-surface-2 px-4 py-3 text-sm">{t.running(data.seasonName)}</p>}
      <div className="grid grid-cols-1 items-start gap-4 md:grid-cols-2">
        {data.divisions.map((d) => (
          <DivisionCard key={d.divisionNo} d={d} complete={data.complete} dach={data.format === "dach2027"} />
        ))}
      </div>

      <section aria-labelledby="numbers">
        <h2 id="numbers" className="mb-3 text-2xl">
          {t.numbers}
        </h2>
        <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          <StatTile label={t.tiles.matches} value={tot.matches} hint={tot.matches < tot.scheduled ? t.ofScheduled(tot.scheduled) : undefined} />
          <StatTile label={t.tiles.games} value={tot.games} />
          <StatTile label={t.tiles.players} value={tot.players} />
          {data.format === "dach2027" ? (
            <StatTile label={de.stats.timedDraws} value={tot.timedDraws} hint={de.stats.timedDrawsHint} />
          ) : (
            <>
              <StatTile label={t.tiles.overtime} value={`${tot.overtimePercent.toLocaleString("de-DE")} %`} hint={t.overtimeHint(tot.overtimeGames, tot.games)} />
              <StatTile label={t.tiles.drawn} value={tot.drawnGames} />
            </>
          )}
          <StatTile label={t.tiles.deciders} value={tot.deciders} />
        </dl>
      </section>

      <div className="grid grid-cols-1 items-start gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
        <section aria-labelledby="inks">
          <h2 id="inks" className="mb-3 text-2xl">
            {t.inks}
          </h2>
          {data.inks.mostPlayed ? (
            <div className="space-y-3">
              <Combo label={t.mostPlayed} combo={data.inks.mostPlayed} />
              {data.inks.best && <Combo label={t.best} hint={t.bestHint(data.inks.minDecks)} combo={data.inks.best} />}
              <Button asChild variant="ghost" size="sm">
                <Link to={data.isCurrent ? "/statistik" : `/statistik?saison=${data.season}`}>
                  {t.toStats} <ArrowRight />
                </Link>
              </Button>
            </div>
          ) : (
            <p className="text-sm text-muted">{t.noInks}</p>
          )}
        </section>
        <section aria-labelledby="wins">
          <h2 id="wins" className="mb-3 text-2xl">
            {t.biggestWins}
          </h2>
          {data.biggestWins.length === 0 ? (
            <p className="text-sm text-muted">{t.noWins}</p>
          ) : (
            <div className="space-y-2">
              {data.biggestWins.map((m) => (
                <MatchCard key={m.id} match={m} />
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}

export default function RueckblickPage() {
  useTitle(t.title);
  const [params, setParams] = useSearchParams();
  const season = positiveInt(params.get("saison"));
  const query = useRecap(season);
  const data = query.data;
  const options = data?.seasonOptions ?? [];
  return (
    <>
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-3xl">{data?.seasonName ? `${t.title} ${data.seasonName}` : t.title}</h1>
          <p className="mt-2 max-w-xl text-muted">{t.intro}</p>
        </div>
        {options.length > 1 && data?.season != null && (
          <Select
            label={t.season}
            value={String(data.season)}
            onValueChange={(v) => {
              const id = Number(v);
              setParams(options.find((o) => o.id === id)?.current ? {} : { saison: String(id) }, { replace: true });
            }}
            options={options.map((o) => ({ value: String(o.id), label: o.name }))}
          />
        )}
      </div>
      <Query query={query} loading={<RecapSkeleton />}>
        {(d) => <Recap data={d} />}
      </Query>
    </>
  );
}
