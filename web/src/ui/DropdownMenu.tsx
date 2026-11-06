import { DropdownMenu as M } from "radix-ui";
import { Check } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { cn } from "../lib/cn";

export const DropdownMenu = M.Root;
export const DropdownMenuTrigger = M.Trigger;
export const DropdownMenuRadioGroup = M.RadioGroup;

const item =
  "relative flex cursor-default items-center gap-2 rounded-md px-2 py-1.5 text-sm outline-none select-none data-highlighted:bg-surface-2 data-disabled:text-muted [&_svg]:size-4";

export function DropdownMenuContent({ className, ...props }: ComponentProps<typeof M.Content>) {
  return (
    <M.Portal>
      <M.Content
        sideOffset={6}
        align="end"
        className={cn("z-50 min-w-44 max-w-[min(18rem,calc(100vw-2rem))] animate-pop-in rounded-lg border border-border bg-surface p-1 shadow-card", className)}
        {...props}
      />
    </M.Portal>
  );
}

// A hint is a line of help below the label, e.g. why the item is disabled.
export function DropdownMenuItem({ className, hint, children, ...props }: ComponentProps<typeof M.Item> & { hint?: ReactNode }) {
  return (
    <M.Item className={cn(item, className)} {...props}>
      {hint ? (
        <span className="flex flex-col">
          <span>{children}</span>
          <span className="text-xs text-muted">{hint}</span>
        </span>
      ) : (
        children
      )}
    </M.Item>
  );
}

export function DropdownMenuRadioItem({ className, children, ...props }: ComponentProps<typeof M.RadioItem>) {
  return (
    <M.RadioItem className={cn(item, "pr-8", className)} {...props}>
      {children}
      <M.ItemIndicator className="absolute right-2">
        <Check className="text-link" />
      </M.ItemIndicator>
    </M.RadioItem>
  );
}

export function DropdownMenuLabel({ className, ...props }: ComponentProps<typeof M.Label>) {
  return <M.Label className={cn("px-2 py-1.5 text-xs font-semibold text-muted", className)} {...props} />;
}

export function DropdownMenuSeparator({ className, ...props }: ComponentProps<typeof M.Separator>) {
  return <M.Separator className={cn("-mx-1 my-1 h-px bg-border", className)} {...props} />;
}
