import { useId, type ReactNode } from "react";
import { Link } from "react-router";
import { useStreamerBriefing, type Briefing, type BriefingDeck, type BriefingSide, type BriefingTeam } from "../api/caster";
import type { Stage } from "../api/matches";
import type { FormResult } from "../api/table";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { formatLongMatchDate, formatShortDay } from "../lib/format";
import { Badge, Card, CardBody, CardHeader, CardTitle, Query, Skeleton, Table, TD, TH, TR, type BadgeTone } from "../ui";
import { DecisionHint } from "./DecisionHint";
import { ExternalLink } from "./ExternalLink";
import { FormDots } from "./FormDots";
import { InkPair } from "./InkPair";
import { PlayerLink, TeamLink } from "./NameLink";
import { TeamCrest } from "./TeamCrest";

const t = de.caster;

export function matchWhere(m: { stage: Stage; matchday: string | null; division: number | null }, dach: boolean | undefined) {
  const stage = m.stage === "regular" ? m.matchday : (de.admin.overview.stage[m.stage] ?? m.stage);
  return [stage, m.division !== null ? de.levels(dach).name(m.division) : null].filter(Boolean).join(" · ");
}

export function CasterBriefing({ matchId }: { matchId: number }) {
  const query = useStreamerBriefing(matchId);
  return (
    <Query query={query} loading={<Skeleton className="h-96" />}>
      {(briefing) => <BriefingView briefing={briefing} />}
    </Query>
  );
}

export function BriefingView({ briefing }: { briefing: Briefing }) {
  const team = (side: BriefingSide) => briefing.teams.find((x) => x.side === side);
  const a = team("a");
  const b = team("b");
  return (
    <div className="flex flex-col gap-6">
      <MatchHeader briefing={briefing} a={a} b={b} />
      <div className="grid items-start gap-6 lg:grid-cols-2">
        {a && <TeamPanel team={a} />}
        {b && <TeamPanel team={b} />}
      </div>
      <Decks decks={briefing.decks} a={a} b={b} />
      <div className="grid items-start gap-6 lg:grid-cols-2">
        <HeadToHead briefing={briefing} a={a} b={b} />
        <Stream briefing={briefing} />
      </div>
    </div>
  );
}

function MatchHeader({ briefing, a, b }: { briefing: Briefing; a?: BriefingTeam; b?: BriefingTeam }) {
  const m = briefing.match;
  const date = m.scheduledAt ? formatLongMatchDate(m.scheduledAt) : null;
  const side = (tm?: BriefingTeam) =>
    tm && (
      <TeamLink slug={tm.slug} className="flex min-w-0 flex-col items-center gap-2 text-center">
        <TeamCrest slug={tm.slug} name={tm.name} className="size-14 sm:size-20" />
        <span className="max-w-full font-display text-lg leading-tight break-words hyphens-auto sm:text-2xl">{tm.name}</span>
      </TeamLink>
    );
  return (
    <section aria-label={t.title} className="frame hero-glow bg-surface px-4 py-6 sm:px-8">
      <p className="mb-4 text-center label-caps text-accent">{matchWhere(m, m.dach2027)}</p>
      <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-3 sm:gap-8">
        {side(a)}
        <span aria-hidden className="font-display text-2xl text-muted">–</span>
        {side(b)}
      </div>
      <div className="mt-5 flex flex-col items-center gap-2 text-center text-sm">
        <p className="text-muted tabular-nums">{date ?? de.streams.noDate}</p>
        <p>
          <span className="text-muted">{t.phase}: </span>
          <span className="font-medium">{m.phase ? de.streams.phases[m.phase] : t.noPhase}</span>
        </p>
        <div className="mt-1 flex flex-wrap justify-center gap-2">
          {m.streamUrl && <ExternalLink href={m.streamUrl} label={t.toStream} />}
          <Link to={`/match/${m.id}`} className="inline-flex min-h-9 items-center text-sm font-medium">
            {t.toMatch}
          </Link>
        </div>
      </div>
    </section>
  );
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <dt className="label-caps text-muted">{label}</dt>
      <dd className="font-display text-xl font-semibold tabular-nums">{children}</dd>
    </div>
  );
}

const rosterRoles: Record<string, string> = de.roles;

const resultTones = { W: "win", D: "draw", L: "loss" } as const satisfies Record<FormResult, BadgeTone>;
const resultTone = (r: FormResult | null): BadgeTone => (r ? resultTones[r] : "neutral");

