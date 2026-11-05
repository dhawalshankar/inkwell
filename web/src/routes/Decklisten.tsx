import { useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useDecks, type DeckListItem, type DecksResponse } from "../api/decks";
import { InkIcon, InkPair, type Ink } from "../features/InkPair";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { inks as allInks } from "../lib/seed";
import { useTitle } from "../lib/useTitle";
import { Button, Card, EmptyState, Query, SearchField, Select, Skeleton } from "../ui";

const t = de.decks;
const all = "alle";
// The matchday filter's value for playoff and relegation matches.
const knockouts = "ko";
const pageSize = 48;

function positiveInt(value: string | null) {
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : undefined;
}

// Search ignores case and accents, like the player search.
function fold(s: string) {
  return s.toLocaleLowerCase("de-DE").normalize("NFD").replace(/\p{M}/gu, "").replace(/ß/g, "ss");
}

const inkName = (ink: Ink) => ink[0].toUpperCase() + ink.slice(1);

function parseInks(value: string | null): Ink[] {
  const wanted = new Set((value ?? "").split(","));
  return allInks.filter((ink) => wanted.has(ink));
}

type Filters = { q: string; inks: Ink[]; team?: string; matchday?: string; division?: number };

function matches(d: DeckListItem, f: Filters, words: string[]) {
  if (f.team !== undefined && d.teamSlug !== f.team) return false;
  if (f.division !== undefined && d.divisionNo !== f.division) return false;
  if (f.matchday === knockouts ? d.spieltag !== null : f.matchday !== undefined && d.spieltag !== f.matchday) return false;
  const deckInks = d.ink.split("_");
  if (!f.inks.every((ink) => deckInks.includes(ink))) return false;
  const hay = fold([d.player, d.nickname ?? "", d.team, d.deckName ?? ""].join(" "));
  return words.every((w) => hay.includes(w));
}

function DeckTile({ d }: { d: DeckListItem }) {
  const where = d.spieltag ? t.matchdayOption(d.spieltag) : d.stageLabel;
  return (
    <Link
      to={`/deck/${d.id}`}
      className="flex h-full flex-col gap-2 rounded-lg border border-border bg-surface px-3 py-2.5 text-text no-underline transition-colors duration-150 hover:bg-surface-2/60 focus-visible:outline-2 focus-visible:outline-accent"
    >
      <span className="flex items-start justify-between gap-3">
        <span className="min-w-0">
          <span className="block truncate font-medium">{d.deckName ?? t.deckOf(d.player)}</span>
          {d.deckName && <span className="block truncate text-xs text-muted">{d.player}</span>}
        </span>
        {/* Icons only: the label would crowd out the name; it stays for screen readers and as the tooltip. */}
        <InkPair combo={d.ink} className="shrink-0 [&>span:last-child]:sr-only" />
      </span>
      <span className="mt-auto flex min-w-0 items-center gap-1.5 text-xs text-muted">
        <TeamCrest slug={d.teamSlug} name={d.team} className="size-4" />
        <span className="truncate">{d.team}</span>
        <span aria-hidden>·</span>
        <span className="shrink-0">{where}</span>
        <span className="ml-auto shrink-0 tabular-nums">{t.cards(d.cardCount)}</span>
      </span>
    </Link>
  );
}

function DeckGrid({ data, filters, onReset }: { data: DecksResponse; filters: Filters; onReset: () => void }) {
  const [shown, setShown] = useState(pageSize);
  const words = fold(filters.q).split(/\s+/).filter(Boolean);
  const list = data.decks.filter((d) => matches(d, filters, words));
  if (data.season === null) return <EmptyState title={t.noSeason} />;
  if (data.decks.length === 0) return <EmptyState title={t.noDecks} />;
  if (list.length === 0) {
    return (
      <EmptyState title={t.noMatch}>
        <Button variant="secondary" onClick={onReset}>
          {t.resetFilters}
        </Button>
      </EmptyState>
    );
  }
  const rest = list.length - shown;
  return (
    <>
      <p aria-live="polite" className="mb-3 text-sm text-muted">
        {t.count(list.length)}
      </p>
      <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {list.slice(0, shown).map((d) => (
          <li key={d.id}>
            <DeckTile d={d} />
          </li>
        ))}
      </ul>
      {rest > 0 && (
        <div className="mt-4 flex justify-center">
          <Button variant="secondary" onClick={() => setShown((n) => n + pageSize)}>
            {t.more(Math.min(rest, pageSize))}
          </Button>
        </div>
      )}
    </>
  );
}

function InkToggles({ selected, onChange }: { selected: Ink[]; onChange: (inks: Ink[]) => void }) {
  return (
    <fieldset className="flex flex-col gap-1">
      <legend className="mb-1 text-xs font-medium text-muted">{t.inks}</legend>
      <div className="flex flex-wrap gap-1.5">
        {allInks.map((ink) => {
          const on = selected.includes(ink);
          return (
            <button
              key={ink}
              type="button"
              aria-pressed={on}
              aria-label={t.inkFilter(inkName(ink))}
              title={inkName(ink)}
              onClick={() => onChange(on ? selected.filter((i) => i !== ink) : [...selected, ink])}
              className={cn(
                "flex size-10 items-center justify-center rounded-lg border transition duration-150",
                on ? "border-accent bg-surface-2 ring-1 ring-accent" : "border-border bg-surface opacity-60 hover:opacity-100",
              )}
            >
              <InkIcon ink={ink} />
            </button>
          );
        })}
      </div>
    </fieldset>
  );
}

