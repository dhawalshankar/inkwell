import { Link, useParams } from "react-router";
import { useCommunityEvent, type EventDetail } from "../../api/community";
import { ExternalLink } from "../../features/ExternalLink";
import { BackLink, CategoryBadge, CommunityHeader, Delta, Detail, PlayerName, Section } from "../../features/community/parts";
import { de } from "../../i18n/de";
import { formatLongMatchDate } from "../../lib/format";
import { useTitle } from "../../lib/useTitle";
import { Card, EmptyState, StatTile, Table, TD, TH, TR } from "../../ui";

const t = de.community;

export default function Event() {
  const { id } = useParams();
  const query = useCommunityEvent(id);
  return (
    <Detail query={query} notFound={t.event.notFound} back={{ to: "/community/termine", label: t.event.back }}>
      {(d) => <EventView data={d} />}
    </Detail>
  );
}

function EventView({ data }: { data: EventDetail }) {
  const e = data.event;
  useTitle(e.name);
  const ahead = Date.parse(e.date) > Date.now();
  return (
    <>
      <BackLink to="/community/termine" label={t.event.back} />
      <CommunityHeader title={e.name} intro={formatLongMatchDate(e.date) ?? undefined}>
        {ahead && e.signupUrl && <ExternalLink href={e.signupUrl} label={t.event.signup} primary />}
      </CommunityHeader>
      <dl className="mb-8 grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div className="frame col-span-2 bg-surface px-4 py-3">
          <dt className="label-caps text-muted">{t.event.at}</dt>
          <dd className="mt-0.5 font-medium">
            <Link to={`/community/stores/${e.storeId}`}>{e.storeRef.name}</Link>
            <span className="block text-sm text-muted">{e.storeRef.city}</span>
          </dd>
        </div>
        <div className="frame bg-surface px-4 py-3">
          <dt className="label-caps text-muted">{t.event.category}</dt>
          <dd className="mt-1">
            <CategoryBadge category={e.category} />
          </dd>
        </div>
        {data.standings.length > 0 ? (
          <StatTile label={t.event.field} value={data.standings.length} />
        ) : (
          <StatTile label={t.event.format} value={e.format ?? "–"} />
        )}
      </dl>
      {!e.counted && (
        <p role="note" className="frame mb-6 bg-surface px-4 py-3 text-sm">
          {t.event.notCounted}
          {e.excludedReason && <span className="block text-muted">{e.excludedReason}</span>}
        </p>
      )}
      <Section id="standings" title={t.event.standings}>
        {data.standings.length === 0 ? (
          <EmptyState title={ahead ? t.event.upcoming : t.event.noStandings} />
        ) : (
          <Card className="overflow-hidden">
            <Table>
              <thead>
                <tr>
                  <TH>{t.event.placeCol}</TH>
                  <TH align="left">{t.event.nameCol}</TH>
                  <TH>{t.event.recordCol}</TH>
                  <TH>{t.event.pointsCol}</TH>
                  <TH className="max-sm:hidden">{t.event.deltaCol}</TH>
                  <TH className="max-sm:hidden">{t.event.rankCol}</TH>
                </tr>
              </thead>
              <tbody>
                {data.standings.map((s) => (
                  <TR key={s.playerId}>
                    <TD className="font-display font-semibold">{s.place}</TD>
                    <TD align="left" wrap>
                      <PlayerName id={s.playerId} name={s.name} erased={s.erased} />
                    </TD>
                    <TD title={t.recordLabel(s.wins, s.losses, s.draws)}>{t.record(s.wins, s.losses, s.draws)}</TD>
                    <TD className="font-semibold">{s.points}</TD>
                    <TD className="max-sm:hidden">
                      <Delta value={s.delta} />
                    </TD>
                    <TD className="text-muted max-sm:hidden">{s.rank ?? "–"}</TD>
                  </TR>
                ))}
              </tbody>
            </Table>
          </Card>
        )}
      </Section>
    </>
  );
}
