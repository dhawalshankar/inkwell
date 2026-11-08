import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { getJSON } from "./client";
import type { Stage } from "./matches";
import type { SeasonOption } from "./table";
import { seasonQuery } from "./table";

export type DeckListItem = {
  id: number;
  player: string;
  team: string;
  deckName: string | null;
  inks: string[];
  cardCount: number;
  playerImage: string | null;
  matchId: number;
  teamA: string;
  teamB: string;
  // The matchday number, or null for knockout matches.
  spieltag: string | null;
  division: string;
  playerSlug: string;
  nickname: string | null;
  teamSlug: string;
  slugA: string;
  slugB: string;
  ink: string;
  season: number;
  divisionNo: number;
  stage: Stage;
  stageLabel: string | null;
  scheduledAt: string | null;
  slot: number;
};

export type DecksResponse = {
  decks: DeckListItem[];
  season: number | null;
  currentSeason: number | null;
  seasonOptions: SeasonOption[];
  generatedAt: number;
};

export function useDecks(season?: number) {
  return useQuery({
    queryKey: ["decks", season ?? null],
    queryFn: ({ signal }) => getJSON<DecksResponse>(`/api/public/decks${seasonQuery(season)}`, signal),
    placeholderData: keepPreviousData,
  });
}

// Lorcast's types; "Unknown" groups lines that name no known card.
export type CardType = "Character" | "Action" | "Item" | "Location" | "Unknown" | (string & {});

export type DeckCard = {
  name: string;
  count: number;
  cost: number | null;
  ink: string | null;
  inkable: boolean | null;
  imageUrl: string | null;
  cardId: string | null;
  inks: string[];
  song: boolean;
  set: string | null;
  number: string | null;
  rarity: string | null;
};

export type DeckGroup = { type: CardType; cards: DeckCard[]; count: number };

export type DeckDetail = {
  id: number;
  pdfUrl?: string;
  player: string;
  team: string;
  deckName: string | null;
  playerImage: string | null;
  inks: string[];
  match: {
    id: number;
    teamA: string;
    teamB: string;
    spieltag: string | null;
    division: string;
    slugA: string;
    slugB: string;
    season: number;
    seasonName: string;
    divisionNo: number;
    stage: Stage;
    stageLabel: string | null;
    scheduledAt: string | null;
    label: string;
  };
  counts: { total: number; distinct: number; inkable: number; uninkable: number; byType: Record<string, number>; unknown: number };
  curve: { cost: number; count: number }[];
  groups: DeckGroup[];
  playerSlug: string;
  nickname: string | null;
  teamSlug: string;
  ink: string;
  slot: number;
  skipped: string[];
  generatedAt: number;
};

export function useDeck(id: number | undefined) {
  return useQuery({
    queryKey: ["deck", id],
    queryFn: ({ signal }) => getJSON<DeckDetail>(`/api/public/deck/${id}`, signal),
    enabled: id !== undefined,
  });
}

// The list in the deck builders' export format, one "4 Name - Version" per line.
export function deckText(d: DeckDetail) {
  return d.groups.flatMap((g) => g.cards.map((c) => `${c.count} ${c.name}`)).join("\n");
}
