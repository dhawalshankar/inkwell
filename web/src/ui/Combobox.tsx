import { Search } from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { cn } from "../lib/cn";
import { fold } from "../lib/fold";

export type ComboboxOption = {
  value: string;
  label: string;
  // Shown after the label, e.g. the team someone plays for; searched too.
  hint?: string;
  // Searched, but not shown (nicknames, old addresses).
  keywords?: string[];
  disabled?: boolean;
};

type ComboboxProps = {
  label: string;
  options: ComboboxOption[];
  onSelect: (value: string) => void;
  // For options loaded per search; called with the text as typed.
  onTextChange?: (text: string) => void;
  placeholder?: string;
  empty: string;
  disabled?: boolean;
  className?: string;
};

const maxShown = 50;

// Combobox is a search field that picks one option from a long list (the
// WAI-ARIA combobox pattern with a list box). It clears after each pick, so
// several can be picked one after another.
export function Combobox({ label, options, onSelect, onTextChange, placeholder, empty, disabled, className }: ComboboxProps) {
  const id = useId();
  const listId = `${id}-list`;
  const [text, setText] = useState("");
  const [open, setOpen] = useState(false);
  // -1 until an option is moved to, so Enter never picks one nobody chose.
  const [active, setActive] = useState(-1);
  const list = useRef<HTMLUListElement>(null);
  const input = useRef<HTMLInputElement>(null);

  const shown = useMemo(() => {
    const words = fold(text).split(/\s+/).filter(Boolean);
    if (words.length === 0) return options.slice(0, maxShown);
    return options
      .filter((o) => {
        const hay = fold([o.label, o.hint ?? "", ...(o.keywords ?? [])].join(" "));
        return words.every((w) => hay.includes(w));
      })
      .slice(0, maxShown);
  }, [options, text]);

  const pick = (o: ComboboxOption | undefined) => {
    if (!o || o.disabled) return;
    onSelect(o.value);
    setText("");
    onTextChange?.("");
    setActive(-1);
    input.current?.focus();
  };

  const move = (step: number) => {
    if (shown.every((o) => o.disabled)) return;
    setOpen(true);
    setActive((i) => {
      let next = i < 0 && step < 0 ? shown.length - 1 : i < 0 ? 0 : (i + step + shown.length) % shown.length;
      while (shown[next].disabled) next = (next + step + shown.length) % shown.length;
      return next;
    });
  };

  useEffect(() => {
    if (active >= 0) list.current?.children[active]?.scrollIntoView({ block: "nearest" });
  }, [active]);

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown") move(1);
    else if (e.key === "ArrowUp") move(-1);
    else if (e.key === "Enter" && open && active >= 0) pick(shown[active]);
    else if (e.key === "Escape" && open) setOpen(false);
    else return;
    e.preventDefault();
    if (e.key === "Escape") e.stopPropagation();
  };

  const expanded = open && !disabled;
  const activeId = expanded && shown[active] ? `${id}-${active}` : undefined;
  return (
    <div className={cn("relative inline-flex flex-col gap-1", className)}>
      <label htmlFor={id} className="text-xs font-medium text-muted">
        {label}
      </label>
      <span className="relative">
        <Search aria-hidden className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted" />
        <input
          ref={input}
          id={id}
          type="text"
          role="combobox"
          autoComplete="off"
          aria-expanded={expanded}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={activeId}
          disabled={disabled}
          value={text}
          placeholder={placeholder}
          onChange={(e) => {
            setText(e.target.value);
            onTextChange?.(e.target.value);
            setActive(-1);
            setOpen(true);
          }}
          onFocus={() => setOpen(true)}
          onClick={() => setOpen(true)}
          onBlur={() => {
            setOpen(false);
            setActive(-1);
          }}
          onKeyDown={onKeyDown}
          className="h-10 w-full rounded-lg border border-border bg-surface pr-3 pl-9 text-sm placeholder:text-muted hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent disabled:opacity-50"
        />
      </span>
      <ul
        ref={list}
        id={listId}
        role="listbox"
        aria-label={label}
        hidden={!expanded}
        className="absolute top-full z-40 mt-1 max-h-72 w-full animate-pop-in overflow-y-auto rounded-lg border border-border bg-surface p-1 shadow-card"
      >
        {!expanded ? null : shown.length === 0 ? (
          <li className="px-2 py-1.5 text-sm text-muted">{empty}</li>
        ) : (
          shown.map((o, i) => (
            <li
              key={o.value}
              id={`${id}-${i}`}
              role="option"
              aria-selected={i === active}
              aria-disabled={o.disabled || undefined}
              // Keep the focus in the input, so the blur doesn't close the list before the click.
              onMouseDown={(e) => e.preventDefault()}
              onMouseEnter={() => !o.disabled && setActive(i)}
              onClick={() => pick(o)}
              className={cn(
                "flex cursor-default items-baseline justify-between gap-3 rounded-md px-2 py-1.5 text-sm whitespace-nowrap select-none",
                i === active && "bg-surface-2",
                o.disabled && "text-muted",
              )}
            >
              <span className="min-w-0 truncate">{o.label}</span>
              {o.hint && <span className="shrink-0 text-xs text-muted">{o.hint}</span>}
            </li>
          ))
        )}
      </ul>
    </div>
  );
}
