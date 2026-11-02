import { useEffect, useState } from "react";

export type Team = { slug: string; name: string };

export type StandingRow = {
  rank: number;
  team: Team;
  played: number;
  wins: number;
  draws: number;
  losses: number;
  gameWins: number;
  gameLosses: number;
  points: number;
};

export type TableResponse = {
  season: { id: number; name: string } | null;
  divisions: { division: number; rows: StandingRow[] }[];
};

export type Loadable<T> =
  | { state: "loading" }
  | { state: "error"; message: string }
  | { state: "ok"; data: T };

export function useApi<T>(path: string): Loadable<T> {
  const [result, setResult] = useState<Loadable<T>>({ state: "loading" });
  useEffect(() => {
    const ctrl = new AbortController();
    setResult({ state: "loading" });
    fetch(path, { signal: ctrl.signal })
      .then((res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.json() as Promise<T>;
      })
      .then((data) => setResult({ state: "ok", data }))
      .catch((err: unknown) => {
        if (!ctrl.signal.aborted) {
          setResult({ state: "error", message: err instanceof Error ? err.message : String(err) });
        }
      });
    return () => ctrl.abort();
  }, [path]);
  return result;
}
