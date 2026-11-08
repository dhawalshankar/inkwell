import { usePage } from "../api/content";
import { ContactForm } from "../features/ContactForm";
import { Markdown } from "../features/Markdown";
import { de } from "../i18n/de";
import { formatDay } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import type { PageSlug } from "../shell/nav";
import { EmptyState, Query, Skeleton } from "../ui";

const t = de.pages;

function PageSkeleton() {
  return (
    <div aria-busy className="space-y-3">
      <span className="sr-only">{de.common.loading}</span>
      {Array.from({ length: 5 }, (_, i) => (
        <Skeleton key={i} className="h-5 w-full" />
      ))}
    </div>
  );
}

// ContentPage is a static page: the title is fixed here, so it shows at once;
// the text is Markdown from the API, written by the league.
export default function ContentPage({ slug }: { slug: PageSlug }) {
  const title = t.titles[slug];
  useTitle(title);
  const query = usePage(slug);
  return (
    <article className="max-w-3xl">
      <h1 className="mb-6 text-3xl">{title}</h1>
      <Query query={query} loading={<PageSkeleton />}>
        {(page) => {
          const updated = page.updatedAt ? formatDay(page.updatedAt) : null;
          if (page.body.trim() === "") return <EmptyState title={t.soon} />;
          return (
            <>
              <Markdown source={page.body} />
              {updated && <p className="mt-8 text-sm text-muted">{t.updated(updated)}</p>}
            </>
          );
        }}
      </Query>
      {slug === "mitmachen" && (
        <div className="mt-10">
          <ContactForm />
        </div>
      )}
    </article>
  );
}
