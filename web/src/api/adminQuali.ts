import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";
import type { CompetitionFormat } from "./admin";
import type { Pairing, Standing, TournamentStatus } from "./quali";

export type AdminTournament = {
  id: number;
  slug: string;
  name: string;
  seasonId: number | null;
  seasonName: string | null;
  // The season whose ELO the individual Bo3s count toward; seasonId is the
  // one whose relegation the tournament decides.
  ratingSeasonId: number | null;
  ratingSeasonName: string | null;
  format: CompetitionFormat;
  startsAt: string | null;
  registrationUntil: string | null;
  registrationOpen: boolean;
  public: boolean;
  roundsTotal: number;
  roundMinutes: number;
  info: string;
  status: TournamentStatus;
  currentRound: number;
  participants: number;
  pending: number;
  createdAt: string;
  finishedAt: string | null;
};

export type TournamentSettings = {
  seasonId: number | null;
  name: string;
  startsAt: string | null;
  registrationUntil: string | null;
  registrationOpen: boolean;
  public: boolean;
  roundsTotal: number;
  roundMinutes: number;
  info: string;
};

export type AdminParticipant = {
  id: number;
  team: { slug: string; name: string };
  seed: number;
  checkedInAt: string | null;
  droppedAt: string | null;
  droppedAfter: number | null;
  players: number;
  decks: number;
};

export type Report = { gamesA: number; gamesB: number; intentionalDraw: boolean; at: string };

export type AdminPairing = Pairing & { reportA: Report | null; reportB: Report | null };

export type AdminRound = { round: number; status: "running" | "complete"; startedAt: string; timerEndsAt: string | null; pairings: AdminPairing[] };

export type AdminRegistration = {
  id: number;
  teamName: string;
  email: string | null;
  managerName: string | null;
  discord: string | null;
  players: { name: string; nickname: string | null }[];
  status: "pending" | "approved" | "declined";
  createdAt: string;
  decidedAt: string | null;
  team: { slug: string; name: string } | null;
};

export type TournamentRating = {
  locked: boolean;
  assignment: { reason: string; at: string; by: string | null } | null;
};

export type StartBlocked = "open" | "all_played" | "too_few" | "finished";

export type AdminTournamentDetail = {
  tournament: AdminTournament;
  participants: AdminParticipant[];
  rounds: AdminRound[];
  standings: Standing[];
  registrations: AdminRegistration[];
  rating: TournamentRating;
  conflicts: number;
  canStartRound: boolean;
  blocked: StartBlocked | null;
  canFinish: boolean;
};

export type Approval = { team: { slug: string; name: string }; link: string; mailed: boolean };

// teamId null creates a team; players has an entry per registered name, null for a new person.
export type ApprovalChoice = { teamId: number | null; players: (number | null)[] };

export type ResultInput = { gamesA: number; gamesB: number; intentionalDraw: boolean } | { clear: true };

const listKey = ["admin", "quali"] as const;
const detailKey = (id: number) => ["admin", "quali", id] as const;

export function useAdminTournaments() {
  return useQuery({
    queryKey: listKey,
    queryFn: ({ signal }) => getJSON<{ tournaments: AdminTournament[] }>("/api/admin/quali", signal),
  });
}

export function useAdminTournament(id: number | null) {
  return useQuery({
    queryKey: detailKey(id ?? 0),
    queryFn: ({ signal }) => getJSON<AdminTournamentDetail>(`/api/admin/quali/${id}`, signal),
    enabled: id !== null,
    refetchInterval: 15_000,
  });
}

// Every change answers with the whole tournament; the list, the activity log
// and the public pages follow.
function useDetailMutation<V>(fn: (vars: V) => Promise<AdminTournamentDetail>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (body) => {
      client.setQueryData(detailKey(body.tournament.id), body);
      void client.invalidateQueries({ queryKey: listKey, exact: true });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
      void client.invalidateQueries({ queryKey: ["tournament-current"] });
    },
  });
}

export const useCreateTournament = () => useDetailMutation((v: TournamentSettings) => postJSON<AdminTournamentDetail>("/api/admin/quali", v));

export const useUpdateTournament = (id: number) =>
  useDetailMutation((v: TournamentSettings) => postJSON<AdminTournamentDetail>(`/api/admin/quali/${id}`, v));

export function useDeleteTournament() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => postJSON<null>(`/api/admin/quali/${id}/delete`, {}),
    onSuccess: () => void client.invalidateQueries({ queryKey: ["admin"] }),
  });
}

export const useStartRound = (id: number) => useDetailMutation(() => postJSON<AdminTournamentDetail>(`/api/admin/quali/${id}/rounds`, {}));

export const useRoundTimer = (id: number) =>
  useDetailMutation((v: { minutes?: number; stop?: boolean }) => postJSON<AdminTournamentDetail>(`/api/admin/quali/${id}/timer`, v));

export const useReplacePairings = (id: number) =>
  useDetailMutation((pairings: { a: number; b: number | null }[]) => postJSON<AdminTournamentDetail>(`/api/admin/quali/${id}/pairings`, { pairings }));

export const useSetRatingSeason = (id: number) =>
  useDetailMutation((v: { ratingSeasonId: number | null; reason: string }) =>
    postJSON<AdminTournamentDetail>(`/api/admin/quali/${id}/rating-season`, v),
  );

export const useFinishTournament = (id: number) => useDetailMutation(() => postJSON<AdminTournamentDetail>(`/api/admin/quali/${id}/finish`, {}));

export const useDeclineRegistration = () =>
  useDetailMutation((reg: number) => postJSON<AdminTournamentDetail>(`/api/admin/quali/registrations/${reg}/decline`, {}));

export const useCheckIn = () =>
  useDetailMutation(({ participant, checkedIn }: { participant: number; checkedIn: boolean }) =>
    postJSON<AdminTournamentDetail>(`/api/admin/quali/participants/${participant}/checkin`, { checkedIn }),
  );

export const useDropParticipant = () =>
  useDetailMutation(({ participant, dropped }: { participant: number; dropped: boolean }) =>
    postJSON<AdminTournamentDetail>(`/api/admin/quali/participants/${participant}/drop`, { dropped }),
  );

export const useSetResult = () =>
  useDetailMutation(({ pairing, result }: { pairing: number; result: ResultInput }) =>
    postJSON<AdminTournamentDetail>(`/api/admin/quali/pairings/${pairing}/result`, result),
  );

export function useApproveRegistration(tournament: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ registration, ...choice }: ApprovalChoice & { registration: number }) =>
      postJSON<Approval>(`/api/admin/quali/registrations/${registration}/approve`, choice),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: detailKey(tournament) });
      void client.invalidateQueries({ queryKey: listKey, exact: true });
      for (const key of ["audit", "teams", "players"]) void client.invalidateQueries({ queryKey: ["admin", key] });
      void client.invalidateQueries({ queryKey: ["tournament-current"] });
    },
  });
}
