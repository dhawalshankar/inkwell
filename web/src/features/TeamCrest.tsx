import { useState } from "react";
import { useTeamLogos } from "../api/teams";
import { cn } from "../lib/cn";
import { hash, monogram, seededInk } from "../lib/seed";

// TeamCrest is the team's logo once it has one, else, or until the list of
// logos is there or if the logo fails to load, its crest.
export function TeamCrest({ slug, name, className }: { slug: string; name: string; className?: string }) {
  const logos = useTeamLogos().data;
  const version = logos?.teams[slug];
  const scale = logos?.scales?.[slug] ?? 1;
  const src = version ? `/media/teams/${encodeURIComponent(slug)}?v=${encodeURIComponent(version)}` : null;
  const [failed, setFailed] = useState<string | null>(null);
  if (src && failed !== src) {
    return (
      <span className={cn("inline-flex size-7 shrink-0 items-center justify-center overflow-hidden", className)}>
        <img
          src={src}
          alt=""
          loading="lazy"
          onError={() => setFailed(src)}
          className="size-full object-contain"
          style={scale === 1 ? undefined : { transform: `scale(${scale})` }}
        />
      </span>
    );
  }
  return <Crest slug={slug} name={name} className={className} />;
}

// Without a logo, a monogram on a tile in an ink seeded by the slug, so a team
// keeps its look across pages.
function Crest({ slug, name, className }: { slug: string; name: string; className?: string }) {
  const ink = seededInk(hash(slug));
  return (
    <svg viewBox="0 0 40 40" aria-hidden className={cn("size-7 shrink-0", className)}>
      <rect x="0.75" y="0.75" width="38.5" height="38.5" rx="11" fill={`var(--ink-${ink}-soft)`} stroke={`var(--ink-${ink})`} strokeOpacity="0.45" strokeWidth="1.5" />
      <text
        x="20"
        y="20"
        dy="0.35em"
        textAnchor="middle"
        fontSize="16"
        fontWeight="600"
        fill={`var(--ink-${ink})`}
        className="font-display"
      >
        {monogram(name)}
      </text>
    </svg>
  );
}
