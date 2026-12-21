import { ShieldCheck } from "lucide-react";
import { useState } from "react";
import { fieldError, formError } from "../../api/client";
import {
  useDachDeputies,
  useGrantDeputy,
  useRevokeDeputy,
  type DachDeputies as Deputies,
  type DachDeputy,
  type DachPermission,
} from "../../api/managerDachDeputies";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { managerDachDeputies as t } from "../../i18n/de/managerDachDeputies";
import { formatDay } from "../../lib/format";
import { Badge, Button, DialogCancel, DialogContent, DropdownMenuItem, FormError, Query, Select, Skeleton, TD, TH, TR, useToast } from "../../ui";

type Dialogs = { grant: void; edit: number; revoke: number };

const permissionList = (perms: DachPermission[]) => perms.map((p) => t.permissions[p]).join(", ");

// DachDeputies lists the roster players a team's manager made deputies in a
// season under the 2027 concept (§9), each with the duties handed to them.
export function DachDeputies({ slug }: { slug: string }) {
  const query = useDachDeputies(slug);
  const dialog = useDialog<Dialogs>();
  return (
    <section className="flex flex-col gap-3" aria-labelledby="dach-deputies-title">
      <div className="flex flex-col gap-1">
        <h2 id="dach-deputies-title" className="text-base font-semibold">
          {t.title}
        </h2>
        <p className="max-w-prose text-sm text-muted">{t.intro}</p>
        <p className="max-w-prose text-xs text-muted">{t.scope}</p>
      </div>
      <Query query={query} loading={<Skeleton className="h-24" />}>
        {(data) => (
          <>
            {data.mine.length > 0 && <p className="text-sm">{t.mine(permissionList(data.mine))}</p>}
            {data.canEdit ? (
              <div>
                <Button variant="secondary" onClick={() => dialog.open("grant")}>
                  <ShieldCheck />
                  {t.add}
                </Button>
              </div>
            ) : (
              <p className="text-sm text-muted">{t.readOnly}</p>
            )}
            {data.deputies.length === 0 ? <p className="text-sm text-muted">{t.empty}</p> : <DeputyTable data={data} dialog={dialog} />}
            <DialogSwitch
              dialog={dialog}
              views={{
                grant: () => <GrantDialog slug={slug} data={data} onDone={dialog.close} />,
                edit: (id) => {
                  const d = data.deputies.find((x) => x.accountId === id);
                  return d && <GrantDialog slug={slug} data={data} deputy={d} onDone={dialog.close} />;
                },
                revoke: (id) => {
                  const d = data.deputies.find((x) => x.accountId === id);
                  return d && <RevokeDialog slug={slug} deputy={d} onDone={dialog.close} />;
                },
              }}
            />
          </>
        )}
      </Query>
    </section>
  );
}

function DeputyTable({ data, dialog }: { data: Deputies; dialog: DialogControl<Dialogs> }) {
  return (
    <AdminTable
      head={
        <>
          <TH align="left">{t.nameCol}</TH>
          <TH align="left">{t.permissionsCol}</TH>
          <TH align="left">{t.sinceCol}</TH>
        </>
      }
    >
      <tbody>
        {data.deputies.map((d) => (
          <TR key={d.accountId}>
            <TD align="left" wrap>
              <span className="inline-flex flex-wrap items-center gap-2">
                {d.name}
                {!d.active && (
                  <Badge tone="warning" title={t.inactiveHint}>
                    {t.inactive}
                  </Badge>
                )}
              </span>
            </TD>
            <TD align="left" wrap>
              <span className="flex flex-wrap gap-1">
                {d.permissions.map((p) => (
                  <Badge key={p} tone="accent">
                    {t.permissions[p]}
                  </Badge>
                ))}
              </span>
            </TD>
            <TD align="left" className="text-sm">
              {formatDay(d.grantedAt) ?? d.grantedAt}
            </TD>
            <TD>
              {data.canEdit && (
                <RowMenu label={t.actionsFor(d.name)}>
                  <DropdownMenuItem onSelect={() => dialog.open("edit", d.accountId)}>{t.edit}</DropdownMenuItem>
                  <DangerItem onSelect={() => dialog.open("revoke", d.accountId)}>{t.revoke}</DangerItem>
                </RowMenu>
              )}
            </TD>
          </TR>
        ))}
      </tbody>
    </AdminTable>
  );
}

