import { Copy, Play, Plus, Timer } from "lucide-react";
import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useAdminSeasons } from "../../api/admin";
import {
  useAdminTournament,
  useAdminTournaments,
  useApproveRegistration,
  useCheckIn,
  useCreateTournament,
  useDeclineRegistration,
  useDeleteTournament,
  useDropParticipant,
  useFinishTournament,
  useReplacePairings,
  useRoundTimer,
  useSetResult,
  useStartRound,
  useUpdateTournament,
  type AdminPairing,
  type AdminParticipant,
  type AdminRegistration,
  type AdminRound,
  type AdminTournament,
  type AdminTournamentDetail,
  type Approval,
  type Report,
  type TournamentSettings,
} from "../../api/adminQuali";
import { fieldError, formError } from "../../api/client";
import { percent } from "../../api/quali";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { clock, useNow } from "../../lib/countdown";
import { formatDateTime, localInBerlin } from "../../lib/format";
import { Bo3CaptureBadge, Bo3CaptureSummary, QualiBo3Dialog, useBo3Capture, type Bo3Capture } from "./QualiBo3s";
import { RatingCard, RatingDialog } from "./QualiRating";
import {
  Badge,
  Button,
  Card,
  CardBody,
  DialogCancel,
  DialogClose,
  DialogContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  EmptyState,
  Field,
  FormError,
  Query,
  Select,
  Skeleton,
  TD,
  TH,
  TR,
  useToast,
} from "../../ui";

const t = de.admin.quali;
const common = de.admin;

type Dialogs = {
  create: void;
  edit: AdminTournament;
  delete: AdminTournament;
  roster: AdminRegistration;
  approve: AdminRegistration;
  invite: Approval;
  decline: AdminRegistration;
  drop: AdminParticipant;
  start: number;
  finish: void;
  result: AdminPairing;
  clear: AdminPairing;
  pairings: AdminRound;
  bo3s: AdminPairing;
  rating: void;
};

const gamesPerMatch = 6;

const statusTone = { setup: undefined, running: "accent", complete: "success" } as const;

// Qualifikation is /admin/qualifikation: the qualifier from registration to
// the final standings.
export default function Qualifikation() {
  const list = useAdminTournaments();
  const [params, setParams] = useSearchParams();
  const dialog = useDialog<Dialogs>();
  const tournaments = list.data?.tournaments ?? [];
  const asked = Number(params.get("turnier"));
  const selected = tournaments.find((x) => x.id === asked) ?? tournaments[0];
  const detail = useAdminTournament(selected?.id ?? null);
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={list} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
              {data.tournaments.length > 1 && selected ? (
                <Select
                  label={t.picker}
                  value={String(selected.id)}
                  onValueChange={(v) => setParams({ turnier: v })}
                  className="w-full sm:w-72"
                  options={data.tournaments.map((x) => ({ value: String(x.id), label: x.name }))}
                />
              ) : (
                <span />
              )}
              <Button onClick={() => dialog.open("create")}>
                <Plus />
                {t.add}
              </Button>
            </div>
            {!selected ? (
              <EmptyState title={t.empty} />
            ) : (
              <Query query={detail} loading={<Skeleton className="h-96" />}>
                {(d) => <TournamentView data={d} dialog={dialog} />}
              </Query>
            )}
          </>
        )}
      </Query>
      <DialogSwitch
        dialog={dialog}
        views={{
          create: () => (
            <SettingsDialog
              onDone={(id) => {
                setParams({ turnier: String(id) });
                dialog.close();
              }}
            />
          ),
          edit: (x) => <SettingsDialog tournament={x} onDone={dialog.close} />,
          delete: (x) => (
            <DeleteDialog
              tournament={x}
              onDone={() => {
                setParams({});
                dialog.close();
              }}
            />
          ),
          roster: (r) => <RosterDialog registration={r} />,
          approve: (r) => <ApproveDialog tournament={selected!.id} registration={r} onDone={dialog.close} onInvite={(a) => dialog.open("invite", a)} />,
          invite: (a) => <InviteDialog approval={a} />,
          decline: (r) => <DeclineDialog registration={r} onDone={dialog.close} />,
          drop: (p) => <DropDialog participant={p} onDone={dialog.close} />,
          start: (n) => <StartDialog tournament={selected!.id} round={n} onDone={dialog.close} />,
          finish: () => <FinishDialog tournament={selected!.id} onDone={dialog.close} />,
          result: (p) => <ResultDialog pairing={p} games={gamesPerMatch} onDone={dialog.close} />,
          clear: (p) => <ClearDialog pairing={p} onDone={dialog.close} />,
          pairings: (r) => detail.data && <PairingsDialog data={detail.data} round={r} onDone={dialog.close} />,
          bo3s: (p) => <QualiBo3Dialog tournament={selected!.id} pairing={p} onDone={dialog.close} />,
          rating: () => detail.data && <RatingDialog data={detail.data} onDone={dialog.close} />,
        }}
      />
    </div>
  );
}

