import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

// The match schedule (/admin/spielplan).

export type ScheduleTeam = { id: number; name: string; slug: string; division: number };

export type ScheduleAccount = { id: number; name: string };

// A match's stream belongs to a streamer profile, which needn't have an account.
export type ScheduleStreamer = { id: number; name: string };

export type ScheduleMatch = {
  id: number;
  stage: string;
  // Null for a regular match, which has a matchday instead.
  stageLabel: string | null;
  matchdayId: number | null;
  matchdayNo: number | null;
  teamA: ScheduleTeam;
  teamB: ScheduleTeam;
  scheduledAt: string | null;
  // scheduledAt in German local time, "2026-09-10T19:30".
  matchDate: string | null;
  published: boolean;
  hasResult: boolean;
  official: boolean;
  isLive: boolean;
  inReview?: boolean;
  featured: boolean;
  blindMode: boolean;
  streamUrl: string | null;
  vodUrl: string | null;
  judge: ScheduleAccount | null;
  streamer: ScheduleStreamer | null;
  imported: boolean;
  games: number;
  decks: number;
  // Still without a date after the matchday's reporting deadline: the league sets one.
  dateOverdue: boolean;
};

export type AdminSchedule = {
  // The season shown; null only while there is no season.
  season: { id: number; name: string; current: boolean } | null;
  seasons: { id: number; name: string; current: boolean }[];
  matchdays: { id: number; no: number; dateFrom: string; dateTo: string; reportBy: string }[];
  // Entered teams by division, without qualifier teams.
  teams: ScheduleTeam[];
  matches: ScheduleMatch[];
  judges: ScheduleAccount[];
  streamers: ScheduleStreamer[];
};

// What a match form sends; scheduledAt is German local time or null. The
// server says which field is missing.
export type MatchSettings = {
  matchday: number | null;
  teamA: number | null;
  teamB: number | null;
  scheduledAt: string | null;
  streamUrl: string | null;
  vodUrl: string | null;
  featured: boolean;
  blindMode: boolean;
  judge: number | null;
  streamer: number | null;
};

export type PlannedMatch = { matchdayNo: number; teamA: ScheduleTeam; teamB: ScheduleTeam };

// The division's schedule as it would be after generating, for a format with a
// fixed single round robin (dach2027).
export type RoundRobinCheck = {
  ok: boolean;
  teams: number;
  pairs: number;
  wantPairs: number;
  repeats: number;
  perMatchday: number[];
  wantPerMatchday: number;
  minAppearances: number;
  maxAppearances: number;
  elsewhere: number;
  relegationPending: boolean;
};

export type SchedulePlan = {
  matches: PlannedMatch[];
  skipped: number;
  unplaced: PlannedMatch[];
  applied: boolean;
  check: RoundRobinCheck | null;
};

export function useAdminSchedule(season: number | undefined) {
  return useQuery({
    queryKey: ["admin", "schedule", season ?? null],
    queryFn: ({ signal }) => getJSON<AdminSchedule>(`/api/admin/schedule${season ? `?season=${season}` : ""}`, signal),
  });
}

// Matches show on the public calendar, tables and team pages, so everything is refetched.
function useScheduleMutation<V, R>(fn: (vars: V) => Promise<R>) {
  const client = useQueryClient();
  return useMutation({ mutationFn: fn, onSuccess: () => void client.invalidateQueries() });
}

export const useCreateScheduledMatch = () =>
  useScheduleMutation((v: MatchSettings & { season: number }) => postJSON<ScheduleMatch>("/api/admin/schedule", v));

export const useUpdateScheduledMatch = () =>
  useScheduleMutation((v: MatchSettings & { id: number }) => {
    const { id, ...settings } = v;
    return postJSON<ScheduleMatch>(`/api/admin/schedule/${id}`, settings);
  });

export const useDeleteScheduledMatch = () => useScheduleMutation((id: number) => postJSON<null>(`/api/admin/schedule/${id}/delete`, {}));

// The preview (dryRun) changes nothing, so it is a query.
export function useSchedulePreview(season: number, division: number) {
  return useQuery({
    queryKey: ["admin", "schedule", "generate", season, division],
    queryFn: () => postJSON<SchedulePlan>("/api/admin/schedule/generate", { season, division, dryRun: true }),
    retry: false,
    gcTime: 0,
  });
}

export const useGenerateSchedule = () =>
  useScheduleMutation((v: { season: number; division: number }) => postJSON<SchedulePlan>("/api/admin/schedule/generate", { ...v, dryRun: false }));
