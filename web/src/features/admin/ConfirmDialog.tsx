import { useState, type ReactNode } from "react";
import { de } from "../../i18n/de";
import { Button, DialogClose, DialogContent, Field, FormError } from "../../ui";

// ConfirmDialog asks before an action and says what follows from it. It goes
// inside a Dialog. tone is "primary" for an action that destroys nothing;
// typed asks for a text (e.g. the name) before an action that can't be undone.
export function ConfirmDialog({
  title,
  description,
  action,
  onConfirm,
  pending,
  error,
  disabled,
  tone = "danger",
  typed,
  children,
}: {
  title: string;
  description: ReactNode;
  action: string;
  onConfirm: () => void;
  pending: boolean;
  error?: string;
  disabled?: boolean;
  tone?: "danger" | "primary";
  typed?: { label: string; value: string };
  children?: ReactNode;
}) {
  const [text, setText] = useState("");
  const unconfirmed = typed !== undefined && text.trim() !== typed.value;
  return (
    <DialogContent title={title} description={description}>
      <div className="flex flex-col gap-4">
        {children}
        {typed && <Field label={typed.label} autoComplete="off" value={text} onChange={(e) => setText(e.target.value)} />}
        <FormError>{error}</FormError>
        <div className="flex justify-end gap-2">
          <DialogClose asChild>
            <Button variant="secondary">{de.admin.cancel}</Button>
          </DialogClose>
          <Button variant={tone} onClick={onConfirm} disabled={pending || disabled || unconfirmed} aria-busy={pending || undefined}>
            {action}
          </Button>
        </div>
      </div>
    </DialogContent>
  );
}
