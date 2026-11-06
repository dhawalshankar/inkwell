import { useRef, useState, type ReactNode, type RefObject } from "react";
import { Dialog, DialogReturnFocus } from "../../ui";

// A page's dialogs map each kind to what it opens with (void for nothing).
export type OpenDialog<M> = { [K in keyof M]: { kind: K; payload: M[K] } }[keyof M];

type Payload<P> = [P] extends [void] ? [] : [P];

export type DialogControl<M> = {
  current: OpenDialog<M> | null;
  open: <K extends keyof M>(kind: K, ...payload: Payload<M[K]>) => void;
  close: () => void;
  returnFocus: RefObject<HTMLElement | null>;
};

// focusOrigin is what a dialog opened from el returns focus to. A menu item is
// gone once its menu closes, so it is the menu's button instead; Radix labels
// a menu by its trigger.
function focusOrigin(el: Element | null): HTMLElement | null {
  if (!(el instanceof HTMLElement)) return null;
  const trigger = el.closest('[role="menu"]')?.getAttribute("aria-labelledby");
  return trigger ? document.getElementById(trigger) : el;
}

// useDialog is the one dialog a page shows at a time.
export function useDialog<M>(): DialogControl<M> {
  const [current, setCurrent] = useState<OpenDialog<M> | null>(null);
  const returnFocus = useRef<HTMLElement | null>(null);
  return {
    current,
    open: (kind, ...payload: unknown[]) => {
      const el = document.activeElement;
      // A dialog handing over to the next keeps the first one's origin.
      if (!el?.closest('[role="dialog"]')) returnFocus.current = focusOrigin(el);
      setCurrent({ kind, payload: payload[0] } as OpenDialog<M>);
    },
    close: () => setCurrent(null),
    returnFocus,
  };
}

// DialogSwitch renders the open dialog's view. The Dialog root stays mounted,
// so one dialog can hand over to the next (an invite to its link).
export function DialogSwitch<M>({ dialog, views }: { dialog: DialogControl<M>; views: { [K in keyof M]: (payload: M[K]) => ReactNode } }) {
  const { current } = dialog;
  const view = current && (views[current.kind] as (payload: M[keyof M]) => ReactNode);
  return (
    <Dialog open={current !== null} onOpenChange={(o) => !o && dialog.close()}>
      <DialogReturnFocus value={dialog.returnFocus}>{current && view?.(current.payload)}</DialogReturnFocus>
    </Dialog>
  );
}
