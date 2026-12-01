import { useQueryClient } from "@tanstack/react-query";
import { RotateCcw } from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from "react";
import { isWaitingSpectator, useResetRoom, useRoom, type RoomConnection, type RoomPhase, type RoomView } from "../../api/room";
import { de } from "../../i18n/de";
import { Badge, Button } from "../../ui";
import { ConfirmDialog } from "../admin/ConfirmDialog";
import { DialogSwitch, useDialog } from "../admin/useDialog";
import { DeckCheck } from "./DeckCheck";
import { JudgeWarnings } from "./JudgeWarnings";
import { MatchTimer } from "./MatchTimer";
import { can } from "./parts";
import { RollPanel } from "./RollPanel";
import { RoomChat } from "./RoomChat";
import { RoomLinks } from "./RoomLinks";
import { Seeding } from "./Seeding";
import { StepIndicator } from "./StepIndicator";
import { TablesLive } from "./TablesLive";

const t = de.room;

type Gate = keyof RoomView["gates"];

const upcomingGates: Partial<Record<RoomPhase, Gate[]>> = {
  waiting: ["lists", "prep", "seeding", "start"],
  check: ["prep", "seeding", "start"],
  preparation: ["seeding", "start"],
  roll: ["start"],
  pick_start: ["start"],
  pick_counter: ["start"],
};

export function duration(ms: number) {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const days = Math.floor(total / 86_400);
  const h = Math.floor((total % 86_400) / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  const clock = h > 0 || days > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`;
  return days > 0 ? `${t.days(days)} ${clock}` : clock;
}

// The server decides the phase; the client clock only counts down, shifted by
// how far it is off the server's.
export function useNextGate(view: RoomView) {
  const offset = useMemo(() => Date.parse(view.serverNow) - Date.now(), [view.serverNow]);
  const [now, setNow] = useState(() => Date.now() + offset);
  useEffect(() => {
    setNow(Date.now() + offset);
    const timer = setInterval(() => setNow(Date.now() + offset), 1000);
    return () => clearInterval(timer);
  }, [offset]);
  const gates = (upcomingGates[view.phase] ?? []).filter((g) => !view.opened || g === "start");
  const next = gates.map((g) => ({ gate: g, at: view.gates[g] ? Date.parse(view.gates[g]!) : NaN })).find((g) => g.at > now);
  return next ? { gate: next.gate, ms: next.at - now } : null;
}

function Countdown({ view }: { view: RoomView }) {
  const next = useNextGate(view);
  if (!next) return null;
  return (
    <p role="timer" aria-live="off" className="flex items-baseline gap-2 text-sm">
      <span className="text-muted">{t.countdown[next.gate]}</span>
      <span className="font-display text-xl font-semibold tabular-nums">{duration(next.ms)}</span>
    </p>
  );
}

export function DraftRoom({ matchId, fallback = null }: { matchId: number; fallback?: ReactNode }) {
  const { query, connection } = useRoom(matchId);
  const view = query.data;
  if (!view || isWaitingSpectator(view)) return <>{fallback}</>;
  return <Room view={view} connection={connection} />;
}

const deckPhases: RoomPhase[] = ["waiting", "check", "preparation"];
const rollPhases: RoomPhase[] = ["roll", "pick_start", "pick_counter"];
const pickPhases: RoomPhase[] = ["pick_start", "pick_counter", "decider_pick"];

type Dialogs = { reset: void };

function Room({ view, connection }: { view: RoomView; connection: RoomConnection }) {
  const titleId = useId();
  const client = useQueryClient();
  const dialog = useDialog<Dialogs>();
  const score = `${view.score.a}:${view.score.b}:${view.phase}`;
  const lastScore = useRef(score);
  useEffect(() => {
    if (lastScore.current === score) return;
    lastScore.current = score;
    void client.invalidateQueries({ queryKey: ["match", view.matchId] });
  }, [client, score, view.matchId]);
  const official = view.viewer.role === "judge" || view.viewer.role === "admin";
  const showDecks = deckPhases.includes(view.phase) || (official && view.phase === "roll" && view.roll.rounds.length === 0);
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <h2 id={titleId} className="flex flex-wrap items-center gap-2 text-2xl">
            {t.title}
            {view.viewer.role !== "spectator" && (
              <Badge tone={official ? "amethyst" : "accent"}>
                {t.roles[view.viewer.role]}
                {view.viewer.side && ` · ${view.teams[view.viewer.side].name}`}
              </Badge>
            )}
          </h2>
          <p className="text-sm text-muted">{t.phases[view.phase]}</p>
        </div>
        <Countdown view={view} />
      </header>
      {connection === "reconnecting" && (
        <p role="status" className="rounded-xl border border-warning bg-surface-2 px-3 py-2 text-sm">
          {t.reconnecting}
        </p>
      )}
      <StepIndicator phase={view.phase} />
      {view.stopped && (
        <p role="note" className="rounded-xl border border-warning bg-surface-2 px-3 py-2 text-sm font-medium">
          {t.stopped}
        </p>
      )}
      {(view.opened || view.override) && (
        <p className="rounded-xl border border-border bg-surface-2 px-3 py-2 text-sm">
          {view.override ? t.override : t.opened}
        </p>
      )}
      {showDecks && <DeckCheck view={view} />}
      {rollPhases.includes(view.phase) && <RollPanel view={view} />}
      {pickPhases.includes(view.phase) && view.picks.round && <Seeding view={view} picks={view.picks} round={view.picks.round} />}
      <MatchTimer view={view} />
      {view.tables.length > 0 && <TablesLive view={view} />}
      {(can(view, "chat") || can(view, "warn")) && (
        <div className="grid items-start gap-6 lg:grid-cols-2">
          {can(view, "chat") && <RoomChat view={view} />}
          {can(view, "warn") && <JudgeWarnings view={view} />}
        </div>
      )}
      {official && <RoomLinks view={view} />}
      {can(view, "reset") && (
        <div className="flex justify-end">
          <Button variant="ghost" size="sm" onClick={() => dialog.open("reset")}>
            <RotateCcw />
            {t.reset}
          </Button>
        </div>
      )}
      <DialogSwitch dialog={dialog} views={{ reset: () => <ResetDialog matchId={view.matchId} onDone={dialog.close} /> }} />
    </section>
  );
}

function ResetDialog({ matchId, onDone }: { matchId: number; onDone: () => void }) {
  const reset = useResetRoom(matchId);
  return (
    <ConfirmDialog
      title={t.resetTitle}
      description={t.resetHint}
      action={t.reset}
      pending={reset.isPending}
      error={reset.error?.message}
      onConfirm={() => reset.mutate(undefined, { onSuccess: onDone })}
    />
  );
}