function TeamPanel({ team }: { team: BriefingTeam }) {
  const titleId = useId();
  return (
    <Card role="region" aria-labelledby={titleId}>
      <CardHeader className="items-center justify-start">
        <TeamCrest slug={team.slug} name={team.name} className="size-10" />
        <CardTitle id={titleId} className="min-w-0 break-words">
          {team.name}
        </CardTitle>
      </CardHeader>
      <CardBody className="flex flex-col gap-6">
        <dl className="flex flex-wrap gap-x-8 gap-y-3">
          <Fact label={t.rank}>{team.rank !== null ? t.rankValue(team.rank) : "–"}</Fact>
          <Fact label={t.points}>{team.points ?? "–"}</Fact>
          <div className="flex flex-col gap-1">
            <dt className="label-caps text-muted">{t.form}</dt>
            <dd>{team.form.length ? <FormDots form={team.form} /> : "–"}</dd>
          </div>
        </dl>
        <div>
          <h3 className="mb-2 text-lg">{t.roster}</h3>
          {team.roster.length === 0 ? (
            <p className="text-sm text-muted">{t.noRoster}</p>
          ) : (
            <Table>
              <thead>
                <tr>
                  <TH align="left">{t.player}</TH>
                  <TH align="left" className="max-sm:hidden">
                    {t.role}
                  </TH>
                  <TH>{t.elo}</TH>
                  <TH>{t.record}</TH>
                </tr>
              </thead>
              <tbody>
                {team.roster.map((p) => (
                  <TR key={p.slug}>
                    <TD align="left" wrap>
                      <PlayerLink slug={p.slug}>{p.name}</PlayerLink>
                    </TD>
                    <TD align="left" className="text-muted max-sm:hidden">
                      {p.role ? (rosterRoles[p.role] ?? p.role) : ""}
                    </TD>
                    <TD>{p.elo ?? "–"}</TD>
                    <TD>{t.recordValue(p.games, p.wins)}</TD>
                  </TR>
                ))}
              </tbody>
            </Table>
          )}
        </div>
        <div>
          <h3 className="mb-2 text-lg">{t.inks}</h3>
          {team.inks.length === 0 ? (
            <p className="text-sm text-muted">{t.noInks}</p>
          ) : (
            <ul className="flex flex-col gap-2">
              {team.inks.map((ink) => (
                <li key={ink.combo} className="flex items-center justify-between gap-3">
                  <InkPair combo={ink.combo} className="text-sm text-text" />
                  <span className="shrink-0 text-sm text-muted tabular-nums">{t.inkGames(ink.games)}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
        <div>
          <h3 className="mb-2 text-lg">{t.lastMatches}</h3>
          {team.lastMatches.length === 0 ? (
            <p className="text-sm text-muted">{t.noLastMatches}</p>
          ) : (
            <ul className="divide-y divide-divider">
              {team.lastMatches.map((m) => (
                <li key={m.matchId} className="flex items-center gap-3 py-2 text-sm">
                  <span className="w-24 shrink-0 text-muted tabular-nums">{m.date ? formatShortDay(m.date) : de.streams.noDate}</span>
                  <Link to={`/match/${m.matchId}`} className="min-w-0 flex-1 break-words">
                    {t.versus(m.opponent.name)}
                  </Link>
                  <DecisionHint by={m.decidedBy} />
                  <Badge tone={resultTone(m.result)} className="tabular-nums">
                    {m.scoreFor}:{m.scoreAgainst}
                  </Badge>
                </li>
              ))}
            </ul>
          )}
        </div>
      </CardBody>
    </Card>
  );
}

function DeckCell({ deck, team, align }: { deck?: BriefingDeck; team?: BriefingTeam; align: "left" | "right" }) {
  const right = align === "right";
  const hidden = !deck || (!deck.player && !deck.inks);
  return (
    <div className={cn("flex min-w-0 flex-col gap-1", right ? "items-end text-right" : "items-start")}>
      <span className="text-xs text-muted">{team?.name}</span>
      {hidden ? (
        <span className="text-sm text-muted italic">{t.hidden}</span>
      ) : (
        <>
          <span className="max-w-full font-medium break-words">
            {deck.player ? <PlayerLink slug={deck.player.slug}>{deck.player.name}</PlayerLink> : <span className="text-muted italic">{t.noPlayer}</span>}
          </span>
          {deck.inks ? <InkPair combo={inkCombo(deck.inks)} reverse={right} /> : <span className="text-xs text-muted italic">{t.hidden}</span>}
          {deck.deckUrl && (
            <Link to={deck.deckUrl} className="text-sm">
              {t.deck}
              <span className="sr-only"> {t.deckOf(deck.player?.name ?? team?.name ?? "")}</span>
            </Link>
          )}
        </>
      )}
    </div>
  );
}

const inkCombo = (inks: string[]) => inks.map((ink) => ink.toLowerCase()).join("_");

function UnseatedDecks({ decks, team }: { decks: BriefingDeck[]; team?: BriefingTeam }) {
  return (
    <div role="group" aria-label={t.decksOf(team?.name ?? "")} className="rounded-xl border border-border bg-surface-2 p-3">
      <p className="mb-2 text-sm font-medium break-words">{team?.name}</p>
      {decks.length === 0 ? (
        <p className="text-sm text-muted italic">{t.hidden}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {decks.map((d, i) => (
            <li key={i}>{d.inks ? <InkPair combo={inkCombo(d.inks)} /> : <span className="text-sm text-muted italic">{t.hidden}</span>}</li>
          ))}
        </ul>
      )}
    </div>
  );
}

function Decks({ decks, a, b }: { decks: BriefingDeck[]; a?: BriefingTeam; b?: BriefingTeam }) {
  const seated = decks.filter((d): d is BriefingDeck & { table: number } => d.table !== null);
  const unseated = decks.filter((d) => d.table === null);
  const tables = [...new Set(seated.map((d) => d.table))].sort((x, y) => x - y);
  const revealed = decks.some((d) => d.player || d.inks);
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.decks}</CardTitle>
      </CardHeader>
      <CardBody className="flex flex-col gap-3">
        {!revealed && <p className="text-sm text-muted">{t.hiddenHint}</p>}
        {tables.length > 0 && (
          <ul className="grid gap-3 md:grid-cols-3">
            {tables.map((no) => (
              <li key={no}>
                <div role="group" aria-label={t.table(no)} className="h-full rounded-xl border border-border bg-surface-2 p-3">
                  <p className="mb-2 label-caps text-muted">{t.table(no)}</p>
                  <div className="grid grid-cols-2 gap-3">
                    <DeckCell deck={seated.find((d) => d.table === no && d.side === "a")} team={a} align="left" />
                    <DeckCell deck={seated.find((d) => d.table === no && d.side === "b")} team={b} align="right" />
                  </div>
                </div>
              </li>
            ))}
          </ul>
        )}
        {tables.length === 0 && unseated.length > 0 && (
          <>
            <p className="text-sm text-muted">{t.unseatedHint}</p>
            <div className="grid gap-3 sm:grid-cols-2">
              <UnseatedDecks decks={unseated.filter((d) => d.side === "a")} team={a} />
              <UnseatedDecks decks={unseated.filter((d) => d.side === "b")} team={b} />
            </div>
          </>
        )}
        {tables.length === 0 && unseated.length === 0 && <p className="text-sm text-muted italic">{t.hidden}</p>}
      </CardBody>
    </Card>
  );
}

function HeadToHead({ briefing, a, b }: { briefing: Briefing; a?: BriefingTeam; b?: BriefingTeam }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.headToHead}</CardTitle>
      </CardHeader>
      <CardBody>
        {briefing.headToHead.length === 0 ? (
          <p className="text-sm text-muted">{t.noHeadToHead}</p>
        ) : (
          <ul className="divide-y divide-divider">
            {briefing.headToHead.map((m) => (
              <li key={m.matchId} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2 text-sm">
                <span className="w-24 shrink-0 text-muted tabular-nums">{m.date ? formatShortDay(m.date) : de.streams.noDate}</span>
                <span className="text-muted">{m.season}</span>
                <Link to={`/match/${m.matchId}`} className="ml-auto flex items-center gap-2 font-medium">
                  <span className="sr-only">{a?.name}</span>
                  <Badge tone={resultTone(m.result)} className="tabular-nums">
                    {m.scoreA}:{m.scoreB}
                  </Badge>
                  <span className="sr-only">{b?.name}</span>
                  <DecisionHint by={m.decidedBy} />
                </Link>
              </li>
            ))}
          </ul>
        )}
      </CardBody>
    </Card>
  );
}

function Stream({ briefing }: { briefing: Briefing }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.stream}</CardTitle>
      </CardHeader>
      <CardBody>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2 text-sm">
          <dt className="text-muted">{t.streamer}</dt>
          <dd className="font-medium break-words">{briefing.streamer?.name ?? t.noStreamer}</dd>
          {briefing.coStreamer && (
            <>
              <dt className="text-muted">{t.coStreamer}</dt>
              <dd className="font-medium break-words">{briefing.coStreamer}</dd>
            </>
          )}
        </dl>
      </CardBody>
    </Card>
  );
}
