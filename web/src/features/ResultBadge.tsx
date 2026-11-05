import type { FormResult } from "../api/table";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";

const t = de.team;

const tone: Record<FormResult, string> = {
  W: "bg-ink-emerald-soft text-ink-emerald",
  D: "bg-ink-steel-soft text-ink-steel",
  L: "bg-ink-ruby-soft text-ink-ruby",
};

export function ResultBadge({ result, className }: { result: FormResult; className?: string }) {
  return (
    <abbr
      title={t.result[result]}
      className={cn("inline-flex size-6 items-center justify-center rounded-md text-xs font-bold no-underline", tone[result], className)}
    >
      {t.resultShort[result]}
    </abbr>
  );
}
