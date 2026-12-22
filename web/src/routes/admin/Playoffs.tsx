import { useState, type ReactNode } from "react";
import { Link } from "react-router";
import {
  useAdminPlayoffs,
  useAdvancePlayoffs,
  useApplyOutcome,
  useCreateRelegation,
  useEnterQualifier,
  useDeleteKnockout,
  useScheduleKnockout,
  useSeedPlayoffs,
  type AdminKnockout,
  type AdminPlayoffs,
  type AdminRelegation,
  type PlayoffDivision,
  type PlayoffSeed,
  type RelegationKind,
  type OutcomeTeam,
  type SeasonOutcome,
} from "../../api/adminPlayoffs";
import { fieldError, formError } from "../../api/client";
import { ChampionshipCard, ChampionshipDialog, type ChampionshipStep } from "./PlayoffsChampionship";
import { DecisionHint } from "../../features/DecisionHint";
import { DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { ImportedBadge } from "../../features/admin/Imported";
import { inSeason, SeasonPicker, useSeasonParam } from "../../features/admin/SeasonPicker";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatMatchDate } from "../../lib/format";
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  CardTitle,
  DialogCancel,
  DialogContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  EmptyState,
  Field,
  FormError,
  Query,
  Select,
  Skeleton,
  useToast,
} from "../../ui";

const t = de.admin.playoffs;
const common = de.admin;

type Season = NonNullable<AdminPlayoffs["season"]>;

type Dialogs = { seed: PlayoffDivision; schedule: AdminKnockout; delete: AdminKnockout; apply: Season; championship: ChampionshipStep };

const pairing = (k: AdminKnockout) => t.vs(k.teamA.name, k.teamB.name);

export default function Playoffs() {
  const query = useAdminPlayoffs(useSeasonParam());
  const dialog = useDialog<Dialogs>();
  const season = query.data?.season;
  return (
    <div className="flex flex-col gap-4">
      {query.data && <p className="max-w-prose text-sm text-muted">{query.data.championship ? t.introDach : t.intro}</p>}
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          !data.season ? <EmptyState title={t.noSeason} /> : <SeasonPlayoffs data={data} season={data.season} dialog={dialog} />
        }
      </Query>
      {season && (
        <DialogSwitch
          dialog={dialog}
          views={{
            seed: (d) => <SeedDialog season={season.id} division={d} onDone={dialog.close} />,
            schedule: (k) => <ScheduleDialog match={k} onDone={dialog.close} />,
            delete: (k) => <DeleteDialog match={k} onDone={dialog.close} />,
            apply: (to) => <ApplyDialog season={season} to={to} onDone={dialog.close} />,
            championship: (step) =>
              query.data?.championship && (
                <ChampionshipDialog season={season.id} step={step} championship={query.data.championship} onDone={dialog.close} />
              ),
          }}
        />
      )}
    </div>
  );
}

function SeasonPlayoffs({ data, season, dialog }: { data: AdminPlayoffs; season: Season; dialog: DialogControl<Dialogs> }) {
  return (
    <>
      <SeasonPicker seasons={data.seasons} value={season.id} />
      {data.championship && (
        <ChampionshipCard
          championship={data.championship}
          onStep={(step) => dialog.open("championship", step)}
          renderMatch={(k) => <KnockoutRow match={k} dialog={dialog} />}
        />
      )}
      {!data.championship && data.divisions.length === 0 && <EmptyState title={t.noDivisions} />}
      {data.divisions.map((d) => (
        <DivisionCard key={d.division} season={season} division={d} dialog={dialog} />
      ))}
      {!data.championship && <RelegationCard season={season} relegation={data.relegation} dialog={dialog} />}
      {data.relegation.outcome && <OutcomeCard season={season} seasons={data.seasons} outcome={data.relegation.outcome} dialog={dialog} />}
    </>
  );
}

function Provisional({ children }: { children: string }) {
  return <p className="rounded-lg bg-ink-amber-soft px-3 py-2 text-sm text-ink-amber">{children}</p>;
}

