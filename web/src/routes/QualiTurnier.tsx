import { useState } from "react";
import { Link } from "react-router";
import { percent, useTournamentCurrent, type Pairing, type Round, type Standing, type TournamentCurrent } from "../api/quali";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { clock, useNow } from "../lib/countdown";
import { useTitle } from "../lib/useTitle";
import { Badge, Button, Card, CardBody, EmptyState, Query, Select, Skeleton, Table, TD, TH, TR } from "../ui";

const t = de.quali.live;

export const teamPath = (name: string) => `/quali-turnier/team/${encodeURIComponent(name)}`;

// QualiTurnier is /quali-turnier: the qualifier live, polled like the
// original, with the running round's timer.
export default function QualiTurnier() {
  useTitle(t.title);
  const query = useTournamentCurrent(true);
  return (
    <Query query={query} loading={<Skeleton className="h-96" />}>
      {(data) =>
        data.tournament ? (
          <Live data={data} />
        ) : (
          <>
            <h1 className="mb-6 text-4xl sm:text-5xl">{t.title}</h1>
            <EmptyState title={t.none} />
          </>
        )
      }
    </Query>
  );
}

function Live({ data }: { data: TournamentCurrent }) {
  const tournament = data.tournament!;
  const pending = tournament.format === "dach2027" && tournament.status === "setup";
  return (
    <>
      <header className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div className="min-w-0">
          <p className="label-caps text-accent">{t.title}</p>
          <h1 className="mt-1 text-4xl sm:text-5xl">{tournament.name}</h1>
          <p className="mt-2 text-muted">{pending ? t.summaryPending : t.summary(tournament.currentRound, tournament.roundsTotal)}</p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          {tournament.status === "running" && <Countdown endsAt={tournament.timerEndsAt} />}
          <Button asChild variant="secondary">
            <Link to="/quali-turnier/decklisten">{t.decks}</Link>
          </Button>
        </div>
      </header>
      <div className="grid gap-6 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <Standings rows={data.standings} pending={pending} />
        <Rounds rounds={data.rounds} />
      </div>
    </>
  );
}

function Countdown({ endsAt }: { endsAt: number | null }) {
  const now = useNow(endsAt !== null);
  if (endsAt === null) return <p className="text-sm text-muted">{t.timerOff}</p>;
  const left = endsAt - now;
  return (
    <div className="flex flex-col items-end">
      <span className="text-xs text-muted">{t.timerLabel}</span>
      <span role="timer" aria-live="off" className={left > 0 ? "font-mono text-3xl tabular-nums" : "font-mono text-3xl text-danger tabular-nums"}>
        {left > 0 ? clock(left) : t.timerOver}
      </span>
    </div>
  );
}

function Standings({ rows, pending }: { rows: Standing[]; pending: boolean }) {
  return (
    <Card aria-label={t.standingsTitle} role="region" className="min-w-0">
      <h2 className="px-5 pt-5 text-2xl sm:px-6">{t.standingsTitle}</h2>
      {rows.length === 0 ? (
        <p className="px-5 py-4 text-sm text-muted sm:px-6">{t.standingsEmpty}</p>
      ) : (
        <div className="px-1 pt-2 sm:px-3">
          <Table>
            <thead>
              <tr>
                <TH>{t.rankCol}</TH>
                <TH align="left">{t.teamCol}</TH>
                <TH>{t.pointsCol}</TH>
                <TH>{t.recordCol}</TH>
                <TH className="max-sm:hidden" title={t.omwTitle}>
                  {t.omwCol}
                </TH>
                <TH className="max-sm:hidden" title={t.gwTitle}>
                  {t.gwCol}
                </TH>
                <TH className="max-sm:hidden" title={t.ogwTitle}>
                  {t.ogwCol}
                </TH>
              </tr>
            </thead>
            <tbody>
              {rows.map((s) => (
                <TR key={s.id}>
                  <TD>{s.rank}</TD>
                  <TD align="left" wrap>
                    <div className="flex min-w-0 items-center gap-2">
                      <TeamCrest slug={s.slug} name={s.name} className="size-7 shrink-0 max-sm:hidden" />
                      <Link to={teamPath(s.name)} className="font-medium">
                        {s.name}
                      </Link>
                      {s.dropped && <span className="text-xs text-muted">{t.dropped}</span>}
                    </div>
                  </TD>
                  <TD className="font-semibold">{s.matchPoints}</TD>
                  <TD>{t.record(s.wins, s.draws, s.losses)}</TD>
                  <TD className="max-sm:hidden">{percent(s.omw)}</TD>
                  <TD className="max-sm:hidden">{percent(s.gw)}</TD>
                  <TD className="max-sm:hidden">{percent(s.ogw)}</TD>
                </TR>
              ))}
            </tbody>
          </Table>
        </div>
      )}
      <p className="px-5 pt-2 pb-5 text-xs text-muted sm:px-6">{pending ? de.quali.info.howPending : t.tiebreakHint}</p>
    </Card>
  );
}

function Rounds({ rounds }: { rounds: Round[] }) {
  const [picked, setPicked] = useState<number | null>(null);
  const round = rounds.find((r) => r.round === picked) ?? rounds.at(-1);
  return (
    <Card aria-label={t.roundsTitle} role="region" className="min-w-0">
      <CardBody className="flex flex-col gap-4">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <h2 className="text-2xl">{t.roundsTitle}</h2>
          {rounds.length > 1 && round && (
            <Select
              label={t.roundPicker}
              value={String(round.round)}
              onValueChange={(v) => setPicked(Number(v))}
              options={rounds.map((r) => ({ value: String(r.round), label: t.roundOption(r.round) }))}
            />
          )}
        </div>
        {!round ? (
          <p className="text-sm text-muted">{t.noRounds}</p>
        ) : (
          <>
            <p className="text-sm text-muted">
              {t.roundOption(round.round)}
              {round.status === "complete" && ` · ${t.roundDone}`}
            </p>
            <ul className="flex flex-col divide-y divide-border">
              {round.pairings.map((p) => (
                <PairingRow key={p.id} pairing={p} />
              ))}
            </ul>
          </>
        )}
      </CardBody>
    </Card>
  );
}

function PairingRow({ pairing: p }: { pairing: Pairing }) {
  const confirmed = p.resultStatus === "confirmed";
  return (
    <li className="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:gap-3">
      <span className="w-16 shrink-0 text-xs text-muted">{p.table !== null ? t.table(p.table) : t.bye}</span>
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1">
        <Link to={teamPath(p.teamA)} className={p.outcome === "a" ? "font-semibold" : undefined}>
          {p.teamA}
        </Link>
        {p.teamB !== null && (
          <>
            <span className="text-xs text-muted">{t.versus}</span>
            <Link to={teamPath(p.teamB)} className={p.outcome === "b" ? "font-semibold" : undefined}>
              {p.teamB}
            </Link>
          </>
        )}
      </div>
      <span className="flex shrink-0 items-center gap-2">
        {confirmed && p.teamB !== null && <span className="font-semibold tabular-nums">{`${p.aGameWins}:${p.bGameWins}`}</span>}
        {confirmed && p.intentionalDraw && (
          <Badge tone="draw" title={t.intentionalDrawTitle}>
            {t.intentionalDraw}
          </Badge>
        )}
        {p.resultStatus !== "confirmed" && <Badge tone={p.resultStatus === "conflict" ? "warning" : undefined}>{t[p.resultStatus]}</Badge>}
      </span>
    </li>
  );
}
