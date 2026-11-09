import { useState } from "react";
import { useSetChampsEvents, type SetChampsEvent } from "../../api/setChamps";
import { de } from "../../i18n/de";
import { fold } from "../../lib/fold";
import { useTitle } from "../../lib/useTitle";
import { EmptyState, Query, SearchField, Skeleton } from "../../ui";
import { EventCard, SetChampsNav, SetPicker, useSetParam } from "./parts";

const t = de.setChamps;

function matches(e: SetChampsEvent, q: string) {
  const hay = [e.name, e.storeName, e.city, e.region, ...e.top8.flatMap((p) => [p.playerName, p.gamertag])].filter(Boolean).join(" ");
  return fold(hay).includes(q);
}

// Results is /set-champs/ergebnisse: every event with its top 8, by set and search.
export default function Results() {
  useTitle(t.resultsTitle);
  const query = useSetChampsEvents();
  const [set, setSet] = useSetParam();
  const [search, setSearch] = useState("");
  return (
    <div className="flex flex-col gap-8">
      <header className="flex flex-col gap-4">
        <h1 className="text-4xl">{t.resultsTitle}</h1>
        <p className="max-w-prose text-muted">{t.resultsIntro}</p>
        <SetChampsNav />
      </header>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => {
          const q = fold(search.trim());
          const shown = data.events.filter((e) => e.top8.length > 0 && (set === null || e.setNumber === set) && (!q || matches(e, q)));
          return (
            <>
              <div className="flex flex-wrap items-end gap-3">
                <SetPicker sets={data.sets} value={set} onChange={setSet} />
                <SearchField label={t.searchLabel} placeholder={t.searchPlaceholder} value={search} onValueChange={setSearch} className="w-full sm:w-72" />
              </div>
              {data.events.length === 0 ? (
                <EmptyState title={t.empty} />
              ) : shown.length === 0 ? (
                <EmptyState title={t.noMatches} />
              ) : (
                <div className="grid items-start gap-4 lg:grid-cols-2">
                  {shown.map((e) => (
                    <EventCard key={e.id} event={e} />
                  ))}
                </div>
              )}
            </>
          );
        }}
      </Query>
    </div>
  );
}
