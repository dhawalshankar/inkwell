import { useState } from "react";
import type { OvertimeByMatchday } from "../api/stats";
import { de } from "../i18n/de";
import { Button, Table, TD, TH, TR, Tooltip } from "../ui";

const t = de.stats;

const pct = new Intl.NumberFormat("de-DE", { maximumFractionDigits: 1 });
const formatPct = (n: number) => `${pct.format(n)} %`;

// Plot height and column width in px. Each column is its own SVG whose viewBox
// matches its rendered size, so the rounded cap isn't distorted (the CSP allows
// no inline styles, so heights can't be set in CSS).
const H = 128;
const W = 24;
const R = 4;

// The scale's top: the highest share rounded up to the next 5 %, at least 10 %.
function scaleMax(rows: OvertimeByMatchday[]) {
  return Math.max(10, Math.ceil(Math.max(0, ...rows.map((r) => r.percent)) / 5) * 5);
}

// A column with a 4px rounded top, square at the baseline.
function columnPath(h: number) {
  if (h <= 0) return "";
  const r = Math.min(R, h);
  return `M0 ${H} V${H - h + r} Q0 ${H - h} ${r} ${H - h} H${W - r} Q${W} ${H - h} ${W} ${H - h + r} V${H} Z`;
}

// OvertimeChart shows the share of games that went to overtime per matchday,
// one column each, with the values in a tooltip per column and a table view.
export function OvertimeChart({ rows }: { rows: OvertimeByMatchday[] }) {
  const [asTable, setAsTable] = useState(false);
  if (rows.length === 0) return <p className="text-sm text-muted">{t.overtimeNone}</p>;
  const max = scaleMax(rows);
  const peak = rows.reduce((a, b) => (b.percent > a.percent ? b : a));

  return (
    <>
      {asTable ? (
        <Table>
          <thead>
            <tr>
              <TH align="left">{t.cols.matchday}</TH>
              <TH>{t.cols.games}</TH>
              <TH>{t.cols.overtime}</TH>
              <TH>{t.cols.share}</TH>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <TR key={r.spieltag}>
                <TD align="left">{t.matchdayN(r.spieltag)}</TD>
                <TD>{r.totalGames}</TD>
                <TD>{r.overtimeGames}</TD>
                <TD>{formatPct(r.percent)}</TD>
              </TR>
            ))}
          </tbody>
        </Table>
      ) : (
        <figure>
          <div className="flex items-end gap-2">
            <span className="w-10 shrink-0 self-start text-right text-xs text-muted tabular-nums" aria-hidden>
              {max} %
            </span>
            <ul aria-label={t.overtimeChart} className="flex min-w-0 flex-1 items-end justify-around gap-0.5 border-b border-border">
              {rows.map((r) => {
                const label = t.overtimeBar(r.spieltag, formatPct(r.percent), r.overtimeGames, r.totalGames);
                return (
                  <li key={r.spieltag} className="flex min-w-0 flex-1 flex-col items-center">
                    {/* Only the peak is labelled; every value is in the tooltips and the table. */}
                    <span className="h-4 text-xs font-medium tabular-nums" aria-hidden>
                      {r === peak && r.percent > 0 ? formatPct(r.percent) : ""}
                    </span>
                    <Tooltip content={label}>
                      <button
                        type="button"
                        aria-label={label}
                        className="flex w-full cursor-default justify-center rounded-sm focus-visible:outline-2 focus-visible:outline-accent"
                      >
                        <svg viewBox={`0 0 ${W} ${H}`} width={W} height={H} aria-hidden className="block">
                          <path d={columnPath((r.percent / max) * H)} className="fill-accent" />
                        </svg>
                      </button>
                    </Tooltip>
                  </li>
                );
              })}
            </ul>
          </div>
          <div className="mt-1 flex gap-2" aria-hidden>
            <span className="w-10 shrink-0" />
            <div className="flex flex-1 justify-around gap-0.5">
              {rows.map((r) => (
                <span key={r.spieltag} className="flex-1 text-center text-xs text-muted tabular-nums">
                  {r.spieltag}
                </span>
              ))}
            </div>
          </div>
          <figcaption className="mt-1 text-center text-xs text-muted">{t.cols.matchday}</figcaption>
        </figure>
      )}
      <Button variant="ghost" size="sm" className="mt-3" onClick={() => setAsTable(!asTable)}>
        {asTable ? t.showChart : t.showTable}
      </Button>
    </>
  );
}
