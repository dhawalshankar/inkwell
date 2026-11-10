import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { AdminSeason } from "./admin";
import { postJSON } from "./client";

// legalSets null: Lorcast's core format decides what is legal.
export type SeasonFormat = { legalSets: string[] | null; bannedCards: string[] };

export type CardSet = { code: string; name: string; releasedAt: string | null };

export function useSetSeasonFormat() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...format }: SeasonFormat & { id: number }) => postJSON<AdminSeason>(`/api/admin/seasons/${id}/format`, format),
    onSuccess: () => void client.invalidateQueries(),
  });
}
