import { Link } from "react-router";
import { registrationOpen, useTournamentCurrent, type Standing, type Tournament } from "../api/quali";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { formatLongMatchDate } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Badge, Button, Card, CardBody, EmptyState, Query, Skeleton } from "../ui";

const t = de.quali.info;
const status = de.quali.status;

// Qualifikation is /qualifikation: when the qualifier is, how it's played and
// who has a place in it.
export default function Qualifikation() {
  useTitle(t.title);
  const query = useTournamentCurrent();
  return (
    <>
      <header className="mb-6">
        <h1 className="text-4xl sm:text-5xl">{t.title}</h1>
        {query.data && (
          <p className="mt-2 max-w-prose text-muted">{query.data.tournament?.format === "dach2027" ? t.introDach : t.intro}</p>
        )}
      </header>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          data.tournament ? (
            <Info tournament={data.tournament} standings={data.standings} />
          ) : (
            <EmptyState title={t.none}>
              <p>{t.noneHint}</p>
              <Button asChild variant="secondary">
                <Link to="/mitmachen">{t.contact}</Link>
              </Button>
            </EmptyState>
          )
        }
      </Query>
    </>
  );
}

function Info({ tournament, standings }: { tournament: Tournament; standings: Standing[] }) {
  const open = tournament.status === "setup" && registrationOpen(tournament);
  const dach = tournament.format === "dach2027";
  // The council has adopted no format for the qualifier (docs/season-4.md).
  const pending = dach && tournament.status === "setup";
  const facts: [string, string][] = [
    [t.startsAt, tournament.startsAt ? (formatLongMatchDate(tournament.startsAt) ?? t.tbd) : t.tbd],
    [t.registrationUntil, tournament.registrationUntil ? (formatLongMatchDate(tournament.registrationUntil) ?? t.tbd) : t.tbd],
    [t.format, pending ? t.formatPending : t.formatValue(tournament.roundsTotal)],
    ...(pending ? [] : [[t.roundLength, t.minutes(tournament.roundMinutes)] as [string, string]]),
    [t.season, dach ? t.seasonValueDach : tournament.seasonName ? t.seasonValue(tournament.seasonName) : t.tbd],
  ];
  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
      <div className="flex min-w-0 flex-col gap-6">
        <Card>
          <CardBody className="flex flex-col gap-4">
            <div className="flex flex-wrap items-center gap-3">
              <h2 className="text-2xl">{tournament.name}</h2>
              <Badge tone={tournament.status === "running" ? "accent" : undefined}>{status[tournament.status]}</Badge>
            </div>
            <dl className="grid gap-x-6 gap-y-3 sm:grid-cols-2">
              {facts.map(([label, value]) => (
                <div key={label}>
                  <dt className="text-xs text-muted">{label}</dt>
                  <dd className="font-medium">{value}</dd>
                </div>
              ))}
            </dl>
            {!dach && <p className="text-sm text-muted">{t.formatHint}</p>}
            {tournament.info && <p className="text-sm whitespace-pre-line">{tournament.info}</p>}
            {tournament.status !== "setup" && (
              <div>
                <Button asChild variant="secondary">
                  <Link to="/quali-turnier">{t.toLive}</Link>
                </Button>
              </div>
            )}
          </CardBody>
        </Card>
        <Card>
          <CardBody>
            <h2 className="text-xl">{t.howTitle}</h2>
            <ol className="mt-3 list-decimal space-y-2 pl-5 text-sm">
              {t.how.map((step, i) => (
                <li key={step}>{pending && i === 2 ? t.howPending : step}</li>
              ))}
            </ol>
          </CardBody>
        </Card>
      </div>
      <div className="flex min-w-0 flex-col gap-6">
        {tournament.status === "setup" && (
          <Card>
            <CardBody className="flex flex-col items-start gap-3">
              <h2 className="text-xl">{t.registerTitle}</h2>
              <p className="text-sm">
                {!open ? t.registerClosed : tournament.registrationUntil ? t.registerOpenUntil(formatLongMatchDate(tournament.registrationUntil) ?? "") : t.registerOpen}
              </p>
              {open && (
                <Button asChild>
                  <Link to="/qualifikation/anmelden">{t.register}</Link>
                </Button>
              )}
            </CardBody>
          </Card>
        )}
        <Card>
          <CardBody>
            <h2 className="text-xl">{t.teamsTitle}</h2>
            {standings.length === 0 ? (
              <p className="mt-2 text-sm text-muted">{t.teamsEmpty}</p>
            ) : (
              <ul className="mt-3 flex flex-col gap-2">
                {[...standings]
                  .sort((a, b) => a.seed - b.seed)
                  .map((s) => (
                    <li key={s.id} className="flex min-w-0 items-center gap-3">
                      <TeamCrest slug={s.slug} name={s.name} className="size-8 shrink-0" />
                      <Link to={`/quali-turnier/team/${encodeURIComponent(s.name)}`} className="truncate font-medium">
                        {s.name}
                      </Link>
                    </li>
                  ))}
              </ul>
            )}
          </CardBody>
        </Card>
      </div>
    </div>
  );
}
