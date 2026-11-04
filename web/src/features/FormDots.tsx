import type { FormResult } from "../api/table";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";

const t = de.table;

const dot: Record<FormResult, string> = {
  W: "bg-ink-emerald",
  D: "bg-ink-steel",
  L: "bg-ink-ruby",
};

export function FormDots({ form }: { form: FormResult[] }) {
  if (form.length === 0) return <span className="sr-only">{t.noForm}</span>;
  const label = `${t.formLabel}: ${form.map((f) => t.form[f]).join(", ")}`;
  return (
    <span role="img" aria-label={label} title={label} className="inline-flex gap-1">
      {form.map((f, i) => (
        <span key={i} className={cn("size-2.5 rounded-full", dot[f])} />
      ))}
    </span>
  );
}
