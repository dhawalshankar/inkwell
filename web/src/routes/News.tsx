import { Pin } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { useNews, type NewsMatch, type NewsPost, type NewsRecap, type NewsResponse } from "../api/content";
import { decisionHint } from "../features/DecisionHint";
import { Markdown } from "../features/Markdown";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatDay, formatDayRange } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Badge, Card, CardBody, EmptyState, Query, Select, Skeleton } from "../ui";

const t = de.news;

function positiveInt(value: string | null) {
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : undefined;
}

function NewsSkeleton() {
  return (
    <div aria-busy className="space-y-4">
      <span className="sr-only">{de.common.loading}</span>
      {Array.from({ length: 3 }, (_, i) => (
        <Skeleton key={i} className="h-40 w-full" />
      ))}
    </div>
  );
}

export function PostCard({ post, headingLevel = 3 }: { post: NewsPost; headingLevel?: 2 | 3 }) {
  const H = `h${headingLevel}` as const;
  const date = formatDay(post.publishedAt);
  return (
    <Card>
      <article aria-labelledby={`post-${post.id}`}>
        <CardBody className="space-y-3">
          <div className="flex flex-wrap items-center gap-2 text-xs text-muted">
            {post.pinned && (
              <Badge tone="accent">
                <Pin aria-hidden className="size-3" />
                {t.pinned}
              </Badge>
            )}
            {date && <time dateTime={post.publishedAt}>{t.published(date)}</time>}
          </div>
          <H id={`post-${post.id}`} className="text-xl">
            <Link to={`/news/${post.slug}`} className="text-text no-underline hover:underline">
              {post.title}
            </Link>
          </H>
          <Markdown source={post.body} />
        </CardBody>
      </article>
    </Card>
  );
}

function MatchRow({ m, headline }: { m: NewsMatch; headline: boolean }) {
  const hint = decisionHint(m.decidedBy) ?? (m.awarded ? t.awarded : undefined);
  return (
    <li>
      <Link
        to={`/match/${m.id}`}
        aria-label={`${m.teamA} ${m.winsA}:${m.winsB} ${m.teamB}${hint ? ` (${hint})` : ""}`}
        className={cn(
          "grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-3 rounded-lg px-2 py-1.5 text-sm text-text no-underline",
          "hover:bg-surface-2/60 focus-visible:outline-2 focus-visible:outline-accent",
          headline && "bg-surface-2/60",
        )}
      >
        <span className="flex min-w-0 items-center gap-2">
          <TeamCrest slug={m.slugA} name={m.teamA} className="size-6" />
          <span className={cn("truncate", m.winner === "A" && "font-semibold")}>{m.teamA}</span>
        </span>
        <span className="flex flex-col items-center">
          <span className="font-display text-base font-semibold tabular-nums">
            {m.winsA}:{m.winsB}
          </span>
          {hint && <span className="text-[0.7rem] whitespace-nowrap text-muted">{hint}</span>}
        </span>
        <span className="flex min-w-0 flex-row-reverse items-center gap-2 text-right">
          <TeamCrest slug={m.slugB} name={m.teamB} className="size-6" />
          <span className={cn("truncate", m.winner === "B" && "font-semibold")}>{m.teamB}</span>
        </span>
      </Link>
    </li>
  );
}

function RecapCard({ recap }: { recap: NewsRecap }) {
  const range = formatDayRange(recap.dateFrom, recap.dateTo);
  const divisions = [...new Set(recap.matches.map((m) => m.divisionNo))].sort((a, b) => a - b);
  const level = de.levels(recap.matches[0]?.dach2027);
  return (
    <Card>
      <article aria-labelledby={`recap-${recap.matchdayId}`}>
        <CardBody className="space-y-3">
          <div className="flex flex-wrap items-center gap-2 text-xs text-muted">
            {range && <span className="tabular-nums">{range}</span>}
            <Badge>{t.played(recap.matches.length, recap.scheduled)}</Badge>
            {recap.draws > 0 && <Badge tone="steel">{t.draws(recap.draws)}</Badge>}
          </div>
          <h3 id={`recap-${recap.matchdayId}`} className="text-xl">
            {recap.headline}
          </h3>
          <p className="text-muted">{recap.intro}</p>
          {divisions.map((d) => (
            <section key={d} aria-label={level.name(d)}>
              {divisions.length > 1 && <h4 className="mb-1 px-2 text-xs font-medium text-muted">{level.name(d)}</h4>}
              <ul className="space-y-0.5">
                {recap.matches
                  .filter((m) => m.divisionNo === d)
                  .map((m) => (
                    <MatchRow key={m.id} m={m} headline={m.id === recap.headlineMatchId} />
                  ))}
              </ul>
            </section>
          ))}
        </CardBody>
      </article>
    </Card>
  );
}

function NewsBody({ data }: { data: NewsResponse }) {
  if (data.season === null && data.posts.length === 0) return <EmptyState title={t.noSeason} />;
  if (data.items.length === 0 && data.posts.length === 0) return <EmptyState title={t.empty} />;
  return (
    <div className={cn("grid grid-cols-1 items-start gap-8", data.posts.length > 0 && "lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]")}>
      {data.posts.length > 0 && (
        <section aria-labelledby="posts" className="space-y-4 lg:col-start-2 lg:row-start-1">
          <h2 id="posts" className="text-2xl">
            {t.posts}
          </h2>
          {data.posts.map((p) => (
            <PostCard key={p.id} post={p} />
          ))}
        </section>
      )}
      <section aria-labelledby="recaps" className="space-y-4 lg:col-start-1 lg:row-start-1">
        <h2 id="recaps" className="text-2xl">
          {t.recaps}
        </h2>
        {data.items.length === 0 ? (
          <p className="text-muted">{t.noRecaps}</p>
        ) : (
          data.items.map((r) => <RecapCard key={r.matchdayId} recap={r} />)
        )}
      </section>
    </div>
  );
}

export default function NewsPage() {
  useTitle(t.title);
  const [params, setParams] = useSearchParams();
  const season = positiveInt(params.get("saison"));
  const query = useNews(season);
  const data = query.data;
  const options = data?.seasonOptions ?? [];
  return (
    <>
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-3xl">{t.title}</h1>
          <p className="mt-2 max-w-xl text-muted">{t.intro}</p>
        </div>
        {options.length > 1 && data?.season != null && (
          <Select
            label={t.season}
            value={String(data.season)}
            onValueChange={(v) => {
              const id = Number(v);
              setParams(options.find((o) => o.id === id)?.current ? {} : { saison: String(id) }, { replace: true });
            }}
            options={options.map((o) => ({ value: String(o.id), label: o.name }))}
          />
        )}
      </div>
      <Query query={query} loading={<NewsSkeleton />}>
        {(d) => <NewsBody data={d} />}
      </Query>
    </>
  );
}
