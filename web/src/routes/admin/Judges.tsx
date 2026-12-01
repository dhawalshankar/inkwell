import { Copy } from "lucide-react";
import { useAdminJudges, useMarkShipped, useRevealKit, type AdminJudge, type JudgeStatus } from "../../api/adminJudges";
import type { Address } from "../../api/judge";
import { AdminTable, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import {
  Badge,
  Button,
  Card,
  CardBody,
  DialogClose,
  DialogContent,
  DropdownMenuItem,
  EmptyState,
  Query,
  Skeleton,
  TD,
  TH,
  TR,
  useToast,
  type BadgeTone,
} from "../../ui";

const t = de.admin.judges;
const common = de.admin;

const statusTone: Record<JudgeStatus, BadgeTone> = { active: "success", pending: "warning", disabled: "danger" };

type Dialogs = { address: { judge: AdminJudge; address: Address }; shipped: AdminJudge };

const addressLines = (a: Address) => [a.name, a.street, a.extra, `${a.zip} ${a.city}`, a.country].filter(Boolean);

// Judges is /admin/judges: every judge account, what they've claimed and
// offered, and their kit address, revealed only on request.
export default function Judges() {
  const query = useAdminJudges();
  const dialog = useDialog<Dialogs>();
  const reveal = useRevealKit();
  const toast = useToast();
  const show = (j: AdminJudge) =>
    reveal.mutate(j.id, {
      onSuccess: ({ address }) => dialog.open("address", { judge: j, address }),
      onError: (err) => toast({ title: err.message, tone: "danger" }),
    });
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            {!data.kitEnabled && (
              <Card>
                <CardBody className="text-sm">{t.kitOff}</CardBody>
              </Card>
            )}
            {data.judges.length === 0 ? (
              <EmptyState title={t.empty} />
            ) : (
              <AdminTable
                head={
                  <>
                    <TH align="left">{t.judgeCol}</TH>
                    <TH align="left" className="max-sm:hidden">
                      {t.matchesCol}
                    </TH>
                    <TH align="left" className="max-md:hidden">
                      {t.slotsCol}
                    </TH>
                    <TH align="left">{t.kitCol}</TH>
                  </>
                }
              >
                <tbody>
                  {data.judges.map((j) => (
                    <TR key={j.id}>
                      <TD align="left" wrap>
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-medium">{j.name || j.email}</span>
                          <Badge tone={statusTone[j.status]}>{t.status[j.status]}</Badge>
                        </div>
                        <div className="text-xs break-all text-muted">{j.email}</div>
                      </TD>
                      <TD align="left" wrap className="text-sm max-sm:hidden">
                        <div className="tabular-nums">{t.upcoming(j.upcoming)}</div>
                        <div className="text-xs text-muted tabular-nums">{t.judged(j.judged)}</div>
                        <div className="text-xs text-muted tabular-nums">{j.lastMatchAt ? t.lastMatch(formatDateTime(j.lastMatchAt) ?? "") : t.noMatch}</div>
                      </TD>
                      <TD align="left" className="text-sm tabular-nums max-md:hidden">
                        {t.slots(j.slots)}
                      </TD>
                      <TD align="left">
                        <KitBadge judge={j} />
                      </TD>
                      <TD>
                        <RowMenu label={common.actionsFor(j.name || j.email)}>
                          <DropdownMenuItem disabled={!j.kit.hasAddress || reveal.isPending} hint={j.kit.hasAddress ? undefined : t.revealBlocked} onSelect={() => show(j)}>
                            {t.reveal}
                          </DropdownMenuItem>
                          <DropdownMenuItem disabled={!j.kit.hasAddress} onSelect={() => dialog.open("shipped", j)}>
                            {t.shipped}
                          </DropdownMenuItem>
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
          address: ({ judge, address }) => <AddressDialog judge={judge} address={address} onShipped={() => dialog.open("shipped", judge)} />,
          shipped: (judge) => <ShippedDialog judge={judge} onDone={dialog.close} />,
        }}
      />
    </div>
  );
}

function KitBadge({ judge: j }: { judge: AdminJudge }) {
  if (j.kit.hasAddress) return <Badge tone="warning">{t.kit.address}</Badge>;
  if (j.kit.shippedAt) {
    return (
      <>
        <Badge tone="success">{t.kit.shipped}</Badge>
        <div className="mt-1 text-xs text-muted tabular-nums max-sm:hidden">{t.shippedAt(formatDateTime(j.kit.shippedAt) ?? "")}</div>
      </>
    );
  }
  return <Badge>{t.kit.none}</Badge>;
}

function AddressDialog({ judge, address, onShipped }: { judge: AdminJudge; address: Address; onShipped: () => void }) {
  const toast = useToast();
  const lines = addressLines(address);
  const copy = () =>
    void navigator.clipboard
      ?.writeText(lines.join("\n"))
      .then(() => toast({ title: t.copied, tone: "success" }))
      .catch(() => undefined);
  return (
    <DialogContent title={t.addressTitle(judge.name || judge.email)} description={t.addressHint}>
      <div className="flex flex-col gap-4">
        <address className="rounded-xl border border-border bg-surface-2 p-4 not-italic">
          {lines.map((line, i) => (
            <p key={i} className="break-words">
              {line}
            </p>
          ))}
        </address>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="secondary" onClick={copy}>
            <Copy />
            {t.copy}
          </Button>
          <Button variant="secondary" onClick={onShipped}>
            {t.shipped}
          </Button>
          <DialogClose asChild>
            <Button>{common.done}</Button>
          </DialogClose>
        </div>
      </div>
    </DialogContent>
  );
}

function ShippedDialog({ judge, onDone }: { judge: AdminJudge; onDone: () => void }) {
  const shipped = useMarkShipped();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.shippedConfirm(judge.name || judge.email)}
      description={t.shippedHint}
      action={t.shipped}
      tone="primary"
      pending={shipped.isPending}
      error={shipped.error?.message}
      onConfirm={() =>
        shipped.mutate(judge.id, {
          onSuccess: () => {
            toast({ title: t.markedShipped, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
