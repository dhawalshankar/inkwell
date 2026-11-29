import { useEffect, type ReactNode } from "react";
import { useParams, useSearchParams } from "react-router";
import { useLinkToken } from "../../api/auth";
import { ApiError } from "../../api/client";
import { useOverlay, type OverlayLore, type OverlayState, type OverlayTeam } from "../../api/overlay";
import { useRoom, type RoomGame, type RoomSide, type RoomTable, type RoomTableSide, type RoomView } from "../../api/room";
import { matchWhere } from "../../features/CasterBriefing";
import { duration, useNextGate } from "../../features/draft/DraftRoom";
import { InkIcon, inkLabel, type Ink } from "../../features/InkPair";
import { TeamCrest } from "../../features/TeamCrest";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { inks } from "../../lib/seed";
import { useTitle } from "../../lib/useTitle";
import { TimerOverlay } from "./TimerOverlay";

const t = de.overlay;

const kinds = ["scoreboard", "decks", "lore", "timer", "timer-zahl"] as const;
type Kind = (typeof kinds)[number];

const isKind = (s: string | undefined): s is Kind => (kinds as readonly string[]).includes(s ?? "");

const isTimer = (s: string | undefined) => s === "timer" || s === "timer-zahl";

const maxLore = 20;

const caps = "font-semibold uppercase tracking-[0.14em]";

const tableLabel = (no: number) => (no > 3 ? de.room.tables.decider(no) : de.room.tables.table(no));

// The tokens resolve their light-dark() pairs at the root, so the dark scheme
// an overlay always uses is pinned there, not on the overlay's own element.
function useOverlayPage() {
  useEffect(() => {
    const root = document.documentElement;
    const theme = root.dataset.theme;
    root.dataset.overlay = "";
    root.dataset.theme = "dark";
    return () => {
      delete root.dataset.overlay;
      if (theme) root.dataset.theme = theme;
      else delete root.dataset.theme;
    };
  }, []);
}

// Overlay is a browser source for OBS at 1920×1080: /overlay/<kind>#<secret>.
// It draws only its panels, on a transparent page without the site around it.
// The timer kinds also take ?match=<id> instead of a secret: the judge's
// timer is public, and the judge hands that link out from the draft room.
export default function Overlay() {
  const { kind } = useParams();
  const secret = useLinkToken();
  const [params] = useSearchParams();
  const timerMatch = isTimer(kind) && /^[1-9]\d*$/.test(params.get("match") ?? "") ? Number(params.get("match")) : null;
  const query = useOverlay(timerMatch === null ? secret : "");
  useOverlayPage();
  useTitle(isKind(kind) ? t.title[kind] : undefined);
  if (timerMatch !== null) {
    return (
      <div className="relative min-h-screen w-full overflow-hidden p-12 font-sans text-text">
        <h1 className="sr-only">{t.title.timer}</h1>
        <TimerOverlay matchId={timerMatch} numberOnly={kind === "timer-zahl"} />
      </div>
    );
  }
  const invalid = !isKind(kind) || secret === "" || (query.error instanceof ApiError && query.error.status === 404);
  return (
    <div className="relative min-h-screen w-full overflow-hidden p-12 font-sans text-text">
      <h1 className="sr-only">{isKind(kind) ? t.title[kind] : t.invalid}</h1>
      {invalid ? (
        <Notice>{t.invalid}</Notice>
      ) : query.data ? (
        query.data.match ? (
          isTimer(kind) ? (
            // Only the timer's own endpoint: no room stream for a few digits.
            <TimerOverlay matchId={query.data.match.id} numberOnly={kind === "timer-zahl"} />
          ) : (
            <Live kind={kind} state={query.data} match={query.data.match} />
          )
        ) : (
          <Notice>{t.noMatch}</Notice>
        )
      ) : null}
    </div>
  );
}

function Notice({ children }: { children: ReactNode }) {
  return <p className="fixed bottom-4 left-4 rounded-lg bg-surface px-3 py-1.5 text-sm text-muted">{children}</p>;
}

