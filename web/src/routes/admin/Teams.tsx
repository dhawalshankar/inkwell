import { ImageUp, MoreHorizontal, Plus } from "lucide-react";
import { useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import {
  useAdminTeams,
  useCreateTeam,
  useDeleteLogo,
  useDeleteTeam,
  useRemoveEntry,
  useSetEntry,
  useUpdateTeam,
  useUploadLogo,
  type AdminTeam,
  type AdminTeams,
  type TeamSettings,
} from "../../api/admin";
import { fieldError, formError } from "../../api/client";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { ImageField, useImagePick } from "../../features/admin/ImageField";
import { onSubmit } from "../../features/AuthCard";
import { TeamCrest } from "../../features/TeamCrest";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { slugify } from "../../lib/slug";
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
  TGroup,
  TH,
  TR,
  useToast,
} from "../../ui";

const t = de.admin.teams;
const common = de.admin;

type Season = NonNullable<AdminTeams["season"]>;

type Open =
  | { kind: "create" }
  | { kind: "edit"; team: AdminTeam }
  | { kind: "logo"; team: AdminTeam }
  | { kind: "entry"; team: AdminTeam }
  | { kind: "leave"; team: AdminTeam }
  | { kind: "delete"; team: AdminTeam }
  | null;

const positiveInt = (v: string | null) => (v && /^\d+$/.test(v) && Number(v) > 0 ? Number(v) : undefined);

// Teams is /admin/teams: every team with its details and logo, and its
// division in the season shown.
export default function Teams() {
  const [params, setParams] = useSearchParams();
  const query = useAdminTeams(positiveInt(params.get("saison")));
  const [open, setOpen] = useState<Open>(null);
  const close = () => setOpen(null);
  const season = query.data?.season ?? null;
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
              {data.season ? (
                <Select
                  label={t.seasonLabel}
                  value={String(data.season.id)}
                  onValueChange={(v) => setParams(data.seasons.find((s) => String(s.id) === v)?.current ? {} : { saison: v }, { replace: true })}
                  options={data.seasons.map((s) => ({ value: String(s.id), label: s.current ? `${s.name} (${common.current})` : s.name }))}
                />
              ) : (
                <span />
              )}
              <Button onClick={() => setOpen({ kind: "create" })} className="self-start sm:self-auto">
                <Plus />
                {t.add}
              </Button>
            </div>
            <TeamTable data={data} onOpen={setOpen} />
          </>
        )}
      </Query>
      <Dialog open={open !== null} onOpenChange={(o) => !o && close()}>
        {open?.kind === "create" && <TeamDialog onDone={close} />}
        {open?.kind === "edit" && <TeamDialog team={open.team} onDone={close} />}
        {open?.kind === "logo" && <LogoDialog team={open.team} onDone={close} />}
        {open?.kind === "delete" && <DeleteDialog team={open.team} onDone={close} />}
        {open?.kind === "entry" && season && <EntryDialog team={open.team} season={season} onDone={close} />}
        {open?.kind === "leave" && season && <LeaveDialog team={open.team} season={season} onDone={close} />}
      </Dialog>
    </div>
  );
}

function entryLabel(team: AdminTeam) {
  if (!team.entry) return t.notEntered;
  return team.entry.qualifier ? `${t.division(team.entry.division)} · ${t.qualifier}` : t.division(team.entry.division);
}

type Group = { key: string; label: string | null; teams: AdminTeam[] };

// The API lists a season's teams by division, the teams not entered last.
function byDivision(data: AdminTeams): Group[] {
  if (!data.season) return [{ key: "all", label: null, teams: data.teams }];
  const groups: Group[] = [];
  for (const team of data.teams) {
    const key = team.entry ? String(team.entry.division) : "none";
    if (groups.at(-1)?.key !== key) groups.push({ key, label: team.entry ? t.division(team.entry.division) : t.notEnteredGroup, teams: [] });
    groups.at(-1)!.teams.push(team);
  }
  return groups;
}

