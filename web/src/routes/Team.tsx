import { ArrowLeft } from "lucide-react";
import { Link, useParams } from "react-router";
import { ApiError } from "../api/client";
import { useTeam, type RosterPlayer, type TeamDetail, type TeamMatch } from "../api/teams";
import { ExternalLink } from "../features/ExternalLink";
import { InkPair } from "../features/InkPair";
import { InkStats } from "../features/InkStats";
import { StatusBadge } from "../features/MatchCard";
import { MyTeamButton } from "../features/MyTeamButton";
import { PlayerAvatar } from "../features/PlayerAvatar";
import { DecisionHint, decisionHint } from "../features/DecisionHint";
import { PositionChart } from "../features/PositionChart";
import { ResultBadge } from "../features/ResultBadge";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatMatchDate } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Badge, Card, CardBody, CardHeader, CardTitle, EmptyState, ErrorState, Skeleton, StatTile, Table, TD, TH, TR } from "../ui";

const t = de.team;

const percent = new Intl.NumberFormat("de-DE", { style: "percent", maximumFractionDigits: 0 });

function BackLink() {
  return (
    <Link to="/teamuebersicht" className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft className="size-4" /> {t.back}
    </Link>
  );
}

const socialKeys = ["homepage", "instagram", "twitch", "youtube", "twitter"] as const;

function Header({ d }: { d: TeamDetail }) {
  const archived = d.team.divisionNo === null;
  return (
    <section className="frame hero-glow mb-8 flex flex-col items-start gap-5 bg-surface px-5 py-6 sm:flex-row sm:items-center sm:px-8 sm:py-8">
      <span className="inline-flex shrink-0 rounded-[1.75rem] bg-surface-2 p-2 ring-1 ring-accent ring-inset">
        <TeamCrest slug={d.team.slug} name={d.team.name} className="size-20 sm:size-28" />
      </span>
      <div className="min-w-0 flex-1">
        <h1 className="text-4xl break-words hyphens-auto sm:text-5xl">{d.team.name}</h1>
        <div className="mt-3 flex flex-wrap items-center gap-2 text-sm text-muted">
          {d.team.short && <Badge>{d.team.short}</Badge>}
          <Badge tone={archived ? "neutral" : "accent"}>{d.team.division}</Badge>
          {d.founded && <Badge>{t.founded(d.founded)}</Badge>}
        </div>
        {archived && <p className="mt-2 text-sm text-muted">{t.archived}</p>}
      </div>
      <div className="flex flex-wrap gap-2">
        <MyTeamButton slug={d.team.slug} name={d.team.name} />
        {d.discord && <ExternalLink href={d.discord} label={t.discord} />}
        {socialKeys.map((k) => {
          const href = d.socials[k];
          return href && <ExternalLink key={k} href={href} label={t.links[k]} />;
        })}
      </div>
    </section>
  );
}

const teamsInSeason = (d: TeamDetail) => d.history.find((h) => h.season === d.season)?.teams ?? 0;

function Positions({ d }: { d: TeamDetail }) {
  if (d.positions.length < 2) return null;
  return (
    <Card className="mb-8">
      <CardHeader>
        <CardTitle>{t.positions.title}</CardTitle>
      </CardHeader>
      <CardBody>
        <PositionChart points={d.positions} teams={teamsInSeason(d)} />
      </CardBody>
    </Card>
  );
}

function Stats({ d }: { d: TeamDetail }) {
  const r = d.record;
  if (!r || d.rank === null) return null;
  const teams = teamsInSeason(d);
  const favourite = d.inkPreferences[0];
  return (
    <section aria-label={d.seasonName ?? undefined} className="mb-8">
      <h2 className="mb-3 label-caps text-muted">{d.seasonName}</h2>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <StatTile label={t.rank} value={teams ? t.rankOf(d.rank, teams) : d.rank} />
        <StatTile label={t.points} value={r.points} />
        <StatTile label={t.record} value={t.recordValue(r)} hint={t.recordHint} />
        <StatTile label={t.games} value={`${r.gameWins}:${r.gameLosses}`} />
        {favourite && (
          <StatTile
            label={t.favouriteInk}
            value={<InkPair combo={favourite.combo} className="font-sans text-base font-medium text-text" />}
            hint={t.favouriteInkHint(de.inks.decks(favourite.decks))}
            className="col-span-2 sm:col-span-4"
          />
        )}
      </dl>
    </section>
  );
}

