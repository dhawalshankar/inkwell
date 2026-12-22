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
import { Card, CardBody, EmptyState, Query, Select, Skeleton, Tabs, TabsList, TabsTrigger } from "../ui";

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
            <Bracket division={bracket} dach={data.format === "dach2027"} />
          </CardBody>
        </Card>
      )}
      {plan && (
        <Card>
          <CardBody>
            <RelegationPreview plan={plan} matches={data.relegation} format={data.format} />
          </CardBody>
        </Card>
      )}
    </div>
  );
}

function DivisionTabs({ divisions, division, dach, onDivision }: { divisions: number[]; division: number; dach: boolean; onDivision: (d: number) => void }) {
  if (divisions.length === 0) return null;
  return (
    <Tabs value={String(division)} onValueChange={(v) => onDivision(Number(v))}>
      <TabsList aria-label={de.levels(dach).many} className="flex-wrap">
        {divisions.map((d) => (
          <TabsTrigger key={d} value={String(d)}>
            {de.levels(dach).name(d)}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  );
}

function progressText({ progress: p, format }: TableResponse) {
  if (!p) return null;
  return p.played === p.matches
    ? t.afterMatchday(p.matchday, p.matchdays)
    : t.duringMatchday(p.matchday, p.matchdays, p.played, p.matches, format === "dach2027");
}

function Standings({ data }: { data: TableResponse }) {
  if (data.season === null) return <EmptyState title={t.noSeason} />;
  if (data.divisions.length === 0) return <EmptyState title={t.noTeams} />;
  const progress = progressText(data);
  return (
    <Card aria-label={data.division} role="region">
      <div className="flex items-baseline justify-between gap-3 px-5 pt-5 sm:px-6">
        <div>
          <h2 className="text-2xl">{data.division}</h2>
          {progress && <p className="mt-1 text-sm text-muted tabular-nums">{progress}</p>}
        </div>
        <span className="shrink-0 text-sm text-muted tabular-nums">{t.teamCount(data.rows.length)}</span>
      </div>
      <div className="px-1 pt-2 sm:px-3">
        <StandingsTable rows={data.rows} format={data.format} held={data.held} policy={data.policy} />
      </div>
    </Card>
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
  const seasonName = options.find((o) => o.id === selected)?.name;
  return (
    <>
      <header className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div className="min-w-0">
          <p className="label-caps text-accent">{t.kicker}</p>
          <h1 className="mt-1 text-4xl sm:text-5xl">{t.title}</h1>
          {seasonName && <p className="mt-2 text-muted">{seasonName}</p>}
        </div>
        <div className="flex flex-wrap items-end gap-3">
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
          {table.data && table.data.season !== null && (
            <DivisionTabs divisions={table.data.divisions} division={division} dach={table.data.format === "dach2027"} onDivision={(d) => update("division", d === 1 ? undefined : d)} />
          )}
        </div>
      </header>
      <Query query={table} loading={<TableSkeleton />}>
        {(data) => <Standings data={data} />}
      </Query>
      {table.data?.season != null && postseason.data && <Postseason data={postseason.data} division={division} />}
    </>
  );
}
