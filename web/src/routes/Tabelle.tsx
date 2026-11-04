import { useTable, type StandingRow } from "../api/table";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Badge, Card, CardHeader, CardTitle, EmptyState, Query, Skeleton, Table, TD, TH, TR } from "../ui";

const t = de.table;

function Abbr({ label }: { label: readonly [string, string] }) {
  return <abbr title={label[1]} className="no-underline">{label[0]}</abbr>;
}

function DivisionTable({ division, rows }: { division: number; rows: StandingRow[] }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.division(division)}</CardTitle>
      </CardHeader>
      <div className="px-1 pt-2 pb-1 sm:px-2">
        <Table>
          <thead>
            <tr>
              <TH className="w-8">{t.cols.rank}</TH>
              <TH align="left" className="w-full">{t.cols.team}</TH>
              <TH><Abbr label={t.cols.played} /></TH>
              <TH><Abbr label={t.cols.wins} /></TH>
              <TH><Abbr label={t.cols.draws} /></TH>
              <TH><Abbr label={t.cols.losses} /></TH>
              <TH>{t.cols.games}</TH>
              <TH><Abbr label={t.cols.diff} /></TH>
              <TH><Abbr label={t.cols.points} /></TH>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <TR key={r.team.slug}>
                <TD className="text-muted">{r.rank}</TD>
                <TD align="left" wrap className="font-medium">{r.team.name}</TD>
                <TD>{r.played}</TD>
                <TD>{r.wins}</TD>
                <TD>{r.draws}</TD>
                <TD>{r.losses}</TD>
                <TD>
                  {r.gameWins}:{r.gameLosses}
                </TD>
                <TD>{r.gameWins - r.gameLosses}</TD>
                <TD className="font-semibold">{r.points}</TD>
              </TR>
            ))}
          </tbody>
        </Table>
      </div>
    </Card>
  );
}

function TableSkeleton() {
  return (
    <div aria-busy className="space-y-6">
      <span className="sr-only">{de.common.loading}</span>
      {[0, 1].map((i) => (
        <Card key={i} className="space-y-3 p-5">
          <Skeleton className="h-6 w-32" />
          {[0, 1, 2, 3].map((j) => (
            <Skeleton key={j} className="h-8 w-full" />
          ))}
        </Card>
      ))}
    </div>
  );
}

export default function Tabelle() {
  useTitle(t.title);
  const table = useTable();
  return (
    <>
      <div className="mb-6 flex flex-wrap items-baseline gap-3">
        <h1 className="text-3xl">{t.title}</h1>
        {table.data?.season && <Badge tone="accent">{table.data.season.name}</Badge>}
      </div>
      <Query query={table} loading={<TableSkeleton />}>
        {({ season, divisions }) =>
          season === null ? (
            <EmptyState title={t.noSeason} />
          ) : divisions.length === 0 ? (
            <EmptyState title={t.noTeams} />
          ) : (
            <div className="space-y-6">
              {divisions.map((d) => (
                <DivisionTable key={d.division} division={d.division} rows={d.rows} />
              ))}
            </div>
          )
        }
      </Query>
    </>
  );
}
