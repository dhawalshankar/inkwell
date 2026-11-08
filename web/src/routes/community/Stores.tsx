import { useMemo } from "react";
import { Link } from "react-router";
import { useCommunityStores, type StoreListItem } from "../../api/community";
import { MapConsent } from "../../features/community/MapConsent";
import { CommunityHeader, Section, useFilters } from "../../features/community/parts";
import type { MapStore } from "../../features/community/StoreMap";
import { de } from "../../i18n/de";
import { fold } from "../../lib/fold";
import { useTitle } from "../../lib/useTitle";
import { Button, Card, EmptyState, Query, SearchField, Select, Skeleton } from "../../ui";

const t = de.community.stores;
const all = "alle";

export default function Stores() {
  useTitle(t.title);
  const [params, update] = useFilters();
  const query = useCommunityStores();
  const q = params.get("q") ?? "";
  const state = params.get("land") ?? undefined;
  const data = query.data;
  const list = useMemo(() => {
    const words = fold(q).split(/\s+/).filter(Boolean);
    return (data?.stores ?? []).filter(
      (s) => (state === undefined || s.state === state) && words.every((w) => fold(`${s.name} ${s.city} ${s.address ?? ""}`).includes(w)),
    );
  }, [data, q, state]);
  const onMap = useMemo<MapStore[]>(
    () => list.filter((s) => s.lat !== null && s.lng !== null).map((s) => ({ id: s.id, name: s.name, city: s.city, lat: s.lat!, lng: s.lng! })),
    [list],
  );
  return (
    <>
      <CommunityHeader title={t.title} intro={t.intro} />
      {data && data.stores.length > 0 && (
        <Card className="mb-6 flex flex-wrap items-end gap-4 p-4">
          <SearchField label={t.search} value={q} onValueChange={(v) => update({ q: v })} placeholder={t.searchPlaceholder} className="min-w-0 flex-1 basis-56" />
          {data.states.length > 1 && (
            <Select
              label={t.state}
              value={state && data.states.includes(state) ? state : all}
              onValueChange={(v) => update({ land: v === all ? undefined : v })}
              options={[{ value: all, label: t.allStates }, ...data.states.map((s) => ({ value: s, label: s }))]}
            />
          )}
        </Card>
      )}
      <Query query={query} loading={<Skeleton className="h-96" />}>
        {(d) =>
          d.stores.length === 0 ? (
            <EmptyState title={t.none} />
          ) : list.length === 0 ? (
            <EmptyState title={t.empty}>
              <Button variant="secondary" onClick={() => update({ q: undefined, land: undefined })}>
                {t.reset}
              </Button>
            </EmptyState>
          ) : (
            <div className="grid items-start gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)]">
              <Section id="store-list" title={t.count(list.length)}>
                <ul className="grid gap-2">
                  {list.map((s) => (
                    <StoreItem key={s.id} store={s} />
                  ))}
                </ul>
              </Section>
              <Section id="store-map" title={de.community.map.title} className="lg:sticky lg:top-20">
                <MapConsent stores={onMap} />
              </Section>
            </div>
          )
        }
      </Query>
    </>
  );
}

function StoreItem({ store: s }: { store: StoreListItem }) {
  return (
    <li>
      <Link
        to={`/community/stores/${s.id}`}
        className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 rounded-lg border border-border bg-surface px-4 py-3 text-text no-underline transition-colors duration-150 hover:bg-surface-2/60"
      >
        <span className="min-w-0">
          <span className="block font-medium break-words">{s.name}</span>
          <span className="block text-xs text-muted">{[s.address, s.city, s.state].filter(Boolean).join(" · ")}</span>
        </span>
        <span className="text-sm text-muted tabular-nums">{t.events(s.events)}</span>
      </Link>
    </li>
  );
}
