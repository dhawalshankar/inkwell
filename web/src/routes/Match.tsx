import { ArrowLeft, Check, Equal, ExternalLink, Play } from "lucide-react";
import { Link, useParams } from "react-router";
import { ApiError } from "../api/client";
import { useMatch, type MatchDeck, type MatchDetail, type MatchTable, type Side, type TableGame } from "../api/matches";
import { InkPair } from "../features/InkPair";
import { StatusBadge } from "../features/MatchCard";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatLongMatchDate } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, EmptyState, ErrorState, Skeleton } from "../ui";

const t = de.match;
const s = de.status;

function BackLink() {
  return (
    <Link to="/kalender" className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft className="size-4" /> {t.back}
    </Link>
  );
}

function where(m: MatchDetail) {
  const parts = [m.seasonName];
  if (m.stageLabel) parts.push(m.stageLabel);
  else if (m.matchday) parts.push(t.matchday(m.matchday.no));
  parts.push(m.divisionLabel);
  return parts.join(" · ");
}

function Scoreboard({ m }: { m: MatchDetail }) {
  const won = (side: Side) => m.winner === side;
  const team = (side: Side) => {
    const tm = side === "A" ? m.teamA : m.teamB;
    return (
      <div className={cn("flex min-w-0 flex-col items-center gap-2 text-center", m.winner && !won(side) && m.winner !== "D" && "text-muted")}>
        <TeamCrest slug={tm.slug} name={tm.name} className="size-14 sm:size-20" />
        <span className={cn("max-w-full font-display text-lg leading-tight break-words hyphens-auto sm:text-2xl", won(side) && "font-semibold")}>{tm.name}</span>
      </div>
    );
  };
  const date = m.scheduledAt ? formatLongMatchDate(m.scheduledAt) : null;
  return (
    <Card className="mb-8">
      <CardBody>
        <div className="mb-4 flex flex-wrap items-center justify-center gap-2 text-center text-sm text-muted">
          <span>{where(m)}</span>
          <StatusBadge status={m.status} />
        </div>
        <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-start gap-3 sm:gap-6">
          {team("A")}
          <div className="self-center text-center">
            <div aria-label={t.result} className="font-display text-4xl font-semibold tabular-nums sm:text-6xl">
              {m.scoreA !== null && m.scoreB !== null ? `${m.scoreA}:${m.scoreB}` : "–"}
            </div>
          </div>
          {team("B")}
        </div>
        <div className="mt-4 flex flex-col items-center gap-2 text-center text-sm">
          {m.winner && <p className="font-medium">{m.winner === "D" ? t.drawResult : t.winner(m.winner === "A" ? m.teamA.name : m.teamB.name)}</p>}
          {m.awarded && <p className="text-muted">{t.awardedResult}</p>}
          {m.deciders > 0 && <Badge tone="amethyst">{s.decider(m.deciders)}</Badge>}
          <p className="text-muted tabular-nums">{date ?? s.noDate}</p>
          {(m.streamUrl || m.vodUrl) && (
            <div className="mt-1 flex flex-wrap justify-center gap-2">
              {m.streamUrl && m.status !== "finished" && <External href={m.streamUrl} label={m.isLive ? t.watch : de.calendar.stream} primary={m.isLive} />}
              {m.vodUrl && <External href={m.vodUrl} label={t.vod} />}
              {m.streamUrl && m.status === "finished" && !m.vodUrl && <External href={m.streamUrl} label={de.calendar.stream} />}
            </div>
          )}
        </div>
      </CardBody>
    </Card>
  );
}

