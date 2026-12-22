import { Armchair, Dices, Video } from "lucide-react";
import { useState } from "react";
import { useDuelCommand, useDuelObserverOptions, useDuelOptions, type DuelObserverOption, type DuelSide, type DuelView } from "../../api/duel";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { Badge, Button, FormError, Select } from "../../ui";
import { DialogSwitch, useDialog } from "../admin/useDialog";
import { RoomPanel } from "../draft/parts";
import { CommandDialog } from "./CommandDialog";
import { actingSides, can, rosterPlayer, sides, teamField } from "./parts";

const t = de.duel;

export function CheckIn({ view }: { view: DuelView }) {
  const send = useDuelCommand(view.matchId);
  const pending = can(view, "check_in") ? actingSides(view).filter((s) => !view.checkedIn[s]) : [];
  return (
    <RoomPanel title={t.checkIn.title} strong={view.phase === "check_in"}>
      <p className="text-sm text-muted">{t.checkIn.hint}</p>
      <ul className="grid gap-3 sm:grid-cols-2">
        {sides.map((side) => (
          <li key={side} className="flex items-center justify-between gap-2 rounded-xl border border-border bg-surface-2 px-3 py-2">
            <span className="min-w-0 text-sm break-words">{view.teams[side].name}</span>
            <Badge tone={view.checkedIn[side] ? "success" : "neutral"}>{view.checkedIn[side] ? t.checkIn.done : t.checkIn.open}</Badge>
          </li>
        ))}
      </ul>
      {view.blockers.length > 0 && view.phase === "roll" && (
        <div className="text-sm">
          <p>{t.checkIn.blockers}</p>
          <ul className="list-disc pl-5">
            {view.blockers.map((b) => {
              const side = b.slice(-1) as DuelSide;
              return <li key={b}>{t.checkIn.blocker[b.slice(0, -2) as keyof typeof t.checkIn.blocker](view.teams[side].name)}</li>;
            })}
          </ul>
        </div>
      )}
      {pending.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {pending.map((side) => (
            <Button key={side} disabled={send.isPending} aria-busy={send.isPending || undefined} onClick={() => send.mutate({ type: "check_in", ...teamField(view, side) })}>
              <Video />
              {view.viewer.side ? t.checkIn.action : t.checkIn.actionFor(view.teams[side].name)}
            </Button>
          ))}
        </div>
      )}
      <FormError>{send.error?.message}</FormError>
    </RoomPanel>
  );
}

const tableLabel = (no: number) => t.tables.table(no);

// Observers watch one table per round and never one of a round they play
// in; the server checks every conflict, this only leaves those out.
export function Observers({ view }: { view: DuelView }) {
  const editors = actingSides(view);
  const options = useDuelObserverOptions(view.matchId, editors.length > 0);
  const send = useDuelCommand(view.matchId);
  return (
    <RoomPanel title={t.tables.observer}>
      <p className="text-sm text-muted">{t.tables.observerHint}</p>
      <ul className="grid gap-3 sm:grid-cols-2">
        {[1, 2, 3, 4].map((no) => {
          const table = view.tables.find((tb) => tb.no === no);
          const round = no <= 2 ? 1 : 2;
          const started = table?.startedAt != null;
          return (
            <li key={no} className="flex flex-col gap-2 rounded-xl border border-border bg-surface-2 p-3">
              <span className="label-caps text-muted">{tableLabel(no)}</span>
              {editors.map((side) => {
                const current = table?.[side].observer;
                const sameRound = view.tables.filter((tb) => tb.round === round);
                const playing = new Set(sameRound.flatMap((tb) => sides.map((s) => tb[s].player?.slug)).filter(Boolean));
                const watching = new Set(sameRound.filter((tb) => tb.no !== no).map((tb) => tb[side].observer?.key));
                const choices = (options.data?.[side] ?? []).filter((o) => !(o.slug && playing.has(o.slug)) && !watching.has(o.key));
                const placeholder = current ? (current.lapsed ? `${current.name} (${t.tables.observerLapsed})` : current.name) : t.tables.pickObserver;
                return (
                  <Select
                    key={side}
                    label={t.tables.setObserver(view.teams[side].name, tableLabel(no))}
                    placeholder={placeholder}
                    value={current && !current.lapsed && current.key ? current.key : ""}
                    disabled={started || send.isPending || !options.data}
                    onValueChange={(v) => send.mutate({ type: "observer", ...teamField(view, side), table: no, observer: v })}
                    options={choices.map((o) => ({ value: o.key, label: observerLabel(o) }))}
                  />
                );
              })}
            </li>
          );
        })}
      </ul>
      <FormError>{send.error?.message}</FormError>
    </RoomPanel>
  );
}

// Off-roster people are named with why they may watch.
function observerLabel(o: DuelObserverOption) {
  if (o.slug) return o.name;
  return `${o.name} · ${o.kinds.map((k) => t.tables.observerKind[k]).join(", ")}`;
}

function needsRoll(view: DuelView, side: DuelSide) {
  if (view.roll.winner) return false;
  const last = view.roll.rounds.at(-1);
  if (!last || last[side] === undefined) return true;
  return last.a !== undefined && last.b !== undefined && last.a === last.b;
}

