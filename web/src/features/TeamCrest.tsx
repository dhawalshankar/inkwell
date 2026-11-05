import { cn } from "../lib/cn";

const inks = ["amber", "amethyst", "emerald", "ruby", "sapphire", "steel"] as const;

function hash(s: string) {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return h >>> 0;
}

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

function monogram(name: string) {
  const words = name.replace(/^(die|der|das|team)\s+/i, "").split(/[\s&-]+/).filter(Boolean);
  const letters = words.length > 1 ? words[0][0] + words[1][0] : (words[0] ?? "?").slice(0, 2);
  return letters.toUpperCase();
}

export function TeamCrest({ slug, name, className }: { slug: string; name: string; className?: string }) {
  const seed = hash(slug);
  const ink = inks[seed % inks.length];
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
