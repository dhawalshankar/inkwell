import { cn } from "../lib/cn";
import { hash, monogram, seededInk, type SeedInk } from "../lib/seed";

const colors: Record<SeedInk, string> = {
  amber: "border-ink-amber bg-ink-amber-soft text-ink-amber",
  amethyst: "border-ink-amethyst bg-ink-amethyst-soft text-ink-amethyst",
  emerald: "border-ink-emerald bg-ink-emerald-soft text-ink-emerald",
  ruby: "border-ink-ruby bg-ink-ruby-soft text-ink-ruby",
  sapphire: "border-ink-sapphire bg-ink-sapphire-soft text-ink-sapphire",
  steel: "border-ink-steel bg-ink-steel-soft text-ink-steel",
};

// Player photos are only shown with the player's consent, which nobody has given
// yet, so every player gets a monogram seeded by the slug.
export function PlayerAvatar({ slug, name, className }: { slug: string; name: string; className?: string }) {
  return (
    <span
      aria-hidden
      className={cn(
        "inline-flex size-9 shrink-0 items-center justify-center rounded-full border text-xs font-bold",
        colors[seededInk(hash(slug))],
        className,
      )}
    >
      {monogram(name)}
    </span>
  );
}
