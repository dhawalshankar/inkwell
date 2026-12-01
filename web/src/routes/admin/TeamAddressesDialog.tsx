import { Copy, Eye } from "lucide-react";
import type { AdminTeam } from "../../api/admin";
import type { Address } from "../../api/judge";
import { useRevealTeamAddresses, type AddressKind } from "../../api/managerData";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Button, DialogClose, DialogContent, FormError, useToast } from "../../ui";

const t = de.admin.teams.addresses;

const lines = (a: Address) => [a.name, a.street, a.extra, `${a.zip} ${a.city}`, a.country].filter(Boolean);

const kinds: AddressKind[] = ["shipping", "billing"];

// TeamAddressesDialog shows a team's shipping and billing address to an
// admin. Each look is audited, so it asks first instead of loading at once.
export function TeamAddressesDialog({ team }: { team: AdminTeam }) {
  const reveal = useRevealTeamAddresses();
  const toast = useToast();
  const copy = (a: Address) =>
    void navigator.clipboard
      ?.writeText(lines(a).join("\n"))
      .then(() => toast({ title: t.copied, tone: "success" }))
      .catch(() => undefined);
  const data = reveal.data;
  return (
    <DialogContent title={t.title(team.name)} description={t.hint}>
      <div className="flex flex-col gap-4">
        {data &&
          kinds.map((kind) => {
            const entry = data[kind];
            return (
              <section key={kind} aria-label={t.kinds[kind]} className="flex flex-col gap-2">
                <h3 className="label-caps text-muted">{t.kinds[kind]}</h3>
                {entry.address ? (
                  <>
                    <address className="rounded-xl border border-border bg-surface-2 p-4 not-italic">
                      {lines(entry.address).map((line, i) => (
                        <p key={i} className="break-words">
                          {line}
                        </p>
                      ))}
                    </address>
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="text-xs text-muted tabular-nums">{entry.updatedAt && t.updatedAt(formatDateTime(entry.updatedAt) ?? "")}</span>
                      <Button variant="secondary" size="sm" aria-label={t.copyLabel(t.kinds[kind])} onClick={() => copy(entry.address!)}>
                        <Copy />
                        {t.copy}
                      </Button>
                    </div>
                  </>
                ) : (
                  <p className="text-sm text-muted">{kind === "billing" && data.shipping.address ? t.noneBilling : t.none}</p>
                )}
              </section>
            );
          })}
        <FormError>{reveal.error?.message}</FormError>
        <div className="flex flex-wrap justify-end gap-2">
          {!data && (
            <Button disabled={reveal.isPending} aria-busy={reveal.isPending || undefined} onClick={() => reveal.mutate(team.id)}>
              <Eye />
              {t.show}
            </Button>
          )}
          <DialogClose asChild>
            <Button variant={data ? "primary" : "secondary"}>{de.admin.done}</Button>
          </DialogClose>
        </div>
      </div>
    </DialogContent>
  );
}
