import { ArrowLeft } from "lucide-react";
import { Link, useParams } from "react-router";
import { ApiError } from "../api/client";
import { useTeam, type RosterPlayer, type TeamDetail, type TeamMatch } from "../api/teams";
import { ExternalLink } from "../features/ExternalLink";
import { InkStats } from "../features/InkStats";
import { StatusBadge } from "../features/MatchCard";
import { PlayerAvatar } from "../features/PlayerAvatar";
import { ResultBadge } from "../features/ResultBadge";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatMatchDate } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Badge, Card, CardBody, CardHeader, CardTitle, EmptyState, ErrorState, Skeleton, StatTile, Table, TD, TH, TR } from "../ui";

const t = de.team;

function BackLink() {
  return (
    <Link to="/teamuebersicht" className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft className="size-4" /> {t.back}
    </Link>
  );
}

function Header({ d }: { d: TeamDetail }) {
  const archived = d.team.divisionNo === null;
  return (
    <div className="mb-6 flex flex-col items-start gap-4 sm:flex-row sm:items-center">
      <TeamCrest slug={d.team.slug} name={d.team.name} className="size-16 sm:size-20" />
      <div className="min-w-0 flex-1">
        <h1 className="text-3xl break-words hyphens-auto sm:text-4xl">{d.team.name}</h1>
        <div className="mt-2 flex flex-wrap items-center gap-2 text-sm text-muted">
          {d.team.short && <Badge>{d.team.short}</Badge>}
          <Badge tone={archived ? "neutral" : "accent"}>{d.team.division}</Badge>
          {d.founded && <span>{t.founded(d.founded)}</span>}
        </div>
        {archived && <p className="mt-2 text-sm text-muted">{t.archived}</p>}
      </div>
      {d.discord && <ExternalLink href={d.discord} label={t.discord} />}
    </div>
  );
}

function Stats({ d }: { d: TeamDetail }) {
  const r = d.record;
  if (!r || d.rank === null) return null;
  const teams = d.history.find((h) => h.season === d.season)?.teams ?? 0;
  return (
    <section aria-label={d.seasonName ?? undefined} className="mb-8">
      <h2 className="mb-2 text-sm font-medium text-muted">{d.seasonName}</h2>
      <dl className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        <StatTile label={t.rank} value={teams ? t.rankOf(d.rank, teams) : d.rank} />
        <StatTile label={t.points} value={r.points} />
        <StatTile label={t.record} value={t.recordValue(r)} hint={t.recordHint} />
        <StatTile label={t.games} value={`${r.gameWins}:${r.gameLosses}`} />
      </dl>
    </section>
  );
}

function Roster({ d }: { d: TeamDetail }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.roster(d.seasonName)}</CardTitle>
      </CardHeader>
      <CardBody>
        {d.players.length === 0 ? (
          <p className="text-sm text-muted">{t.noRoster}</p>
        ) : (
          <ul className="space-y-1">
            {d.players.map((p) => (
              <RosterRow key={p.slug} p={p} />
            ))}
          </ul>
        )}
      </CardBody>
    </Card>
  );
}

function RosterRow({ p }: { p: RosterPlayer }) {
  return (
    <li>
      <Link
        to={`/player/${p.slug}`}
        className="-mx-2 flex items-center gap-3 rounded-lg px-2 py-1.5 text-text no-underline hover:bg-surface-2/60"
      >
        <PlayerAvatar slug={p.slug} name={p.name} image={p.imageUrl} />
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium">{p.name}</span>
          {p.nickname && <span className="block truncate text-xs text-muted">„{p.nickname}“</span>}
        </span>
        {p.rosterRole !== "player" && <Badge tone={p.rosterRole === "captain" ? "amethyst" : "neutral"}>{de.roles[p.rosterRole]}</Badge>}
      </Link>
    </li>
  );
}

function MatchRow({ m }: { m: TeamMatch }) {
  const date = m.scheduledAt ? formatMatchDate(m.scheduledAt) : null;
  const played = m.result !== undefined;
  return (
    <li>
      <Link
        to={`/match/${m.id}`}
        aria-label={`${t.matchday(m.spieltag)}, ${t.versus(m.opponent)}${played ? `, ${m.ownScore}:${m.oppScore}` : ""}`}
        className={cn(
          "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 rounded-lg border border-border bg-surface px-3 py-2.5 text-sm text-text no-underline",
          "hover:bg-surface-2/60 focus-visible:outline-2 focus-visible:outline-accent",
          m.isLive && "border-ink-ruby",
        )}
      >
        <span className="min-w-0">
          <span className="flex flex-wrap gap-x-2 text-xs text-muted">
            <span className="tabular-nums">{date ?? de.status.noDate}</span>
            <span>· {t.matchday(m.spieltag)}</span>
            <span>· {m.home ? t.home : t.away}</span>
          </span>
          <span className="mt-1 flex min-w-0 items-center gap-2">
            <TeamCrest slug={m.opponentSlug} name={m.opponent} className="size-6" />
            <span className="truncate">{m.opponent}</span>
          </span>
        </span>
        <span className="flex items-center gap-2">
          {m.overtime > 0 && played && (
            <Badge tone="amethyst" title={de.status.overtimeLong(m.overtime)}>
              {de.status.overtime}
            </Badge>
          )}
          {played ? (
            <>
              <span className="font-display text-lg font-semibold tabular-nums">
                {m.ownScore}:{m.oppScore}
              </span>
              <ResultBadge result={m.result!} />
            </>
          ) : (
            <StatusBadge status={m.status} />
          )}
        </span>
      </Link>
    </li>
  );
}

