import { Plus, X } from "lucide-react";
import { useState } from "react";
import {
  useApplyCalendar,
  useCalendarPreview,
  useSeasonCalendar,
  type AdminMatchdays,
  type CalendarPlan,
  type CalendarRequest,
  type SeasonCalendar,
  type SeasonEventKind,
  type WindowChange,
} from "../../api/admin";
import { fieldError, formError } from "../../api/client";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDateTime, formatDay, formatDayRange } from "../../lib/format";
import { Badge, Button, Card, DialogClose, DialogContent, Field, FormError, Query, Select, Skeleton, useToast } from "../../ui";

const t = de.admin.matchdays;
const common = de.admin;

type Sets = AdminMatchdays["sets"];

const kinds: SeasonEventKind[] = ["qualifier", "relegation", "extension", "makeup", "finals"];
const DAY = 86_400_000;

// requestOf rebuilds the request a laid-out calendar came from: its events,
// the first window's start and the length of a window without extensions.
function requestOf(cal: SeasonCalendar): CalendarRequest {
  const laidOut = cal.matchdays.filter((md) => md.reportBy);
  const first = laidOut[0];
  if (first && cal.events.length > 0) {
    const weeks = Math.round((Date.parse(first.dateTo) - Date.parse(first.dateFrom) + DAY) / (7 * DAY));
    const extended = new Set(first.extensions.map((x) => x.from)).size;
    return { start: first.dateFrom, matchdays: laidOut.length, baseWeeks: Math.max(1, weeks - extended), events: cal.events };
  }
  const preset = cal.presets[cal.competitionFormat];
  return preset ?? { start: "", matchdays: cal.matchdays.length || 11, baseWeeks: 3, events: [] };
}

const setLabel = (no: number | null, sets: Sets) => (no == null ? t.noSet : t.set(no, sets.find((s) => s.no === no)?.name));

const count = (windows: WindowChange[], action: WindowChange["action"]) => windows.filter((w) => w.action === action).length;

export function CalendarDialog({ season, sets, onDone }: { season: { id: number; name: string }; sets: Sets; onDone: () => void }) {
  const query = useSeasonCalendar(season.id);
  return (
    <DialogContent title={t.calendarTitle(season.name)} description={t.calendarIntro} className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-3xl">
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(cal) => <CalendarForm season={season.id} cal={cal} sets={sets} onDone={onDone} />}
      </Query>
    </DialogContent>
  );
}

function CalendarForm({ season, cal, sets, onDone }: { season: number; cal: SeasonCalendar; sets: Sets; onDone: () => void }) {
  const [form, setForm] = useState<CalendarRequest>(() => requestOf(cal));
  const [previewed, setPreviewed] = useState<CalendarRequest | null>(null);
  const preview = useCalendarPreview(season, previewed);
  const apply = useApplyCalendar();
  const toast = useToast();
  const preset = cal.presets.dach2027;
  const stale = previewed === null || JSON.stringify(previewed) !== JSON.stringify(form);
  const stranded = preview.data?.windows.some((w) => w.stranded.length > 0) ?? false;
  const suggestsSets = preview.data?.windows.some((w) => w.suggestedSetNo != null) ?? false;
  const err = preview.error ?? apply.error;

  const setEvent = (i: number, patch: Partial<CalendarRequest["events"][number]>) =>
    setForm((f) => ({ ...f, events: f.events.map((e, j) => (j === i ? { ...e, ...patch } : e)) }));
  const save = () =>
    previewed &&
    apply.mutate(
      { season, req: previewed },
      {
        onSuccess: (r) => {
          toast({ title: t.calendarApplied(count(r.windows, "create"), count(r.windows, "update")), tone: "success" });
          onDone();
        },
      },
    );

  return (
    <form className="flex flex-col gap-4" onSubmit={onSubmit(() => setPreviewed(form))}>
      {preset && (
        <Button type="button" variant="secondary" className="self-start" onClick={() => setForm(preset)}>
          {t.presetButton}
        </Button>
      )}
      <div className="grid gap-4 sm:grid-cols-3">
        <Field label={t.startLabel} type="date" required value={form.start} error={fieldError(err, "start")} onChange={(e) => setForm({ ...form, start: e.target.value })} />
        <Field
          label={t.countLabel}
          type="number"
          inputMode="numeric"
          min={1}
          max={99}
          required
          value={String(form.matchdays)}
          error={fieldError(err, "matchdays")}
          onChange={(e) => setForm({ ...form, matchdays: Number(e.target.value) })}
        />
        <Field
          label={t.weeksLabel}
          type="number"
          inputMode="numeric"
          min={1}
          max={8}
          required
          value={String(form.baseWeeks)}
          error={fieldError(err, "baseWeeks")}
          onChange={(e) => setForm({ ...form, baseWeeks: Number(e.target.value) })}
        />
      </div>
      <fieldset className="flex flex-col gap-3">
        <legend className="mb-1 text-sm font-semibold">{t.eventsLegend}</legend>
        {form.events.map((e, i) => (
          <div key={i} className="grid items-end gap-2 sm:grid-cols-[10.5rem_1fr_9rem_9rem_auto]">
            <Select
              label={t.eventKindLabel}
              value={e.kind}
              onValueChange={(v) => setEvent(i, { kind: v as SeasonEventKind })}
              options={kinds.map((k) => ({ value: k, label: t.eventKinds[k] }))}
              className="w-full"
            />
            <Field label={t.eventNameLabel} required maxLength={100} value={e.name} onChange={(x) => setEvent(i, { name: x.target.value })} />
            <Field label={t.eventFromLabel} type="date" required value={e.dateFrom} onChange={(x) => setEvent(i, { dateFrom: x.target.value })} />
            <Field label={t.eventToLabel} type="date" required value={e.dateTo} onChange={(x) => setEvent(i, { dateTo: x.target.value })} />
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t.removeEvent(e.name)}
              onClick={() => setForm((f) => ({ ...f, events: f.events.filter((_, j) => j !== i) }))}
            >
              <X />
            </Button>
          </div>
        ))}
        {fieldError(err, "events") && (
          <p role="alert" className="text-xs text-danger">
            {fieldError(err, "events")}
          </p>
        )}
        <Button
          type="button"
          variant="secondary"
          className="self-start"
          onClick={() => setForm((f) => ({ ...f, events: [...f.events, { kind: "extension", name: "", dateFrom: "", dateTo: "" }] }))}
        >
          <Plus />
          {t.addEvent}
        </Button>
      </fieldset>
      {previewed && !preview.isError && (preview.data ? <PreviewList plan={preview.data} sets={sets} /> : <Skeleton className="h-40" />)}
      {(suggestsSets || form.overrideSets) && (
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="size-4 accent-[var(--accent)]"
            checked={form.overrideSets ?? false}
            onChange={(e) => setForm({ ...form, overrideSets: e.target.checked || undefined })}
          />
          {t.overrideSetsLabel}
        </label>
      )}
      <FormError>{formError(err, ["start", "matchdays", "baseWeeks", "events"])}</FormError>
      <div className="flex justify-end gap-2">
        <DialogClose asChild>
          <Button variant="secondary">{common.cancel}</Button>
        </DialogClose>
        <Button type="submit" variant={stale ? "primary" : "secondary"} disabled={preview.isFetching}>
          {t.preview}
        </Button>
        <Button
          type="button"
          onClick={save}
          disabled={stale || !preview.data || preview.isFetching || apply.isPending || stranded || (!preview.data.eventsChanged && preview.data.windows.every((w) => w.action === "same"))}
        >
          {t.apply}
        </Button>
      </div>
    </form>
  );
}

