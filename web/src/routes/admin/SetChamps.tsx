import { Plus } from "lucide-react";
import { useState, type ComponentProps } from "react";
import { fieldError, formError } from "../../api/client";
import {
  useAdminSetChamps,
  useCreateSetChampsEvent,
  useDeleteSetChampsEvent,
  useImportSetChamps,
  useSaveSetChampsPoints,
  useUpdateSetChampsEvent,
  type ImportResult,
  type SetChampsEvent,
  type SetChampsEventInput,
} from "../../api/setChamps";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { formatShortDay } from "../../lib/format";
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
  Skeleton,
  TD,
  TH,
  TR,
  useToast,
  type BadgeTone,
} from "../../ui";

const t = de.admin.setChampsAdmin;
const common = de.admin;

type Dialogs = { create: void; edit: SetChampsEvent; delete: SetChampsEvent };

// SetChamps is /admin/set-champs: the stores' set championships with their
// top 8, the points per place for the ranking, and a bulk import.
export default function SetChamps() {
  const query = useAdminSetChamps();
  const dialog = useDialog<Dialogs>();
  return (
    <div className="flex flex-col gap-6">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <section aria-labelledby="sc-events" className="flex flex-col gap-3">
              <div className="flex flex-wrap items-end justify-between gap-3">
                <h2 id="sc-events" className="text-xl">
                  {t.eventsTitle}
                </h2>
                <Button onClick={() => dialog.open("create")}>
                  <Plus />
                  {t.add}
                </Button>
              </div>
              {data.events.length === 0 ? (
                <EmptyState title={t.empty} />
              ) : (
                <AdminTable
                  head={
                    <>
                      <TH align="left">{t.eventCol}</TH>
                      <TH align="left" className="max-sm:hidden">
                        {t.dateCol}
                      </TH>
                      <TH className="max-sm:hidden">{t.setCol}</TH>
                      <TH align="left">{t.top8Col}</TH>
                    </>
                  }
                >
                  <tbody>
                    {data.events.map((e) => (
                      <TR key={e.id}>
                        <TD align="left" wrap>
                          <div className="font-medium">{e.name}</div>
                          <div className="text-xs text-muted">
                            {[e.storeName, e.city].filter(Boolean).join(", ")}
                            <span className="sm:hidden">
                              {" "}
                              · {formatShortDay(e.eventDate)} · {t.setCol} {e.setNumber}
                            </span>
                          </div>
                        </TD>
                        <TD align="left" className="text-sm tabular-nums max-sm:hidden">
                          {formatShortDay(e.eventDate)}
                        </TD>
                        <TD className="tabular-nums max-sm:hidden">{e.setNumber}</TD>
                        <TD align="left" wrap className="text-sm">
                          {e.top8.length === 0 ? <span className="text-muted">–</span> : (e.winnerGamertag ?? e.winnerName)}
                          {e.top8.length > 0 && <span className="text-xs text-muted"> ({e.top8.length})</span>}
                        </TD>
                        <TD>
                          <RowMenu label={common.actionsFor(e.name)}>
                            <DropdownMenuItem onSelect={() => dialog.open("edit", e)}>{common.edit}</DropdownMenuItem>
                            <DropdownMenuSeparator />
                            <DangerItem onSelect={() => dialog.open("delete", e)}>{common.delete}</DangerItem>
                          </RowMenu>
                        </TD>
                      </TR>
                    ))}
                  </tbody>
                </AdminTable>
              )}
            </section>
            <PointsCard key={data.points.join(",")} points={data.points} />
            <ImportCard />
          </>
        )}
      </Query>
      <DialogSwitch
        dialog={dialog}
        views={{
          create: () => <EventDialog onDone={dialog.close} />,
          edit: (e) => <EventDialog event={e} onDone={dialog.close} />,
          delete: (e) => <DeleteDialog event={e} onDone={dialog.close} />,
        }}
      />
    </div>
  );
}

