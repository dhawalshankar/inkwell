import { Link } from "react-router";
import { useJudgeWarnings } from "../../api/judge";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { formatDateTime } from "../../lib/format";
import { Badge, Card, CardBody, EmptyState, Query, Skeleton } from "../../ui";

const t = de.judge.warnings;

// Warnings is /judge/verwarnungen: what the judge has issued, read-only.
export default function Warnings() {
  const query = useJudgeWarnings();
  return (
    <div className="flex flex-col gap-6">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(warnings) =>
          warnings.length === 0 ? (
            <EmptyState title={t.none} />
          ) : (
            <Card>
              <CardBody>
                <ul className="flex flex-col divide-y divide-border">
                  {warnings.map((w) => (
                    <li key={w.id} className={cn("flex flex-col gap-1 py-3 first:pt-0 last:pb-0", w.revokedAt !== null && "text-muted")}>
                      <div className="flex flex-wrap items-center gap-2">
                        <p className="font-medium">{w.player?.name ?? w.team.name}</p>
                        <span className="text-xs text-muted">{w.player ? w.team.name : t.wholeTeam}</span>
                      </div>
                      <div className="flex flex-wrap items-center gap-1.5 text-sm">
                        <span>{w.category.name}</span>
                        {w.category.level && <Badge tone="warning">{w.category.level}</Badge>}
                        {w.revokedAt !== null && <Badge>{t.revoked}</Badge>}
                      </div>
                      {w.note && <p className="text-sm break-words">{w.note}</p>}
                      <div className="flex flex-wrap items-center gap-3 text-xs text-muted tabular-nums">
                        <span>{t.issuedAt(formatDateTime(w.issuedAt) ?? "")}</span>
                        {w.matchId !== null && <Link to={`/match/${w.matchId}`}>{t.toMatch}</Link>}
                      </div>
                    </li>
                  ))}
                </ul>
              </CardBody>
            </Card>
          )
        }
      </Query>
    </div>
  );
}
