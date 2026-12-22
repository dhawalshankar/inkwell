import type { ReactNode } from "react";
import { cn } from "../lib/cn";

export function StatTile({ label, value, hint, className }: { label: string; value: ReactNode; hint?: string; className?: string }) {
  return (
    <div className={cn("frame bg-surface px-4 py-3", className)}>
      <dt className="label-caps break-words hyphens-auto text-muted">{label}</dt>
      <dd title={hint} className="mt-0.5 font-display text-2xl font-semibold tabular-nums">
        {value}
      </dd>
    </div>
  );
}
