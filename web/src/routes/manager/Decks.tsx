import { Link } from "react-router";
import { useManagerDeckMatches, type DeckMatchStatus, type ManagerDeckMatches } from "../../api/managerDecks";
import { TeamCrest } from "../../features/TeamCrest";
import { de } from "../../i18n/de";
import { formatDateTime, formatMatchDate } from "../../lib/format";
import { Badge, Query, Skeleton } from "../../ui";
import { useManagerContext } from "./context";
import { DeckPanel, editableTone, stageText } from "./deckParts";

const t = de.manager.decks;

export default function Decks() {
  const { slug, search, base = "/manager" } = useManagerContext();
  const query = useManagerDeckMatches(slug);
  return (
    <Query query={query} loading={<Skeleton className="h-64" />}>
      {(data) => (
        <div className="flex flex-col gap-6">
          <p className="max-w-prose text-sm text-muted">{data.slots === 4 ? t.introDach : t.intro}</p>
          <MatchLists data={data} search={search} base={base} />
        </div>
      )}
    </Query>
  );
}

function MatchLists({ data, search, base }: { data: ManagerDeckMatches; search: string; base: string }) {
  if (!data.season) return <p className="text-sm text-muted">{t.noSeason}</p>;
  if (data.matches.length === 0) return <p className="text-sm text-muted">{t.noMatches}</p>;
  const upcoming = data.matches.filter((m) => !m.hasResult);
  const played = data.matches.filter((m) => m.hasResult).reverse();
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-6 xl:grid-cols-2 xl:items-start">
      {upcoming.length > 0 && <MatchList title={t.upcoming} matches={upcoming} search={search} base={base} aside={data.season.name} />}
      {played.length > 0 && <MatchList title={t.played} matches={played} search={search} base={base} />}
    </div>
  );
}

function MatchList({
  title,
  matches,
  search,
  base,
  aside,
}: {
  title: string;
  matches: DeckMatchStatus[];
  search: string;
  base: string;
  aside?: string;
}) {
  return (
    <DeckPanel title={title} aside={aside && <span className="text-sm text-muted">{aside}</span>}>
      <ul className="flex flex-col gap-2">
        {matches.map((m) => {
          const date = m.scheduledAt ? formatMatchDate(m.scheduledAt) : t.noDate;
          const deadline = m.deadline && m.editable !== "none" ? t.deadline(formatDateTime(m.deadline) ?? "") : null;
          return (
            <li key={m.id}>
              <Link
                to={`${base}/decks/${m.id}${search}`}
                className="flex items-center gap-3 rounded-xl border border-border bg-surface px-3 py-2.5 text-sm text-text no-underline transition-colors duration-150 hover:bg-surface-2"
              >
                <TeamCrest slug={m.opponent.slug} name={m.opponent.name} className="size-8" />
                <div className="min-w-0 flex-1">
                  <p className="font-medium break-words">{t.against(m.opponent.name)}</p>
                  <p className="text-xs text-muted tabular-nums">{[stageText(m), date].filter(Boolean).join(" · ")}</p>
                  {deadline && <p className="text-xs text-muted tabular-nums">{deadline}</p>}
                </div>
                <div className="flex shrink-0 flex-col items-end gap-1">
                  <Badge tone={m.submitted >= m.slots ? "success" : "neutral"} className="tabular-nums">
                    {t.submitted(m.submitted, m.slots)}
                  </Badge>
                  <Badge tone={editableTone[m.editable]}>{t.editable[m.editable]}</Badge>
                </div>
              </Link>
            </li>
          );
        })}
      </ul>
    </DeckPanel>
  );
}
