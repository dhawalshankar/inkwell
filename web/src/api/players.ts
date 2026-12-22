import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";
import type { SeasonOption } from "./table";
import { seasonQuery } from "./table";
import type { RosterRole } from "./teams";

export type PlayerTeam = {
  name: string;
  short: string | null;
  logoSlug: string | null;
  slug: string;
  division: string;
  divisionNo: number;
};

export type PlayerListItem = {
  slug: string;
  name: string;
  role: string | null;
  imageUrl: string | null;
  team: PlayerTeam;
  nickname: string | null;
  rosterRole: RosterRole;
};

export type PlayersResponse = {
  season: number | null;
  players: PlayerListItem[];
  currentSeason: number | null;
  seasonOptions: SeasonOption[];
  generatedAt: number;
};

export function usePlayers(season?: number) {
  return useQuery({
    queryKey: ["players", season ?? null],
    queryFn: ({ signal }) => getJSON<PlayersResponse>(`/api/players/index${seasonQuery(season)}`, signal),
    placeholderData: keepPreviousData,
  });
}

export type RecentTable = {
  matchId: number;
  date: string | null;
  opponent: string;
  tableIndex: number;
  ink: string | null;
  gamesWon: number;
  gamesLost: number;
  hadOvertime: boolean;
  tableNo: number;
  isDecider: boolean;
  gamesDrawn: number;
  opponentSlug: string;
  opponentPlayer: string | null;
  opponentPlayerSlug: string | null;
  team: string;
  teamSlug: string;
  season: number;
  spieltag: string;
  timedDraw?: boolean;
  stageLabel: string | null;
  scheduledAt: string | null;
};

export type PlayedDeck = {
  submissionId: number;
  matchId: number;
  deckName: string | null;
  inks: string[];
  matchLabel: string;
  matchDate: string | null;
  imageUrl: string | null;
  deckId: number;
};

export type InkPlay = {
  ink: string;
  count: number;
  wins: number;
  losses: number;
  draws: number;
  label: string;
  inks: string[];
  winrate: number;
};

export type PlayerDetail = {
  slug: string;
  playedDecks: PlayedDeck[];
  player: { name: string; nickname: string | null; discord: string | null; imageUrl: string | null; role: string | null };
  currentTeam: PlayerTeam | null;
  teamHistory: { season: number; team: PlayerTeam; role: string | null; isCurrent: boolean; seasonName: string; rosterRole: RosterRole }[];
  stats: {
    appearances: number;
    gamesPlayed: number;
    gamesWon: number;
    gamesLost: number;
    winRate: number;
    overtimeAppearances: number;
    gamesDrawn: number;
  };
  inkPlay: InkPlay[];
  recent: RecentTable[];
  generatedAt: number;
};

export function usePlayer(slug: string | undefined) {
  return useQuery({
    queryKey: ["player", slug],
    queryFn: ({ signal }) => getJSON<PlayerDetail>(`/api/player/${encodeURIComponent(slug!)}`, signal),
    enabled: slug !== undefined,
  });
}
