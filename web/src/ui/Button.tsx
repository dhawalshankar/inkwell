import { Slot } from "radix-ui";
import type { ComponentProps } from "react";
import { cn } from "../lib/cn";

const variants = {
  primary: "bg-accent font-semibold text-accent-fg hover:brightness-110 hover:glimmer",
  secondary: "border border-border bg-surface-2 text-text hover:border-accent",
  ghost: "text-text hover:bg-surface-2",
  danger: "bg-danger text-danger-fg hover:brightness-110",
};

const sizes = {
  sm: "h-11 px-4 text-sm gap-1.5 md:h-9 md:px-3.5",
  md: "h-11 px-5 gap-2",
  icon: "size-11 justify-center",
};

type ButtonProps = ComponentProps<"button"> & {
  variant?: keyof typeof variants;
  size?: keyof typeof sizes;
  asChild?: boolean;
};

export function Button({ variant = "primary", size = "md", asChild, className, type, ...props }: ButtonProps) {
  const Comp = asChild ? Slot.Root : "button";
  return (
    <Comp
      type={asChild ? type : (type ?? "button")}
      className={cn(
        "inline-flex items-center rounded-full font-medium no-underline transition duration-150 ease-out",
        "disabled:pointer-events-none disabled:opacity-50 [&_svg]:size-4 [&_svg]:shrink-0",
        variants[variant],
        sizes[size],
        className,
      )}
      {...props}
    />
  );
}
