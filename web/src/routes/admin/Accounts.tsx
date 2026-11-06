import { Copy, MoreHorizontal, UserPlus } from "lucide-react";
import { useState } from "react";
import { useAdminAccounts, useInvite, useNewLink, useSetDisabled, useSetRoles, type AdminAccount, type AdminLink } from "../../api/admin";
import { useMe, type Role } from "../../api/auth";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDay } from "../../lib/format";
import {
  Badge,
  Button,
  Card,
  Dialog,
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
  Skeleton,
  Table,
  TD,
  TH,
  TR,
  useToast,
  type BadgeTone,
} from "../../ui";
import { RoleChecks } from "./RoleChecks";

const t = de.admin;

const stateTone: Record<AdminAccount["state"], BadgeTone> = { invited: "warning", active: "success", disabled: "danger" };

const who = (a: AdminAccount) => a.name || a.email;

// Dialogs the page can show; one at a time.
type Open =
  | { kind: "invite" }
  | { kind: "roles"; account: AdminAccount }
  | { kind: "disable"; account: AdminAccount }
  | { kind: "link"; result: AdminLink }
  | null;

// Accounts is /admin/konten: every account with its roles and state, invites,
// role changes, new links and locking.
export default function Accounts() {
  const query = useAdminAccounts();
  const [open, setOpen] = useState<Open>(null);
  const close = () => setOpen(null);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <p className="max-w-prose text-sm text-muted">{t.accountsIntro}</p>
        <Button onClick={() => setOpen({ kind: "invite" })} className="self-start">
          <UserPlus />
          {t.invite}
        </Button>
      </div>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <AccountTable accounts={data.accounts} onOpen={setOpen} />
            <Dialog open={open !== null} onOpenChange={(o) => !o && close()}>
              {open?.kind === "invite" && <InviteDialog roles={data.roles} onDone={(result) => setOpen({ kind: "link", result })} />}
              {open?.kind === "roles" && <RolesDialog roles={data.roles} account={open.account} onDone={close} />}
              {open?.kind === "disable" && <DisableDialog account={open.account} onDone={close} />}
              {open?.kind === "link" && <LinkDialog result={open.result} />}
            </Dialog>
          </>
        )}
      </Query>
    </div>
  );
}

function AccountTable({ accounts, onOpen }: { accounts: AdminAccount[]; onOpen: (o: Open) => void }) {
  const { account: me } = useMe();
  const setDisabled = useSetDisabled();
  const newLink = useNewLink();
  const toast = useToast();
  if (accounts.length === 0) return <EmptyState title={t.noAccounts} />;

  const failed = (err: Error) => toast({ title: err.message, tone: "danger" });
  const enable = (a: AdminAccount) =>
    setDisabled.mutate({ id: a.id, disabled: false }, { onSuccess: () => toast({ title: t.enabled, tone: "success" }), onError: failed });
  const link = (a: AdminAccount) =>
    newLink.mutate(a.id, { onSuccess: (result) => onOpen({ kind: "link", result }), onError: failed });

  return (
    <Card className="overflow-hidden">
      <Table>
        <thead>
          <tr>
            <TH align="left">{t.sections.accounts}</TH>
            <TH align="left" className="max-sm:hidden">
              {t.rolesLabel}
            </TH>
            <TH align="left">
              <span className="sr-only">{t.state}</span>
            </TH>
            <TH>
              <span className="sr-only">{t.actionsCol}</span>
            </TH>
          </tr>
        </thead>
        <tbody>
          {accounts.map((a) => {
            const self = a.id === me?.id;
            return (
              <TR key={a.id}>
                <TD align="left" wrap>
                  <div className="font-medium">
                    {a.name || <span className="text-muted italic">{t.noName}</span>}
                    {self && (
                      <Badge tone="accent" className="ml-2">
                        {t.you}
                      </Badge>
                    )}
                  </div>
                  <div className="text-xs break-all text-muted">{a.email}</div>
                  <div className="mt-1 flex flex-wrap gap-1 sm:hidden">
                    {a.roles.map((r) => (
                      <Badge key={r}>{de.auth.roleNames[r]}</Badge>
                    ))}
                  </div>
                </TD>
                <TD align="left" wrap className="max-sm:hidden">
                  <div className="flex flex-wrap gap-1">
                    {a.roles.length === 0 ? <span className="text-muted">{de.auth.noRoles}</span> : a.roles.map((r) => <Badge key={r}>{de.auth.roleNames[r]}</Badge>)}
                  </div>
                </TD>
                <TD align="left">
                  <Badge tone={stateTone[a.state]}>{t.states[a.state]}</Badge>
                  <div className="mt-1 text-xs text-muted max-sm:hidden">{t.since(formatDay(a.createdAt) ?? "")}</div>
                </TD>
                <TD>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button variant="ghost" size="icon" aria-label={t.actionsFor(who(a))}>
                        <MoreHorizontal />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent>
                      <DropdownMenuItem onSelect={() => onOpen({ kind: "roles", account: a })}>{t.editRoles}</DropdownMenuItem>
                      {a.state !== "disabled" && !self && (
                        <DropdownMenuItem onSelect={() => link(a)}>{a.state === "invited" ? t.newInvite : t.newReset}</DropdownMenuItem>
                      )}
                      {!self && (
                        <>
                          <DropdownMenuSeparator />
                          {a.state === "disabled" ? (
                            <DropdownMenuItem onSelect={() => enable(a)}>{t.enable}</DropdownMenuItem>
                          ) : (
                            <DropdownMenuItem className="text-danger" onSelect={() => onOpen({ kind: "disable", account: a })}>
                              {t.disable}
                            </DropdownMenuItem>
                          )}
                        </>
                      )}
                    </DropdownMenuContent>
                  </DropdownMenu>
                </TD>
              </TR>
            );
          })}
        </tbody>
      </Table>
    </Card>
  );
}