function TournamentView({ data, dialog }: { data: AdminTournamentDetail; dialog: DialogControl<Dialogs> }) {
  const capture = useBo3Capture(data);
  return (
    <div className="flex flex-col gap-6">
      <Overview data={data} dialog={dialog} />
      <RatingCard data={data} onChange={() => dialog.open("rating")} />
      <Registrations data={data} dialog={dialog} />
      <Participants data={data} dialog={dialog} />
      <Bo3CaptureSummary capture={capture} onOpen={(p) => dialog.open("bo3s", p)} />
      <Rounds data={data} dialog={dialog} capture={capture} />
      {data.standings.length > 0 && data.rounds.length > 0 && <StandingsTable data={data} />}
    </div>
  );
}

function Overview({ data, dialog }: { data: AdminTournamentDetail; dialog: DialogControl<Dialogs> }) {
  const x = data.tournament;
  const next = x.currentRound + 1;
  const current = data.rounds.find((r) => r.round === x.currentRound && r.status === "running");
  return (
    <Card>
      <CardBody className="flex flex-col gap-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-2xl">{x.name}</h2>
              <Badge tone={statusTone[x.status]}>{t.status[x.status]}</Badge>
              {!x.public && <Badge tone="warning">{t.hidden}</Badge>}
            </div>
            <p className="mt-1 text-sm text-muted">{t.summary(x.currentRound, x.roundsTotal, x.roundMinutes)}</p>
            <p className="text-sm text-muted">
              {[
                x.seasonName && t.seasonOf(x.seasonName),
                x.startsAt && t.startsAt(formatDateTime(x.startsAt) ?? ""),
                x.registrationOpen ? t.registrationOpen + (x.registrationUntil ? ` ${t.until(formatDateTime(x.registrationUntil) ?? "")}` : "") : t.registrationClosed,
              ]
                .filter(Boolean)
                .join(" · ")}
            </p>
          </div>
          <RowMenu label={t.settingsTitle}>
            <DropdownMenuItem onSelect={() => dialog.open("edit", x)}>{t.edit}</DropdownMenuItem>
            <DropdownMenuSeparator />
            <DangerItem blocked={x.status !== "setup" ? t.status[x.status] : undefined} onSelect={() => dialog.open("delete", x)}>
              {t.deleteTournament}
            </DangerItem>
          </RowMenu>
        </div>
        {data.conflicts > 0 && <p className="rounded-lg border border-warning bg-surface-2 p-3 text-sm">{t.conflicts(data.conflicts)}</p>}
        {x.status !== "complete" && (
          <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center">
            <Button disabled={!data.canStartRound} onClick={() => dialog.open("start", next)}>
              <Play />
              {t.startRound(next)}
            </Button>
            {current && <TimerControl tournament={x} round={current} />}
            {data.canFinish && (
              <Button variant="secondary" className="sm:ml-auto" onClick={() => dialog.open("finish")}>
                {t.finish}
              </Button>
            )}
          </div>
        )}
        {!data.canStartRound && data.blocked && x.status !== "complete" && <p className="text-sm text-muted">{t.blocked[data.blocked]}</p>}
      </CardBody>
    </Card>
  );
}

