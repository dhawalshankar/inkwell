import { useState } from "react";
import { useLinkToken } from "../../api/auth";
import { ApiError, fieldError, formError } from "../../api/client";
import { useSaveShipping, useShipping, type Shipping as ShippingInfo } from "../../api/contests";
import type { Address } from "../../api/judge";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { useTitle } from "../../lib/useTitle";
import { Button, Card, CardBody, EmptyState, Field, FormError, Query, Skeleton, useToast } from "../../ui";

const t = de.shipping;
const kit = de.judge.kit;

// Shipping is /gewinnspiel/versand#<token>, where a winner leaves the
// address for their prize. The link from the winner mail is the only key.
export default function Shipping() {
  useTitle(t.title);
  const token = useLinkToken();
  const query = useShipping(token);
  if (token === "" || (query.error instanceof ApiError && query.error.status === 404)) {
    return (
      <EmptyState title={t.invalidTitle} titleAs="h1">
        <p>{t.invalidHint}</p>
      </EmptyState>
    );
  }
  return (
    <div className="mx-auto flex w-full max-w-2xl flex-col gap-6">
      <h1 className="text-3xl">{t.title}</h1>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(info) =>
          info.enabled ? (
            <AddressForm token={token} info={info} />
          ) : (
            <Card>
              <EmptyState title={t.disabledTitle}>
                <p>{t.disabledHint}</p>
              </EmptyState>
            </Card>
          )
        }
      </Query>
    </div>
  );
}

const fields = ["name", "street", "extra", "zip", "city", "country"];

function AddressForm({ token, info }: { token: string; info: ShippingInfo }) {
  const save = useSaveShipping(token);
  const toast = useToast();
  const [form, setForm] = useState<Address>({ name: "", street: "", extra: "", zip: "", city: "", country: kit.defaultCountry });
  const set = (key: keyof Address) => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [key]: e.target.value }));
  const err = save.error;
  return (
    <Card>
      <CardBody className="flex flex-col gap-4">
        <p>{t.intro(info.name, info.contest)}</p>
        {info.prize && <p className="font-medium">{t.prize(info.prize)}</p>}
        {info.hasAddress && info.addressAt ? (
          <p role="status" className="text-sm">
            <span className="font-semibold">{t.savedTitle}</span> {t.savedAt(formatDateTime(info.addressAt) ?? "")}
          </p>
        ) : null}
        <p className="text-sm text-muted">{t.privacy}</p>
        <form className="flex flex-col gap-3" onSubmit={onSubmit(() => save.mutate(form, { onSuccess: () => toast({ title: t.saved, tone: "success" }) }))}>
          <Field label={kit.name} autoComplete="name" required maxLength={100} value={form.name} error={fieldError(err, "name")} onChange={set("name")} />
          <Field label={kit.street} autoComplete="address-line1" required maxLength={200} value={form.street} error={fieldError(err, "street")} onChange={set("street")} />
          <Field label={kit.extra} autoComplete="address-line2" maxLength={200} value={form.extra} error={fieldError(err, "extra")} onChange={set("extra")} />
          <div className="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-[10rem_1fr]">
            <Field label={kit.zip} autoComplete="postal-code" required maxLength={100} value={form.zip} error={fieldError(err, "zip")} onChange={set("zip")} />
            <Field label={kit.city} autoComplete="address-level2" required maxLength={100} value={form.city} error={fieldError(err, "city")} onChange={set("city")} />
          </div>
          <Field label={kit.country} autoComplete="country-name" required maxLength={100} value={form.country} error={fieldError(err, "country")} onChange={set("country")} />
          <FormError>{formError(err, fields)}</FormError>
          <div className="flex justify-end">
            <Button type="submit" disabled={save.isPending} aria-busy={save.isPending || undefined}>
              {kit.save}
            </Button>
          </div>
        </form>
      </CardBody>
    </Card>
  );
}
