import { useEffect } from "react";
import { useSearchParams } from "react-router";
import { ApiError } from "../api/client";
import { usePostseason, type PostseasonResponse } from "../api/postseason";
import { useTable, type TableResponse } from "../api/table";
import { Bracket } from "../features/Bracket";
import { RelegationPreview } from "../features/RelegationPreview";
import { StandingsTable } from "../features/StandingsTable";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Badge, Card, CardBody, EmptyState, Query, Select, Skeleton, Tabs, TabsList, TabsTrigger } from "../ui";

const t = de.table;

function positiveInt(value: string | null) {
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : undefined;
}

function TableSkeleton() {
  return (
    <Card aria-busy className="space-y-3 p-5">
      <span className="sr-only">{de.common.loading}</span>
      {Array.from({ length: 6 }, (_, i) => (
        <Skeleton key={i} className="h-8 w-full" />
      ))}
    </Card>
  );
}

function Postseason({ data, division }: { data: PostseasonResponse; division: number }) {
  const bracket = data.divisions.find((d) => d.divisionNo === division);
  const plan = data.relegationPreview?.plan;
  if (!bracket && !plan) return null;
  return (
    <div className="mt-8 space-y-8">
      {bracket && (
        <Card>
          <CardBody>
            <Bracket division={bracket} />
          </CardBody>
        </Card>
      )}
      {plan && <RelegationPreview plan={plan} matches={data.relegation} />}
    </div>
  );
}

function Standings({ data, division, onDivision }: { data: TableResponse; division: number; onDivision: (d: number) => void }) {
  if (data.season === null) return <EmptyState title={t.noSeason} />;
  if (data.divisions.length === 0) return <EmptyState title={t.noTeams} />;
  return (
    <Tabs value={String(division)} onValueChange={(v) => onDivision(Number(v))}>
      <TabsList aria-label={t.divisions} className="mb-4">
        {data.divisions.map((d) => (
          <TabsTrigger key={d} value={String(d)}>
            {t.division(d)}
          </TabsTrigger>
        ))}
      </TabsList>
      <Card aria-label={data.division} role="region">
        <div className="px-1 pt-2 sm:px-2">
          <StandingsTable rows={data.rows} />
        </div>
      </Card>
    </Tabs>
  );
}

export default function Tabelle() {
  useTitle(t.title);
  const [params, setParams] = useSearchParams();
  const division = positiveInt(params.get("division")) ?? 1;
  const season = positiveInt(params.get("saison"));
  const table = useTable(division, season);
  const postseason = usePostseason(season);

  const update = (key: string, value: number | undefined) =>
    setParams(
      (p) => {
        const next = new URLSearchParams(p);
        if (value === undefined) next.delete(key);
        else next.set(key, String(value));
        return next;
      },
      { replace: true },
    );

  // A division link from another season can point at a division this one lacks.
  const missingDivision = table.error instanceof ApiError && table.error.status === 404 && division !== 1;
  useEffect(() => {
    if (missingDivision) update("division", undefined);
  });

  const options = table.data?.seasonOptions ?? [];
  const selected = table.data?.season;
  return (
    <>
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <h1 className="text-3xl">{t.title}</h1>
        {options.length === 1 && <Badge tone="accent">{options[0].name}</Badge>}
        {options.length > 1 && selected != null && (
          <Select
            label={t.season}
            value={String(selected)}
            onValueChange={(v) => {
              const id = Number(v);
              update("saison", options.find((o) => o.id === id)?.current ? undefined : id);
            }}
            options={options.map((o) => ({ value: String(o.id), label: o.name }))}
          />
        )}
      </div>
      <Query query={table} loading={<TableSkeleton />}>
        {(data) => <Standings data={data} division={division} onDivision={(d) => update("division", d === 1 ? undefined : d)} />}
      </Query>
      {table.data?.season != null && postseason.data && <Postseason data={postseason.data} division={division} />}
    </>
  );
}
