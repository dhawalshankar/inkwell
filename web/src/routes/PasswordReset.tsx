import { useState, type ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import { useLink, useLinkToken, useReset, useResetRequest } from "../api/auth";
import { AuthCard, onSubmit, usePasswordPair } from "../features/AuthCard";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Button, EmptyState, Field, FormError, Skeleton, useToast } from "../ui";

const t = de.auth;

// PasswordReset is /passwort-reset (ask for a link) and /passwort-reset#<token> (use it).
export default function PasswordReset() {
  useTitle(t.resetTitle);
  const token = useLinkToken();
  return token ? <SetPassword key={token} token={token} /> : <RequestLink />;
}

function RequestLink() {
  const [email, setEmail] = useState("");
  const request = useResetRequest();
  if (request.isSuccess) {
    return (
      <AuthCard title={t.resetTitle}>
        <p role="status">{t.resetSent(request.variables)}</p>
        <Link to="/login" className="text-sm">
          {t.toLogin}
        </Link>
      </AuthCard>
    );
  }
  return (
    <AuthCard title={t.resetTitle} intro={t.resetIntro}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(() => request.mutate(email.trim()))}>
        <Field label={t.email} type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} />
        <FormError>{request.error?.message}</FormError>
        <Button type="submit" disabled={request.isPending} className="justify-center">
          {t.resetSend}
        </Button>
      </form>
    </AuthCard>
  );
}

function SetPassword({ token }: { token: string }) {
  const link = useLink("reset", token);
  const reset = useReset();
  const pair = usePasswordPair();
  const [mismatch, setMismatch] = useState<string | null>(null);
  const navigate = useNavigate();
  const toast = useToast();

  if (link.isPending) return <AuthCard title={t.resetTitle}><Skeleton className="h-40" /></AuthCard>;
  if (link.isError) return <InvalidLink hint={t.linkInvalidReset} action={<Link to="/passwort-reset">{t.newLink}</Link>} />;

  const submit = () => {
    const err = pair.check();
    setMismatch(err);
    if (err) return;
    reset.mutate(
      { token, password: pair.password },
      {
        onSuccess: () => {
          toast({ title: t.passwordChanged, tone: "success" });
          navigate("/konto", { replace: true });
        },
      },
    );
  };
  return (
    <AuthCard title={t.resetTitle} intro={t.resetFor(link.data.email)}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
        <input type="email" autoComplete="username" value={link.data.email} readOnly hidden />
        {pair.fields}
        <FormError>{mismatch ?? reset.error?.message}</FormError>
        <Button type="submit" disabled={reset.isPending} className="justify-center">
          {t.resetSet}
        </Button>
      </form>
    </AuthCard>
  );
}

export function InvalidLink({ hint, action }: { hint: string; action?: ReactNode }) {
  return (
    <EmptyState titleAs="h1" title={<span className="text-2xl">{t.linkInvalid}</span>}>
      <p>{hint}</p>
      {action}
    </EmptyState>
  );
}
