import { Check, DoorOpen, FileDown, Pencil, SkipForward, X } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";
import { roomPath, useApproveDeck, useCorrectDeck, useOpenRoom, useOverride, useRejectDeck, type RoomSide, type RoomSlot, type RoomView, type SlotStatus } from "../../api/room";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { Badge, Button, FormError, useToast, type BadgeTone } from "../../ui";
import { ConfirmDialog } from "../admin/ConfirmDialog";
import { DialogSwitch, useDialog } from "../admin/useDialog";
import { InkPair } from "../InkPair";
import { TextArea } from "../TextArea";
import { can, RoomPanel, sides } from "./parts";

const t = de.room.decks;

const statusTone: Record<SlotStatus, BadgeTone> = { missing: "neutral", pending: "warning", approved: "success", rejected: "danger" };

type Dialogs = { reject: { deck: number; label: string }; correct: { deck: number; label: string; list: string }; override: void; open: void };

export function DeckCheck({ view }: { view: RoomView }) {
  const dialog = useDialog<Dialogs>();
  const approve = useApproveDeck(view.matchId);
  const all = [...view.decks.a, ...view.decks.b];
  const approved = all.filter((s) => s.status === "approved").length;
  const judgeActions = (can(view, "open") && !view.opened) || can(view, "override");
  return (
    <RoomPanel title={t.title} aside={<Badge tone={approved === all.length ? "success" : "neutral"}>{t.approved(approved, all.length)}</Badge>}>
      {judgeActions && (
        <div className="flex flex-wrap gap-2">
          {can(view, "open") && !view.opened && (
            <Button variant="secondary" size="sm" onClick={() => dialog.open("open")}>
              <DoorOpen />
              {t.open}
            </Button>
          )}
          {can(view, "override") && (
            <Button variant="secondary" size="sm" onClick={() => dialog.open("override")}>
              <SkipForward />
              {t.override}
            </Button>
          )}
        </div>
      )}
      <div className="grid gap-6 md:grid-cols-2">
        {sides.map((side) => (
          <TeamDecks
            key={side}
            view={view}
            side={side}
            approving={approve.isPending}
            onApprove={(deck) => approve.mutate(deck)}
            onReject={(deck, label) => dialog.open("reject", { deck, label })}
            onCorrect={(deck, label, list) => dialog.open("correct", { deck, label, list })}
          />
        ))}
      </div>
      <FormError>{approve.error?.message}</FormError>
      <DialogSwitch
        dialog={dialog}
        views={{
          reject: ({ deck, label }) => <RejectDialog matchId={view.matchId} deck={deck} label={label} onDone={dialog.close} />,
          correct: ({ deck, label, list }) => <CorrectDialog matchId={view.matchId} deck={deck} label={label} list={list} onDone={dialog.close} />,
          override: () => <OverrideDialog matchId={view.matchId} onDone={dialog.close} />,
          open: () => <OpenDialog matchId={view.matchId} onDone={dialog.close} />,
        }}
      />
    </RoomPanel>
  );
}

function TeamDecks({
  view,
  side,
  approving,
  onApprove,
  onReject,
  onCorrect,
}: {
  view: RoomView;
  side: RoomSide;
  approving: boolean;
  onApprove: (deck: number) => void;
  onReject: (deck: number, label: string) => void;
  onCorrect: (deck: number, label: string, list: string) => void;
}) {
  const team = view.teams[side];
  const own = view.viewer.side === side;
  const official = view.viewer.role === "judge" || view.viewer.role === "admin";
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <h4 className="flex flex-wrap items-center gap-2 font-display text-lg">
        {team.name}
        {own && <Badge tone="accent">{t.own}</Badge>}
      </h4>
      <ul className="flex flex-col gap-3">
        {view.decks[side].map((slot) => (
          <SlotItem
            key={slot.slot}
            view={view}
            slot={slot}
            label={t.slotOf(slot.slot, team.name)}
            own={own}
            official={official}
            resubmit={own && view.viewer.role === "team" ? `/manager/decks/${view.matchId}?team=${encodeURIComponent(team.slug)}` : null}
            approving={approving}
            onApprove={onApprove}
            onReject={onReject}
            onCorrect={onCorrect}
          />
        ))}
      </ul>
    </div>
  );
}

