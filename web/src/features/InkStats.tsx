import { useState } from "react";
import { de } from "../i18n/de";
import { Button } from "../ui";
import { InkPair } from "./InkPair";

const t = de.inks;

export type InkRow = { combo: string; label: string; decks: number; wins: number; losses: number; draws: number; winrate: number };


const percent = new Intl.NumberFormat("de-DE", { maximumFractionDigits: 0 });

// InkStats lists ink combos by how often they were played, with each one's games
// and win rate as a bar; past `shown` rows, a button reveals the rest.
export function InkStats({ rows, shown = 6, empty = t.none }: { rows: InkRow[]; shown?: number; empty?: string }) {
  const [all, setAll] = useState(false);
  if (rows.length === 0) return <p className="text-sm text-muted">{empty}</p>;
  const visible = all ? rows : rows.slice(0, shown);
  return (
    <>
      <ul className="space-y-3">
        {visible.map((r) => (
          <li key={r.combo} className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 text-sm">
            <InkPair combo={r.combo} label={r.label} alwaysLabel className="text-sm text-text" />
            <span className="text-right text-xs text-muted tabular-nums">
              {t.decks(r.decks)} · <span title={t.recordHint}>{t.record(r.wins, r.losses, r.draws)}</span>
            </span>
            <span className="col-span-2 flex items-center gap-2">
              {/* An SVG bar, since the CSP allows no inline styles. */}
              <svg
                role="meter"
                aria-label={`${t.winrate} ${r.label}`}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuenow={r.winrate}
                viewBox="0 0 100 6"
                preserveAspectRatio="none"
                className="h-1.5 flex-1 overflow-hidden rounded-full bg-surface-2"
              >
                <rect width={r.winrate} height="6" className="fill-ink-emerald" />
              </svg>
              <span className="w-10 text-right text-xs font-medium tabular-nums">{percent.format(r.winrate)} %</span>
            </span>
          </li>
        ))}
      </ul>
      {rows.length > shown && !all && (
        <Button variant="ghost" size="sm" className="mt-3" onClick={() => setAll(true)}>
          {t.more(rows.length - shown)}
        </Button>
      )}
    </>
  );
}
