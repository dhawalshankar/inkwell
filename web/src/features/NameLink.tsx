import type { ReactNode } from "react";
import { Link } from "react-router";
import { cn } from "../lib/cn";

// Names in tables and sheets link to their pages but read as text until hovered.
const nameLink = "text-inherit no-underline decoration-1 underline-offset-2 hover:underline focus-visible:underline";

export function TeamLink({ slug, className, children }: { slug: string; className?: string; children: ReactNode }) {
  return (
    <Link to={`/team/${slug}`} className={cn(nameLink, className)}>
      {children}
    </Link>
  );
}

export function PlayerLink({ slug, className, children }: { slug: string; className?: string; children: ReactNode }) {
  return (
    <Link to={`/player/${slug}`} className={cn(nameLink, className)}>
      {children}
    </Link>
  );
}
