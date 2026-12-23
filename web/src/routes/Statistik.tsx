import { useSearchParams } from "react-router";
import { useStats, type StatsResponse } from "../api/stats";
import { InkPair } from "../features/InkPair";
import { InkStats } from "../features/InkStats";
import { OvertimeChart } from "../features/OvertimeChart";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { useTitle } from "../lib/useTitle";
import { Button, Card, CardBody, CardHeader, CardTitle, EmptyState, Query, Select, Skeleton, StatTile } from "../ui";

const t = de.stats;
const all = "alle";
const minDeckOptions = [1, 3, 5, 10];

function positiveInt(value: string | null) {
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : undefined;
}

const pct = new Intl.NumberFormat("de-DE", { maximumFractionDigits: 1 });

function StatsSkeleton() {
  return (
    <div aria-busy className="space-y-6">
      <span className="sr-only">{de.common.loading}</span>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-17 w-full" />
        ))}
      </div>
      <Skeleton className="h-80 w-full" />
    </div>
  );
}

function Highlight({ data }: { data: StatsResponse }) {
  const h = data.highlightCombo;
  if (!h) return null;
  return (
    <Card className="mb-6">
      <CardBody className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-xs font-medium text-muted">{t.highlight}</p>
          <InkPair combo={h.combo} className="mt-1 font-display text-xl font-semibold text-text" />
          <p className="mt-1 text-xs text-muted">{t.highlightHint(data.highlightMinDecks)}</p>
        </div>
        <p className="font-display text-4xl font-semibold tabular-nums">{pct.format(h.winrate)} %</p>
      </CardBody>
    </Card>
  );
}

function Results({ data, minDecks, onMinDecks, onReset }: {
  data: StatsResponse;
  minDecks: number;
  onMinDecks: (n: number) => void;
  onReset: () => void;
}) {
  if (data.season === null) return <EmptyState title={t.noSeason} />;
  const s = data.summary;
  if (s.publishedMatches === 0) {
    const filtered = data.division !== "all" || data.spieltag !== "all" || data.set !== "all";
    return (
      <EmptyState title={t.noMatches}>
        {filtered && (
          <Button variant="secondary" onClick={onReset}>
            {t.resetFilters}
          </Button>
        )}
      </EmptyState>
    );
  }
  // Season 4 plays on time: there is no overtime to show.
  const duels = data.format === "dach2027";
  const combos = data.inkCombos.filter((c) => c.decks >= minDecks);
  return (
    <>
      <dl className={cn("mb-6 grid grid-cols-2 gap-2", duels ? "sm:grid-cols-3" : "sm:grid-cols-4")}>
        <StatTile label={t.matches} value={s.publishedMatches} />
        <StatTile label={t.games} value={s.totalSingleGames} />
        {duels ? (
          <StatTile label={t.timedDraws} value={s.timedDraws} hint={t.timedDrawsHint} />
        ) : (
          <>
            <StatTile label={t.overtime} value={`${pct.format(s.overtimePercent)} %`} hint={t.overtimeHint(s.overtimeSingleGames)} />
            <StatTile label={t.draws} value={s.drawnSingleGames} hint={t.drawsHint} />
          </>
        )}
      </dl>
      {s.matchesWithoutInks > 0 && <p className="-mt-3 mb-6 text-xs text-muted">{t.withoutInks(s.matchesWithoutInks)}</p>}
      <Highlight data={data} />
      <div className={cn("grid grid-cols-1 gap-6", !duels && "lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]")}>
        <Card>
          <CardHeader className="flex-wrap">
            <div>
              <CardTitle>{t.combos}</CardTitle>
              <p className="mt-1 max-w-md text-xs text-muted">{t.combosHint}</p>
            </div>
            <Select
              label={t.minDecks}
              value={String(minDecks)}
              onValueChange={(v) => onMinDecks(Number(v))}
              options={minDeckOptions.map((n) => ({ value: String(n), label: t.minDecksN(n) }))}
              className="min-w-32"
            />
          </CardHeader>
          <CardBody>
            <InkStats rows={combos} shown={Infinity} empty={t.noCombos} />
          </CardBody>
        </Card>
        {!duels && (
          <Card>
            <CardHeader>
              <CardTitle>{t.overtimeTitle}</CardTitle>
            </CardHeader>
            <CardBody>
              <OvertimeChart rows={data.overtimeBySpieltag} />
            </CardBody>
          </Card>
        )}
      </div>
    </>
  );
}