// Stream and VOD URLs are typed in by hand (or imported), so only web links become links.
function External({ href, label, primary }: { href: string; label: string; primary?: boolean }) {
  if (!/^https?:\/\//i.test(href.trim())) return null;
  return (
    <Button asChild size="sm" variant={primary ? "primary" : "secondary"}>
      <a href={href} target="_blank" rel="noopener noreferrer">
        {label} <ExternalLink />
      </a>
    </Button>
  );
}

function GameCell({ game, side }: { game: TableGame | undefined; side: Side }) {
  if (!game) return <span className="text-muted">·</span>;
  const won = game.winner === side;
  const label = game.winner === "D" ? t.drawGame : won ? (game.awarded ? t.awardedGame : t.won) : t.lost;
  return (
    <span role="img" aria-label={game.onPlay === side ? `${label}, ${t.onPlay}` : label} title={label} className="inline-flex items-center justify-center gap-1">
      {game.onPlay === side && <Play aria-hidden className="size-2.5 fill-current text-muted" />}
      {game.winner === "D" ? (
        <Equal aria-hidden className="size-4 text-ink-amethyst" />
      ) : won ? (
        <Check aria-hidden className={cn("size-4", game.awarded ? "text-muted" : "text-ink-emerald")} />
      ) : (
        <span aria-hidden className="text-muted">–</span>
      )}
    </span>
  );
}

function TableCard({ table, m }: { table: MatchTable; m: MatchDetail }) {
  const games = table.isDecider ? 1 : Math.max(2, table.games.length);
  const title = table.isDecider ? t.decider(table.tisch) : t.table(table.tisch);
  const row = (side: Side) => {
    const ts = side === "A" ? table.a : table.b;
    const team = side === "A" ? m.teamA : m.teamB;
    const other = side === "A" ? table.b : table.a;
    return (
      <tr className="border-b border-border last:border-b-0">
        <th scope="row" className="py-2 pr-2 text-left font-normal">
          <span className="block text-xs text-muted">{team.name}</span>
          <span className="flex flex-wrap items-baseline gap-x-1.5">
            <span className={cn("font-medium", !ts.player && "text-muted italic", table.hasResult && ts.wins > other.wins && "font-semibold")}>
              {ts.player ?? t.noPlayer}
            </span>
            {ts.nickname && <span className="text-xs text-muted">„{ts.nickname}“</span>}
          </span>
          <InkPair combo={ts.ink} label={ts.inkLabel} className="mt-1" />
        </th>
        {Array.from({ length: games }, (_, i) => (
          <td key={i} className="w-12 px-1 text-center">
            <GameCell game={table.games[i]} side={side} />
          </td>
        ))}
        <td className="w-10 pl-2 text-right font-display text-lg font-semibold tabular-nums">{ts.wins}</td>
      </tr>
    );
  };
  return (
    <Card role="region" aria-label={title}>
      <CardHeader>
        <CardTitle className="text-base">{title}</CardTitle>
        {!table.hasResult && <span className="text-xs text-muted">{m.isLive ? t.playing : t.notPlayed}</span>}
      </CardHeader>
      <CardBody className="pt-2">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-xs text-muted">
              <th className="sr-only">{de.calendar.team}</th>
              {Array.from({ length: games }, (_, i) => {
                const g = table.games[i];
                return (
                  <th key={i} className="px-1 pb-1 text-center font-medium whitespace-nowrap">
                    {table.isDecider ? "" : t.game(i + 1)}
                    {g?.overtime && (
                      <Badge tone="amethyst" className="mt-0.5 flex w-fit px-1.5 mx-auto" title={s.overtimeLong(1)}>
                        {s.overtime}
                      </Badge>
                    )}
                  </th>
                );
              })}
              <th className="pb-1 text-right font-medium">
                <abbr title={t.gamesWon} className="no-underline">
                  Σ
                </abbr>
              </th>
            </tr>
          </thead>
          <tbody>
            {row("A")}
            {row("B")}
          </tbody>
        </table>
      </CardBody>
    </Card>
  );
}

function DeckList({ team, decks }: { team: string; decks: MatchDeck[] }) {
  return (
    <section aria-label={t.deckOf(team)}>
      <h3 className="mb-2 text-base">{team}</h3>
      <ul className="space-y-2">
        {decks.map((d) => (
          <li key={d.deckId} className="flex items-center justify-between gap-3 rounded-lg border border-border px-3 py-2 text-sm">
            <span className="min-w-0">
              <span className="text-xs text-muted">{t.table(d.slotIndex)}</span>
              <span className="block truncate font-medium">{d.deckName ?? d.playerName}</span>
            </span>
            <InkPair combo={d.inks.map((i) => i.toLowerCase()).join("_")} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function MatchView({ m }: { m: MatchDetail }) {
  const hasDecks = m.decks.a.length + m.decks.b.length > 0;
  return (
    <>
      <BackLink />
      <h1 className="sr-only">{t.title(m.teamA.name, m.teamB.name)}</h1>
      <Scoreboard m={m} />
      {m.tables.length > 0 ? (
        <section aria-labelledby="tables-title">
          <h2 id="tables-title" className="mb-3 text-xl">
            {t.tables}
          </h2>
          <div className="grid gap-3 md:grid-cols-2">
            {m.tables.map((table) => (
              <TableCard key={table.tisch} table={table} m={m} />
            ))}
          </div>
        </section>
      ) : (
        !m.awarded && <p className="text-center text-muted">{m.status === "pending" ? t.pending : t.preview}</p>
      )}
      {hasDecks && (
        <section aria-labelledby="decks-title" className="mt-8">
          <h2 id="decks-title" className="mb-3 text-xl">
            {t.decks}
          </h2>
          <div className="grid gap-6 md:grid-cols-2">
            {m.decks.a.length > 0 && <DeckList team={m.teamA.name} decks={m.decks.a} />}
            {m.decks.b.length > 0 && <DeckList team={m.teamB.name} decks={m.decks.b} />}
          </div>
        </section>
      )}
    </>
  );
}

function MatchSkeleton() {
  return (
    <div aria-busy className="space-y-4">
      <span className="sr-only">{de.common.loading}</span>
      <Skeleton className="h-56 w-full" />
      <div className="grid gap-3 md:grid-cols-2">
        {Array.from({ length: 3 }, (_, i) => (
          <Skeleton key={i} className="h-36 w-full" />
        ))}
      </div>
    </div>
  );
}

export default function Match() {
  const { id } = useParams();
  const n = Number(id);
  const valid = Number.isInteger(n) && n > 0 && String(n) === id;
  const query = useMatch(valid ? n : undefined);
  const missing = !valid || (query.error instanceof ApiError && query.error.status === 404);
  const m = query.data;
  useTitle(missing ? t.notFound : m ? t.title(m.teamA.name, m.teamB.name) : undefined);
  if (missing) {
    return (
      <>
        <BackLink />
        <EmptyState titleAs="h1" title={t.notFound} />
      </>
    );
  }
  if (m) return <MatchView m={m} />;
  if (query.isError && !query.isFetching) return <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />;
  return <MatchSkeleton />;
}