function TimerControl({ tournament, round }: { tournament: AdminTournament; round: AdminRound }) {
  const timer = useRoundTimer(tournament.id);
  const [minutes, setMinutes] = useState(String(tournament.roundMinutes));
  const endsAt = round.timerEndsAt ? Date.parse(round.timerEndsAt) : null;
  const now = useNow(endsAt !== null);
  const state = endsAt === null ? t.timerOff : endsAt > now ? t.timerRunning(formatDateTime(round.timerEndsAt!) ?? "") : t.timerOver;
  return (
    <div className="flex flex-wrap items-end gap-2">
      <Field
        label={t.timerMinutes}
        type="number"
        inputMode="numeric"
        min={1}
        max={240}
        className="w-28"
        value={minutes}
        error={fieldError(timer.error, "minutes")}
        onChange={(e) => setMinutes(e.target.value)}
      />
      <Button variant="secondary" disabled={timer.isPending || !(Number(minutes) > 0)} onClick={() => timer.mutate({ minutes: Number(minutes) })}>
        <Timer />
        {endsAt === null ? t.timerStart(Number(minutes) || 0) : t.timerRestart}
      </Button>
      {endsAt !== null && (
        <Button variant="ghost" disabled={timer.isPending} onClick={() => timer.mutate({ stop: true })}>
          {t.timerStop}
        </Button>
      )}
      <span className="pb-3 text-xs text-muted">
        {t.timerTitle}: {state}
        {endsAt !== null && endsAt > now && ` (${clock(endsAt - now)})`}
      </span>
      <FormError>{formError(timer.error, ["minutes"])}</FormError>
    </div>
  );
}

function Registrations({ data, dialog }: { data: AdminTournamentDetail; dialog: DialogControl<Dialogs> }) {
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-xl">{t.registrationsTitle}</h2>
      {data.registrations.length === 0 ? (
        <p className="text-sm text-muted">{t.registrationsEmpty}</p>
      ) : (
        <AdminTable
          head={
            <>
              <TH align="left">{t.teamCol}</TH>
              <TH align="left" className="max-sm:hidden">
                {t.contactCol}
              </TH>
              <TH className="max-sm:hidden">{t.rosterCol}</TH>
              <TH align="left">{t.statusCol}</TH>
            </>
          }
        >
          <tbody>
            {data.registrations.map((r) => (
              <TR key={r.id}>
                <TD align="left" wrap>
                  <div className="font-medium">{r.team ? <Link to={`/team/${r.team.slug}`}>{r.teamName}</Link> : r.teamName}</div>
                  <div className="text-xs text-muted">{formatDateTime(r.createdAt)}</div>
                </TD>
                <TD align="left" wrap className="text-sm max-sm:hidden">
                  {r.email ? (
                    <>
                      <div>{r.managerName}</div>
                      <div className="text-xs break-all text-muted">{r.email}</div>
                      {r.discord && <div className="text-xs text-muted">{r.discord}</div>}
                    </>
                  ) : (
                    <span className="text-muted">{t.purged}</span>
                  )}
                </TD>
                <TD className="text-sm max-sm:hidden">{t.players(r.players.length)}</TD>
                <TD align="left">
                  <Badge tone={r.status === "pending" ? "warning" : r.status === "approved" ? "success" : undefined}>{t.registrationStatus[r.status]}</Badge>
                </TD>
                <TD>
                  <RowMenu label={t.registrationActions(r.teamName)}>
                    <DropdownMenuItem onSelect={() => dialog.open("roster", r)}>{t.showRoster}</DropdownMenuItem>
                    {r.status === "pending" && (
                      <>
                        <DropdownMenuItem onSelect={() => dialog.open("approve", r)}>{t.approve}</DropdownMenuItem>
                        <DropdownMenuSeparator />
                        <DangerItem onSelect={() => dialog.open("decline", r)}>{t.decline}</DangerItem>
                      </>
                    )}
                  </RowMenu>
                </TD>
              </TR>
            ))}
          </tbody>
        </AdminTable>
      )}
    </section>
  );
}

