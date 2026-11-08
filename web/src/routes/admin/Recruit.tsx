import { Copy, Plus } from "lucide-react";
import { useState } from "react";
import { fieldError, formError } from "../../api/client";
import {
  useAdminRecruit,
  useCreateRecruitLink,
  useDeclineApplication,
  useDeleteApplication,
  useInviteApplicant,
  useRevokeRecruitLink,
  type RecruitApplication,
  type RecruitKind,
  type RecruitLink,
} from "../../api/recruit";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDateTime, formatShortDay } from "../../lib/format";
import {
  Badge,
  Button,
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
  type BadgeTone,
} from "../../ui";

const t = de.admin.recruitAdmin;
const common = de.admin;

const statusTone: Record<RecruitApplication["status"], BadgeTone> = { open: "warning", invited: "success", declined: "neutral" };

type Dialogs = {
  create: void;
  created: string;
  revoke: RecruitLink;
  invite: RecruitApplication;
  invited: { url: string; mailed: boolean };
  delete: RecruitApplication;
};

// Recruit is /admin/rekrutierung: the links people apply through and their applications.
export default function Recruit() {
  const query = useAdminRecruit();
  const dialog = useDialog<Dialogs>();
  const decline = useDeclineApplication();
  const toast = useToast();
  return (
    <div className="flex flex-col gap-6">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <section aria-labelledby="recruit-apps" className="flex flex-col gap-3">
              <h2 id="recruit-apps" className="text-xl">
                {t.applicationsTitle}
              </h2>
              {data.applications.length === 0 ? (
                <EmptyState title={t.applicationsEmpty} />
              ) : (
                <AdminTable
                  head={
                    <>
                      <TH align="left">{t.applicantCol}</TH>
                      <TH align="left" className="max-sm:hidden">
                        {t.testCol}
                      </TH>
                      <TH align="left">{t.statusCol}</TH>
                    </>
                  }
                >
                  <tbody>
                    {data.applications.map((a) => (
                      <TR key={a.id}>
                        <TD align="left" wrap>
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="font-medium">{a.name}</span>
                            <Badge tone="steel">{t.kinds[a.kind]}</Badge>
                          </div>
                          <div className="text-xs break-all text-muted">
                            {a.email} · {a.discord}
                          </div>
                          {a.streamUrl && (
                            <a href={a.streamUrl} target="_blank" rel="noopener noreferrer" className="text-xs break-all underline">
                              {a.streamUrl}
                            </a>
                          )}
                          {a.message && <p className="mt-1 max-w-prose text-sm whitespace-pre-line">{a.message}</p>}
                          <div className="text-xs text-muted tabular-nums">
                            {formatDateTime(a.createdAt)}
                            {a.linkLabel && ` · ${t.via(a.linkLabel)}`}
                          </div>
                        </TD>
                        <TD align="left" wrap className="text-sm max-sm:hidden">
                          <TestResult app={a} />
                        </TD>
                        <TD align="left">
                          <Badge tone={statusTone[a.status]}>{t.statuses[a.status]}</Badge>
                        </TD>
                        <TD>
                          <RowMenu label={common.actionsFor(a.name)}>
                            <DropdownMenuItem disabled={a.status === "invited"} onSelect={() => dialog.open("invite", a)}>
                              {t.invite}
                            </DropdownMenuItem>
                            <DropdownMenuItem
                              disabled={a.status !== "open" || decline.isPending}
                              onSelect={() =>
                                decline.mutate(a.id, {
                                  onSuccess: () => toast({ title: t.declined, tone: "success" }),
                                  onError: (err) => toast({ title: err.message, tone: "danger" }),
                                })
                              }
                            >
                              {t.decline}
                            </DropdownMenuItem>
                            <DropdownMenuSeparator />
                            <DangerItem onSelect={() => dialog.open("delete", a)}>{t.deleteApp}</DangerItem>
                          </RowMenu>
                        </TD>
                      </TR>
                    ))}
                  </tbody>
                </AdminTable>
              )}
            </section>
            <section aria-labelledby="recruit-links" className="flex flex-col gap-3">
              <div className="flex flex-wrap items-end justify-between gap-3">
                <h2 id="recruit-links" className="text-xl">
                  {t.linksTitle}
                </h2>
                <Button onClick={() => dialog.open("create")}>
                  <Plus />
                  {t.addLink}
                </Button>
              </div>
              {data.links.length === 0 ? (
                <EmptyState title={t.linksEmpty} />
              ) : (
                <AdminTable
                  head={
                    <>
                      <TH align="left">{t.labelCol}</TH>
                      <TH>{t.usesCol}</TH>
                      <TH align="left" className="max-sm:hidden">
                        {t.validCol}
                      </TH>
                    </>
                  }
                >
                  <tbody>
                    {data.links.map((l) => (
                      <TR key={l.id}>
                        <TD align="left" wrap>
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="font-medium">{l.label}</span>
                            <LinkBadge link={l} />
                          </div>
                          <div className="text-xs text-muted">{t.kinds[l.kind]}</div>
                        </TD>
                        <TD className="tabular-nums">{t.uses(l.uses, l.maxUses)}</TD>
                        <TD align="left" className="text-sm tabular-nums max-sm:hidden">
                          {formatShortDay(l.expiresAt)}
                        </TD>
                        <TD>
                          <RowMenu label={common.actionsFor(l.label)}>
                            <DangerItem blocked={l.revokedAt ? t.revoked : undefined} onSelect={() => dialog.open("revoke", l)}>
                              {t.revoke}
                            </DangerItem>
                          </RowMenu>
                        </TD>
                      </TR>
                    ))}
                  </tbody>
                </AdminTable>
              )}
            </section>
          </>
        )}
      </Query>
      <DialogSwitch
        dialog={dialog}
        views={{
          create: () => <CreateDialog onCreated={(url) => dialog.open("created", url)} />,
          created: (url) => <LinkDialog title={t.created} description={t.createdIntro} url={url} />,
          revoke: (l) => <RevokeDialog link={l} onDone={dialog.close} />,
          invite: (a) => <InviteDialog app={a} onDone={dialog.close} onLink={(v) => dialog.open("invited", v)} />,
          invited: ({ url, mailed }) => <LinkDialog title={t.inviteLink} description={mailed ? t.inviteMailed : t.inviteNotMailed} url={url} />,
          delete: (a) => <DeleteDialog app={a} onDone={dialog.close} />,
        }}
      />
    </div>
  );
}

