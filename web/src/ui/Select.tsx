import { Select as S } from "radix-ui";
import { Check, ChevronDown } from "lucide-react";
import { useId } from "react";
import { cn } from "../lib/cn";
import { styleNonce } from "../lib/csp";

type Option = { value: string; label: string };

// Options come as one flat list, or in groups with a heading each.
type SelectProps = {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  // Shown while value is "", i.e. nothing is picked yet.
  placeholder?: string;
  // The label is read out but not shown, e.g. in a table row whose column says it.
  hideLabel?: boolean;
  // Compact fits a table row.
  size?: "md" | "sm";
  disabled?: boolean;
  className?: string;
} & ({ options: Option[]; groups?: never } | { groups: { label: string; options: Option[] }[]; options?: never });

const itemClass =
  "relative flex cursor-default items-center rounded-md py-1.5 pr-8 pl-2 text-sm outline-none select-none data-highlighted:bg-surface-2";

function Items({ options }: { options: Option[] }) {
  return options.map((o) => (
    <S.Item key={o.value} value={o.value} className={itemClass}>
      <S.ItemText>{o.label}</S.ItemText>
      <S.ItemIndicator className="absolute right-2">
        <Check className="size-4 text-link" />
      </S.ItemIndicator>
    </S.Item>
  ));
}

export function Select({ label, value, onValueChange, placeholder, hideLabel, size = "md", disabled, options, groups, className }: SelectProps) {
  const id = useId();
  return (
    <div className="inline-flex flex-col gap-1">
      <label htmlFor={id} className={cn("text-xs font-medium text-muted", hideLabel && "sr-only")}>
        {label}
      </label>
      <S.Root value={value} onValueChange={onValueChange} disabled={disabled}>
        <S.Trigger
          id={id}
          className={cn(
            "inline-flex items-center justify-between gap-2 rounded-xl border border-border bg-surface text-sm",
            size === "md" ? "h-11 min-w-40 px-3.5" : "h-11 min-w-26 px-2.5 md:h-8 md:px-2",
            "hover:bg-surface-2 disabled:opacity-50",
            className,
          )}
        >
          <S.Value placeholder={<span className="text-muted">{placeholder}</span>} />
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
              {options ? (
                <Items options={options} />
              ) : (
                groups.map((g) => (
                  <S.Group key={g.label}>
                    <S.Label className="px-2 pt-2 pb-1 text-xs font-semibold text-muted">{g.label}</S.Label>
                    <Items options={g.options} />
                  </S.Group>
                ))
              )}
            </S.Viewport>
          </S.Content>
        </S.Portal>
      </S.Root>
    </div>
  );
}
