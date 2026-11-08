import { ArrowLeft, Pin } from "lucide-react";
import { Link, useParams } from "react-router";
import { ApiError } from "../api/client";
import { useNewsPost, type NewsPostResponse } from "../api/content";
import { Markdown } from "../features/Markdown";
import { de } from "../i18n/de";
import { formatDay } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Badge, EmptyState, ErrorState, Skeleton } from "../ui";

const t = de.news;

function BackLink() {
  return (
    <Link to="/news" className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft className="size-4" /> {t.back}
    </Link>
  );
}

function PostView({ post }: { post: NewsPostResponse }) {
  const date = formatDay(post.publishedAt);
  return (
    <article className="max-w-3xl">
      <BackLink />
      <div className="mb-2 flex flex-wrap items-center gap-2 text-sm text-muted">
        {post.pinned && (
          <Badge tone="accent">
            <Pin aria-hidden className="size-3" />
            {t.pinned}
          </Badge>
        )}
        {date && <time dateTime={post.publishedAt}>{t.published(date)}</time>}
        {post.seasonName && <span>{t.inSeason(post.seasonName)}</span>}
      </div>
      <h1 className="mb-6 text-3xl">{post.title}</h1>
      <Markdown source={post.body} />
    </article>
  );
}

export default function NewsPost() {
  const { slug = "" } = useParams();
  const query = useNewsPost(slug);
  const post = query.data;
  const missing = query.error instanceof ApiError && query.error.status === 404;
  useTitle(missing ? t.notFound : post?.title);
  if (post) return <PostView post={post} />;
  if (missing) {
    return (
      <>
        <BackLink />
        <EmptyState titleAs="h1" title={t.notFound} />
      </>
    );
  }
  if (query.isError && !query.isFetching) return <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />;
  return (
    <div aria-busy className="max-w-3xl space-y-3">
      <span className="sr-only">{de.common.loading}</span>
      <Skeleton className="h-9 w-2/3" />
      {Array.from({ length: 4 }, (_, i) => (
        <Skeleton key={i} className="h-5 w-full" />
      ))}
    </div>
  );
}
