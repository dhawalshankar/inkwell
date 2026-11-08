import { useState } from "react";
import { useSetChampsRanking } from "../../api/setChamps";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { fold } from "../../lib/fold";
import { useTitle } from "../../lib/useTitle";
import { EmptyState, Query, SearchField, Skeleton, Table, TD, TH, TR } from "../../ui";
import { PlayerName, SetChampsNav, SetPicker, useSetParam } from "./parts";

const t = de.setChamps;

// Ranking is /set-champs/rangliste: points per top-8 place, for one set or all.
export default function Ranking() {
  useTitle(t.rankingTitle);
  const [set, setSet] = useSetParam();
  const query = useSetChampsRanking(set);
  const [search, setSearch] = useState("");
  return (
    <div className="flex flex-col gap-8">
      <header className="flex flex-col gap-4">
        <h1 className="text-4xl">{t.rankingTitle}</h1>
        <p className="max-w-prose text-muted">{t.rankingIntro}</p>
        <SetChampsNav />
      </header>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => {
          const q = fold(search.trim());
          const shown = data.players.filter((p) => !q || fold(`${p.name} ${p.gamertag ?? ""}`).includes(q));
          return (
            <>
              <div className="flex flex-wrap items-end gap-3">
                <SetPicker sets={data.sets} value={set} onChange={setSet} />
                <SearchField label={t.searchLabel} value={search} onValueChange={setSearch} className="w-full sm:w-72" />
              </div>
              <p className="text-sm text-muted tabular-nums">
                {t.pointsLegend(data.points)} · {t.events(data.eventsInFilter)}
              </p>
              {shown.length === 0 ? (
                <EmptyState title={t.noRanking} />
              ) : (
                <div className="frame bg-surface p-2">
                  <Table>
                    <thead>
                      <TR>
                        <TH align="left">{t.rankCol}</TH>
                        <TH align="left">{t.playerCol}</TH>
                        <TH>{t.pointsCol}</TH>
                        <TH>{t.winsCol}</TH>
                        <TH className="max-sm:hidden">{t.top8Col}</TH>
                        <TH className="max-sm:hidden">{t.bestCol}</TH>
                      </TR>
                    </thead>
                    <tbody>
                      {shown.map((p) => (
                        <TR key={p.key}>
                          <TD align="left" className={cn("font-display tabular-nums", p.rank <= 3 && "text-accent")}>
                            {p.rank}.
                          </TD>
                          <TD align="left" wrap>
                            <PlayerName p={{ playerName: p.name, gamertag: p.gamertag }} />
                          </TD>
                          <TD className="font-semibold">{p.points}</TD>
                          <TD>{p.wins}</TD>
                          <TD className="max-sm:hidden">{p.top8}</TD>
                          <TD className="max-sm:hidden">{p.bestPlace}.</TD>
                        </TR>
                      ))}
                    </tbody>
                  </Table>
                </div>
              )}
            </>
          );
        }}
      </Query>
    </div>
  );
}
