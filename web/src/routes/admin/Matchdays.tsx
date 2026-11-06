import { CalendarPlus, FileUp, MoreHorizontal } from "lucide-react";
import { useState } from "react";
import { useSearchParams } from "react-router";
import {
  useAdminMatchdays,
  useCreateMatchday,
  useDeleteMatchday,
  useImportMatchdays,
  useImportPreview,
  useUpdateMatchday,
  type AdminMatchday,
  type AdminMatchdays,
  type MatchdayChange,
  type MatchdayImport,
  type MatchdaySettings,
} from "../../api/admin";
import { fieldError, formError } from "../../api/client";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDayRange } from "../../lib/format";
import {
  Badge,
  Button,
  Card,
  Dialog,
  DialogCancel,
  DialogClose,
  DialogContent,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  EmptyState,
  Field,
  FormError,
  Query,
  Select,
  Skeleton,
  Table,
  TD,
  TH,
  TR,
  useToast,
} from "../../ui";

const t = de.admin.matchdays;
const common = de.admin;

type Sets = AdminMatchdays["sets"];

type Open =
  | { kind: "create"; from: MatchdaySettings }
  | { kind: "edit"; matchday: AdminMatchday }
  | { kind: "delete"; matchday: AdminMatchday }
  | { kind: "import" }
  | null;

const DAY = 86_400_000;
const addDays = (day: string, n: number) => new Date(Date.parse(day) + n * DAY).toISOString().slice(0, 10);

// nextMatchday suggests the matchday after the last one: the next number, from
// the day after it ended, as long, with the same set. The first one is left blank.
export function nextMatchday(matchdays: AdminMatchday[]): MatchdaySettings {
  const last = matchdays.at(-1);
  if (!last) return { no: 1, dateFrom: "", dateTo: "", setNo: null };
  if (!last.dateFrom || !last.dateTo) return { no: last.no + 1, dateFrom: "", dateTo: "", setNo: last.setNo };
  const from = addDays(last.dateTo, 1);
  const length = Math.round((Date.parse(last.dateTo) - Date.parse(last.dateFrom)) / DAY);
  return { no: last.no + 1, dateFrom: from, dateTo: addDays(from, length), setNo: last.setNo };
}

const positiveInt = (v: string | null) => (v && /^\d+$/.test(v) && Number(v) > 0 ? Number(v) : undefined);

const setLabel = (no: number | null, sets: Sets) => (no == null ? t.noSet : t.set(no, sets.find((s) => s.no === no)?.name));

// Matchdays is /admin/spieltage: a season's calendar, edited matchday by
// matchday or imported as a pasted list.
export default function Matchdays() {
  const [params, setParams] = useSearchParams();
  const query = useAdminMatchdays(positiveInt(params.get("saison")));
  const [open, setOpen] = useState<Open>(null);
  const close = () => setOpen(null);
  const data = query.data;
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          !data.season ? (
            <EmptyState title={t.noSeason} />
          ) : (
            <>
              <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
                <Select
                  label={t.seasonLabel}
                  value={String(data.season.id)}
                  onValueChange={(v) => setParams(data.seasons.find((s) => String(s.id) === v)?.current ? {} : { saison: v }, { replace: true })}
                  options={data.seasons.map((s) => ({ value: String(s.id), label: s.current ? `${s.name} (${common.current})` : s.name }))}
                />
                <div className="flex flex-wrap gap-2">
                  <Button variant="secondary" onClick={() => setOpen({ kind: "import" })}>
                    <FileUp />
                    {t.importButton}
                  </Button>
                  <Button onClick={() => setOpen({ kind: "create", from: nextMatchday(data.matchdays) })}>
                    <CalendarPlus />
                    {t.add}
                  </Button>
                </div>
              </div>
              <MatchdayTable data={data} onOpen={setOpen} />
            </>
          )
        }
      </Query>
      {data?.season && (
        <Dialog open={open !== null} onOpenChange={(o) => !o && close()}>
          {open?.kind === "create" && <MatchdayDialog season={data.season.id} sets={data.sets} initial={open.from} onDone={close} />}
          {open?.kind === "edit" && <MatchdayDialog season={data.season.id} sets={data.sets} matchday={open.matchday} initial={open.matchday} onDone={close} />}
          {open?.kind === "delete" && <DeleteDialog matchday={open.matchday} onDone={close} />}
          {open?.kind === "import" && <ImportDialog season={data.season} sets={data.sets} onDone={close} />}
        </Dialog>
      )}
    </div>
  );
}

