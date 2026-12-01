import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { getJSON, postJSON } from "./client";
import type { ChatMessage, MatchChat } from "./managerSchedule";

export type RoomPhase = "waiting" | "check" | "preparation" | "roll" | "pick_start" | "pick_counter" | "playing" | "decider_pick" | "review" | "finished";

export type RoomSide = "a" | "b";

export type RoomRole = "spectator" | "team" | "judge" | "admin";

export type RoomAction = "open" | "approve" | "reject" | "override" | "roll" | "pick" | "game" | "void" | "table_end" | "finish" | "award" | "reset" | "chat" | "warn";

export type SlotStatus = "missing" | "pending" | "approved" | "rejected";

export type RoomPlayer = { slug: string; name: string };

export type RoomSlot = {
  slot: number;
  deck?: number;
  status: SlotStatus;
  reason?: string;
  late: boolean;
  player?: RoomPlayer;
  // The combo id, e.g. "amber_steel", as InkPair takes it.
  ink?: string;
  inks?: string[];
  list?: string;
};

export type RoomTeam = { slug: string; name: string };

export type RoomPickSide = { picked: boolean; deck?: number; slot?: number };

export type PickRound = "start" | "counter" | "decider";

export type RoomPicks = { round: PickRound | null; table?: number; a: RoomPickSide; b: RoomPickSide; revealed?: { a: RoomPickSide; b: RoomPickSide } };

export type RoomTableSide = { player?: RoomPlayer; ink?: string; inks?: string[]; deck?: number };

export type GameWinner = RoomSide | "draw";

export type RoomGame = { no: number; onPlay: RoomSide; winner: GameWinner; overtime: boolean; awarded: boolean; voidable: boolean };

export type RoomTable = { no: number; a: RoomTableSide; b: RoomTableSide; games: RoomGame[]; done: boolean; canEnd: boolean; nextOnPlay: RoomSide | null };

export type RoomWarning = { seq: number; at: string; team: RoomSide; player: string | null; category: string };

export type RoomEvent = { seq: number; type: string; at: string; team: RoomSide | null; data: Record<string, unknown> };

export type RoomView = {
  matchId: number;
  seq: number;
  serverNow: string;
  phase: RoomPhase;
  gates: { lists: string | null; prep: string | null; seeding: string | null; start: string | null };
  opened: boolean;
  override: boolean;
  stopped: boolean;
  viewer: { role: RoomRole; side: RoomSide | null; can: RoomAction[] };
  teams: { a: RoomTeam; b: RoomTeam };
  decks: { a: RoomSlot[]; b: RoomSlot[] };
  roll: { rounds: { a?: number; b?: number }[]; winner: RoomSide | null };
  picks: RoomPicks;
  tables: RoomTable[];
  score: { a: number; b: number };
  warnings?: RoomWarning[];
  log: RoomEvent[];
};

export type GameReport = { table: number; game: number; winner: GameWinner; overtime: boolean };

export type PickBody = { round: PickRound; deck: number; table?: number; team?: RoomSide };

export type WarningPlayer = { id: number; slug: string; name: string };

export type WarningOptions = {
  categories: { id: number; name: string; penalty: string }[];
  rosters: { a: WarningPlayer[]; b: WarningPlayer[] };
};

export type NewWarning = { team: RoomSide; player?: number; category: number; note: string };

export const roomPath = (id: number) => `/api/room/${id}`;
export const roomKey = (id: number) => ["room", id] as const;
const chatKey = (id: number) => ["room", id, "chat"] as const;
const warningsKey = (id: number) => ["room", id, "warnings"] as const;

// Views from the stream and from mutations can arrive out of order; a time
// gate changes the phase without a new event, so serverNow breaks seq ties.
function newer(next: RoomView, old: RoomView | undefined) {
  if (!old || next.seq > old.seq) return true;
  return next.seq === old.seq && Date.parse(next.serverNow) >= Date.parse(old.serverNow);
}

export function storeView(client: QueryClient, view: RoomView) {
  client.setQueryData<RoomView>(roomKey(view.matchId), (old) => (newer(view, old) ? view : old));
}

export const isWaitingSpectator = (view: RoomView) => view.viewer.role === "spectator" && view.phase === "waiting";

export type RoomConnection = "live" | "reconnecting";

const waitingPollMs = 60_000;
const firstRetryMs = 1000;
const maxRetryMs = 30_000;

