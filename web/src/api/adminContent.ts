import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

export type AdminPageRow = { slug: string; title: string; bodyLength: number; updatedAt: string | null; updatedBy: string | null };

// hasDraft: the server has a draft of this page to start from (usePageDraft).
export type AdminPage = AdminPageRow & { body: string; hasDraft: boolean };

export function useAdminPages() {
  return useQuery({
    queryKey: ["admin", "pages"],
    queryFn: ({ signal }) => getJSON<{ pages: AdminPageRow[] }>("/api/admin/pages", signal),
  });
}

export function useAdminPage(slug: string) {
  return useQuery({
    queryKey: ["admin", "page", slug],
    queryFn: ({ signal }) => getJSON<AdminPage>(`/api/admin/pages/${slug}`, signal),
    gcTime: 0,
  });
}

export const usePageDraft = () =>
  useMutation({ mutationFn: (slug: string) => getJSON<{ body: string }>(`/api/admin/pages/${slug}/draft`) });

// What an admin writes shows on the public pages, so everything is refetched.
function useContentMutation<V, R>(fn: (vars: V) => Promise<R>) {
  const client = useQueryClient();
  return useMutation({ mutationFn: fn, onSuccess: () => void client.invalidateQueries() });
}

export const useUpdatePage = () =>
  useContentMutation((v: { slug: string; title: string; body: string }) => {
    const { slug, ...rest } = v;
    return postJSON<AdminPage>(`/api/admin/pages/${slug}`, rest);
  });

export type NewsState = "draft" | "scheduled" | "published";

export type NewsSettings = {
  title: string;
  slug: string;
  body: string;
  season: number | null;
  // RFC 3339, or a local German time ("2026-11-10T18:00"); null is a draft.
  publishedAt: string | null;
  pinned: boolean;
};

export type AdminNewsPost = Omit<NewsSettings, "publishedAt"> & {
  id: number;
  publishedAt: string | null;
  state: NewsState;
  createdAt: string;
  updatedAt: string | null;
  imported: boolean;
};

export type AdminNews = {
  posts: AdminNewsPost[];
  seasons: { id: number; name: string; current: boolean }[];
};

export function useAdminNews() {
  return useQuery({
    queryKey: ["admin", "news"],
    queryFn: ({ signal }) => getJSON<AdminNews>("/api/admin/news", signal),
  });
}

export const useCreateNews = () => useContentMutation((v: NewsSettings) => postJSON<AdminNewsPost>("/api/admin/news", v));

export const useUpdateNews = () =>
  useContentMutation((v: NewsSettings & { id: number }) => {
    const { id, ...settings } = v;
    return postJSON<AdminNewsPost>(`/api/admin/news/${id}`, settings);
  });

export const useDeleteNews = () => useContentMutation((id: number) => postJSON<null>(`/api/admin/news/${id}/delete`, {}));