function TeamTable({ data, onOpen }: { data: AdminTeams; onOpen: (o: Open) => void }) {
  if (data.teams.length === 0) return <EmptyState title={t.empty} />;
  const season = data.season;
  return (
    <Card className="overflow-hidden">
      <Table>
        <thead>
          <tr>
            <TH align="left">{t.teamCol}</TH>
            {season && <TH align="left">{t.divisionCol}</TH>}
            {season && <TH className="max-sm:hidden">{t.rosterCol}</TH>}
            {season && <TH className="max-sm:hidden">{t.matchesCol}</TH>}
            <TH>
              <span className="sr-only">{common.actionsCol}</span>
            </TH>
          </tr>
        </thead>
        {byDivision(data).map((g) => (
          <tbody key={g.key}>
            {g.label && (
              <TGroup cols={5}>
                {g.label} · {t.groupCount(g.teams.length)}
              </TGroup>
            )}
            {g.teams.map((team) => (
              <TR key={team.id}>
                <TD align="left" wrap>
                  <div className="flex items-center gap-3">
                    <TeamCrest slug={team.slug} name={team.name} className="size-8" />
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2 font-medium">
                        {team.name}
                        {team.imported && <Badge title={t.importedHint}>{common.imported}</Badge>}
                        {!team.active && <Badge tone="warning">{t.inactive}</Badge>}
                      </div>
                      <div className="text-xs text-muted">
                        <span className="max-sm:hidden">
                          /team/{team.slug}
                          {team.short && " · "}
                        </span>
                        {team.short}
                      </div>
                    </div>
                  </div>
                </TD>
                {season && (
                  <TD align="left" wrap className={cn("text-sm", !team.entry && "text-muted")}>
                    {entryLabel(team)}
                    {team.entry && (
                      <div className="text-xs text-muted sm:hidden">
                        {t.players(team.players)} · {t.matches(team.matches)}
                      </div>
                    )}
                  </TD>
                )}
                {season && <TD className="text-sm text-muted max-sm:hidden">{team.entry ? team.players : "–"}</TD>}
                {season && <TD className="text-sm text-muted max-sm:hidden">{team.entry ? team.matches : "–"}</TD>}
                <TD>
                  <TeamMenu team={team} season={season} onOpen={onOpen} />
                </TD>
              </TR>
            ))}
          </tbody>
        ))}
      </Table>
    </Card>
  );
}

