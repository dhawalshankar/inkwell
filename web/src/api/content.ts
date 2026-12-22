import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { SiteContent } from "../shell/nav";
import { getJSON } from "./client";
import type { EloPlayer } from "./elo";
import type { DuelDecision, MatchListItem } from "./matches";
import type { ComboStat } from "./stats";
import type { SeasonOption, TableFormat } from "./table";
import { seasonQuery } from "./table";

export type NewsMatch = {
  teamA: string;
  teamB: string;
  winsA: number;
  winsB: number;
  division: string;
  matchDate: string | null;
  id: number;
  slugA: string;
  slugB: string;
  logoA: string | null;
  logoB: string | null;
  divisionNo: number;
  dach2027?: boolean;
  overtime: number;
  awarded: boolean;
  winner: MatchListItem["winner"];
  decidedBy?: DuelDecision;
};

export type NewsRecap = {
  spieltag: string;
  dateFrom: string | null;
  dateTo: string | null;
  headline: string;
  intro: string;
  matches: NewsMatch[];
  matchdayId: number;
  matchdayNo: number;
  setNo: number | null;
  headlineMatchId: number;
  draws: number;
  scheduled: number;
};

export type NewsPost = {
  id: number;
  slug: string;
  title: string;
  body: string;
  season: number | null;
  publishedAt: string;
  pinned: boolean;
};

export type NewsResponse = {
  season: number | null;
  items: NewsRecap[];
  generatedAt: number;
  currentSeason: number | null;
  seasonOptions: SeasonOption[];
  posts: NewsPost[];
};

export function useNews(season?: number) {
  return useQuery({
    queryKey: ["news", season ?? null],
    queryFn: ({ signal }) => getJSON<NewsResponse>(`/api/public/news${seasonQuery(season)}`, signal),
    placeholderData: keepPreviousData,
  });
}

export type NewsPostResponse = NewsPost & { seasonName: string | null };

export function useNewsPost(slug: string) {
  return useQuery({
    queryKey: ["news", "post", slug],
    queryFn: ({ signal }) => getJSON<NewsPostResponse>(`/api/public/news/${slug}`, signal),
  });
}

export type PageResponse = { slug: string; title: string; body: string; updatedAt: string | null };

// useSite says which optional areas and pages have content, so the shell
// links only those.
export function useSite() {
  return useQuery({
    queryKey: ["site"],
    queryFn: ({ signal }) => getJSON<SiteContent>("/api/public/site", signal),
    staleTime: 5 * 60_000,
  });
}

export function usePage(slug: string) {
  return useQuery({
    queryKey: ["page", slug],
    queryFn: ({ signal }) => getJSON<PageResponse>(`/api/public/page/${slug}`, signal),
  });
}

export type RecapTeam = { team: string; slug: string; logoSlug: string | null };

export type RecapStanding = {
  rank: number;
  team: string;
  slug: string;
  points: number;
  logoSlug: string | null;
  wins: number;
  draws: number;
  losses: number;
  gameWins: number;
  gameLosses: number;
};

export type RecapDivision = {
  division: string;
  divisionNo: number;
  hasPlayoffs: boolean;
  leader: RecapStanding | null;
  champion: RecapTeam | null;
  runnerUp: RecapTeam | null;
  third: RecapTeam | null;
  topPlayers: EloPlayer[];
};

export type RecapResponse = {
  season: number | null;
  seasonName: string | null;
  format: TableFormat;
  currentSeason: number | null;
  isCurrent: boolean;
  complete: boolean;
  divisions: RecapDivision[];
  totals: {
    matches: number;
    scheduled: number;
    games: number;
    overtimeGames: number;
    overtimePercent: number;
    drawnGames: number;
    deciders: number;
    players: number;
    timedDraws: number;
  };
  inks: { mostPlayed: ComboStat | null; best: ComboStat | null; minDecks: number };
  biggestWins: MatchListItem[];
  seasonOptions: SeasonOption[];
  generatedAt: number;
};

export function useRecap(season?: number) {
  return useQuery({
    queryKey: ["recap", season ?? null],
    queryFn: ({ signal }) => getJSON<RecapResponse>(`/api/public/recap${seasonQuery(season)}`, signal),
    placeholderData: keepPreviousData,
  });
}
