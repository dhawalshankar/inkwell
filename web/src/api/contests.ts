import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";
import type { Address } from "./judge";

export type ContestPhase = "upcoming" | "open" | "ended" | "drawn";

export type PublicContest = {
  id: number;
  slug: string;
  title: string;
  description: string;
  prize: string | null;
  question: string | null;
  winners: number;
  startsAt: string;
  endsAt: string;
  phase: ContestPhase;
};

export function useContests() {
  return useQuery({ queryKey: ["contests"], queryFn: ({ signal }) => getJSON<PublicContest[]>("/api/public/contests", signal) });
}

export function useContest(slug: string | undefined) {
  return useQuery({
    queryKey: ["contests", slug],
    enabled: !!slug,
    queryFn: ({ signal }) => getJSON<{ contest: PublicContest }>(`/api/public/contest/${slug}`, signal),
  });
}

export type ContestEntry = { name: string; email: string; answer: string; consent: boolean; website: string };

export function useEnterContest(slug: string) {
  return useMutation({ mutationFn: (e: ContestEntry) => postJSON<{ ok: boolean }>(`/api/public/contest/${slug}/enter`, e) });
}

export type Shipping = {
  enabled: boolean;
  contest: string;
  prize: string | null;
  name: string;
  hasAddress: boolean;
  addressAt: string | null;
};

const shippingKey = (token: string) => ["contest-shipping", token] as const;

export function useShipping(token: string) {
  return useQuery({
    queryKey: shippingKey(token),
    enabled: token !== "",
    retry: false,
    queryFn: () => postJSON<Shipping>("/api/contest-shipping", { token }),
  });
}

export function useSaveShipping(token: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (address: Address) => postJSON<Shipping>("/api/contest-shipping/save", { token, address }),
    onSuccess: (body) => client.setQueryData(shippingKey(token), body),
  });
}

export type AdminContest = PublicContest & {
  correctAnswer: string | null;
  published: boolean;
  drawnAt: string | null;
  entries: number;
  drawn: number;
};

export type AdminContests = { id?: number; contests: AdminContest[]; shippingEnabled: boolean; mail: boolean };

export type ContestInput = {
  slug: string;
  title: string;
  description: string;
  prize: string;
  question: string;
  correctAnswer: string;
  winners: number;
  startsAt: string;
  endsAt: string;
  published: boolean;
};

export type AdminEntry = {
  id: number;
  name: string;
  email: string;
  answer: string | null;
  createdAt: string;
  valid: boolean;
  disqualified: boolean;
  winner: boolean;
  wonAt: string | null;
  notifiedAt: string | null;
  hasAddress: boolean;
  addressAt: string | null;
  shippedAt: string | null;
};

export type AdminEntries = { contest: AdminContest; entries: AdminEntry[]; shippingEnabled: boolean; mail: boolean };

export type WinnerLink = { entryId: number; name: string; url: string; mailed: boolean };

const adminKey = ["admin", "contests"] as const;
const entriesKey = (id: number) => [...adminKey, id, "entries"] as const;

export function useAdminContests() {
  return useQuery({ queryKey: adminKey, queryFn: ({ signal }) => getJSON<AdminContests>("/api/admin/contests", signal) });
}

function useContestsMutation<V>(fn: (vars: V) => Promise<AdminContests>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (body) => {
      client.setQueryData(adminKey, body);
      void client.invalidateQueries({ queryKey: ["contests"] });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
    },
  });
}

export const useCreateContest = () => useContestsMutation((c: ContestInput) => postJSON<AdminContests>("/api/admin/contests", c));

export const useUpdateContest = () => useContestsMutation(({ id, ...c }: ContestInput & { id: number }) => postJSON<AdminContests>(`/api/admin/contests/${id}`, c));

export const useDeleteContest = () => useContestsMutation((id: number) => postJSON<AdminContests>(`/api/admin/contests/${id}/delete`, {}));

export function useContestEntries(id: number) {
  return useQuery({ queryKey: entriesKey(id), queryFn: ({ signal }) => getJSON<AdminEntries>(`/api/admin/contests/${id}/entries`, signal) });
}

function useEntriesMutation<V>(id: number, fn: (vars: V) => Promise<AdminEntries>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (body) => {
      client.setQueryData(entriesKey(id), body);
      void client.invalidateQueries({ queryKey: adminKey, exact: true });
      void client.invalidateQueries({ queryKey: ["contests"] });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
    },
  });
}

export const useDrawWinners = (id: number) => useEntriesMutation(id, () => postJSON<AdminEntries>(`/api/admin/contests/${id}/draw`, {}));

export const useDisqualifyEntry = (id: number) =>
  useEntriesMutation(id, ({ entry, disqualified }: { entry: number; disqualified: boolean }) =>
    postJSON<AdminEntries>(`/api/admin/contests/${id}/entries/${entry}/disqualified`, { disqualified }),
  );

export const useShipPrize = (id: number) =>
  useEntriesMutation(id, (entry: number) => postJSON<AdminEntries>(`/api/admin/contests/${id}/entries/${entry}/shipped`, {}));

export function useNotifyWinners(id: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => postJSON<{ links: WinnerLink[] }>(`/api/admin/contests/${id}/notify`, {}),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: entriesKey(id) });
      void client.invalidateQueries({ queryKey: ["admin", "audit"] });
    },
  });
}

// Revealing is audited, so the activity log is refetched as after any change.
export function useRevealPrizeAddress(id: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (entry: number) => postJSON<{ address: Address }>(`/api/admin/contests/${id}/entries/${entry}/address/reveal`, {}),
    onSuccess: () => void client.invalidateQueries({ queryKey: ["admin", "audit"] }),
  });
}
