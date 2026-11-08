import { Link } from "react-router";
import { useMatches } from "../api/matches";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";

export function LiveBanner({ className }: { className?: string }) {
  const { data } = useMatches();
  const live = (data?.matches ?? []).filter((m) => m.isLive);
  if (live.length === 0) return null;
  const [first] = live;
  return (
    <div className="bg-live-soft text-live-text">
      <div className={cn("mx-auto flex w-full items-center px-4 py-2", className)}>
        <Link
          to={`/match/${first.id}`}
          className="inline-flex min-h-8 min-w-0 items-center gap-2 text-sm font-semibold text-live-text no-underline hover:underline"
        >
          <span aria-hidden className="size-2.5 shrink-0 animate-pulse rounded-full bg-live shadow-[0_0_10px_var(--live)]" />
          <span className="label-caps">{de.live.label}:</span>
          <span className="truncate tabular-nums">
            {live.length === 1 ? de.live.one(first.teamA, first.winsA, first.winsB, first.teamB) : de.live.several(live.length)}
          </span>
        </Link>
      </div>
    </div>
  );
}
