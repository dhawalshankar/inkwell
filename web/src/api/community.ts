import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";

export type CategoryKey = "locals" | "setchamps" | "major" | "dlc" | "euro" | "worlds";

export type Tier = { key: string; label: string };

export type LeagueRef = { slug: string; name: string };

export type StoreRef = { id: number; name: string; city: string; state: string | null };

export type CommunityCategory = { key: "all" | CategoryKey; label: string; hint: string; factor: number | null };

export type CommunitySeason = { setNumber: number; name: string; startsOn: string };

export type CommunitySummary = { stores: number; events: number; players: number; results: number };

export type RankingRow = {
  playerId: number;
  name: string;
  elo: number;
  eventsPlayed: number;
  wins: number;
  losses: number;
  draws: number;
  homeStore: string | null;
  rank: number;
  homeStoreId: number | null;
  points: number;
  tier: Tier;
  peakElo: number;
  lastEventAt: string;
  player: LeagueRef | null;
};

export type RankingsResponse = {
  enabled: boolean;
  summary: CommunitySummary;
  seasons: CommunitySeason[];
  categories: CommunityCategory[];
  activeCutoff: string;
  currentSeasonName: string | null;
  rankings: RankingRow[];
  total: number;
};

export type RankingFilters = { category: string; season: string; minEvents: number; q: string; active: boolean; limit?: number };

export type UpcomingEvent = {
  id: number;
  name: string;
  date: string;
  format: string | null;
  eventType: string;
  registered: number;
  capacity: number | null;
  store: StoreRef;
  playhubUrl: string | null;
  category: CategoryKey;
};

export type UpcomingResponse = { enabled: boolean; lastSync: number | null; states: string[]; events: UpcomingEvent[] };

export type EventItem = {
  id: number;
  name: string;
  date: string;
  format: string | null;
  category: CategoryKey;
  counted: boolean;
  capacity: number | null;
  signupUrl: string | null;
  players: number;
  store: StoreRef;
  isSetChamp: boolean;
  winnerId: number | null;
  winner: string | null;
  winnerRank: number | null;
};

export type EventsResponse = { enabled: boolean; stores: StoreRef[]; events: EventItem[] };

export type StoreListItem = {
  id: number;
  name: string;
  city: string;
  state: string | null;
  events: number;
  lat: number | null;
  lng: number | null;
  address: string | null;
  website: string | null;
};

export type StoresResponse = { enabled: boolean; states: string[]; stores: StoreListItem[] };

export type StoreDetail = {
  enabled: boolean;
  store: { id: number; name: string; city: string; state: string | null; website: string | null; playhubUrl: string | null; address: string | null; lat: number | null; lng: number | null };
  events: EventItem[];
  leaderboard: { playerId: number; name: string; eventsHere: number; elo: number; rank: number }[];
};

export type Standing = {
  playerId: number;
  name: string;
  place: number;
  wins: number;
  losses: number;
  draws: number;
  points: number;
  delta: number | null;
  rank: number | null;
  erased: boolean;
  player: LeagueRef | null;
};

export type EventDetail = {
  enabled: boolean;
  event: {
    id: number;
    name: string;
    date: string;
    format: string | null;
    isSetChamp: boolean;
    isChallenge: boolean;
    counted: boolean;
    excludedReason: string | null;
    storeId: number;
    store: string;
    category: CategoryKey;
    categoryLabel: string;
    capacity: number | null;
    signupUrl: string | null;
    storeRef: StoreRef;
  };
  standings: Standing[];
};

export type RatingPart = { elo: number; rank: number; events: number; wins: number; losses: number; draws: number; tier: Tier };

export type PlayerDetail = {
  enabled: boolean;
  player: { id: number; name: string; league: LeagueRef | null };
  selectedSeason: number | null;
  rating: {
    elo: number;
    rank: number | null;
    totalRanked: number;
    tier: Tier;
    eventsPlayed: number;
    wins: number;
    losses: number;
    draws: number;
    winrate: number | null;
    top1: number;
    top4: number;
    top8: number;
    avgPercentile: number | null;
    peakElo: number;
    peakAt: string | null;
    homeStore: string | null;
    homeStoreId: number | null;
    lastEventAt: string | null;
    points: number;
  };
  categories: (RatingPart & { key: CategoryKey; label: string })[];
  seasons: (RatingPart & { setNumber: number; name: string })[];
  placeDist: { p1: number; p2: number; p34: number; p58: number; p9plus: number; avgPlace: number | null };
  monthly: { month: string; events: number; wins: number; losses: number; draws: number; delta: number }[];
  advanced: { bestStreak: number; currentStreak: number; eloGain: number; eloRange: number; setChampWins: number };
  chart: { date: string; elo: number; eventId: number; name: string; delta: number }[];
  history: {
    eventId: number;
    date: string;
    eventName: string;
    storeId: number;
    store: string;
    place: number;
    field: number;
    wins: number;
    losses: number;
    draws: number;
    isSetChamp: boolean;
    isChallenge: boolean;
    delta: number | null;
    counted: boolean;
    points: number;
    category: CategoryKey;
  }[];
};