type Match = NonNullable<OverlayState["match"]>;

function Live({ kind, state, match }: { kind: Kind; state: OverlayState; match: Match }) {
  const { query } = useRoom(match.id);
  const view = query.data;
  if (kind === "scoreboard") return <Scoreboard match={match} view={view} />;
  if (kind === "decks") return <Decks match={match} view={view} />;
  return <Lore match={match} view={view} lore={state.lore} />;
}

function Panel({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn("frame bg-surface shadow-card", className)}>{children}</div>;
}

function Team({ team, align }: { team: OverlayTeam; align: "left" | "right" }) {
  return (
    <div className={cn("flex min-w-0 items-center gap-5", align === "right" && "flex-row-reverse text-right")}>
      <TeamCrest slug={team.slug} name={team.name} className="size-24" />
      <span className="min-w-0 font-display text-[2.75rem] leading-tight font-semibold break-words">{team.name}</span>
    </div>
  );
}

const wins = (table: RoomTable, side: RoomSide) => table.games.filter((g) => g.winner === side).length;

function GameMark({ game }: { game: RoomGame | undefined }) {
  const half = (side: RoomSide) => (
    <span className={cn("flex-1", game && (game.winner === "draw" ? "bg-draw-soft" : game.winner === side && "bg-win"))} />
  );
  return (
    <span aria-hidden className={cn("flex h-4 w-10 overflow-hidden rounded-full border", game ? "border-border" : "border-dashed border-border")}>
      {half("a")}
      <span className="w-px bg-border" />
      {half("b")}
    </span>
  );
}

function Phase({ view }: { view: RoomView }) {
  const next = useNextGate(view);
  return (
    <p className="flex items-baseline justify-center gap-4 text-2xl">
      <span className="font-semibold">{de.streams.phases[view.phase]}</span>
      {next && (
        <span role="timer" aria-live="off" className="flex items-baseline gap-2">
          <span className="text-muted">{de.room.countdown[next.gate]}</span>
          <span className="font-display text-3xl font-semibold tabular-nums">{duration(next.ms)}</span>
        </span>
      )}
    </p>
  );
}

function Scoreboard({ match, view }: { match: Match; view: RoomView | undefined }) {
  const score = view ? t.score(view.score.a, view.score.b) : undefined;
  return (
    <div className="mx-auto flex max-w-[1500px] flex-col items-stretch gap-3">
      <Panel className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-10 px-10 py-6">
        <Team team={match.teamA} align="left" />
        <div className="flex flex-col items-center gap-1">
          <span aria-hidden={score !== undefined} className="font-display text-8xl leading-none font-semibold tabular-nums">
            {view ? `${view.score.a}:${view.score.b}` : "–"}
          </span>
          {score && <span className="sr-only">{score}</span>}
          <span className={cn(caps, "text-base text-accent")}>{matchWhere(match)}</span>
        </div>
        <Team team={match.teamB} align="right" />
      </Panel>
      {view && (
        <Panel className="flex flex-wrap items-center justify-center gap-x-12 gap-y-3 px-8 py-4">
          <Phase view={view} />
          {view.tables.length > 0 && (
            <ul className="flex flex-wrap items-center gap-8">
              {view.tables.map((table) => {
                const games = Math.max(table.no > 3 ? 1 : 2, table.games.length);
                return (
                  <li key={table.no} className="flex items-center gap-3">
                    <span className="sr-only">{t.gameMarks(tableLabel(table.no), wins(table, "a"), wins(table, "b"))}</span>
                    <span aria-hidden className={cn(caps, "text-sm text-muted")}>
                      {tableLabel(table.no)}
                    </span>
                    <span className="flex gap-1.5">
                      {Array.from({ length: games }, (_, i) => (
                        <GameMark key={i} game={table.games[i]} />
                      ))}
                    </span>
                  </li>
                );
              })}
            </ul>
          )}
        </Panel>
      )}
    </div>
  );
}

function isInk(s: string): s is Ink {
  return (inks as readonly string[]).includes(s);
}

