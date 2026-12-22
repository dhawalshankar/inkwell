import type { DuelDecision } from "../api/matches";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";

export function decisionHint(by: DuelDecision | "" | undefined): string | undefined {
  return by ? (de.matchDach.short as Partial<Record<DuelDecision, string>>)[by] : undefined;
}

export function DecisionHint({ by, className }: { by?: DuelDecision | ""; className?: string }) {
  const label = decisionHint(by);
  return label ? <span className={cn("text-[0.7rem] whitespace-nowrap text-muted", className)}>{label}</span> : null;
}