// A spectator before the room opens only polls; everyone else gets the stream.
// EventSource retries a dropped connection by itself but gives up for good on
// any non-200 answer (a full hub, a deploy), so then the hook reconnects with
// backoff and refetches what it missed.
export function useRoom(id: number) {
  const client = useQueryClient();
  const query = useQuery({
    queryKey: roomKey(id),
    queryFn: ({ signal }) => getJSON<RoomView>(roomPath(id), signal),
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    refetchInterval: (q) => (q.state.data && isWaitingSpectator(q.state.data) ? waitingPollMs : false),
  });
  const [connection, setConnection] = useState<RoomConnection>("live");
  const live = query.data !== undefined && !isWaitingSpectator(query.data);
  useEffect(() => {
    if (!live || typeof EventSource === "undefined") return;
    let source: EventSource | null = null;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let delay = firstRetryMs;
    const onState = (e: MessageEvent<string>) => {
      setConnection("live");
      try {
        storeView(client, JSON.parse(e.data) as RoomView);
      } catch {
        void client.invalidateQueries({ queryKey: roomKey(id), exact: true });
      }
    };
    const onChat = () => void client.invalidateQueries({ queryKey: chatKey(id) });
    const connect = () => {
      const es = new EventSource(`${roomPath(id)}/events`);
      source = es;
      es.addEventListener("open", () => {
        delay = firstRetryMs;
        setConnection("live");
      });
      es.addEventListener("state", onState);
      es.addEventListener("chat", onChat);
      es.addEventListener("error", () => {
        setConnection("reconnecting");
        if (es.readyState !== EventSource.CLOSED) return;
        es.close();
        void client.invalidateQueries({ queryKey: roomKey(id), exact: true });
        retry = setTimeout(connect, delay);
        delay = Math.min(delay * 2, maxRetryMs);
      });
    };
    connect();
    return () => {
      clearTimeout(retry);
      source?.close();
      setConnection("live");
    };
  }, [id, live, client]);
  return { query, connection };
}

function useRoomMutation<V>(id: number, fn: (path: string, vars: V) => Promise<RoomView>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (vars: V) => fn(roomPath(id), vars),
    onSuccess: (view) => storeView(client, view),
  });
}

export const useOpenRoom = (id: number) => useRoomMutation(id, (path, _: void) => postJSON<RoomView>(`${path}/open`, {}));

export const useApproveDeck = (id: number) => useRoomMutation(id, (path, deck: number) => postJSON<RoomView>(`${path}/decks/${deck}/approve`, {}));

export const useRejectDeck = (id: number) =>
  useRoomMutation(id, (path, v: { deck: number; reason: string }) => postJSON<RoomView>(`${path}/decks/${v.deck}/reject`, { reason: v.reason }));

// The judge's correction of a list during the deck check; the deck waits for approval again.
export const useCorrectDeck = (id: number) =>
  useRoomMutation(id, (path, v: { deck: number; list: string }) => postJSON<RoomView>(`${path}/decks/${v.deck}/correct`, { list: v.list }));

export const useOverride = (id: number) => useRoomMutation(id, (path, note: string) => postJSON<RoomView>(`${path}/override`, { note }));

export const useRoll = (id: number) => useRoomMutation(id, (path, team: RoomSide | undefined) => postJSON<RoomView>(`${path}/roll`, team ? { team } : {}));

export const usePick = (id: number) => useRoomMutation(id, (path, body: PickBody) => postJSON<RoomView>(`${path}/pick`, body));

export const useReportGame = (id: number) => useRoomMutation(id, (path, body: GameReport) => postJSON<RoomView>(`${path}/games`, body));

export const useVoidGame = (id: number) =>
  useRoomMutation(id, (path, body: { table: number; game: number }) => postJSON<RoomView>(`${path}/games/void`, body));

export const useEndTable = (id: number) => useRoomMutation(id, (path, table: number) => postJSON<RoomView>(`${path}/tables/${table}/end`, {}));

export const useFinish = (id: number) =>
  useRoomMutation(id, (path, award: RoomSide | undefined) => postJSON<RoomView>(`${path}/finish`, award ? { award } : {}));

export const useResetRoom = (id: number) => useRoomMutation(id, (path, _: void) => postJSON<RoomView>(`${path}/reset`, {}));

export function useRoomChat(id: number, enabled: boolean) {
  return useQuery({
    queryKey: chatKey(id),
    queryFn: ({ signal }) => getJSON<MatchChat>(`${roomPath(id)}/chat`, signal),
    enabled,
  });
}

export function usePostRoomChat(id: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: string) => postJSON<ChatMessage>(`${roomPath(id)}/chat`, { body }),
    onSuccess: (msg) => {
      client.setQueryData<MatchChat>(chatKey(id), (old) =>
        old && !old.messages.some((m) => m.id === msg.id) ? { ...old, messages: [...old.messages, msg] } : old,
      );
    },
  });
}

export function useDeleteRoomChat(id: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (message: number) => postJSON<null>(`${roomPath(id)}/chat/${message}/delete`, {}),
    onSuccess: (_, message) => {
      client.setQueryData<MatchChat>(chatKey(id), (old) => old && { ...old, messages: old.messages.filter((m) => m.id !== message) });
    },
  });
}

export function useWarningOptions(id: number, enabled: boolean) {
  return useQuery({
    queryKey: warningsKey(id),
    queryFn: ({ signal }) => getJSON<WarningOptions>(`${roomPath(id)}/warnings`, signal),
    enabled,
    staleTime: 5 * 60_000,
  });
}

export const useIssueWarning = (id: number) => useRoomMutation(id, (path, body: NewWarning) => postJSON<RoomView>(`${path}/warnings`, body));