function comboOf(side: RoomTableSide) {
  return side.ink ?? side.inks?.map((ink) => ink.toLowerCase()).join("_") ?? null;
}

function Gems({ combo, align }: { combo: string | null; align: "left" | "right" }) {
  const list = (combo ?? "").split("_").filter(isInk);
  if (list.length === 0) return <span className="text-xl text-muted italic">{t.inksLater}</span>;
  return (
    <span className={cn("flex items-center gap-3", align === "right" && "flex-row-reverse")}>
      <span className="inline-flex shrink-0 [--gem-gap:var(--surface)]">
        {list.map((ink, i) => (
          <InkIcon key={ink} ink={ink} outlined={i > 0} className={cn("size-12", i > 0 && "-ml-6")} />
        ))}
      </span>
      <span className="text-xl">{inkLabel(combo)}</span>
    </span>
  );
}

function Seat({ side, fallback, align }: { side: RoomTableSide; fallback: string; align: "left" | "right" }) {
  return (
    <div className={cn("flex min-w-0 flex-col gap-2", align === "right" ? "items-end text-right" : "items-start")}>
      <span className="max-w-full text-3xl font-semibold break-words">{side.player?.name ?? fallback}</span>
      <Gems combo={comboOf(side)} align={align} />
    </div>
  );
}

function Decks({ match, view }: { match: Match; view: RoomView | undefined }) {
  const tables = view?.tables ?? [];
  if (tables.length === 0) {
    return (
      <div className="absolute inset-x-12 bottom-12 flex justify-center">
        <Panel className="px-8 py-4 text-2xl text-muted">{t.seatedLater}</Panel>
      </div>
    );
  }
  return (
    <div className="absolute inset-x-12 bottom-12 flex flex-col gap-3">
      {tables.map((table) => (
        <Panel key={table.no} className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-8 px-8 py-4">
          <Seat side={table.a} fallback={match.teamA.name} align="left" />
          <span className={cn(caps, "text-base text-accent")}>{tableLabel(table.no)}</span>
          <Seat side={table.b} fallback={match.teamB.name} align="right" />
        </Panel>
      ))}
    </div>
  );
}

function LoreCounter({ who, value, align }: { who: string; value: number; align: "left" | "right" }) {
  const shown = Math.max(0, Math.min(maxLore, value));
  return (
    <div role="group" aria-label={t.lore(who, shown)} className={cn("flex min-w-0 flex-col gap-2", align === "right" && "items-end text-right")}>
      <span className="max-w-full truncate text-2xl font-semibold">{who}</span>
      <span className="font-display text-7xl leading-none font-semibold tabular-nums">{shown}</span>
      <div aria-hidden className={cn("flex h-3 w-full overflow-hidden rounded-full bg-surface-2", align === "right" && "justify-end")}>
        <span className="h-full rounded-full bg-accent transition-[width] duration-200" style={{ width: `${(shown / maxLore) * 100}%` }} />
      </div>
    </div>
  );
}

function Lore({ match, view, lore }: { match: Match; view: RoomView | undefined; lore: OverlayLore[] }) {
  const rows = [...lore].sort((x, y) => x.table - y.table);
  const seat = (no: number, side: RoomSide) => view?.tables.find((x) => x.no === no)?.[side].player?.name ?? (side === "a" ? match.teamA.name : match.teamB.name);
  if (rows.length === 0) return null;
  return (
    <div className="absolute inset-x-12 bottom-12 flex flex-wrap justify-center gap-4">
      {rows.map((row) => (
        <Panel key={row.table} className="flex w-[560px] flex-col gap-3 px-6 py-4">
          <span className={cn(caps, "text-sm text-accent")}>{tableLabel(row.table)}</span>
          <div className="grid grid-cols-2 gap-8">
            <LoreCounter who={seat(row.table, "a")} value={row.a} align="left" />
            <LoreCounter who={seat(row.table, "b")} value={row.b} align="right" />
          </div>
        </Panel>
      ))}
    </div>
  );
}