type Row = { playerName: string; gamertag: string; wins: string; losses: string; draws: string };
type Form = {
  setNumber: string;
  name: string;
  eventDate: string;
  storeName: string;
  city: string;
  region: string;
  country: string;
  playerCount: string;
  eventUrl: string;
  rows: Row[];
};

const places = [1, 2, 3, 4, 5, 6, 7, 8];
const num = (n: number | null) => (n == null ? "" : String(n));
const optNum = (s: string) => (s.trim() === "" ? null : Number(s));

function toForm(e?: SetChampsEvent): Form {
  return {
    setNumber: e ? String(e.setNumber) : "",
    name: e?.name ?? "",
    eventDate: e?.eventDate ?? "",
    storeName: e?.storeName ?? "",
    city: e?.city ?? "",
    region: e?.region ?? "",
    country: e?.country ?? "DE",
    playerCount: num(e?.playerCount ?? null),
    eventUrl: e?.eventUrl ?? "",
    rows: places.map((place) => {
      const p = e?.top8.find((x) => x.place === place);
      return { playerName: p?.playerName ?? "", gamertag: p?.gamertag ?? "", wins: num(p?.wins ?? null), losses: num(p?.losses ?? null), draws: num(p?.draws ?? null) };
    }),
  };
}

function toInput(f: Form, e?: SetChampsEvent): SetChampsEventInput {
  const top8 = f.rows
    .map((r, i) => ({ place: i + 1, playerName: r.playerName, gamertag: r.gamertag.trim() || null, wins: optNum(r.wins), losses: optNum(r.losses), draws: optNum(r.draws) }))
    .filter((p) => p.playerName.trim() !== "" || p.gamertag);
  return {
    setNumber: Number(f.setNumber),
    name: f.name,
    eventDate: f.eventDate,
    storeName: f.storeName || null,
    city: f.city || null,
    region: f.region || null,
    country: f.country,
    playerCount: optNum(f.playerCount),
    topCutSize: e?.topCutSize ?? null,
    eventUrl: f.eventUrl || null,
    sourceId: e?.sourceId ?? null,
    top8,
  };
}

const eventFields = ["setNumber", "name", "eventDate", "storeName", "city", "region", "country", "playerCount", "eventUrl"];

function Cell({ className, ...props }: ComponentProps<"input"> & { "aria-label": string }) {
  return (
    <input
      className={cn(
        "h-10 w-full min-w-0 rounded-lg border border-border bg-surface px-2 text-sm hover:bg-surface-2 focus-visible:border-accent focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-accent/15",
        className,
      )}
      {...props}
    />
  );
}

