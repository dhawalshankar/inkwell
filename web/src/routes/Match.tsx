import { ArrowLeft } from "lucide-react";
import { Link, useParams } from "react-router";
import { ApiError } from "../api/client";
import { useMatch, type MatchDeck, type MatchDetail, type MatchTable, type Side, type TableGame, type TableSide } from "../api/matches";
import { ExternalLink } from "../features/ExternalLink";
import { InkPair } from "../features/InkPair";
import { PlayerLink, TeamLink } from "../features/NameLink";
import { StatusBadge } from "../features/MatchCard";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatLongMatchDate } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Badge, Card, CardBody, EmptyState, ErrorState, Skeleton } from "../ui";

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
        <span className={cn("max-w-full font-display text-lg leading-tight break-words hyphens-auto sm:text-2xl", won(side) && "font-semibold")}>
          <TeamLink slug={tm.slug}>{tm.name}</TeamLink>
        </span>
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
              {m.streamUrl && m.status !== "finished" && <ExternalLink href={m.streamUrl} label={m.isLive ? t.watch : de.calendar.stream} primary={m.isLive} />}
              {m.vodUrl && <ExternalLink href={m.vodUrl} label={t.vod} />}
              {m.streamUrl && m.status === "finished" && !m.vodUrl && <ExternalLink href={m.streamUrl} label={de.calendar.stream} />}
            </div>
          )}
        </div>
      </CardBody>
    </Card>
  );
}

// GamePill shows one game as two halves, A's on the left: the winner's half is
// filled (muted when awarded), a draw fills both, a dot marks who started (if
// recorded) and a ring marks overtime.
function GamePill({ game, names, n }: { game: TableGame | undefined; names: Record<Side, string>; n: number }) {
  if (!game) {
    return <span role="img" aria-label={`${t.game(n)}: ${t.notPlayed}`} className="h-4 w-9 rounded-full border border-dashed border-border" />;
  }
  const draw = game.winner === "D";
  const result = draw ? t.drawGame : game.awarded ? t.awardedFor(names[game.winner as Side]) : t.wonBy(names[game.winner as Side]);
  const label = [`${t.game(n)}: ${result}`, game.overtime && !draw ? s.overtimeLong(1) : null, game.onPlay && t.startedBy(names[game.onPlay])]
    .filter(Boolean)
    .join(", ");
  const half = (side: Side) => (
    <span
      className={cn(
        "relative flex flex-1 items-center justify-center",
        draw ? "bg-ink-amethyst-soft" : game.winner === side && (game.awarded ? "bg-muted/50" : "bg-ink-emerald"),
      )}
    >
      {game.onPlay === side && (
        <span className={cn("size-1.5 rounded-full", game.winner === side && !draw && !game.awarded ? "bg-surface" : "bg-muted")} />
      )}
    </span>
  );
  return (
    <span
      role="img"
      aria-label={label}
      title={label}
      className={cn("flex h-4 w-9 overflow-hidden rounded-full border border-border", game.overtime && "ring-2 ring-ink-amethyst ring-offset-1 ring-offset-surface")}
    >
      {half("A")}
      <span className="w-px bg-border" />
      {half("B")}
    </span>
  );
}

function PlayerSide({ ts, won, align }: { ts: TableSide; won: boolean; align: "left" | "right" }) {
  const right = align === "right";
  return (
    <div className={cn("flex min-w-0 flex-col gap-1", right ? "items-end text-right" : "items-start text-left")}>
      <span className={cn("max-w-full break-words", !ts.player && "text-muted italic", won ? "font-semibold" : "font-medium")}>
        {ts.player && ts.playerSlug ? <PlayerLink slug={ts.playerSlug}>{ts.player}</PlayerLink> : (ts.player ?? t.noPlayer)}
      </span>
      {ts.nickname && <span className="-mt-1 text-xs text-muted">„{ts.nickname}“</span>}
      <InkPair combo={ts.ink} label={ts.inkLabel} reverse={right} />
    </div>
  );
}

