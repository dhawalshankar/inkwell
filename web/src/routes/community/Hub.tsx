import { useEffect, useState } from "react";
import { Link } from "react-router";
import { useCommunityStores, useRankings, useUpcoming, type RankingsResponse, type UpcomingEvent } from "../../api/community";
import { CategoryBadge, CommunityHeader, PlayerName, Section, TierBadge, useFilters } from "../../features/community/parts";
import { de } from "../../i18n/de";
import { formatMatchDate } from "../../lib/format";
import { useTitle } from "../../lib/useTitle";
import { Button, Card, EmptyState, Query, SearchField, Select, Skeleton, StatTile, Table, TD, TH, TR } from "../../ui";

const t = de.community;
const minOptions = [0, 1, 3, 5, 10];

export default function Hub() {
  useTitle(t.title);
  const [params, update] = useFilters();
  const category = params.get("kategorie") ?? "all";
  const season = category === "all" ? (params.get("saison") ?? "all") : "all";
  const minEvents = minOptions.includes(Number(params.get("min"))) ? Number(params.get("min")) : 0;
  const active = params.get("aktiv") === "1";
  const q = params.get("q") ?? "";
  const rankings = useRankings({ category, season, minEvents, q, active });
  const data = rankings.data;

  if (data && !data.enabled) {
    return (
      <>
        <CommunityHeader title={t.title} intro={t.intro} />
        <EmptyState title={t.disabled}>
          <p>{t.disabledHint}</p>
        </EmptyState>
      </>
    );
  }
  return (
    <>
      <CommunityHeader title={t.title} intro={t.intro} />
      <div className="flex flex-col gap-10">
        {data && (
          <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <StatTile label={t.summary.players} value={data.summary.players} />
            <StatTile label={t.summary.events} value={data.summary.events} />
            <StatTile label={t.summary.stores} value={data.summary.stores} />
            <StatTile label={t.summary.results} value={data.summary.results} />
          </dl>
        )}
        <Upcoming />
        <Section id="ranking" title={t.hub.rankingTitle}>
          <p className="max-w-prose text-sm text-muted">{t.hub.rankingIntro}</p>
          <Filters data={data} category={category} season={season} minEvents={minEvents} active={active} q={q} update={update} />
          <Query query={rankings} loading={<Skeleton className="h-96" />}>
            {(d) => <RankingTable data={d} onReset={() => update({ kategorie: undefined, saison: undefined, min: undefined, aktiv: undefined, q: undefined })} />}
          </Query>
        </Section>
        <StoresTeaser />
      </div>
    </>
  );
}

type FilterProps = {
  data?: RankingsResponse;
  category: string;
  season: string;
  minEvents: number;
  active: boolean;
  q: string;
  update: (changes: Record<string, string | number | undefined>) => void;
};

function Filters({ data, category, season, minEvents, active, q, update }: FilterProps) {
  const [text, setText] = useState(q);
  useEffect(() => setText(q), [q]);
  useEffect(() => {
    if (text === q) return;
    const timer = setTimeout(() => update({ q: text.trim() || undefined }), 250);
    return () => clearTimeout(timer);
  }, [text, q, update]);
  const categories = data?.categories ?? [];
  const seasons = data?.seasons ?? [];
  return (
    <Card className="flex flex-wrap items-end gap-4 p-4">
      <SearchField label={t.ranking.search} value={text} onValueChange={setText} placeholder={t.ranking.searchPlaceholder} className="min-w-0 flex-1 basis-48" />
      {categories.length > 0 && (
        <Select
          label={t.ranking.category}
          value={category}
          onValueChange={(v) => update({ kategorie: v === "all" ? undefined : v, saison: undefined })}
          options={categories.map((c) => ({ value: c.key, label: c.key === "all" ? t.categories.all : c.label }))}
        />
      )}
      {category === "all" && seasons.length > 0 && (
        <Select
          label={t.ranking.season}
          value={season}
          onValueChange={(v) => update({ saison: v === "all" ? undefined : v })}
          options={[{ value: "all", label: t.ranking.allSeasons }, ...[...seasons].reverse().map((s) => ({ value: String(s.setNumber), label: s.name }))]}
        />
      )}
      <Select
        label={t.ranking.minEvents}
        value={String(minEvents)}
        onValueChange={(v) => update({ min: v === "0" ? undefined : v })}
        options={minOptions.map((n) => ({ value: String(n), label: t.ranking.minOption(n) }))}
        className="min-w-32"
      />
      <label className="flex h-11 items-center gap-2 text-sm">
        <input type="checkbox" className="size-5 accent-[var(--accent)]" checked={active} onChange={(e) => update({ aktiv: e.target.checked ? "1" : undefined })} />
        {t.ranking.active}
      </label>
    </Card>
  );
}

