import { useId, type ComponentProps, type ReactNode } from "react";
import { cn } from "../lib/cn";

type FieldProps = Omit<ComponentProps<"input">, "id"> & {
  label: string;
  hint?: ReactNode;
};

// Field is a labelled text input with an optional hint below it.
export function Field({ label, hint, className, ...props }: FieldProps) {
  const id = useId();
  const hintId = `${id}-hint`;
  return (
    <div className={cn("flex flex-col gap-1", className)}>
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      <input
        id={id}
        aria-describedby={hint ? hintId : undefined}
        className="h-10 w-full rounded-lg border border-border bg-surface px-3 placeholder:text-muted hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent"
        {...props}
      />
      {hint && (
        <p id={hintId} className="text-xs text-muted">
          {hint}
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
