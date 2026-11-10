import { CalendarPlus, Plus, Store as StoreIcon, X } from "lucide-react";
import { useId, useMemo, useState, type ReactNode } from "react";
import { useSearchParams } from "react-router";
import { useAdminPlayers } from "../../api/admin";
import {
  useAdminCalendar,
  useAdminCommunity,
  useAdminEvent,
  useCreateCalendarEntry,
  useCreateEvent,
  useCreateStore,
  useDeleteCalendarEntry,
  useDeleteEvent,
  useDeleteStore,
  useEraseCommunityPlayer,
  useSaveResults,
  useUpdateCalendarEntry,
  useUpdateCommunityPlayer,
  useUpdateEvent,
  useUpdateStore,
  type AdminCommunity,
  type AdminCommunityPlayer,
  type AdminEvent,
  type AdminStore,
  type CalendarEntry,
  type CalendarKind,
  type ResultRow,
} from "../../api/adminCommunity";
import { fieldError, formError } from "../../api/client";
import type { CategoryKey } from "../../api/community";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { CategoryBadge } from "../../features/community/parts";
import { parseResults } from "../../features/community/parseResults";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { fold } from "../../lib/fold";
import { formatDayRange, formatMatchDate, localInBerlin } from "../../lib/format";
import {
  Badge,
  Button,
  Combobox,
  DialogCancel,
  DialogContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  EmptyState,
  Field,
  FormError,
  Query,
  SearchField,
  Select,
  Skeleton,
  Table,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  TD,
  TH,
  TR,
  useToast,
} from "../../ui";

const t = de.admin.community;
const common = de.admin;

type View = "events" | "stores" | "players" | "calendar";
const views: Record<View, string> = { events: "events", stores: "laeden", players: "personen", calendar: "termine" };

type Dialogs = {
  createStore: void;
  editStore: AdminStore;
  deleteStore: AdminStore;
  createEvent: void;
  editEvent: AdminEvent;
  deleteEvent: AdminEvent;
  results: AdminEvent;
  editPlayer: AdminCommunityPlayer;
  erasePlayer: AdminCommunityPlayer;
  createEntry: void;
  editEntry: CalendarEntry;
  deleteEntry: CalendarEntry;
};

export default function Community() {
  const [params, setParams] = useSearchParams();
  const view = (Object.keys(views) as View[]).find((v) => views[v] === params.get("ansicht")) ?? "events";
  const setView = (v: string) => {
    const next = new URLSearchParams(params);
    if (v === "events") next.delete("ansicht");
    else next.set("ansicht", views[v as View]);
    setParams(next, { replace: true });
  };
  const query = useAdminCommunity();
  const dialog = useDialog<Dialogs>();
  const stores = query.data?.stores ?? [];
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Tabs value={view} onValueChange={setView}>
        <TabsList aria-label={t.tabsLabel} className="w-full sm:w-auto">
          {(Object.keys(views) as View[]).map((v) => (
            <TabsTrigger key={v} value={v} className="flex-1">
              {t.tabs[v]}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value="events">
          <Query query={query} loading={<Skeleton className="h-64" />}>
            {(d) => <Events data={d} dialog={dialog} />}
          </Query>
        </TabsContent>
        <TabsContent value="stores">
          <Query query={query} loading={<Skeleton className="h-64" />}>
            {(d) => <Stores data={d} dialog={dialog} />}
          </Query>
        </TabsContent>
        <TabsContent value="players">
          <Query query={query} loading={<Skeleton className="h-64" />}>
            {(d) => <Players data={d} dialog={dialog} />}
          </Query>
        </TabsContent>
        <TabsContent value="calendar">
          <Calendar dialog={dialog} />
        </TabsContent>
      </Tabs>
      <DialogSwitch
        dialog={dialog}
        views={{
          createStore: () => <StoreDialog onDone={dialog.close} />,
          editStore: (s) => <StoreDialog store={s} onDone={dialog.close} />,
          deleteStore: (s) => <DeleteStoreDialog store={s} onDone={dialog.close} />,
          createEvent: () => <EventDialog stores={stores} onDone={dialog.close} />,
          editEvent: (e) => <EventDialog stores={stores} event={e} onDone={dialog.close} />,
          deleteEvent: (e) => <DeleteEventDialog event={e} onDone={dialog.close} />,
          results: (e) => <ResultsDialog event={e} onDone={dialog.close} />,
          editPlayer: (p) => <PlayerDialog player={p} onDone={dialog.close} />,
          erasePlayer: (p) => <ErasePlayerDialog player={p} onDone={dialog.close} />,
          createEntry: () => <EntryDialog onDone={dialog.close} />,
          editEntry: (e) => <EntryDialog entry={e} onDone={dialog.close} />,
          deleteEntry: (e) => <DeleteEntryDialog entry={e} onDone={dialog.close} />,
        }}
      />
    </div>
  );
}

function Toolbar({ children }: { children: ReactNode }) {
  return <div className="mb-3 flex flex-wrap items-end justify-between gap-3">{children}</div>;
}

const optional = (s: string) => (s.trim() === "" ? null : s.trim());
const optionalNumber = (s: string) => (s.trim() === "" ? null : Number(s.replace(",", ".")));

function useForm<F extends Record<string, string | boolean>>(initial: F) {
  const [form, setForm] = useState(initial);
  const set = (key: keyof F) => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [key]: e.target.value }));
  const dirty = (Object.keys(initial) as (keyof F)[]).some((k) => form[k] !== initial[k]);
  return { form, setForm, set, dirty };
}

