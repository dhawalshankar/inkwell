import { Link, useParams } from "react-router";
import { useCommunityPlayer, type PlayerDetail } from "../../api/community";
import { BackLink, CategoryBadge, CommunityHeader, Delta, Detail, Section, TierBadge, useFilters } from "../../features/community/parts";
import { de } from "../../i18n/de";
import { formatShortDay } from "../../lib/format";
import { useTitle } from "../../lib/useTitle";
import { Badge, Card, EmptyState, Select, StatTile, Table, TD, TH, TR } from "../../ui";

const t = de.community;
const p = t.player;

export default function Spieler() {
  const { id } = useParams();
  const [params, update] = useFilters();
  const season = params.get("saison") ?? undefined;
  const query = useCommunityPlayer(id, season);
  return (
    <Detail query={query} notFound={p.notFound} back={{ to: "/community", label: p.back }}>
      {(d) => <PlayerView data={d} season={season} onSeason={(v) => update({ saison: v })} />}
    </Detail>
  );
}

function PlayerView({ data, season, onSeason }: { data: PlayerDetail; season?: string; onSeason: (v: string | undefined) => void }) {
  useTitle(data.player.name);
  const r = data.rating;
  const league = data.player.league;
  return (
    <>
      <BackLink to="/community" label={p.back} />
      <CommunityHeader title={data.player.name}>
        {data.seasons.length > 0 && (
          <Select
            label={p.season}
            value={season ?? "all"}
            onValueChange={(v) => onSeason(v === "all" ? undefined : v)}
            options={[{ value: "all", label: p.allSeasons }, ...data.seasons.map((s) => ({ value: String(s.setNumber), label: s.name }))]}
          />
        )}
      </CommunityHeader>
      <div className="mb-6 flex flex-wrap items-center gap-3">
        <TierBadge tier={r.tier} />
        {league && (
          <Link to={`/player/${league.slug}`} className="text-sm">
            {t.leagueLink(league.name)}
          </Link>
        )}
        {r.homeStoreId !== null && (
          <span className="text-sm text-muted">
            {p.home}: <Link to={`/community/stores/${r.homeStoreId}`}>{r.homeStore}</Link>
          </span>
        )}
      </div>
      <dl className="mb-8 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
        <StatTile label={p.elo} value={t.elo(r.elo)} />
        <StatTile label={p.rank} value={p.rankOf(r.rank, r.totalRanked)} />
        <StatTile label={p.events} value={r.eventsPlayed} />
        <StatTile label={p.record} value={t.record(r.wins, r.losses, r.draws)} hint={t.recordLabel(r.wins, r.losses, r.draws)} />
        <StatTile label={p.winrate} value={p.percent(r.winrate)} />
        <StatTile label={p.peak} value={t.elo(r.peakElo)} />
      </dl>
      <div className="flex flex-col gap-10">
        {data.chart.length > 1 && (
          <Section id="chart" title={p.chart}>
            <RatingChart points={data.chart.map((c) => c.elo)} />
            <p className="text-xs text-muted">{p.streak(data.advanced.bestStreak)}</p>
          </Section>
        )}
        <div className="grid items-start gap-8 lg:grid-cols-2">
          {data.categories.length > 0 && (
            <Section id="categories" title={p.categories}>
              <Card className="overflow-hidden">
                <Table>
                  <thead>
                    <tr>
                      <TH align="left">{t.ranking.category}</TH>
                      <TH>{p.elo}</TH>
                      <TH>{p.rank}</TH>
                      <TH>{p.events}</TH>
                      <TH className="max-sm:hidden">{t.ranking.recordCol}</TH>
                    </tr>
                  </thead>
                  <tbody>
                    {data.categories.map((c) => (
                      <TR key={c.key}>
                        <TD align="left">
                          <CategoryBadge category={c.key} />
                        </TD>
                        <TD className="font-semibold">{t.elo(c.elo)}</TD>
                        <TD>{c.rank}</TD>
                        <TD>{c.events}</TD>
                        <TD className="max-sm:hidden">{t.record(c.wins, c.losses, c.draws)}</TD>
                      </TR>
                    ))}
                  </tbody>
                </Table>
              </Card>
            </Section>
          )}
          <Section id="places" title={p.places}>
            <dl className="grid grid-cols-3 gap-3 sm:grid-cols-6">
              {(Object.keys(p.placeLabels) as (keyof typeof p.placeLabels)[]).map((k) => (
                <StatTile key={k} label={p.placeLabels[k]} value={data.placeDist[k]} />
              ))}
              <StatTile label={p.avgPlaceLabel} value={p.avgPlace(data.placeDist.avgPlace)} />
            </dl>
          </Section>
        </div>
        <Section id="history" title={p.history}>
          {data.history.length === 0 ? (
            <EmptyState title={p.noHistory} />
          ) : (
            <Card className="overflow-hidden">
              <Table>
                <thead>
                  <tr>
                    <TH align="left">{p.dateCol}</TH>
                    <TH align="left">{p.eventCol}</TH>
                    <TH>{p.placeCol}</TH>
                    <TH className="max-sm:hidden">{p.recordCol}</TH>
                    <TH>{p.deltaCol}</TH>
                  </tr>
                </thead>
                <tbody>
                  {data.history.map((h) => (
                    <TR key={h.eventId}>
                      <TD align="left">{formatShortDay(h.date)}</TD>
                      <TD align="left" wrap>
                        <Link to={`/community/events/${h.eventId}`} className="font-medium">
                          {h.eventName}
                        </Link>
                        <span className="block text-xs text-muted">{h.store}</span>
                        {!h.counted && <Badge tone="steel">{p.notCounted}</Badge>}
                      </TD>
                      <TD>{p.place(h.place, h.field)}</TD>
                      <TD className="max-sm:hidden">{t.record(h.wins, h.losses, h.draws)}</TD>
                      <TD>
                        <Delta value={h.delta} />
                      </TD>
                    </TR>
                  ))}
                </tbody>
              </Table>
            </Card>
          )}
        </Section>
      </div>
    </>
  );
}

function RatingChart({ points }: { points: number[] }) {
  const w = 600;
  const h = 160;
  const pad = 8;
  const lo = Math.min(...points);
  const hi = Math.max(...points);
  const span = Math.max(hi - lo, 1);
  const xy = points.map((v, i) => [pad + (i * (w - 2 * pad)) / (points.length - 1), h - pad - ((v - lo) * (h - 2 * pad)) / span]);
  return (
    <svg
      role="img"
      aria-label={p.chartLabel(points[0], points[points.length - 1], points.length)}
      viewBox={`0 0 ${w} ${h}`}
      className="frame h-40 w-full bg-surface"
      preserveAspectRatio="none"
    >
      <polyline fill="none" stroke="var(--accent)" strokeWidth="2.5" vectorEffect="non-scaling-stroke" points={xy.map((c) => c.join(",")).join(" ")} />
    </svg>
  );
}
