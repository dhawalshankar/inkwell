import { ApiError } from "../../api/client";
import { useMatchTimer } from "../../api/timer";
import { useTimerClock } from "../../features/draft/MatchTimer";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";

const t = de.overlay;

const pollMs = 2000;

const tableName = (no: number) => (no > 3 ? de.room.tables.decider(no) : de.room.tables.table(no));

// TimerOverlay is the judge's match timer as an OBS browser source: as a
// panel with its table, or (numberOnly) just the digits on a clear page, to
// set into a streamer's own layout. OBS keeps hidden sources running, so it
// polls in the background too.
export function TimerOverlay({ matchId, numberOnly }: { matchId: number; numberOnly: boolean }) {
  const query = useMatchTimer(matchId, pollMs, true);
  const clock = useTimerClock(query.data, query.dataUpdatedAt);
  if (query.error instanceof ApiError && query.error.status === 404) {
    return <p className="fixed bottom-4 left-4 rounded-lg bg-surface px-3 py-1.5 text-sm text-muted">{t.invalid}</p>;
  }
  if (!query.data || !clock) return null;
  const digits = (
    <span
      role="timer"
      aria-live="off"
      aria-label={clock.overtime ? de.room.timer.overtimeLabel(clock.text) : de.room.timer.leftLabel(clock.text)}
      className={cn("font-display leading-none font-semibold tabular-nums", numberOnly ? "text-[10rem]" : "text-8xl", clock.overtime && "text-danger")}
    >
      {clock.overtime ? "+" : ""}
      {clock.text}
    </span>
  );
  if (numberOnly) return digits;
  return (
    <div className="frame inline-flex flex-col items-center gap-2 bg-surface px-10 py-6 shadow-card">
      <span className="text-base font-semibold tracking-[0.14em] text-accent uppercase">
        {clock.overtime ? de.room.timer.overtime : query.data.table !== null ? tableName(query.data.table) : de.room.timer.title}
      </span>
      {digits}
    </div>
  );
}