function TestResult({ app: a }: { app: RecruitApplication }) {
  if (a.kind !== "judge") return <span className="text-muted">–</span>;
  if (!a.test) return <span className="text-muted">–</span>;
  if (a.test.score === null) return <span className="text-muted">{t.testOpen}</span>;
  return (
    <div className="flex flex-wrap items-center gap-2">
      <span className="tabular-nums">{t.testScore(a.test.score, a.test.maxScore)}</span>
      <Badge tone={a.test.passed ? "success" : "danger"}>{a.test.passed ? t.passed : t.failed}</Badge>
    </div>
  );
}

function LinkBadge({ link: l }: { link: RecruitLink }) {
  if (l.revokedAt) return <Badge tone="danger">{t.revoked}</Badge>;
  if (l.usable) return <Badge tone="success">{t.active}</Badge>;
  if (l.maxUses !== null && l.uses >= l.maxUses) return <Badge>{t.usedUp}</Badge>;
  return <Badge>{t.expired}</Badge>;
}

const linkFields = ["kind", "label", "maxUses", "days"];

function CreateDialog({ onCreated }: { onCreated: (url: string) => void }) {
  const create = useCreateRecruitLink();
  const [form, setForm] = useState({ kind: "judge" as RecruitKind, label: "", maxUses: "", days: "30" });
  const dirty = form.label !== "" || form.maxUses !== "" || form.days !== "30";
  const err = create.error;
  const save = () =>
    create.mutate(
      { kind: form.kind, label: form.label, maxUses: form.maxUses.trim() === "" ? null : Number(form.maxUses), days: Number(form.days) },
      { onSuccess: ({ url }) => onCreated(url) },
    );
  return (
    <DialogContent title={t.linkTitle} description={t.linkIntro} dirty={dirty}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Select
          label={t.kindLabel}
          value={form.kind}
          onValueChange={(v) => setForm((f) => ({ ...f, kind: v as RecruitKind }))}
          options={[
            { value: "judge", label: t.kinds.judge },
            { value: "streamer", label: t.kinds.streamer },
          ]}
        />
        <Field
          label={t.labelLabel}
          required
          maxLength={80}
          autoComplete="off"
          hint={t.labelHint}
          value={form.label}
          error={fieldError(err, "label")}
          onChange={(e) => setForm((f) => ({ ...f, label: e.target.value }))}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            label={t.maxUsesLabel}
            type="number"
            inputMode="numeric"
            min={1}
            value={form.maxUses}
            error={fieldError(err, "maxUses")}
            onChange={(e) => setForm((f) => ({ ...f, maxUses: e.target.value }))}
          />
          <Field
            label={t.daysLabel}
            type="number"
            inputMode="numeric"
            min={1}
            max={365}
            required
            value={form.days}
            error={fieldError(err, "days")}
            onChange={(e) => setForm((f) => ({ ...f, days: e.target.value }))}
          />
        </div>
        <FormError>{formError(err, linkFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={create.isPending}>
            {common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function LinkDialog({ title, description, url }: { title: string; description: string; url: string }) {
  const toast = useToast();
  const copy = () =>
    void navigator.clipboard
      ?.writeText(url)
      .then(() => toast({ title: t.copied, tone: "success" }))
      .catch(() => undefined);
  return (
    <DialogContent title={title} description={description}>
      <div className="flex flex-col gap-3">
        <div className="flex items-end gap-2">
          <Field label={t.linkLabel} readOnly value={url} className="min-w-0 flex-1" onFocus={(e) => e.currentTarget.select()} />
          <Button variant="secondary" size="icon" aria-label={t.copy} onClick={copy}>
            <Copy />
          </Button>
        </div>
        <DialogClose asChild>
          <Button className="self-end">{common.done}</Button>
        </DialogClose>
      </div>
    </DialogContent>
  );
}

function RevokeDialog({ link, onDone }: { link: RecruitLink; onDone: () => void }) {
  const revoke = useRevokeRecruitLink();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.revokeConfirm(link.label)}
      description={t.revokeHint}
      action={t.revoke}
      pending={revoke.isPending}
      error={revoke.error?.message}
      onConfirm={() =>
        revoke.mutate(link.id, {
          onSuccess: () => {
            toast({ title: t.revokedToast, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function InviteDialog({ app, onDone, onLink }: { app: RecruitApplication; onDone: () => void; onLink: (v: { url: string; mailed: boolean }) => void }) {
  const invite = useInviteApplicant();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.inviteConfirm(app.name, t.kinds[app.kind])}
      description={t.inviteHint}
      action={t.invite}
      tone="primary"
      pending={invite.isPending}
      error={invite.error?.message}
      onConfirm={() =>
        invite.mutate(app.id, {
          onSuccess: (body) => {
            toast({ title: t.invited, tone: "success" });
            if (body.invite) onLink({ url: body.invite, mailed: !!body.mailed });
            else onDone();
          },
        })
      }
    />
  );
}

function DeleteDialog({ app, onDone }: { app: RecruitApplication; onDone: () => void }) {
  const remove = useDeleteApplication();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteConfirm(app.name)}
      description={t.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(app.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