function Participants({ data, dialog }: { data: AdminTournamentDetail; dialog: DialogControl<Dialogs> }) {
  const checkIn = useCheckIn();
  const drop = useDropParticipant();
  const toast = useToast();
  const failed = (err: Error) => toast({ title: err.message, tone: "danger" });
  const started = data.tournament.currentRound > 0;
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-xl">{t.participantsTitle}</h2>
      {data.participants.length === 0 ? (
        <p className="text-sm text-muted">{t.participantsEmpty}</p>
      ) : (
        <AdminTable
          head={
            <>
              <TH>{t.seedCol}</TH>
              <TH align="left">{t.teamCol}</TH>
              <TH align="left">{t.checkInCol}</TH>
              <TH className="max-sm:hidden">{t.rosterCol}</TH>
              <TH className="max-sm:hidden">{t.decksCol}</TH>
            </>
          }
        >
          <tbody>
            {data.participants.map((p) => (
              <TR key={p.id}>
                <TD>{p.seed}</TD>
                <TD align="left" wrap className="font-medium">
                  {p.team.name}
                </TD>
                <TD align="left" wrap className="text-sm">
                  {p.droppedAt ? (
                    <span className="text-muted">{t.droppedAfter(p.droppedAfter ?? 0)}</span>
                  ) : p.checkedInAt ? (
                    <Badge tone="success">{t.checkedIn}</Badge>
                  ) : (
                    <span className="text-muted">{t.notCheckedIn}</span>
                  )}
                </TD>
                <TD className="text-sm max-sm:hidden">{p.players}</TD>
                <TD className="text-sm max-sm:hidden">{p.decks}</TD>
                <TD>
                  <RowMenu label={t.participantActions(p.team.name)}>
                    {!started && !p.droppedAt && (
                      <DropdownMenuItem onSelect={() => checkIn.mutate({ participant: p.id, checkedIn: !p.checkedInAt }, { onError: failed })}>
                        {p.checkedInAt ? t.checkOut : t.checkIn}
                      </DropdownMenuItem>
                    )}
                    <DropdownMenuItem asChild>
                      <Link to={`/manager/quali?team=${encodeURIComponent(p.team.slug)}`}>{t.toManager}</Link>
                    </DropdownMenuItem>
                    {data.tournament.status !== "complete" && (
                      <>
                        <DropdownMenuSeparator />
                        {p.droppedAt ? (
                          <DropdownMenuItem onSelect={() => drop.mutate({ participant: p.id, dropped: false }, { onError: failed })}>{t.undrop}</DropdownMenuItem>
                        ) : (
                          <DangerItem onSelect={() => dialog.open("drop", p)}>{t.drop}</DangerItem>
                        )}
                      </>
                    )}
                  </RowMenu>
                </TD>
              </TR>
            ))}
          </tbody>
        </AdminTable>
      )}
    </section>
  );
}

const reportText = (team: string, r: Report | null) => (!r ? null : r.intentionalDraw ? t.reportIdOf(team) : t.reportOf(team, r.gamesA, r.gamesB));