function MatchdayTable({ data, onOpen }: { data: AdminMatchdays; onOpen: (o: Open) => void }) {
  if (data.matchdays.length === 0) return <EmptyState title={t.empty} />;
  return (
    <Card className="overflow-hidden">
      <Table>
        <thead>
          <tr>
            <TH align="left">{t.matchdayCol}</TH>
            <TH align="left">{t.datesCol}</TH>
            <TH align="left" className="max-sm:hidden">
              {t.setCol}
            </TH>
            <TH className="max-sm:hidden">{t.matchesCol}</TH>
            <TH>
              <span className="sr-only">{common.actionsCol}</span>
            </TH>
          </tr>
        </thead>
        <tbody>
          {data.matchdays.map((md) => (
            <TR key={md.id}>
              <TD align="left" wrap>
                <div className="flex flex-wrap items-center gap-2 font-medium">
                  {t.name(md.no)}
                  {md.imported && <Badge title={t.importedHint}>{common.imported}</Badge>}
                </div>
                <div className="text-xs text-muted sm:hidden">
                  {setLabel(md.setNo, data.sets)} · {t.matches(md.matches)}
                </div>
              </TD>
              <TD align="left" wrap className="text-sm">
                {formatDayRange(md.dateFrom || null, md.dateTo || null) ?? "–"}
              </TD>
              <TD align="left" wrap className="text-sm max-sm:hidden">
                {setLabel(md.setNo, data.sets)}
              </TD>
              <TD className="text-sm text-muted max-sm:hidden">{md.matches}</TD>
              <TD>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button variant="ghost" size="icon" aria-label={t.actionsFor(md.no)}>
                      <MoreHorizontal />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent>
                    <DropdownMenuItem onSelect={() => onOpen({ kind: "edit", matchday: md })}>{common.edit}</DropdownMenuItem>
                    <DropdownMenuSeparator />
                    {md.matches > 0 ? (
                      <DropdownMenuItem disabled hint={t.inUse}>
                        {common.deleteSeason}
                      </DropdownMenuItem>
                    ) : (
                      <DropdownMenuItem className="text-danger" onSelect={() => onOpen({ kind: "delete", matchday: md })}>
                        {common.deleteSeason}
                      </DropdownMenuItem>
                    )}
                  </DropdownMenuContent>
                </DropdownMenu>
              </TD>
            </TR>
          ))}
        </tbody>
      </Table>
    </Card>
  );
}

