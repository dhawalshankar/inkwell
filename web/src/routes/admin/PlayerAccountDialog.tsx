import { useState } from "react";
import type { AdminPlayer } from "../../api/admin";
import { usePlayerAccount, useRevokePlayerAccount, useVerifyPlayerAccount, type PlayerAccount } from "../../api/adminPlayerAccount";
import { fieldError, formError } from "../../api/client";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Badge, Button, DialogCancel, DialogContent, Field, FormError, Query, Skeleton, useToast } from "../../ui";

const t = de.admin.playerAccount;
const common = de.admin;

export function PlayerAccountDialog({ player, onDone }: { player: AdminPlayer; onDone: () => void }) {
  const query = usePlayerAccount(player.id);
  return (
    <DialogContent title={t.title(player.name)} description={t.intro} className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
      <Query query={query} loading={<Skeleton className="h-40" />}>
        {(data) =>
          data.account ? (
            <RevokeForm player={player} account={data.account} onDone={onDone} />
          ) : (
            <VerifyForm player={player} onDone={onDone} />
          )
        }
      </Query>
    </DialogContent>
  );
}

function VerifyForm({ player, onDone }: { player: AdminPlayer; onDone: () => void }) {
  const verify = useVerifyPlayerAccount(player.id);
  const toast = useToast();
  const [email, setEmail] = useState("");
  const [reason, setReason] = useState("");
  const err = verify.error;
  const save = () =>
    verify.mutate(
      { email: email.trim(), reason: reason.trim() },
      {
        onSuccess: () => {
          toast({ title: t.verified(player.name), tone: "success" });
          onDone();
        },
      },
    );
  return (
    <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
      <p className="text-sm text-muted">{t.none}</p>
      <Field label={t.emailLabel} type="email" required autoComplete="off" value={email} error={fieldError(err, "email")} onChange={(e) => setEmail(e.target.value)} />
      <Field
        label={t.reasonLabel}
        required
        maxLength={500}
        value={reason}
        hint={t.reasonHint}
        error={fieldError(err, "reason")}
        onChange={(e) => setReason(e.target.value)}
      />
      <FormError>{formError(err, ["email", "reason"])}</FormError>
      <div className="flex justify-end gap-2">
        <DialogCancel>{common.cancel}</DialogCancel>
        <Button type="submit" disabled={verify.isPending}>
          {t.verify}
        </Button>
      </div>
    </form>
  );
}

function RevokeForm({ player, account, onDone }: { player: AdminPlayer; account: PlayerAccount; onDone: () => void }) {
  const revoke = useRevokePlayerAccount(player.id);
  const toast = useToast();
  const [reason, setReason] = useState("");
  const err = revoke.error;
  const save = () =>
    revoke.mutate(
      { accountId: account.accountId, reason: reason.trim() },
      {
        onSuccess: () => {
          toast({ title: t.revoked(player.name), tone: "success" });
          onDone();
        },
      },
    );
  return (
    <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
      <dl className="flex flex-col gap-1 rounded-xl border border-border p-3.5 text-sm">
        <dt className="sr-only">{t.emailLabel}</dt>
        <dd className="flex flex-wrap items-center gap-2 font-medium">
          {account.name} <span className="text-muted">{account.email}</span>
          {account.disabled && <Badge tone="danger">{t.disabled}</Badge>}
        </dd>
        <dd className="text-muted">{t.verifiedOn(formatDateTime(account.verifiedAt) ?? account.verifiedAt, account.verifiedBy)}</dd>
        <dt className="mt-2 font-medium">{t.reasonShown}</dt>
        <dd>{account.reason}</dd>
      </dl>
      <Field
        label={t.revokeLabel}
        required
        maxLength={500}
        value={reason}
        hint={t.revokeHint}
        error={fieldError(err, "reason")}
        onChange={(e) => setReason(e.target.value)}
      />
      <FormError>{formError(err, ["reason"])}</FormError>
      <div className="flex justify-end gap-2">
        <DialogCancel>{common.cancel}</DialogCancel>
        <Button type="submit" variant="danger" disabled={revoke.isPending}>
          {t.revoke}
        </Button>
      </div>
    </form>
  );
}