function Rounds({ data, dialog, capture }: { data: AdminTournamentDetail; dialog: DialogControl<Dialogs>; capture: Bo3Capture }) {
  if (data.rounds.length === 0) return null;
  const finished = data.tournament.status === "complete";
  const dach = capture.dach;
  return (
    <section className="flex flex-col gap-4">
      <h2 className="text-xl">{t.roundTitle}</h2>
      {[...data.rounds].reverse().map((r) => {
        const untouched = r.pairings.every((p) => p.resultStatus === "pending" || p.teamB === null);
        return (
          <div key={r.round} className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="font-semibold">{t.round(r.round)}</h3>
              <Badge tone={r.status === "running" ? "accent" : undefined}>{t.roundStatus[r.status]}</Badge>
              {!finished && r.round === data.tournament.currentRound && untouched && (
                <Button variant="ghost" size="sm" className="ml-auto" onClick={() => dialog.open("pairings", r)}>
                  {t.editPairings}
                </Button>
              )}
            </div>
            <AdminTable
              actions={!finished || dach}
              head={
                <>
                  <TH>{t.tableCol}</TH>
                  <TH align="left">{t.pairingCol}</TH>
                  <TH>{t.resultCol}</TH>
                  <TH align="left" className="max-sm:hidden">
                    {t.reportsCol}
                  </TH>
                  {dach && <TH>{de.admin.qualiBo3s.col}</TH>}
                </>
              }
            >
              <tbody>
                {r.pairings.map((p) => (
                  <TR key={p.id}>
                    <TD>{p.table ?? "–"}</TD>
                    <TD align="left" wrap>
                      {p.teamB === null ? (
                        <>
                          {p.teamA} <span className="text-muted">· {t.bye}</span>
                        </>
                      ) : (
                        <>
                          {p.teamA} <span className="text-muted">–</span> {p.teamB}
                        </>
                      )}
                    </TD>
                    <TD>
                      {p.resultStatus === "confirmed" ? (
                        <span className="font-semibold">{p.intentionalDraw ? "ID" : `${p.aGameWins}:${p.bGameWins}`}</span>
                      ) : (
                        <Badge tone={p.resultStatus === "conflict" ? "danger" : p.resultStatus === "reported" ? "warning" : undefined}>{t.resultStatus[p.resultStatus]}</Badge>
                      )}
                    </TD>
                    <TD align="left" wrap className="text-xs text-muted max-sm:hidden">
                      {p.teamB === null
                        ? "–"
                        : [reportText(p.teamA, p.reportA), reportText(p.teamB, p.reportB)].filter(Boolean).join(" · ") || t.noReport}
                    </TD>
                    {dach && <TD>{p.teamB !== null && p.resultStatus !== "pending" ? <Bo3CaptureBadge revision={capture.revisionOf(p.id)} /> : "–"}</TD>}
                    {(!finished || dach) && (
                      <TD>
                        {p.teamB !== null && (!finished || p.resultStatus !== "pending") && (
                          <RowMenu label={t.pairingActions(p.teamA, p.teamB)}>
                            {!finished && <DropdownMenuItem onSelect={() => dialog.open("result", p)}>{t.enterResult}</DropdownMenuItem>}
                            {dach && p.resultStatus !== "pending" && (
                              <DropdownMenuItem onSelect={() => dialog.open("bo3s", p)}>{de.admin.qualiBo3s.menu}</DropdownMenuItem>
                            )}
                            {!finished && p.resultStatus !== "pending" && (
                              <>
                                <DropdownMenuSeparator />
                                <DangerItem onSelect={() => dialog.open("clear", p)}>{t.clearResult}</DangerItem>
                              </>
                            )}
                          </RowMenu>
                        )}
                      </TD>
                    )}
                  </TR>
                ))}
              </tbody>
            </AdminTable>
          </div>
        );
      })}
    </section>
  );
}

function StandingsTable({ data }: { data: AdminTournamentDetail }) {
  const live = de.quali.live;
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-xl">{t.standingsTitle}</h2>
      <AdminTable
        actions={false}
        head={
          <>
            <TH>{live.rankCol}</TH>
            <TH align="left">{live.teamCol}</TH>
            <TH>{live.pointsCol}</TH>
            <TH>{live.recordCol}</TH>
            <TH className="max-sm:hidden">{live.omwCol}</TH>
            <TH className="max-sm:hidden">{live.gwCol}</TH>
            <TH className="max-sm:hidden">{live.ogwCol}</TH>
          </>
        }
      >
        <tbody>
          {data.standings.map((s) => (
            <TR key={s.id}>
              <TD>{s.rank}</TD>
              <TD align="left" wrap>
                {s.name} {s.dropped && <span className="text-xs text-muted">{live.dropped}</span>}
              </TD>
              <TD className="font-semibold">{s.matchPoints}</TD>
              <TD>{live.record(s.wins, s.draws, s.losses)}</TD>
              <TD className="max-sm:hidden">{percent(s.omw)}</TD>
              <TD className="max-sm:hidden">{percent(s.gw)}</TD>
              <TD className="max-sm:hidden">{percent(s.ogw)}</TD>
            </TR>
          ))}
        </tbody>
      </AdminTable>
    </section>
  );
}

const settingsFields = ["name", "seasonId", "startsAt", "registrationUntil", "roundsTotal", "roundMinutes", "info"];