function DivisionCard({ season, division: d, dialog }: { season: Season; division: PlayoffDivision; dialog: DialogControl<Dialogs> }) {
  const advance = useAdvancePlayoffs();
  const toast = useToast();
  const slots = [
    ["semi1", d.semi1],
    ["semi2", d.semi2],
    ["final", d.final],
    ["third", d.third],
  ] as const;
  return (
    <Card>
      <CardHeader className="flex-wrap">
        <CardTitle>{t.division(d.division)}</CardTitle>
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" size="sm" disabled={!d.canSeed} onClick={() => dialog.open("seed", d)}>
            {t.seedButton}
          </Button>
          <Button
            size="sm"
            disabled={!d.canAdvance || advance.isPending}
            onClick={() =>
              advance.mutate({ season: season.id, division: d.division }, { onSuccess: () => toast({ title: t.advanced, tone: "success" }) })
            }
          >
            {t.advanceButton}
          </Button>
        </div>
      </CardHeader>
      <CardBody className="flex flex-col gap-4">
        {!d.complete && <Provisional>{d.openMatches > 0 ? t.provisional(d.openMatches) : t.noMatches}</Provisional>}
        {d.advanceBlocked === "unpublished" && <p className="text-sm text-muted">{t.semisUnpublished}</p>}
        <FormError>{advance.error?.message}</FormError>
        <div className="grid gap-4 md:grid-cols-[minmax(0,14rem)_1fr]">
          <section className="flex flex-col gap-1">
            <h3 className="text-sm font-medium text-muted">{t.seedsTitle}</h3>
            {d.seeds.length < 4 && <p className="text-sm">{t.tooFewTeams}</p>}
            <ol className="flex flex-col gap-0.5 text-sm">
              {d.seeds.map((s) => (
                <li key={s.slug}>{t.seed(s.rank, s.name, s.points)}</li>
              ))}
            </ol>
          </section>
          <ul className="flex flex-col divide-y divide-border rounded-lg border border-border">
            {slots.map(([stage, k]) => (
              <li key={stage} className="px-3 py-2">
                {k ? <KnockoutRow match={k} dialog={dialog} /> : <EmptySlot label={t.stages[stage]} />}
              </li>
            ))}
          </ul>
        </div>
      </CardBody>
    </Card>
  );
}

function EmptySlot({ label }: { label: string }) {
  return (
    <div className="flex flex-wrap items-baseline gap-x-3 text-sm">
      <span className="font-medium">{label}</span>
      <span className="text-muted">{t.notSet}</span>
    </div>
  );
}

function KnockoutRow({ match: k, dialog }: { match: AdminKnockout; dialog: DialogControl<Dialogs> }) {
  const stage = t.stages[k.stage];
  const date = k.scheduledAt ? formatMatchDate(k.scheduledAt) : null;
  return (
    <div className="flex items-start gap-2">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <span className="font-medium">{stage}</span>
          {k.imported && <ImportedBadge hint={t.importedHint} />}
          {k.isLive && (k.inReview ? <Badge tone="warning">{de.status.review}</Badge> : <Badge tone="danger">{t.live}</Badge>)}
          {k.hasResult && !k.published && <Badge tone="warning">{t.unpublished}</Badge>}
        </div>
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <span className="break-words">{pairing(k)}</span>
          {k.scoreA != null && k.scoreB != null && <span className="font-medium tabular-nums">{t.score(k.scoreA, k.scoreB)}</span>}
          <DecisionHint by={k.decidedBy} />
          {k.deciders > 0 && !k.decidedBy && <span className="text-xs text-muted">{t.deciders(k.deciders)}</span>}
          {k.hasResult && !k.winner && !k.decidedBy && <span className="text-xs text-warning">{t.level}</span>}
        </div>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted">
          <span>{date ?? t.noDate}</span>
          <Link to={`/admin/ergebnisse/${k.id}`} className="text-link">
            {t.enterResult}
          </Link>
        </div>
      </div>
      <RowMenu label={t.actionsFor(stage)}>
        <DropdownMenuItem onSelect={() => dialog.open("schedule", k)}>{t.schedule}</DropdownMenuItem>
        <DropdownMenuSeparator />
        <DangerItem blocked={k.blocked ? t.blocked[k.blocked] : undefined} onSelect={() => dialog.open("delete", k)}>
          {common.delete}
        </DangerItem>
      </RowMenu>
    </div>
  );
}

const place = (division: number, s: PlayoffSeed | null) => (s ? t.place(division, s.rank, s.name) : t.open);