function PreviewList({ plan, sets }: { plan: CalendarPlan; sets: Sets }) {
  const windows = plan.windows;
  const stranded = windows.reduce((n, w) => n + w.stranded.length, 0);
  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm">{t.calendarSummary(count(windows, "create"), count(windows, "update"), plan.eventsChanged)}</p>
      {stranded > 0 && (
        <p role="alert" className="text-sm text-danger">
          {t.strandedSummary(stranded)}
        </p>
      )}
      <Card className="overflow-hidden">
        <ul className="divide-y divide-border">
          {windows.map((w) => (
            <li key={w.no} className="flex flex-col gap-1 px-4 py-3 text-sm sm:flex-row sm:items-baseline sm:gap-4">
              <div className="flex flex-wrap items-center gap-2 font-medium sm:w-48 sm:shrink-0">
                {t.name(w.no)}
                <Badge tone={w.action === "create" ? "accent" : w.action === "update" ? "warning" : undefined}>{t.actions[w.action]}</Badge>
                {w.started && <Badge tone="steel">{t.started}</Badge>}
              </div>
              <div className="flex flex-col gap-0.5">
                <span>
                  <Diff from={w.from && formatDayRange(w.from.dateFrom || null, w.from.dateTo || null)} to={formatDayRange(w.to.dateFrom, w.to.dateTo)} />
                  <span className="text-muted"> · {t.weeks(w.weeks)}</span>
                </span>
                <span className="text-xs text-muted">
                  {t.reportBy(formatDay(w.reportBy) ?? w.reportBy)}
                  {w.extensions.length > 0 && ` · ${t.extendedBy([...new Set(w.extensions.map((x) => x.name))].join(", "))}`}
                </span>
                <span className="text-xs text-muted">
                  <Diff from={w.from && setLabel(w.from.setNo, sets)} to={setLabel(w.to.setNo, sets)} />
                  {w.suggestedSetNo != null && w.suggestedSetNo !== w.to.setNo && ` · ${t.suggestedSet(setLabel(w.suggestedSetNo, sets))}`}
                </span>
                {w.stranded.map((m) => (
                  <span key={m.id} className="text-xs text-danger">
                    {t.stranded(m.teamA, m.teamB, formatDateTime(m.scheduledAt) ?? m.scheduledAt)}
                  </span>
                ))}
              </div>
            </li>
          ))}
        </ul>
      </Card>
    </div>
  );
}

function Diff({ from, to }: { from: string | null | undefined; to: string | null }) {
  if (from == null || from === to) return <>{to ?? "–"}</>;
  return (
    <>
      <s className="text-muted">{from}</s> → {to ?? "–"}
    </>
  );
}
