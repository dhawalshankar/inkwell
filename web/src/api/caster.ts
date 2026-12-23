import { useQuery } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";
import type { DuelDecision, Stage } from "./matches";
import type { RoomPhase } from "./room";
import type { TeamRef } from "./streams";
import type { FormResult } from "./table";

export type BriefingSide = "a" | "b";

export type BriefingPlayer = { slug: string; name: string; role: string | null; elo: number | null; games: number; wins: number };

export type BriefingTeam = {
  side: BriefingSide;
  slug: string;
  name: string;
  logoUrl: string | null;
  division: number | null;
  rank: number | null;
  points: number | null;
  form: FormResult[];
  roster: BriefingPlayer[];
  inks: { combo: string; games: number }[];
  lastMatches: { matchId: number; date: string | null; opponent: TeamRef; scoreFor: number; scoreAgainst: number; result: FormResult | null; decidedBy?: DuelDecision }[];
};

export type BriefingDeck = {
  side: BriefingSide;
  table: number | null;
  player: { slug: string; name: string } | null;
  inks: string[] | null;
  deckUrl: string | null;
};

export type Briefing = {
  match: {
    id: number;
    stage: Stage;
    matchday: string | null;
    division: number | null;
    dach2027?: boolean;
    scheduledAt: string | null;
    streamUrl: string | null;
    phase: RoomPhase | null;
  };
  teams: BriefingTeam[];
  headToHead: { matchId: number; date: string | null; season: string; scoreA: number; scoreB: number; result: FormResult | null; decidedBy?: DuelDecision }[];
  decks: BriefingDeck[];
  streamer: { name: string } | null;
  coStreamer: string | null;
};

const refreshMs = 60_000;

// The token travels in the body, never in a URL, so it stays out of proxy logs.
export function useCasterBriefing(token: string) {
  return useQuery({
    queryKey: ["caster", token],
    queryFn: () => postJSON<Briefing>("/api/caster", { token }),
    enabled: token !== "",
    retry: false,
    refetchInterval: (q) => (q.state.data ? refreshMs : false),
  });
}

export function useStreamerBriefing(matchId: number) {
  return useQuery({
    queryKey: ["streamer", "briefing", matchId],
    queryFn: ({ signal }) => getJSON<Briefing>(`/api/streamer/matches/${matchId}/briefing`, signal),
    refetchInterval: refreshMs,
  });
}
