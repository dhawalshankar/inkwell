import { useState, type ReactNode } from "react";
import { useDuelCommand, type DuelCommand } from "../../api/duel";
import { ConfirmDialog } from "../admin/ConfirmDialog";
import { TextArea } from "../TextArea";

// The server refuses longer notes on any duel command.
const maxNote = 500;

// CommandDialog asks before a duel command; note asks for a text that goes
// along as the command's note, required unless optional.
export function CommandDialog({
  matchId,
  command,
  title,
  description,
  action,
  tone = "primary",
  note,
  onDone,
}: {
  matchId: number;
  command: DuelCommand;
  title: string;
  description: ReactNode;
  action: string;
  tone?: "primary" | "danger";
  note?: { label: string; optional?: boolean };
  onDone: () => void;
}) {
  const send = useDuelCommand(matchId);
  const [text, setText] = useState("");
  const missing = note !== undefined && !note.optional && text.trim() === "";
  return (
    <ConfirmDialog
      title={title}
      description={description}
      action={action}
      tone={tone}
      pending={send.isPending}
      error={send.error?.message}
      disabled={missing}
      onConfirm={() => send.mutate(note ? { ...command, note: text.trim() } : command, { onSuccess: onDone })}
    >
      {note && <TextArea label={note.label} value={text} onChange={(e) => setText(e.target.value)} maxLength={maxNote} />}
    </ConfirmDialog>
  );
}
