import { ArrowLeft, Copy, Plus } from "lucide-react";
import { useState } from "react";
import { useSearchParams } from "react-router";
import { fieldError, formError } from "../../api/client";
import {
  useAdminContests,
  useContestEntries,
  useCreateContest,
  useDeleteContest,
  useDisqualifyEntry,
  useDrawWinners,
  useNotifyWinners,
  useRevealPrizeAddress,
  useShipPrize,
  useUpdateContest,
  type AdminContest,
  type AdminEntries,
  type AdminEntry,
  type ContestInput,
  type WinnerLink,
} from "../../api/contests";
import type { Address } from "../../api/judge";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { MarkdownEditor } from "../../features/admin/MarkdownEditor";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDateTime, localInBerlin } from "../../lib/format";
import { slugify } from "../../lib/slug";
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
  Skeleton,
  TD,
  TH,
  TR,
  useToast,
} from "../../ui";
import { PhaseBadge } from "../contests/Contests";

const t = de.admin.contestsAdmin;
const common = de.admin;

const MAX_DESCRIPTION = 20_000;

type Dialogs = { create: void; edit: AdminContest; delete: AdminContest };

// Contests is /admin/gewinnspiele; ?id= opens one contest's entries.
export default function Contests() {
  const [params, setParams] = useSearchParams();
  const id = Number(params.get("id")) || null;
  const query = useAdminContests();
  const dialog = useDialog<Dialogs>();
  if (id) return <Entries id={id} onBack={() => setParams({})} />;
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            {!data.shippingEnabled && (
              <Card>
                <CardBody className="text-sm">{t.notifyOff}</CardBody>
              </Card>
            )}
            <div className="flex justify-end">
              <Button onClick={() => dialog.open("create")}>
                <Plus />
                {t.add}
              </Button>
            </div>
            {data.contests.length === 0 ? (
              <EmptyState title={t.empty} />
            ) : (
              <AdminTable
                head={
                  <>
                    <TH align="left">{t.contestCol}</TH>
                    <TH align="left" className="max-sm:hidden">
                      {t.periodCol}
                    </TH>
                    <TH>{t.entriesCol}</TH>
                  </>
                }
              >
                <tbody>
                  {data.contests.map((c) => (
                    <TR key={c.id}>
                      <TD align="left" wrap>
                        <div className="flex flex-wrap items-center gap-2">
                          <button type="button" className="text-left font-medium underline-offset-2 hover:underline" onClick={() => setParams({ id: String(c.id) })}>
                            {c.title}
                          </button>
                          <PhaseBadge phase={c.phase} />
                          {!c.published && <Badge tone="warning">{t.unpublished}</Badge>}
                        </div>
                        <div className="text-xs text-muted">/gewinnspiel/{c.slug}</div>
                      </TD>
                      <TD align="left" wrap className="text-sm tabular-nums max-sm:hidden">
                        {formatDateTime(c.startsAt)} – {formatDateTime(c.endsAt)}
                      </TD>
                      <TD className="tabular-nums">{t.entriesCount(c.entries, c.drawn)}</TD>
                      <TD>
                        <RowMenu label={common.actionsFor(c.title)}>
                          <DropdownMenuItem onSelect={() => setParams({ id: String(c.id) })}>{t.showEntries}</DropdownMenuItem>
                          <DropdownMenuItem onSelect={() => dialog.open("edit", c)}>{common.edit}</DropdownMenuItem>
                          <DropdownMenuSeparator />
                          <DangerItem onSelect={() => dialog.open("delete", c)}>{common.delete}</DangerItem>
                        </RowMenu>
                      </TD>
                    </TR>
                  ))}
                </tbody>
              </AdminTable>
            )}
          </>
        )}
      </Query>
      <DialogSwitch
        dialog={dialog}
        views={{
          create: () => <ContestDialog onDone={dialog.close} />,
          edit: (c) => <ContestDialog contest={c} onDone={dialog.close} />,
          delete: (c) => <DeleteDialog contest={c} onDone={dialog.close} />,
        }}
      />
    </div>
  );
}

type Form = Omit<ContestInput, "winners"> & { winners: string };

