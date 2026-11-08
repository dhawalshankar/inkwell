import { MinusCircle, Plus, ShieldAlert } from "lucide-react";
import { useId, useState, type ComponentProps } from "react";
import { useSearchParams } from "react-router";
import {
  useAdminWarnings,
  useCreateCategory,
  useCreateDeduction,
  useCreateWarning,
  useDeleteCategory,
  useDeleteDeduction,
  useDeleteWarning,
  useRestoreWarning,
  useRevokeWarning,
  useUpdateCategory,
  useUpdateDeduction,
  useUpdateWarning,
  type AdminWarnings,
  type CategorySettings,
  type Penalty,
  type PointDeduction,
  type Warning,
  type WarningCategory,
  type WarningMatch,
} from "../../api/adminWarnings";
import { fieldError, formError } from "../../api/client";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { SeasonPicker, useSeasonParam } from "../../features/admin/SeasonPicker";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { formatDateTime } from "../../lib/format";
import {
  Badge,
  Button,
  Card,
  CardBody,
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
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  TD,
  TH,
  TR,
  useToast,
  type BadgeTone,
} from "../../ui";

const t = de.admin.warnings;
const common = de.admin;

type Dialogs = {
  createWarning: void;
  editWarning: Warning;
  revokeWarning: Warning;
  deleteWarning: Warning;
  createDeduction: void;
  editDeduction: PointDeduction;
  deleteDeduction: PointDeduction;
  createCategory: void;
  editCategory: WarningCategory;
  deleteCategory: WarningCategory;
};

type Data = AdminWarnings & { season: NonNullable<AdminWarnings["season"]> };

const views = ["verwarnungen", "abzuege", "kategorien"] as const;
type View = (typeof views)[number];

const none = "none";
const all = "all";

const penaltyTone: Record<Penalty, BadgeTone> = {
  warning: "warning",
  game_loss: "amethyst",
  match_loss: "amethyst",
  point_deduction: "danger",
  disqualification: "danger",
  team_ban: "danger",
};

const active = (w: Warning) => w.revokedAt === null;

// activeCounts counts the season's active warnings per player and per team,
// for seeing at a glance who has had several.
export function activeCounts(warnings: Warning[]) {
  const players = new Map<number, { name: string; team: string; count: number }>();
  const teams = new Map<number, { name: string; count: number; teamOnly: number }>();
  for (const w of warnings.filter(active)) {
    const team = teams.get(w.team.id) ?? { name: w.team.name, count: 0, teamOnly: 0 };
    team.count++;
    if (!w.player) team.teamOnly++;
    teams.set(w.team.id, team);
    if (w.player) {
      const p = players.get(w.player.id) ?? { name: w.player.name, team: w.team.name, count: 0 };
      p.count++;
      players.set(w.player.id, p);
    }
  }
  const byCount = <T extends { count: number; name: string }>(a: T, b: T) => b.count - a.count || a.name.localeCompare(b.name, "de");
  return { players: [...players.entries()].map(([id, p]) => ({ id, ...p })).sort(byCount), teams: [...teams.entries()].map(([id, x]) => ({ id, ...x })).sort(byCount) };
}

function matchLabel(m: WarningMatch, teams: AdminWarnings["teams"]) {
  const name = (id: number) => teams.find((tm) => tm.id === id)?.name ?? "?";
  const when = m.stage === "regular" && m.matchday != null ? t.matchday(m.matchday) : (t.stages[m.stage] ?? m.stage);
  return `${when}: ${name(m.teamA)} – ${name(m.teamB)}`;
}

