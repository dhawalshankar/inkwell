import { useEffect, type ReactNode } from "react";
import { useParams, useSearchParams } from "react-router";
import { useLinkToken } from "../../api/auth";
import { ApiError } from "../../api/client";
import { useOverlay, type OverlayLore, type OverlayState } from "../../api/overlay";
import { useRoom, type RoomGame, type RoomSide, type RoomTable, type RoomView } from "../../api/room";
import { matchWhere } from "../../features/CasterBriefing";
import { duration, useNextGate } from "../../features/draft/DraftRoom";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { useTitle } from "../../lib/useTitle";
import { DuelDecks, DuelLore, DuelScoreboard } from "./DuelOverlay";
import { caps, LoreCounter, LorePanels, Panel, ScoreHeader, SeatRow, SeatRows } from "./parts";
import { TimerOverlay } from "./TimerOverlay";

const t = de.overlay;

const kinds = ["scoreboard", "decks", "lore", "timer", "timer-zahl"] as const;
type Kind = (typeof kinds)[number];

const isKind = (s: string | undefined): s is Kind => (kinds as readonly string[]).includes(s ?? "");

const positive = (s: string | null) => (/^[1-9]\d*$/.test(s ?? "") ? Number(s) : null);

const isTimer = (s: string | undefined) => s === "timer" || s === "timer-zahl";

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
// ?tisch=<n> limits decks, lore and timer to one table.
export default function Overlay() {
  const { kind } = useParams();
  const secret = useLinkToken();
  const [params] = useSearchParams();
  const only = positive(params.get("tisch"));
  const timerMatch = isTimer(kind) ? positive(params.get("match")) : null;
  const query = useOverlay(timerMatch === null ? secret : "");
  useOverlayPage();
  useTitle(isKind(kind) ? t.title[kind] : undefined);
  if (timerMatch !== null) {
    return (
      <div className="relative min-h-screen w-full overflow-hidden p-12 font-sans text-text">
        <h1 className="sr-only">{t.title.timer}</h1>
        <TimerOverlay matchId={timerMatch} numberOnly={kind === "timer-zahl"} only={only} />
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
            <TimerOverlay matchId={query.data.match.id} numberOnly={kind === "timer-zahl"} only={only} />
          ) : query.data.match.format === "dach2027" ? (
            <LiveDuel kind={kind} state={query.data} match={query.data.match} only={only} />
          ) : (
            <Live kind={kind} state={query.data} match={query.data.match} only={only} />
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

type LiveProps = { kind: Kind; state: OverlayState; match: Match; only: number | null };

function LiveDuel({ kind, state, match, only }: LiveProps) {
  if (kind === "scoreboard") return <DuelScoreboard match={match} view={state.duel} />;
  if (kind === "decks") return <DuelDecks match={match} view={state.duel} only={only} />;
  return <DuelLore match={match} view={state.duel} only={only} lore={state.lore} />;
}

function Live({ kind, state, match, only }: LiveProps) {
  const { query } = useRoom(match.id);
  const view = query.data;
  if (kind === "scoreboard") return <Scoreboard match={match} view={view} />;
  if (kind === "decks") return <Decks match={match} view={view} only={only} />;
  return <Lore match={match} view={view} lore={state.lore} only={only} />;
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
  return (
    <div className="mx-auto flex max-w-[1500px] flex-col items-stretch gap-3">
      <ScoreHeader match={match} score={view?.score} where={matchWhere(match, match.format === "dach2027")} />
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

function Decks({ match, view, only }: { match: Match; view: RoomView | undefined; only: number | null }) {
  const tables = view?.tables ?? [];
  return (
    <SeatRows empty={tables.length === 0}>
      {tables
        .filter((table) => only === null || table.no === only)
        .map((table) => (
          <SeatRow key={table.no} label={tableLabel(table.no)} a={table.a} b={table.b} match={match} />
        ))}
    </SeatRows>
  );
}

function Lore({ match, view, lore, only }: { match: Match; view: RoomView | undefined; lore: OverlayLore[]; only: number | null }) {
  const seat = (no: number, side: RoomSide) => view?.tables.find((x) => x.no === no)?.[side].player?.name ?? (side === "a" ? match.teamA.name : match.teamB.name);
  return (
    <LorePanels
      rows={lore.filter((row) => only === null || row.table === only)}
      label={tableLabel}
      counters={(row) => (
        <>
          <LoreCounter who={seat(row.table, "a")} value={row.a} align="left" />
          <LoreCounter who={seat(row.table, "b")} value={row.b} align="right" />
        </>
      )}
    />
  );
}
