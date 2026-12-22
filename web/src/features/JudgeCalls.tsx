import { DoorOpen, Hand } from "lucide-react";
import { Link } from "react-router";
import { useJudgeCalls, useTakeCall, type JudgeCall } from "../api/judge";
import { de } from "../i18n/de";
import { formatDateTime } from "../lib/format";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, FormError, Query, Skeleton } from "../ui";

const t = de.judge.calls;

// JudgeCalls lists the open calls for a judge from all duel rooms. With
// quiet it stays away while there are none.
export function JudgeCalls({ quiet = false }: { quiet?: boolean }) {
  const query = useJudgeCalls();
  if (quiet && (query.data ? query.data.length === 0 : !query.isError)) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.title}</CardTitle>
        {query.data && query.data.length > 0 && <Badge tone="warning">{query.data.length}</Badge>}
      </CardHeader>
      <CardBody>
        <Query query={query} loading={<Skeleton className="h-16" />}>
          {(calls) =>
            calls.length === 0 ? (
              <p className="text-sm text-muted">{t.none}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-border">
                {calls.map((c) => (
                  <CallRow key={`${c.matchId}-${c.seq}`} call={c} />
                ))}
              </ul>
            )
          }
        </Query>
      </CardBody>
    </Card>
  );
}

function CallRow({ call: c }: { call: JudgeCall }) {
  const take = useTakeCall();
  const pairing = de.judge.pairing(c.teamA.name, c.teamB.name);
  const stage = c.stage === "regular" ? c.matchday !== null && de.admin.overview.matchday(c.matchday) : (de.admin.overview.stage[c.stage] ?? c.stage);
  const detail = [c.table !== null && de.duel.tables.table(c.table), c.team && de.duel.escalations.from(c.team), formatDateTime(c.at)].filter(Boolean).join(", ");
  const meta = [stage, c.table !== null && de.duel.tables.table(c.table), c.team && de.duel.escalations.from(c.team), formatDateTime(c.at)];
  return (
    <li className="flex flex-wrap items-center gap-3 py-3 first:pt-0 last:pb-0">
      <div className="flex min-w-0 flex-1 basis-60 flex-col gap-1">
        <div className="flex flex-wrap items-center gap-2">
          <p className="font-medium break-words">{pairing}</p>
          {c.takenBy ? <Badge tone="steel">{c.takenBy.mine ? t.takenByMe : t.takenBy(c.takenBy.name)}</Badge> : <Badge tone="warning">{t.waiting}</Badge>}
        </div>
        <p className="text-xs text-muted tabular-nums">{meta.filter(Boolean).join(" · ")}</p>
        {c.note !== null && <p className="text-sm break-words whitespace-pre-wrap">{c.note}</p>}
        {c.conflict && <p className="text-sm text-muted">{t.conflict}</p>}
        <FormError>{take.error?.message}</FormError>
      </div>
      {!c.conflict && (
        <div className="flex flex-wrap gap-2">
          {!c.takenBy && (
            <Button
              size="sm"
              aria-label={t.takeLabel(pairing, detail)}
              disabled={take.isPending}
              aria-busy={take.isPending || undefined}
              onClick={() => take.mutate(c)}
            >
              <Hand />
              {t.take}
            </Button>
          )}
          <Button variant="secondary" size="sm" asChild>
            <Link to={`/match/${c.matchId}`} aria-label={t.toRoomLabel(pairing)}>
              <DoorOpen />
              {t.toRoom}
            </Link>
          </Button>
        </div>
      )}
    </li>
  );
}
