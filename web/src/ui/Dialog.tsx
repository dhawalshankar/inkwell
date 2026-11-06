import { Dialog as D } from "radix-ui";
import { X } from "lucide-react";
import { createContext, useContext, useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { Button } from "./Button";

export const Dialog = D.Root;
export const DialogTrigger = D.Trigger;
export const DialogClose = D.Close;

type ContentProps = {
  title: ReactNode;
  description?: ReactNode;
  children?: ReactNode;
  className?: string;
};

function Overlay() {
  return <D.Overlay className="fixed inset-0 z-50 animate-fade-in bg-black/50" />;
}

// While a dialog has unsaved changes, closing it asks first.
const Guard = createContext<(() => void) | null>(null);

// Radix returns focus only to a DialogTrigger. A dialog opened another way
// (from a row menu, say) gets the element to return to from here; a dialog
// nested inside it doesn't inherit it.
export const DialogReturnFocus = createContext<RefObject<HTMLElement | null> | null>(null);

function CloseButton({ className }: { className?: string }) {
  const ask = useContext(Guard);
  const button = (
    <Button variant="ghost" size="icon" aria-label={de.common.close} className={className} onClick={ask ?? undefined}>
      <X />
    </Button>
  );
  return ask ? button : <D.Close asChild>{button}</D.Close>;
}

function Header({ title, description }: Pick<ContentProps, "title" | "description">) {
  return (
    <div className="mb-4 flex items-start gap-4">
      <div className="flex-1">
        <D.Title className="text-xl">{title}</D.Title>
        {description && <D.Description className="mt-1 text-sm text-muted">{description}</D.Description>}
      </div>
      <CloseButton className="-mt-2 -mr-2" />
    </div>
  );
}

// DialogCancel is a form's cancel button; like the close button, it asks
// before dropping unsaved changes.
export function DialogCancel({ children }: { children: ReactNode }) {
  const ask = useContext(Guard);
  const button = (
    <Button variant="secondary" onClick={ask ?? undefined}>
      {children}
    </Button>
  );
  return ask ? button : <D.Close asChild>{button}</D.Close>;
}

function Discard({ onKeep }: { onKeep: () => void }) {
  const keep = useRef<HTMLButtonElement>(null);
  useEffect(() => keep.current?.focus(), []);
  return (
    <div role="alert" className="mb-4 flex flex-col gap-3 rounded-lg border border-warning bg-surface-2 p-3 text-sm sm:flex-row sm:items-center">
      <p className="flex-1">{de.common.unsaved}</p>
      <div className="flex justify-end gap-2">
        <Button ref={keep} variant="secondary" size="sm" onClick={onKeep}>
          {de.common.keepEditing}
        </Button>
        <D.Close asChild>
          <Button variant="danger" size="sm">
            {de.common.discard}
          </Button>
        </D.Close>
      </div>
    </div>
  );
}

export function DialogContent({ title, description, children, className, dirty = false }: ContentProps & { dirty?: boolean }) {
  const [asking, setAsking] = useState(false);
  const returnFocus = useContext(DialogReturnFocus);
  const ask = () => setAsking(true);
  const guard = (e: Event) => {
    if (!dirty) return;
    e.preventDefault();
    ask();
  };
  const restoreFocus = (e: Event) => {
    const el = returnFocus?.current;
    if (!el?.isConnected) return;
    e.preventDefault();
    el.focus();
  };
  return (
    <D.Portal>
      <Overlay />
      <D.Content
        {...(description ? {} : { "aria-describedby": undefined })}
        onEscapeKeyDown={guard}
        onPointerDownOutside={guard}
        onCloseAutoFocus={restoreFocus}
        className={cn(
          "fixed top-1/2 left-1/2 z-50 w-[calc(100vw-2rem)] max-w-lg -translate-x-1/2 -translate-y-1/2",
          "animate-pop-in rounded-xl border border-border bg-surface p-5 shadow-card",
          className,
        )}
      >
        <Guard value={dirty ? ask : null}>
          <DialogReturnFocus value={null}>
            <Header title={title} description={description} />
            {dirty && asking && <Discard onKeep={() => setAsking(false)} />}
            {children}
          </DialogReturnFocus>
        </Guard>
      </D.Content>
    </D.Portal>
  );
}

export const Sheet = D.Root;
export const SheetTrigger = D.Trigger;
export const SheetClose = D.Close;

export function SheetContent({ title, description, children, className }: ContentProps) {
  return (
    <D.Portal>
      <Overlay />
      <D.Content
        {...(description ? {} : { "aria-describedby": undefined })}
        className={cn(
          "fixed inset-x-0 bottom-0 z-50 max-h-[85dvh] overflow-y-auto animate-sheet-up",
          "rounded-t-2xl border-t border-border bg-surface px-4 pt-3 pb-[max(1rem,env(safe-area-inset-bottom))]",
          className,
        )}
      >
        <div aria-hidden className="mx-auto mb-3 h-1 w-10 rounded-full bg-border" />
        <Header title={title} description={description} />
        {children}
      </D.Content>
    </D.Portal>
  );
}
