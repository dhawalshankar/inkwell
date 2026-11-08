import { Link, useParams } from "react-router";
import { useTournamentCurrent, useTournamentDecks, useTournamentTeam, type Round, type Standing } from "../api/quali";
import { InkPair } from "../features/InkPair";
import { PlayerAvatar } from "../features/PlayerAvatar";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Badge, Button, Card, CardBody, EmptyState, Query, Skeleton } from "../ui";
import { teamPath } from "./QualiTurnier";

const t = de.quali.team;

// QualiTeam is /quali-turnier/team/:name. Like the original it's addressed by
// the team's name; the roster is then looked up by its slug.
export default function QualiTeam() {
  const { name = "" } = useParams();
  const query = useTournamentCurrent(true);
  const standing = query.data?.standings.find((s) => s.name.toLowerCase() === name.toLowerCase());
  useTitle(standing?.name ?? de.quali.live.title);
  return (
    <Query query={query} loading={<Skeleton className="h-96" />}>
      {(data) =>
        !standing ? (
          <EmptyState title={t.notFound} titleAs="h1">
            <Button asChild variant="secondary">
              <Link to="/quali-turnier">{t.back}</Link>
            </Button>
          </EmptyState>
        ) : (
          <TeamView standing={standing} rounds={data.rounds} published={data.tournament?.decksPublished ?? false} />
        )
      }
    </Query>
  );
}

function TeamView({ standing, rounds, published }: { standing: Standing; rounds: Round[]; published: boolean }) {
  const team = useTournamentTeam(standing.slug);
  return (
    <>
      <header className="mb-6 flex flex-wrap items-center gap-4">
        <TeamCrest slug={standing.slug} name={standing.name} className="size-16 shrink-0" />
        <div className="min-w-0">
          <h1 className="text-4xl break-words sm:text-5xl">{standing.name}</h1>
          <p className="mt-1 text-muted">
            {standing.played > 0 ? `${t.rank(standing.rank)} · ${t.points(standing.matchPoints)}` : t.points(standing.matchPoints)}
          </p>
        </div>
        <Button asChild variant="secondary" className="sm:ml-auto">
          <Link to="/quali-turnier">{t.back}</Link>
        </Button>
      </header>
      <div className="grid gap-6 lg:grid-cols-2">
        <Card aria-label={t.roster} role="region" className="min-w-0">
          <CardBody>
            <h2 className="text-xl">{t.roster}</h2>
            <Query query={team} loading={<Skeleton className="mt-3 h-40" />}>
              {(data) =>
                data.players.length === 0 ? (
                  <p className="mt-2 text-sm text-muted">{t.rosterEmpty}</p>
                ) : (
                  <ul className="mt-3 grid gap-3 sm:grid-cols-2">
                    {data.players.map((p) => (
                      <li key={p.slug} className="flex min-w-0 items-center gap-3">
                        <PlayerAvatar slug={p.slug} name={p.name} image={p.photoUrl} className="size-12 shrink-0" />
                        <span className="min-w-0">
                          <span className="block truncate font-medium">{p.name}</span>
                          {p.nickname && <span className="block truncate text-sm text-muted">{p.nickname}</span>}
                        </span>
                      </li>
                    ))}
                  </ul>
                )
              }
            </Query>
          </CardBody>
        </Card>
        <Results standing={standing} rounds={rounds} />
        <Decks slug={standing.slug} published={published} />
      </div>
    </>
  );
}

function Results({ standing, rounds }: { standing: Standing; rounds: Round[] }) {
  const rows = rounds.flatMap((r) =>
    r.pairings
      .filter((p) => p.aParticipantId === standing.id || p.bParticipantId === standing.id)
      .map((p) => {
        const isA = p.aParticipantId === standing.id;
        return { round: r.round, pairing: p, opponent: isA ? p.teamB : p.teamA, own: isA ? p.aGameWins : p.bGameWins, theirs: isA ? p.bGameWins : p.aGameWins };
      }),
  );
  return (
    <Card aria-label={t.results} role="region" className="min-w-0">
      <CardBody>
        <h2 className="text-xl">{t.results}</h2>
        {rows.length === 0 ? (
          <p className="mt-2 text-sm text-muted">{t.noResults}</p>
        ) : (
          <ul className="mt-3 flex flex-col divide-y divide-border">
            {rows.map(({ round, pairing, opponent, own, theirs }) => {
              const done = pairing.resultStatus === "confirmed";
              const tone = !done ? undefined : own > theirs ? "win" : own < theirs ? "loss" : "draw";
              return (
                <li key={pairing.id} className="flex items-center gap-3 py-2.5">
                  <span className="w-16 shrink-0 text-xs text-muted">{t.round(round)}</span>
                  <span className="min-w-0 flex-1 truncate">
                    {opponent === null ? t.byeRound : <Link to={teamPath(opponent)}>{t.vs(opponent)}</Link>}
                  </span>
                  {done && opponent !== null && <span className="tabular-nums">{`${own}:${theirs}`}</span>}
                  {tone && <Badge tone={tone}>{tone === "win" ? t.win : tone === "loss" ? t.loss : t.draw}</Badge>}
                  {pairing.resultStatus !== "confirmed" && <Badge>{de.quali.live[pairing.resultStatus]}</Badge>}
                </li>
              );
            })}
          </ul>
        )}
      </CardBody>
    </Card>
  );
}

function Decks({ slug, published }: { slug: string; published: boolean }) {
  const decks = useTournamentDecks();
  const own = decks.data?.teams.find((x) => x.slug === slug)?.decks ?? [];
  if (own.length === 0 && !published) return null;
  return (
    <Card aria-label={t.decks} role="region" className="min-w-0">
      <CardBody>
        <h2 className="text-xl">{t.decks}</h2>
        {!published && <p className="mt-1 text-sm text-muted">{t.decksLater}</p>}
        <ul className="mt-3 flex flex-col divide-y divide-border">
          {own.map((d) => (
            <li key={d.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2.5">
              <span className="font-medium">{d.playerName}</span>
              {d.deckName && <span className="text-sm text-muted">{d.deckName}</span>}
              <InkPair combo={d.ink} />
            </li>
          ))}
        </ul>
        {published && own.length > 0 && (
          <Link to="/quali-turnier/decklisten" className="mt-3 inline-block text-sm">
            {de.quali.live.decks}
          </Link>
        )}
      </CardBody>
    </Card>
  );
}
