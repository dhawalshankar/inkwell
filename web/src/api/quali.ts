import { useMutation, useQuery } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";
import type { TableFormat } from "./table";

export type TournamentStatus = "setup" | "running" | "complete";

export type Tournament = {
  id: number;
  name: string;
  slug: string;
  status: TournamentStatus;
  currentRound: number;
  roundsTotal: number;
  gamesPerMatch: number;
  publicVisible: boolean;
  // Milliseconds since the epoch, like the original.
  timerEndsAt: number | null;
  decksPublished: boolean;
  format: TableFormat;
  seasonName: string | null;
  ratingSeasonId: number | null;
  startsAt: string | null;
  registrationUntil: string | null;
  registrationOpen: boolean;
  roundMinutes: number;
  info: string | null;
  participants: number;
};

export type Standing = {
  id: number;
  name: string;
  seed: number;
  rank: number;
  wins: number;
  losses: number;
  draws: number;
  byes: number;
  matchPoints: number;
  omw: number;
  gw: number;
  ogw: number;
  played: number;
  dropped: boolean;
  slug: string;
  logoUrl: string | null;
  gamesWon: number;
  gamesPlayed: number;
  checkedIn: boolean;
};

export type ResultStatus = "pending" | "reported" | "conflict" | "confirmed";

export type Pairing = {
  reportConflict: boolean;
  id: number;
  table: number | null;
  teamA: string;
  aParticipantId: number;
  bParticipantId: number | null;
  teamB: string | null;
  aGameWins: number;
  bGameWins: number;
  intentionalDraw: boolean;
  resultStatus: ResultStatus;
  outcome: "a" | "b" | "draw" | "bye" | null;
  matchId: number | null;
  draftPhase: string | null;
  spectator: unknown;
  slugA: string;
  slugB: string | null;
};

export type Round = { round: number; status: "running" | "complete"; pairings: Pairing[]; startedAt: string; timerEndsAt: number | null };

export type TournamentCurrent = { tournament: Tournament | null; standings: Standing[]; rounds: Round[] };

export type TournamentDeckCard = { cardId: string | null; fullName: string; count: number; ink: string | null; cost: number | null; imageUrl: string | null };

export type TournamentDeck = {
  id: number;
  playerName: string;
  deckName: string | null;
  inks: string;
  cardCount: number | null;
  cards: TournamentDeckCard[];
  playerSlug: string;
  ink: string;
};

export type TournamentDecks = {
  tournament: { name: string; slug: string } | null;
  closed: boolean;
  teams: { teamName: string; slug: string; decks: TournamentDeck[] }[];
};

export type TournamentTeam = {
  team: { slug: string; name: string };
  logoUrl: string | null;
  players: { slug: string; name: string; nickname: string | null; photoUrl: string | null }[];
};

export type RegistrationPlayer = { name: string; nickname: string | null };

export type Registration = {
  teamName: string;
  email: string;
  managerName: string;
  discordUsername: string;
  players: RegistrationPlayer[];
  website: string;
};

export const livePoll = 10_000;

export function useTournamentCurrent(poll = false) {
  return useQuery({
    queryKey: ["tournament-current"],
    queryFn: ({ signal }) => getJSON<TournamentCurrent>("/api/public/tournament-current", signal),
    refetchInterval: poll ? livePoll : false,
  });
}

export function useTournamentDecks() {
  return useQuery({
    queryKey: ["tournament-current", "decks"],
    queryFn: ({ signal }) => getJSON<TournamentDecks>("/api/public/tournament-current/decks", signal),
  });
}

export function useTournamentTeam(slug: string | undefined) {
  return useQuery({
    queryKey: ["tournament-current", "team", slug],
    queryFn: ({ signal }) => getJSON<TournamentTeam>(`/api/public/tournament-current/team/${encodeURIComponent(slug!)}`, signal),
    enabled: !!slug,
  });
}

export const useRegisterTeam = () => useMutation({ mutationFn: (v: Registration) => postJSON<{ ok: boolean }>("/api/quali/register", v) });

// registrationOpen is the admin's switch; the deadline counts too.
export function registrationOpen(t: Tournament, now = Date.now()) {
  return t.registrationOpen && (t.registrationUntil === null || Date.parse(t.registrationUntil) > now);
}

export const percent = (v: number) => `${(v * 100).toFixed(1).replace(".", ",")} %`;
