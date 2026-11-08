import { Dices } from "lucide-react";
import { useRoll, type RoomSide, type RoomView } from "../../api/room";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { Button, FormError } from "../../ui";
import { actingSides, can, RoomPanel, sides } from "./parts";

const t = de.room.roll;

function needsRoll(view: RoomView, side: RoomSide) {
  if (view.roll.winner) return false;
  const last = view.roll.rounds.at(-1);
  if (!last || last[side] === undefined) return true;
  return last.a !== undefined && last.b !== undefined && last.a === last.b;
}

export function RollPanel({ view }: { view: RoomView }) {
  const roll = useRoll(view.matchId);
  const { rounds, winner } = view.roll;
  const rollers = can(view, "roll") ? actingSides(view).filter((s) => needsRoll(view, s)) : [];
  return (
    <RoomPanel title={t.title} strong={view.phase === "roll"}>
      {rounds.length > 0 && (
        <ol className="flex flex-col gap-3">
          {rounds.map((r, i) => {
            const tie = r.a !== undefined && r.a === r.b;
            return (
              <li key={i} className="flex flex-col gap-2">
                <span className="label-caps text-muted">{t.round(i + 1)}</span>
                <div className="grid grid-cols-2 gap-3">
                  {sides.map((side) => {
                    const value = r[side];
                    const won = winner === side && i === rounds.length - 1;
                    return (
                      <div key={side} className={cn("flex min-w-0 flex-col items-center gap-1 rounded-xl border bg-surface-2 p-3 text-center", won ? "border-accent" : "border-border")}>
                        <span className="max-w-full text-sm break-words">{view.teams[side].name}</span>
                        {value === undefined ? (
                          <span className="text-sm text-muted">{t.waiting}</span>
                        ) : (
                          <span className="font-display text-3xl leading-none font-semibold tabular-nums">{value}</span>
                        )}
                      </div>
                    );
                  })}
                </div>
                {tie && <p className="text-sm">{t.tie}</p>}
              </li>
            );
          })}
        </ol>
      )}
      {winner && <p className="font-medium">{t.winner(view.teams[winner].name)}</p>}
      {rollers.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {rollers.map((side) => (
            <Button
              key={side}
              disabled={roll.isPending}
              aria-busy={roll.isPending || undefined}
              onClick={() => roll.mutate(view.viewer.side ? undefined : side)}
            >
              <Dices />
              {view.viewer.side ? t.roll : t.rollFor(view.teams[side].name)}
            </Button>
          ))}
        </div>
      )}
      <FormError>{roll.error?.message}</FormError>
    </RoomPanel>
  );
}
