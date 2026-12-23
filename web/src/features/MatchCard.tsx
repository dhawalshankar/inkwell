import { Star, Tv } from "lucide-react";
import { Link } from "react-router";
import type { MatchListItem } from "../api/matches";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatMatchDate } from "../lib/format";
import { Badge } from "../ui";
import { DecisionHint } from "./DecisionHint";
import { TeamCrest } from "./TeamCrest";

const s = de.status;

export function LiveBadge({ className }: { className?: string }) {
  return (
    <Badge tone="live" className={cn("tracking-wider", className)}>
      <span aria-hidden className="size-1.5 animate-pulse rounded-full bg-live shadow-[0_0_6px_var(--live)]" />
      {s.live}
    </Badge>
  );
}

export function StatusBadge({ status }: { status: MatchListItem["status"] }) {
  switch (status) {
    case "live":
      return <LiveBadge />;
    case "review":
      return <Badge tone="warning">{s.review}</Badge>;
    case "pending":
      return <Badge tone="warning">{s.pending}</Badge>;
    case "finished":
      return <Badge>{s.finished}</Badge>;
    default:
      return <Badge>{s.scheduled}</Badge>;
  }
}

function TeamSide({ name, slug, won, align }: { name: string; slug: string; won: boolean; align: "left" | "right" }) {
  return (
    <span className={cn("flex min-w-0 items-center gap-2", align === "right" && "flex-row-reverse text-right")}>
      <TeamCrest slug={slug} name={name} className="size-8" />
      <span className={cn("line-clamp-2 min-w-0 break-words hyphens-auto", won && "font-semibold")}>{name}</span>
    </span>
  );
}

export function MatchCard({ match, highlight }: { match: MatchListItem; highlight?: string }) {
  const showScore = match.status === "finished" || match.status === "live";
  const date = match.scheduledAt ? formatMatchDate(match.scheduledAt) : null;
  const dim = (slug: string) => highlight !== undefined && highlight !== slug;
  return (
    <Link
      to={`/match/${match.id}`}
      aria-label={`${match.teamA} ${de.calendar.versus} ${match.teamB}`}
      className={cn(
        "block bg-surface px-4 py-3 text-sm text-text no-underline transition duration-150",
        "hover:bg-surface-2 hover:[--frame-bg:var(--surface-2)] focus-visible:outline-2 focus-visible:outline-accent",
        match.isLive ? "frame-strong" : "frame",
      )}
    >
      <div className="mb-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted">
        <span>{de.levels(match.dach2027).name(match.divisionNo)}</span>
        {match.stageLabel && <span>· {match.stageLabel}</span>}
        <span className="tabular-nums">· {date ?? s.noDate}</span>
        <span className="ml-auto flex items-center gap-1.5">
          {match.featured && <Star aria-label={de.calendar.featured} className="size-3.5 text-accent" />}
          {match.streamUrl && <Tv aria-label={de.calendar.stream} className="size-3.5" />}
          {match.overtime > 0 && match.status === "finished" && (
            <Badge tone="overtime" title={s.overtimeLong(match.overtime)}>
              {s.overtime}
            </Badge>
          )}
          <StatusBadge status={match.status} />
        </span>
      </div>
      <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-3">
        <span className={cn(dim(match.slugA) && "text-muted")}>
          <TeamSide name={match.teamA} slug={match.slugA} won={match.winner === "A"} align="left" />
        </span>
        <span className="flex min-w-12 flex-col items-center gap-1">
          <span className="font-display text-2xl leading-none font-semibold tabular-nums">
            {showScore ? `${match.winsA}:${match.winsB}` : <span className="text-muted">–</span>}
          </span>
          <DecisionHint by={match.decidedBy} />
        </span>
        <span className={cn(dim(match.slugB) && "text-muted")}>
          <TeamSide name={match.teamB} slug={match.slugB} won={match.winner === "B"} align="right" />
        </span>
      </div>
    </Link>
  );
}
