import { Link } from "react-router";
import { useContests, type PublicContest } from "../../api/contests";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { useTitle } from "../../lib/useTitle";
import { Badge, Button, EmptyState, Query, Skeleton } from "../../ui";

const t = de.contests;

export function PhaseBadge({ phase }: { phase: PublicContest["phase"] }) {
  const tone = phase === "open" ? "success" : phase === "drawn" ? "amethyst" : "neutral";
  return <Badge tone={tone}>{t.phases[phase]}</Badge>;
}

export function contestWhen(c: PublicContest) {
  const end = formatDateTime(c.endsAt) ?? "";
  return c.phase === "open" || c.phase === "upcoming" ? t.until(end) : t.ended(end);
}

function ContestCard({ contest: c, featured }: { contest: PublicContest; featured: boolean }) {
  const id = `contest-${c.slug}`;
  return (
    <article aria-labelledby={id} className={featured ? "frame-strong flex flex-col gap-3 bg-surface p-5" : "frame flex flex-col gap-3 bg-surface p-5"}>
      <div className="flex flex-wrap items-center gap-2">
        <PhaseBadge phase={c.phase} />
        <span className="text-sm text-muted tabular-nums">{contestWhen(c)}</span>
      </div>
      <h3 id={id} className="text-2xl break-words">
        <Link to={`/gewinnspiel/${c.slug}`}>{c.title}</Link>
      </h3>
      {c.prize && (
        <p className="text-sm">
          <span className="label-caps text-muted">{t.prize}</span> {c.prize}
        </p>
      )}
      <div className="mt-auto">
        <Button asChild variant={featured ? "primary" : "secondary"} size="sm">
          <Link to={`/gewinnspiel/${c.slug}`} aria-label={`${featured ? t.takePart : t.details}: ${c.title}`}>
            {featured ? t.takePart : t.details}
          </Link>
        </Button>
      </div>
    </article>
  );
}

// Contests is /gewinnspiel: the open giveaways and the past ones.
export default function Contests() {
  useTitle(t.title);
  const query = useContests();
  return (
    <div className="flex flex-col gap-8">
      <header className="flex flex-col gap-2">
        <h1 className="text-4xl">{t.title}</h1>
        <p className="max-w-prose text-muted">{t.intro}</p>
      </header>
      <Query query={query} loading={<Skeleton className="h-48" />}>
        {(list) => {
          const open = list.filter((c) => c.phase === "open");
          const past = list.filter((c) => c.phase !== "open");
          return (
            <>
              <section aria-labelledby="contests-open" className="flex flex-col gap-4">
                <h2 id="contests-open" className="text-2xl">
                  {t.open}
                </h2>
                {open.length === 0 ? (
                  <EmptyState title={t.noOpen} />
                ) : (
                  <div className="grid gap-4 md:grid-cols-2">
                    {open.map((c) => (
                      <ContestCard key={c.id} contest={c} featured />
                    ))}
                  </div>
                )}
              </section>
              <section aria-labelledby="contests-past" className="flex flex-col gap-4">
                <h2 id="contests-past" className="text-2xl">
                  {t.past}
                </h2>
                {past.length === 0 ? (
                  <p className="text-sm text-muted">{t.noPast}</p>
                ) : (
                  <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
                    {past.map((c) => (
                      <ContestCard key={c.id} contest={c} featured={false} />
                    ))}
                  </div>
                )}
              </section>
            </>
          );
        }}
      </Query>
    </div>
  );
}