function SettingsDialog({ tournament, onDone }: { tournament?: AdminTournament; onDone: (id: number) => void }) {
  const create = useCreateTournament();
  const update = useUpdateTournament(tournament?.id ?? 0);
  const seasons = useAdminSeasons().data?.seasons ?? [];
  const toast = useToast();
  const initial = {
    name: tournament?.name ?? "",
    season: tournament?.seasonId == null ? "none" : String(tournament.seasonId),
    startsAt: localInBerlin(tournament?.startsAt ?? null),
    registrationUntil: localInBerlin(tournament?.registrationUntil ?? null),
    roundsTotal: String(tournament?.roundsTotal ?? 5),
    roundMinutes: String(tournament?.roundMinutes ?? 90),
    info: tournament?.info ?? "",
    registrationOpen: tournament?.registrationOpen ?? false,
    public: tournament?.public ?? true,
  };
  const [form, setForm] = useState(initial);
  const set = <K extends keyof typeof form>(key: K, value: (typeof form)[K]) => setForm((f) => ({ ...f, [key]: value }));
  const dirty = JSON.stringify(form) !== JSON.stringify(initial);
  const save = tournament ? update : create;
  const err = save.error;
  const submit = () => {
    const settings: TournamentSettings = {
      name: form.name,
      seasonId: form.season === "none" ? null : Number(form.season),
      startsAt: form.startsAt || null,
      registrationUntil: form.registrationUntil || null,
      roundsTotal: Number(form.roundsTotal),
      roundMinutes: Number(form.roundMinutes),
      info: form.info,
      registrationOpen: form.registrationOpen,
      public: form.public,
    };
    save.mutate(settings, {
      onSuccess: (d) => {
        toast({ title: tournament ? t.dialog.saved : t.dialog.created, tone: "success" });
        onDone(d.tournament.id);
      },
    });
  };
  return (
    <DialogContent
      title={tournament ? t.dialog.editTitle : t.dialog.createTitle}
      description={t.dialog.intro}
      dirty={dirty}
      className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
        <Field label={t.dialog.name} required maxLength={80} value={form.name} error={fieldError(err, "name")} onChange={(e) => set("name", e.target.value)} />
        <Select
          label={t.dialog.season}
          value={form.season}
          onValueChange={(v) => set("season", v)}
          className="w-full"
          options={[{ value: "none", label: t.dialog.noSeason }, ...seasons.map((s) => ({ value: String(s.id), label: s.name }))]}
        />
        <p className="-mt-3 text-xs text-muted">{t.dialog.seasonHint}</p>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.dialog.startsAt} type="datetime-local" value={form.startsAt} error={fieldError(err, "startsAt")} onChange={(e) => set("startsAt", e.target.value)} />
          <Field
            label={t.dialog.registrationUntil}
            type="datetime-local"
            value={form.registrationUntil}
            error={fieldError(err, "registrationUntil")}
            onChange={(e) => set("registrationUntil", e.target.value)}
          />
          <Field
            label={t.dialog.rounds}
            type="number"
            inputMode="numeric"
            min={1}
            max={12}
            required
            value={form.roundsTotal}
            error={fieldError(err, "roundsTotal")}
            onChange={(e) => set("roundsTotal", e.target.value)}
          />
          <Field
            label={t.dialog.roundMinutes}
            type="number"
            inputMode="numeric"
            min={10}
            max={240}
            required
            value={form.roundMinutes}
            error={fieldError(err, "roundMinutes")}
            onChange={(e) => set("roundMinutes", e.target.value)}
          />
        </div>
        <TextArea label={t.dialog.info} rows={3} maxLength={2000} value={form.info} error={fieldError(err, "info")} onChange={(e) => set("info", e.target.value)} />
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={form.registrationOpen} onChange={(e) => set("registrationOpen", e.target.checked)} />
          {t.dialog.registrationOpen}
        </label>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={form.public} onChange={(e) => set("public", e.target.checked)} />
          {t.dialog.public}
        </label>
        <FormError>{formError(err, settingsFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={save.isPending}>
            {tournament ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteDialog({ tournament, onDone }: { tournament: AdminTournament; onDone: () => void }) {
  const remove = useDeleteTournament();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteConfirm(tournament.name)}
      description={t.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(tournament.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function RosterDialog({ registration }: { registration: AdminRegistration }) {
  return (
    <DialogContent title={t.rosterTitle(registration.teamName)} description={t.players(registration.players.length)}>
      <div className="flex flex-col gap-4">
        <ol className="list-decimal space-y-1 pl-5 text-sm">
          {registration.players.map((p, i) => (
            <li key={i}>
              {p.name}
              {p.nickname && <span className="text-muted"> ({p.nickname})</span>}
            </li>
          ))}
        </ol>
        <div className="flex justify-end">
          <DialogClose asChild>
            <Button variant="secondary">{common.done}</Button>
          </DialogClose>
        </div>
      </div>
    </DialogContent>
  );
}

function ApproveDialog({
  tournament,
  registration,
  onDone,
  onInvite,
}: {
  tournament: number;
  registration: AdminRegistration;
  onDone: () => void;
  onInvite: (a: Approval) => void;
}) {
  const approve = useApproveRegistration(tournament);
  const toast = useToast();
  return (
    <ConfirmDialog
      tone="primary"
      title={t.approveTitle(registration.teamName)}
      description={t.approveHint}
      action={t.approve}
      pending={approve.isPending}
      error={approve.error?.message}
      onConfirm={() =>
        approve.mutate(registration.id, {
          onSuccess: (a) => {
            toast({ title: t.approved(a.team.name), tone: "success" });
            if (a.link) onInvite(a);
            else onDone();
          },
        })
      }
    />
  );
}

function InviteDialog({ approval }: { approval: Approval }) {
  const toast = useToast();
  const copy = () =>
    void navigator.clipboard
      ?.writeText(approval.link)
      .then(() => toast({ title: t.copied, tone: "success" }))
      .catch(() => undefined);
  return (
    <DialogContent title={t.inviteTitle} description={approval.mailed ? t.inviteMailed : t.inviteManual}>
      <div className="flex flex-col gap-4">
        <Field label={t.inviteLink} readOnly value={approval.link} onFocus={(e) => e.target.select()} />
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="secondary" onClick={copy}>
            <Copy />
            {t.copy}
          </Button>
          <DialogClose asChild>
            <Button>{common.done}</Button>
          </DialogClose>
        </div>
      </div>
    </DialogContent>
  );
}

function DeclineDialog({ registration, onDone }: { registration: AdminRegistration; onDone: () => void }) {
  const decline = useDeclineRegistration();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.declineTitle(registration.teamName)}
      description={t.declineHint}
      action={t.decline}
      pending={decline.isPending}
      error={decline.error?.message}
      onConfirm={() =>
        decline.mutate(registration.id, {
          onSuccess: () => {
            toast({ title: t.declined, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function DropDialog({ participant, onDone }: { participant: AdminParticipant; onDone: () => void }) {
  const drop = useDropParticipant();
  return (
    <ConfirmDialog
      title={t.dropTitle(participant.team.name)}
      description={t.dropHint}
      action={t.drop}
      pending={drop.isPending}
      error={drop.error?.message}
      onConfirm={() => drop.mutate({ participant: participant.id, dropped: true }, { onSuccess: onDone })}
    />
  );
}

function StartDialog({ tournament, round, onDone }: { tournament: number; round: number; onDone: () => void }) {
  const start = useStartRound(tournament);
  const toast = useToast();
  return (
    <ConfirmDialog
      tone="primary"
      title={t.startRoundTitle(round)}
      description={t.startRoundHint(round)}
      action={t.startRound(round)}
      pending={start.isPending}
      error={start.error?.message}
      onConfirm={() =>
        start.mutate(undefined, {
          onSuccess: () => {
            toast({ title: t.roundStarted(round), tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function FinishDialog({ tournament, onDone }: { tournament: number; onDone: () => void }) {
  const finish = useFinishTournament(tournament);
  const toast = useToast();
  return (
    <ConfirmDialog
      tone="primary"
      title={t.finishTitle}
      description={t.finishHint}
      action={t.finish}
      pending={finish.isPending}
      error={finish.error?.message}
      onConfirm={() =>
        finish.mutate(undefined, {
          onSuccess: () => {
            toast({ title: t.finished, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function ResultDialog({ pairing, games, onDone }: { pairing: AdminPairing; games: number; onDone: () => void }) {
  const save = useSetResult();
  const toast = useToast();
  const confirmed = pairing.resultStatus === "confirmed";
  const start = confirmed ? pairing : pairing.reportA ? { aGameWins: pairing.reportA.gamesA, bGameWins: pairing.reportA.gamesB, intentionalDraw: pairing.reportA.intentionalDraw } : null;
  const [a, setA] = useState(String(start?.aGameWins ?? ""));
  const [b, setB] = useState(String(start?.bGameWins ?? ""));
  const [id, setId] = useState(start?.intentionalDraw ?? false);
  const err = save.error;
  const submit = () =>
    save.mutate(
      { pairing: pairing.id, result: id ? { gamesA: 0, gamesB: 0, intentionalDraw: true } : { gamesA: Number(a), gamesB: Number(b), intentionalDraw: false } },
      {
        onSuccess: () => {
          toast({ title: t.resultSaved, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.resultTitle(pairing.teamA, pairing.teamB ?? "")} description={t.resultHint(games)}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={id} onChange={(e) => setId(e.target.checked)} />
          {t.intentionalDraw}
        </label>
        {!id && (
          <div className="grid grid-cols-2 gap-4">
            <Field
              label={t.gamesOf(pairing.teamA)}
              type="number"
              inputMode="numeric"
              min={0}
              max={games}
              required
              value={a}
              error={fieldError(err, "gamesA")}
              onChange={(e) => setA(e.target.value)}
            />
            <Field
              label={t.gamesOf(pairing.teamB ?? "")}
              type="number"
              inputMode="numeric"
              min={0}
              max={games}
              required
              value={b}
              error={fieldError(err, "gamesB")}
              onChange={(e) => setB(e.target.value)}
            />
          </div>
        )}
        <FormError>{formError(err, ["gamesA", "gamesB"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={save.isPending || (!id && (a === "" || b === ""))}>
            {common.save}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function ClearDialog({ pairing, onDone }: { pairing: AdminPairing; onDone: () => void }) {
  const save = useSetResult();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.clearTitle}
      description={t.clearHint}
      action={t.clearResult}
      pending={save.isPending}
      error={save.error?.message}
      onConfirm={() =>
        save.mutate(
          { pairing: pairing.id, result: { clear: true } },
          {
            onSuccess: () => {
              toast({ title: t.cleared, tone: "success" });
              onDone();
            },
          },
        )
      }
    />
  );
}

type Slot = { a: string; b: string };

function PairingsDialog({ data, round, onDone }: { data: AdminTournamentDetail; round: AdminRound; onDone: () => void }) {
  const replace = useReplacePairings(data.tournament.id);
  const toast = useToast();
  const initial: Slot[] = round.pairings.map((p) => ({ a: String(p.aParticipantId), b: p.bParticipantId === null ? "none" : String(p.bParticipantId) }));
  const [slots, setSlots] = useState(initial);
  const dirty = JSON.stringify(slots) !== JSON.stringify(initial);
  const active = data.participants.filter((p) => !p.droppedAt);
  const teamOptions = active.map((p) => ({ value: String(p.id), label: p.team.name }));
  const setSlot = (i: number, key: keyof Slot, value: string) => setSlots((s) => s.map((x, j) => (j === i ? { ...x, [key]: value } : x)));
  const submit = () =>
    replace.mutate(
      slots.filter((s) => s.a !== "").map((s) => ({ a: Number(s.a), b: s.b === "none" ? null : Number(s.b) })),
      {
        onSuccess: () => {
          toast({ title: t.pairingsSaved, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.pairingsTitle(round.round)} description={t.pairingsHint} dirty={dirty} className="max-h-[calc(100dvh-2rem)] max-w-2xl overflow-y-auto">
      <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
        <ol className="flex flex-col gap-3">
          {slots.map((s, i) => (
            <li key={i} className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-end">
              <Select label={t.pairingTeamA(i + 1)} placeholder={t.pickTeam} value={s.a} onValueChange={(v) => setSlot(i, "a", v)} className="w-full" options={teamOptions} />
              <Select
                label={t.pairingTeamB(i + 1)}
                value={s.b}
                onValueChange={(v) => setSlot(i, "b", v)}
                className="w-full"
                options={[{ value: "none", label: t.noOpponent }, ...teamOptions]}
              />
              <Button variant="ghost" onClick={() => setSlots((x) => x.filter((_, j) => j !== i))}>
                {t.removeTable(i + 1)}
              </Button>
            </li>
          ))}
        </ol>
        <div>
          <Button variant="secondary" onClick={() => setSlots((x) => [...x, { a: "", b: "none" }])}>
            <Plus />
            {t.addTable}
          </Button>
        </div>
        <FormError>{replace.error?.message}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={replace.isPending}>
            {common.save}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}
