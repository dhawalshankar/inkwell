import type { ComponentProps } from "react";
import { cn } from "../lib/cn";

const tones = {
  neutral: "bg-surface-2 text-muted",
  accent: "bg-ink-sapphire-soft text-ink-sapphire",
  success: "bg-ink-emerald-soft text-ink-emerald",
  warning: "bg-ink-amber-soft text-ink-amber",
  danger: "bg-ink-ruby-soft text-ink-ruby",
  amethyst: "bg-ink-amethyst-soft text-ink-amethyst",
  steel: "bg-ink-steel-soft text-ink-steel",
  live: "bg-live-soft text-live-text font-bold",
  win: "bg-win-soft text-win font-semibold",
  draw: "bg-draw-soft text-draw font-semibold",
  loss: "bg-loss-soft text-loss font-semibold",
  overtime: "bg-overtime-soft text-overtime font-semibold",
};

export type BadgeTone = keyof typeof tones;

export function Badge({ tone = "neutral", className, ...props }: ComponentProps<"span"> & { tone?: BadgeTone }) {
  return (
    <span
      className={cn("inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-medium", tones[tone], className)}
      {...props}
    />
  );
}