function done(toast: ReturnType<typeof useToast>, title: string, onDone: () => void) {
  return () => {
    toast({ title, tone: "success" });
    onDone();
  };
}

function Events({ data, dialog }: { data: AdminCommunity; dialog: DialogControl<Dialogs> }) {
  const e = t.events;
  const storeName = new Map(data.stores.map((s) => [s.id, `${s.name} (${s.city})`]));
  return (
    <>
      <Toolbar>
        <span className="text-sm text-muted">{data.stores.length === 0 ? e.needStore : ""}</span>
        <Button onClick={() => dialog.open("createEvent")} disabled={data.stores.length === 0}>
          <Plus />
          {e.add}
        </Button>
      </Toolbar>
      {data.events.length === 0 ? (
        <EmptyState title={e.empty} />
      ) : (
        <AdminTable
          head={
            <>
              <TH align="left">{e.dateCol}</TH>
              <TH align="left">{e.nameCol}</TH>
              <TH align="left" className="max-sm:hidden">
                {e.categoryCol}
              </TH>
              <TH>{e.resultsCol}</TH>
            </>
          }
        >
          <tbody>
            {data.events.map((ev) => (
              <TR key={ev.id}>
                <TD align="left" className="text-sm">
                  {formatMatchDate(ev.startsAt)}
                </TD>
                <TD align="left" wrap>
                  <div className="font-medium">{ev.name}</div>
                  <div className="text-xs text-muted">{storeName.get(ev.storeId)}</div>
                  {!ev.counted && <Badge tone="steel">{e.notCounted}</Badge>}
                </TD>
                <TD align="left" className="max-sm:hidden">
                  <CategoryBadge category={ev.category} />
                </TD>
                <TD className="text-sm">{e.results(ev.results)}</TD>
                <TD>
                  <RowMenu label={e.actions(ev.name)}>
                    <DropdownMenuItem onSelect={() => dialog.open("results", ev)}>{e.enterResults}</DropdownMenuItem>
                    <DropdownMenuItem onSelect={() => dialog.open("editEvent", ev)}>{common.edit}</DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DangerItem onSelect={() => dialog.open("deleteEvent", ev)}>{common.delete}</DangerItem>
                  </RowMenu>
                </TD>
              </TR>
            ))}
          </tbody>
        </AdminTable>
      )}
    </>
  );
}

const categoryKeys: CategoryKey[] = ["locals", "setchamps", "major", "dlc", "euro", "worlds"];
const eventFields = ["storeId", "name", "startsAt", "category", "format", "capacity", "signupUrl", "excludedReason"];