function RelegationCard({ season, relegation: r, dialog }: { season: Season; relegation: AdminRelegation; dialog: DialogControl<Dialogs> }) {
  const create = useCreateRelegation();
  const enter = useEnterQualifier();
  const toast = useToast();
  const make = (kind: RelegationKind) =>
    create.mutate({ season: season.id, kind }, { onSuccess: () => toast({ title: t.relegationCreated, tone: "success" }) });
  const q = r.qualifier;
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.relegationTitle}</CardTitle>
      </CardHeader>
      <CardBody className="flex flex-col gap-4">
        {!r.available ? (
          <p className="text-sm">{t.relegationNone}</p>
        ) : (
          <>
            <p className="text-sm text-muted">{t.relegationModel(r.directMoves)}</p>
            {!r.complete && <Provisional>{r.openMatches > 0 ? t.relegationProvisional(r.openMatches) : t.noMatches}</Provisional>}
            <FormError>{(create.error ?? enter.error)?.message}</FormError>
            <div className="grid gap-4 md:grid-cols-2">
              <RelegationSlot
                title={t.div1Title}
                match={r.div1.match}
                dialog={dialog}
                plan={
                  <>
                    <li>{place(1, r.div1.upper)}</li>
                    <li>{place(2, r.div1.lower)}</li>
                  </>
                }
                action={
                  <Button size="sm" disabled={!r.div1.canCreate || create.isPending} onClick={() => make("div1")}>
                    {t.createRelegation}
                  </Button>
                }
              />
              <RelegationSlot
                title={t.qualifierTitle}
                match={q.match}
                dialog={dialog}
                plan={
                  <>
                    <li>{place(2, q.team)}</li>
                    {q.qualifiers.length === 1 && <li>{t.qualifierTeam(q.qualifiers[0].name)}</li>}
                    {q.qualifiers.length > 1 && <li className="text-warning">{t.manyQualifiers(q.qualifiers.map((x) => x.name).join(", "))}</li>}
                    {q.qualifiers.length === 0 && (
                      <li className="flex flex-col items-start gap-1">
                        <span>{t.noQualifier}</span>
                        {q.winner && (
                          <>
                            <span>{t.qualifierWinner(q.winner.team.name, q.winner.tournament)}</span>
                            <Button
                              size="sm"
                              variant="secondary"
                              disabled={enter.isPending}
                              onClick={() => enter.mutate({ season: season.id }, { onSuccess: () => toast({ title: t.qualifierEntered, tone: "success" }) })}
                            >
                              {t.enterQualifier}
                            </Button>
                          </>
                        )}
                        <Link to={inSeason("/admin/teams", season)} className="text-link">
                          {t.toTeams}
                        </Link>
                      </li>
                    )}
                  </>
                }
                action={
                  <Button size="sm" disabled={!q.canCreate || create.isPending} onClick={() => make("qualifier")}>
                    {t.createQualifier}
                  </Button>
                }
              />
            </div>
          </>
        )}
      </CardBody>
    </Card>
  );
}

function OutcomeCard({
  season,
  seasons,
  outcome: o,
  dialog,
}: {
  season: Season;
  seasons: Season[];
  outcome: SeasonOutcome;
  dialog: DialogControl<Dialogs>;
}) {
  // Seasons come newest first, so the ones after this season are before it.
  const later = seasons.slice(0, Math.max(0, seasons.findIndex((s) => s.id === season.id)));
  const [to, setTo] = useState(later.at(-1)?.id ?? 0);
  const target = later.find((s) => s.id === to);
  const decided = o.open.length === 0;
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.outcomeTitle}</CardTitle>
      </CardHeader>
      <CardBody className="flex flex-col gap-4">
        <p className="text-sm text-muted">{t.outcomeIntro}</p>
        {!decided ? (
          <ul className="flex flex-col gap-1">
            {o.open.map((why) => (
              <li key={why}>
                <Provisional>{t.outcomeOpen[why]}</Provisional>
              </li>
            ))}
          </ul>
        ) : (
          <>
            {o.noQualifier && <p className="text-sm">{t.outcomeNoQualifier}</p>}
            <div className="grid gap-4 md:grid-cols-3">
              <OutcomeList title={t.outcomeDivision(1, o.div1.length)} teams={o.div1} to={1} />
              <OutcomeList title={t.outcomeDivision(2, o.div2.length)} teams={o.div2} to={2} />
              <OutcomeList title={t.outcomeOut(o.out.length)} teams={o.out} to={0} />
            </div>
            {later.length === 0 ? (
              <p className="flex flex-wrap gap-x-2 text-sm">
                <span>{t.outcomeNoTarget}</span>
                <Link to="/admin/saisons" className="text-link">
                  {t.toSeasons}
                </Link>
              </p>
            ) : (
              <div className="flex flex-wrap items-end gap-2">
                <Select
                  label={t.outcomeTarget}
                  value={String(to)}
                  onValueChange={(v) => setTo(Number(v))}
                  options={later.map((s) => ({ value: String(s.id), label: s.name }))}
                />
                <Button disabled={!target} onClick={() => target && dialog.open("apply", target)}>
                  {t.applyOutcome}
                </Button>
              </div>
            )}
          </>
        )}
      </CardBody>
    </Card>
  );
}

