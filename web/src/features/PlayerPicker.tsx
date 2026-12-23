import { useMemo } from "react";
import { minCandidateQuery, type RosterCandidate } from "../api/managerRoster";
import { de } from "../i18n/de";
import { Combobox, useToast } from "../ui";

const t = de.manager.roster;

type Props = {
  text: string;
  onTextChange: (text: string) => void;
  search: { data?: RosterCandidate[]; isError: boolean; isFetching: boolean };
  add: (id: number) => Promise<unknown>;
  disabled?: boolean;
};

// PlayerPicker searches the players the site knows and puts the chosen one on
// a roster.
export function PlayerPicker({ text, onTextChange, search, add, disabled }: Props) {
  const toast = useToast();
  const candidates = search.data;
  const short = text.trim().length < minCandidateQuery;
  const options = useMemo(
    () =>
      short
        ? []
        : (candidates ?? []).map((c) => ({
            value: String(c.id),
            label: c.name,
            hint: c.lastTeam ? t.lastTeam(c.lastTeam.name) : undefined,
            keywords: [c.nickname ?? "", c.slug],
          })),
    [candidates, short],
  );
  const pick = async (value: string) => {
    const c = candidates?.find((x) => String(x.id) === value);
    if (!c) return;
    try {
      await add(c.id);
      toast({ title: t.added(c.name), tone: "success" });
    } catch (e) {
      toast({ title: t.addFailed(c.name), description: (e as Error).message, tone: "danger" });
    }
  };
  return (
    <Combobox
      label={t.addLabel}
      placeholder={t.addPlaceholder}
      empty={short ? t.addTooShort : search.isFetching ? t.addSearching : search.isError ? t.addSearchFailed : t.addNoMatch}
      options={options}
      onSelect={pick}
      onTextChange={onTextChange}
      disabled={disabled}
      className="sm:w-80"
    />
  );
}