export default function Statistik() {
  useTitle(t.title);
  const [params, setParams] = useSearchParams();
  const filters = {
    season: positiveInt(params.get("saison")),
    division: positiveInt(params.get("division")),
    spieltag: positiveInt(params.get("spieltag")),
    set: positiveInt(params.get("set")),
  };
  const minDecks = positiveInt(params.get("min")) ?? 1;
  const query = useStats(filters);

  const update = (changes: Record<string, number | undefined>) =>
    setParams(
      (p) => {
        const next = new URLSearchParams(p);
        for (const [key, value] of Object.entries(changes)) {
          if (value === undefined) next.delete(key);
          else next.set(key, String(value));
        }
        return next;
      },
      { replace: true },
    );
  const reset = () => update({ division: undefined, spieltag: undefined, set: undefined });
  const choice = (v: string) => (v === all ? undefined : Number(v));

  const data = query.data;
  const options = data?.seasonOptions ?? [];
  const level = de.levels(data?.format === "dach2027");
  // A set narrows the matchdays to its own.
  const sets = data?.availableSets ?? [];
  const matchdays = filters.set ? (sets.find((s) => s.setNumber === filters.set)?.spieltage ?? []) : (data?.availableSpieltage ?? []);

  return (
    <>
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-3xl">{t.title}</h1>
          <p className="mt-2 max-w-xl text-muted">{data?.format === "dach2027" ? t.introDuels : t.intro}</p>
        </div>
        {options.length > 1 && data?.season != null && (
          <Select
            label={t.season}
            value={String(data.season)}
            onValueChange={(v) => {
              const id = Number(v);
              // Matchdays and sets differ between seasons, so those filters start over.
              update({ saison: options.find((o) => o.id === id)?.current ? undefined : id, spieltag: undefined, set: undefined });
            }}
            options={options.map((o) => ({ value: String(o.id), label: o.name }))}
          />
        )}
      </div>

      {data && data.season !== null && data.availableSpieltage.length > 0 && (
        <Card className="mb-6 flex flex-wrap items-end gap-4 p-4">
          {data.divisions.length > 1 && (
            <Select
              label={level.one}
              value={filters.division ? String(filters.division) : all}
              onValueChange={(v) => update({ division: choice(v) })}
              options={[{ value: all, label: level.all }, ...data.divisions.map((d) => ({ value: String(d), label: level.name(d) }))]}
            />
          )}
          {sets.length > 1 && (
            <Select
              label={t.set}
              value={filters.set ? String(filters.set) : all}
              onValueChange={(v) => update({ set: choice(v), spieltag: undefined })}
              options={[{ value: all, label: t.allSets }, ...sets.map((s) => ({ value: String(s.setNumber), label: s.label }))]}
            />
          )}
          <Select
            label={t.matchday}
            value={filters.spieltag ? String(filters.spieltag) : all}
            onValueChange={(v) => update({ spieltag: choice(v) })}
            options={[{ value: all, label: t.allMatchdays }, ...matchdays.map((n) => ({ value: String(n), label: t.matchdayN(n) }))]}
          />
        </Card>
      )}

      <Query query={query} loading={<StatsSkeleton />}>
        {(d) => <Results data={d} minDecks={minDecks} onMinDecks={(n) => update({ min: n === 1 ? undefined : n })} onReset={reset} />}
      </Query>
    </>
  );
}
