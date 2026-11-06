import { ArrowRight, Users } from "lucide-react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { useNews } from "../api/content";
import { useElo } from "../api/elo";
import { useMatches, type MatchesResponse, type MatchListItem } from "../api/matches";
import { useTable } from "../api/table";
import { ExternalLink } from "../features/ExternalLink";
import { MatchCard } from "../features/MatchCard";
import { TeamLink } from "../features/NameLink";
import { PlayerAvatar } from "../features/PlayerAvatar";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { dayInBerlin, formatDay, formatDayRange } from "../lib/format";
import { currentMatchday } from "../lib/matchdays";
import { useTitle } from "../lib/useTitle";
import { Button, Card, CardBody, CardHeader, CardTitle, Skeleton } from "../ui";

const t = de.home;
const shown = 4;

function SectionSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div aria-busy className="space-y-2">
      <span className="sr-only">{de.common.loading}</span>
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-10 w-full" />
      ))}
    </div>
  );
}

function MoreLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="inline-flex items-center gap-1 text-sm font-medium">
      {children} <ArrowRight aria-hidden className="size-4" />
    </Link>
  );
}

function byDate(a: MatchListItem, b: MatchListItem) {
  return (a.scheduledAt ?? "~").localeCompare(b.scheduledAt ?? "~");
}

// The matches the front page leads with: live ones, else the next ones, else
// the latest results.
export function headlineMatches(matches: MatchListItem[]) {
  const live = matches.filter((m) => m.status === "live");
  if (live.length) return { kind: "live" as const, matches: live };
  const next = matches.filter((m) => m.status === "scheduled" && m.scheduledAt).sort(byDate);
  if (next.length) return { kind: "next" as const, matches: next.slice(0, shown) };
  const done = matches.filter((m) => m.status === "finished").sort(byDate);
  return { kind: "latest" as const, matches: done.slice(-shown).reverse() };
}

function Matchday({ data }: { data: MatchesResponse }) {
  const md = currentMatchday(data.matchdays, dayInBerlin(new Date()));
  const lead = headlineMatches(data.matches);
  const stream = lead.kind === "live" ? lead.matches.find((m) => m.streamUrl) : undefined;
  const range = md ? formatDayRange(md.dateFrom, md.dateTo) : null;
  return (
    <section aria-labelledby="matchday" className="space-y-3">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 id="matchday" className="text-2xl">
          {md ? t.matchday(md.no) : t[lead.kind]}
          {range && <span className="ml-3 text-base font-normal text-muted tabular-nums">{range}</span>}
        </h2>
        <MoreLink to="/kalender">{t.toCalendar}</MoreLink>
      </div>
      {lead.matches.length === 0 ? (
        <p className="text-muted">{t.noMatches}</p>
      ) : (
        <>
          {md && <p className="text-sm font-medium text-muted">{t[lead.kind]}</p>}
          <div className="grid gap-2 md:grid-cols-2">
            {lead.matches.map((m) => (
              <MatchCard key={m.id} match={m} />
            ))}
          </div>
          {stream?.streamUrl && <ExternalLink href={stream.streamUrl} label={t.stream} primary />}
        </>
      )}
    </section>
  );
}

