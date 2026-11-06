import { useSearchParams } from "react-router";
import { de } from "../../i18n/de";
import { Select } from "../../ui";

type Season = { id: number; name: string; current: boolean };

const positiveInt = (v: string | null) => (v && /^\d+$/.test(v) && Number(v) > 0 ? Number(v) : undefined);

// useSeasonParam is the season in ?saison=; without one, the API answers for the current season.
export function useSeasonParam() {
  const [params] = useSearchParams();
  return positiveInt(params.get("saison"));
}

// SeasonPicker switches the season in ?saison=, leaving it out for the
// current one. resets are parameters that only make sense in one season,
// e.g. a team filter, and go when it changes.
export function SeasonPicker({ seasons, value, resets = [] }: { seasons: Season[]; value: number; resets?: string[] }) {
  const [params, setParams] = useSearchParams();
  const pick = (v: string) => {
    const next = new URLSearchParams(params);
    for (const key of resets) next.delete(key);
    if (seasons.find((s) => String(s.id) === v)?.current) next.delete("saison");
    else next.set("saison", v);
    setParams(next, { replace: true });
  };
  return (
    <Select
      label={de.admin.seasonLabel}
      value={String(value)}
      onValueChange={pick}
      options={seasons.map((s) => ({ value: String(s.id), label: s.current ? `${s.name} (${de.admin.current})` : s.name }))}
    />
  );
}

// inSeason is a link to another admin section that keeps a season other than the current one.
export function inSeason(path: string, season: Pick<Season, "id" | "current"> | null, params: Record<string, string> = {}) {
  const q = new URLSearchParams(params);
  if (season && !season.current) q.set("saison", String(season.id));
  const qs = q.toString();
  return qs ? `${path}?${qs}` : path;
}
