import { Search } from "lucide-react";
import { useEffect, useId, useMemo, useState, type KeyboardEvent } from "react";
import { useNavigate } from "react-router";
import { useMe, type Role } from "../api/auth";
import { usePlayers } from "../api/players";
import { useTeams } from "../api/teams";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { fold } from "../lib/fold";
import { Dialog, DialogContent, DialogTrigger } from "../ui";
import { sectionItems, type InfoLink, type NavSection } from "./nav";
import { useNav } from "./useNav";

const t = de.search;
const perGroup = 6;

type Entry = { id: string; label: string; hint?: string; to: string };
type Group = { id: string; label: string; entries: Entry[] };

const actions: { role: Role; label: string; to: string }[] = [
  { role: "admin", label: t.actions.results, to: "/admin/ergebnisse" },
  { role: "admin", label: t.actions.schedule, to: "/admin/spielplan" },
  { role: "admin", label: t.actions.teams, to: "/admin/teams" },
  { role: "admin", label: t.actions.players, to: "/admin/spieler" },
  { role: "admin", label: t.actions.accounts, to: "/admin/konten" },
];

function pageEntries(sections: NavSection[], info: InfoLink[]): Entry[] {
  return [
    ...sections.flatMap((s) =>
      s.to ? [{ id: s.to, label: s.label, to: s.to }] : sectionItems(s).map((i) => ({ id: i.to, label: i.label, hint: i.description, to: i.to })),
    ),
    ...info.map((l) => ({ id: l.to, label: l.label, to: l.to })),
  ];
}

const isMac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

function isEditable(el: Element | null) {
  return el instanceof HTMLElement && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName));
}

function Results({ onPick }: { onPick: (to: string) => void }) {
  const listId = useId();
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const { account } = useMe();
  const teams = useTeams();
  const players = usePlayers();
  const nav = useNav();
  const pages = useMemo(() => pageEntries(nav.sections, nav.info), [nav]);

  const groups = useMemo<Group[]>(() => {
    const onlyActions = query.startsWith(">");
    const q = fold((onlyActions ? query.slice(1) : query).trim());
    const hit = (e: Entry) => !q || fold(e.label).includes(q);
    const roles = account?.roles ?? [];
    const mine = actions
      .filter((a) => roles.includes(a.role) || roles.includes("admin"))
      .map((a) => ({ id: `action:${a.to}`, label: a.label, to: a.to }));
    const all: Group[] = onlyActions
      ? [{ id: "actions", label: t.groups.actions, entries: mine }]
      : [
          { id: "pages", label: t.groups.pages, entries: pages },
          {
            id: "teams",
            label: t.groups.teams,
            entries: (teams.data ?? []).map((x) => ({ id: `team:${x.slug}`, label: x.name, to: `/team/${x.slug}` })),
          },
          {
            id: "players",
            label: t.groups.players,
            entries: (players.data?.players ?? []).map((p) => ({
              id: `player:${p.slug}`,
              label: p.name,
              hint: p.team.name,
              to: `/player/${p.slug}`,
            })),
          },
          { id: "actions", label: t.groups.actions, entries: mine },
        ];
    return all.map((g) => ({ ...g, entries: g.entries.filter(hit).slice(0, perGroup) })).filter((g) => g.entries.length > 0);
  }, [query, account, teams.data, players.data, pages]);

  const flat = groups.flatMap((g) => g.entries);
  const current = flat.length ? Math.min(active, flat.length - 1) : -1;
  const optionId = (i: number) => `${listId}-${i}`;

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (!flat.length) return;
      const step = e.key === "ArrowDown" ? 1 : -1;
      const next = (current + step + flat.length) % flat.length;
      setActive(next);
      document.getElementById(optionId(next))?.scrollIntoView({ block: "nearest" });
    } else if (e.key === "Enter" && current >= 0) {
      e.preventDefault();
      onPick(flat[current].to);
    }
  };

  let index = -1;
  return (
    <div className="flex flex-col gap-3">
      <div className="relative">
        <Search aria-hidden className="pointer-events-none absolute top-1/2 left-3.5 size-4 -translate-y-1/2 text-muted" />
        <input
          role="combobox"
          autoFocus
          aria-label={t.title}
          aria-expanded={flat.length > 0}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={current >= 0 ? optionId(current) : undefined}
          autoComplete="off"
          spellCheck={false}
          placeholder={t.placeholder}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setActive(0);
          }}
          onKeyDown={onKeyDown}
          className="h-12 w-full rounded-xl border border-border bg-bg pr-3 pl-10 text-base text-text placeholder:text-muted focus:border-accent focus:ring-4 focus:ring-accent/15 focus:outline-none"
        />
      </div>
      <div id={listId} role="listbox" aria-label={t.results} className="max-h-[min(24rem,55dvh)] overflow-y-auto">
        {groups.length === 0 && <p className="px-3 py-6 text-center text-sm text-muted">{t.noResults}</p>}
        {groups.map((g) => (
          <div key={g.id} role="group" aria-labelledby={`${listId}-${g.id}`} className="pb-2">
            <p id={`${listId}-${g.id}`} role="presentation" className="label-caps px-3 pt-2 pb-1 text-muted">
              {g.label}
            </p>
            {g.entries.map((entry) => {
              index += 1;
              const i = index;
              const selected = i === current;
              return (
                <div
                  key={entry.id}
                  id={optionId(i)}
                  role="option"
                  aria-selected={selected}
                  onMouseMove={() => setActive(i)}
                  onClick={() => onPick(entry.to)}
                  className={cn(
                    "flex min-h-11 cursor-pointer items-center gap-3 rounded-xl px-3 py-2 text-sm",
                    selected ? "bg-surface-2 text-text shadow-[inset_3px_0_0_var(--accent)]" : "text-text",
                  )}
                >
                  <span className="font-medium">{entry.label}</span>
                  {entry.hint && <span className="ml-auto truncate text-muted">{entry.hint}</span>}
                </div>
              );
            })}
          </div>
        ))}
      </div>
      <p aria-hidden className="flex flex-wrap gap-x-3 border-t border-divider pt-3 text-xs text-muted">
        <span>{t.hints.move}</span>
        <span>·</span>
        <span>{t.hints.open}</span>
        <span>·</span>
        <span>{t.hints.actions}</span>
      </p>
    </div>
  );
}

export function CommandPalette() {
  const [open, setOpen] = useState(false);
  const navigate = useNavigate();

  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key.toLowerCase() !== "k" || !(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
      const focused = document.activeElement;
      if (isEditable(focused) && !focused?.closest("[data-command-palette]")) return;
      e.preventDefault();
      setOpen((o) => !o);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const pick = (to: string) => {
    setOpen(false);
    navigate(to);
  };

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        className={cn(
          "inline-flex size-11 shrink-0 items-center justify-center gap-2 rounded-full text-text transition-colors duration-150 hover:bg-surface-2",
          "lg:h-9 lg:w-52 lg:justify-start lg:border lg:border-border lg:bg-surface-2 lg:px-3.5 lg:text-sm lg:hover:border-accent",
        )}
      >
        <Search aria-hidden className="size-4 shrink-0" />
        <span className="sr-only text-muted lg:not-sr-only">{t.trigger}</span>
        <kbd aria-hidden className="ml-auto hidden rounded-md border border-border px-1.5 font-sans text-xs text-muted lg:inline">
          {isMac ? t.hotkeyMac : t.hotkeyOther}
        </kbd>
      </DialogTrigger>
      <DialogContent title={t.title}>
        <div data-command-palette>
          <Results onPick={pick} />
        </div>
      </DialogContent>
    </Dialog>
  );
}
