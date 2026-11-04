import { Select as S } from "radix-ui";
import { Check, ChevronDown } from "lucide-react";
import { useId } from "react";
import { cn } from "../lib/cn";
import { styleNonce } from "../lib/csp";

type SelectProps = {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  options: { value: string; label: string }[];
  className?: string;
};

export function Select({ label, value, onValueChange, options, className }: SelectProps) {
  const id = useId();
  return (
    <div className="inline-flex flex-col gap-1">
      <label htmlFor={id} className="text-xs font-medium text-muted">
        {label}
      </label>
      <S.Root value={value} onValueChange={onValueChange}>
        <S.Trigger
          id={id}
          className={cn(
            "inline-flex h-10 min-w-40 items-center justify-between gap-2 rounded-lg border border-border bg-surface px-3 text-sm",
            "hover:bg-surface-2",
            className,
          )}
        >
          <S.Value />
          <S.Icon>
            <ChevronDown className="size-4 text-muted" />
          </S.Icon>
        </S.Trigger>
        <S.Portal>
          <S.Content
            position="popper"
            sideOffset={4}
            className="z-50 min-w-(--radix-select-trigger-width) animate-pop-in overflow-hidden rounded-lg border border-border bg-surface p-1 shadow-card"
          >
            <S.Viewport nonce={styleNonce}>
              {options.map((o) => (
                <S.Item
                  key={o.value}
                  value={o.value}
                  className="relative flex cursor-default items-center rounded-md py-1.5 pr-8 pl-2 text-sm outline-none select-none data-highlighted:bg-surface-2"
                >
                  <S.ItemText>{o.label}</S.ItemText>
                  <S.ItemIndicator className="absolute right-2">
                    <Check className="size-4 text-link" />
                  </S.ItemIndicator>
                </S.Item>
              ))}
            </S.Viewport>
          </S.Content>
        </S.Portal>
      </S.Root>
    </div>
  );
}