function DecksSkeleton() {
  return (
    <div aria-busy className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
      <span className="sr-only">{de.common.loading}</span>
      {Array.from({ length: 12 }, (_, i) => (
        <Skeleton key={i} className="h-19 w-full" />
      ))}
    </div>
  );
}

export default function Decklisten() {
  useTitle(t.title);
  const [params, setParams] = useSearchParams();
  const season = positiveInt(params.get("saison"));
  const query = useDecks(season);
  const data = query.data;

  const update = (changes: Record<string, string | number | undefined>) =>
    setParams(
      (p) => {
        const next = new URLSearchParams(p);
        for (const [key, value] of Object.entries(changes)) {
          if (value === undefined || value === "") next.delete(key);
          else next.set(key, String(value));
        }
        return next;
      },
      { replace: true },
    );

  const teams = useMemo(() => {
    const names = new Map((data?.decks ?? []).map((d) => [d.teamSlug, d.team]));
    return [...names].sort((a, b) => a[1].localeCompare(b[1], "de"));
  }, [data]);
  const matchdays = useMemo(() => {
    const nos = new Set((data?.decks ?? []).flatMap((d) => (d.spieltag ? [d.spieltag] : [])));
    return [...nos].sort((a, b) => Number(a) - Number(b));
  }, [data]);
  const hasKnockouts = data?.decks.some((d) => d.spieltag === null) ?? false;
  const divisions = useMemo(() => [...new Set((data?.decks ?? []).map((d) => d.divisionNo))].sort((a, b) => a - b), [data]);

  // Unknown values in the URL (an old link, another season's team) don't filter.
  const teamParam = params.get("team") ?? undefined;
  const matchdayParam = params.get("spieltag") ?? undefined;
  const divisionParam = positiveInt(params.get("division"));
  const filters: Filters = {
    q: params.get("q") ?? "",
    inks: parseInks(params.get("ink")),
    team: teams.some(([slug]) => slug === teamParam) ? teamParam : undefined,
    matchday: matchdayParam === knockouts ? (hasKnockouts ? knockouts : undefined) : matchdays.includes(matchdayParam ?? "") ? matchdayParam : undefined,
    division: divisionParam !== undefined && divisions.includes(divisionParam) ? divisionParam : undefined,
  };
  const reset = () => update({ q: undefined, ink: undefined, team: undefined, spieltag: undefined, division: undefined });
  const options = data?.seasonOptions ?? [];
  // Paging starts over whenever the filters change.
  const filterKey = [season, filters.q, filters.inks.join(), filters.team, filters.matchday, filters.division].join("|");

  return (
    <>
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-3xl">{t.title}</h1>
          <p className="mt-2 max-w-xl text-muted">{t.intro}</p>
        </div>
        {options.length > 1 && data?.season != null && (
          <Select
            label={t.season}
            value={String(data.season)}
            onValueChange={(v) => {
              const id = Number(v);
              // Teams and matchdays differ between seasons, so those filters start over.
              update({ saison: options.find((o) => o.id === id)?.current ? undefined : id, team: undefined, spieltag: undefined });
            }}
            options={options.map((o) => ({ value: String(o.id), label: o.name }))}
          />
        )}
      </div>

      {data && data.decks.length > 0 && (
        <Card className="mb-6 flex flex-wrap items-end gap-4 p-4">
          <SearchField
            label={t.search}
            value={filters.q}
            onValueChange={(v) => update({ q: v })}
            placeholder={t.searchPlaceholder}
            className="min-w-0 flex-1 basis-56"
          />
          <InkToggles selected={filters.inks} onChange={(inks) => update({ ink: inks.join(",") })} />
          <div className="flex flex-wrap gap-4">
            <Select
              label={t.team}
              value={filters.team ?? all}
              onValueChange={(v) => update({ team: v === all ? undefined : v })}
              options={[{ value: all, label: t.allTeams }, ...teams.map(([slug, name]) => ({ value: slug, label: name }))]}
              className="min-w-48"
            />
            <Select
              label={t.matchday}
              value={filters.matchday ?? all}
              onValueChange={(v) => update({ spieltag: v === all ? undefined : v })}
              options={[
                { value: all, label: t.allMatchdays },
                ...matchdays.map((n) => ({ value: n, label: t.matchdayOption(n) })),
                ...(hasKnockouts ? [{ value: knockouts, label: t.knockouts }] : []),
              ]}
            />
            {divisions.length > 1 && (
              <Select
                label={t.division}
                value={filters.division === undefined ? all : String(filters.division)}
                onValueChange={(v) => update({ division: v === all ? undefined : Number(v) })}
                options={[{ value: all, label: t.allDivisions }, ...divisions.map((d) => ({ value: String(d), label: de.table.division(d) }))]}
              />
            )}
          </div>
        </Card>
      )}

      <Query query={query} loading={<DecksSkeleton />}>
        {(d) => <DeckGrid key={filterKey} data={d} filters={filters} onReset={reset} />}
      </Query>
    </>
  );
}
