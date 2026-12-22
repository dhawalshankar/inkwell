import { useId } from "react";
import { useManagerBilling, type ManagerBilling } from "../../api/managerSurveys";
import { de } from "../../i18n/de";
import { formatDay } from "../../lib/format";
import { formatEuro } from "../../lib/money";
import { Badge, Card, CardBody, CardHeader, CardTitle, EmptyState, Query, Skeleton } from "../../ui";
import { useManagerContext } from "./context";

const t = de.manager.billing;

const statusTone = { open: "warning", invoiced: "accent", paid: "success", waived: "neutral" } as const;

export default function Billing() {
  const { slug } = useManagerContext();
  const query = useManagerBilling(slug);
  return (
    <div className="flex flex-col gap-4">
      {query.data && <p className="max-w-prose text-sm text-muted">{query.data.format === "dach2027" ? t.introDach : t.intro}</p>}
      <Query query={query} loading={<Skeleton className="h-48" />}>
        {(data) =>
          !data.season ? (
            <EmptyState title={t.noSeason} />
          ) : data.status === null || data.amountCents === null ? (
            <EmptyState title={t.notEntered(data.season.name)} />
          ) : (
            <FeeCard data={data} season={data.season.name} status={data.status} cents={data.amountCents} />
          )
        }
      </Query>
    </div>
  );
}

function FeeCard({ data, season, status, cents }: { data: ManagerBilling; season: string; status: keyof typeof statusTone; cents: number }) {
  const id = useId();
  const day = (v: string) => formatDay(v) ?? v;
  return (
    <section aria-labelledby={id} className="max-w-xl">
      <Card>
        <CardHeader className="flex-wrap">
          <CardTitle id={id}>{t.seasonTitle(season)}</CardTitle>
          <div className="flex items-center gap-2">
            <Badge tone={statusTone[status]}>{t.statuses[status]}</Badge>
            {data.overdue && <Badge tone="danger">{t.overdue}</Badge>}
          </div>
        </CardHeader>
        <CardBody>
          <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
            <dt className="text-muted">{t.amount}</dt>
            <dd className="font-medium tabular-nums">{formatEuro(cents)}</dd>
            {data.dueOn && (
              <>
                <dt className="text-muted">{t.dueOn}</dt>
                <dd>{day(data.dueOn)}</dd>
              </>
            )}
            {data.paidOn && (
              <>
                <dt className="text-muted">{t.paidOn}</dt>
                <dd>{day(data.paidOn)}</dd>
              </>
            )}
            {data.note && (
              <>
                <dt className="text-muted">{t.note}</dt>
                <dd className="whitespace-pre-wrap break-words">{data.note}</dd>
              </>
            )}
          </dl>
          {data.format !== "dach2027" && (status === "open" || status === "invoiced") && <p className="mt-4 text-sm text-muted">{t.dueHint}</p>}
        </CardBody>
      </Card>
    </section>
  );
}
