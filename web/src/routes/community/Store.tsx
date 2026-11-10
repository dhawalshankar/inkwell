import { useParams } from "react-router";
import { useCommunityStore, type StoreDetail } from "../../api/community";
import { ExternalLink } from "../../features/ExternalLink";
import { BackLink, CommunityHeader, Detail, PlayerName, Section } from "../../features/community/parts";
import { de } from "../../i18n/de";
import { useTitle } from "../../lib/useTitle";
import { Card, Table, TD, TH, TR } from "../../ui";
import { EventRow } from "./Termine";

const t = de.community;

export default function Store() {
  const { id } = useParams();
  const query = useCommunityStore(id);
  return (
    <Detail query={query} notFound={t.stores.notFound} back={{ to: "/community/stores", label: t.stores.back }}>
      {(d) => <StoreView data={d} />}
    </Detail>
  );
}

function StoreView({ data }: { data: StoreDetail }) {
  const s = data.store;
  useTitle(s.name);
  const now = Date.now();
  const upcoming = data.events.filter((e) => Date.parse(e.date) >= now).reverse();
  const past = data.events.filter((e) => Date.parse(e.date) < now);
  return (
    <>
      <BackLink to="/community/stores" label={t.stores.back} />
      <CommunityHeader title={s.name} intro={[s.address, s.city, s.state].filter(Boolean).join(" · ")}>
        {s.website && <ExternalLink href={s.website} label={t.stores.website} />}
      </CommunityHeader>
      <div className="grid items-start gap-8 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
        <div className="flex flex-col gap-8">
          <Section id="store-upcoming" title={t.stores.upcoming}>
            {upcoming.length === 0 ? (
              <p className="text-sm text-muted">{t.stores.noUpcoming}</p>
            ) : (
              <ul className="frame divide-y divide-divider bg-surface px-5">
                {upcoming.map((e) => (
                  <EventRow key={e.id} event={e} past={false} showStore={false} />
                ))}
              </ul>
            )}
          </Section>
          <Section id="store-past" title={t.stores.past}>
            {past.length === 0 ? (
              <p className="text-sm text-muted">{t.stores.noPast}</p>
            ) : (
              <ul className="frame divide-y divide-divider bg-surface px-5">
                {past.map((e) => (
                  <EventRow key={e.id} event={e} past showStore={false} />
                ))}
              </ul>
            )}
          </Section>
        </div>
        <Section id="store-leaders" title={t.stores.leaderboard}>
          {data.leaderboard.length === 0 ? (
            <p className="text-sm text-muted">{t.stores.noLeaderboard}</p>
          ) : (
            <Card className="overflow-hidden">
              <Table>
                <thead>
                  <tr>
                    <TH>{t.ranking.rankCol}</TH>
                    <TH align="left">{t.ranking.nameCol}</TH>
                    <TH>{t.ranking.eloCol}</TH>
                    <TH>{t.stores.eventsHere}</TH>
                  </tr>
                </thead>
                <tbody>
                  {data.leaderboard.map((p) => (
                    <TR key={p.playerId}>
                      <TD className="font-display font-semibold">{p.rank}</TD>
                      <TD align="left" wrap>
                        <PlayerName id={p.playerId} name={p.name} />
                      </TD>
                      <TD className="font-semibold">{t.elo(p.elo)}</TD>
                      <TD>{p.eventsHere}</TD>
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
