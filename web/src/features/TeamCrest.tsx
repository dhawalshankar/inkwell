import { useState } from "react";
import { useTeamLogos } from "../api/teams";
import { cn } from "../lib/cn";
import { hash, monogram, seededInk } from "../lib/seed";

// An ink blob whose shape and colour are seeded by the slug, so a team keeps its
// crest across pages until it has a logo.
function blobPath(seed: number) {
  const points = 7;
  const coords = Array.from({ length: points }, (_, i) => {
    const angle = (i / points) * Math.PI * 2;
    const r = 15 + ((seed >>> (i * 3)) & 7) * 0.5;
    return [20 + Math.cos(angle) * r, 20 + Math.sin(angle) * r];
  });
  const mid = (a: number[], b: number[]) => [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2];
  let d = `M${mid(coords[points - 1], coords[0]).join(" ")}`;
  for (let i = 0; i < points; i++) {
    const next = coords[(i + 1) % points];
    d += ` Q${coords[i].join(" ")} ${mid(coords[i], next).join(" ")}`;
  }
  return d + "Z";
}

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

function Crest({ slug, name, className }: { slug: string; name: string; className?: string }) {
  const seed = hash(slug);
  const ink = seededInk(seed);
  return (
    <svg viewBox="0 0 40 40" aria-hidden className={cn("size-7 shrink-0", className)}>
      <path d={blobPath(seed)} fill={`var(--ink-${ink}-soft)`} stroke={`var(--ink-${ink})`} strokeWidth="1.25" />
      <text
        x="20"
        y="20"
        dy="0.36em"
        textAnchor="middle"
        fontSize="13"
        fontWeight="700"
        fill={`var(--ink-${ink})`}
        className="font-sans"
      >
        {monogram(name)}
      </text>
    </svg>
  );
}
