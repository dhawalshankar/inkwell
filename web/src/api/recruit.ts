import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { TestLink } from "./adminJudges";
import { getJSON, postJSON } from "./client";

export type RecruitKind = "judge" | "streamer";

export type RecruitLinkInfo = { kind: RecruitKind; label: string; expiresAt: string };

export function useRecruitLink(token: string) {
  return useQuery({
    queryKey: ["recruit", token],
    enabled: token !== "",
    retry: false,
    queryFn: () => postJSON<RecruitLinkInfo>("/api/recruit", { token }),
  });
}

export type Application = {
  token: string;
  name: string;
  email: string;
  discordUsername: string;
  streamUrl: string;
  message: string;
  website: string;
};

export function useApply(kind: RecruitKind) {
  return useMutation({ mutationFn: (a: Application) => postJSON<{ ok: boolean; testToken: string | null }>(`/api/recruit/${kind}`, a) });
}

export type RecruitLink = {
  id: number;
  kind: RecruitKind;
  label: string;
  maxUses: number | null;
  uses: number;
  createdAt: string;
  expiresAt: string;
  revokedAt: string | null;
  usable: boolean;
};

export type RecruitApplication = {
  id: number;
  kind: RecruitKind;
  name: string;
  email: string;
  discord: string;
  streamUrl: string | null;
  message: string | null;
  linkLabel: string | null;
  createdAt: string;
  status: "open" | "invited" | "declined";
  handledAt: string | null;
  test: TestLink | null;
};

export type AdminRecruit = {
  links: RecruitLink[];
  applications: RecruitApplication[];
  mail: boolean;
  invite?: string;
  mailed?: boolean;
};

export type NewRecruitLink = { kind: RecruitKind; label: string; maxUses: number | null; days: number };

const adminKey = ["admin", "recruit"] as const;

export function useAdminRecruit() {
  return useQuery({ queryKey: adminKey, queryFn: ({ signal }) => getJSON<AdminRecruit>("/api/admin/recruit", signal) });
}

function useRecruitMutation<V>(fn: (vars: V) => Promise<AdminRecruit>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (body) => {
      client.setQueryData(adminKey, body);
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
      void client.invalidateQueries({ queryKey: ["admin", "accounts"] });
    },
  });
}

export function useCreateRecruitLink() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (v: NewRecruitLink) => postJSON<{ link: RecruitLink; url: string }>("/api/admin/recruit/links", v),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: adminKey });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
    },
  });
}

export const useRevokeRecruitLink = () => useRecruitMutation((id: number) => postJSON<AdminRecruit>(`/api/admin/recruit/links/${id}/revoke`, {}));

export const useInviteApplicant = () => useRecruitMutation((id: number) => postJSON<AdminRecruit>(`/api/admin/recruit/applications/${id}/invite`, {}));

export const useDeclineApplication = () => useRecruitMutation((id: number) => postJSON<AdminRecruit>(`/api/admin/recruit/applications/${id}/decline`, {}));

export const useDeleteApplication = () => useRecruitMutation((id: number) => postJSON<AdminRecruit>(`/api/admin/recruit/applications/${id}/delete`, {}));