function EventDialog({ event, onDone }: { event?: SetChampsEvent; onDone: () => void }) {
  const create = useCreateSetChampsEvent();
  const update = useUpdateSetChampsEvent();
  const toast = useToast();
  const [initial] = useState(() => toForm(event));
  const [form, setForm] = useState(initial);
  const err = event ? update.error : create.error;
  const pending = create.isPending || update.isPending;
  const dirty = JSON.stringify(form) !== JSON.stringify(initial);
  const set = (key: Exclude<keyof Form, "rows">) => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [key]: e.target.value }));
  const setRow = (i: number, key: keyof Row) => (e: { target: { value: string } }) =>
    setForm((f) => ({ ...f, rows: f.rows.map((r, j) => (j === i ? { ...r, [key]: e.target.value } : r)) }));

  const save = () => {
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    const input = toInput(form, event);
    if (event) update.mutate({ id: event.id, ...input }, { onSuccess: done(t.saved) });
    else create.mutate(input, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent title={event ? t.editTitle : t.createTitle} description={t.dialogIntro} dirty={dirty} className="max-h-[calc(100dvh-2rem)] max-w-3xl overflow-y-auto">
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <div className="grid gap-4 sm:grid-cols-[1fr_8rem_10rem]">
          <Field label={t.nameLabel} required maxLength={120} value={form.name} error={fieldError(err, "name")} onChange={set("name")} />
          <Field label={t.setLabel} type="number" inputMode="numeric" min={1} max={999} required value={form.setNumber} error={fieldError(err, "setNumber")} onChange={set("setNumber")} />
          <Field label={t.dateLabel} type="date" required value={form.eventDate} error={fieldError(err, "eventDate")} onChange={set("eventDate")} />
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.storeLabel} maxLength={120} value={form.storeName} error={fieldError(err, "storeName")} onChange={set("storeName")} />
          <Field label={t.cityLabel} maxLength={120} value={form.city} error={fieldError(err, "city")} onChange={set("city")} />
        </div>
        <div className="grid gap-4 sm:grid-cols-[1fr_8rem_8rem]">
          <Field label={t.regionLabel} maxLength={120} value={form.region} error={fieldError(err, "region")} onChange={set("region")} />
          <Field label={t.countryLabel} maxLength={2} required value={form.country} error={fieldError(err, "country")} onChange={set("country")} />
          <Field label={t.playersLabel} type="number" inputMode="numeric" min={0} value={form.playerCount} error={fieldError(err, "playerCount")} onChange={set("playerCount")} />
        </div>
        <Field label={t.urlLabel} type="url" inputMode="url" placeholder="https://" value={form.eventUrl} error={fieldError(err, "eventUrl")} onChange={set("eventUrl")} />
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 text-sm font-medium">{t.top8Title}</legend>
          <div aria-hidden className="grid grid-cols-[1.5rem_1fr_1fr] gap-2 text-xs text-muted sm:grid-cols-[1.5rem_1fr_1fr_3.5rem_3.5rem_3.5rem]">
            <span>#</span>
            <span>{t.nameShort}</span>
            <span>{t.tagShort}</span>
            <span className="max-sm:hidden">{t.winsShort}</span>
            <span className="max-sm:hidden">{t.lossesShort}</span>
            <span className="max-sm:hidden">{t.drawsShort}</span>
          </div>
          {form.rows.map((r, i) => (
            <div key={i} className="grid grid-cols-[1.5rem_1fr_1fr] items-center gap-2 sm:grid-cols-[1.5rem_1fr_1fr_3.5rem_3.5rem_3.5rem]">
              <span className="text-sm tabular-nums text-muted">{i + 1}</span>
              <Cell aria-label={t.placeName(i + 1)} maxLength={120} value={r.playerName} onChange={setRow(i, "playerName")} />
              <Cell aria-label={t.placeTag(i + 1)} maxLength={120} value={r.gamertag} onChange={setRow(i, "gamertag")} />
              <div className="col-span-3 grid grid-cols-[1.5rem_1fr_1fr_1fr] gap-2 sm:contents">
                <span className="sm:hidden" />
                <Cell aria-label={t.placeWins(i + 1)} type="number" inputMode="numeric" min={0} value={r.wins} onChange={setRow(i, "wins")} />
                <Cell aria-label={t.placeLosses(i + 1)} type="number" inputMode="numeric" min={0} value={r.losses} onChange={setRow(i, "losses")} />
                <Cell aria-label={t.placeDraws(i + 1)} type="number" inputMode="numeric" min={0} value={r.draws} onChange={setRow(i, "draws")} />
              </div>
            </div>
          ))}
          {fieldError(err, "top8") && (
            <p role="alert" className="text-xs text-danger">
              {fieldError(err, "top8")}
            </p>
          )}
        </fieldset>
        <FormError>{formError(err, [...eventFields, "top8"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={pending}>
            {event ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteDialog({ event, onDone }: { event: SetChampsEvent; onDone: () => void }) {
  const remove = useDeleteSetChampsEvent();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteConfirm(event.name)}
      description={t.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(event.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function PointsCard({ points }: { points: number[] }) {
  const save = useSaveSetChampsPoints();
  const toast = useToast();
  const [values, setValues] = useState(() => points.map(String));
  const err = save.error;
  return (
    <section aria-labelledby="sc-points">
      <Card>
        <CardBody className="flex flex-col gap-3">
          <h2 id="sc-points" className="text-xl">
            {t.pointsTitle}
          </h2>
          <p className="text-sm text-muted">{t.pointsIntro}</p>
          <form
            className="flex flex-col gap-3"
            onSubmit={onSubmit(() => save.mutate(values.map(Number), { onSuccess: () => toast({ title: t.pointsSaved, tone: "success" }) }))}
          >
            <div className="grid grid-cols-4 gap-3 sm:grid-cols-8">
              {values.map((v, i) => (
                <Field
                  key={i}
                  label={t.pointsLabel(i + 1)}
                  type="number"
                  inputMode="numeric"
                  min={0}
                  max={1000}
                  required
                  value={v}
                  onChange={(e) => setValues((vs) => vs.map((x, j) => (j === i ? e.target.value : x)))}
                />
              ))}
            </div>
            <FormError>{err?.message}</FormError>
            <div>
              <Button type="submit" variant="secondary" disabled={save.isPending}>
                {t.pointsSave}
              </Button>
            </div>
          </form>
        </CardBody>
      </Card>
    </section>
  );
}

const actionTones: Record<ImportResult["items"][number]["action"], BadgeTone> = { create: "success", update: "warning", same: "neutral" };

function ImportCard() {
  const run = useImportSetChamps();
  const toast = useToast();
  const [text, setText] = useState("");
  const [result, setResult] = useState<ImportResult | null>(null);
  const go = (save: boolean) =>
    run.mutate(
      { text, save },
      {
        onSuccess: (r) => {
          setResult(r);
          if (!r.saved) return;
          const n = r.items.filter((i) => i.action !== "same").length;
          toast({ title: n === 0 ? t.importNothing : t.importSaved(n), tone: "success" });
          setText("");
          setResult(null);
        },
      },
    );
  const ready = result !== null && result.errors.length === 0 && result.items.length > 0;
  return (
    <section aria-labelledby="sc-import">
      <Card>
        <CardBody className="flex flex-col gap-3">
          <h2 id="sc-import" className="text-xl">
            {t.importTitle}
          </h2>
          <p className="max-w-prose text-sm text-muted">{t.importIntro}</p>
          <TextArea
            label={t.importLabel}
            rows={8}
            className="font-mono text-sm"
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setResult(null);
            }}
          />
          <FormError>{run.error?.message}</FormError>
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" disabled={run.isPending || text.trim() === ""} onClick={() => go(false)}>
              {t.check}
            </Button>
            <Button disabled={run.isPending || !ready} onClick={() => go(true)}>
              {t.importSave}
            </Button>
          </div>
          {result && result.errors.length > 0 && (
            <div role="alert" className="flex flex-col gap-1">
              <h3 className="text-base font-semibold">{t.errorsTitle}</h3>
              <ul className="flex flex-col gap-1 text-sm text-danger">
                {result.errors.map((e, i) => (
                  <li key={i}>
                    <span className="font-medium">{t.errorLine(e.line)}:</span> {e.message}
                  </li>
                ))}
              </ul>
            </div>
          )}
          {result && result.items.length > 0 && (
            <div className="flex flex-col gap-2">
              <h3 className="text-base font-semibold">{t.previewTitle}</h3>
              <ul className="flex flex-col divide-y divide-border text-sm">
                {result.items.map((item, i) => (
                  <li key={i} className="flex flex-wrap items-center gap-2 py-2">
                    <Badge tone={actionTones[item.action]}>{t.actions[item.action]}</Badge>
                    <span className="font-medium">{item.event.name}</span>
                    <span className="text-muted tabular-nums">
                      {formatShortDay(item.event.eventDate)} · {t.setCol} {item.event.setNumber}
                    </span>
                    <span className="text-muted">{item.before ? t.changes(item.before.top8.length, item.event.top8.length) : `${t.top8Col}: ${item.event.top8.length}`}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </CardBody>
      </Card>
    </section>
  );
}
