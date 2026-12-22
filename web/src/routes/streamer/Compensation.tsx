import { Navigate } from "react-router";
import { useCompensation } from "../../api/streamer";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { formatEuro } from "../../lib/money";
import { Card, EmptyState, Query, Skeleton, StatTile } from "../../ui";
import { Panel } from "../manager/scheduleParts";
import { useStreamerContext } from "./context";

const t = de.streamer.compensation;

// Compensation is /streamer/verguetung: what the season's streams earn, and
// what's been paid. During a dach2027 season, that's the season before.
export default function Compensation() {
  const { sel, search, paid } = useStreamerContext();
  const query = useCompensation(sel);
  if (!paid) return <Navigate to={`/streamer${search}`} replace />;
  return (
    <div className="flex flex-col gap-6">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-48" />}>
        {(c) =>
          !c.season ? (
            <Card className="max-w-2xl">
              <EmptyState title={t.noSeason} />
            </Card>
          ) : (
            <div className="max-w-3xl">
              <Panel title={t.season(c.season.name)}>
                <div className="flex flex-col gap-4">
                  <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                    <StatTile label={t.rate} value={formatEuro(c.rateCents)} />
                    <StatTile label={t.streams} value={c.streams} />
                    <StatTile label={t.due} value={formatEuro(c.dueCents)} />
                    <StatTile label={t.paid} value={formatEuro(c.paidCents)} />
                    <StatTile label={t.open} value={formatEuro(Math.max(0, c.dueCents - c.paidCents))} />
                  </dl>
                  <p className="text-sm text-muted">{c.paidAt ? t.paidAt(formatDateTime(c.paidAt) ?? "") : t.notPaid}</p>
                </div>
              </Panel>
            </div>
          )
        }
      </Query>
    </div>
  );
}
