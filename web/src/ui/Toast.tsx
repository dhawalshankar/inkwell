import { Toast as T } from "radix-ui";
import { X } from "lucide-react";
import { createContext, useCallback, useContext, useState, type ReactNode } from "react";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";

type ToastTone = "neutral" | "success" | "danger";
type ToastInput = { title: string; description?: string; tone?: ToastTone; action?: { label: string; onClick: () => void } };
type ToastItem = ToastInput & { id: number };

const ToastContext = createContext<(t: ToastInput) => void>(() => {});

export function useToast() {
  return useContext(ToastContext);
}

const toneBar: Record<ToastTone, string> = {
  neutral: "before:bg-border",
  success: "before:bg-success",
  danger: "before:bg-danger",
};

let nextId = 1;

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const show = useCallback((t: ToastInput) => setToasts((all) => [...all, { ...t, id: nextId++ }]), []);
  const remove = (id: number) => setToasts((all) => all.filter((t) => t.id !== id));

  return (
    <ToastContext value={show}>
      <T.Provider swipeDirection="right" duration={5000}>
        {children}
        {toasts.map((t) => (
          <T.Root
            key={t.id}
            duration={t.action ? 8000 : undefined}
            onOpenChange={(open) => !open && remove(t.id)}
            className={cn(
              "relative flex animate-pop-in items-start gap-3 overflow-hidden rounded-lg border border-border bg-surface py-3 pr-3 pl-4 shadow-card",
              "before:absolute before:inset-y-0 before:left-0 before:w-1",
              toneBar[t.tone ?? "neutral"],
            )}
          >
            <div className="flex-1">
              <T.Title className="text-sm font-semibold">{t.title}</T.Title>
              {t.description && <T.Description className="mt-0.5 text-sm text-muted">{t.description}</T.Description>}
            </div>
            {t.action && (
              <T.Action altText={t.action.label} asChild>
                <button type="button" onClick={t.action.onClick} className="rounded-md px-2 py-1 text-sm font-medium text-link hover:bg-surface-2">
                  {t.action.label}
                </button>
              </T.Action>
            )}
            <T.Close aria-label={de.common.close} className="rounded-md p-1 text-muted hover:bg-surface-2">
              <X className="size-4" />
            </T.Close>
          </T.Root>
        ))}
        <T.Viewport label={de.common.notifications} className="fixed right-0 bottom-[calc(4.5rem+env(safe-area-inset-bottom))] z-[60] md:bottom-0 flex w-full max-w-sm list-none flex-col gap-2 p-4 outline-none" />
      </T.Provider>
    </ToastContext>
  );
}
