import { CalendarPlus, MoreHorizontal } from "lucide-react";
import { useState } from "react";
import {
  useAdminSeasons,
  useCreateSeason,
  useDeleteSeason,
  useMakeCurrent,
  useUpdateSeason,
  type AdminSeason,
  type SeasonSettings,
} from "../../api/admin";
import { fieldError, formError } from "../../api/client";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDay } from "../../lib/format";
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

const t = de.admin;

// The settings a new season starts from when there is none to copy: the
// rulebook's current model (two direct moves) and the original's ELO.
const defaults: SeasonSettings = {
  name: "",
  startsOn: "",
  playoffDivisions: 2,
  directMoves: 2,
  startElo: 1200,
  kFactor: 32,
  eloIncludesPlayoffs: true,
  eloPrizes: [],
};

type Open = { kind: "create"; from: SeasonSettings } | { kind: "edit"; season: AdminSeason } | { kind: "delete"; season: AdminSeason } | null;

const inUse = (s: AdminSeason) => s.counts.teams + s.counts.matchdays + s.counts.matches + s.counts.news > 0;

// Seasons is /admin/saisons: every season with its rules and ELO settings,
// new seasons, the current one, and deleting a season that is still empty.
export default function Seasons() {
  const query = useAdminSeasons();
  const [open, setOpen] = useState<Open>(null);
  const close = () => setOpen(null);
  const create = () => {
    const newest = query.data?.seasons[0];
    setOpen({ kind: "create", from: newest ? { ...newest, name: "", startsOn: "" } : defaults });
  };
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <p className="max-w-prose text-sm text-muted">{t.seasonsIntro}</p>
        <Button onClick={create} disabled={query.isPending} className="self-start">
          <CalendarPlus />
          {t.newSeason}
        </Button>
      </div>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <SeasonTable seasons={data.seasons} onOpen={setOpen} />
            <Dialog open={open !== null} onOpenChange={(o) => !o && close()}>
              {open?.kind === "create" && <SeasonDialog initial={open.from} onDone={close} />}
              {open?.kind === "edit" && <SeasonDialog season={open.season} initial={open.season} onDone={close} />}
              {open?.kind === "delete" && <DeleteDialog season={open.season} onDone={close} />}
            </Dialog>
          </>
        )}
      </Query>
    </div>
  );
}

