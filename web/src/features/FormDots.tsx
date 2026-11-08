import type { FormResult } from "../api/table";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";

const t = de.table;

export const resultTone: Record<FormResult, string> = {
  W: "bg-win-soft text-win",
  D: "bg-draw-soft text-draw",
  L: "bg-loss-soft text-loss",
};

export function FormDots({ form }: { form: FormResult[] }) {
  if (form.length === 0) return <span className="sr-only">{t.noForm}</span>;
  const label = `${t.formLabel}: ${form.map((f) => t.form[f]).join(", ")}`;
  return (
    <span role="img" aria-label={label} title={label} className="inline-flex gap-1">
      {form.map((f, i) => (
        <span key={i} aria-hidden className={cn("inline-flex size-6 items-center justify-center rounded-md text-[11px] font-bold", resultTone[f])}>
          {t.formShort[f]}
        </span>
      ))}
    </span>
  );
}
