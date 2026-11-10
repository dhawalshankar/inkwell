import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";
import type { CategoryKey, CommunityCategory, LeagueRef } from "./community";

export type StoreSettings = {
  name: string;
  address: string | null;
  city: string;
  state: string | null;
  lat: number | null;
  lng: number | null;
  website: string | null;
};

export type AdminStore = StoreSettings & { id: number; events: number };

export type EventSettings = {
  storeId: number;
  name: string;
  startsAt: string;
  category: CategoryKey;
  format: string | null;
  capacity: number | null;
  signupUrl: string | null;
  counted: boolean;
  excludedReason: string | null;
};

export type AdminEvent = EventSettings & { id: number; results: number };

export type AdminCommunityPlayer = { id: number; name: string; player: LeagueRef | null; erased: boolean; events: number };

export type AdminCommunity = {
  stores: AdminStore[];
  events: AdminEvent[];
  players: AdminCommunityPlayer[];
  categories: CommunityCategory[];
};

// erased: an erased player's result, which saving keeps as it is.
export type ResultRow = { name: string; place: number; wins: number; losses: number; draws: number; points: number | null; erased?: boolean };

export type AdminEventDetail = { event: AdminEvent; results: ResultRow[] };

export type CalendarKind = "league" | "external" | "community";

export type CalendarSettings = {
  title: string;
  startsOn: string;
  endsOn: string | null;
  kind: CalendarKind;
  location: string | null;
  url: string | null;
};

export type CalendarEntry = CalendarSettings & { id: number };

const key = ["admin", "community"] as const;
const calendarKey = ["admin", "calendar-events"] as const;

export function useAdminCommunity() {
  return useQuery({ queryKey: key, queryFn: ({ signal }) => getJSON<AdminCommunity>("/api/admin/community", signal) });
}

// Every change can move public pages (rankings, calendar), so those refetch too.
function useCommunityMutation<V>(fn: (vars: V) => Promise<AdminCommunity>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (body) => {
      client.setQueryData(key, body);
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
      void client.invalidateQueries({ queryKey: ["community"] });
    },
  });
}

export const useCreateStore = () => useCommunityMutation((s: StoreSettings) => postJSON<AdminCommunity>("/api/admin/community/stores", s));
export const useUpdateStore = () =>
  useCommunityMutation(({ id, ...s }: StoreSettings & { id: number }) => postJSON<AdminCommunity>(`/api/admin/community/stores/${id}`, s));
export const useDeleteStore = () => useCommunityMutation((id: number) => postJSON<AdminCommunity>(`/api/admin/community/stores/${id}/delete`, {}));

export const useCreateEvent = () => useCommunityMutation((e: EventSettings) => postJSON<AdminCommunity>("/api/admin/community/events", e));
export const useUpdateEvent = () =>
  useCommunityMutation(({ id, ...e }: EventSettings & { id: number }) => postJSON<AdminCommunity>(`/api/admin/community/events/${id}`, e));
export const useDeleteEvent = () => useCommunityMutation((id: number) => postJSON<AdminCommunity>(`/api/admin/community/events/${id}/delete`, {}));

export const useUpdateCommunityPlayer = () =>
  useCommunityMutation(({ id, ...p }: { id: number; name: string; player: string | null }) => postJSON<AdminCommunity>(`/api/admin/community/players/${id}`, p));
export const useEraseCommunityPlayer = () => useCommunityMutation((id: number) => postJSON<AdminCommunity>(`/api/admin/community/players/${id}/erase`, {}));

export function useAdminEvent(id: number) {
  return useQuery({
    queryKey: [...key, "events", id],
    queryFn: ({ signal }) => getJSON<AdminEventDetail>(`/api/admin/community/events/${id}`, signal),
  });
}

export function useSaveResults() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, results }: { id: number; results: ResultRow[] }) => postJSON<AdminEventDetail>(`/api/admin/community/events/${id}/results`, { results }),
    onSuccess: (body) => {
      client.setQueryData([...key, "events", body.event.id], body);
      void client.invalidateQueries({ queryKey: key, exact: true });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
      void client.invalidateQueries({ queryKey: ["community"] });
    },
  });
}

export function useAdminCalendar() {
  return useQuery({ queryKey: calendarKey, queryFn: ({ signal }) => getJSON<{ entries: CalendarEntry[] }>("/api/admin/calendar-events", signal) });
}

function useCalendarMutation<V>(fn: (vars: V) => Promise<{ entries: CalendarEntry[] }>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (body) => {
      client.setQueryData(calendarKey, body);
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
      void client.invalidateQueries({ queryKey: ["calendar-events"] });
    },
  });
}

export const useCreateCalendarEntry = () => useCalendarMutation((c: CalendarSettings) => postJSON<{ entries: CalendarEntry[] }>("/api/admin/calendar-events", c));
export const useUpdateCalendarEntry = () =>
  useCalendarMutation(({ id, ...c }: CalendarEntry) => postJSON<{ entries: CalendarEntry[] }>(`/api/admin/calendar-events/${id}`, c));
export const useDeleteCalendarEntry = () => useCalendarMutation((id: number) => postJSON<{ entries: CalendarEntry[] }>(`/api/admin/calendar-events/${id}/delete`, {}));
