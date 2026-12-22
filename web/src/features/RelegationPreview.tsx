import type { ReactNode } from "react";
import type { RelegationMatch, RelegationPlan, TeamEntry } from "../api/postseason";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatMatchDate } from "../lib/format";
import { Badge } from "../ui";
import { decisionHint } from "./DecisionHint";
import { LiveBadge } from "./MatchCard";
import { TeamLink } from "./NameLink";
import { TeamCrest } from "./TeamCrest";

const t = de.postseason;

function Team({ name, slug, detail, strong }: { name: string; slug?: string; detail?: string; strong?: boolean }) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      {slug ? (
        <TeamCrest slug={slug} name={name} className="size-6" />
      ) : (
        <span aria-hidden className="size-6 shrink-0 rounded-full border border-dashed border-border" />
      )}
      <span className={cn("min-w-0 truncate", strong && "font-semibold", !slug && "text-muted italic")}>
        {slug ? <TeamLink slug={slug}>{name}</TeamLink> : name}
      </span>
      {detail && <span className="shrink-0 text-xs text-muted">{detail}</span>}
    </span>
  );
}

function Entry({ entry, division }: { entry: TeamEntry; division: number }) {
  return <Team name={entry.team} slug={entry.slug} detail={`${de.table.division(division)}, ${entry.rank}.`} />;
}

function Item({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="py-2">
      <dt className="mb-1 label-caps text-muted">{label}</dt>
      <dd className="flex flex-col gap-1.5">{children}</dd>
    </div>
  );
}

function Played({ match, winnerDivision }: { match: RelegationMatch; winnerDivision: number }) {
  const done = match.scoreA !== null && match.scoreB !== null;
  const date = match.scheduledAt !== null ? formatMatchDate(match.scheduledAt) : null;
  return (
    <>
      <span className="flex items-center justify-between gap-2">
        <Team name={match.teamA} slug={match.slugA} strong={match.winner === "A"} />
        {done && <span className="tabular-nums">{match.scoreA}</span>}
      </span>
      <span className="flex items-center justify-between gap-2">
        <Team name={match.teamB} slug={match.slugB} strong={match.winner === "B"} />
        {done && <span className="tabular-nums">{match.scoreB}</span>}
      </span>
      <span className="text-xs text-muted">
        {match.isLive ? (
          <LiveBadge />
        ) : match.inReview ? (
          de.status.review
        ) : match.winnerTeam ? (
          [decisionHint(match.decidedBy), t.stays(match.winnerTeam, winnerDivision)].filter(Boolean).join(" · ")
        ) : (
          (decisionHint(match.decidedBy) ?? date ?? t.scheduled)
        )}
      </span>
    </>
  );
}

function Versus({ a, b }: { a: ReactNode; b: ReactNode }) {
  return (
    <>
      {a}
      <span className="pl-8 text-xs text-muted">{t.versus}</span>
      {b}
    </>
  );
}

function Teams({ entries, division }: { entries: TeamEntry[]; division: number }) {
  return entries.length === 0 ? <span className="text-muted">—</span> : entries.map((e) => <Entry key={e.slug} entry={e} division={division} />);
}

export function RelegationPreview({ plan, matches, format }: { plan: RelegationPlan; matches: RelegationMatch[]; format: string }) {
  const div1Match = matches.find((m) => m.type === "div1_relegation");
  const qualiMatch = matches.find((m) => m.type === "qualifier_relegation");
  const projected = matches.length === 0;
  return (
    <div>
      <div className="mb-1 flex flex-wrap items-center gap-2">
        <h2 className="text-2xl">{t.relegation}</h2>
        {projected && <Badge>{t.projected}</Badge>}
      </div>
      <p className="mb-3 text-sm text-muted">{plan.expansion ? t.modelExpansion : format === "dach2027" ? t.modelDach : t.model(plan.directMoves)}</p>
      <div className="grid gap-3 md:grid-cols-2">
        <section aria-label={t.betweenDivisions} className="frame bg-surface px-4 py-2 text-sm">
          <h3 className="pt-1 text-base">{t.betweenDivisions}</h3>
          <dl className="divide-y divide-border">
            <Item label={t.directDown}>
              <Teams entries={plan.down} division={1} />
            </Item>
            <Item label={t.relegationMatch}>
              {div1Match ? (
                <Played match={div1Match} winnerDivision={1} />
              ) : plan.relegationUpper && plan.relegationLower ? (
                <Versus a={<Entry entry={plan.relegationUpper} division={1} />} b={<Entry entry={plan.relegationLower} division={2} />} />
              ) : (
                <span className="text-muted">{t.notYet}</span>
              )}
            </Item>
            <Item label={t.directUp}>
              <Teams entries={plan.up} division={2} />
            </Item>
          </dl>
        </section>
        <section aria-label={t.qualifierBoundary} className="frame bg-surface px-4 py-2 text-sm">
          <h3 className="pt-1 text-base">{t.qualifierBoundary}</h3>
          <dl className="divide-y divide-border">
            <Item label={t.relegationMatch}>
              {qualiMatch ? (
                <Played match={qualiMatch} winnerDivision={2} />
              ) : plan.qualifierRelegation ? (
                <Versus a={<Entry entry={plan.qualifierRelegation} division={2} />} b={<Team name={t.qualifierTeam} />} />
              ) : (
                <span className="text-muted">{t.notYet}</span>
              )}
            </Item>
            <Item label={t.out}>
              <Teams entries={plan.out} division={2} />
            </Item>
          </dl>
        </section>
      </div>
    </div>
  );
}
