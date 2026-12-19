import { UserPlus } from "lucide-react";
import { useState } from "react";
import { fieldError, formError } from "../../api/client";
import { useDachStaff, useDesignateStaff, useRevokeStaff, type DachStaff as Staff, type DachStaffMember, type DachStaffRole } from "../../api/managerDachStaff";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { managerDachStaff as t } from "../../i18n/de/managerDachStaff";
import { formatDay } from "../../lib/format";
import { Badge, Button, DialogCancel, DialogContent, Field, FormError, Query, Select, Skeleton, TD, TH, TR, useToast } from "../../ui";

type Dialogs = { designate: void; revoke: number };

const roles: DachStaffRole[] = ["staff", "deputy"];

// DachStaff lists the off-roster people a team designates to observe its
// tables in a season under the 2027 concept (provisional, season-4.md §3).
export function DachStaff({ slug }: { slug: string }) {
  const query = useDachStaff(slug);
  const dialog = useDialog<Dialogs>();
  return (
    <section className="flex flex-col gap-3" aria-labelledby="dach-staff-title">
      <div className="flex flex-col gap-1">
        <h2 id="dach-staff-title" className="text-base font-semibold">
          {t.title}
        </h2>
        <p className="max-w-prose text-sm text-muted">{t.intro}</p>
        <p className="max-w-prose text-xs text-muted">{t.provisional}</p>
      </div>
      <Query query={query} loading={<Skeleton className="h-24" />}>
        {(data) => (
          <>
            {data.canEdit ? (
              <div>
                <Button variant="secondary" onClick={() => dialog.open("designate")}>
                  <UserPlus />
                  {t.add}
                </Button>
              </div>
            ) : (
              <p className="text-sm text-muted">{t.readOnly}</p>
            )}
            {data.staff.length === 0 ? <p className="text-sm text-muted">{t.empty}</p> : <StaffTable data={data} dialog={dialog} />}
            <DialogSwitch
              dialog={dialog}
              views={{
                designate: () => <DesignateDialog slug={slug} onDone={dialog.close} />,
                revoke: (id) => {
                  const m = data.staff.find((x) => x.accountId === id);
                  return m && <RevokeDialog slug={slug} member={m} onDone={dialog.close} />;
                },
              }}
            />
          </>
        )}
      </Query>
    </section>
  );
}

function StaffTable({ data, dialog }: { data: Staff; dialog: DialogControl<Dialogs> }) {
  return (
    <AdminTable
      head={
        <>
          <TH align="left">{t.nameCol}</TH>
          <TH align="left">{t.roleCol}</TH>
          <TH align="left">{t.sinceCol}</TH>
        </>
      }
    >
      <tbody>
        {data.staff.map((m) => (
          <TR key={m.accountId}>
            <TD align="left" wrap>
              {m.name}
            </TD>
            <TD align="left">
              <Badge tone="neutral">{t.roles[m.role]}</Badge>
            </TD>
            <TD align="left" className="text-sm">
              {formatDay(m.designatedAt) ?? m.designatedAt}
            </TD>
            <TD>
              {data.canEdit && (
                <RowMenu label={t.actionsFor(m.name)}>
                  <DangerItem onSelect={() => dialog.open("revoke", m.accountId)}>{t.revoke}</DangerItem>
                </RowMenu>
              )}
            </TD>
          </TR>
        ))}
      </tbody>
    </AdminTable>
  );
}

function DesignateDialog({ slug, onDone }: { slug: string; onDone: () => void }) {
  const [form, setForm] = useState<{ email: string; name: string; role: DachStaffRole }>({ email: "", name: "", role: "staff" });
  const designate = useDesignateStaff(slug);
  const toast = useToast();
  const err = designate.error;
  const name = form.name.trim();
  const save = () =>
    designate.mutate(
      { email: form.email.trim(), name, role: form.role },
      {
        onSuccess: () => {
          toast({ title: t.designated(name), tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.dialogTitle} description={t.dialogIntro} dirty={form.email !== "" || form.name !== ""}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field
          label={t.emailLabel}
          type="email"
          required
          autoComplete="off"
          value={form.email}
          error={fieldError(err, "email")}
          onChange={(e) => setForm((f) => ({ ...f, email: e.target.value }))}
        />
        <Field
          label={t.displayNameLabel}
          required
          maxLength={60}
          value={form.name}
          hint={t.displayNameHint}
          error={fieldError(err, "name")}
          onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
        />
        <div className="flex flex-col gap-1">
          <Select
            label={t.roleLabel}
            value={form.role}
            onValueChange={(v) => setForm((f) => ({ ...f, role: v as DachStaffRole }))}
            options={roles.map((r) => ({ value: r, label: t.roles[r] }))}
          />
          {fieldError(err, "role") && <p className="text-xs text-danger">{fieldError(err, "role")}</p>}
        </div>
        <FormError>{formError(err, ["email", "name", "role"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{de.admin.cancel}</DialogCancel>
          <Button type="submit" disabled={form.email.trim() === "" || name === "" || designate.isPending} aria-busy={designate.isPending || undefined}>
            {t.submit}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function RevokeDialog({ slug, member, onDone }: { slug: string; member: DachStaffMember; onDone: () => void }) {
  const revoke = useRevokeStaff(slug);
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.revokeConfirm(member.name)}
      description={t.revokeHint}
      action={t.revoke}
      pending={revoke.isPending}
      error={revoke.error?.message}
      onConfirm={() =>
        revoke.mutate(member.accountId, {
          onSuccess: () => {
            toast({ title: t.revoked(member.name), tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