function StandingsSnippet({ division }: { division: number }) {
  const query = useTable(division);
  const rows = query.data?.rows.slice(0, 5);
  return (
    <div role="region" aria-label={de.table.division(division)}>
      <h3 className="mb-1.5 text-sm font-medium text-muted">{de.table.division(division)}</h3>
      {!rows ? (
        <SectionSkeleton rows={5} />
      ) : (
        <ol className="space-y-1">
          {rows.map((r) => (
            <li key={r.slug} className="flex items-center gap-2.5 text-sm">
              <span className="w-5 text-right text-muted tabular-nums">{r.rank}</span>
              <TeamCrest slug={r.slug} name={r.team} className="size-6" />
              <TeamLink slug={r.slug} className="min-w-0 flex-1 truncate">
                {r.team}
              </TeamLink>
              <span className="font-semibold tabular-nums">{r.points}</span>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

function Standings() {
  const first = useTable(1);
  const divisions = first.data?.divisions ?? [];
  if (first.data && divisions.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.standings}</CardTitle>
        <MoreLink to="/tabelle">{t.fullTable}</MoreLink>
      </CardHeader>
      <CardBody className="grid gap-6 sm:grid-cols-2">
        {first.data ? divisions.map((d) => <StandingsSnippet key={d} division={d} />) : <SectionSkeleton rows={5} />}
      </CardBody>
    </Card>
  );
}

function LatestNews() {
  const query = useNews();
  const data = query.data;
  const posts = data?.posts.slice(0, 2) ?? [];
  const recaps = data?.items.slice(0, posts.length ? 2 : 3) ?? [];
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.news}</CardTitle>
        <MoreLink to="/news">{t.allNews}</MoreLink>
      </CardHeader>
      <CardBody>
        {!data ? (
          <SectionSkeleton />
        ) : posts.length + recaps.length === 0 ? (
          <p className="text-sm text-muted">{t.noNews}</p>
        ) : (
          <ul className="space-y-3">
            {posts.map((p) => (
              <li key={`p${p.id}`}>
                <Link to="/news" className="font-medium">
                  {p.title}
                </Link>
                <p className="text-xs text-muted">{formatDay(p.publishedAt)}</p>
              </li>
            ))}
            {recaps.map((r) => (
              <li key={`r${r.matchdayId}`}>
                <Link to="/news" className="font-medium">
                  {r.headline}
                </Link>
                <p className="text-xs text-muted tabular-nums">{formatDayRange(r.dateFrom, r.dateTo)}</p>
              </li>
            ))}
          </ul>
        )}
      </CardBody>
    </Card>
  );
}

function TopElo() {
  const query = useElo();
  const divisions = query.data?.divisions ?? [];
  if (query.data && divisions.every((d) => d.players.every((p) => p.games === 0))) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.topElo}</CardTitle>
        <MoreLink to="/ranking">{t.fullRanking}</MoreLink>
      </CardHeader>
      <CardBody className="space-y-4">
        {!query.data ? (
          <SectionSkeleton />
        ) : (
          divisions.map((d) => (
            <div key={d.divisionNo} role="region" aria-label={`${t.topElo} ${d.division}`}>
              <h3 className="mb-1.5 text-sm font-medium text-muted">{d.division}</h3>
              <ol className="space-y-1.5">
                {d.players.slice(0, 3).map((p) => (
                  <li key={p.slug} className="flex items-center gap-2.5 text-sm">
                    <span className="w-4 text-right text-muted tabular-nums">{p.rank}</span>
                    <PlayerAvatar slug={p.slug} name={p.name} image={p.imageUrl} className="size-7" />
                    <Link to={`/player/${p.slug}`} className="min-w-0 flex-1 truncate">
                      {p.name}
                    </Link>
                    <span className="font-semibold tabular-nums">{p.elo}</span>
                  </li>
                ))}
              </ol>
            </div>
          ))
        )}
      </CardBody>
    </Card>
  );
}

export default function Home() {
  useTitle();
  const matches = useMatches();
  return (
    <div className="space-y-10">
      <section className="pt-2 sm:pt-6">
        <h1 className="text-4xl sm:text-[4rem] sm:leading-none">{de.site.name}</h1>
        <p className="mt-3 font-display text-xl text-muted italic">{de.site.tagline}</p>
        <p className="mt-4 max-w-xl text-lg">{t.intro}</p>
        <div className="mt-6 flex flex-wrap gap-3">
          <Button asChild>
            <Link to="/tabelle">
              {t.toTable} <ArrowRight />
            </Link>
          </Button>
          <Button asChild variant="secondary">
            <Link to="/kalender">{t.toCalendar}</Link>
          </Button>
        </div>
      </section>

      {matches.data ? <Matchday data={matches.data} /> : !matches.isError && <SectionSkeleton rows={2} />}

      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <div className="space-y-6">
          <Standings />
          <LatestNews />
        </div>
        <div className="space-y-6">
          <TopElo />
          <Card className="bg-ink-sapphire-soft/40">
            <CardBody className="space-y-3">
              <Users aria-hidden className="size-6 text-ink-sapphire" />
              <h2 className="text-xl">{t.joinTitle}</h2>
              <p className="text-sm text-muted">{t.joinBody}</p>
              <Button asChild variant="secondary" size="sm">
                <Link to="/mitmachen">
                  {t.join} <ArrowRight />
                </Link>
              </Button>
            </CardBody>
          </Card>
        </div>
      </div>
    </div>
  );
}
