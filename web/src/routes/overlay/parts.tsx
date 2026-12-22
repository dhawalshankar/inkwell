import type { ReactNode } from "react";
import type { OverlayLore, OverlayState, OverlayTeam } from "../../api/overlay";
import { InkIcon, inkLabel, type Ink } from "../../features/InkPair";
import { TeamCrest } from "../../features/TeamCrest";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { inks } from "../../lib/seed";

const t = de.overlay;

type Match = NonNullable<OverlayState["match"]>;

const maxLore = 20;

export const caps = "font-semibold uppercase tracking-[0.14em]";

export function Panel({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn("frame bg-surface shadow-card", className)}>{children}</div>;
}

function Team({ team, align }: { team: OverlayTeam; align: "left" | "right" }) {
  return (
    <div className={cn("flex min-w-0 items-center gap-5", align === "right" && "flex-row-reverse text-right")}>
      <TeamCrest slug={team.slug} name={team.name} className="size-24" />
      <span className="min-w-0 font-display text-[2.75rem] leading-tight font-semibold break-words">{team.name}</span>
    </div>
  );
}

type SeatedSide = { player?: { name: string } | null; ink?: string | null; inks?: string[] };

function isInk(s: string): s is Ink {
  return (inks as readonly string[]).includes(s);
}

function comboOf(side: SeatedSide) {
  return side.ink ?? side.inks?.map((ink) => ink.toLowerCase()).join("_") ?? null;
}

function Gems({ combo, align }: { combo: string | null; align: "left" | "right" }) {
  const list = (combo ?? "").split("_").filter(isInk);
  if (list.length === 0) return <span className="text-xl text-muted italic">{t.inksLater}</span>;
  return (
    <span className={cn("flex items-center gap-3", align === "right" && "flex-row-reverse")}>
      <span className="inline-flex shrink-0 [--gem-gap:var(--surface)]">
        {list.map((ink, i) => (
          <InkIcon key={ink} ink={ink} outlined={i > 0} className={cn("size-12", i > 0 && "-ml-6")} />
        ))}
      </span>
      <span className="text-xl">{inkLabel(combo)}</span>
    </span>
  );
}

function Seat({ side, fallback, align }: { side: SeatedSide; fallback: string; align: "left" | "right" }) {
  return (
    <div className={cn("flex min-w-0 flex-col gap-2", align === "right" ? "items-end text-right" : "items-start")}>
      <span className="max-w-full text-3xl font-semibold break-words">{side.player?.name ?? fallback}</span>
      <Gems combo={comboOf(side)} align={align} />
    </div>
  );
}

export function LoreCounter({ who, value, align }: { who: string; value: number; align: "left" | "right" }) {
  const shown = Math.max(0, Math.min(maxLore, value));
  return (
    <div role="group" aria-label={t.lore(who, shown)} className={cn("flex min-w-0 flex-col gap-2", align === "right" && "items-end text-right")}>
      <span className="max-w-full truncate text-2xl font-semibold">{who}</span>
      <span className="font-display text-7xl leading-none font-semibold tabular-nums">{shown}</span>
      <div aria-hidden className={cn("flex h-3 w-full overflow-hidden rounded-full bg-surface-2", align === "right" && "justify-end")}>
        <span className="h-full rounded-full bg-accent transition-[width] duration-200" style={{ width: `${(shown / maxLore) * 100}%` }} />
      </div>
    </div>
  );
}

export function ScoreHeader({ match, score, where }: { match: Match; score: { a: number; b: number } | undefined; where: string }) {
  return (
    <Panel className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-10 px-10 py-6">
      <Team team={match.teamA} align="left" />
      <div className="flex flex-col items-center gap-1">
        <span aria-hidden={score !== undefined} className="font-display text-8xl leading-none font-semibold tabular-nums">
          {score ? `${score.a}:${score.b}` : "–"}
        </span>
        {score && <span className="sr-only">{t.score(score.a, score.b)}</span>}
        <span className={cn(caps, "text-base text-accent")}>{where}</span>
      </div>
      <Team team={match.teamB} align="right" />
    </Panel>
  );
}

export function SeatRow({ label, a, b, match }: { label: string; a: SeatedSide; b: SeatedSide; match: Match }) {
  return (
    <Panel className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-8 px-8 py-4">
      <Seat side={a} fallback={match.teamA.name} align="left" />
      <span className={cn(caps, "text-base text-accent")}>{label}</span>
      <Seat side={b} fallback={match.teamB.name} align="right" />
    </Panel>
  );
}

export function SeatRows({ empty, children }: { empty: boolean; children: ReactNode }) {
  if (empty) {
    return (
      <div className="absolute inset-x-12 bottom-12 flex justify-center">
        <Panel className="px-8 py-4 text-2xl text-muted">{t.seatedLater}</Panel>
      </div>
    );
  }
  return <div className="absolute inset-x-12 bottom-12 flex flex-col gap-3">{children}</div>;
}

export function LorePanels({ rows, label, counters }: { rows: OverlayLore[]; label: (no: number) => string; counters: (row: OverlayLore) => ReactNode }) {
  if (rows.length === 0) return null;
  return (
    <div className="absolute inset-x-12 bottom-12 flex flex-wrap justify-center gap-4">
      {[...rows]
        .sort((x, y) => x.table - y.table)
        .map((row) => (
          <Panel key={row.table} className="flex w-[560px] flex-col gap-3 px-6 py-4">
            <span className={cn(caps, "text-sm text-accent")}>{label(row.table)}</span>
            <div className="grid grid-cols-2 gap-8">{counters(row)}</div>
          </Panel>
        ))}
    </div>
  );
}
