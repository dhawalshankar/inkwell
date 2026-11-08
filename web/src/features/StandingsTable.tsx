import type { Move, TableRow } from "../api/table";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { Badge, Table, TD, TH, TR } from "../ui";
import { FormDots } from "./FormDots";
import { TeamLink } from "./NameLink";
import { TeamCrest } from "./TeamCrest";

const t = de.table;

type Zone = Exclude<Move, ""> | "playoffs";

const zoneColor: Record<Zone, string> = {
  playoffs: "bg-accent",
  up: "bg-win",
  relegation: "bg-overtime",
  qualifier_relegation: "bg-overtime",
  down: "bg-live",
  out: "bg-live",
};

const zoneOrder: Zone[] = ["playoffs", "up", "relegation", "qualifier_relegation", "down", "out"];

function zonesOf(row: TableRow): Zone[] {
  return [...(row.playoffs ? (["playoffs"] as const) : []), ...(row.move ? [row.move] : [])];
}

function ZoneStripe({ zones }: { zones: Zone[] }) {
  if (zones.length === 0) return null;
  return (
    <span aria-hidden className="absolute inset-y-0 left-0 flex w-[3px] flex-col gap-px">
      {zones.map((z) => (
        <span key={z} className={cn("flex-1", zoneColor[z])} />
      ))}
    </span>
  );
}

function Abbr({ label }: { label: readonly [string, string] }) {
  return (
    <abbr title={label[1]} className="no-underline">
      {label[0]}
    </abbr>
  );
}

const wide = "hidden sm:table-cell";

// DeductedPoints are points the judges have taken some off; the note below
// the table names the team. Reasons stay in the admin area, as they can name
// people.
function DeductedPoints({ row }: { row: TableRow }) {
  const note = t.deduction(row.pointDeduction);
  return (
    <span title={note} className="inline-flex items-center gap-1.5">
      {row.points}
      <Badge aria-hidden tone="overtime" className="px-1.5 font-sans text-[11px]">
        {t.deductionShort(row.pointDeduction)}
      </Badge>
      <span className="sr-only"> ({note})</span>
    </span>
  );
}

export function StandingsTable({ rows }: { rows: TableRow[] }) {
  const present = zoneOrder.filter((z) => rows.some((r) => zonesOf(r).includes(z)));
  const deducted = rows.filter((r) => r.pointDeduction > 0);
  return (
    <>
      <Table>
        <thead>
          <tr>
            <TH className="w-10">{t.cols.rank}</TH>
            <TH align="left" className="w-full">
              {t.cols.team}
            </TH>
            <TH>
              <Abbr label={t.cols.played} />
            </TH>
            <TH className={wide}>
              <Abbr label={t.cols.wins} />
            </TH>
            <TH className={wide}>
              <Abbr label={t.cols.draws} />
            </TH>
            <TH className={wide}>
              <Abbr label={t.cols.losses} />
            </TH>
            <TH className={wide}>{t.cols.games}</TH>
            <TH>
              <Abbr label={t.cols.diff} />
            </TH>
            <TH>
              <Abbr label={t.cols.points} />
            </TH>
            <TH align="left" className={wide}>
              {t.cols.form}
            </TH>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const zones = zonesOf(r);
            const diff = r.gameWins - r.gameLosses;
            return (
              <TR key={r.slug}>
                <TD className={cn("relative font-display text-base font-semibold", r.playoffs ? "text-accent" : "text-muted")}>
                  <ZoneStripe zones={zones} />
                  {zones.length > 0 && <span className="sr-only">{zones.map((z) => t.zones[z]).join(", ")}: </span>}
                  {r.rank}
                </TD>
                <TD align="left" wrap>
                  <span className="flex items-center gap-2.5 font-medium">
                    <TeamCrest slug={r.slug} name={r.team} className="size-8" />
                    <TeamLink slug={r.slug}>{r.team}</TeamLink>
                  </span>
                </TD>
                <TD>{r.played}</TD>
                <TD className={wide}>{r.wins}</TD>
                <TD className={wide}>{r.draws}</TD>
                <TD className={wide}>{r.losses}</TD>
                <TD className={wide}>
                  {r.gameWins}:{r.gameLosses}
                </TD>
                <TD>{diff > 0 ? `+${diff}` : diff < 0 ? `−${-diff}` : "0"}</TD>
                <TD className="font-display text-base font-semibold">{r.pointDeduction > 0 ? <DeductedPoints row={r} /> : r.points}</TD>
                <TD align="left" className={wide}>
                  <FormDots form={r.form} />
                </TD>
              </TR>
            );
          })}
        </tbody>
      </Table>
      <div className="flex flex-wrap gap-x-4 gap-y-1.5 px-4 pt-3 pb-4 text-xs text-muted">
        {present.map((z) => (
          <span key={z} className="inline-flex items-center gap-1.5">
            <span aria-hidden className={cn("h-3 w-[3px] rounded-full", zoneColor[z])} />
            {t.zones[z]}
          </span>
        ))}
        {deducted.map((r) => (
          <span key={r.slug} className="basis-full">
            {t.deductionNote(r.team, r.pointDeduction)}
          </span>
        ))}
        <span className="basis-full">{t.tiebreak}</span>
      </div>
    </>
  );
}
