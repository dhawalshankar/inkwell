import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

export type SetChampsPlacement = {
  place: number;
  gamertag: string | null;
  playerName: string;
  wins: number | null;
  losses: number | null;
  draws: number | null;
};

export type SetChampsEvent = {
  id: number;
  setNumber: number;
  name: string;
  storeName: string | null;
  city: string | null;
  country: string;
  region: string | null;
  eventDate: string;
  playerCount: number | null;
  topCutSize: number | null;
  eventUrl: string | null;
  winnerName: string | null;
  winnerGamertag: string | null;
  top8: SetChampsPlacement[];
  sourceId: string | null;
};

export type SetChampsEvents = { events: SetChampsEvent[]; sets: number[]; generatedAt: number };

export type SetChampsPlayer = {
  playerId: number | null;
  key: string;
  name: string;
  gamertag: string | null;
  events: number;
  top8: number;
  wins: number;
  bestPlace: number;
  profilePic: string | null;
  points: number;
  rank: number;
};

export type SetChampsRanking = {
  players: SetChampsPlayer[];
  sets: number[];
  totalEvents: number;
  uniquePlayers: number;
  totalParticipations: number;
  eventsInFilter: number;
  generatedAt: number;
  set: number | null;
  points: number[];
};

const setQuery = (set: number | null) => (set ? `?set=${set}` : "");

export function useSetChampsEvents() {
  return useQuery({ queryKey: ["set-champs", "events"], queryFn: ({ signal }) => getJSON<SetChampsEvents>("/api/set-champs/events", signal) });
}

export function useSetChampsRanking(set: number | null) {
  return useQuery({
    queryKey: ["set-champs", "ranking", set],
    queryFn: ({ signal }) => getJSON<SetChampsRanking>(`/api/set-champs/ranking${setQuery(set)}`, signal),
  });
}

export type AdminSetChamps = SetChampsEvents & { points: number[] };

export type SetChampsEventInput = Omit<SetChampsEvent, "id" | "winnerName" | "winnerGamertag">;

export type ImportItem = { action: "create" | "update" | "same"; id: number | null; event: SetChampsEvent; before: SetChampsEvent | null };

export type ImportResult = { items: ImportItem[]; errors: { line: number; message: string }[]; saved: boolean };

const adminKey = ["admin", "set-champs"] as const;

export function useAdminSetChamps() {
  return useQuery({ queryKey: adminKey, queryFn: ({ signal }) => getJSON<AdminSetChamps>("/api/admin/set-champs", signal) });
}

function useSetChampsMutation<V>(fn: (vars: V) => Promise<AdminSetChamps>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (body) => {
      client.setQueryData(adminKey, body);
      void client.invalidateQueries({ queryKey: ["set-champs"] });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
    },
  });
}

export const useCreateSetChampsEvent = () => useSetChampsMutation((e: SetChampsEventInput) => postJSON<AdminSetChamps>("/api/admin/set-champs/events", e));

export const useUpdateSetChampsEvent = () =>
  useSetChampsMutation(({ id, ...e }: SetChampsEventInput & { id: number }) => postJSON<AdminSetChamps>(`/api/admin/set-champs/events/${id}`, e));

export const useDeleteSetChampsEvent = () => useSetChampsMutation((id: number) => postJSON<AdminSetChamps>(`/api/admin/set-champs/events/${id}/delete`, {}));

export const useSaveSetChampsPoints = () => useSetChampsMutation((points: number[]) => postJSON<AdminSetChamps>("/api/admin/set-champs/points", { points }));

export function useImportSetChamps() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (v: { text: string; save: boolean }) => postJSON<ImportResult>("/api/admin/set-champs/import", v),
    onSuccess: (body) => {
      if (!body.saved) return;
      void client.invalidateQueries({ queryKey: adminKey });
      void client.invalidateQueries({ queryKey: ["set-champs"] });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
    },
  });
}