function TableRow({ table, m }: { table: MatchTable; m: MatchDetail }) {
  const games = table.isDecider ? 1 : Math.max(2, table.games.length);
  const title = table.isDecider ? t.decider(table.tisch) : t.table(table.tisch);
  const names = { A: table.a.player ?? m.teamA.name, B: table.b.player ?? m.teamB.name };
  const decided = table.hasResult && table.a.wins !== table.b.wins;
  return (
    <li role="group" aria-label={title} className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-3 py-4 sm:gap-6">
      <PlayerSide ts={table.a} won={decided && table.a.wins > table.b.wins} align="left" />
      <div className="flex flex-col items-center gap-1.5">
        <span className={cn("text-[11px] font-semibold tracking-wide uppercase", table.isDecider ? "text-ink-amethyst" : "text-muted")}>
          {title}
        </span>
        <span className="font-display text-2xl leading-none font-semibold tabular-nums">
          {table.a.wins}:{table.b.wins}
        </span>
        <span className="flex gap-1.5">
          {Array.from({ length: games }, (_, i) => (
            <GamePill key={i} game={table.games[i]} names={names} n={i + 1} />
          ))}
        </span>
        {!table.hasResult && <span className="text-[11px] text-muted">{m.isLive ? t.playing : t.notPlayed}</span>}
      </div>
      <PlayerSide ts={table.b} won={decided && table.b.wins > table.a.wins} align="right" />
    </li>
  );
}

function Legend() {
  const pill = (cls: string, dot?: boolean) => (
    <span aria-hidden className={cn("flex h-3 w-7 overflow-hidden rounded-full border border-border", cls)}>
      <span className="flex flex-1 items-center justify-center bg-ink-emerald">{dot && <span className="size-1 rounded-full bg-surface" />}</span>
      <span className="w-px bg-border" />
      <span className="flex-1" />
    </span>
  );
  return (
    <p className="flex flex-wrap items-center justify-center gap-x-4 gap-y-1 border-t border-border pt-3 text-xs text-muted">
      <span className="inline-flex items-center gap-1.5">{pill("")} {t.legend.won}</span>
      <span className="inline-flex items-center gap-1.5">{pill("", true)} {t.legend.started}</span>
      <span className="inline-flex items-center gap-1.5">{pill("ring-2 ring-ink-amethyst ring-offset-1 ring-offset-surface")} {t.legend.overtime}</span>
      <span className="inline-flex items-center gap-1.5">
        <span aria-hidden className="h-3 w-7 rounded-full border border-border bg-ink-amethyst-soft" /> {t.legend.draw}
      </span>
    </p>
  );
}

function TablesSheet({ m }: { m: MatchDetail }) {
  return (
    <Card role="region" aria-labelledby="tables-title">
      <CardBody>
        <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-3 border-b border-border pb-3 text-sm font-medium sm:gap-6">
          <span className="flex min-w-0 items-center gap-2">
            <TeamCrest slug={m.teamA.slug} name={m.teamA.name} className="size-6" />
            <TeamLink slug={m.teamA.slug} className="truncate">
              {m.teamA.name}
            </TeamLink>
          </span>
          <h2 id="tables-title" className="text-base">
            {t.tables}
          </h2>
          <span className="flex min-w-0 flex-row-reverse items-center gap-2 text-right">
            <TeamCrest slug={m.teamB.slug} name={m.teamB.name} className="size-6" />
            <TeamLink slug={m.teamB.slug} className="truncate">
              {m.teamB.name}
            </TeamLink>
          </span>
        </div>
        <ol className="divide-y divide-border">
          {m.tables.map((table) => (
            <TableRow key={table.tisch} table={table} m={m} />
          ))}
        </ol>
        <Legend />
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
          <li key={d.deckId}>
            <Link
              to={`/deck/${d.deckId}`}
              className="flex items-center justify-between gap-3 rounded-lg border border-border px-3 py-2 text-sm text-text no-underline transition-colors duration-150 hover:bg-surface-2/60"
            >
              <span className="min-w-0">
                <span className="block truncate font-medium">{d.deckName ?? d.playerName}</span>
                <span className="block truncate text-xs text-muted">
                  {d.deckName ? `${d.playerName} · ` : ""}
                  {de.decks.cards(d.cardCount)}
                </span>
              </span>
              <InkPair combo={d.inks.map((i) => i.toLowerCase()).join("_")} />
            </Link>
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
        <TablesSheet m={m} />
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