function RankingTable({ data, onReset }: { data: RankingsResponse; onReset: () => void }) {
  const r = t.ranking;
  if (data.rankings.length === 0) {
    return data.summary.players === 0 ? (
      <EmptyState title={r.noResults} />
    ) : (
      <EmptyState title={r.empty}>
        <Button variant="secondary" onClick={onReset}>
          {r.reset}
        </Button>
      </EmptyState>
    );
  }
  return (
    <>
      <p aria-live="polite" className="text-sm text-muted">
        {r.count(data.rankings.length, data.total)}
      </p>
      <Card className="overflow-hidden">
        <Table>
          <thead>
            <tr>
              <TH>{r.rankCol}</TH>
              <TH align="left">{r.nameCol}</TH>
              <TH>{r.eloCol}</TH>
              <TH className="max-sm:hidden">{r.eventsCol}</TH>
              <TH className="max-sm:hidden">{r.recordCol}</TH>
              <TH align="left" className="max-lg:hidden">
                {r.homeCol}
              </TH>
            </tr>
          </thead>
          <tbody>
            {data.rankings.map((row) => (
              <TR key={row.playerId}>
                <TD className="font-display font-semibold">{row.rank}</TD>
                <TD align="left" wrap>
                  <div className="flex flex-wrap items-center gap-2">
                    <PlayerName id={row.playerId} name={row.name} />
                    <TierBadge tier={row.tier} />
                  </div>
                </TD>
                <TD className="font-semibold">{t.elo(row.elo)}</TD>
                <TD className="max-sm:hidden">{row.eventsPlayed}</TD>
                <TD className="max-sm:hidden" title={t.recordLabel(row.wins, row.losses, row.draws)}>
                  {t.record(row.wins, row.losses, row.draws)}
                </TD>
                <TD align="left" className="text-muted max-lg:hidden">
                  {row.homeStoreId !== null ? <Link to={`/community/stores/${row.homeStoreId}`}>{row.homeStore}</Link> : "–"}
                </TD>
              </TR>
            ))}
          </tbody>
        </Table>
      </Card>
    </>
  );
}

export function EventLine({ event: e }: { event: UpcomingEvent }) {
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 py-3">
      <span className="w-36 shrink-0 text-sm text-muted tabular-nums">{formatMatchDate(e.date)}</span>
      <span className="min-w-0 flex-1 basis-48">
        <Link to={`/community/events/${e.id}`} className="font-medium break-words">
          {e.name}
        </Link>
        <span className="block text-xs text-muted">
          <Link to={`/community/stores/${e.store.id}`}>{e.store.name}</Link> · {e.store.city}
        </span>
      </span>
      <CategoryBadge category={e.category} />
    </li>
  );
}

function Upcoming() {
  const query = useUpcoming();
  return (
    <Section
      id="upcoming"
      title={t.hub.upcomingTitle}
      action={
        <Link to="/community/termine" className="text-sm">
          {t.hub.allEvents} →
        </Link>
      }
    >
      <Query query={query} loading={<Skeleton className="h-32" />}>
        {(d) =>
          d.events.length === 0 ? (
            <p className="text-sm text-muted">{t.hub.upcomingEmpty}</p>
          ) : (
            <ul className="frame divide-y divide-divider bg-surface px-5">
              {d.events.slice(0, 4).map((e) => (
                <EventLine key={e.id} event={e} />
              ))}
            </ul>
          )
        }
      </Query>
    </Section>
  );
}

function StoresTeaser() {
  const query = useCommunityStores();
  return (
    <Section
      id="stores"
      title={t.hub.storesTitle}
      action={
        <Link to="/community/stores" className="text-sm">
          {t.hub.allStores} →
        </Link>
      }
    >
      <Query query={query} loading={<Skeleton className="h-24" />}>
        {(d) => (
          <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
            {d.stores.slice(0, 4).map((s) => (
              <li key={s.id}>
                <Link
                  to={`/community/stores/${s.id}`}
                  className="flex flex-col rounded-lg border border-border bg-surface px-3 py-2.5 text-text no-underline hover:bg-surface-2/60"
                >
                  <span className="truncate font-medium">{s.name}</span>
                  <span className="text-xs text-muted">
                    {s.city} · {t.stores.events(s.events)}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </Query>
    </Section>
  );
}
