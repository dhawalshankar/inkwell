import { Trash2 } from "lucide-react";
import { useState } from "react";
import { fieldError, formError } from "../../api/client";
import { useDeleteKit, useJudgeKit, useSaveKit, type Address, type Kit as KitData } from "../../api/judge";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Button, Card, Dialog, DialogTrigger, EmptyState, Field, FormError, Query, Skeleton, useToast } from "../../ui";
import { Panel } from "../manager/scheduleParts";

const t = de.judge.kit;

const fields = ["name", "street", "extra", "zip", "city", "country"];

// Kit is /judge/versand: where the judge kit goes. Without a secret key the
// server stores no addresses, and the page says so instead of asking for one.
export default function Kit() {
  const query = useJudgeKit();
  return (
    <div className="flex flex-col gap-6">
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(kit) =>
          !kit.enabled ? (
            <Card className="max-w-2xl">
              <EmptyState title={t.disabledTitle}>
                <p>{t.disabledHint}</p>
              </EmptyState>
            </Card>
          ) : (
            <>
              <p className="max-w-prose text-sm text-muted">{t.intro}</p>
              <AddressForm key={kit.updatedAt ?? "none"} kit={kit} />
            </>
          )
        }
      </Query>
    </div>
  );
}

function status(kit: KitData) {
  if (kit.address) return t.savedAt(formatDateTime(kit.updatedAt ?? "") ?? "");
  if (kit.shippedAt) return `${t.shippedAt(formatDateTime(kit.shippedAt) ?? "")} ${t.shippedAgain}`;
  return t.noAddress;
}

function AddressForm({ kit }: { kit: KitData }) {
  const save = useSaveKit();
  const toast = useToast();
  const [form, setForm] = useState<Address>(kit.address ?? { name: "", street: "", extra: "", zip: "", city: "", country: t.defaultCountry });
  const set = (key: keyof Address) => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [key]: e.target.value }));
  const err = save.error;
  const submit = () => save.mutate(form, { onSuccess: () => toast({ title: t.saved, tone: "success" }) });
  return (
    <div className="max-w-2xl">
      <Panel title={t.addressTitle}>
        <div className="flex flex-col gap-4">
          <p className="text-sm text-muted">{status(kit)}</p>
          <form className="flex flex-col gap-3" onSubmit={onSubmit(submit)}>
            <Field label={t.name} autoComplete="name" required maxLength={100} value={form.name} error={fieldError(err, "name")} onChange={set("name")} />
            <Field label={t.street} autoComplete="address-line1" required maxLength={200} value={form.street} error={fieldError(err, "street")} onChange={set("street")} />
            <Field label={t.extra} autoComplete="address-line2" maxLength={200} value={form.extra} error={fieldError(err, "extra")} onChange={set("extra")} />
            <div className="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-[10rem_1fr]">
              <Field label={t.zip} autoComplete="postal-code" required maxLength={100} value={form.zip} error={fieldError(err, "zip")} onChange={set("zip")} />
              <Field label={t.city} autoComplete="address-level2" required maxLength={100} value={form.city} error={fieldError(err, "city")} onChange={set("city")} />
            </div>
            <Field label={t.country} autoComplete="country-name" required maxLength={100} value={form.country} error={fieldError(err, "country")} onChange={set("country")} />
            <FormError>{formError(err, fields)}</FormError>
            <div className="flex flex-wrap justify-end gap-2">
              {kit.address && <DeleteAddress />}
              <Button type="submit" disabled={save.isPending} aria-busy={save.isPending || undefined}>
                {t.save}
              </Button>
            </div>
          </form>
        </div>
      </Panel>
    </div>
  );
}

function DeleteAddress() {
  const remove = useDeleteKit();
  const toast = useToast();
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="secondary">
          <Trash2 />
          {t.delete}
        </Button>
      </DialogTrigger>
      <ConfirmDialog
        title={t.deleteConfirm}
        description={t.deleteHint}
        action={t.delete}
        pending={remove.isPending}
        error={remove.error?.message}
        onConfirm={() =>
          remove.mutate(undefined, {
            onSuccess: () => {
              toast({ title: t.deleted, tone: "success" });
              setOpen(false);
            },
          })
        }
      />
    </Dialog>
  );
}
