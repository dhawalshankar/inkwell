import { ArrowLeft } from "lucide-react";
import { useState } from "react";
import { Link, useParams } from "react-router";
import { ApiError } from "../api/client";
import { usePlayer, type PlayerDetail, type RecentTable } from "../api/players";
import { InkPair } from "../features/InkPair";
import { InkStats } from "../features/InkStats";
import { PlayerAvatar } from "../features/PlayerAvatar";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatMatchDate } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, EmptyState, ErrorState, Skeleton, StatTile } from "../ui";

const t = de.player;

function BackLink() {
  return (
    <Link to="/players" className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft className="size-4" /> {t.back}
    </Link>
  );
}

const percent = new Intl.NumberFormat("de-DE", { style: "percent", maximumFractionDigits: 0 });

function Header({ d }: { d: PlayerDetail }) {
  const team = d.currentTeam;
  const captain = d.teamHistory.find((h) => h.isCurrent)?.rosterRole;
  return (
    <div className="mb-6 flex flex-col items-start gap-4 sm:flex-row sm:items-center">
      <PlayerAvatar slug={d.slug} name={d.player.name} image={d.player.imageUrl} className="size-16 text-xl sm:size-20 sm:text-2xl" />
      <div className="min-w-0">
        <h1 className="text-3xl break-words sm:text-4xl">{d.player.name}</h1>
        {d.player.nickname && d.player.nickname !== d.player.name && <p className="text-muted">„{d.player.nickname}“</p>}
        <div className="mt-2 flex flex-wrap items-center gap-2 text-sm">
          {team ? (
            <>
              <Link to={`/team/${team.slug}`} className="inline-flex items-center gap-1.5 font-medium">
                <TeamCrest slug={team.slug} name={team.name} className="size-5" />
                {team.name}
              </Link>
              <Badge tone="accent">{team.division}</Badge>
              {captain && captain !== "player" && <Badge tone={captain === "captain" ? "amethyst" : "neutral"}>{de.roles[captain]}</Badge>}
            </>
          ) : (
            <span className="text-muted">{t.noTeam}</span>
          )}
        </div>
        {!team && d.player.imageUrl && (
          <p className="mt-2 text-xs text-muted">
            {t.photoRemoval} <Link to="/mitmachen">{t.photoRemovalLink}</Link>
          </p>
        )}
      </div>
    </div>
  );
}

function Stats({ d }: { d: PlayerDetail }) {
  const s = d.stats;
  return (
    <dl className="mb-8 grid grid-cols-2 gap-2 sm:grid-cols-4">
      <StatTile label={t.tables} value={s.appearances} />
      <StatTile label={t.games} value={de.inks.record(s.gamesWon, s.gamesLost, s.gamesDrawn)} hint={t.gamesHint} />
      <StatTile label={t.winrate} value={s.gamesPlayed ? percent.format(s.winRate) : "–"} />
      <StatTile label={t.overtime} value={s.overtimeAppearances} />
    </dl>
  );
}

function RecentRow({ r }: { r: RecentTable }) {
  const date = r.scheduledAt ? formatMatchDate(r.scheduledAt) : null;
  const decided = r.gamesWon !== r.gamesLost;
  const won = r.gamesWon > r.gamesLost;
  return (
    <li className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 py-3">
      <div className="min-w-0">
        <div className="flex flex-wrap gap-x-2 text-xs text-muted">
          <Link to={`/match/${r.matchId}`} className="tabular-nums">
            {date ?? de.status.noDate}
          </Link>
          <span>· {de.team.matchday(r.spieltag)}</span>
          <span className={cn(r.isDecider && "font-semibold text-ink-amethyst")}>· {r.isDecider ? t.decider(r.tableNo) : t.table(r.tableNo)}</span>
        </div>
        <div className="mt-1 flex min-w-0 flex-wrap items-center gap-x-1.5 text-sm">
          <span className="text-muted">{t.vs}</span>
          {r.opponentPlayer && r.opponentPlayerSlug ? (
            <Link to={`/player/${r.opponentPlayerSlug}`} className="font-medium">
              {r.opponentPlayer}
            </Link>
          ) : (
            <span className="text-muted italic">{t.noOpponent}</span>
          )}
          <span className="text-muted">·</span>
          <Link to={`/team/${r.opponentSlug}`} className="inline-flex min-w-0 items-center gap-1 text-muted">
            <TeamCrest slug={r.opponentSlug} name={r.opponent} className="size-4" />
            <span className="truncate">{r.opponent}</span>
          </Link>
        </div>
        <InkPair combo={r.ink} className="mt-1" />
      </div>
      <div className="flex items-center gap-2">
        {r.timedDraw && <span className="text-xs text-muted">{de.matchDach.timedDraw}</span>}
        {r.hadOvertime && <Badge tone="amethyst">{de.status.overtime}</Badge>}
        <span className={cn("font-display text-lg font-semibold tabular-nums", decided && !won && !r.timedDraw && "text-muted")}>
          {r.gamesWon}:{r.gamesLost}
          {r.gamesDrawn > 0 && <span className="ml-1 text-xs font-normal text-muted">{t.drawn(r.gamesDrawn)}</span>}
        </span>
      </div>
    </li>
  );
}

