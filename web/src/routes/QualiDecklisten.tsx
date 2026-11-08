import { Link } from "react-router";
import { useTournamentDecks, type TournamentDeck } from "../api/quali";
import { InkPair } from "../features/InkPair";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Button, Card, CardBody, EmptyState, Query, Skeleton } from "../ui";
import { teamPath } from "./QualiTurnier";

const t = de.quali.decks;

// QualiDecklisten is /quali-turnier/decklisten. Until the qualifier is over,
// the API only hands out each deck's inks.
export default function QualiDecklisten() {
  useTitle(t.title);
  const query = useTournamentDecks();
  return (
    <>
      <header className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div className="min-w-0">
          <h1 className="text-4xl sm:text-5xl">{t.title}</h1>
          <p className="mt-2 max-w-prose text-muted">{query.data?.tournament?.name ?? t.intro}</p>
        </div>
        <Button asChild variant="secondary">
          <Link to="/quali-turnier">{t.back}</Link>
        </Button>
      </header>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <div className="flex flex-col gap-6">
            {!data.closed && <p className="rounded-xl border border-border bg-surface-2 p-4 text-sm">{t.closedHint}</p>}
            {data.teams.length === 0 ? (
              <EmptyState title={t.none} />
            ) : (
              <div className="grid gap-6 lg:grid-cols-2">
                {data.teams.map((team) => (
                  <Card key={team.slug} aria-label={team.teamName} role="region" className="min-w-0">
                    <CardBody className="flex flex-col gap-3">
                      <div className="flex min-w-0 items-center gap-3">
                        <TeamCrest slug={team.slug} name={team.teamName} className="size-9 shrink-0" />
                        <h2 className="min-w-0 truncate text-xl">
                          <Link to={teamPath(team.teamName)}>{team.teamName}</Link>
                        </h2>
                        <span className="ml-auto shrink-0 text-xs text-muted">{t.count(team.decks.length)}</span>
                      </div>
                      <ul className="flex flex-col divide-y divide-border">
                        {team.decks.map((d) => (
                          <DeckRow key={d.id} deck={d} />
                        ))}
                      </ul>
                    </CardBody>
                  </Card>
                ))}
              </div>
            )}
          </div>
        )}
      </Query>
    </>
  );
}

function DeckRow({ deck }: { deck: TournamentDeck }) {
  const head = (
    <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
      <span className="font-medium">{deck.playerName}</span>
      {deck.deckName && <span className="text-sm text-muted">{deck.deckName}</span>}
      <InkPair combo={deck.ink} />
      {deck.cardCount !== null && <span className="text-xs text-muted tabular-nums">{t.cards(deck.cardCount)}</span>}
    </span>
  );
  if (deck.cards.length === 0) return <li className="py-2.5">{head}</li>;
  return (
    <li className="py-2.5">
      <details>
        <summary className="cursor-pointer">
          {head}
        </summary>
        <ul className="mt-2 columns-1 gap-6 text-sm sm:columns-2">
          {deck.cards.map((c) => (
            <li key={c.fullName} className="flex gap-2 break-inside-avoid">
              <span className="w-5 shrink-0 text-right text-muted tabular-nums">{c.count}</span>
              <span className="min-w-0">{c.fullName}</span>
            </li>
          ))}
        </ul>
      </details>
    </li>
  );
}
