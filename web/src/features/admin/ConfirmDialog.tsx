import type { ReactNode } from "react";
import { de } from "../../i18n/de";
import { Button, DialogClose, DialogContent, FormError } from "../../ui";

// ConfirmDialog asks before an action that can't be undone and says what
// follows from it. It goes inside a Dialog.
export function ConfirmDialog({
  title,
  description,
  action,
  onConfirm,
  pending,
  error,
  disabled,
  children,
}: {
  title: string;
  description: ReactNode;
  action: string;
  onConfirm: () => void;
  pending: boolean;
  error?: string;
  disabled?: boolean;
  children?: ReactNode;
}) {
  return (
    <DialogContent title={title} description={description}>
      <div className="flex flex-col gap-4">
        {children}
        <FormError>{error}</FormError>
        <div className="flex justify-end gap-2">
          <DialogClose asChild>
            <Button variant="secondary">{de.admin.cancel}</Button>
          </DialogClose>
          <Button variant="danger" onClick={onConfirm} disabled={pending || disabled}>
            {action}
          </Button>
        </div>
      </div>
    </DialogContent>
  );
}
