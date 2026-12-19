import { useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";

type TeamRef = { slug: string; name: string };

export type DuelAdminConfirmation = {
  id: number;
  matchId: number;
  stage: string;
  matchdayNo: number | null;
  teamA: TeamRef;
  teamB: TeamRef;
  team: TeamRef;
  revision: number;
  eventSeq: number;
  adminId: number | null;
  // "" when the account has no name; never the email.
  admin: string;
  reason: string;
  confirmedAt: string;
};

export type DuelAdminConfirmations = {
  season: { id: number; name: string } | null;
  entries: DuelAdminConfirmation[];
};

export function useDuelAdminConfirmations() {
  return useQuery({
    queryKey: ["admin", "duel-confirmations"],
    queryFn: ({ signal }) => getJSON<DuelAdminConfirmations>("/api/admin/duel-confirmations", signal),
  });
}
