import { Search } from "lucide-react";
import { useId } from "react";
import { cn } from "../lib/cn";

type SearchFieldProps = {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  placeholder?: string;
  className?: string;
};

export function SearchField({ label, value, onValueChange, placeholder, className }: SearchFieldProps) {
  const id = useId();
  return (
    <div className={cn("inline-flex flex-col gap-1", className)}>
      <label htmlFor={id} className="text-xs font-medium text-muted">
        {label}
      </label>
      <span className="relative">
        <Search aria-hidden className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted" />
        <input
          id={id}
          type="search"
          value={value}
          placeholder={placeholder}
          onChange={(e) => onValueChange(e.target.value)}
          className="h-10 w-full rounded-lg border border-border bg-surface pr-3 pl-9 text-sm placeholder:text-muted hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent"
        />
      </span>
    </div>
  );
}
