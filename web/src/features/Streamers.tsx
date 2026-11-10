import { useState } from "react";
import type { StreamerLinks as Links } from "../api/streams";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { hash, monogram, seededInk, type SeedInk } from "../lib/seed";
import { ExternalLink } from "./ExternalLink";

const linkKeys = ["twitch", "youtube", "instagram", "twitterX", "facebook", "streamUrl"] as const;

export function StreamerLinks({ streamer }: { streamer: Links }) {
  const links = linkKeys.flatMap((key) => {
    const href = streamer[key];
    return href ? [{ key, href }] : [];
  });
  if (links.length === 0) return null;
  return (
    <ul className="flex flex-wrap gap-2">
      {links.map(({ key, href }) => (
        <li key={key}>
          <ExternalLink href={href} label={de.streams.links[key]} />
        </li>
      ))}
    </ul>
  );
}

const sizes = { md: "size-16 text-lg", lg: "size-24 text-2xl sm:size-32 sm:text-3xl" };

const monogramInk: Record<SeedInk, string> = {
  amber: "border-ink-amber bg-ink-amber-soft text-ink-amber",
  amethyst: "border-ink-amethyst bg-ink-amethyst-soft text-ink-amethyst",
  emerald: "border-ink-emerald bg-ink-emerald-soft text-ink-emerald",
  ruby: "border-ink-ruby bg-ink-ruby-soft text-ink-ruby",
  sapphire: "border-ink-sapphire bg-ink-sapphire-soft text-ink-sapphire",
  steel: "border-ink-steel bg-ink-steel-soft text-ink-steel",
};

export function StreamerPhoto({ slug, name, photoUrl, size = "md" }: { slug: string; name: string; photoUrl: string | null; size?: keyof typeof sizes }) {
  const [failed, setFailed] = useState<string | null>(null);
  if (photoUrl && failed !== photoUrl) {
    return (
      <img
        src={photoUrl}
        alt=""
        loading="lazy"
        onError={() => setFailed(photoUrl)}
        className={cn("shrink-0 rounded-full border border-border bg-surface-2 object-cover", sizes[size])}
      />
    );
  }
  return (
    <span aria-hidden className={cn("inline-flex shrink-0 items-center justify-center rounded-full border font-display font-semibold", sizes[size], monogramInk[seededInk(hash(slug))])}>
      {monogram(name)}
    </span>
  );
}