function Matches({ d }: { d: TeamDetail }) {
  const names = new Map(d.history.map((h) => [h.season, h.seasonName]));
  const seasons = [...new Set(d.played.map((m) => m.season))];
  return (
    <div className="space-y-8">
      {d.upcoming.length > 0 && (
        <section aria-labelledby="upcoming-title">
          <h2 id="upcoming-title" className="mb-3 text-xl">
            {t.upcoming}
          </h2>
          <ul className="grid gap-2 md:grid-cols-2">
            {d.upcoming.map((m) => (
              <MatchRow key={m.id} m={m} />
            ))}
          </ul>
        </section>
      )}
      <section aria-labelledby="results-title">
        <h2 id="results-title" className="mb-3 text-xl">
          {t.results}
        </h2>
        {d.played.length === 0 && <p className="text-sm text-muted">{t.noResults}</p>}
        <div className="space-y-6">
          {seasons.map((se) => (
            <section key={se} aria-label={t.resultsOf(names.get(se) ?? "")}>
              {seasons.length > 1 && <h3 className="mb-2 text-sm font-medium text-muted">{names.get(se)}</h3>}
              <ul className="grid gap-2 md:grid-cols-2">
                {d.played
                  .filter((m) => m.season === se)
                  .map((m) => (
                    <MatchRow key={m.id} m={m} />
                  ))}
              </ul>
            </section>
          ))}
        </div>
      </section>
    </div>
  );
}

function Abbr({ label }: { label: readonly [string, string] }) {
  return (
    <abbr title={label[1]} className="no-underline">
      {label[0]}
    </abbr>
  );
}

function History({ d }: { d: TeamDetail }) {
  const c = t.cols;
  return (
    <section aria-labelledby="history-title" className="mt-8">
      <h2 id="history-title" className="mb-3 text-xl">
        {t.history}
      </h2>
      {d.history.length === 0 ? (
        <p className="text-sm text-muted">{t.noHistory}</p>
      ) : (
        <Card>
          <Table>
            <thead>
              <tr>
                <TH align="left">{c.season}</TH>
                <TH align="left">{c.division}</TH>
                <TH>{c.rank}</TH>
                <TH>
                  <Abbr label={c.played} />
                </TH>
                <TH>{c.games}</TH>
                <TH>
                  <Abbr label={c.points} />
                </TH>
              </tr>
            </thead>
            <tbody>
              {d.history.map((h) => (
                <TR key={h.season}>
                  <TD align="left" className="font-medium">
                    <Link to={h.current ? "/tabelle" : `/tabelle?saison=${h.season}${h.divisionNo === 1 ? "" : `&division=${h.divisionNo}`}`}>
                      {h.seasonName}
                    </Link>
                  </TD>
                  <TD align="left">
                    {h.division}
                    {h.isQualifier && <span className="ml-2 text-xs text-muted">{t.qualifier}</span>}
                  </TD>
                  <TD>{h.rank ?? "–"}</TD>
                  <TD>{h.record?.played ?? "–"}</TD>
                  <TD>{h.record ? `${h.record.gameWins}:${h.record.gameLosses}` : "–"}</TD>
                  <TD className="font-semibold">{h.record?.points ?? "–"}</TD>
                </TR>
              ))}
            </tbody>
          </Table>
        </Card>
      )}
    </section>
  );
}

function TeamView({ d }: { d: TeamDetail }) {
  return (
    <>
      <BackLink />
      <Header d={d} />
      <Stats d={d} />
      <div className="mb-8 grid gap-6 md:grid-cols-2">
        <Roster d={d} />
        <Card>
          <CardHeader>
            <CardTitle>{de.inks.title}</CardTitle>
          </CardHeader>
          <CardBody>
            <InkStats rows={d.inkPreferences} />
          </CardBody>
        </Card>
      </div>
      <Matches d={d} />
      <History d={d} />
    </>
  );
}

function TeamSkeleton() {
  return (
    <div aria-busy className="space-y-4">
      <span className="sr-only">{de.common.loading}</span>
      <div className="flex items-center gap-4">
        <Skeleton className="size-20 rounded-full" />
        <Skeleton className="h-10 w-64" />
      </div>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-16 w-full" />
        ))}
      </div>
      <div className="grid gap-6 md:grid-cols-2">
        <Skeleton className="h-72 w-full" />
        <Skeleton className="h-72 w-full" />
      </div>
    </div>
  );
}

export default function Team() {
  const { slug } = useParams();
  const query = useTeam(slug);
  const missing = query.error instanceof ApiError && query.error.status === 404;
  const d = query.data;
  useTitle(missing ? t.notFound : d?.team.name);
  if (missing) {
    return (
      <>
        <BackLink />
        <EmptyState titleAs="h1" title={t.notFound} />
      </>
    );
  }
  if (d) return <TeamView d={d} />;
  if (query.isError && !query.isFetching) return <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />;
  return <TeamSkeleton />;
}