function OutcomeList({ title, teams, to }: { title: string; teams: OutcomeTeam[]; to: number }) {
  return (
    <section className="flex flex-col gap-2 rounded-lg border border-border p-3">
      <h3 className="text-sm font-medium">{title}</h3>
      <ul className="flex flex-col gap-0.5 text-sm">
        {teams.map((x) => (
          <li key={x.slug} className="flex flex-wrap justify-between gap-x-2">
            <span>{x.name}</span>
            {x.from !== to && <span className="text-muted">{t.outcomeFrom(x.from)}</span>}
          </li>
        ))}
      </ul>
    </section>
  );
}

function ApplyDialog({ season, to, onDone }: { season: Season; to: Season; onDone: () => void }) {
  const apply = useApplyOutcome();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.applyConfirm(to.name)}
      description={t.applyHint(de.levels(to.dach2027).one)}
      action={t.applyOutcome}
      tone="primary"
      pending={apply.isPending}
      error={apply.error?.message}
      onConfirm={() =>
        apply.mutate(
          { season: season.id, to: to.id },
          {
            onSuccess: (r) => {
              toast({
                title: t.applied(r),
                description: r.conflicts.length > 0 ? t.appliedConflicts(r.conflicts.join(", ")) : undefined,
                tone: r.conflicts.length > 0 ? "neutral" : "success",
              });
              onDone();
            },
          },
        )
      }
    />
  );
}

function RelegationSlot({
  title,
  match,
  plan,
  action,
  dialog,
}: {
  title: string;
  match: AdminKnockout | null;
  plan: ReactNode;
  action: ReactNode;
  dialog: DialogControl<Dialogs>;
}) {
  return (
    <section className="flex flex-col gap-2 rounded-lg border border-border p-3">
      <h3 className="text-sm font-medium">{title}</h3>
      {match ? (
        <KnockoutRow match={match} dialog={dialog} />
      ) : (
        <>
          <ul className="flex flex-col gap-0.5 text-sm">{plan}</ul>
          <div>{action}</div>
        </>
      )}
    </section>
  );
}

function SeedDialog({ season, division: d, onDone }: { season: number; division: PlayoffDivision; onDone: () => void }) {
  const seed = useSeedPlayoffs();
  const toast = useToast();
  const [s1, s2, s3, s4] = d.seeds;
  return (
    <ConfirmDialog
      title={t.seedConfirm(d.division)}
      description={d.complete ? t.seedHint : t.seedProvisionalHint}
      action={t.seedButton}
      tone="primary"
      pending={seed.isPending}
      error={seed.error?.message}
      onConfirm={() =>
        seed.mutate(
          { season, division: d.division },
          {
            onSuccess: () => {
              toast({ title: t.seeded, tone: "success" });
              onDone();
            },
          },
        )
      }
    >
      <ul className="flex flex-col gap-1 text-sm">
        {!d.semi1 && <li>{`${t.stages.semi1}: ${t.vs(s1.name, s4.name)}`}</li>}
        {!d.semi2 && <li>{`${t.stages.semi2}: ${t.vs(s2.name, s3.name)}`}</li>}
      </ul>
    </ConfirmDialog>
  );
}

function ScheduleDialog({ match: k, onDone }: { match: AdminKnockout; onDone: () => void }) {
  const schedule = useScheduleKnockout();
  const toast = useToast();
  const [date, setDate] = useState(k.localDate ?? "");
  const err = schedule.error;
  const save = () =>
    schedule.mutate(
      { id: k.id, scheduledAt: date || null },
      {
        onSuccess: () => {
          toast({ title: t.scheduled, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.scheduleTitle(t.stages[k.stage])} description={t.scheduleIntro(pairing(k))} dirty={date !== (k.localDate ?? "")}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field label={t.dateLabel} type="datetime-local" hint={t.dateHint} value={date} error={fieldError(err, "scheduledAt")} onChange={(e) => setDate(e.target.value)} />
        <FormError>{formError(err, ["scheduledAt"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={schedule.isPending}>
            {common.save}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteDialog({ match: k, onDone }: { match: AdminKnockout; onDone: () => void }) {
  const remove = useDeleteKnockout();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteConfirm(t.stages[k.stage])}
      description={t.deleteHint(pairing(k))}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(k.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
