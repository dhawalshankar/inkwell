import type { FormResult } from "../api/table";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { resultTone } from "./FormDots";

const t = de.team;

export function ResultBadge({ result, className }: { result: FormResult; className?: string }) {
  return (
    <abbr
      title={t.result[result]}
      className={cn("inline-flex size-6 items-center justify-center rounded-md text-xs font-bold no-underline", resultTone[result], className)}
    >
      {t.resultShort[result]}
    </abbr>
  );
}
