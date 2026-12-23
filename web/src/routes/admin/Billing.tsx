import { useState } from "react";
import { fieldError, formError } from "../../api/client";
import { useAdminBilling, useSetBilling, type BillingStatus, type TeamBilling } from "../../api/adminBilling";
import { AdminTable, RowMenu } from "../../features/admin/AdminTable";
import { SeasonPicker, useSeasonParam } from "../../features/admin/SeasonPicker";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { formatDay } from "../../lib/format";
import { euroInput, formatEuro, parseEuro } from "../../lib/money";
import { Badge, Button, DialogCancel, DialogContent, DropdownMenuItem, EmptyState, Field, FormError, Query, Select, Skeleton, TD, TH, TR, useToast } from "../../ui";

const t = de.admin.billing;
const common = de.admin;

type Dialogs = { edit: TeamBilling };

const statusTone = { open: "warning", invoiced: "accent", paid: "success", waived: "neutral" } as const;

export default function Billing() {
  const query = useAdminBilling(useSeasonParam());
  const dialog = useDialog<Dialogs>();
  return (
    <div className="flex flex-col gap-4">
      {query.data && <p className="max-w-prose text-sm text-muted">{query.data.format === "dach2027" ? t.introDach : t.intro}</p>}
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          !data.season ? (
            <EmptyState title={t.noSeason} />
          ) : (
            <>
              <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
                <SeasonPicker seasons={data.seasons} value={data.season.id} />
                {data.format !== "dach2027" && (
                  <p className="text-sm text-muted">{data.dueOn ? t.dueOn(formatDay(data.dueOn) ?? data.dueOn) : t.dueUnknown}</p>
                )}
              </div>
              <BillingTable teams={data.teams} dach={data.season?.dach2027} dialog={dialog} />
              <DialogSwitch dialog={dialog} views={{ edit: (row) => <BillingDialog season={data.season!} row={row} onDone={dialog.close} /> }} />
            </>
          )
        }
      </Query>
    </div>
  );
}

function BillingTable({ teams, dach, dialog }: { teams: TeamBilling[]; dach: boolean | undefined; dialog: DialogControl<Dialogs> }) {
  if (teams.length === 0) return <EmptyState title={t.empty} />;
  return (
    <AdminTable
      head={
        <>
          <TH align="left">{t.teamCol}</TH>
          <TH align="left" className="max-sm:hidden">
            {de.levels(dach).one}
          </TH>
          <TH>{t.amountCol}</TH>
          <TH align="left">{t.statusCol}</TH>
        </>
      }
    >
      <tbody>
        {teams.map((row) => (
          <TR key={row.team.id}>
            <TD align="left" wrap>
              <div className="font-medium">{row.team.name}</div>
              {row.note && <div className="text-xs text-muted">{row.note}</div>}
            </TD>
            <TD align="left" className="max-sm:hidden">
              {de.levels(dach).name(row.division)}
            </TD>
            <TD>
              {formatEuro(row.amountCents)}
              {row.amountSetCents !== null && row.amountSetCents !== row.defaultAmountCents && <div className="text-xs text-muted">{t.customAmount}</div>}
            </TD>
            <TD align="left" wrap>
              <div className="flex flex-wrap items-center gap-1.5">
                <Badge tone={statusTone[row.status]}>{t.statuses[row.status]}</Badge>
                {row.overdue && <Badge tone="danger">{t.overdue}</Badge>}
              </div>
              {row.paidOn && <div className="text-xs text-muted">{t.paidOn(formatDay(row.paidOn) ?? row.paidOn)}</div>}
            </TD>
            <TD>
              <RowMenu label={t.actionsFor(row.team.name)}>
                <DropdownMenuItem onSelect={() => dialog.open("edit", row)}>{t.edit}</DropdownMenuItem>
              </RowMenu>
            </TD>
          </TR>
        ))}
      </tbody>
    </AdminTable>
  );
}

function BillingDialog({ season, row, onDone }: { season: { id: number; name: string }; row: TeamBilling; onDone: () => void }) {
  const set = useSetBilling();
  const toast = useToast();
  const initial = { status: row.status, amount: row.amountSetCents === null ? "" : euroInput(row.amountSetCents), paidOn: row.paidOn ?? "", note: row.note ?? "" };
  const [status, setStatus] = useState<BillingStatus>(initial.status);
  const [amount, setAmount] = useState(initial.amount);
  const [paidOn, setPaidOn] = useState(initial.paidOn);
  const [note, setNote] = useState(initial.note);
  const [amountError, setAmountError] = useState<string>();
  const dirty = status !== initial.status || amount !== initial.amount || paidOn !== initial.paidOn || note !== initial.note;

  const save = () => {
    const cents = amount.trim() === "" ? null : parseEuro(amount);
    if (amount.trim() !== "" && cents === null) {
      setAmountError(t.amountInvalid);
      return;
    }
    setAmountError(undefined);
    set.mutate(
      { season: season.id, team: row.team.id, status, amountCents: cents, paidOn: status === "paid" && paidOn ? paidOn : null, note: note.trim() || null },
      {
        onSuccess: () => {
          toast({ title: t.saved, tone: "success" });
          onDone();
        },
      },
    );
  };

  return (
    <DialogContent title={t.editTitle(row.team.name)} description={t.editIntro(season.name)} dirty={dirty}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Select
          label={t.statusLabel}
          value={status}
          onValueChange={(v) => setStatus(v as BillingStatus)}
          className="w-full"
          options={Object.entries(t.statuses).map(([value, label]) => ({ value, label }))}
        />
        {status === "paid" && (
          <Field label={t.paidOnLabel} type="date" value={paidOn} error={fieldError(set.error, "paidOn")} onChange={(e) => setPaidOn(e.target.value)} />
        )}
        <Field
          label={t.amountLabel}
          inputMode="decimal"
          value={amount}
          hint={t.amountHint(formatEuro(row.defaultAmountCents))}
          error={amountError ?? fieldError(set.error, "amountCents")}
          onChange={(e) => setAmount(e.target.value)}
        />
        <TextArea label={t.noteLabel} hint={t.noteHint} maxLength={500} value={note} error={fieldError(set.error, "note")} onChange={(e) => setNote(e.target.value)} />
        <FormError>{formError(set.error, ["status", "amountCents", "paidOn", "note"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={set.isPending}>
            {common.save}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}