// Warnings is /admin/verwarnungen: a season's warnings, point deductions and
// the warning categories. ?team= filters the warnings by a team's slug,
// ?ansicht= picks the tab.
export default function Warnings() {
  const query = useAdminWarnings(useSeasonParam());
  const dialog = useDialog<Dialogs>();
  const [params, setParams] = useSearchParams();
  const view: View = views.find((v) => v === params.get("ansicht")) ?? "verwarnungen";
  const setParam = (key: string, value: string) => {
    const next = new URLSearchParams(params);
    if (value) next.set(key, value);
    else next.delete(key);
    setParams(next, { replace: true });
  };
  const data = query.data?.season ? (query.data as Data) : undefined;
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
                <SeasonPicker seasons={data.seasons} value={data.season.id} resets={["team"]} />
                <div className="flex flex-wrap gap-2">
                  {view === "verwarnungen" && (
                    <Button onClick={() => dialog.open("createWarning")} disabled={data.teams.length === 0}>
                      <ShieldAlert />
                      {t.add}
                    </Button>
                  )}
                  {view === "abzuege" && (
                    <Button onClick={() => dialog.open("createDeduction")} disabled={data.teams.length === 0}>
                      <MinusCircle />
                      {t.addDeduction}
                    </Button>
                  )}
                  {view === "kategorien" && (
                    <Button onClick={() => dialog.open("createCategory")}>
                      <Plus />
                      {t.addCategory}
                    </Button>
                  )}
                </div>
              </div>
              <Tabs value={view} onValueChange={(v) => setParam("ansicht", v === "verwarnungen" ? "" : v)}>
                <TabsList aria-label={t.tabsLabel} className="w-full sm:w-auto">
                  <TabsTrigger value="verwarnungen" className="flex-1">
                    {t.tabs.warnings}
                  </TabsTrigger>
                  <TabsTrigger value="abzuege" className="flex-1">
                    {t.tabs.deductions}
                  </TabsTrigger>
                  <TabsTrigger value="kategorien" className="flex-1">
                    {t.tabs.categories}
                  </TabsTrigger>
                </TabsList>
                <TabsContent value="verwarnungen">
                  <WarningsView data={data as Data} team={params.get("team") ?? ""} onTeam={(slug) => setParam("team", slug)} dialog={dialog} />
                </TabsContent>
                <TabsContent value="abzuege">
                  <DeductionsView data={data as Data} dialog={dialog} />
                </TabsContent>
                <TabsContent value="kategorien">
                  <CategoriesView data={data as Data} dialog={dialog} />
                </TabsContent>
              </Tabs>
            </>
          )
        }
      </Query>
      {data && (
        <DialogSwitch
          dialog={dialog}
          views={{
            createWarning: () => <WarningDialog data={data} onDone={dialog.close} />,
            editWarning: (w) => <WarningDialog data={data} warning={w} onDone={dialog.close} />,
            revokeWarning: (w) => <RevokeDialog warning={w} onDone={dialog.close} />,
            deleteWarning: (w) => <DeleteWarningDialog warning={w} onDone={dialog.close} />,
            createDeduction: () => <DeductionDialog data={data} onDone={dialog.close} />,
            editDeduction: (d) => <DeductionDialog data={data} deduction={d} onDone={dialog.close} />,
            deleteDeduction: (d) => <DeleteDeductionDialog deduction={d} onDone={dialog.close} />,
            createCategory: () => <CategoryDialog onDone={dialog.close} />,
            editCategory: (c) => <CategoryDialog category={c} onDone={dialog.close} />,
            deleteCategory: (c) => <DeleteCategoryDialog category={c} onDone={dialog.close} />,
          }}
        />
      )}
    </div>
  );
}

