import { useQuery } from "@tanstack/react-query";
import { isClientError, postJSON } from "./client";
import type { Stage } from "./matches";

export type OverlayTeam = { slug: string; name: string; logoUrl: string | null };

export type OverlayLore = { table: number; a: number; b: number };

export type OverlayState = {
  streamer: { name: string };
  match: {
    id: number;
    stage: Stage;
    matchday: string | null;
    division: number | null;
    scheduledAt: string | null;
    teamA: OverlayTeam;
    teamB: OverlayTeam;
  } | null;
  lore: OverlayLore[];
};

export const overlayPollMs = 3000;

// OBS keeps hidden browser sources running, so polling goes on in the
// background; a rotated secret stops it for good.
export function useOverlay(secret: string) {
  return useQuery({
    queryKey: ["overlay", secret],
    queryFn: () => postJSON<OverlayState>("/api/overlay", { secret }),
    enabled: secret !== "",
    retry: false,
    refetchInterval: (q) => (isClientError(q.state.error) ? false : overlayPollMs),
    refetchIntervalInBackground: true,
  });
}