const firstRecent = 10;

function Recent({ d }: { d: PlayerDetail }) {
  const [all, setAll] = useState(false);
  const list = all ? d.recent : d.recent.slice(0, firstRecent);
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.recent}</CardTitle>
      </CardHeader>
      <CardBody className="pt-1">
        {d.recent.length === 0 ? (
          <p className="text-sm text-muted">{t.noRecent}</p>
        ) : (
          <ol className="divide-y divide-border">
            {list.map((r) => (
              <RecentRow key={`${r.matchId}-${r.tableNo}`} r={r} />
            ))}
          </ol>
        )}
        {!all && d.recent.length > firstRecent && (
          <Button variant="ghost" size="sm" onClick={() => setAll(true)}>
            {t.more}
          </Button>
        )}
      </CardBody>
    </Card>
  );
}

function Teams({ d }: { d: PlayerDetail }) {
  if (d.teamHistory.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.teams}</CardTitle>
      </CardHeader>
      <CardBody>
        <ul className="space-y-2 text-sm">
          {d.teamHistory.map((h) => (
            <li key={h.season} className="flex items-center gap-2">
              <span className="w-20 shrink-0 text-muted">{h.seasonName}</span>
              <Link to={`/team/${h.team.slug}`} className="inline-flex min-w-0 items-center gap-1.5 font-medium">
                <TeamCrest slug={h.team.slug} name={h.team.name} className="size-5" />
                <span className="truncate">{h.team.name}</span>
              </Link>
              {h.rosterRole !== "player" && <span className="text-xs text-muted">{de.roles[h.rosterRole]}</span>}
            </li>
          ))}
        </ul>
      </CardBody>
    </Card>
  );
}

function Decks({ d }: { d: PlayerDetail }) {
  if (d.playedDecks.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.decks}</CardTitle>
      </CardHeader>
      <CardBody>
        <ul className="space-y-2">
          {d.playedDecks.map((deck) => (
            <li key={deck.deckId}>
              <Link
                to={`/deck/${deck.deckId}`}
                className="flex items-center justify-between gap-3 rounded-lg border border-border px-3 py-2 text-sm text-text no-underline transition-colors duration-150 hover:bg-surface-2/60"
              >
                <span className="min-w-0">
                  <span className="block truncate font-medium">{deck.deckName ?? deck.matchLabel}</span>
                  {deck.deckName && <span className="block truncate text-xs text-muted">{deck.matchLabel}</span>}
                </span>
                <InkPair combo={deck.inks.map((i) => i.toLowerCase()).join("_")} />
              </Link>
            </li>
          ))}
        </ul>
      </CardBody>
    </Card>
  );
}

function PlayerView({ d }: { d: PlayerDetail }) {
  const inks = d.inkPlay.map((i) => ({ combo: i.ink, label: i.label, decks: i.count, wins: i.wins, losses: i.losses, draws: i.draws, winrate: i.winrate }));
  return (
    <>
      <BackLink />
      <Header d={d} />
      <Stats d={d} />
      <div className="grid grid-cols-1 gap-6 md:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <Recent d={d} />
        <div className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle>{de.inks.title}</CardTitle>
            </CardHeader>
            <CardBody>
              <InkStats rows={inks} />
            </CardBody>
          </Card>
          <Teams d={d} />
          <Decks d={d} />
        </div>
      </div>
    </>
  );
}

function PlayerSkeleton() {
  return (
    <div aria-busy className="space-y-4">
      <span className="sr-only">{de.common.loading}</span>
      <div className="flex items-center gap-4">
        <Skeleton className="size-20 rounded-full" />
        <Skeleton className="h-10 w-56" />
      </div>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-16 w-full" />
        ))}
      </div>
      <Skeleton className="h-96 w-full" />
    </div>
  );
}

export default function Player() {
  const { slug } = useParams();
  const query = usePlayer(slug);
  const missing = query.error instanceof ApiError && query.error.status === 404;
  const d = query.data;
  useTitle(missing ? t.notFound : d?.player.name);
  if (missing) {
    return (
      <>
        <BackLink />
        <EmptyState titleAs="h1" title={t.notFound} />
      </>
    );
  }
  if (d) return <PlayerView d={d} />;
  if (query.isError && !query.isFetching) return <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />;
  return <PlayerSkeleton />;
}
