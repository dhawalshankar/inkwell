import { useState } from "react";
import type { Consent } from "../api/manager";
import { de } from "../i18n/de";
import { formatDay } from "../lib/format";
import { Button, Card, CardBody, CardHeader, CardTitle, Dialog, FormError, useToast } from "../ui";
import { ConfirmDialog } from "./admin/ConfirmDialog";

const t = de.consent;

// ConsentCard gives or withdraws the consent to publish personal data, for a
// team on /manager/profil and for a streamer on /streamer/profil.
export function ConsentCard({
  intro,
  consent,
  missing,
  withdrawHint,
  canConsent,
  notOwner,
  onChange,
  pending,
  error,
}: {
  intro: string;
  consent: Consent | null;
  missing: string;
  withdrawHint: string;
  canConsent: boolean;
  notOwner: string;
  onChange: (consent: boolean, onSuccess: () => void) => void;
  pending: boolean;
  error?: string;
}) {
  const toast = useToast();
  const [confirming, setConfirming] = useState(false);
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.title}</CardTitle>
      </CardHeader>
      <CardBody className="flex flex-col gap-4">
        <p className="text-sm text-muted">{intro}</p>
        <p className="text-sm font-medium">{consent ? t.given(formatDay(consent.at) ?? consent.at, consent.by) : missing}</p>
        {!confirming && <FormError>{error}</FormError>}
        <div className="flex flex-wrap justify-end gap-2">
          {consent ? (
            <Button variant="secondary" disabled={pending} onClick={() => setConfirming(true)}>
              {t.withdraw}
            </Button>
          ) : canConsent ? (
            <Button disabled={pending} aria-busy={pending || undefined} onClick={() => onChange(true, () => toast({ title: t.saved, tone: "success" }))}>
              {t.give}
            </Button>
          ) : (
            <p className="text-sm text-muted">{notOwner}</p>
          )}
        </div>
      </CardBody>
      <Dialog open={confirming} onOpenChange={setConfirming}>
        {confirming && (
          <ConfirmDialog
            title={t.withdrawConfirm}
            description={withdrawHint}
            action={t.withdrawAction}
            pending={pending}
            error={error}
            onConfirm={() =>
              onChange(false, () => {
                setConfirming(false);
                toast({ title: t.withdrawn, tone: "success" });
              })
            }
          />
        )}
      </Dialog>
    </Card>
  );
}
