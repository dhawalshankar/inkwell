import type { ComponentProps, ReactNode } from "react";
import { cn } from "../lib/cn";

// Wide tables scroll inside their own box, so the page itself never scrolls sideways.
export function Table({ className, ...props }: ComponentProps<"table">) {
  return (
    <div className="overflow-x-auto">
      <table className={cn("w-full border-collapse text-sm tabular-nums", className)} {...props} />
    </div>
  );
}

// Alignment and wrapping are props, not className overrides: cn() only joins
// classes, so a conflicting utility wouldn't reliably win.
type CellProps = { align?: "left" | "right"; wrap?: boolean };

function cellClass({ align = "right", wrap = false }: CellProps) {
  return cn(align === "left" ? "text-left" : "text-right", wrap ? "min-w-32" : "whitespace-nowrap");
}

export function TH({ align, wrap, className, ...props }: ComponentProps<"th"> & CellProps) {
  return (
    <th
      className={cn("border-b border-border px-3 py-2 text-xs font-semibold text-muted", cellClass({ align, wrap }), className)}
      {...props}
    />
  );
}

export function TD({ align, wrap, className, ...props }: ComponentProps<"td"> & CellProps) {
  return <td className={cn("border-b border-border px-3 py-2.5", cellClass({ align, wrap }), className)} {...props} />;
}

export function TR({ className, ...props }: ComponentProps<"tr">) {
  return <tr className={cn("transition-colors hover:bg-surface-2/60 [&:last-child>td]:border-b-0", className)} {...props} />;
}

// TGroup heads one tbody of a table split into groups.
export function TGroup({ cols, children }: { cols: number; children: ReactNode }) {
  return (
    <tr>
      <th colSpan={cols} scope="rowgroup" className="border-y border-border bg-surface-2 px-3 py-1.5 text-left text-xs font-semibold text-muted">
        {children}
      </th>
    </tr>
  );
}
