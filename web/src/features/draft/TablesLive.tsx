import { Flag, Send, Trophy, Undo2 } from "lucide-react";
import { useId, useState } from "react";
import { useEndTable, useFinish, useReportGame, useVoidGame, type GameWinner, type RoomGame, type RoomSide, type RoomTable, type RoomView } from "../../api/room";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { Badge, Button, FormError } from "../../ui";
import { ConfirmDialog } from "../admin/ConfirmDialog";
import { DialogSwitch, useDialog } from "../admin/useDialog";
import { onSubmit } from "../AuthCard";
import { InkPair } from "../InkPair";
import { can, RoomPanel, sides } from "./parts";

const t = de.room.tables;

type Dialogs = { void: { table: number; game: number; label: string; gameLabel: string }; end: { table: number; label: string }; finish: void; award: RoomSide };

const tableLabel = (no: number) => (no > 3 ? t.decider(no) : t.table(no));

const playerName = (view: RoomView, table: RoomTable, side: RoomSide) => table[side].player?.name ?? view.teams[side].name;

function nextGame(table: RoomTable) {
  if (table.done) return null;
  const max = table.no > 3 ? 1 : 2;
  return table.games.length < max ? table.games.length + 1 : null;
}

export function TablesLive({ view }: { view: RoomView }) {
  const dialog = useDialog<Dialogs>();
  return (
    <RoomPanel
      title={t.title}
      strong={view.phase === "playing"}
      aside={
        <span aria-label={t.score} className="font-display text-2xl font-semibold tabular-nums">
          {view.score.a}:{view.score.b}
        </span>
      }
    >
      <ol className="flex flex-col gap-3">
        {view.tables.map((table) => (
          <TableCard
            key={table.no}
            view={view}
            table={table}
            onVoid={(game) => dialog.open("void", { table: table.no, game, label: tableLabel(table.no), gameLabel: t.game(game) })}
            onEnd={() => dialog.open("end", { table: table.no, label: tableLabel(table.no) })}
          />
        ))}
      </ol>
      {(can(view, "finish") || can(view, "award")) && (
        <div className="flex flex-wrap justify-end gap-2">
          {can(view, "award") &&
            sides.map((side) => (
              <Button key={side} variant="secondary" onClick={() => dialog.open("award", side)}>
                <Trophy />
                {t.award(view.teams[side].name)}
              </Button>
            ))}
          {can(view, "finish") && (
            <Button onClick={() => dialog.open("finish")}>
              <Flag />
              {t.finish}
            </Button>
          )}
        </div>
      )}
      <DialogSwitch
        dialog={dialog}
        views={{
          void: (v) => <VoidDialog matchId={view.matchId} {...v} onDone={dialog.close} />,
          end: (v) => <EndDialog matchId={view.matchId} {...v} onDone={dialog.close} />,
          finish: () => <FinishDialog view={view} onDone={dialog.close} />,
          award: (side) => <AwardDialog view={view} side={side} onDone={dialog.close} />,
        }}
      />
    </RoomPanel>
  );
}

function Side({ view, table, side }: { view: RoomView; table: RoomTable; side: RoomSide }) {
  const right = side === "b";
  const s = table[side];
  return (
    <div className={cn("flex min-w-0 flex-col gap-1", right ? "items-end text-right" : "items-start")}>
      <span className={cn("max-w-full font-medium break-words", !s.player && "text-muted italic")}>{s.player?.name ?? t.noPlayer}</span>
      <span className="max-w-full truncate text-xs text-muted">{view.teams[side].name}</span>
      {s.ink && <InkPair combo={s.ink} reverse={right} />}
    </div>
  );
}

function GameRow({ view, table, game, voidable, onVoid }: { view: RoomView; table: RoomTable; game: RoomGame; voidable: boolean; onVoid: () => void }) {
  const result = game.winner === "draw" ? t.draw : t.wonBy(playerName(view, table, game.winner));
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
      <span className="label-caps text-muted">{t.game(game.no)}</span>
      <span className="text-muted">{t.onPlay(playerName(view, table, game.onPlay))}</span>
      <Badge tone={game.winner === "draw" ? "draw" : "win"}>{result}</Badge>
      {game.overtime && <Badge tone="overtime">{t.overtime}</Badge>}
      {game.awarded && <Badge tone="neutral">{t.awarded}</Badge>}
      {voidable && (
        <Button variant="ghost" size="sm" className="ml-auto" aria-label={t.voidFor(tableLabel(table.no), t.game(game.no))} onClick={onVoid}>
          <Undo2 />
          {t.void}
        </Button>
      )}
    </li>
  );
}

