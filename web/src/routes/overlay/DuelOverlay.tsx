import type { DuelGame, DuelPhase, DuelSide, DuelTable, DuelView } from "../../api/duel";
import type { OverlayLore, OverlayState } from "../../api/overlay";
import { matchWhere } from "../../features/CasterBriefing";
import { duration } from "../../features/draft/DraftRoom";
import { useServerNow } from "../../features/duel/parts";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { caps, LoreCounter, LorePanels, Panel, ScoreHeader, SeatRow, SeatRows } from "./parts";

const t = de.overlay;

export const duelTableLabel = de.duel.tables.table;

type Match = NonNullable<OverlayState["match"]>;

type Props = { match: Match; view: DuelView | undefined; only: number | null };

const beforePlay: DuelPhase[] = ["lineup", "locked", "revealed", "check_in", "roll", "seating"];

// The latest round with a running table, so that a corrected earlier game
// doesn't bring its round back; else the first with an open table.
function currentRound(tables: DuelTable[]) {
  const open = tables.filter((x) => !x.done);
  return (open.filter((x) => x.startedAt !== null).at(-1) ?? open[0])?.round;
}

// While the duel is played, the tables of its current round; otherwise all.
function shownTables(view: DuelView | undefined, only: number | null): DuelTable[] {
  const tables = view?.tables ?? [];
  if (only !== null) return tables.filter((x) => x.no === only);
  if (view?.phase !== "playing" && view?.phase !== "decider") return tables;
  const round = currentRound(tables);
  return round === undefined ? tables : tables.filter((x) => x.round === round);
}

function phaseLabel(view: DuelView) {
  if (view.phase !== "playing") return t.duelPhases[view.phase];
  return t.round(currentRound(view.tables) ?? 1);
}

const notStarted = (view: DuelView) => beforePlay.includes(view.phase) || (view.phase === "playing" && view.tables.every((x) => x.startedAt === null));

function StartCountdown({ view }: { view: DuelView }) {
  const now = useServerNow(view.serverNow);
  const start = view.gates.start ? Date.parse(view.gates.start) : NaN;
  if (view.opened || !(start > now)) return null;
  return (
    <span role="timer" aria-live="off" className="flex items-baseline gap-2">
      <span className="text-muted">{de.duel.countdown.start}</span>
      <span className="font-display text-3xl font-semibold tabular-nums">{duration(start - now)}</span>
    </span>
  );
}

function GameMark({ game }: { game: DuelGame | undefined }) {
  const half = (side: DuelSide) => <span className={cn("flex-1", game?.winner === side && "bg-win")} />;
  return (
    <span className={cn("flex h-4 w-10 overflow-hidden rounded-full border border-border", !game && "border-dashed")}>
      {half("a")}
      <span className="w-px bg-border" />
      {half("b")}
    </span>
  );
}

function TableMarks({ table }: { table: DuelTable }) {
  const slots = table.done ? table.games.length : table.no > 4 ? 1 : 3;
  return (
    <li className="flex items-center gap-3">
      <span className="sr-only">{t.gameMarks(duelTableLabel(table.no), table.score.a, table.score.b)}</span>
      <span aria-hidden className={cn(caps, "text-sm text-muted")}>
        {duelTableLabel(table.no)}
      </span>
      <span aria-hidden className="flex gap-1.5">
        {Array.from({ length: slots }, (_, i) => (
          <GameMark key={i} game={table.games[i]} />
        ))}
      </span>
      {table.conceded ? <span className="text-sm text-muted">{t.conceded}</span> : table.outcome === "draw" && <span className="text-sm text-muted">{t.drawn}</span>}
    </li>
  );
}

function outcome(view: DuelView) {
  const r = view.result;
  if (!r || view.phase !== "published") return null;
  if (r.noShow) return de.duel.result.noShow(view.teams[r.noShow].name);
  return r.winner ? de.duel.result.winner(view.teams[r.winner].name) : r.rulingNeeded ? null : de.duel.result.draw;
}

function scoreOf(view: DuelView | undefined) {
  const r = view?.result;
  if (!r) return undefined;
  if (!r.noShow) return { a: r.matchesA, b: r.matchesB };
  // Reopened, a no-show is no result yet.
  if (view.phase !== "published") return undefined;
  return { a: r.noShow === "a" ? 0 : 4, b: r.noShow === "b" ? 0 : 4 };
}

export function DuelScoreboard({ match, view }: Omit<Props, "only">) {
  const r = view?.result;
  const result = view && outcome(view);
  return (
    <div className="mx-auto flex max-w-[1500px] flex-col items-stretch gap-3">
      <ScoreHeader match={match} score={scoreOf(view)} where={matchWhere(match, true)} />
      {view && (
        <Panel className="flex flex-wrap items-center justify-center gap-x-12 gap-y-3 px-8 py-4">
          <p className="flex items-baseline justify-center gap-4 text-2xl">
            <span className="font-semibold">{phaseLabel(view)}</span>
            {notStarted(view) && <StartCountdown view={view} />}
            {result && <span>{result}</span>}
            {r && !r.noShow && r.gamesA + r.gamesB > 0 && <span className="text-muted tabular-nums">{t.games(r.gamesA, r.gamesB)}</span>}
          </p>
          {!r?.noShow && !beforePlay.includes(view.phase) && view.tables.length > 0 && (
            <ul className="flex flex-wrap items-center justify-center gap-x-8 gap-y-3">
              {view.tables.map((table) => (
                <TableMarks key={table.no} table={table} />
              ))}
            </ul>
          )}
        </Panel>
      )}
    </div>
  );
}

export function DuelDecks({ match, view, only }: Props) {
  return (
    <SeatRows empty={!view?.tables.some((x) => x.a.player || x.b.player)}>
      {shownTables(view, only).map((table) => (
        <SeatRow key={table.no} label={duelTableLabel(table.no)} a={table.a} b={table.b} match={match} />
      ))}
    </SeatRows>
  );
}

export function DuelLore({ match, view, only, lore }: Props & { lore: OverlayLore[] }) {
  const shown = shownTables(view, only);
  return (
    <LorePanels
      rows={lore.filter((row) => shown.some((x) => x.no === row.table))}
      label={duelTableLabel}
      counters={(row) => {
        const table = shown.find((x) => x.no === row.table);
        return (
          <>
            <LoreCounter who={table?.a.player?.name ?? match.teamA.name} value={row.a} align="left" />
            <LoreCounter who={table?.b.player?.name ?? match.teamB.name} value={row.b} align="right" />
          </>
        );
      }}
    />
  );
}
