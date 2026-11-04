import { Dialog as D } from "radix-ui";
import { X } from "lucide-react";
import type { ReactNode } from "react";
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
  return <D.Overlay className="fixed inset-0 z-40 animate-fade-in bg-black/50" />;
}

function Header({ title, description }: Pick<ContentProps, "title" | "description">) {
  return (
    <div className="mb-4 flex items-start gap-4">
      <div className="flex-1">
        <D.Title className="text-xl">{title}</D.Title>
        {description && <D.Description className="mt-1 text-sm text-muted">{description}</D.Description>}
      </div>
      <D.Close asChild>
        <Button variant="ghost" size="icon" aria-label={de.common.close} className="-mt-2 -mr-2">
          <X />
        </Button>
      </D.Close>
    </div>
  );
}

export function DialogContent({ title, description, children, className }: ContentProps) {
  return (
    <D.Portal>
      <Overlay />
      <D.Content
        {...(description ? {} : { "aria-describedby": undefined })}
        className={cn(
          "fixed top-1/2 left-1/2 z-50 w-[calc(100vw-2rem)] max-w-lg -translate-x-1/2 -translate-y-1/2",
          "animate-pop-in rounded-xl border border-border bg-surface p-5 shadow-card",
          className,
        )}
      >
        <Header title={title} description={description} />
        {children}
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