function InviteDialog({ roles, onDone }: { roles: Role[]; onDone: (r: AdminLink) => void }) {
  const invite = useInvite();
  const [email, setEmail] = useState("");
  const [picked, setPicked] = useState<Role[]>([]);
  return (
    <DialogContent title={t.inviteTitle} description={t.inviteIntro}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(() => invite.mutate({ email, roles: picked }, { onSuccess: onDone }))}>
        <Field label={t.emailLabel} type="email" autoComplete="off" required value={email} onChange={(e) => setEmail(e.target.value)} />
        <RoleChecks roles={roles} value={picked} onChange={setPicked} />
        <FormError>{invite.error?.message}</FormError>
        <div className="flex justify-end gap-2">
          <DialogClose asChild>
            <Button variant="secondary">{t.cancel}</Button>
          </DialogClose>
          <Button type="submit" disabled={invite.isPending}>
            {t.inviteSubmit}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function RolesDialog({ roles, account, onDone }: { roles: Role[]; account: AdminAccount; onDone: () => void }) {
  const setRoles = useSetRoles();
  const toast = useToast();
  const [picked, setPicked] = useState<Role[]>(account.roles);
  const save = () =>
    setRoles.mutate(
      { id: account.id, roles: roles.filter((r) => picked.includes(r)) },
      {
        onSuccess: () => {
          toast({ title: t.rolesSaved, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.rolesTitle(who(account))} description={t.rolesHint}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <RoleChecks roles={roles} value={picked} onChange={setPicked} />
        <FormError>{setRoles.error?.message}</FormError>
        <div className="flex justify-end gap-2">
          <DialogClose asChild>
            <Button variant="secondary">{t.cancel}</Button>
          </DialogClose>
          <Button type="submit" disabled={setRoles.isPending}>
            {t.save}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DisableDialog({ account, onDone }: { account: AdminAccount; onDone: () => void }) {
  const setDisabled = useSetDisabled();
  const toast = useToast();
  const disable = () =>
    setDisabled.mutate(
      { id: account.id, disabled: true },
      {
        onSuccess: () => {
          toast({ title: t.disabled, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.disableConfirm(who(account))} description={t.disableHint}>
      <FormError>{setDisabled.error?.message}</FormError>
      <div className="flex justify-end gap-2">
        <DialogClose asChild>
          <Button variant="secondary">{t.cancel}</Button>
        </DialogClose>
        <Button variant="danger" onClick={disable} disabled={setDisabled.isPending}>
          {t.disable}
        </Button>
      </div>
    </DialogContent>
  );
}

function LinkDialog({ result }: { result: AdminLink }) {
  const toast = useToast();
  const copy = () =>
    void navigator.clipboard
      ?.writeText(result.link)
      .then(() => toast({ title: t.copied, tone: "success" }))
      .catch(() => undefined);
  return (
    <DialogContent
      title={t.linkTitle}
      description={result.mailed ? t.linkMailed(result.account.email) : t.linkNotMailed(result.account.email)}
    >
      <div className="flex flex-col gap-3">
        <div className="flex items-end gap-2">
          <Field
            label={t.linkLabel}
            readOnly
            value={result.link}
            className="flex-1"
            onFocus={(e) => e.currentTarget.select()}
            hint={t.linkOnce}
          />
          <Button variant="secondary" size="icon" aria-label={t.copy} onClick={copy} className="mb-5">
            <Copy />
          </Button>
        </div>
        <DialogClose asChild>
          <Button className="self-end">{t.done}</Button>
        </DialogClose>
      </div>
    </DialogContent>
  );
}