function MatchdayDialog({
  season,
  sets,
  matchday,
  initial,
  onDone,
}: {
  season: number;
  sets: Sets;
  matchday?: AdminMatchday;
  initial: MatchdaySettings;
  onDone: () => void;
}) {
  const createMatchday = useCreateMatchday();
  const updateMatchday = useUpdateMatchday();
  const toast = useToast();
  const [no, setNo] = useState(String(initial.no));
  const [dateFrom, setDateFrom] = useState(initial.dateFrom);
  const [dateTo, setDateTo] = useState(initial.dateTo);
  const [set, setSet] = useState(initial.setNo == null ? "none" : String(initial.setNo));
  const pending = createMatchday.isPending || updateMatchday.isPending;
  const err = matchday ? updateMatchday.error : createMatchday.error;
  const dirty =
    no !== String(initial.no) || dateFrom !== initial.dateFrom || dateTo !== initial.dateTo || set !== (initial.setNo == null ? "none" : String(initial.setNo));
  // A set the catalogue doesn't know (yet) stays choosable.
  const setOptions = [
    { value: "none", label: t.noSet },
    ...sets.map((s) => ({ value: String(s.no), label: t.set(s.no, s.name) })),
    ...(initial.setNo != null && !sets.some((s) => s.no === initial.setNo) ? [{ value: String(initial.setNo), label: t.set(initial.setNo) }] : []),
  ];

  const save = () => {
    const settings: MatchdaySettings = { no: Number(no), dateFrom, dateTo, setNo: set === "none" ? null : Number(set) };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (matchday) updateMatchday.mutate({ id: matchday.id, ...settings }, { onSuccess: done(t.saved) });
    else createMatchday.mutate({ season, ...settings }, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent title={matchday ? t.editTitle(matchday.no) : t.createTitle} description={matchday ? t.editIntro : t.createIntro} dirty={dirty}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field label={t.noLabel} type="number" inputMode="numeric" min={1} max={99} required value={no} error={fieldError(err, "no")} onChange={(e) => setNo(e.target.value)} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.fromLabel} type="date" required value={dateFrom} error={fieldError(err, "dateFrom")} onChange={(e) => setDateFrom(e.target.value)} />
          <Field label={t.toLabel} type="date" required min={dateFrom || undefined} value={dateTo} error={fieldError(err, "dateTo")} onChange={(e) => setDateTo(e.target.value)} />
        </div>
        <Select label={t.setLabel} value={set} onValueChange={setSet} options={setOptions} className="w-full" />
        <FormError>{formError(err, ["no", "dateFrom", "dateTo"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={pending}>
            {matchday ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteDialog({ matchday, onDone }: { matchday: AdminMatchday; onDone: () => void }) {
  const deleteMatchday = useDeleteMatchday();
  const toast = useToast();
  const remove = () =>
    deleteMatchday.mutate(matchday.id, {
      onSuccess: () => {
        toast({ title: t.deleted, tone: "success" });
        onDone();
      },
    });
  return (
    <DialogContent title={t.deleteConfirm(matchday.no)} description={t.deleteHint}>
      <FormError>{deleteMatchday.error?.message}</FormError>
      <div className="flex justify-end gap-2">
        <DialogClose asChild>
          <Button variant="secondary">{common.cancel}</Button>
        </DialogClose>
        <Button variant="danger" onClick={remove} disabled={deleteMatchday.isPending}>
          {common.deleteSeason}
        </Button>
      </div>
    </DialogContent>
  );
}

const count = (changes: MatchdayChange[], action: MatchdayChange["action"]) => changes.filter((c) => c.action === action).length;

// ImportDialog reads the original site's calendar for one of its seasons,
// shows what it would change, and applies it.
function ImportDialog({ season, sets, onDone }: { season: { id: number; name: string }; sets: Sets; onDone: () => void }) {
  const [original, setOriginal] = useState<number>();
  const preview = useImportPreview(season.id, original);
  const apply = useImportMatchdays();
  const toast = useToast();
  const plan = preview.data;

  const save = (plan: MatchdayImport) =>
    apply.mutate(
      { season: season.id, original: plan.original },
      {
        onSuccess: (r) => {
          toast({ title: t.imported(count(r.changes, "create"), count(r.changes, "update")), tone: "success" });
          onDone();
        },
      },
    );

  return (
    <DialogContent title={t.importTitle(season.name)} description={t.importIntro} className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
      <div className="flex flex-col gap-4">
        {plan && (plan.originals.length > 1 || !plan.originals.includes(plan.original)) && (
          <Select
            label={t.originalLabel}
            value={String(plan.original)}
            onValueChange={(v) => setOriginal(Number(v))}
            // The season read stays choosable even when the calendar lacks it.
            options={[...new Set([...plan.originals, plan.original])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: t.originalSeason(n) }))}
          />
        )}
        <Query query={preview} loading={<Skeleton className="h-40" />}>
          {(plan) =>
            !plan.originals.includes(plan.original) ? (
              <p className="text-sm">{t.noOriginal(plan.original)}</p>
            ) : (
              <>
                <p className="text-sm">{t.previewSummary(plan.original, count(plan.changes, "create"), count(plan.changes, "update"))}</p>
                <Card className="overflow-hidden">
                  <ul className="divide-y divide-border">
                    {plan.changes.map((c) => (
                      <li key={c.no} className="flex flex-col gap-1 px-4 py-3 text-sm sm:flex-row sm:items-baseline sm:gap-4">
                        <div className="flex items-center gap-2 font-medium sm:w-44 sm:shrink-0">
                          {t.name(c.no)}
                          <Badge tone={c.action === "create" ? "accent" : c.action === "update" ? "warning" : undefined}>{t.actions[c.action]}</Badge>
                        </div>
                        <div className="flex flex-col gap-0.5 sm:flex-row sm:flex-wrap sm:gap-x-4">
                          <span>
                            <Diff from={c.from && formatDayRange(c.from.dateFrom || null, c.from.dateTo || null)} to={formatDayRange(c.to.dateFrom, c.to.dateTo)} />
                          </span>
                          <span className="text-muted">
                            <Diff from={c.from && setLabel(c.from.setNo, sets)} to={setLabel(c.to.setNo, sets)} />
                          </span>
                        </div>
                      </li>
                    ))}
                  </ul>
                </Card>
                <p className="text-xs text-muted">{t.importHint}</p>
              </>
            )
          }
        </Query>
        <FormError>{apply.error?.message}</FormError>
        <div className="flex justify-end gap-2">
          <DialogClose asChild>
            <Button variant="secondary">{common.cancel}</Button>
          </DialogClose>
          <Button
            onClick={() => plan && save(plan)}
            disabled={!plan || preview.isFetching || apply.isPending || plan.changes.every((c) => c.action === "same")}
          >
            {t.apply}
          </Button>
        </div>
      </div>
    </DialogContent>
  );
}

// Diff shows a value, struck through before its replacement when it changes.
function Diff({ from, to }: { from: string | null | undefined; to: string | null }) {
  if (from == null || from === to) return <>{to ?? "–"}</>;
  return (
    <>
      <s className="text-muted">{from}</s> → {to ?? "–"}
    </>
  );
}