const toForm = (c?: AdminContest): Form => ({
  slug: c?.slug ?? "",
  title: c?.title ?? "",
  description: c?.description ?? "",
  prize: c?.prize ?? "",
  question: c?.question ?? "",
  correctAnswer: c?.correctAnswer ?? "",
  winners: String(c?.winners ?? 1),
  startsAt: localInBerlin(c?.startsAt ?? null),
  endsAt: localInBerlin(c?.endsAt ?? null),
  published: c?.published ?? false,
});

const contestFields = ["slug", "title", "prize", "question", "correctAnswer", "winners", "startsAt", "endsAt"];

function ContestDialog({ contest, onDone }: { contest?: AdminContest; onDone: () => void }) {
  const create = useCreateContest();
  const update = useUpdateContest();
  const toast = useToast();
  const [initial] = useState(() => toForm(contest));
  const [form, setForm] = useState(initial);
  const [slugTouched, setSlugTouched] = useState(Boolean(contest));
  const err = contest ? update.error : create.error;
  const pending = create.isPending || update.isPending;
  const dirty = JSON.stringify(form) !== JSON.stringify(initial);
  const set = (key: Exclude<keyof Form, "published">) => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [key]: e.target.value }));

  const save = () => {
    const input: ContestInput = { ...form, winners: Number(form.winners) };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (contest) update.mutate({ id: contest.id, ...input }, { onSuccess: done(t.saved) });
    else create.mutate(input, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent title={contest ? t.editTitle : t.createTitle} description={t.dialogIntro} dirty={dirty} className="max-h-[calc(100dvh-2rem)] max-w-3xl overflow-y-auto">
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field
          label={t.titleLabel}
          required
          maxLength={120}
          value={form.title}
          error={fieldError(err, "title")}
          onChange={(e) => {
            const title = e.target.value;
            setForm((f) => ({ ...f, title, slug: slugTouched ? f.slug : slugify(title) }));
          }}
        />
        <Field
          label={t.slugLabel}
          required
          maxLength={60}
          pattern="[a-z0-9]+(-[a-z0-9]+)*"
          hint={t.slugHint}
          value={form.slug}
          error={fieldError(err, "slug")}
          onChange={(e) => {
            setSlugTouched(true);
            set("slug")(e);
          }}
        />
        <Field label={t.prizeLabel} maxLength={200} value={form.prize} error={fieldError(err, "prize")} onChange={set("prize")} />
        <MarkdownEditor label={t.descriptionLabel} value={form.description} onChange={(description) => setForm((f) => ({ ...f, description }))} max={MAX_DESCRIPTION} error={err} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.questionLabel} maxLength={300} value={form.question} error={fieldError(err, "question")} onChange={set("question")} />
          <Field label={t.answerLabel} maxLength={200} value={form.correctAnswer} error={fieldError(err, "correctAnswer")} onChange={set("correctAnswer")} />
        </div>
        <div className="grid gap-4 sm:grid-cols-[8rem_1fr_1fr]">
          <Field label={t.winnersLabel} type="number" inputMode="numeric" min={1} max={100} required value={form.winners} error={fieldError(err, "winners")} onChange={set("winners")} />
          <Field label={t.startsLabel} type="datetime-local" required value={form.startsAt} error={fieldError(err, "startsAt")} onChange={set("startsAt")} />
          <Field label={t.endsLabel} type="datetime-local" required value={form.endsAt} error={fieldError(err, "endsAt")} onChange={set("endsAt")} />
        </div>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={form.published} onChange={(e) => setForm((f) => ({ ...f, published: e.target.checked }))} />
          {t.publishedLabel}
        </label>
        <FormError>{formError(err, contestFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={pending}>
            {contest ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteDialog({ contest, onDone }: { contest: AdminContest; onDone: () => void }) {
  const remove = useDeleteContest();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteConfirm(contest.title)}
      description={t.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(contest.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

type EntryDialogs = { draw: AdminContest; notify: AdminEntries; links: WinnerLink[]; address: { entry: AdminEntry; address: Address }; ship: AdminEntry };

function Entries({ id, onBack }: { id: number; onBack: () => void }) {
  const query = useContestEntries(id);
  const dialog = useDialog<EntryDialogs>();
  const disqualify = useDisqualifyEntry(id);
  const reveal = useRevealPrizeAddress(id);
  const toast = useToast();
  const fail = (err: Error) => toast({ title: err.message, tone: "danger" });
  const show = (entry: AdminEntry) => reveal.mutate(entry.id, { onSuccess: ({ address }) => dialog.open("address", { entry, address }), onError: fail });
  return (
    <div className="flex flex-col gap-4">
      <div>
        <Button variant="ghost" size="sm" onClick={onBack}>
          <ArrowLeft />
          {de.admin.sections.contests}
        </Button>
      </div>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => {
          const c = data.contest;
          const waiting = data.entries.some((e) => e.winner && !e.shippedAt);
          return (
            <>
              <header className="flex flex-col gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="text-2xl">{t.entriesTitle(c.title)}</h2>
                  <PhaseBadge phase={c.phase} />
                </div>
                <p className="text-sm text-muted tabular-nums">
                  {formatDateTime(c.startsAt)} – {formatDateTime(c.endsAt)}
                </p>
              </header>
              <div className="flex flex-wrap gap-2">
                <Button disabled={c.phase !== "ended" || data.entries.length === 0} onClick={() => dialog.open("draw", c)}>
                  {t.draw}
                </Button>
                <Button variant="secondary" disabled={!waiting || !data.shippingEnabled} onClick={() => dialog.open("notify", data)}>
                  {t.notify}
                </Button>
              </div>
              {c.phase === "open" || c.phase === "upcoming" ? <p className="text-sm text-muted">{t.drawNotYet}</p> : null}
              {!data.shippingEnabled && <p className="text-sm text-muted">{t.notifyOff}</p>}
              {data.entries.length === 0 ? (
                <EmptyState title={t.noEntries} />
              ) : (
                <AdminTable
                  head={
                    <>
                      <TH align="left">{t.nameCol}</TH>
                      <TH align="left" className="max-sm:hidden">
                        {t.answerCol}
                      </TH>
                      <TH align="left">{t.statusCol}</TH>
                    </>
                  }
                >
                  <tbody>
                    {data.entries.map((e) => (
                      <TR key={e.id}>
                        <TD align="left" wrap>
                          <div className="font-medium">{e.name}</div>
                          <div className="text-xs break-all text-muted">{e.email}</div>
                          <div className="text-xs text-muted tabular-nums">
                            #{e.id} · {formatDateTime(e.createdAt)}
                          </div>
                        </TD>
                        <TD align="left" wrap className="text-sm max-sm:hidden">
                          {e.answer ?? "–"}
                        </TD>
                        <TD align="left" wrap>
                          <EntryStatus entry={e} />
                        </TD>
                        <TD>
                          <RowMenu label={common.actionsFor(e.name)}>
                            <DropdownMenuItem
                              disabled={disqualify.isPending}
                              onSelect={() => disqualify.mutate({ entry: e.id, disqualified: !e.disqualified }, { onError: fail })}
                            >
                              {e.disqualified ? t.requalify : t.disqualify}
                            </DropdownMenuItem>
                            {e.winner && (
                              <>
                                <DropdownMenuItem disabled={!e.hasAddress || reveal.isPending} hint={t.revealHint} onSelect={() => show(e)}>
                                  {t.reveal}
                                </DropdownMenuItem>
                                <DropdownMenuItem disabled={!!e.shippedAt} onSelect={() => dialog.open("ship", e)}>
                                  {t.markShipped}
                                </DropdownMenuItem>
                              </>
                            )}
                          </RowMenu>
                        </TD>
                      </TR>
                    ))}
                  </tbody>
                </AdminTable>
              )}
            </>
          );
        }}
      </Query>
      <DialogSwitch
        dialog={dialog}
        views={{
          draw: (c) => <DrawDialog id={id} contest={c} onDone={dialog.close} />,
          notify: () => <NotifyDialog id={id} onLinks={(links) => dialog.open("links", links)} />,
          links: (links) => <LinksDialog links={links} />,
          address: ({ entry, address }) => <AddressDialog entry={entry} address={address} onShipped={() => dialog.open("ship", entry)} />,
          ship: (e) => <ShipDialog id={id} entry={e} onDone={dialog.close} />,
        }}
      />
    </div>
  );
}

function EntryStatus({ entry: e }: { entry: AdminEntry }) {
  return (
    <div className="flex flex-wrap gap-1">
      {e.disqualified ? <Badge tone="danger">{t.disqualified}</Badge> : e.valid ? <Badge>{t.valid}</Badge> : <Badge tone="warning">{t.invalid}</Badge>}
      {e.winner && <Badge tone="amethyst">{t.winner}</Badge>}
      {e.notifiedAt && !e.hasAddress && !e.shippedAt && <Badge tone="steel">{t.notified}</Badge>}
      {e.hasAddress && <Badge tone="warning">{t.addressIn}</Badge>}
      {e.shippedAt && <Badge tone="success">{t.shipped}</Badge>}
    </div>
  );
}

function DrawDialog({ id, contest, onDone }: { id: number; contest: AdminContest; onDone: () => void }) {
  const draw = useDrawWinners(id);
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.drawConfirm}
      description={t.drawHint(contest.winners)}
      action={t.draw}
      tone="primary"
      pending={draw.isPending}
      error={draw.error?.message}
      onConfirm={() =>
        draw.mutate(undefined, {
          onSuccess: () => {
            toast({ title: t.drawn, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function NotifyDialog({ id, onLinks }: { id: number; onLinks: (links: WinnerLink[]) => void }) {
  const notify = useNotifyWinners(id);
  return (
    <ConfirmDialog
      title={t.notify}
      description={t.notifyHint}
      action={t.notify}
      tone="primary"
      pending={notify.isPending}
      error={notify.error?.message}
      onConfirm={() => notify.mutate(undefined, { onSuccess: ({ links }) => onLinks(links) })}
    />
  );
}

function LinksDialog({ links }: { links: WinnerLink[] }) {
  const toast = useToast();
  const copy = (url: string) =>
    void navigator.clipboard
      ?.writeText(url)
      .then(() => toast({ title: t.copied, tone: "success" }))
      .catch(() => undefined);
  return (
    <DialogContent title={t.linksTitle} description={t.linksIntro} className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
      <div className="flex flex-col gap-4">
        {links.map((l) => (
          <div key={l.entryId} className="flex items-end gap-2">
            <Field
              label={l.name}
              readOnly
              value={l.url}
              className="min-w-0 flex-1"
              onFocus={(e) => e.currentTarget.select()}
              hint={l.mailed ? t.mailed : t.notMailed}
            />
            <Button variant="secondary" size="icon" aria-label={t.copy} onClick={() => copy(l.url)} className="mb-5">
              <Copy />
            </Button>
          </div>
        ))}
        <DialogClose asChild>
          <Button className="self-end">{common.done}</Button>
        </DialogClose>
      </div>
    </DialogContent>
  );
}

const addressLines = (a: Address) => [a.name, a.street, a.extra, `${a.zip} ${a.city}`, a.country].filter(Boolean);

function AddressDialog({ entry, address, onShipped }: { entry: AdminEntry; address: Address; onShipped: () => void }) {
  const lines = addressLines(address);
  return (
    <DialogContent title={t.addressTitle(entry.name)} description={t.revealHint}>
      <div className="flex flex-col gap-4">
        <address className="rounded-xl border border-border bg-surface-2 p-4 not-italic">
          {lines.map((line, i) => (
            <p key={i} className="break-words">
              {line}
            </p>
          ))}
        </address>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="secondary" onClick={onShipped}>
            {t.markShipped}
          </Button>
          <DialogClose asChild>
            <Button>{common.done}</Button>
          </DialogClose>
        </div>
      </div>
    </DialogContent>
  );
}

function ShipDialog({ id, entry, onDone }: { id: number; entry: AdminEntry; onDone: () => void }) {
  const ship = useShipPrize(id);
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.shipConfirm(entry.name)}
      description={t.shipHint}
      action={t.markShipped}
      tone="primary"
      pending={ship.isPending}
      error={ship.error?.message}
      onConfirm={() =>
        ship.mutate(entry.id, {
          onSuccess: () => {
            toast({ title: t.shippedToast, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
