import { Check } from "lucide-react";
import { usePick, type PickRound, type RoomPicks, type RoomSide, type RoomSlot, type RoomView } from "../../api/room";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { Badge, Button, FormError } from "../../ui";
import { InkPair } from "../InkPair";
import { actingSides, can, findSlot, RoomPanel, sides, teamBody } from "./parts";

const t = de.room.seeding;

const deckName = (slot: RoomSlot) => slot.player?.name ?? de.room.decks.slot(slot.slot);

function DeckLine({ slot }: { slot: RoomSlot }) {
  return (
    <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
      <span className="min-w-0 font-medium break-words">{deckName(slot)}</span>
      {slot.ink && <InkPair combo={slot.ink} compact />}
    </span>
  );
}

export function Seeding({ view, picks, round }: { view: RoomView; picks: RoomPicks; round: PickRound }) {
  const pick = usePick(view.matchId);
  const starts = picks.revealed;
  const heading = round === "start" ? t.pickStart : round === "counter" ? t.pickCounter : t.pickDecider;
  const pickers = can(view, "pick") ? actingSides(view) : [];
  const candidates = (side: RoomSide) =>
    view.decks[side].filter((s) => s.deck !== undefined && s.status !== "missing" && !(round === "counter" && s.slot === starts?.[side].slot));
  return (
    <RoomPanel title={t.title} strong>
      <p className="font-medium">
        {heading}
        {round === "decider" && picks.table !== undefined && ` · ${de.room.tables.decider(picks.table)}`}
      </p>
      {round === "counter" && starts && (
        <div className="flex flex-col gap-2 text-sm">
          <span className="label-caps text-muted">{t.revealedStart}</span>
          <ul className="grid gap-2 sm:grid-cols-2">
            {sides.map((side) => {
              const slot = findSlot(view, side, starts[side].slot);
              return (
                <li key={side} className="flex min-w-0 flex-col gap-1 rounded-xl border border-border bg-surface-2 p-3 [--gem-gap:var(--surface-2)]">
                  <span className="text-xs text-muted">{view.teams[side].name}</span>
                  {slot && <DeckLine slot={slot} />}
                </li>
              );
            })}
          </ul>
        </div>
      )}
      <ul className="grid gap-3 sm:grid-cols-2">
        {sides.map((side) => {
          const p = picks[side];
          const slot = findSlot(view, side, p.slot);
          return (
            <li key={side} className="flex min-w-0 flex-col gap-1 rounded-xl border border-border p-3">
              <span className="break-words">{view.teams[side].name}</span>
              <Badge tone={p.picked ? "success" : "neutral"} className="self-start">
                {p.picked ? t.picked : t.choosing}
              </Badge>
              {slot && <DeckLine slot={slot} />}
            </li>
          );
        })}
      </ul>
      {pickers.map((side) => {
        const own = picks[side];
        const options = candidates(side);
        const rest = round === "counter" && own.slot !== undefined ? options.find((s) => s.slot !== own.slot) : undefined;
        return (
          <div key={side} className="flex flex-col gap-2">
            {!view.viewer.side && <span className="label-caps text-muted">{t.pickFor(view.teams[side].name)}</span>}
            <ul className="flex flex-col gap-2">
              {options.map((s) => {
                const chosen = own.slot === s.slot;
                return (
                  <li
                    key={s.slot}
                    className={cn("flex flex-wrap items-center gap-3 rounded-xl border bg-surface-2 p-3 [--gem-gap:var(--surface-2)]", chosen ? "border-accent" : "border-border")}
                  >
                    <DeckLine slot={s} />
                    <span className="ml-auto flex items-center gap-2">
                      {chosen && (
                        <Badge tone="accent">
                          <Check className="size-3" />
                          {t.yourPick}
                        </Badge>
                      )}
                      <Button
                        size="sm"
                        variant={chosen ? "secondary" : "primary"}
                        disabled={own.picked || pick.isPending}
                        aria-pressed={chosen}
                        aria-label={t.choose(deckName(s))}
                        onClick={() =>
                          pick.mutate({
                            round,
                            deck: s.deck!,
                            ...(round === "decider" && picks.table !== undefined ? { table: picks.table } : {}),
                            ...teamBody(view, side),
                          })
                        }
                      >
                        {de.room.seeding.pickLabel}
                      </Button>
                    </span>
                  </li>
                );
              })}
            </ul>
            {rest && <p className="text-sm text-muted">{t.remaining(deckName(rest))}</p>}
          </div>
        );
      })}
      {pickers.length > 0 && <p className="text-xs text-muted">{t.hiddenUntilReveal}</p>}
      <FormError>{pick.error?.message}</FormError>
    </RoomPanel>
  );
}