function GrantDialog({ slug, data, deputy, onDone }: { slug: string; data: Deputies; deputy?: DachDeputy; onDone: () => void }) {
  const [player, setPlayer] = useState(deputy ? String(deputy.playerId) : "");
  const [perms, setPerms] = useState<DachPermission[]>(deputy?.permissions ?? []);
  const grant = useGrantDeputy(slug);
  const toast = useToast();
  const err = grant.error;
  const taken = new Set(data.deputies.map((d) => d.playerId));
  const open = data.candidates.filter((c) => !taken.has(c.playerId));
  const verified = open.filter((c) => c.verified && !c.disabled);
  const disabledAccounts = open.filter((c) => c.disabled);
  const unverified = open.filter((c) => !c.verified);
  const name = deputy?.name ?? data.candidates.find((c) => String(c.playerId) === player)?.name ?? "";
  const toggle = (p: DachPermission, on: boolean) => setPerms((cur) => (on ? [...cur, p] : cur.filter((x) => x !== p)));
  const save = () =>
    grant.mutate(
      { player: Number(player), permissions: data.permissions.filter((p) => perms.includes(p)) },
      {
        onSuccess: () => {
          toast({ title: t.granted(name), tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent
      title={deputy ? t.editTitle(deputy.name) : t.dialogTitle}
      description={deputy ? t.scope : t.dialogIntro}
      dirty={!deputy && (player !== "" || perms.length > 0)}
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        {!deputy && (
          <div className="flex flex-col gap-1">
            <Select
              label={t.playerLabel}
              value={player}
              placeholder={t.playerPlaceholder}
              onValueChange={setPlayer}
              options={verified.map((c) => ({ value: String(c.playerId), label: c.name }))}
            />
            {disabledAccounts.length > 0 && (
              <p className="text-xs text-muted">
                {t.disabledAccount}: {disabledAccounts.map((c) => c.name).join(", ")}
              </p>
            )}
            {unverified.length > 0 && (
              <p className="text-xs text-muted">
                {t.unverified}: {unverified.map((c) => c.name).join(", ")}
              </p>
            )}
            {fieldError(err, "player") && <p className="text-xs text-danger">{fieldError(err, "player")}</p>}
          </div>
        )}
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 text-xs font-medium text-muted">{t.permissionsLabel}</legend>
          {data.permissions.map((p) => (
            <label key={p} className="flex items-start gap-2 text-sm">
              <input
                type="checkbox"
                className="mt-0.5 size-4 accent-[var(--accent)]"
                checked={perms.includes(p)}
                onChange={(e) => toggle(p, e.target.checked)}
              />
              <span>
                <span className="font-medium">{t.permissions[p]}</span> <span className="text-muted">· {t.permissionHints[p]}</span>
              </span>
            </label>
          ))}
          {fieldError(err, "permissions") && <p className="text-xs text-danger">{fieldError(err, "permissions")}</p>}
        </fieldset>
        <FormError>{formError(err, ["player", "permissions"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{de.admin.cancel}</DialogCancel>
          <Button type="submit" disabled={player === "" || perms.length === 0 || grant.isPending} aria-busy={grant.isPending || undefined}>
            {deputy ? t.save : t.submit}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function RevokeDialog({ slug, deputy, onDone }: { slug: string; deputy: DachDeputy; onDone: () => void }) {
  const revoke = useRevokeDeputy(slug);
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.revokeConfirm(deputy.name)}
      description={t.revokeHint}
      action={t.revoke}
      pending={revoke.isPending}
      error={revoke.error?.message}
      onConfirm={() =>
        revoke.mutate(deputy.accountId, {
          onSuccess: () => {
            toast({ title: t.revoked(deputy.name), tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
