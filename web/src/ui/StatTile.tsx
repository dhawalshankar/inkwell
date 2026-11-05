import type { ReactNode } from "react";
import { cn } from "../lib/cn";

export function StatTile({ label, value, hint, className }: { label: string; value: ReactNode; hint?: string; className?: string }) {
  return (
    <div className={cn("rounded-lg border border-border bg-surface px-3 py-2.5", className)}>
      <dt className="text-xs font-medium text-muted">{label}</dt>
      <dd title={hint} className="mt-0.5 font-display text-2xl font-semibold tabular-nums">
        {value}
      </dd>
    </div>
  );
}
