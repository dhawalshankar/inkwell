import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postFile, postJSON } from "./client";

export type SponsorTier = "main" | "gold" | "silver" | "partner";

export type Sponsor = {
  slug: string;
  name: string;
  tier: SponsorTier;
  tagline: string | null;
  description: string;
  url: string | null;
  logoUrl: string | null;
};

export function useSponsors() {
  return useQuery({ queryKey: ["sponsors"], queryFn: ({ signal }) => getJSON<{ sponsors: Sponsor[] }>("/api/public/sponsors", signal) });
}

export function useSponsor(slug: string | undefined) {
  return useQuery({
    queryKey: ["sponsors", slug],
    enabled: !!slug,
    queryFn: ({ signal }) => getJSON<Sponsor>(`/api/public/sponsors/${slug}`, signal),
  });
}

export type AdminSponsor = Sponsor & { id: number; active: boolean; position: number };

export type AdminSponsors = { sponsors: AdminSponsor[]; tiers: SponsorTier[] };

export type SponsorInput = {
  slug: string;
  name: string;
  tier: SponsorTier;
  tagline: string;
  description: string;
  url: string;
  active: boolean;
};

const adminKey = ["admin", "sponsors"] as const;

export function useAdminSponsors() {
  return useQuery({ queryKey: adminKey, queryFn: ({ signal }) => getJSON<AdminSponsors>("/api/admin/sponsors", signal) });
}

function useSponsorMutation<V>(fn: (vars: V) => Promise<AdminSponsors>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (body) => {
      client.setQueryData(adminKey, body);
      void client.invalidateQueries({ queryKey: ["sponsors"] });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
    },
  });
}

export const useCreateSponsor = () => useSponsorMutation((s: SponsorInput) => postJSON<AdminSponsors>("/api/admin/sponsors", s));

export const useUpdateSponsor = () => useSponsorMutation(({ id, ...s }: SponsorInput & { id: number }) => postJSON<AdminSponsors>(`/api/admin/sponsors/${id}`, s));

export const useDeleteSponsor = () => useSponsorMutation((id: number) => postJSON<AdminSponsors>(`/api/admin/sponsors/${id}/delete`, {}));

export const useOrderSponsors = () => useSponsorMutation((ids: number[]) => postJSON<AdminSponsors>("/api/admin/sponsors/order", { ids }));

export const useUploadSponsorLogo = () =>
  useSponsorMutation(({ id, file }: { id: number; file: File }) => postFile<AdminSponsors>(`/api/admin/sponsors/${id}/logo`, file));

export const useDeleteSponsorLogo = () => useSponsorMutation((id: number) => postJSON<AdminSponsors>(`/api/admin/sponsors/${id}/logo/delete`, {}));
