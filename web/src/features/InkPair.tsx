import amber from "../assets/inks/amber.svg";
import amethyst from "../assets/inks/amethyst.svg";
import emerald from "../assets/inks/emerald.svg";
import ruby from "../assets/inks/ruby.svg";
import sapphire from "../assets/inks/sapphire.svg";
import steel from "../assets/inks/steel.svg";
import { cn } from "../lib/cn";

// The game's ink symbols, self-hosted copies of dreamborn.ink's SVGs.
const icons = { amber, amethyst, emerald, ruby, sapphire, steel };

export type Ink = keyof typeof icons;

function isInk(s: string): s is Ink {
  return Object.hasOwn(icons, s);
}

const inkName = (ink: Ink) => ink[0].toUpperCase() + ink.slice(1);

export function InkIcon({ ink, className }: { ink: Ink; className?: string }) {
  return <img src={icons[ink]} alt="" aria-hidden className={cn("size-6 shrink-0", className)} />;
}

// InkPair shows a deck's inks, e.g. for the combo id "amber_steel", as their
// icons with the label next to them.
export function InkPair({ combo, label, className }: { combo: string | null; label?: string | null; className?: string }) {
  const inks = (combo ?? "").split("_").filter(isInk);
  if (inks.length === 0) return null;
  return (
    <span className={cn("inline-flex min-w-0 items-center gap-1.5 text-xs text-muted", className)}>
      <span className="inline-flex shrink-0 gap-0.5">
        {inks.map((ink) => (
          <InkIcon key={ink} ink={ink} />
        ))}
      </span>
      <span className="truncate">{label ?? inks.map(inkName).join(" / ")}</span>
    </span>
  );
}
