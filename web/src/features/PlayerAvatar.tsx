import { useState } from "react";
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

// PlayerAvatar is the player's photo where the API gives one (imageUrl, only
// with their consent), else, or if it fails to load, a monogram seeded by the slug.
export function PlayerAvatar({ slug, name, image, className }: { slug: string; name: string; image?: string | null; className?: string }) {
  const [failed, setFailed] = useState<string | null>(null);
  if (image && failed !== image) {
    return (
      <img
        src={image}
        alt=""
        loading="lazy"
        onError={() => setFailed(image)}
        className={cn("inline-block size-9 shrink-0 rounded-full border border-border bg-surface-2 object-cover", className)}
      />
    );
  }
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
