import { Pause, Play, RotateCcw } from "lucide-react";
import { useState } from "react";
import { useMatchTimer, useTimerCommand, type MatchTimer as Timer, type TimerAction } from "../../api/timer";
import type { RoomView } from "../../api/room";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { useNow } from "../../lib/countdown";
import { Badge, Button, Select, useToast } from "../../ui";
import { RoomPanel } from "./parts";

const t = de.room.timer;

const roomPollMs = 5000;

const pad = (n: number) => String(n).padStart(2, "0");

// timerClock is what the timer reads receivedAt + … later: the time left, or
// in overtime the time over, counted up.
export function timerClock(timer: Pick<Timer, "elapsedMs" | "running" | "durationMs">, receivedAt: number, now: number) {
  const elapsed = timer.elapsedMs + (timer.running ? Math.max(0, now - receivedAt) : 0);
  const overtime = elapsed >= timer.durationMs;
  const seconds = overtime ? Math.floor((elapsed - timer.durationMs) / 1000) : Math.ceil((timer.durationMs - elapsed) / 1000);
  return { overtime, text: `${pad(Math.floor(seconds / 60))}:${pad(seconds % 60)}` };
}

// useTimerClock ticks a timer every second between the server's answers.
export function useTimerClock(timer: Timer | undefined, receivedAt: number) {
  const now = useNow(timer?.running === true);
  return timer ? timerClock(timer, receivedAt, Math.max(now, receivedAt)) : null;
}

const tableName = (no: number) => (no > 3 ? de.room.tables.decider(no) : de.room.tables.table(no));

const whole = "match";

// MatchTimer is the round timer in the draft room: everyone sees it once it
// was started, the judge and admins also run it. After 40 minutes it goes on
// as overtime by itself; it ends with the match.
export function MatchTimer({ view }: { view: RoomView }) {
  const official = view.viewer.role === "judge" || view.viewer.role === "admin";
  const query = useMatchTimer(view.matchId, roomPollMs);
  const command = useTimerCommand(view.matchId);
  const toast = useToast();
  const [table, setTable] = useState(whole);
  const timer = query.data;
  const clock = useTimerClock(timer, query.dataUpdatedAt);
  const used = timer !== undefined && (timer.running || timer.elapsedMs > 0);
  // The server stops it with the match; a finished match shows none.
  if (view.phase === "finished" || (!official && !used)) return null;
  const run = (action: TimerAction) =>
    command.mutate({ action, ...(action === "start" && table !== whole ? { table: Number(table) } : {}) }, { onError: (err) => toast({ title: err.message, tone: "danger" }) });
  const open = view.tables.filter((x) => !x.done);
  const tables = (open.length > 0 ? open : view.tables).map((x) => ({ value: String(x.no), label: tableName(x.no) }));
  return (
    <RoomPanel
      title={t.title}
      aside={timer && timer.table !== null ? <span className="text-sm text-muted">{tableName(timer.table)}</span> : undefined}
    >
      <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
        <p role="timer" aria-live="off" aria-label={clock ? (clock.overtime ? t.overtimeLabel(clock.text) : t.leftLabel(clock.text)) : t.title} className="flex items-baseline gap-3">
          <span className={cn("font-display text-5xl leading-none font-semibold tabular-nums", clock?.overtime && "text-danger")}>
            {clock ? `${clock.overtime ? "+" : ""}${clock.text}` : "40:00"}
          </span>
          {clock?.overtime && <Badge tone="danger">{t.overtime}</Badge>}
          {timer && !timer.running && used && <Badge>{t.paused}</Badge>}
        </p>
        {official && (
          <div className="flex flex-wrap items-end gap-2">
            {tables.length > 0 && (
              <Select label={t.table} value={table} onValueChange={setTable} className="w-40" options={[{ value: whole, label: t.wholeMatch }, ...tables]} />
            )}
            <Button size="sm" disabled={command.isPending} onClick={() => run("start")}>
              <Play />
              {used ? t.restart : t.start}
            </Button>
            {timer?.running ? (
              <Button size="sm" variant="secondary" disabled={command.isPending} onClick={() => run("pause")}>
                <Pause />
                {t.pause}
              </Button>
            ) : (
              used && (
                <Button size="sm" variant="secondary" disabled={command.isPending} onClick={() => run("resume")}>
                  <Play />
                  {t.resume}
                </Button>
              )
            )}
            {used && (
              <Button size="sm" variant="ghost" disabled={command.isPending} onClick={() => run("reset")}>
                <RotateCcw />
                {t.reset}
              </Button>
            )}
          </div>
        )}
      </div>
      {official && <p className="text-xs text-muted">{t.hint}</p>}
    </RoomPanel>
  );
}
