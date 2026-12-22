import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";
import type { DuelDecision } from "./matches";
import { seasonQuery } from "./table";

export type TeamEntry = { rank: number; team: string; slug: string; points: number; logoSlug: string | null };

export type BracketMatch = {
  id: number;
  stage: string;
  teamA: string;
  teamB: string;
  slugA: string;
  slugB: string;
  logoA: string | null;
  logoB: string | null;
  winner: string | null;
  published: boolean;
  hasResult: boolean;
  matchDate: string | null;
  scheduledAt: string | null;
  streamUrl: string | null;
  isLive: boolean;
  inReview?: boolean;
  scoreA: number | null;
  scoreB: number | null;
  deciders: number;
  decidedBy?: DuelDecision;
};

export type PostseasonDivision = {
  division: string;
  divisionNo: number;
  top4: TeamEntry[];
  semi1: BracketMatch | null;
  semi2: BracketMatch | null;
  final: BracketMatch | null;
  third: BracketMatch | null;
  hasPlayoffs: boolean;
};

export type RelegationMatch = {
  id: number;
  type: "div1_relegation" | "qualifier_relegation";
  teamA: string;
  teamB: string;
  slugA: string;
  slugB: string;
  logoA: string | null;
  logoB: string | null;
  winner: "A" | "B" | null;
  winnerTeam: string | null;
  scheduledAt: number | null;
  resolvedAt: number | null;
  notes: string | null;
  scoreA: number | null;
  scoreB: number | null;
  isLive: boolean;
  inReview?: boolean;
  decidedBy?: DuelDecision;
};

export type RelegationPlan = {
  directMoves: number;
  expansion: boolean;
  down: TeamEntry[];
  up: TeamEntry[];
  out: TeamEntry[];
  relegationUpper: TeamEntry | null;
  relegationLower: TeamEntry | null;
  qualifierRelegation: TeamEntry | null;
};

export type PostseasonResponse = {
  season: number | null;
  divisions: PostseasonDivision[];
  relegation: RelegationMatch[];
  relegationPreview: { plan: RelegationPlan } | null;
  generatedAt: number;
  format: string;
};

export function usePostseason(season?: number) {
  return useQuery({
    queryKey: ["postseason", season ?? null],
    queryFn: ({ signal }) => getJSON<PostseasonResponse>(`/api/public/postseason${seasonQuery(season)}`, signal),
    placeholderData: keepPreviousData,
  });
}