function SeasonTable({ seasons, onOpen }: { seasons: AdminSeason[]; onOpen: (o: Open) => void }) {
  const makeCurrent = useMakeCurrent();
  const toast = useToast();
  if (seasons.length === 0) return <EmptyState title={t.noSeasons} />;
  const current = (s: AdminSeason) =>
    makeCurrent.mutate(s.id, {
      onSuccess: () => toast({ title: t.madeCurrent(s.name), tone: "success" }),
      onError: (err) => toast({ title: err.message, tone: "danger" }),
    });
  return (
    <Card className="overflow-hidden">
      <Table>
        <thead>
          <tr>
            <TH align="left">{t.seasonCol}</TH>
            <TH align="left" className="max-md:hidden">
              {t.rulesCol}
            </TH>
            <TH align="left" className="max-sm:hidden">
              {t.contentCol}
            </TH>
            <TH>
              <span className="sr-only">{t.actionsCol}</span>
            </TH>
          </tr>
        </thead>
        <tbody>
          {seasons.map((s) => (
            <TR key={s.id}>
              <TD align="left" wrap>
                <div className="flex flex-wrap items-center gap-2 font-medium">
                  {s.name}
                  {s.current && <Badge tone="accent">{t.current}</Badge>}
                  {s.imported && (
                    <Badge title={t.importedHint}>
                      {t.imported}
                    </Badge>
                  )}
                </div>
                <div className="text-xs text-muted">{s.startsOn ? t.startsOn(formatDay(s.startsOn) ?? s.startsOn) : t.noStart}</div>
                <div className="mt-1 text-xs text-muted md:hidden">{t.rulesSummary(s.playoffDivisions, s.directMoves)}</div>
              </TD>
              <TD align="left" wrap className="text-sm max-md:hidden">
                <div>{t.rulesSummary(s.playoffDivisions, s.directMoves)}</div>
                <div className="text-xs text-muted">{t.eloSummary(s.startElo, s.kFactor, s.eloIncludesPlayoffs)}</div>
              </TD>
              <TD align="left" wrap className="text-sm text-muted max-sm:hidden">
                {t.counts(s.counts)}
              </TD>
              <TD>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button variant="ghost" size="icon" aria-label={t.seasonsFor(s.name)}>
                      <MoreHorizontal />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent>
                    <DropdownMenuItem onSelect={() => onOpen({ kind: "edit", season: s })}>{t.edit}</DropdownMenuItem>
                    {!s.current && <DropdownMenuItem onSelect={() => current(s)}>{t.makeCurrent}</DropdownMenuItem>}
                    <DropdownMenuSeparator />
                    {inUse(s) ? (
                      <DropdownMenuItem disabled hint={t.inUse}>
                        {t.deleteSeason}
                      </DropdownMenuItem>
                    ) : (
                      <DropdownMenuItem className="text-danger" onSelect={() => onOpen({ kind: "delete", season: s })}>
                        {t.deleteSeason}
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

// The form keeps numbers as typed; they are checked on submit (and again by the API).
type Form = Record<"name" | "startsOn" | "playoffDivisions" | "startElo" | "kFactor" | "prizes", string> & {
  directMoves: 1 | 2;
  eloIncludesPlayoffs: boolean;
  current: boolean;
};

const toForm = (s: SeasonSettings): Form => ({
  name: s.name,
  startsOn: s.startsOn,
  playoffDivisions: String(s.playoffDivisions),
  directMoves: s.directMoves,
  startElo: String(s.startElo),
  kFactor: String(s.kFactor),
  eloIncludesPlayoffs: s.eloIncludesPlayoffs,
  prizes: s.eloPrizes.join(", "),
  current: false,
});

const seasonFields = ["name", "startsOn", "playoffDivisions", "startElo", "kFactor", "eloPrizes"];

// parsePrizes reads "25, 15, 10" (spaces and semicolons allowed); null if a part isn't a whole number.
function parsePrizes(text: string): number[] | null {
  const parts = text.split(/[,;\s]+/).filter(Boolean);
  if (!parts.every((p) => /^\d+$/.test(p))) return null;
  return parts.map(Number);
}

function SeasonDialog({ season, initial, onDone }: { season?: AdminSeason; initial: SeasonSettings; onDone: () => void }) {
  const createSeason = useCreateSeason();
  const updateSeason = useUpdateSeason();
  const toast = useToast();
  const [form, setForm] = useState<Form>(() => toForm(initial));
  const [invalid, setInvalid] = useState<string>();
  const set = <K extends keyof Form>(key: K, value: Form[K]) => setForm((f) => ({ ...f, [key]: value }));
  const pending = createSeason.isPending || updateSeason.isPending;
  const err = season ? updateSeason.error : createSeason.error;
  const dirty = JSON.stringify(form) !== JSON.stringify(toForm(initial));

  const save = () => {
    const prizes = parsePrizes(form.prizes);
    if (!prizes) return setInvalid(t.prizesInvalid);
    setInvalid(undefined);
    const settings: SeasonSettings = {
      name: form.name,
      startsOn: form.startsOn,
      playoffDivisions: Number(form.playoffDivisions),
      directMoves: form.directMoves,
      startElo: Number(form.startElo),
      kFactor: Number(form.kFactor),
      eloIncludesPlayoffs: form.eloIncludesPlayoffs,
      eloPrizes: prizes,
    };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (season) updateSeason.mutate({ id: season.id, ...settings }, { onSuccess: done(t.saved) });
    else createSeason.mutate({ ...settings, current: form.current }, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent
      title={season ? t.editTitle(season.name) : t.createTitle}
      description={season ? t.editIntro : t.createIntro}
      className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
      dirty={dirty}
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.nameLabel} required maxLength={60} placeholder={t.namePlaceholder} value={form.name} error={fieldError(err, "name")} onChange={(e) => set("name", e.target.value)} />
          <Field label={t.startLabel} type="date" required value={form.startsOn} error={fieldError(err, "startsOn")} onChange={(e) => set("startsOn", e.target.value)} />
        </div>
        <fieldset className="flex flex-col gap-4">
          <legend className="mb-1 text-sm font-semibold">{t.rulesLegend}</legend>
          <Field
            label={t.playoffDivisionsLabel}
            type="number"
            inputMode="numeric"
            min={0}
            max={10}
            required
            value={form.playoffDivisions}
            error={fieldError(err, "playoffDivisions")}
            onChange={(e) => set("playoffDivisions", e.target.value)}
            hint={t.playoffDivisionsHint}
          />
          <Select
            label={t.directMovesLabel}
            value={String(form.directMoves)}
            onValueChange={(v) => set("directMoves", v === "1" ? 1 : 2)}
            options={([1, 2] as const).map((n) => ({ value: String(n), label: t.directMovesOptions[n] }))}
            className="w-full"
          />
          <p className="-mt-3 text-xs text-muted">{t.directMovesHint}</p>
        </fieldset>
        <fieldset className="flex flex-col gap-4">
          <legend className="mb-1 text-sm font-semibold">{t.eloLegend}</legend>
          <div className="grid grid-cols-2 gap-4">
            <Field
              label={t.startEloLabel}
              type="number"
              inputMode="numeric"
              min={1}
              max={5000}
              required
              value={form.startElo}
              error={fieldError(err, "startElo")}
              onChange={(e) => set("startElo", e.target.value)}
            />
            <Field
              label={t.kFactorLabel}
              type="number"
              inputMode="numeric"
              min={1}
              max={200}
              required
              value={form.kFactor}
              error={fieldError(err, "kFactor")}
              onChange={(e) => set("kFactor", e.target.value)}
            />
          </div>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              checked={form.eloIncludesPlayoffs}
              onChange={(e) => set("eloIncludesPlayoffs", e.target.checked)}
            />
            {t.eloPlayoffsLabel}
          </label>
          <Field
            label={t.prizesLabel}
            inputMode="numeric"
            value={form.prizes}
            error={invalid ?? fieldError(err, "eloPrizes")}
            onChange={(e) => set("prizes", e.target.value)}
            hint={t.prizesHint}
          />
        </fieldset>
        {!season && (
          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={form.current} onChange={(e) => set("current", e.target.checked)} />
            {t.currentLabel}
          </label>
        )}
        <FormError>{formError(err, seasonFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{t.cancel}</DialogCancel>
          <Button type="submit" disabled={pending}>
            {season ? t.save : t.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteDialog({ season, onDone }: { season: AdminSeason; onDone: () => void }) {
  const deleteSeason = useDeleteSeason();
  const toast = useToast();
  const remove = () =>
    deleteSeason.mutate(season.id, {
      onSuccess: () => {
        toast({ title: t.seasonDeleted, tone: "success" });
        onDone();
      },
    });
  return (
    <DialogContent title={t.deleteConfirm(season.name)} description={t.deleteHint}>
      <FormError>{deleteSeason.error?.message}</FormError>
      <div className="flex justify-end gap-2">
        <DialogClose asChild>
          <Button variant="secondary">{t.cancel}</Button>
        </DialogClose>
        <Button variant="danger" onClick={remove} disabled={deleteSeason.isPending}>
          {t.deleteSeason}
        </Button>
      </div>
    </DialogContent>
  );
}
