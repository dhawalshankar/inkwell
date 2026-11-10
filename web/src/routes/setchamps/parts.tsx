import { NavLink, useSearchParams } from "react-router";
import type { SetChampsEvent, SetChampsPlacement } from "../../api/setChamps";
import { ExternalLink } from "../../features/ExternalLink";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { formatDay } from "../../lib/format";
import { Select, Table, TD, TH, TR } from "../../ui";

const t = de.setChamps;

const links = [
  { to: "/set-champs", label: t.nav.overview },
  { to: "/set-champs/ergebnisse", label: t.nav.results },
  { to: "/set-champs/rangliste", label: t.nav.ranking },
];

export function SetChampsNav() {
  return (
    <nav aria-label={t.nav.label} className="flex flex-wrap gap-2">
      {links.map((l) => (
        <NavLink
          key={l.to}
          to={l.to}
          end
          className={({ isActive }) =>
            cn(
              "inline-flex min-h-11 items-center rounded-full border px-4 text-sm font-medium no-underline",
              isActive ? "border-accent bg-surface-2 text-text" : "border-border text-muted hover:text-text",
            )
          }
        >
          {l.label}
        </NavLink>
      ))}
    </nav>
  );
}

// useSetParam is the set in ?set=, null for all sets.
export function useSetParam(): [number | null, (set: number | null) => void] {
  const [params, setParams] = useSearchParams();
  const n = Number(params.get("set"));
  const set = Number.isInteger(n) && n > 0 ? n : null;
  const change = (next: number | null) =>
    setParams(
      (p) => {
        if (next === null) p.delete("set");
        else p.set("set", String(next));
        return p;
      },
      { replace: true },
    );
  return [set, change];
}

export function SetPicker({ sets, value, onChange }: { sets: number[]; value: number | null; onChange: (set: number | null) => void }) {
  return (
    <Select
      label={t.setLabel}
      value={value === null ? "all" : String(value)}
      onValueChange={(v) => onChange(v === "all" ? null : Number(v))}
      options={[{ value: "all", label: t.allSets }, ...sets.map((s) => ({ value: String(s), label: t.set(s) }))]}
      className="w-full sm:w-48"
    />
  );
}

export function PlayerName({ p }: { p: Pick<SetChampsPlacement, "playerName" | "gamertag"> }) {
  return (
    <>
      <span className="font-medium break-words">{p.playerName}</span>
      {p.gamertag && <span className="block text-xs break-words text-muted">{p.gamertag}</span>}
    </>
  );
}

export function eventWhere(e: SetChampsEvent) {
  return t.where(e.storeName, e.city);
}

export function EventCard({ event: e }: { event: SetChampsEvent }) {
  const id = `set-champs-event-${e.id}`;
  return (
    <article aria-labelledby={id} className="frame flex flex-col gap-3 bg-surface p-5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h3 id={id} className="text-xl break-words">
            {e.name}
          </h3>
          <p className="text-sm text-muted tabular-nums">
            {[formatDay(e.eventDate), eventWhere(e), t.set(e.setNumber), e.playerCount !== null ? t.players(e.playerCount) : null]
              .filter(Boolean)
              .join(" · ")}
          </p>
        </div>
        {e.eventUrl && <ExternalLink href={e.eventUrl} label={t.eventLink} />}
      </div>
      {e.top8.length === 0 ? (
        <p className="text-sm text-muted">{t.noTop8}</p>
      ) : (
        <Table>
          <thead>
            <TR>
              <TH align="left">{t.placeCol}</TH>
              <TH align="left">{t.playerCol}</TH>
              <TH className="max-sm:hidden">{t.recordCol}</TH>
            </TR>
          </thead>
          <tbody>
            {e.top8.map((p) => (
              <TR key={p.place}>
                <TD align="left" className={cn("font-display tabular-nums", p.place === 1 && "text-accent")}>
                  {p.place}.
                </TD>
                <TD align="left" wrap>
                  <PlayerName p={p} />
                </TD>
                <TD className="tabular-nums max-sm:hidden">{t.record(p.wins, p.losses, p.draws)}</TD>
              </TR>
            ))}
          </tbody>
        </Table>
      )}
    </article>
  );
}
