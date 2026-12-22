import { useState } from "react";
import type { TablePosition } from "../api/teams";
import { de } from "../i18n/de";
import { Button, Table, TD, TH, TR, Tooltip } from "../ui";

const t = de.team.positions;

// Plot height, and the space above and below the outermost ranks for a dot and
// its label, in px. The width is free: x values are percentages of the SVG.
const H = 220;
const PAD = 24;

// PositionChart shows a team's rank after each matchday, first place at the top,
// with a tooltip per matchday and a table view.
export function PositionChart({ points, teams }: { points: TablePosition[]; teams: number }) {
  const [asTable, setAsTable] = useState(false);
  const last = points[points.length - 1];
  const first = points[0].matchday;
  const matchdays = Array.from({ length: last.matchday - first + 1 }, (_, i) => first + i);
  const lowest = Math.max(2, teams, ...points.map((p) => p.rank));
  const x = (matchday: number) => `${((matchday - first + 0.5) / matchdays.length) * 100}%`;
  const y = (rank: number) => PAD + ((rank - 1) / (lowest - 1)) * (H - 2 * PAD);
  const byMatchday = new Map(points.map((p) => [p.matchday, p.rank]));

  return (
    <>
      {asTable ? (
        <Table>
          <thead>
            <tr>
              <TH align="left">{t.matchday}</TH>
              <TH>{t.rank}</TH>
            </tr>
          </thead>
          <tbody>
            {points.map((p) => (
              <TR key={p.matchday}>
                <TD align="left">{t.matchdayN(p.matchday)}</TD>
                <TD>{p.rank}</TD>
              </TR>
            ))}
          </tbody>
        </Table>
      ) : (
        <figure>
          <div className="flex gap-2">
            <svg width={24} height={H} aria-hidden className="shrink-0 fill-muted text-xs tabular-nums">
              {[1, lowest].map((rank) => (
                <text key={rank} x={24} y={y(rank)} textAnchor="end" dominantBaseline="central">
                  {rank}.
                </text>
              ))}
            </svg>
            <div className="relative min-w-0 flex-1">
              <svg width="100%" height={H} aria-hidden className="block">
                {Array.from({ length: lowest }, (_, i) => (
                  <line key={i} x1="0" x2="100%" y1={y(i + 1)} y2={y(i + 1)} className="stroke-border" />
                ))}
                {points.slice(1).map((p, i) => (
                  <line
                    key={p.matchday}
                    x1={x(points[i].matchday)}
                    y1={y(points[i].rank)}
                    x2={x(p.matchday)}
                    y2={y(p.rank)}
                    strokeWidth={2}
                    strokeLinecap="round"
                    className="stroke-accent"
                  />
                ))}
                {points.map((p) => (
                  <circle key={p.matchday} cx={x(p.matchday)} cy={y(p.rank)} r={5} strokeWidth={2} className="fill-accent stroke-surface" />
                ))}
                <text
                  x={x(last.matchday)}
                  y={y(last.rank) - 13}
                  textAnchor="middle"
                  paintOrder="stroke"
                  strokeWidth={5}
                  className="fill-text stroke-surface text-xs font-semibold tabular-nums"
                >
                  {last.rank}.
                </text>
              </svg>
              <ul aria-label={t.chart} className="absolute inset-0 flex">
                {matchdays.map((no) => {
                  const rank = byMatchday.get(no);
                  const label = rank === undefined ? "" : t.point(no, rank);
                  return (
                    <li key={no} className="min-w-0 flex-1" aria-hidden={rank === undefined}>
                      {rank !== undefined && (
                        <Tooltip content={label}>
                          <button
                            type="button"
                            aria-label={label}
                            className="block size-full cursor-default rounded-sm hover:bg-text/5 focus-visible:outline-2 focus-visible:outline-accent"
                          />
                        </Tooltip>
                      )}
                    </li>
                  );
                })}
              </ul>
            </div>
          </div>
          <div className="mt-1 flex gap-2" aria-hidden>
            <span className="w-6 shrink-0" />
            <div className="flex min-w-0 flex-1">
              {matchdays.map((no) => (
                <span key={no} className="min-w-0 flex-1 text-center text-xs text-muted tabular-nums">
                  {no}
                </span>
              ))}
            </div>
          </div>
          <figcaption className="mt-1 text-center text-xs text-muted">{t.matchday}</figcaption>
        </figure>
      )}
      <Button variant="ghost" size="sm" className="mt-3" onClick={() => setAsTable(!asTable)}>
        {asTable ? de.stats.showChart : de.stats.showTable}
      </Button>
    </>
  );
}
