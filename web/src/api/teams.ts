import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";
import type { DuelDecision, Stage, MatchStatus } from "./matches";
import { seasonQuery } from "./table";

export type TeamListItem = {
  id: number;
  name: string;
  short: string | null;
  division: string;
  logoSlug: string | null;
  logoScale: number;
  active: number;
  sortOrder: number;
  slug: string;
  divisionNo: number | null;
  isQualifier: boolean;
  founded: string | null;
  players: number;
};

export function useTeams(season?: number) {
  return useQuery({
    queryKey: ["teams", season ?? null],
    queryFn: ({ signal }) => getJSON<TeamListItem[]>(`/api/teams${seasonQuery(season)}`, signal),
    placeholderData: keepPreviousData,
  });
}

// Each team with a logo, by slug: the logo's version for ?v=, and the logo
// scale set in the admin for logos not at 1.
export type TeamLogos = { teams: Record<string, string>; scales?: Record<string, number> };

export function useTeamLogos() {
  return useQuery({
    queryKey: ["logos"],
    queryFn: ({ signal }) => getJSON<TeamLogos>("/api/public/logos", signal),
    staleTime: 5 * 60_000,
  });
}

export type RosterRole = "captain" | "player" | "sub";

export type TeamRecord = {
  played: number;
  wins: number;
  draws: number;
  losses: number;
  points: number;
  gameWins: number;
  gameLosses: number;
};

export type RosterPlayer = {
  slug: string;
  name: string;
  role: string | null;
  imageUrl: string | null;
  nickname: string | null;
  rosterRole: RosterRole;
  // In the roster's season, for this team; null without a game. winRate is 0 to 1.
  stats: { games: number; winRate: number; elo: number | null } | null;
};

// The rank by the results up to and including the matchday.
export type TablePosition = { matchday: number; rank: number };

export type TeamMatch = {
  id: number;
  opponent: string;
  opponentSlug: string;
  opponentLogo: string | null;
  matchDate: string | null;
  spieltag: string;
  streamUrl: string | null;
  ownScore?: number;
  oppScore?: number;
  result?: "W" | "D" | "L";
  season: number;
  stage: Stage;
  stageLabel: string | null;
  status: MatchStatus;
  scheduledAt: string | null;
  isLive: boolean;
  vodUrl: string | null;
  home: boolean;
  awarded: boolean;
  deciders: number;
  overtime: number;
  decidedBy?: DuelDecision;
};

export type InkStat = {
  combo: string;
  label: string;
  decks: number;
  games: number;
  wins: number;
  winrate: number;
  losses: number;
  draws: number;
  inks: string[];
};

export type TeamSeasonRow = {
  season: number;
  seasonName: string;
  current: boolean;
  division: string;
  divisionNo: number;
  isQualifier: boolean;
  rank: number | null;
  teams: number;
  record: TeamRecord | null;
};

export type TeamDetail = {
  team: { name: string; short: string | null; division: string; logoSlug: string | null; slug: string; divisionNo: number | null };
  season: number | null;
  rank: number | null;
  record: TeamRecord | null;
  socials: Record<"homepage" | "instagram" | "twitch" | "youtube" | "twitter", string | null>;
  manager: { name: string; imageUrl: string | null; slug: string } | null;
  captain: { name: string; imageUrl: string | null; slug: string } | null;
  players: RosterPlayer[];
  played: TeamMatch[];
  upcoming: TeamMatch[];
  inkPreferences: InkStat[];
  generatedAt: number;
  seasonName: string | null;
  rosterSeasonName: string | null;
  active: boolean;
  founded: string | null;
  discord: string | null;
  history: TeamSeasonRow[];
  // Of the season the rank is from, oldest first.
  positions: TablePosition[];
};

export function useTeam(slug: string | undefined) {
  return useQuery({
    queryKey: ["team", slug],
    queryFn: ({ signal }) => getJSON<TeamDetail>(`/api/public/team/${encodeURIComponent(slug!)}`, signal),
    enabled: slug !== undefined,
  });
}
