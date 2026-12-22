import { useQuery } from "@tanstack/react-query";
import { isClientError, postJSON } from "./client";
import type { DuelView } from "./duel";
import type { Stage } from "./matches";

export type OverlayTeam = { slug: string; name: string; logoUrl: string | null };

export type OverlayLore = { table: number; a: number; b: number };

export type OverlayState = {
  streamer: { name: string };
  match: {
    id: number;
    format?: "dach2027";
    stage: Stage;
    matchday: string | null;
    division: number | null;
    scheduledAt: string | null;
    teamA: OverlayTeam;
    teamB: OverlayTeam;
  } | null;
  lore: OverlayLore[];
  // A Season 4 duel's room, as any spectator sees it.
  duel?: DuelView;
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