function SlotItem({
  view,
  slot,
  label,
  own,
  official,
  resubmit,
  approving,
  onApprove,
  onReject,
  onCorrect,
}: {
  view: RoomView;
  slot: RoomSlot;
  label: string;
  own: boolean;
  official: boolean;
  resubmit: string | null;
  approving: boolean;
  onApprove: (deck: number) => void;
  onReject: (deck: number, label: string) => void;
  onCorrect: (deck: number, label: string, list: string) => void;
}) {
  const deck = slot.deck;
  // The judge corrects a list they can read, until the seeding begins.
  const list = official && view.roll.winner === null && view.phase !== "finished" ? slot.list : undefined;
  const opponentOfTeam = view.viewer.role === "team" && !own;
  return (
    <li>
      <div role="group" aria-label={label} className={cn("flex flex-col gap-2 rounded-xl border bg-surface-2 p-3", slot.status === "rejected" ? "border-danger" : "border-border")}>
        <div className="flex flex-wrap items-center gap-2">
          <span className="label-caps text-muted">{t.slot(slot.slot)}</span>
          <Badge tone={statusTone[slot.status]}>{t.status[slot.status]}</Badge>
          {slot.late && <Badge tone="overtime">{t.late}</Badge>}
        </div>
        {(slot.player || slot.ink) && (
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 [--gem-gap:var(--surface-2)]">
            {slot.player && <span className="min-w-0 font-medium break-words">{slot.player.name}</span>}
            {slot.ink && <InkPair combo={slot.ink} />}
          </div>
        )}
        {slot.status === "missing" && !slot.player && <p className="text-sm text-muted">{t.noPlayer}</p>}
        {opponentOfTeam && !slot.ink && slot.status !== "missing" && <p className="text-xs text-muted">{t.inksLater}</p>}
        {slot.reason && <p className="text-sm break-words text-danger">{t.reason(slot.reason)}</p>}
        {slot.list && (
          <details className="text-sm">
            <summary className="cursor-pointer text-link">{t.showList}</summary>
            <pre className="mt-2 max-h-64 overflow-auto rounded-lg border border-border bg-surface p-2 font-mono text-xs whitespace-pre-wrap">{slot.list}</pre>
          </details>
        )}
        {(deck !== undefined && (official || own)) || resubmit ? (
          <div className="flex flex-wrap gap-2">
            {deck !== undefined && (official || own) && slot.status !== "missing" && (
              <Button asChild variant="ghost" size="sm">
                <a href={`${roomPath(view.matchId)}/decks/${deck}/pdf`} target="_blank" rel="noreferrer" aria-label={t.pdfFor(label)}>
                  <FileDown />
                  {t.pdf}
                </a>
              </Button>
            )}
            {deck !== undefined && can(view, "approve") && slot.status === "pending" && (
              <Button size="sm" disabled={approving} aria-label={t.approveFor(label)} onClick={() => onApprove(deck)}>
                <Check />
                {t.approve}
              </Button>
            )}
            {deck !== undefined && can(view, "reject") && (slot.status === "pending" || slot.status === "approved") && (
              <Button variant="secondary" size="sm" aria-label={t.rejectFor(label)} onClick={() => onReject(deck, label)}>
                <X />
                {t.reject}
              </Button>
            )}
            {deck !== undefined && list !== undefined && (
              <Button variant="ghost" size="sm" aria-label={t.correctFor(label)} onClick={() => onCorrect(deck, label, list)}>
                <Pencil />
                {t.correct}
              </Button>
            )}
            {resubmit && slot.status === "rejected" && (
              <Button asChild variant="secondary" size="sm">
                <Link to={resubmit}>{t.resubmit}</Link>
              </Button>
            )}
          </div>
        ) : null}
        {resubmit && slot.status === "rejected" && <p className="text-xs text-muted">{t.resubmitHint}</p>}
      </div>
    </li>
  );
}

function RejectDialog({ matchId, deck, label, onDone }: { matchId: number; deck: number; label: string; onDone: () => void }) {
  const reject = useRejectDeck(matchId);
  const [reason, setReason] = useState("");
  return (
    <ConfirmDialog
      title={t.rejectTitle(label)}
      description={t.rejectHint}
      action={t.reject}
      pending={reject.isPending}
      error={reject.error?.message}
      disabled={reason.trim() === ""}
      onConfirm={() => reject.mutate({ deck, reason: reason.trim() }, { onSuccess: onDone })}
    >
      <TextArea label={t.reasonLabel} maxLength={500} required value={reason} onChange={(e) => setReason(e.target.value)} />
    </ConfirmDialog>
  );
}

function CorrectDialog({ matchId, deck, label, list, onDone }: { matchId: number; deck: number; label: string; list: string; onDone: () => void }) {
  const correct = useCorrectDeck(matchId);
  const toast = useToast();
  const [text, setText] = useState(list);
  return (
    <ConfirmDialog
      title={t.correctTitle(label)}
      description={t.correctHint}
      action={t.correctSave}
      tone="primary"
      pending={correct.isPending}
      error={correct.error?.message}
      disabled={text.trim() === "" || text.trim() === list.trim()}
      onConfirm={() =>
        correct.mutate(
          { deck, list: text.trim() },
          {
            onSuccess: () => {
              toast({ title: t.corrected, tone: "success" });
              onDone();
            },
          },
        )
      }
    >
      <TextArea label={t.correctList} rows={14} required value={text} onChange={(e) => setText(e.target.value)} />
    </ConfirmDialog>
  );
}

function OverrideDialog({ matchId, onDone }: { matchId: number; onDone: () => void }) {
  const override = useOverride(matchId);
  const [note, setNote] = useState("");
  return (
    <ConfirmDialog
      title={t.overrideTitle}
      description={t.overrideHint}
      action={t.override}
      tone="primary"
      pending={override.isPending}
      error={override.error?.message}
      onConfirm={() => override.mutate(note.trim(), { onSuccess: onDone })}
    >
      <TextArea label={t.overrideNote} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
    </ConfirmDialog>
  );
}

function OpenDialog({ matchId, onDone }: { matchId: number; onDone: () => void }) {
  const open = useOpenRoom(matchId);
  return (
    <ConfirmDialog
      title={t.openTitle}
      description={t.openHint}
      action={t.open}
      tone="primary"
      pending={open.isPending}
      error={open.error?.message}
      onConfirm={() => open.mutate(undefined, { onSuccess: onDone })}
    />
  );
}
