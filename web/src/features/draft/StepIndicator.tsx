import { Check } from "lucide-react";
import type { RoomPhase } from "../../api/room";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";

const t = de.room.steps;

const steps: { label: string; phases: RoomPhase[] }[] = [
  { label: t.check, phases: ["check"] },
  { label: t.preparation, phases: ["preparation"] },
  { label: t.roll, phases: ["roll"] },
  { label: t.seeding, phases: ["pick_start", "pick_counter"] },
  { label: t.playing, phases: ["playing", "decider_pick"] },
  { label: t.review, phases: ["review"] },
];

function currentStep(phase: RoomPhase) {
  if (phase === "waiting") return -1;
  if (phase === "finished") return steps.length;
  return steps.findIndex((s) => s.phases.includes(phase));
}

export function StepIndicator({ phase }: { phase: RoomPhase }) {
  return <Steps labels={steps.map((s) => s.label)} current={currentStep(phase)} />;
}

// Steps is the progress row of a room: current is the index of the active
// step, -1 before the first and labels.length once all are done.
export function Steps({ labels, current }: { labels: string[]; current: number }) {
  return (
    <ol aria-label={t.label} className="flex items-start gap-1 sm:gap-2">
      {labels.map((label, i) => {
        const done = i < current;
        const active = i === current;
        return (
          <li key={label} aria-current={active ? "step" : undefined} className={cn("flex min-w-0 flex-col items-center gap-1.5 text-center", active ? "flex-[2_1_0%]" : "flex-1")}>
            <span className="flex w-full items-center">
              <span aria-hidden className={cn("h-px flex-1", i === 0 ? "bg-transparent" : i <= current ? "bg-accent" : "bg-border")} />
              <span
                aria-hidden
                className={cn(
                  "flex size-7 shrink-0 items-center justify-center rounded-full border text-xs font-semibold tabular-nums",
                  done && "border-accent bg-accent text-accent-fg",
                  active && "border-accent bg-surface-2 text-text glimmer",
                  !done && !active && "border-border bg-surface text-muted",
                )}
              >
                {done ? <Check className="size-4" /> : i + 1}
              </span>
              <span aria-hidden className={cn("h-px flex-1", i === labels.length - 1 ? "bg-transparent" : i < current ? "bg-accent" : "bg-border")} />
            </span>
            <span className={cn("max-w-full text-xs break-words", active ? "font-semibold text-text" : "text-muted max-sm:sr-only")}>
              {label}
              {done && <span className="sr-only">, {t.done}</span>}
            </span>
          </li>
        );
      })}
    </ol>
  );
}
