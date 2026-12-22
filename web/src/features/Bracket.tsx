import { Trophy } from "lucide-react";
import type { BracketMatch, PostseasonDivision, TeamEntry } from "../api/postseason";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatMatchDate } from "../lib/format";
import { Badge } from "../ui";
import { DecisionHint } from "./DecisionHint";
import { LiveBadge } from "./MatchCard";
import { TeamLink } from "./NameLink";
import { TeamCrest } from "./TeamCrest";

const t = de.postseason;

type Side = { name: string; slug?: string; seed?: number; score?: number | null; won?: boolean };
type Slot = { title: string; a: Side; b: Side; match: BracketMatch | null };

function seedOf(top4: TeamEntry[], slug: string) {
  return top4.find((e) => e.slug === slug)?.rank;
}

function fromMatch(m: BracketMatch, top4: TeamEntry[]): [Side, Side] {
  return [
    { name: m.teamA, slug: m.slugA, seed: seedOf(top4, m.slugA), score: m.scoreA, won: m.winner === m.teamA },
    { name: m.teamB, slug: m.slugB, seed: seedOf(top4, m.slugB), score: m.scoreB, won: m.winner === m.teamB },
  ];
}

function fromEntry(e: TeamEntry | undefined): Side {
  return e ? { name: e.team, slug: e.slug, seed: e.rank } : { name: "—" };
}

function semiSides(m: BracketMatch | null, top4: TeamEntry[], hi: number, lo: number): [Side, Side] {
  return m ? fromMatch(m, top4) : [fromEntry(top4[hi]), fromEntry(top4[lo])];
}

// The final and the 3rd-place match wait for the semis: their sides name a semi's
// winner or loser until it's decided.
function follower(semi: BracketMatch | null, n: number, winner: boolean, top4: TeamEntry[]): Side {
  if (semi?.winner) {
    const aWon = semi.winner === semi.teamA;
    const slug = aWon === winner ? semi.slugA : semi.slugB;
    const name = aWon === winner ? semi.teamA : semi.teamB;
    return { name, slug, seed: seedOf(top4, slug) };
  }
  return { name: winner ? t.winnerOf(n) : t.loserOf(n) };
}

function slots(d: PostseasonDivision): { semis: Slot[]; final: Slot; third: Slot } {
  const [s1a, s1b] = semiSides(d.semi1, d.top4, 0, 3);
  const [s2a, s2b] = semiSides(d.semi2, d.top4, 1, 2);
  const later = (m: BracketMatch | null, winner: boolean, title: string): Slot => {
    const [a, b] = m ? fromMatch(m, d.top4) : [follower(d.semi1, 1, winner, d.top4), follower(d.semi2, 2, winner, d.top4)];
    return { title, a, b, match: m };
  };
  return {
    semis: [
      { title: t.semi(1), a: s1a, b: s1b, match: d.semi1 },
      { title: t.semi(2), a: s2a, b: s2b, match: d.semi2 },
    ],
    final: later(d.final, true, t.final),
    third: later(d.third, false, t.third),
  };
}

function SideLine({ side, decided }: { side: Side; decided: boolean }) {
  return (
    <div className={cn("flex items-center gap-2 py-1", decided && !side.won && "text-muted")}>
      {side.slug ? (
        <TeamCrest slug={side.slug} name={side.name} className="size-6" />
      ) : (
        <span aria-hidden className="size-6 shrink-0 rounded-full border border-dashed border-border" />
      )}
      {side.seed !== undefined && <span className="w-4 text-xs text-muted tabular-nums">{side.seed}</span>}
      <span className={cn("min-w-0 flex-1 truncate", side.won && "font-semibold", !side.slug && "text-muted italic")}>
        {side.slug ? <TeamLink slug={side.slug}>{side.name}</TeamLink> : side.name}
      </span>
      {side.score !== undefined && side.score !== null && (
        <span className={cn("font-display text-base tabular-nums", side.won && "font-semibold")}>{side.score}</span>
      )}
    </div>
  );
}

function Status({ match }: { match: BracketMatch | null }) {
  if (!match) return null;
  if (match.isLive) return <LiveBadge />;
  if (match.inReview) return <span>{de.status.review}</span>;
  if (match.decidedBy) return <DecisionHint by={match.decidedBy} />;
  if (match.scoreA !== null) return match.deciders > 0 ? <span>{t.decider(match.deciders)}</span> : null;
  const date = match.scheduledAt ? formatMatchDate(match.scheduledAt) : null;
  return <span>{date ?? (match.hasResult ? t.pending : t.scheduled)}</span>;
}

function SlotCard({ slot }: { slot: Slot }) {
  const decided = slot.a.won || slot.b.won;
  return (
    <section aria-label={slot.title} className={cn("rounded-xl border border-border bg-surface-2 px-3 py-2 text-sm", slot.match?.isLive && "frame-strong [--frame-bg:var(--surface-2)]")}>
      <div className="flex items-baseline justify-between gap-2 text-xs text-muted">
        <h4 className="label-caps">{slot.title}</h4>
        <Status match={slot.match} />
      </div>
      <SideLine side={slot.a} decided={!!decided} />
      <SideLine side={slot.b} decided={!!decided} />
    </section>
  );
}

// The 2027 concept (§6) has no 3rd-place match and gives the champion a traveling trophy.
export function Bracket({ division, dach }: { division: PostseasonDivision; dach: boolean }) {
  const { semis, final, third } = slots(division);
  return (
    <div>
      <div className="mb-3 flex items-center gap-2">
        <h3 className="text-base">{t.bracket}</h3>
        {!division.hasPlayoffs && <Badge>{t.projected}</Badge>}
      </div>
      <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_2rem_minmax(0,1fr)] md:gap-x-0">
        <div className="flex flex-col gap-3">
          {semis.map((s) => (
            <SlotCard key={s.title} slot={s} />
          ))}
        </div>
        <svg aria-hidden viewBox="0 0 100 100" preserveAspectRatio="none" className="hidden h-full w-full md:block">
          <path
            d="M0 25H50V75H0M50 50H100"
            fill="none"
            stroke="var(--border)"
            strokeWidth="2"
            vectorEffect="non-scaling-stroke"
          />
        </svg>
        <div className="flex flex-col justify-center">
          <SlotCard slot={final} />
        </div>
        {!dach && (
          <div className="md:col-start-3 md:mt-3">
            <SlotCard slot={third} />
          </div>
        )}
      </div>
      {dach && (
        <p className="mt-3 flex items-center gap-1.5 text-sm text-muted">
          <Trophy aria-hidden className="size-4 shrink-0 text-ink-amber" />
          {t.trophy}
        </p>
      )}
    </div>
  );
}