function EventDialog({ stores, event, onDone }: { stores: AdminStore[]; event?: AdminEvent; onDone: () => void }) {
  const e = t.events;
  const create = useCreateEvent();
  const update = useUpdateEvent();
  const toast = useToast();
  const { form, setForm, set, dirty } = useForm({
    storeId: String(event?.storeId ?? stores[0]?.id ?? ""),
    name: event?.name ?? "",
    startsAt: event ? localInBerlin(event.startsAt) : "",
    category: event?.category ?? "locals",
    format: event?.format ?? "",
    capacity: event?.capacity != null ? String(event.capacity) : "",
    signupUrl: event?.signupUrl ?? "",
    counted: event?.counted ?? true,
    excludedReason: event?.excludedReason ?? "",
  });
  const err = event ? update.error : create.error;
  const save = () => {
    const settings = {
      storeId: Number(form.storeId),
      name: form.name.trim(),
      startsAt: form.startsAt,
      category: form.category as CategoryKey,
      format: optional(form.format),
      capacity: optionalNumber(form.capacity),
      signupUrl: optional(form.signupUrl),
      counted: form.counted,
      excludedReason: form.counted ? null : optional(form.excludedReason),
    };
    if (event) update.mutate({ id: event.id, ...settings }, { onSuccess: done(toast, e.saved, onDone) });
    else create.mutate(settings, { onSuccess: done(toast, e.created, onDone) });
  };
  return (
    <DialogContent title={event ? e.editTitle : e.createTitle} dirty={dirty} className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Select
          label={e.store}
          value={form.storeId}
          onValueChange={(v) => setForm((f) => ({ ...f, storeId: v }))}
          options={stores.map((s) => ({ value: String(s.id), label: `${s.name} (${s.city})` }))}
        />
        {fieldError(err, "storeId") && <p className="text-xs text-danger">{fieldError(err, "storeId")}</p>}
        <Field label={e.name} required maxLength={120} value={form.name} error={fieldError(err, "name")} onChange={set("name")} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={e.startsAt} type="datetime-local" required hint={e.startsAtHint} value={form.startsAt} error={fieldError(err, "startsAt")} onChange={set("startsAt")} />
          <Select
            label={e.category}
            value={form.category}
            onValueChange={(v) => setForm((f) => ({ ...f, category: v as CategoryKey }))}
            options={categoryKeys.map((k) => ({ value: k, label: de.community.categories[k] }))}
          />
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={e.format} maxLength={60} value={form.format} error={fieldError(err, "format")} onChange={set("format")} />
          <Field label={e.capacity} type="number" inputMode="numeric" min={1} max={10000} value={form.capacity} error={fieldError(err, "capacity")} onChange={set("capacity")} />
        </div>
        <Field label={e.signupUrl} type="url" placeholder="https://" value={form.signupUrl} error={fieldError(err, "signupUrl")} onChange={set("signupUrl")} />
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-5 accent-[var(--accent)]" checked={form.counted} onChange={(x) => setForm((f) => ({ ...f, counted: x.target.checked }))} />
          {e.counted}
        </label>
        {!form.counted && (
          <Field label={e.excludedReason} maxLength={200} value={form.excludedReason} error={fieldError(err, "excludedReason")} onChange={set("excludedReason")} />
        )}
        <FormError>{formError(err, eventFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={create.isPending || update.isPending}>
            {event ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteEventDialog({ event, onDone }: { event: AdminEvent; onDone: () => void }) {
  const remove = useDeleteEvent();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.events.deleteConfirm(event.name)}
      description={t.events.deleteHint(event.results)}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() => remove.mutate(event.id, { onSuccess: done(toast, t.events.deleted, onDone) })}
    />
  );
}

function ResultsDialog({ event, onDone }: { event: AdminEvent; onDone: () => void }) {
  const query = useAdminEvent(event.id);
  return (
    <DialogContent title={t.results.title(event.name)} description={t.results.intro} className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-2xl">
      <Query query={query} loading={<Skeleton className="h-40" />}>
        {(d) => <ResultsEditor event={event} initial={d.results} onDone={onDone} />}
      </Query>
    </DialogContent>
  );
}

function ResultsEditor({ event, initial, onDone }: { event: AdminEvent; initial: ResultRow[]; onDone: () => void }) {
  const r = t.results;
  const save = useSaveResults();
  const toast = useToast();
  const [rows, setRows] = useState(initial);
  const [text, setText] = useState("");
  const [errors, setErrors] = useState<string[]>([]);
  const pasteId = useId();
  // Erased players' results stay through every save, so pasting or clearing keeps them.
  const kept = initial.filter((row) => row.erased);
  const read = () => {
    const parsed = parseResults(text);
    setErrors(parsed.errors);
    if (parsed.rows.length > 0) {
      setRows([...kept, ...parsed.rows].sort((a, b) => a.place - b.place));
      if (parsed.errors.length === 0) setText("");
    }
  };
  const err = save.error;
  return (
    <div className="flex flex-col gap-4">
      <TextArea
        label={r.paste}
        value={text}
        placeholder={r.placeholder}
        rows={5}
        className="font-mono text-sm"
        onChange={(e) => setText(e.target.value)}
        aria-describedby={errors.length > 0 ? pasteId : undefined}
      />
      {errors.length > 0 && (
        <ul id={pasteId} role="alert" className="text-xs text-danger">
          {errors.slice(0, 8).map((x) => (
            <li key={x}>{x}</li>
          ))}
        </ul>
      )}
      <div className="flex flex-wrap justify-between gap-2">
        <Button variant="secondary" size="sm" disabled={rows.length === kept.length} onClick={() => setRows(kept)}>
          {r.clear}
        </Button>
        <Button variant="secondary" size="sm" disabled={!text.trim()} onClick={read}>
          {r.read}
        </Button>
      </div>
      <p aria-live="polite" className="text-sm text-muted">
        {rows.length === 0 ? r.empty : r.preview(rows.length)}
      </p>
      {rows.length > 0 && (
        <Table>
          <thead>
            <tr>
              <TH>{r.placeCol}</TH>
              <TH align="left">{r.nameCol}</TH>
              <TH>{r.recordCol}</TH>
              <TH>{r.pointsCol}</TH>
              <TH>
                <span className="sr-only">{common.actionsCol}</span>
              </TH>
            </tr>
          </thead>
          <tbody>
            {rows.map((row, i) => (
              <TR key={`${row.name}-${i}`}>
                <TD>{row.place}</TD>
                <TD align="left" wrap>
                  <span className={row.erased ? "text-muted" : undefined}>{row.name}</span>
                  {row.erased && <Badge className="ml-2">{t.players.erased}</Badge>}
                </TD>
                <TD>{de.community.record(row.wins, row.losses, row.draws)}</TD>
                <TD>{row.points ?? 3 * row.wins + row.draws}</TD>
                <TD>
                  {!row.erased && (
                    <Button variant="ghost" size="icon" aria-label={r.remove(row.name)} onClick={() => setRows((list) => list.filter((_, j) => j !== i))}>
                      <X />
                    </Button>
                  )}
                </TD>
              </TR>
            ))}
          </tbody>
        </Table>
      )}
      <p className="text-xs text-muted">{r.replaceHint}</p>
      <FormError>{err?.message}</FormError>
      <div className="flex justify-end gap-2">
        <DialogCancel>{common.cancel}</DialogCancel>
        <Button disabled={save.isPending} onClick={() => save.mutate({ id: event.id, results: rows.filter((row) => !row.erased) }, { onSuccess: done(toast, r.saved, onDone) })}>
          {r.save}
        </Button>
      </div>
    </div>
  );
}

function Stores({ data, dialog }: { data: AdminCommunity; dialog: DialogControl<Dialogs> }) {
  const s = t.stores;
  return (
    <>
      <Toolbar>
        <span />
        <Button onClick={() => dialog.open("createStore")}>
          <StoreIcon />
          {s.add}
        </Button>
      </Toolbar>
      {data.stores.length === 0 ? (
        <EmptyState title={s.empty} />
      ) : (
        <AdminTable
          head={
            <>
              <TH align="left">{s.nameCol}</TH>
              <TH align="left" className="max-sm:hidden">
                {s.mapCol}
              </TH>
              <TH>{s.eventsCol}</TH>
            </>
          }
        >
          <tbody>
            {data.stores.map((st) => (
              <TR key={st.id}>
                <TD align="left" wrap>
                  <div className="font-medium">{st.name}</div>
                  <div className="text-xs text-muted">{[st.address, st.city, st.state].filter(Boolean).join(" · ")}</div>
                </TD>
                <TD align="left" className="text-sm max-sm:hidden">
                  {st.lat !== null ? s.onMap : <span className="text-muted">{s.notOnMap}</span>}
                </TD>
                <TD>{st.events}</TD>
                <TD>
                  <RowMenu label={s.actions(st.name)}>
                    <DropdownMenuItem onSelect={() => dialog.open("editStore", st)}>{common.edit}</DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DangerItem blocked={st.events > 0 ? s.deleteBlocked : undefined} onSelect={() => dialog.open("deleteStore", st)}>
                      {common.delete}
                    </DangerItem>
                  </RowMenu>
                </TD>
              </TR>
            ))}
          </tbody>
        </AdminTable>
      )}
    </>
  );
}

const storeFields = ["name", "address", "city", "state", "lat", "lng", "website"];

function StoreDialog({ store, onDone }: { store?: AdminStore; onDone: () => void }) {
  const s = t.stores;
  const create = useCreateStore();
  const update = useUpdateStore();
  const toast = useToast();
  const { form, set, dirty } = useForm({
    name: store?.name ?? "",
    address: store?.address ?? "",
    city: store?.city ?? "",
    state: store?.state ?? "",
    lat: store?.lat != null ? String(store.lat) : "",
    lng: store?.lng != null ? String(store.lng) : "",
    website: store?.website ?? "",
  });
  const err = store ? update.error : create.error;
  const save = () => {
    const settings = {
      name: form.name.trim(),
      address: optional(form.address),
      city: form.city.trim(),
      state: optional(form.state),
      lat: optionalNumber(form.lat),
      lng: optionalNumber(form.lng),
      website: optional(form.website),
    };
    if (store) update.mutate({ id: store.id, ...settings }, { onSuccess: done(toast, s.saved, onDone) });
    else create.mutate(settings, { onSuccess: done(toast, s.created, onDone) });
  };
  return (
    <DialogContent title={store ? s.editTitle : s.createTitle} description={s.hint} dirty={dirty} className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field label={s.name} required maxLength={120} value={form.name} error={fieldError(err, "name")} onChange={set("name")} />
        <Field label={s.address} maxLength={200} value={form.address} error={fieldError(err, "address")} onChange={set("address")} />
        <div className="grid gap-4 sm:grid-cols-[2fr_1fr]">
          <Field label={s.city} required maxLength={80} value={form.city} error={fieldError(err, "city")} onChange={set("city")} />
          <Field label={s.state} hint={s.stateHint} maxLength={8} value={form.state} error={fieldError(err, "state")} onChange={set("state")} />
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={s.lat} inputMode="decimal" value={form.lat} error={fieldError(err, "lat")} onChange={set("lat")} />
          <Field label={s.lng} inputMode="decimal" value={form.lng} error={fieldError(err, "lng")} onChange={set("lng")} />
        </div>
        <Field label={s.website} type="url" placeholder="https://" value={form.website} error={fieldError(err, "website")} onChange={set("website")} />
        <FormError>{formError(err, storeFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={create.isPending || update.isPending}>
            {store ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteStoreDialog({ store, onDone }: { store: AdminStore; onDone: () => void }) {
  const remove = useDeleteStore();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.stores.deleteConfirm(store.name)}
      description={t.stores.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() => remove.mutate(store.id, { onSuccess: done(toast, t.stores.deleted, onDone) })}
    />
  );
}

function Players({ data, dialog }: { data: AdminCommunity; dialog: DialogControl<Dialogs> }) {
  const p = t.players;
  const [q, setQ] = useState("");
  const list = useMemo(() => {
    const words = fold(q).split(/\s+/).filter(Boolean);
    return data.players.filter((x) => words.every((w) => fold(`${x.name} ${x.player?.name ?? ""}`).includes(w)));
  }, [data.players, q]);
  if (data.players.length === 0) return <EmptyState title={p.empty} />;
  return (
    <>
      <Toolbar>
        <SearchField label={p.search} value={q} onValueChange={setQ} className="min-w-0 flex-1 basis-56 sm:max-w-sm" />
      </Toolbar>
      {list.length === 0 ? (
        <EmptyState title={p.noMatch} />
      ) : (
        <AdminTable
          head={
            <>
              <TH align="left">{p.nameCol}</TH>
              <TH align="left" className="max-sm:hidden">
                {p.leagueCol}
              </TH>
              <TH>{p.eventsCol}</TH>
            </>
          }
        >
          <tbody>
            {list.map((x) => (
              <TR key={x.id}>
                <TD align="left" wrap>
                  <span className={x.erased ? "text-muted" : "font-medium"}>{x.name}</span>
                  {x.erased && <Badge className="ml-2">{p.erased}</Badge>}
                </TD>
                <TD align="left" className="text-sm max-sm:hidden">
                  {x.player?.name ?? <span className="text-muted">{p.notLinked}</span>}
                </TD>
                <TD>{x.events}</TD>
                <TD>
                  <RowMenu label={p.actions(x.name)}>
                    <DropdownMenuItem disabled={x.erased} onSelect={() => dialog.open("editPlayer", x)}>
                      {p.edit}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DangerItem blocked={x.erased ? p.erased : undefined} onSelect={() => dialog.open("erasePlayer", x)}>
                      {p.erase}
                    </DangerItem>
                  </RowMenu>
                </TD>
              </TR>
            ))}
          </tbody>
        </AdminTable>
      )}
    </>
  );
}

function PlayerDialog({ player, onDone }: { player: AdminCommunityPlayer; onDone: () => void }) {
  const p = t.players;
  const update = useUpdateCommunityPlayer();
  const league = useAdminPlayers(undefined);
  const toast = useToast();
  const [name, setName] = useState(player.name);
  const [link, setLink] = useState(player.player);
  const options = (league.data?.players ?? [])
    .filter((x) => !x.erased)
    .map((x) => ({ value: x.slug, label: x.name, hint: x.roster?.team, keywords: x.nickname ? [x.nickname] : undefined }));
  const err = update.error;
  const dirty = name !== player.name || link?.slug !== player.player?.slug;
  return (
    <DialogContent title={p.editTitle} description={p.editHint} dirty={dirty}>
      <form
        className="flex flex-col gap-4"
        onSubmit={onSubmit(() => update.mutate({ id: player.id, name: name.trim(), player: link?.slug ?? null }, { onSuccess: done(toast, p.saved, onDone) }))}
      >
        <Field label={p.name} required maxLength={60} value={name} error={fieldError(err, "name")} onChange={(e) => setName(e.target.value)} />
        <div className="flex flex-col gap-2">
          <span className="text-xs font-medium text-muted">{p.league}</span>
          {link ? (
            <div className="flex items-center justify-between gap-2 rounded-xl border border-border px-3 py-2">
              <span className="font-medium">{link.name}</span>
              <Button variant="ghost" size="sm" onClick={() => setLink(null)}>
                {p.noLeague}
              </Button>
            </div>
          ) : (
            <Combobox
              label={p.league}
              options={options}
              placeholder={p.leaguePlaceholder}
              empty={p.noLeague}
              onSelect={(slug) => {
                const found = options.find((o) => o.value === slug);
                if (found) setLink({ slug, name: found.label });
              }}
            />
          )}
          {fieldError(err, "player") && <p className="text-xs text-danger">{fieldError(err, "player")}</p>}
        </div>
        <FormError>{formError(err, ["name", "player"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={update.isPending}>
            {common.save}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function ErasePlayerDialog({ player, onDone }: { player: AdminCommunityPlayer; onDone: () => void }) {
  const erase = useEraseCommunityPlayer();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.players.eraseConfirm(player.name)}
      description={t.players.eraseHint}
      action={t.players.erase}
      pending={erase.isPending}
      error={erase.error?.message}
      typed={{ label: de.admin.players.eraseNameLabel(player.name), value: player.name }}
      onConfirm={() => erase.mutate(player.id, { onSuccess: done(toast, t.players.erasedToast, onDone) })}
    />
  );
}

function Calendar({ dialog }: { dialog: DialogControl<Dialogs> }) {
  const c = t.calendar;
  const query = useAdminCalendar();
  return (
    <>
      <Toolbar>
        <p className="max-w-prose text-sm text-muted">{c.intro}</p>
        <Button onClick={() => dialog.open("createEntry")}>
          <CalendarPlus />
          {c.add}
        </Button>
      </Toolbar>
      <Query query={query} loading={<Skeleton className="h-40" />}>
        {(d) =>
          d.entries.length === 0 ? (
            <EmptyState title={c.empty} />
          ) : (
            <AdminTable
              head={
                <>
                  <TH align="left">{c.dateCol}</TH>
                  <TH align="left">{c.titleCol}</TH>
                  <TH align="left" className="max-sm:hidden">
                    {c.kindCol}
                  </TH>
                </>
              }
            >
              <tbody>
                {d.entries.map((e) => (
                  <TR key={e.id}>
                    <TD align="left" className="text-sm">
                      {formatDayRange(e.startsOn, e.endsOn)}
                    </TD>
                    <TD align="left" wrap>
                      <div className="font-medium">{e.title}</div>
                      {e.location && <div className="text-xs text-muted">{e.location}</div>}
                    </TD>
                    <TD align="left" className="max-sm:hidden">
                      <Badge>{c.kinds[e.kind]}</Badge>
                    </TD>
                    <TD>
                      <RowMenu label={c.actions(e.title)}>
                        <DropdownMenuItem onSelect={() => dialog.open("editEntry", e)}>{common.edit}</DropdownMenuItem>
                        <DropdownMenuSeparator />
                        <DangerItem onSelect={() => dialog.open("deleteEntry", e)}>{common.delete}</DangerItem>
                      </RowMenu>
                    </TD>
                  </TR>
                ))}
              </tbody>
            </AdminTable>
          )
        }
      </Query>
    </>
  );
}

const entryFields = ["title", "startsOn", "endsOn", "kind", "location", "url"];

function EntryDialog({ entry, onDone }: { entry?: CalendarEntry; onDone: () => void }) {
  const c = t.calendar;
  const create = useCreateCalendarEntry();
  const update = useUpdateCalendarEntry();
  const toast = useToast();
  const { form, setForm, set, dirty } = useForm({
    title: entry?.title ?? "",
    startsOn: entry?.startsOn ?? "",
    endsOn: entry?.endsOn ?? "",
    kind: entry?.kind ?? "league",
    location: entry?.location ?? "",
    url: entry?.url ?? "",
  });
  const err = entry ? update.error : create.error;
  const save = () => {
    const settings = {
      title: form.title.trim(),
      startsOn: form.startsOn,
      endsOn: optional(form.endsOn),
      kind: form.kind as CalendarKind,
      location: optional(form.location),
      url: optional(form.url),
    };
    if (entry) update.mutate({ id: entry.id, ...settings }, { onSuccess: done(toast, c.saved, onDone) });
    else create.mutate(settings, { onSuccess: done(toast, c.created, onDone) });
  };
  return (
    <DialogContent title={entry ? c.editTitle : c.createTitle} dirty={dirty}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field label={c.title} required maxLength={120} value={form.title} error={fieldError(err, "title")} onChange={set("title")} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={c.startsOn} type="date" required value={form.startsOn} error={fieldError(err, "startsOn")} onChange={set("startsOn")} />
          <Field label={c.endsOn} type="date" hint={c.endsOnHint} min={form.startsOn || undefined} value={form.endsOn} error={fieldError(err, "endsOn")} onChange={set("endsOn")} />
        </div>
        <Select
          label={c.kind}
          value={form.kind}
          onValueChange={(v) => setForm((f) => ({ ...f, kind: v as CalendarKind }))}
          options={(Object.keys(c.kinds) as CalendarKind[]).map((k) => ({ value: k, label: c.kinds[k] }))}
        />
        <Field label={c.location} maxLength={120} value={form.location} error={fieldError(err, "location")} onChange={set("location")} />
        <Field label={c.url} hint={c.urlHint} value={form.url} error={fieldError(err, "url")} onChange={set("url")} />
        <FormError>{formError(err, entryFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={create.isPending || update.isPending}>
            {entry ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteEntryDialog({ entry, onDone }: { entry: CalendarEntry; onDone: () => void }) {
  const remove = useDeleteCalendarEntry();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.calendar.deleteConfirm(entry.title)}
      description={t.calendar.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() => remove.mutate(entry.id, { onSuccess: done(toast, t.calendar.deleted, onDone) })}
    />
  );
}
