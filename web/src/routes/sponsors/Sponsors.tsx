import { useState } from "react";
import { Link } from "react-router";
import { usePage } from "../../api/content";
import { useSponsors, type Sponsor, type SponsorTier } from "../../api/sponsors";
import { Markdown } from "../../features/Markdown";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { hash, monogram, seededInk } from "../../lib/seed";
import { useTitle } from "../../lib/useTitle";
import { EmptyState, Query, Skeleton } from "../../ui";

const t = de.sponsors;

const tiers: SponsorTier[] = ["main", "gold", "silver", "partner"];

// SponsorLogo is the uploaded logo, else (or if it fails to load) a monogram tile.
export function SponsorLogo({ sponsor: s, className }: { sponsor: Sponsor; className?: string }) {
  const [failed, setFailed] = useState(false);
  if (s.logoUrl && !failed) {
    return (
      <span className={cn("flex items-center justify-center overflow-hidden rounded-xl bg-white p-2", className)}>
        <img src={s.logoUrl} alt={t.logo(s.name)} loading="lazy" onError={() => setFailed(true)} className="max-h-full max-w-full object-contain" />
      </span>
    );
  }
  const ink = seededInk(hash(s.slug));
  return (
    <span
      aria-hidden
      className={cn("flex items-center justify-center rounded-xl font-display text-2xl font-semibold", className)}
      style={{ background: `var(--ink-${ink}-soft)`, color: `var(--ink-${ink})` }}
    >
      {monogram(s.name)}
    </span>
  );
}

function SponsorCard({ sponsor: s, large }: { sponsor: Sponsor; large: boolean }) {
  return (
    <article aria-labelledby={`sponsor-${s.slug}`} className={cn("flex flex-col gap-3 bg-surface p-5", large ? "frame-strong" : "frame")}>
      <SponsorLogo sponsor={s} className={large ? "h-28 w-full" : "h-20 w-full"} />
      <h3 id={`sponsor-${s.slug}`} className="text-xl break-words">
        <Link to={`/sponsoren/${s.slug}`} aria-label={t.more(s.name)}>
          {s.name}
        </Link>
      </h3>
      {s.tagline && <p className="text-sm text-muted">{s.tagline}</p>}
    </article>
  );
}

// Sponsors is /sponsoren: the league's intro text from /admin/seiten, then
// the active sponsors by tier, in the admins' order.
export default function Sponsors() {
  useTitle(t.title);
  const query = useSponsors();
  const intro = usePage("sponsoren").data?.body.trim();
  return (
    <div className="flex flex-col gap-8">
      <header className="flex max-w-3xl flex-col gap-3">
        <h1 className="text-4xl">{t.title}</h1>
        {intro && <Markdown source={intro} />}
      </header>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          data.sponsors.length === 0 ? (
            <EmptyState title={t.empty} />
          ) : (
            tiers.map((tier) => {
              const list = data.sponsors.filter((s) => s.tier === tier);
              if (list.length === 0) return null;
              return (
                <section key={tier} aria-labelledby={`tier-${tier}`} className="flex flex-col gap-4">
                  <h2 id={`tier-${tier}`} className="text-2xl">
                    {t.tierHeadings[tier]}
                  </h2>
                  <div className={cn("grid gap-4", tier === "main" ? "md:grid-cols-2" : "sm:grid-cols-2 lg:grid-cols-3")}>
                    {list.map((s) => (
                      <SponsorCard key={s.slug} sponsor={s} large={tier === "main"} />
                    ))}
                  </div>
                </section>
              );
            })
          )
        }
      </Query>
    </div>
  );
}
