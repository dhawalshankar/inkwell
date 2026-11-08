import { Link } from "react-router";
import { useCommunityEvents, type EventItem, type EventsResponse } from "../../api/community";
import { ExternalLink } from "../../features/ExternalLink";
import { CategoryBadge, CommunityHeader, positiveInt, useFilters } from "../../features/community/parts";
import { de } from "../../i18n/de";
import { formatMatchDate } from "../../lib/format";
import { useTitle } from "../../lib/useTitle";
import { Badge, Button, Card, EmptyState, Query, Select, Skeleton } from "../../ui";

const t = de.community;
const all = "alle";

export default function Termine() {
  useTitle(t.events.title);
  const [params, update] = useFilters();
  const query = useCommunityEvents();
  const store = positiveInt(params.get("laden"));
  const category = params.get("kategorie") ?? undefined;
  const past = params.get("ansicht") === "vergangen";
  const data = query.data;
  const stores = [...(data?.stores ?? [])].sort((a, b) => a.name.localeCompare(b.name, "de"));
  return (
    <>
      <CommunityHeader title={t.events.title} intro={t.events.intro} />
      {data && data.events.length > 0 && (
        <Card className="mb-6 flex flex-wrap items-end gap-4 p-4">
          <div role="group" aria-label={t.events.viewLabel} className="flex gap-1 rounded-full border border-border bg-surface p-1">
            {[
              { value: false, label: t.events.upcoming },
              { value: true, label: t.events.past },
            ].map((o) => (
              <Button
                key={o.label}
                size="sm"
                variant={past === o.value ? "primary" : "ghost"}
                aria-pressed={past === o.value}
                onClick={() => update({ ansicht: o.value ? "vergangen" : undefined })}
              >
                {o.label}
              </Button>
            ))}
          </div>
          <Select
            label={t.events.store}
            value={store && stores.some((s) => s.id === store) ? String(store) : all}
            onValueChange={(v) => update({ laden: v === all ? undefined : v })}
            options={[{ value: all, label: t.events.allStores }, ...stores.map((s) => ({ value: String(s.id), label: `${s.name} (${s.city})` }))]}
            className="min-w-56"
          />
          <Select
            label={t.events.category}
            value={category && category in t.categories ? category : all}
            onValueChange={(v) => update({ kategorie: v === all ? undefined : v })}
            options={[
              { value: all, label: t.categories.all },
              ...Object.entries(t.categories)
                .filter(([k]) => k !== "all")
                .map(([value, label]) => ({ value, label })),
            ]}
          />
        </Card>
      )}
      <Query query={query} loading={<Skeleton className="h-96" />}>
        {(d) => <EventList data={d} store={store} category={category} past={past} onReset={() => update({ laden: undefined, kategorie: undefined })} />}
      </Query>
    </>
  );
}

function EventList({ data, store, category, past, onReset }: { data: EventsResponse; store?: number; category?: string; past: boolean; onReset: () => void }) {
  const now = Date.now();
  const list = data.events.filter(
    (e) => (store === undefined || e.store.id === store) && (category === undefined || e.category === category) && Date.parse(e.date) < now === past,
  );
  if (past) list.reverse();
  if (!data.enabled) return <EmptyState title={t.disabled} />;
  if (list.length === 0) {
    return (
      <EmptyState title={past ? t.events.noPast : t.events.noUpcoming}>
        {(store !== undefined || category !== undefined) && (
          <Button variant="secondary" onClick={onReset}>
            {t.events.reset}
          </Button>
        )}
      </EmptyState>
    );
  }
  return (
    <ul className="frame divide-y divide-divider bg-surface px-5">
      {list.map((e) => (
        <EventRow key={e.id} event={e} past={past} />
      ))}
    </ul>
  );
}

export function EventRow({ event: e, past, showStore = true }: { event: EventItem; past: boolean; showStore?: boolean }) {
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 py-3">
      <span className="w-36 shrink-0 text-sm text-muted tabular-nums">{formatMatchDate(e.date)}</span>
      <div className="min-w-0 flex-1 basis-56">
        <p className="flex flex-wrap items-center gap-2">
          <Link to={`/community/events/${e.id}`} className="font-medium break-words">
            {e.name}
          </Link>
          <CategoryBadge category={e.category} />
          {!e.counted && <Badge tone="steel">{t.events.notCounted}</Badge>}
        </p>
        <p className="text-xs text-muted">
          {[
            showStore ? `${e.store.name} · ${e.store.city}` : null,
            e.format,
            past ? (e.players > 0 ? t.events.field(e.players) : null) : e.capacity !== null ? t.events.seats(e.capacity) : null,
            past && e.winner ? t.events.winner(e.winner) : null,
          ]
            .filter(Boolean)
            .join(" · ")}
        </p>
      </div>
      {!past && e.signupUrl && <ExternalLink href={e.signupUrl} label={t.events.signup} />}
    </li>
  );
}
