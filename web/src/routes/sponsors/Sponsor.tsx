import { ArrowLeft } from "lucide-react";
import { Link, useParams } from "react-router";
import { ApiError } from "../../api/client";
import { useSponsor } from "../../api/sponsors";
import { ExternalLink } from "../../features/ExternalLink";
import { Markdown } from "../../features/Markdown";
import { de } from "../../i18n/de";
import { useTitle } from "../../lib/useTitle";
import { Badge, EmptyState, ErrorState, Skeleton } from "../../ui";
import { SponsorLogo } from "./Sponsors";

const t = de.sponsors;

function BackLink() {
  return (
    <Link to="/sponsoren" className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft className="size-4" /> {t.back}
    </Link>
  );
}

// Sponsor is /sponsoren/:slug.
export default function Sponsor() {
  const { slug } = useParams();
  const query = useSponsor(slug);
  const missing = query.error instanceof ApiError && query.error.status === 404;
  const s = query.data;
  useTitle(missing ? t.notFound : s?.name);
  if (missing) {
    return (
      <>
        <BackLink />
        <EmptyState titleAs="h1" title={t.notFound} />
      </>
    );
  }
  if (s) {
    return (
      <div className="max-w-3xl">
        <BackLink />
        <article className="flex flex-col gap-5">
          <div className="flex flex-wrap items-center gap-5">
            <SponsorLogo sponsor={s} className="h-24 w-40 shrink-0" />
            <div className="flex min-w-0 flex-col gap-2">
              <Badge tone="warning" className="self-start">
                {t.tiers[s.tier]}
              </Badge>
              <h1 className="text-4xl break-words">{s.name}</h1>
              {s.tagline && <p className="text-muted">{s.tagline}</p>}
            </div>
          </div>
          {s.description && <Markdown source={s.description} />}
          {s.url && (
            <div>
              <ExternalLink href={s.url} label={t.website} primary />
            </div>
          )}
        </article>
      </div>
    );
  }
  if (query.isError && !query.isFetching) return <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />;
  return <Skeleton className="h-96" />;
}