function WarningsView({ data, team, onTeam, dialog }: { data: Data; team: string; onTeam: (slug: string) => void; dialog: DialogControl<Dialogs> }) {
  const restore = useRestoreWarning();
  const toast = useToast();
  const teamID = data.teams.find((tm) => tm.slug === team)?.id;
  const shown = teamID === undefined ? data.warnings : data.warnings.filter((w) => w.team.id === teamID);
  const counts = activeCounts(shown);
  const who = (w: Warning) => (w.player ? `${w.player.name} (${w.team.name})` : w.team.name);
  return (
    <div className="flex flex-col gap-4">
      <Select
        label={t.teamFilter}
        value={teamID === undefined ? all : team}
        onValueChange={(v) => onTeam(v === all ? "" : v)}
        options={[{ value: all, label: t.allTeams }, ...data.teams.map((tm) => ({ value: tm.slug, label: tm.name }))]}
      />
      {shown.length === 0 ? (
        <EmptyState title={teamID === undefined ? t.empty : t.emptyFiltered} />
      ) : (
        <>
          <Card>
            <CardBody className="grid gap-4 sm:grid-cols-2">
              <CountList title={t.perPlayer} items={counts.players.map((p) => ({ key: p.id, label: `${p.name} (${p.team})`, value: String(p.count) }))} />
              <CountList title={t.perTeam} items={counts.teams.map((x) => ({ key: x.id, label: x.name, value: t.teamCount(x.count, x.teamOnly) }))} />
              <p className="text-xs text-muted sm:col-span-2">{t.countsHint}</p>
            </CardBody>
          </Card>
          <AdminTable
            head={
              <>
                <TH align="left">{t.whoCol}</TH>
                <TH align="left">{t.categoryCol}</TH>
                <TH align="left" className="max-md:hidden">
                  {t.noteCol}
                </TH>
                <TH align="left" className="max-sm:hidden">
                  {t.whenCol}
                </TH>
              </>
            }
          >
            <tbody>
              {shown.map((w) => {
                const match = w.match === null ? undefined : data.matches.find((m) => m.id === w.match);
                return (
                  <TR key={w.id} className={cn(!active(w) && "text-muted opacity-60")}>
                    <TD align="left" wrap>
                      <div className="font-medium">{w.player?.name ?? w.team.name}</div>
                      <div className="text-xs text-muted">{w.player ? w.team.name : t.wholeTeam}</div>
                      <div className="text-xs text-muted sm:hidden">{formatDateTime(w.issuedAt)}</div>
                    </TD>
                    <TD align="left" wrap>
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span>{w.category.name}</span>
                        {!active(w) && <Badge>{t.revoked}</Badge>}
                        {w.deduction && <Badge tone="danger">{t.deductionBadge(w.deduction.points)}</Badge>}
                      </div>
                      {match && <div className="text-xs text-muted">{matchLabel(match, data.teams)}</div>}
                      {w.note && <div className="text-xs text-muted md:hidden">{w.note}</div>}
                    </TD>
                    <TD align="left" wrap className="text-sm max-md:hidden">
                      {w.note || "–"}
                    </TD>
                    <TD align="left" wrap className="text-sm max-sm:hidden">
                      <div>{formatDateTime(w.issuedAt)}</div>
                      {w.issuedBy && <div className="text-xs text-muted">{t.issuedBy(w.issuedBy)}</div>}
                    </TD>
                    <TD>
                      <RowMenu label={t.actionsFor(who(w))}>
                        <DropdownMenuItem onSelect={() => dialog.open("editWarning", w)}>{common.edit}</DropdownMenuItem>
                        {active(w) ? (
                          <DropdownMenuItem onSelect={() => dialog.open("revokeWarning", w)}>{t.revoke}</DropdownMenuItem>
                        ) : (
                          <DropdownMenuItem onSelect={() => restore.mutate(w.id, { onSuccess: () => toast({ title: t.restored, tone: "success" }) })}>
                            {t.restore}
                          </DropdownMenuItem>
                        )}
                        <DropdownMenuSeparator />
                        <DangerItem blocked={w.deletable ? undefined : t.deleteBlocked(data.deleteHours)} onSelect={() => dialog.open("deleteWarning", w)}>
                          {common.delete}
                        </DangerItem>
                      </RowMenu>
                    </TD>
                  </TR>
                );
              })}
            </tbody>
          </AdminTable>
        </>
      )}
    </div>
  );
}

