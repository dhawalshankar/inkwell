import type { ReactNode } from "react";
import { cn } from "../lib/cn";

function InkDrop({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 64 72" aria-hidden className={className}>
      <path d="M32 4C24 20 10 32 10 46a22 22 0 0 0 44 0C54 32 40 20 32 4Z" fill="var(--ink-sapphire-soft)" />
      <path d="M32 14c-6 12-15 21-15 32a15 15 0 0 0 15 15" fill="none" stroke="var(--ink-sapphire)" strokeWidth="3" strokeLinecap="round" />
      <circle cx="49" cy="63" r="4" fill="var(--ink-amethyst-soft)" />
      <circle cx="56" cy="54" r="2.5" fill="var(--ink-amber-soft)" />
    </svg>
  );
}

type EmptyStateProps = {
  title: ReactNode;
  titleAs?: "p" | "h1" | "h2";
  children?: ReactNode;
  className?: string;
};

export function EmptyState({ title, titleAs: Title = "p", children, className }: EmptyStateProps) {
  return (
    <div className={cn("flex flex-col items-center px-4 py-12 text-center", className)}>
      <InkDrop className="mb-4 h-20 w-auto" />
      <Title className="font-display text-lg font-semibold">{title}</Title>
      {children && <div className="mt-2 flex max-w-md flex-col items-center gap-4 text-sm text-muted">{children}</div>}
    </div>
  );
}
