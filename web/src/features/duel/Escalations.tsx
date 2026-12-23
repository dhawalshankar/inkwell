import { Megaphone } from "lucide-react";
import { useState } from "react";
import { useDuelCommand, type DuelEscalation, type DuelView } from "../../api/duel";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Badge, Button, FormError, Select } from "../../ui";
import { DialogSwitch, useDialog } from "../admin/useDialog";
import { onSubmit } from "../AuthCard";
import { RoomPanel } from "../draft/parts";
import { TextArea } from "../TextArea";
import { CommandDialog } from "./CommandDialog";
import { can } from "./parts";

const t = de.duel.escalations;

export function Escalations({ view, list }: { view: DuelView; list: DuelEscalation[] }) {
  const dialog = useDialog<{ close: number }>();
  const take = useDuelCommand(view.matchId);
  const open = list.some((e) => !e.closed);
  return (
    <RoomPanel title={t.title} strong={open} aside={open ? <Badge tone="warning">{t.open}</Badge> : undefined}>
      {can(view, "escalate") && <EscalateForm view={view} />}
      <section aria-label={t.list} className="flex flex-col gap-2">
        {list.length === 0 ? (
          <p className="text-sm text-muted">{t.none}</p>
        ) : (
          <ul className="flex flex-col gap-2">
            {list.map((e) => {
              const about = [formatDateTime(e.at), e.table !== null && de.duel.tables.table(e.table), e.team && t.from(view.teams[e.team].name)].filter(Boolean).join(" · ");
              return (
                <li key={e.seq} className="flex flex-col gap-1 rounded-xl border border-border bg-surface-2 px-3 py-2 text-sm">
                  <div className="flex flex-wrap items-center gap-2">
                    <CallState call={e} />
                    <span className="text-muted">
                      {about}
                    </span>
                    <span className="ml-auto flex flex-wrap gap-2">
                      {!e.closed && !e.taken && can(view, "take_escalation") && (
                        <Button
                          size="sm"
                          variant="secondary"
                          aria-label={t.actionLabel(t.take, about)}
                          disabled={take.isPending}
                          aria-busy={take.isPending || undefined}
                          onClick={() => take.mutate({ type: "take_escalation", escalation: e.seq })}
                        >
                          {t.take}
                        </Button>
                      )}
                      {!e.closed && can(view, "close_escalation") && (
                        <Button size="sm" variant="ghost" aria-label={t.actionLabel(t.close, about)} onClick={() => dialog.open("close", e.seq)}>
                          {t.close}
                        </Button>
                      )}
                    </span>
                  </div>
                  <p className="break-words whitespace-pre-wrap">{e.note}</p>
                </li>
              );
            })}
          </ul>
        )}
        <FormError>{take.error?.message}</FormError>
      </section>
      <DialogSwitch
        dialog={dialog}
        views={{
          close: (seq) => (
            <CommandDialog
              matchId={view.matchId}
              command={{ type: "close_escalation", escalation: seq }}
              title={t.closeTitle}
              description={t.closeHint}
              action={t.close}
              note={{ label: de.duel.result.note, optional: true }}
              onDone={dialog.close}
            />
          ),
        }}
      />
    </RoomPanel>
  );
}

function CallState({ call }: { call: DuelEscalation }) {
  if (call.closed) return <Badge tone="success">{t.closed}</Badge>;
  if (call.taken) return <Badge tone="steel">{call.mine ? t.takenByMe : t.taken}</Badge>;
  return <Badge tone="warning">{t.open}</Badge>;
}

function EscalateForm({ view }: { view: DuelView }) {
  const send = useDuelCommand(view.matchId);
  const [table, setTable] = useState("0");
  const [note, setNote] = useState("");
  const submit = () => {
    if (!note.trim()) return;
    send.mutate(
      { type: "escalate", table: Number(table), note: note.trim() },
      {
        onSuccess: () => {
          setNote("");
          setTable("0");
        },
      },
    );
  };
  return (
    <form onSubmit={onSubmit(submit)} className="flex flex-col gap-3">
      <Select
        label={t.table}
        value={table}
        onValueChange={setTable}
        options={[{ value: "0", label: t.allTables }, ...view.tables.map((tb) => ({ value: String(tb.no), label: de.duel.tables.table(tb.no) }))]}
      />
      <TextArea label={t.note} value={note} onChange={(e) => setNote(e.target.value)} maxLength={1000} />
      <div className="flex justify-end">
        <Button type="submit" variant="secondary" disabled={!note.trim() || send.isPending} aria-busy={send.isPending || undefined}>
          <Megaphone />
          {t.send}
        </Button>
      </div>
      <FormError>{send.error?.message}</FormError>
    </form>
  );
}