function TeamMenu({ team, season, onOpen }: { team: AdminTeam; season: Season | null; onOpen: (o: Open) => void }) {
  const navigate = useNavigate();
  const roster = () => {
    const q = new URLSearchParams({ team: team.slug });
    if (season && !season.current) q.set("saison", String(season.id));
    navigate(`/admin/spieler?${q}`);
  };
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={t.actionsFor(team.name)}>
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        <DropdownMenuItem onSelect={() => onOpen({ kind: "edit", team })}>{common.edit}</DropdownMenuItem>
        <DropdownMenuItem onSelect={() => onOpen({ kind: "logo", team })}>{t.editLogo}</DropdownMenuItem>
        {season && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => onOpen({ kind: "entry", team })}>{team.entry ? t.changeDivision : t.enter(season.name)}</DropdownMenuItem>
            {team.entry && <DropdownMenuItem onSelect={roster}>{t.roster}</DropdownMenuItem>}
            {team.entry &&
              (team.players > 0 || team.matches > 0 ? (
                <DropdownMenuItem disabled hint={t.leaveBlocked}>
                  {t.leave(season.name)}
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem onSelect={() => onOpen({ kind: "leave", team })}>{t.leave(season.name)}</DropdownMenuItem>
              ))}
          </>
        )}
        <DropdownMenuSeparator />
        {team.seasons > 0 ? (
          <DropdownMenuItem disabled hint={t.deleteBlocked}>
            {common.deleteSeason}
          </DropdownMenuItem>
        ) : (
          <DropdownMenuItem className="text-danger" onSelect={() => onOpen({ kind: "delete", team })}>
            {common.deleteSeason}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

type Form = { [K in keyof TeamSettings]: K extends "active" ? boolean : string };

const toForm = (team?: AdminTeam): Form => ({
  slug: team?.slug ?? "",
  name: team?.name ?? "",
  short: team?.short ?? "",
  founded: team?.founded ?? "",
  discord: team?.discord ?? "",
  logoScale: String(team?.logoScale ?? 1),
  active: team?.active ?? true,
  sortOrder: String(team?.sortOrder ?? 0),
});

const teamFields = ["name", "slug", "short", "founded", "discord", "logoScale", "sortOrder"];

const orNull = (s: string) => (s.trim() === "" ? null : s.trim());

function TeamDialog({ team, onDone }: { team?: AdminTeam; onDone: () => void }) {
  const createTeam = useCreateTeam();
  const updateTeam = useUpdateTeam();
  const toast = useToast();
  const [form, setForm] = useState(() => toForm(team));
  // A new team's address follows its name until it is edited by hand.
  const [slugTouched, setSlugTouched] = useState(Boolean(team));
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setForm((f) => ({ ...f, [k]: v }));
  const pending = createTeam.isPending || updateTeam.isPending;
  const err = team ? updateTeam.error : createTeam.error;
  const dirty = JSON.stringify(form) !== JSON.stringify(toForm(team));

  const save = () => {
    const settings: TeamSettings = {
      slug: form.slug.trim(),
      name: form.name.trim(),
      short: orNull(form.short),
      founded: orNull(form.founded),
      discord: orNull(form.discord),
      logoScale: Number(form.logoScale.replace(",", ".")),
      active: form.active,
      sortOrder: Number(form.sortOrder),
    };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (team) updateTeam.mutate({ id: team.id, ...settings }, { onSuccess: done(t.saved) });
    else createTeam.mutate(settings, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent
      title={team ? t.editTitle(team.name) : t.createTitle}
      description={team ? t.editIntro : t.createIntro}
      className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
      dirty={dirty}
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field
          label={t.nameLabel}
          required
          maxLength={60}
          value={form.name}
          error={fieldError(err, "name")}
          onChange={(e) => {
            const name = e.target.value;
            setForm((f) => ({ ...f, name, slug: slugTouched ? f.slug : slugify(name) }));
          }}
        />
        <Field
          label={t.slugLabel}
          required
          maxLength={60}
          pattern="[a-z0-9]+(-[a-z0-9]+)*"
          value={form.slug}
          error={fieldError(err, "slug")}
          onChange={(e) => {
            setSlugTouched(true);
            set("slug", e.target.value);
          }}
          hint={team && form.slug !== team.slug ? t.slugChanged(team.slug) : t.slugHint(form.slug)}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.shortLabel} maxLength={8} value={form.short} error={fieldError(err, "short")} onChange={(e) => set("short", e.target.value)} hint={t.shortHint} />
          <Field label={t.foundedLabel} maxLength={20} value={form.founded} error={fieldError(err, "founded")} onChange={(e) => set("founded", e.target.value)} hint={t.foundedHint} />
        </div>
        <Field
          label={t.discordLabel}
          type="url"
          maxLength={200}
          placeholder="https://"
          value={form.discord}
          error={fieldError(err, "discord")}
          onChange={(e) => set("discord", e.target.value)}
          hint={t.discordHint}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            label={t.logoScaleLabel}
            type="number"
            inputMode="decimal"
            step={0.05}
            min={0.25}
            max={4}
            required
            value={form.logoScale}
            error={fieldError(err, "logoScale")}
            onChange={(e) => set("logoScale", e.target.value)}
            hint={t.logoScaleHint}
          />
          <Field
            label={t.sortOrderLabel}
            type="number"
            inputMode="numeric"
            min={-999}
            max={999}
            required
            value={form.sortOrder}
            error={fieldError(err, "sortOrder")}
            onChange={(e) => set("sortOrder", e.target.value)}
            hint={t.sortOrderHint}
          />
        </div>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={form.active} onChange={(e) => set("active", e.target.checked)} />
          {t.activeLabel}
        </label>
        <FormError>{formError(err, teamFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={pending}>
            {team ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function LogoDialog({ team, onDone }: { team: AdminTeam; onDone: () => void }) {
  const upload = useUploadLogo();
  const remove = useDeleteLogo();
  const toast = useToast();
  const image = useImagePick();
  const [confirming, setConfirming] = useState(false);
  const done = (title: string) => () => {
    toast({ title, tone: "success" });
    onDone();
  };

  return (
    <DialogContent title={t.logoTitle(team.name)} description={t.logoIntro} dirty={image.file !== null}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(() => image.file && upload.mutate({ id: team.id, file: image.file }, { onSuccess: done(t.logoSaved) }))}>
        <div className="flex items-center gap-4">
          {image.preview ? (
            <img src={image.preview} alt={t.logoPreview} className="size-20 rounded-lg border border-border object-contain" />
          ) : (
            <TeamCrest slug={team.slug} name={team.name} className="size-20" />
          )}
          {!team.logo && !image.preview && <p className="text-sm text-muted">{t.logoNone}</p>}
        </div>
        <ImageField label={t.logoFile} error={image.error} onPick={image.pick} />
        <FormError>{upload.error?.message}</FormError>
        <div className="flex flex-wrap justify-end gap-2">
          {team.logo && (
            <Button variant="danger" className="sm:mr-auto" disabled={upload.isPending} onClick={() => setConfirming(true)}>
              {t.logoRemove}
            </Button>
          )}
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={!image.file || upload.isPending}>
            <ImageUp />
            {t.logoUpload}
          </Button>
        </div>
      </form>
      <Dialog open={confirming} onOpenChange={setConfirming}>
        {confirming && (
          <ConfirmDialog
            title={t.logoRemoveConfirm(team.name)}
            description={team.imported ? t.logoRemoveImported : t.logoRemoveHint}
            action={t.logoRemove}
            pending={remove.isPending}
            error={remove.error?.message}
            onConfirm={() => remove.mutate(team.id, { onSuccess: done(t.logoRemoved) })}
          />
        )}
      </Dialog>
    </DialogContent>
  );
}

function EntryDialog({ team, season, onDone }: { team: AdminTeam; season: Season; onDone: () => void }) {
  const setEntry = useSetEntry();
  const toast = useToast();
  const [division, setDivision] = useState(String(team.entry?.division ?? 1));
  const [qualifier, setQualifier] = useState(team.entry?.qualifier ?? false);
  const locked = team.entry !== null && team.matches > 0;
  const dirty = division !== String(team.entry?.division ?? 1) || qualifier !== (team.entry?.qualifier ?? false);
  const save = () =>
    setEntry.mutate(
      { id: team.id, season: season.id, division: Number(division), qualifier },
      {
        onSuccess: () => {
          toast({ title: team.entry ? t.entrySaved : t.entered, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.entryTitle(team.name, season.name)} description={locked ? t.entryLocked : t.entryIntro} dirty={dirty}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field
          label={t.divisionLabel}
          type="number"
          inputMode="numeric"
          min={1}
          max={10}
          required
          disabled={locked}
          value={division}
          error={fieldError(setEntry.error, "division")}
          onChange={(e) => setDivision(e.target.value)}
        />
        <div className="flex flex-col gap-1">
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              disabled={locked}
              checked={qualifier}
              onChange={(e) => setQualifier(e.target.checked)}
            />
            {t.qualifierLabel}
          </label>
          <p className="text-xs text-muted">{t.qualifierHint}</p>
        </div>
        <FormError>{formError(setEntry.error, ["division"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={locked || setEntry.isPending}>
            {team.entry ? common.save : t.enter(season.name)}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function LeaveDialog({ team, season, onDone }: { team: AdminTeam; season: Season; onDone: () => void }) {
  const removeEntry = useRemoveEntry();
  const toast = useToast();
  const leave = () =>
    removeEntry.mutate(
      { id: team.id, season: season.id },
      {
        onSuccess: () => {
          toast({ title: t.left, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.leaveConfirm(team.name, season.name)} description={t.leaveHint}>
      <FormError>{removeEntry.error?.message}</FormError>
      <div className="flex justify-end gap-2">
        <DialogClose asChild>
          <Button variant="secondary">{common.cancel}</Button>
        </DialogClose>
        <Button variant="danger" onClick={leave} disabled={removeEntry.isPending}>
          {t.leaveButton}
        </Button>
      </div>
    </DialogContent>
  );
}

function DeleteDialog({ team, onDone }: { team: AdminTeam; onDone: () => void }) {
  const deleteTeam = useDeleteTeam();
  const toast = useToast();
  const remove = () =>
    deleteTeam.mutate(team.id, {
      onSuccess: () => {
        toast({ title: t.deleted, tone: "success" });
        onDone();
      },
    });
  return (
    <DialogContent title={t.deleteConfirm(team.name)} description={t.deleteHint}>
      <FormError>{deleteTeam.error?.message}</FormError>
      <div className="flex justify-end gap-2">
        <DialogClose asChild>
          <Button variant="secondary">{common.cancel}</Button>
        </DialogClose>
        <Button variant="danger" onClick={remove} disabled={deleteTeam.isPending}>
          {common.deleteSeason}
        </Button>
      </div>
    </DialogContent>
  );
}
