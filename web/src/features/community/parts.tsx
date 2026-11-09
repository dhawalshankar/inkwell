import type { UseQueryResult } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import type { ReactNode } from "react";
import { Link, NavLink, useSearchParams } from "react-router";
import { ApiError } from "../../api/client";
import type { CategoryKey, Tier } from "../../api/community";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { useTitle } from "../../lib/useTitle";
import { Badge, EmptyState, ErrorState, Skeleton, type BadgeTone } from "../../ui";

const t = de.community;

const navItems = [
  { to: "/community", label: t.nav.hub, end: true },
  { to: "/community/termine", label: t.nav.events },
  { to: "/community/statistik", label: t.nav.stats },
  { to: "/community/stores", label: t.nav.stores },
];

export function CommunityHeader({ title, intro, children }: { title: string; intro?: string; children?: ReactNode }) {
  return (
    <header className="mb-6 flex flex-col gap-4">
      <nav aria-label={t.navLabel} className="-mx-1 flex flex-wrap gap-1">
        {navItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.end}
            className={({ isActive }) =>
              cn(
                "rounded-full px-3 py-1.5 text-sm font-medium no-underline transition-colors duration-150",
                isActive ? "bg-surface-2 text-text" : "text-muted hover:text-text",
              )
            }
          >
            {item.label}
          </NavLink>
        ))}
      </nav>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="min-w-0">
          <h1 className="text-3xl break-words sm:text-4xl">{title}</h1>
          {intro && <p className="mt-2 max-w-prose text-muted">{intro}</p>}
        </div>
        {children}
      </div>
    </header>
  );
}

const tierTones: Record<string, BadgeTone> = {
  master: "amethyst",
  diamond: "accent",
  platinum: "steel",
  gold: "warning",
  silver: "neutral",
  bronze: "neutral",
};

export function TierBadge({ tier }: { tier: Tier }) {
  return <Badge tone={tierTones[tier.key] ?? "neutral"}>{tier.label}</Badge>;
}

const categoryTones: Record<CategoryKey, BadgeTone> = {
  locals: "neutral",
  setchamps: "success",
  major: "accent",
  dlc: "amethyst",
  euro: "warning",
  worlds: "warning",
};

export function CategoryBadge({ category }: { category: CategoryKey }) {
  return <Badge tone={categoryTones[category] ?? "neutral"}>{t.categories[category] ?? category}</Badge>;
}

export function PlayerName({ id, name, erased }: { id: number; name: string; erased?: boolean }) {
  if (erased) return <span className="text-muted">{t.erased}</span>;
  return (
    <Link to={`/community/spieler/${id}`} className="break-words">
      {name}
    </Link>
  );
}

export function Delta({ value }: { value: number | null }) {
  if (value === null) return <span className="text-muted">–</span>;
  return <span className={cn("tabular-nums", value > 0 ? "text-ink-emerald" : value < 0 ? "text-ink-ruby" : "text-muted")}>{t.delta(value)}</span>;
}

export function Section({ id, title, action, children, className }: { id: string; title: string; action?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section aria-labelledby={id} className={cn("flex flex-col gap-3", className)}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 id={id} className="text-2xl">
          {title}
        </h2>
        {action}
      </div>
      {children}
    </section>
  );
}

export function Detail<T>({
  query,
  notFound,
  back,
  children,
}: {
  query: UseQueryResult<T>;
  notFound: string;
  back: { to: string; label: string };
  children: (data: T) => ReactNode;
}) {
  if (query.error instanceof ApiError && query.error.status === 404) return <Missing title={notFound} back={back} />;
  if (query.data !== undefined) return children(query.data);
  if (query.isError && !query.isFetching) return <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />;
  return <Skeleton className="h-96" />;
}

function Missing({ title, back }: { title: string; back: { to: string; label: string } }) {
  useTitle(title);
  return (
    <>
      <BackLink {...back} />
      <EmptyState titleAs="h1" title={title} />
    </>
  );
}

export function BackLink({ to, label }: { to: string; label: string }) {
  return (
    <Link to={to} className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft aria-hidden className="size-4" /> {label}
    </Link>
  );
}

export function positiveInt(value: string | null) {
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : undefined;
}

export function useFilters() {
  const [params, setParams] = useSearchParams();
  const update = (changes: Record<string, string | number | undefined>) =>
    setParams(
      (p) => {
        const next = new URLSearchParams(p);
        for (const [key, value] of Object.entries(changes)) {
          if (value === undefined || value === "") next.delete(key);
          else next.set(key, String(value));
        }
        return next;
      },
      { replace: true },
    );
  return [params, update] as const;
}
