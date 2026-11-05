import { cn } from "../lib/cn";

export const inkIds = ["amber", "amethyst", "emerald", "ruby", "sapphire", "steel"] as const;
export type Ink = (typeof inkIds)[number];

const inkClass: Record<Ink, string> = {
  amber: "bg-ink-amber-soft text-ink-amber",
  amethyst: "bg-ink-amethyst-soft text-ink-amethyst",
  emerald: "bg-ink-emerald-soft text-ink-emerald",
  ruby: "bg-ink-ruby-soft text-ink-ruby",
  sapphire: "bg-ink-sapphire-soft text-ink-sapphire",
  steel: "bg-ink-steel-soft text-ink-steel",
};

// Our own glyphs, one simple shape per ink, so the inks stay apart without colour too.
const glyphs: Record<Ink, string> = {
  amber: "M6 1.5 10 3.75v4.5L6 10.5 2 8.25v-4.5Z",
  amethyst: "M6 1 11 6 6 11 1 6Z",
  emerald: "M6 1.5 10.5 10H1.5Z",
  ruby: "M6 10.5C3 8.5 1.5 6.8 1.5 4.8A2.3 2.3 0 0 1 6 3.6a2.3 2.3 0 0 1 4.5 1.2c0 2-1.5 3.7-4.5 5.7Z",
  sapphire: "M6 1C4.3 4 3 5.5 3 7.3a3 3 0 0 0 6 0C9 5.5 7.7 4 6 1Z",
  steel: "M2.5 2.5h7v7h-7Z",
};

function isInk(s: string): s is Ink {
  return (inkIds as readonly string[]).includes(s);
}

export function InkGlyph({ ink, className }: { ink: Ink; className?: string }) {
  return (
    <svg viewBox="0 0 12 12" aria-hidden className={cn("size-3", className)}>
      <path d={glyphs[ink]} fill="currentColor" />
    </svg>
  );
}

// InkPair shows a deck's inks as a split two-tone pill, e.g. for the combo id
// "amber_steel", with the label next to it.
export function InkPair({ combo, label, className }: { combo: string | null; label?: string | null; className?: string }) {
  const inks = (combo ?? "").split("_").filter(isInk);
  if (inks.length === 0) return null;
  const text = label ?? inks.map((i) => i[0].toUpperCase() + i.slice(1)).join(" / ");
  return (
    <span className={cn("inline-flex min-w-0 items-center gap-1.5 text-xs text-muted", className)}>
      <span aria-hidden className="inline-flex shrink-0 overflow-hidden rounded-full border border-border">
        {inks.map((ink) => (
          <span key={ink} className={cn("inline-flex px-1.5 py-1", inkClass[ink])}>
            <InkGlyph ink={ink} />
          </span>
        ))}
      </span>
      <span className="truncate">{text}</span>
    </span>
  );
}
