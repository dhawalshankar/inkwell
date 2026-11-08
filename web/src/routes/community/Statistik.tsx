import { Link } from "react-router";
import { useCommunityStats, type CommunityStats } from "../../api/community";
import { CommunityHeader, Section } from "../../features/community/parts";
import { de } from "../../i18n/de";
import { formatShortDay } from "../../lib/format";
import { useTitle } from "../../lib/useTitle";
import { EmptyState, Query, Skeleton, StatTile } from "../../ui";

const t = de.community;
const s = t.stats;

export default function Statistik() {
  useTitle(s.title);
  const query = useCommunityStats();
  return (
    <>
      <CommunityHeader title={s.title} intro={s.intro} />
      <Query query={query} loading={<Skeleton className="h-96" />}>
        {(d) => (d.summary.events === 0 ? <EmptyState title={s.noData} /> : <StatsView data={d} />)}
      </Query>
    </>
  );
}

function Bars({ rows, label }: { rows: { key: string; label: string; value: number; text?: string }[]; label: string }) {
  const max = Math.max(1, ...rows.map((r) => r.value));
  return (
    <ul aria-label={label} className="flex flex-col gap-2">
      {rows.map((r) => (
        <li key={r.key} className="grid grid-cols-[5.5rem_minmax(0,1fr)_auto] items-center gap-3 text-sm">
          <span className="truncate text-muted">{r.label}</span>
          <span className="h-2.5 overflow-hidden rounded-full bg-surface-2" aria-hidden>
            <span className="block h-full rounded-full bg-accent" style={{ width: `${(100 * r.value) / max}%` }} />
          </span>
          <span className="tabular-nums">{r.text ?? r.value}</span>
        </li>
      ))}
    </ul>
  );
}

function monthName(month: string) {
  const [y, m] = month.split("-").map(Number);
  return new Intl.DateTimeFormat("de-DE", { month: "short", year: "2-digit", timeZone: "UTC" }).format(new Date(Date.UTC(y, m - 1, 1)));
}

function StatsView({ data: d }: { data: CommunityStats }) {
  const records = d.records;
  const recordRows = (
    [
      ["topElo", records.topElo, (v: number) => t.elo(v)],
      ["topPeak", records.topPeak, (v: number) => t.elo(v)],
      ["mostEvents", records.mostEvents, (v: number) => String(v)],
      ["mostWins", records.mostWins, (v: number) => String(v)],
      ["bestWinrate", records.bestWinrate, (v: number) => s.winrate(v)],
    ] as const
  ).filter(([, r]) => r !== null);
  return (
    <div className="flex flex-col gap-10">
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
        <StatTile label={t.summary.players} value={d.summary.players} />
        <StatTile label={t.summary.events} value={d.summary.events} />
        <StatTile label={t.summary.stores} value={d.summary.stores} />
        <StatTile label={t.summary.results} value={d.summary.results} />
        <StatTile label={s.avgField} value={d.summary.avgField} />
        <StatTile label={s.medianElo} value={d.summary.medianElo} />
      </dl>
      <div className="grid items-start gap-8 lg:grid-cols-2">
        <Section id="tiers" title={s.tiers}>
          <Bars label={s.tiers} rows={d.tiers.map((x) => ({ key: x.key, label: x.label, value: x.count, text: s.tierCount(x.count, x.pct) }))} />
        </Section>
        <Section id="monthly" title={s.monthly}>
          <Bars label={s.monthly} rows={d.monthly.map((m) => ({ key: m.month, label: monthName(m.month), value: m.events }))} />
        </Section>
        <Section id="weekdays" title={s.weekdays}>
          <Bars label={s.weekdays} rows={d.weekdays.map((w) => ({ key: w.label, label: w.label, value: w.count }))} />
        </Section>
        {d.states.length > 0 && (
          <Section id="states" title={s.states}>
            <Bars label={s.states} rows={d.states.map((x) => ({ key: x.state, label: x.state, value: x.players }))} />
          </Section>
        )}
        <Section id="top-stores" title={s.topStores}>
          <ol className="frame divide-y divide-divider bg-surface px-5">
            {d.topStores.map((st) => (
              <li key={st.id} className="flex items-center justify-between gap-3 py-2.5 text-sm">
                <span className="min-w-0">
                  <Link to={`/community/stores/${st.id}`} className="font-medium">
                    {st.name}
                  </Link>
                  <span className="block text-xs text-muted">{st.city}</span>
                </span>
                <span className="tabular-nums">{t.eventsCount(st.events)}</span>
              </li>
            ))}
          </ol>
        </Section>
        <Section id="records" title={s.records}>
          <dl className="frame divide-y divide-divider bg-surface px-5">
            {recordRows.map(([key, r, format]) => (
              <div key={key} className="flex flex-wrap items-baseline justify-between gap-x-3 py-2.5 text-sm">
                <dt className="text-muted">{s.recordLabels[key]}</dt>
                <dd>
                  <Link to={`/community/spieler/${r!.playerId}`}>{r!.name}</Link> <span className="font-semibold tabular-nums">{format(r!.value)}</span>
                </dd>
              </div>
            ))}
            {records.biggestEvent && (
              <div className="flex flex-wrap items-baseline justify-between gap-x-3 py-2.5 text-sm">
                <dt className="text-muted">{s.recordLabels.biggestEvent}</dt>
                <dd>
                  <Link to={`/community/events/${records.biggestEvent.id}`}>{records.biggestEvent.name}</Link>{" "}
                  <span className="text-muted tabular-nums">
                    {formatShortDay(records.biggestEvent.date)} · {t.players(records.biggestEvent.players)}
                  </span>
                </dd>
              </div>
            )}
          </dl>
        </Section>
      </div>
      <Section id="movers" title={s.movers}>
        <div className="grid gap-6 sm:grid-cols-2">
          {(
            [
              ["movers-week", s.moversWeek, d.movers.week],
              ["movers-month", s.moversMonth, d.movers.month],
            ] as const
          ).map(([id, title, list]) => (
            <div key={id} role="region" aria-labelledby={id} className="frame bg-surface px-5 py-4">
              <h3 id={id} className="text-lg">
                {title}
              </h3>
              {list.length === 0 ? (
                <p className="mt-2 text-sm text-muted">{s.noMovers}</p>
              ) : (
                <ol className="mt-2 flex flex-col gap-1.5 text-sm">
                  {list.map((m) => (
                    <li key={m.playerId} className="flex justify-between gap-3">
                      <Link to={`/community/spieler/${m.playerId}`}>{m.name}</Link>
                      <span className="text-ink-emerald tabular-nums">{t.delta(m.delta)}</span>
                    </li>
                  ))}
                </ol>
              )}
            </div>
          ))}
        </div>
      </Section>
    </div>
  );
}
