import { useId, type ComponentProps, type ReactNode } from "react";
import { cn } from "../lib/cn";

type FieldProps = Omit<ComponentProps<"input">, "id"> & {
  label: string;
  hint?: ReactNode;
  error?: string;
};

// Field is a labelled text input with an optional hint and error below it.
export function Field({ label, hint, error, className, ...props }: FieldProps) {
  const id = useId();
  const hintId = `${id}-hint`;
  const errorId = `${id}-error`;
  const describedBy = [hint && hintId, error && errorId].filter(Boolean).join(" ") || undefined;
  return (
    <div className={cn("flex flex-col gap-1", className)}>
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      <input
        id={id}
        aria-describedby={describedBy}
        aria-invalid={error ? true : undefined}
        className={cn(
          "h-11 w-full rounded-xl border bg-surface px-3.5 placeholder:text-muted hover:bg-surface-2 focus-visible:border-accent focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-accent/15",
          error ? "border-danger" : "border-border",
        )}
        {...props}
      />
      {hint && (
        <p id={hintId} className="text-xs text-muted">
          {hint}
        </p>
      )}
      {error && (
        <p id={errorId} role="alert" className="text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  );
}

// FormError is a form's error message, announced when it appears.
export function FormError({ children }: { children?: ReactNode }) {
  return (
    <p role="alert" className={cn("text-sm text-danger", !children && "sr-only")}>
      {children}
    </p>
  );
}