type PlayerRecord = { playerId: number; name: string; value: number };

export type CommunityStats = {
  enabled: boolean;
  summary: CommunitySummary & { avgField: number; medianElo: number };
  tiers: (Tier & { count: number; pct: number })[];
  eloHist: { lo: number; count: number }[];
  monthly: { month: string; events: number; players: number }[];
  weekdays: { label: string; count: number }[];
  states: { state: string; players: number }[];
  topStores: { id: number; name: string; city: string; events: number }[];
  movers: {
    week: { playerId: number; name: string; delta: number; elo: number; events: number }[];
    month: { playerId: number; name: string; delta: number; elo: number; events: number }[];
    newMasters: { playerId: number; name: string; elo: number }[];
    newDiamonds: { playerId: number; name: string; elo: number }[];
  };
  records: {
    topElo: PlayerRecord | null;
    topPeak: PlayerRecord | null;
    mostEvents: PlayerRecord | null;
    mostWins: PlayerRecord | null;
    bestWinrate: PlayerRecord | null;
    biggestEvent: { id: number; name: string; players: number; date: string; store: string } | null;
  };
};

export type CalendarEvent = {
  date: string;
  endDate: string | null;
  type: "matchday" | "league" | "external" | "community";
  season: number | null;
  spieltag: number | null;
  title: string;
  id: number | null;
  location: string | null;
  url: string | null;
};

const base = "/api/public/community";

export function rankingsURL(f: RankingFilters) {
  const p = new URLSearchParams({
    category: f.category,
    season: f.season,
    minEvents: String(f.minEvents),
    q: f.q,
    active: f.active ? "1" : "0",
    limit: String(f.limit ?? 100),
  });
  return `${base}/rankings?${p}`;
}

export function useRankings(f: RankingFilters) {
  const url = rankingsURL(f);
  return useQuery({
    queryKey: ["community", "rankings", url],
    queryFn: ({ signal }) => getJSON<RankingsResponse>(url, signal),
    placeholderData: keepPreviousData,
  });
}

export function useUpcoming() {
  return useQuery({ queryKey: ["community", "upcoming"], queryFn: ({ signal }) => getJSON<UpcomingResponse>(`${base}/upcoming`, signal) });
}

export function useCommunityEvents() {
  return useQuery({ queryKey: ["community", "events"], queryFn: ({ signal }) => getJSON<EventsResponse>(`${base}/events`, signal) });
}

export function useCommunityStores() {
  return useQuery({ queryKey: ["community", "stores"], queryFn: ({ signal }) => getJSON<StoresResponse>(`${base}/stores`, signal) });
}

export function useCommunityStore(id: string | undefined) {
  return useQuery({
    queryKey: ["community", "store", id],
    queryFn: ({ signal }) => getJSON<StoreDetail>(`${base}/store/${encodeURIComponent(id!)}`, signal),
    enabled: !!id,
  });
}

export function useCommunityEvent(id: string | undefined) {
  return useQuery({
    queryKey: ["community", "event", id],
    queryFn: ({ signal }) => getJSON<EventDetail>(`${base}/event/${encodeURIComponent(id!)}`, signal),
    enabled: !!id,
  });
}

export function useCommunityPlayer(id: string | undefined, season?: string) {
  const query = season ? `?season=${encodeURIComponent(season)}` : "";
  return useQuery({
    queryKey: ["community", "player", id, season ?? null],
    queryFn: ({ signal }) => getJSON<PlayerDetail>(`${base}/player/${encodeURIComponent(id!)}${query}`, signal),
    enabled: !!id,
    placeholderData: keepPreviousData,
  });
}

export function useCommunityStats() {
  return useQuery({ queryKey: ["community", "stats"], queryFn: ({ signal }) => getJSON<CommunityStats>(`${base}/stats`, signal) });
}

export function useCalendarEvents() {
  return useQuery({
    queryKey: ["calendar-events"],
    queryFn: ({ signal }) => getJSON<{ events: CalendarEvent[]; generatedAt: number }>("/api/public/calendar-events", signal),
  });
}