function TableCard({ view, table, onVoid, onEnd }: { view: RoomView; table: RoomTable; onVoid: (game: number) => void; onEnd: () => void }) {
  const label = tableLabel(table.no);
  const next = can(view, "game") ? nextGame(table) : null;
  const running = view.phase === "playing" && !table.done;
  return (
    <li>
      <div role="group" aria-label={label} className={cn("flex flex-col gap-3 bg-surface px-4 py-4 sm:px-5", running ? "frame-strong" : "frame")}>
        <div className="flex items-center justify-between gap-2">
          <span className={cn("label-caps", table.no > 3 ? "text-ink-amethyst" : "text-muted")}>{label}</span>
          <Badge tone={table.done ? "success" : "neutral"}>{table.done ? t.done : de.match.playing}</Badge>
        </div>
        <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)] gap-3">
          <Side view={view} table={table} side="a" />
          <Side view={view} table={table} side="b" />
        </div>
        {table.games.length > 0 && (
          <ul className="flex flex-col gap-2">
            {table.games.map((g) => (
              <GameRow key={g.no} view={view} table={table} game={g} voidable={can(view, "void") && g.voidable} onVoid={() => onVoid(g.no)} />
            ))}
          </ul>
        )}
        {next !== null && <ReportForm view={view} table={table} game={next} />}
        {can(view, "table_end") && table.canEnd && (
          <div className="flex justify-end">
            <Button variant="secondary" size="sm" onClick={onEnd}>
              {t.end}
            </Button>
          </div>
        )}
      </div>
    </li>
  );
}

function ReportForm({ view, table, game }: { view: RoomView; table: RoomTable; game: number }) {
  const report = useReportGame(view.matchId);
  const [winner, setWinner] = useState<GameWinner | null>(null);
  const [overtime, setOvertime] = useState(false);
  const name = useId();
  const onPlay = table.nextOnPlay;
  const options: { value: GameWinner; label: string }[] = [
    { value: "a", label: playerName(view, table, "a") },
    { value: "draw", label: t.draw },
    { value: "b", label: playerName(view, table, "b") },
  ];
  const submit = () => {
    if (!winner) return;
    report.mutate(
      { table: table.no, game, winner, overtime },
      {
        onSuccess: () => {
          setWinner(null);
          setOvertime(false);
        },
      },
    );
  };
  return (
    <form onSubmit={onSubmit(submit)}>
      <fieldset className="flex flex-col gap-3 rounded-xl border border-border bg-surface-2 p-3">
        <legend className="px-1 text-sm font-medium">{t.report(game)}</legend>
        {onPlay && <p className="text-sm text-muted">{t.onPlay(playerName(view, table, onPlay))}</p>}
        <div className="grid grid-cols-3 gap-1 rounded-full border border-border bg-surface p-1">
          {options.map((o) => (
            <label
              key={o.value}
              className={cn(
                "flex min-h-11 min-w-0 cursor-pointer items-center justify-center rounded-full px-2 text-center text-sm break-words has-focus-visible:ring-4 has-focus-visible:ring-accent/30 md:min-h-9",
                winner === o.value ? "bg-accent font-semibold text-accent-fg" : "hover:bg-surface-2",
              )}
            >
              <input
                type="radio"
                name={name}
                value={o.value}
                checked={winner === o.value}
                onChange={() => {
                  setWinner(o.value);
                  if (o.value === "draw") setOvertime(true);
                }}
                className="sr-only"
              />
              {o.label}
            </label>
          ))}
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <label className="flex min-h-11 items-center gap-2 text-sm md:min-h-0">
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              checked={overtime}
              disabled={winner === "draw"}
              onChange={(e) => setOvertime(e.target.checked)}
            />
            {t.overtime}
          </label>
          <Button type="submit" size="sm" disabled={!winner || report.isPending} aria-busy={report.isPending || undefined}>
            <Send />
            {t.send}
          </Button>
        </div>
        <FormError>{report.error?.message}</FormError>
      </fieldset>
    </form>
  );
}

function VoidDialog({ matchId, table, game, label, gameLabel, onDone }: { matchId: number; table: number; game: number; label: string; gameLabel: string; onDone: () => void }) {
  const voidGame = useVoidGame(matchId);
  return (
    <ConfirmDialog
      title={t.voidTitle(label, gameLabel)}
      description={t.voidHint}
      action={t.void}
      pending={voidGame.isPending}
      error={voidGame.error?.message}
      onConfirm={() => voidGame.mutate({ table, game }, { onSuccess: onDone })}
    />
  );
}

function EndDialog({ matchId, table, label, onDone }: { matchId: number; table: number; label: string; onDone: () => void }) {
  const end = useEndTable(matchId);
  return (
    <ConfirmDialog
      title={t.endTitle(label)}
      description={t.endHint}
      action={t.end}
      tone="primary"
      pending={end.isPending}
      error={end.error?.message}
      onConfirm={() => end.mutate(table, { onSuccess: onDone })}
    />
  );
}

function FinishDialog({ view, onDone }: { view: RoomView; onDone: () => void }) {
  const finish = useFinish(view.matchId);
  return (
    <ConfirmDialog
      title={t.finishTitle}
      description={t.finishHint(view.score.a, view.score.b)}
      action={t.finish}
      tone="primary"
      pending={finish.isPending}
      error={finish.error?.message}
      onConfirm={() => finish.mutate(undefined, { onSuccess: onDone })}
    />
  );
}

function AwardDialog({ view, side, onDone }: { view: RoomView; side: RoomSide; onDone: () => void }) {
  const finish = useFinish(view.matchId);
  const team = view.teams[side].name;
  return (
    <ConfirmDialog
      title={t.awardTitle(team)}
      description={t.awardHint}
      action={t.award(team)}
      tone="primary"
      pending={finish.isPending}
      error={finish.error?.message}
      onConfirm={() => finish.mutate(side, { onSuccess: onDone })}
    />
  );
}