function Roster({ d }: { d: TeamDetail }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.roster(d.rosterSeasonName)}</CardTitle>
      </CardHeader>
      <CardBody>
        {d.players.length === 0 ? (
          <p className="text-sm text-muted">{t.noRoster}</p>
        ) : (
          <ul className="grid gap-2 sm:grid-cols-2">
            {d.players.map((p) => (
              <RosterCard key={p.slug} p={p} />
            ))}
          </ul>
        )}
      </CardBody>
    </Card>
  );
}

function RosterCard({ p }: { p: RosterPlayer }) {
  return (
    <li>
      <Link
        to={`/player/${p.slug}`}
        className="flex min-h-11 items-center gap-3 rounded-xl border border-border bg-surface-2 px-3 py-2.5 text-text no-underline transition-colors duration-150 hover:border-accent"
      >
        <PlayerAvatar slug={p.slug} name={p.name} image={p.imageUrl} className="size-11" />
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium">{p.name}</span>
          {p.nickname && <span className="block truncate text-xs text-muted">„{p.nickname}“</span>}
          {p.stats && (
            <span className="flex flex-wrap gap-x-2 text-xs text-muted tabular-nums">
              <span>{t.playerStats(p.stats.games, percent.format(p.stats.winRate))}</span>
              {p.stats.elo !== null && <span>{t.playerElo(p.stats.elo)}</span>}
            </span>
          )}
          {p.rosterRole !== "player" && (
            <Badge tone={p.rosterRole === "captain" ? "accent" : "neutral"} className="mt-1">
              {de.roles[p.rosterRole]}
            </Badge>
          )}
        </span>
      </Link>
    </li>
  );
}

function MatchRow({ m }: { m: TeamMatch }) {
  const date = m.scheduledAt ? formatMatchDate(m.scheduledAt) : null;
  const played = m.ownScore !== undefined;
  const hint = decisionHint(m.decidedBy);
  return (
    <li>
      <Link
        to={`/match/${m.id}`}
        aria-label={`${t.matchday(m.spieltag)}, ${t.versus(m.opponent)}${played ? `, ${m.ownScore}:${m.oppScore}` : ""}${hint ? `, ${hint}` : ""}`}
        className={cn(
          "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 bg-surface px-4 py-3 text-sm text-text no-underline transition duration-150",
          "hover:bg-surface-2 hover:[--frame-bg:var(--surface-2)] focus-visible:outline-2 focus-visible:outline-accent",
          m.isLive ? "frame-strong" : "frame",
        )}
      >
        <span className="min-w-0">
          <span className="flex flex-wrap gap-x-2 text-xs text-muted">
            <span className="tabular-nums">{date ?? de.status.noDate}</span>
            <span>· {t.matchday(m.spieltag)}</span>
            <span>· {m.home ? t.home : t.away}</span>
          </span>
          <span className="mt-1 flex min-w-0 items-center gap-2">
            <TeamCrest slug={m.opponentSlug} name={m.opponent} className="size-8" />
            <span className="truncate font-medium">{m.opponent}</span>
          </span>
        </span>
        <span className="flex items-center gap-2">
          {m.overtime > 0 && played && (
            <Badge tone="overtime" title={de.status.overtimeLong(m.overtime)}>
              {de.status.overtime}
            </Badge>
          )}
          {played ? (
            <>
              <span className="flex flex-col items-center gap-1">
                <span className="font-display text-2xl leading-none font-semibold tabular-nums">
                  {m.ownScore}:{m.oppScore}
                </span>
                <DecisionHint by={m.decidedBy} />
              </span>
              {m.result && <ResultBadge result={m.result} />}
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
          <h2 id="upcoming-title" className="mb-3 text-2xl">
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
        <h2 id="results-title" className="mb-3 text-2xl">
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
      <h2 id="history-title" className="mb-3 text-2xl">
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
      <Positions d={d} />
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
