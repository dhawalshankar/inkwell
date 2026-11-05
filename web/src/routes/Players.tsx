import { useMemo } from "react";
import { Link, useSearchParams } from "react-router";
import { usePlayers, type PlayerListItem, type PlayersResponse } from "../api/players";
import { PlayerAvatar } from "../features/PlayerAvatar";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Badge, Button, Card, EmptyState, Query, SearchField, Select, Skeleton } from "../ui";

const t = de.players;
const all = "alle";

function positiveInt(value: string | null) {
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : undefined;
}

// Search ignores case and accents, so "zoe weiss" finds "Zoe Weiß".
function fold(s: string) {
  return s.toLocaleLowerCase("de-DE").normalize("NFD").replace(/\p{M}/gu, "").replace(/ß/g, "ss");
}

function matches(p: PlayerListItem, words: string[]) {
  const hay = fold([p.name, p.nickname ?? "", p.team.name, p.team.short ?? ""].join(" "));
  return words.every((w) => hay.includes(w));
}

function PlayerTile({ p }: { p: PlayerListItem }) {
  return (
    <Link
      to={`/player/${p.slug}`}
      className="flex items-center gap-3 rounded-lg border border-border bg-surface px-3 py-2.5 text-text no-underline transition-colors duration-150 hover:bg-surface-2/60 focus-visible:outline-2 focus-visible:outline-accent"
    >
      <PlayerAvatar slug={p.slug} name={p.name} className="size-10" />
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-2">
          <span className="truncate font-medium">{p.name}</span>
          {p.rosterRole === "captain" && <Badge tone="amethyst">{de.roles.captain}</Badge>}
        </span>
        {p.nickname && <span className="block truncate text-xs text-muted">„{p.nickname}“</span>}
        <span className="mt-0.5 flex min-w-0 items-center gap-1.5 text-xs text-muted">
          <TeamCrest slug={p.team.slug} name={p.team.name} className="size-4" />
          <span className="truncate">{p.team.name}</span>
        </span>
      </span>
    </Link>
  );
}

function PlayerList({ data, q, team, onReset }: { data: PlayersResponse; q: string; team?: string; onReset: () => void }) {
  const words = fold(q).split(/\s+/).filter(Boolean);
  const list = data.players
    .filter((p) => (team === undefined || p.team.slug === team) && matches(p, words))
    .sort((a, b) => a.name.localeCompare(b.name, "de"));
  if (data.season === null) return <EmptyState title={t.noSeason} />;
  if (data.players.length === 0) return <EmptyState title={t.noPlayers} />;
  if (list.length === 0) {
    return (
      <EmptyState title={t.noMatch}>
        <Button variant="secondary" onClick={onReset}>
          {t.resetFilters}
        </Button>
      </EmptyState>
    );
  }
  return (
    <>
      <p aria-live="polite" className="mb-3 text-sm text-muted">
        {t.count(list.length)}
      </p>
      <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {list.map((p) => (
          <li key={p.slug}>
            <PlayerTile p={p} />
          </li>
        ))}
      </ul>
    </>
  );
}

function PlayersSkeleton() {
  return (
    <div aria-busy className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
      <span className="sr-only">{de.common.loading}</span>
      {Array.from({ length: 12 }, (_, i) => (
        <Skeleton key={i} className="h-17 w-full" />
      ))}
    </div>
  );
}

export default function Players() {
  useTitle(t.title);
  const [params, setParams] = useSearchParams();
  const season = positiveInt(params.get("saison"));
  const q = params.get("q") ?? "";
  const team = params.get("team") || undefined;
  const query = usePlayers(season);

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

  const data = query.data;
  const teams = useMemo(() => {
    const names = new Map((data?.players ?? []).map((p) => [p.team.slug, p.team.name]));
    return [...names].sort((a, b) => a[1].localeCompare(b[1], "de"));
  }, [data]);
  const teamName = teams.find(([slug]) => slug === team)?.[1];
  const options = data?.seasonOptions ?? [];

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
              // Teams differ between seasons, so the team filter starts over.
              update({ saison: options.find((o) => o.id === id)?.current ? undefined : id, team: undefined });
            }}
            options={options.map((o) => ({ value: String(o.id), label: o.name }))}
          />
        )}
      </div>

      {data && data.players.length > 0 && (
        <Card className="mb-6 flex flex-wrap items-end gap-4 p-4">
          <SearchField
            label={t.search}
            value={q}
            onValueChange={(v) => update({ q: v })}
            placeholder={t.searchPlaceholder}
            className="min-w-0 flex-1 basis-56"
          />
          <Select
            label={t.team}
            value={teamName ? team! : all}
            onValueChange={(v) => update({ team: v === all ? undefined : v })}
            options={[{ value: all, label: t.allTeams }, ...teams.map(([slug, name]) => ({ value: slug, label: name }))]}
            className="min-w-56"
          />
        </Card>
      )}

      <Query query={query} loading={<PlayersSkeleton />}>
        {(d) => <PlayerList data={d} q={q} team={teamName ? team : undefined} onReset={() => update({ q: undefined, team: undefined })} />}
      </Query>
    </>
  );
}