export function Roll({ view }: { view: DuelView }) {
  const send = useDuelCommand(view.matchId);
  const { rounds, winner } = view.roll;
  const rollers = can(view, "roll") ? actingSides(view).filter((s) => needsRoll(view, s)) : [];
  return (
    <RoomPanel title={t.roll.title} strong={view.phase === "roll"}>
      {rounds.length > 0 && (
        <ol className="flex flex-col gap-3">
          {rounds.map((r, i) => (
            <li key={i} className="flex flex-col gap-2">
              <span className="label-caps text-muted">{t.roll.round(i + 1)}</span>
              <div className="grid grid-cols-2 gap-3">
                {sides.map((side) => {
                  const value = r[side];
                  const won = winner === side && i === rounds.length - 1;
                  return (
                    <div key={side} className={cn("flex min-w-0 flex-col items-center gap-1 rounded-xl border bg-surface-2 p-3 text-center", won ? "border-accent" : "border-border")}>
                      <span className="max-w-full text-sm break-words">{view.teams[side].name}</span>
                      {value === undefined ? (
                        <span className="text-sm text-muted">{t.roll.waiting}</span>
                      ) : (
                        <span className="font-display text-3xl leading-none font-semibold tabular-nums">{value}</span>
                      )}
                    </div>
                  );
                })}
              </div>
              {r.a !== undefined && r.a === r.b && <p className="text-sm">{t.roll.tie}</p>}
            </li>
          ))}
        </ol>
      )}
      {winner && <p className="font-medium">{t.roll.winner(view.teams[winner].name)}</p>}
      {rollers.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {rollers.map((side) => (
            <Button key={side} disabled={send.isPending} aria-busy={send.isPending || undefined} onClick={() => send.mutate({ type: "roll", ...teamField(view, side) })}>
              <Dices />
              {view.viewer.side ? t.roll.roll : t.roll.rollFor(view.teams[side].name)}
            </Button>
          ))}
        </div>
      )}
      <FormError>{send.error?.message}</FormError>
    </RoomPanel>
  );
}

type SeatDialog = { seat: { player: number; name: string; table: number; side: DuelSide } };

export function Seating({ view }: { view: DuelView }) {
  const next = view.nextSeat;
  const mine = next !== null && can(view, "seat") && actingSides(view).includes(next.side);
  const options = useDuelOptions(view.matchId, mine);
  const dialog = useDialog<SeatDialog>();
  const [pick, setPick] = useState("");
  const seated = (side: DuelSide) => new Set(view.tables.filter((tb) => tb.no <= 4).map((tb) => tb[side].player?.slug));
  const free = next ? (view.lineups[next.side].players ?? []).filter((p) => !seated(next.side).has(p.player.slug)) : [];
  const choices = next ? free.flatMap((p) => rosterPlayer(options.data, next.side, p.player.slug) ?? []) : [];
  const picked = choices.find((p) => String(p.id) === pick);
  return (
    <RoomPanel title={t.seating.title} strong>
      <p className="text-sm text-muted">{t.seating.order}</p>
      <ol className="grid gap-2 sm:grid-cols-2">
        {[1, 2, 3, 4].map((no) => {
          const table = view.tables.find((tb) => tb.no === no);
          return (
            <li key={no} className="flex min-w-0 flex-col gap-1 rounded-xl border border-border bg-surface-2 p-3 text-sm">
              <span className="label-caps text-muted">{tableLabel(no)}</span>
              {sides.map((side) => (
                <span key={side} className="flex items-center justify-between gap-2">
                  <span className="min-w-0 truncate text-muted">{view.teams[side].name}</span>
                  <span className={cn("min-w-0 truncate", !table?.[side].player && "text-muted italic")}>
                    {table?.[side].player?.name ?? t.seating.open}
                    {table?.blind === side && <Badge className="ml-1">{t.tables.blind}</Badge>}
                  </span>
                </span>
              ))}
            </li>
          );
        })}
      </ol>
      {next && (
        <p role="status" className="font-medium">
          {mine && view.viewer.side ? t.seating.yourTurn(next.table, next.blind) : t.seating.turn(view.teams[next.side].name, next.table, next.blind)}
        </p>
      )}
      {mine && next && (
        <div className="flex flex-wrap items-end gap-3">
          <Select
            label={t.seating.pick}
            placeholder={t.lineup.pickPlayer}
            value={pick}
            onValueChange={setPick}
            options={choices.map((p) => ({ value: String(p.id), label: p.name }))}
          />
          <Button disabled={!picked} onClick={() => picked && dialog.open("seat", { player: picked.id, name: picked.name, table: next.table, side: next.side })}>
            <Armchair />
            {t.seating.seat}
          </Button>
        </div>
      )}
      {mine && free.length === 2 && <p className="text-sm text-muted">{t.seating.lastAuto}</p>}
      <DialogSwitch
        dialog={dialog}
        views={{
          seat: (s) => (
            <CommandDialog
              matchId={view.matchId}
              command={{ type: "seat", ...teamField(view, s.side), player: s.player }}
              title={t.seating.seatTitle(s.name, s.table)}
              description={t.seating.seatHint}
              action={t.seating.seat}
              onDone={() => {
                setPick("");
                dialog.close();
              }}
            />
          ),
        }}
      />
    </RoomPanel>
  );
}
