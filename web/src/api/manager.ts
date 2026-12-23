import { hashKey, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postFile, postJSON } from "./client";
import type { DuelDecision, Stage } from "./matches";
import type { FormResult } from "./table";
import type { RosterRole } from "./teams";

export type ManagerTeamRef = { slug: string; name: string; logoUrl: string | null };

// A season under the 2027 concept has its own steps for the roster and the rules.
export type OnboardingStepName = "profile" | "logo" | "roster" | "rules" | "discord" | "country" | "dach_roster" | "helpers" | "dach_rules";

// A manual step is ticked by the manager; the others follow from the team's data.
export type OnboardingStep = { step: OnboardingStepName; done: boolean; manual: boolean; doneAt: string | null };

export type ManagerMatch = {
  id: number;
  stage: Stage;
  matchday: string | null;
  scheduledAt: string | null;
  opponent: { slug: string; name: string };
  isA: boolean;
  published: boolean;
  hasResult: boolean;
  scoreFor: number | null;
  scoreAgainst: number | null;
  result: FormResult | null;
  decidedBy?: DuelDecision;
  // Who judges and streams it, and where to watch: the stream, and the recording once there is one.
  judge: string | null;
  streamer: string | null;
  streamUrl: string | null;
  vodUrl: string | null;
};

export type ManagerTeam = {
  team: {
    slug: string;
    name: string;
    short: string | null;
    discord: string;
    founded: string;
    logoUrl: string | null;
    logoScale: number;
    // Null until a manager agreed to publish the links and Discord.
    consent: Consent | null;
    // Only the team's own managers may agree; an admin may only withdraw.
    canConsent: boolean;
  } & TeamLinks;
  season: { id: number; name: string } | null;
  division: number | null;
  dach2027?: boolean;
  roster: { slug: string; name: string; role: RosterRole }[];
  matches: ManagerMatch[];
  onboarding: OnboardingStep[];
};

export const teamLinkKeys = ["homepage", "instagram", "twitch", "youtube", "twitterX"] as const;

export type TeamLinks = Record<(typeof teamLinkKeys)[number], string>;

export type Consent = { at: string; by: string | null };

export type TeamProfile = TeamLinks & { discord: string; founded: string };

const teamKey = (slug: string) => ["manager", "team", slug] as const;

export function useManagerTeams() {
  return useQuery({
    queryKey: ["manager", "teams"],
    queryFn: ({ signal }) => getJSON<ManagerTeamRef[]>("/api/manager/teams", signal),
  });
}

export function useManagerTeam(slug: string) {
  return useQuery({
    queryKey: teamKey(slug),
    queryFn: ({ signal }) => getJSON<ManagerTeam>(`/api/manager/team/${encodeURIComponent(slug)}`, signal),
  });
}

// Every change answers with the whole team, which replaces the cached one. The
// profile and logo show on the public pages, so the rest is refetched.
function useTeamMutation<V>(slug: string, fn: (path: string, vars: V) => Promise<ManagerTeam>) {
  const client = useQueryClient();
  const key = teamKey(slug);
  return useMutation({
    mutationFn: (vars: V) => fn(`/api/manager/team/${encodeURIComponent(slug)}`, vars),
    onSuccess: (body) => {
      client.setQueryData(key, body);
      const hash = hashKey(key);
      void client.invalidateQueries({ predicate: (q) => q.queryHash !== hash && q.queryKey[0] !== "auth" });
    },
  });
}

export const useSaveProfile = (slug: string) => useTeamMutation(slug, (path, v: TeamProfile) => postJSON<ManagerTeam>(`${path}/profile`, v));

export const useSetTeamConsent = (slug: string) => useTeamMutation(slug, (path, consent: boolean) => postJSON<ManagerTeam>(`${path}/consent`, { consent }));

export const useUploadTeamLogo = (slug: string) => useTeamMutation(slug, (path, file: File) => postFile<ManagerTeam>(`${path}/logo`, file));

export const useDeleteTeamLogo = (slug: string) => useTeamMutation<void>(slug, (path) => postJSON<ManagerTeam>(`${path}/logo/delete`, {}));

export const useSetOnboarding = (slug: string) =>
  useTeamMutation(slug, (path, v: { step: OnboardingStepName; done: boolean }) => postJSON<ManagerTeam>(`${path}/onboarding/${v.step}`, { done: v.done }));