function CountList({ title, items }: { title: string; items: { key: number; label: string; value: string }[] }) {
  return (
    <div>
      <h3 className="mb-1.5 text-xs font-semibold text-muted">{title}</h3>
      {items.length === 0 ? (
        <p className="text-sm text-muted">{t.noActive}</p>
      ) : (
        <ul className="flex flex-col gap-1 text-sm" aria-label={title}>
          {items.map((it) => (
            <li key={it.key} className="flex justify-between gap-3">
              <span className="min-w-0 truncate">{it.label}</span>
              <span className="shrink-0 font-semibold tabular-nums">{it.value}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function DeductionsView({ data, dialog }: { data: Data; dialog: DialogControl<Dialogs> }) {
  const td = t.deductions;
  if (data.deductions.length === 0) return <EmptyState title={td.empty} />;
  const totals = new Map<number, { name: string; points: number }>();
  for (const d of data.deductions) {
    const x = totals.get(d.team.id) ?? { name: d.team.name, points: 0 };
    x.points += d.points;
    totals.set(d.team.id, x);
  }
  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardBody>
          <CountList
            title={td.totalsTitle}
            items={[...totals.entries()].sort((a, b) => b[1].points - a[1].points).map(([id, x]) => ({ key: id, label: x.name, value: td.total(x.points) }))}
          />
        </CardBody>
      </Card>
      <AdminTable
        head={
          <>
            <TH align="left">{td.teamCol}</TH>
            <TH>{td.pointsCol}</TH>
            <TH align="left" className="max-sm:hidden">
              {td.reasonCol}
            </TH>
          </>
        }
      >
        <tbody>
          {data.deductions.map((d) => (
            <TR key={d.id}>
              <TD align="left" wrap>
                <div className="font-medium">{d.team.name}</div>
                <div className="text-xs text-muted">
                  {td.on(formatDateTime(d.createdAt) ?? "–")}
                  {d.warning !== null && ` · ${td.fromWarning}`}
                </div>
                {d.reason && <div className="text-xs text-muted sm:hidden">{d.reason}</div>}
              </TD>
              <TD className="font-semibold">−{d.points}</TD>
              <TD align="left" wrap className="text-sm max-sm:hidden">
                {d.reason || "–"}
              </TD>
              <TD>
                <RowMenu label={td.actionsFor(d.team.name)}>
                  <DropdownMenuItem onSelect={() => dialog.open("editDeduction", d)}>{common.edit}</DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DangerItem onSelect={() => dialog.open("deleteDeduction", d)}>{common.delete}</DangerItem>
                </RowMenu>
              </TD>
            </TR>
          ))}
        </tbody>
      </AdminTable>
    </div>
  );
}

function CategoriesView({ data, dialog }: { data: Data; dialog: DialogControl<Dialogs> }) {
  const tc = t.categories;
  const update = useUpdateCategory();
  const toast = useToast();
  const toggle = (c: WarningCategory) => {
    const { id, name, description, penalty, points, sortOrder } = c;
    update.mutate(
      { id, name, description, penalty, points, sortOrder, active: !c.active },
      { onSuccess: () => toast({ title: c.active ? tc.deactivated : tc.activated, tone: "success" }) },
    );
  };
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{tc.intro}</p>
      {data.categories.length === 0 ? (
        <EmptyState title={tc.empty} />
      ) : (
        <AdminTable
          head={
            <>
              <TH align="left">{tc.nameCol}</TH>
              <TH align="left" className="max-sm:hidden">
                {tc.penaltyCol}
              </TH>
              <TH className="max-sm:hidden">{tc.usesCol}</TH>
            </>
          }
        >
          <tbody>
            {data.categories.map((c) => (
              <TR key={c.id} className={cn(!c.active && "text-muted")}>
                <TD align="left" wrap>
                  <div className="flex flex-wrap items-center gap-1.5 font-medium">
                    {c.name}
                    {!c.active && <Badge>{tc.inactive}</Badge>}
                  </div>
                  {c.description && <div className="text-xs text-muted">{c.description}</div>}
                  <div className="mt-1 sm:hidden">
                    <PenaltyBadge category={c} />
                  </div>
                </TD>
                <TD align="left" wrap className="max-sm:hidden">
                  <PenaltyBadge category={c} />
                </TD>
                <TD className="text-sm text-muted max-sm:hidden">{c.uses}</TD>
                <TD>
                  <RowMenu label={tc.actionsFor(c.name)}>
                    <DropdownMenuItem onSelect={() => dialog.open("editCategory", c)}>{common.edit}</DropdownMenuItem>
                    <DropdownMenuItem onSelect={() => toggle(c)}>{c.active ? tc.deactivate : tc.activate}</DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DangerItem blocked={c.uses > 0 ? tc.inUse : undefined} onSelect={() => dialog.open("deleteCategory", c)}>
                      {common.delete}
                    </DangerItem>
                  </RowMenu>
                </TD>
              </TR>
            ))}
          </tbody>
        </AdminTable>
      )}
    </div>
  );
}

function PenaltyBadge({ category }: { category: Pick<WarningCategory, "penalty" | "points"> }) {
  return <Badge tone={penaltyTone[category.penalty]}>{t.categories.withPoints(t.penalties[category.penalty], category.points)}</Badge>;
}

function TextArea({ label, hint, error, className, ...props }: Omit<ComponentProps<"textarea">, "id"> & { label: string; hint?: string; error?: string }) {
  const id = useId();
  const describedBy = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(" ") || undefined;
  return (
    <div className={cn("flex flex-col gap-1", className)}>
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      <textarea
        id={id}
        rows={3}
        aria-describedby={describedBy}
        aria-invalid={error ? true : undefined}
        className={cn(
          "w-full rounded-lg border bg-surface px-3 py-2 placeholder:text-muted hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent",
          error ? "border-danger" : "border-border",
        )}
        {...props}
      />
      {hint && (
        <p id={`${id}-hint`} className="text-xs text-muted">
          {hint}
        </p>
      )}
      {error && (
        <p id={`${id}-error`} role="alert" className="text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  );
}

const warningFields = ["team", "player", "match", "category", "note", "points", "reason"];

function WarningDialog({ data, warning, onDone }: { data: Data; warning?: Warning; onDone: () => void }) {
  const createWarning = useCreateWarning();
  const updateWarning = useUpdateWarning();
  const toast = useToast();
  const initial = {
    team: warning ? String(warning.team.id) : "",
    player: warning?.player ? String(warning.player.id) : none,
    match: warning?.match != null ? String(warning.match) : none,
    category: warning ? String(warning.category.id) : "",
    note: warning?.note ?? "",
  };
  const [form, setForm] = useState(initial);
  const [withDeduction, setWithDeduction] = useState(true);
  const [points, setPoints] = useState("");
  const [reason, setReason] = useState("");
  const set = (key: keyof typeof initial, value: string) => setForm((f) => ({ ...f, [key]: value }));
  const pending = createWarning.isPending || updateWarning.isPending;
  const err = warning ? updateWarning.error : createWarning.error;
  const dirty = (Object.keys(initial) as (keyof typeof initial)[]).some((k) => form[k] !== initial[k]) || points !== "" || reason !== "";

  const team = data.teams.find((tm) => String(tm.id) === form.team);
  const players = [...(team?.players ?? [])];
  // Someone who has left the team since stays choosable on their own warning.
  if (warning?.player && team?.id === warning.team.id && !players.some((p) => p.id === warning.player!.id)) players.push(warning.player);
  const categories = data.categories.filter((c) => c.active || c.id === warning?.category.id);
  const category = data.categories.find((c) => String(c.id) === form.category);
  const matches = team ? data.matches.filter((m) => m.teamA === team.id || m.teamB === team.id) : [];
  const offersDeduction = !warning && category?.penalty === "point_deduction";
  const playerID = form.player === none ? null : Number(form.player);
  const before = playerID === null ? 0 : data.warnings.filter((w) => active(w) && w.player?.id === playerID && w.id !== warning?.id).length;

  const pickTeam = (v: string) => setForm((f) => ({ ...f, team: v, player: none, match: none }));
  const pickCategory = (v: string) => {
    set("category", v);
    setPoints(String(data.categories.find((c) => String(c.id) === v)?.points ?? ""));
  };
  const save = () => {
    const settings = { team: Number(form.team), player: playerID, match: form.match === none ? null : Number(form.match), category: Number(form.category), note: form.note };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (warning) {
      updateWarning.mutate({ id: warning.id, ...settings }, { onSuccess: done(t.saved) });
      return;
    }
    const deduction = offersDeduction && withDeduction ? { points: Number(points), reason } : null;
    createWarning.mutate({ season: data.season.id, ...settings, deduction }, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent
      title={warning ? t.editTitle : t.createTitle}
      description={warning ? t.editIntro : t.createIntro}
      dirty={dirty}
      className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <div className="grid gap-4 sm:grid-cols-2">
          <LabeledSelect
            label={t.teamLabel}
            value={form.team}
            onValueChange={pickTeam}
            placeholder={t.pick}
            error={fieldError(err, "team")}
            options={data.teams.map((tm) => ({ value: String(tm.id), label: tm.name }))}
          />
          <LabeledSelect
            label={t.playerLabel}
            value={form.player}
            onValueChange={(v) => set("player", v)}
            disabled={!team}
            error={fieldError(err, "player")}
            hint={playerID !== null ? t.activeBefore(before) : undefined}
            options={[{ value: none, label: t.wholeTeam }, ...players.map((p) => ({ value: String(p.id), label: p.name }))]}
          />
        </div>
        <LabeledSelect
          label={t.categoryLabel}
          value={form.category}
          onValueChange={pickCategory}
          placeholder={t.pick}
          error={fieldError(err, "category")}
          hint={category?.description || undefined}
          options={categories.map((c) => ({ value: String(c.id), label: `${c.name} (${t.penalties[c.penalty]})` }))}
        />
        <LabeledSelect
          label={t.matchLabel}
          value={form.match}
          onValueChange={(v) => set("match", v)}
          disabled={!team}
          error={fieldError(err, "match")}
          options={[{ value: none, label: t.noMatch }, ...matches.map((m) => ({ value: String(m.id), label: matchLabel(m, data.teams) }))]}
        />
        <TextArea label={t.noteLabel} hint={t.noteHint} value={form.note} maxLength={1000} error={fieldError(err, "note")} onChange={(e) => set("note", e.target.value)} />
        {offersDeduction && (
          <fieldset className="flex flex-col gap-3 rounded-lg border border-border p-3">
            <label className="flex items-center gap-2 text-sm font-medium">
              <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={withDeduction} onChange={(e) => setWithDeduction(e.target.checked)} />
              {t.withDeduction}
            </label>
            {withDeduction && (
              <div className="grid gap-3 sm:grid-cols-[8rem_1fr]">
                <Field
                  label={t.pointsLabel}
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={99}
                  required
                  value={points}
                  error={fieldError(err, "points")}
                  onChange={(e) => setPoints(e.target.value)}
                />
                <Field label={t.reasonLabel} hint={t.reasonHint} maxLength={300} value={reason} error={fieldError(err, "reason")} onChange={(e) => setReason(e.target.value)} />
              </div>
            )}
          </fieldset>
        )}
        <FormError>{formError(err, warningFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={pending || !form.team || !form.category}>
            {warning ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function LabeledSelect({
  hint,
  error,
  ...props
}: {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  options: { value: string; label: string }[];
  placeholder?: string;
  disabled?: boolean;
  hint?: string;
  error?: string;
}) {
  return (
    <div className="flex flex-col gap-1">
      <Select {...props} className="w-full" />
      {hint && !error && <p className="text-xs text-muted">{hint}</p>}
      {error && (
        <p role="alert" className="text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  );
}

function DeductionToggle({ points, checked, onChange }: { points: number; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className="flex items-center gap-2 text-sm">
      <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      {t.dropDeduction(points)}
    </label>
  );
}

function RevokeDialog({ warning, onDone }: { warning: Warning; onDone: () => void }) {
  const revoke = useRevokeWarning();
  const toast = useToast();
  const [withDeduction, setWithDeduction] = useState(true);
  return (
    <ConfirmDialog
      title={t.revokeConfirm}
      description={t.revokeHint}
      action={t.revoke}
      tone="primary"
      pending={revoke.isPending}
      error={revoke.error?.message}
      onConfirm={() =>
        revoke.mutate(
          { id: warning.id, withDeduction: warning.deduction !== null && withDeduction },
          {
            onSuccess: () => {
              toast({ title: t.revokedToast, tone: "success" });
              onDone();
            },
          },
        )
      }
    >
      {warning.deduction && <DeductionToggle points={warning.deduction.points} checked={withDeduction} onChange={setWithDeduction} />}
    </ConfirmDialog>
  );
}

function DeleteWarningDialog({ warning, onDone }: { warning: Warning; onDone: () => void }) {
  const remove = useDeleteWarning();
  const toast = useToast();
  const [withDeduction, setWithDeduction] = useState(true);
  return (
    <ConfirmDialog
      title={t.deleteConfirm}
      description={t.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(
          { id: warning.id, withDeduction: warning.deduction !== null && withDeduction },
          {
            onSuccess: () => {
              toast({ title: t.deleted, tone: "success" });
              onDone();
            },
          },
        )
      }
    >
      {warning.deduction && <DeductionToggle points={warning.deduction.points} checked={withDeduction} onChange={setWithDeduction} />}
    </ConfirmDialog>
  );
}

const deductionFields = ["team", "points", "reason"];

function DeductionDialog({ data, deduction, onDone }: { data: Data; deduction?: PointDeduction; onDone: () => void }) {
  const td = t.deductions;
  const create = useCreateDeduction();
  const update = useUpdateDeduction();
  const toast = useToast();
  const initial = { team: deduction ? String(deduction.team.id) : "", points: deduction ? String(deduction.points) : "1", reason: deduction?.reason ?? "" };
  const [form, setForm] = useState(initial);
  const set = (key: keyof typeof initial, value: string) => setForm((f) => ({ ...f, [key]: value }));
  const err = deduction ? update.error : create.error;
  const dirty = form.team !== initial.team || form.points !== initial.points || form.reason !== initial.reason;
  const linked = deduction?.warning != null;
  const save = () => {
    const settings = { team: Number(form.team), points: Number(form.points), reason: form.reason };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (deduction) update.mutate({ id: deduction.id, ...settings }, { onSuccess: done(td.saved) });
    else create.mutate({ season: data.season.id, ...settings }, { onSuccess: done(td.created) });
  };
  return (
    <DialogContent title={deduction ? td.editTitle : td.createTitle} description={deduction ? undefined : td.createIntro} dirty={dirty}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <LabeledSelect
          label={t.teamLabel}
          value={form.team}
          onValueChange={(v) => set("team", v)}
          placeholder={t.pick}
          disabled={linked}
          hint={linked ? td.linkedHint : undefined}
          error={fieldError(err, "team")}
          options={data.teams.map((tm) => ({ value: String(tm.id), label: tm.name }))}
        />
        <Field label={t.pointsLabel} type="number" inputMode="numeric" min={1} max={99} required value={form.points} error={fieldError(err, "points")} onChange={(e) => set("points", e.target.value)} />
        <Field label={t.reasonLabel} hint={t.reasonHint} maxLength={300} value={form.reason} error={fieldError(err, "reason")} onChange={(e) => set("reason", e.target.value)} />
        <FormError>{formError(err, deductionFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={create.isPending || update.isPending || !form.team}>
            {deduction ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteDeductionDialog({ deduction, onDone }: { deduction: PointDeduction; onDone: () => void }) {
  const remove = useDeleteDeduction();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deductions.deleteConfirm(deduction.team.name, deduction.points)}
      description={t.deductions.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(deduction.id, {
          onSuccess: () => {
            toast({ title: t.deductions.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

const categoryFields = ["name", "description", "penalty", "points"];

function CategoryDialog({ category, onDone }: { category?: WarningCategory; onDone: () => void }) {
  const tc = t.categories;
  const create = useCreateCategory();
  const update = useUpdateCategory();
  const toast = useToast();
  const initial = {
    name: category?.name ?? "",
    description: category?.description ?? "",
    penalty: category?.penalty ?? ("warning" as Penalty),
    points: category?.points != null ? String(category.points) : "",
    sortOrder: String(category?.sortOrder ?? 0),
    active: category?.active ?? true,
  };
  const [form, setForm] = useState(initial);
  const set = <K extends keyof typeof initial>(key: K, value: (typeof initial)[K]) => setForm((f) => ({ ...f, [key]: value }));
  const err = category ? update.error : create.error;
  const dirty = (Object.keys(initial) as (keyof typeof initial)[]).some((k) => form[k] !== initial[k]);
  const isDeduction = form.penalty === "point_deduction";
  const save = () => {
    const settings: CategorySettings = {
      name: form.name,
      description: form.description,
      penalty: form.penalty,
      points: isDeduction ? Number(form.points) : null,
      sortOrder: Number(form.sortOrder) || 0,
      active: form.active,
    };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (category) update.mutate({ id: category.id, ...settings }, { onSuccess: done(tc.saved) });
    else create.mutate(settings, { onSuccess: done(tc.created) });
  };
  return (
    <DialogContent title={category ? tc.editTitle(category.name) : tc.createTitle} description={tc.intro} dirty={dirty} className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field label={tc.nameLabel} required maxLength={60} value={form.name} error={fieldError(err, "name")} onChange={(e) => set("name", e.target.value)} />
        <TextArea label={tc.descriptionLabel} maxLength={300} value={form.description} error={fieldError(err, "description")} onChange={(e) => set("description", e.target.value)} />
        <div className="grid gap-4 sm:grid-cols-2">
          <LabeledSelect
            label={tc.penaltyLabel}
            value={form.penalty}
            onValueChange={(v) => set("penalty", v as Penalty)}
            error={fieldError(err, "penalty")}
            options={(["warning", "game_loss", "match_loss", "point_deduction", "disqualification", "team_ban"] as const).map((p) => ({ value: p, label: t.penalties[p] }))}
          />
          {isDeduction && (
            <Field
              label={tc.pointsLabel}
              type="number"
              inputMode="numeric"
              min={1}
              max={99}
              required
              value={form.points}
              error={fieldError(err, "points")}
              onChange={(e) => set("points", e.target.value)}
            />
          )}
        </div>
        <Field label={tc.sortLabel} type="number" inputMode="numeric" value={form.sortOrder} onChange={(e) => set("sortOrder", e.target.value)} />
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={form.active} onChange={(e) => set("active", e.target.checked)} />
          {tc.activeLabel}
        </label>
        <FormError>{formError(err, categoryFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={create.isPending || update.isPending}>
            {category ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteCategoryDialog({ category, onDone }: { category: WarningCategory; onDone: () => void }) {
  const remove = useDeleteCategory();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.categories.deleteConfirm(category.name)}
      description={t.categories.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(category.id, {
          onSuccess: () => {
            toast({ title: t.categories.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
