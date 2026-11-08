import { useState, type ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import { useLink, useLinkToken, useSignup, type LinkResponse } from "../api/auth";
import { AuthCard, onSubmit, usePasswordPair } from "../features/AuthCard";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Button, Field, FormError, Skeleton, useToast } from "../ui";
import { InvalidLink } from "./PasswordReset";

const t = de.auth;

// Signup is /account-signup#<token>: an invited account sets its name and password.
export default function Signup() {
  useTitle(t.signupTitle);
  const token = useLinkToken();
  return <SignupForm key={token} token={token} title={t.signupTitle} intro={(link) => t.signupFor(link.email)} next="/konto" />;
}

type FormProps = {
  token: string;
  title: string;
  // The heading once the link is checked; title until then.
  heading?: (link: LinkResponse) => string;
  intro: (link: LinkResponse) => ReactNode;
  // Where the new account goes once it is set up.
  next: string;
};

export function SignupForm({ token, title, heading, intro, next }: FormProps) {
  const link = useLink("invite", token);
  const signup = useSignup();
  const pair = usePasswordPair();
  const [name, setName] = useState("");
  const [mismatch, setMismatch] = useState<string | null>(null);
  const navigate = useNavigate();
  const toast = useToast();

  if (link.isPending) return <AuthCard title={title}><Skeleton className="h-56" /></AuthCard>;
  if (link.isError) return <InvalidLink hint={t.linkInvalidInvite} action={<Link to="/login">{t.toLogin}</Link>} />;

  const submit = () => {
    const err = pair.check();
    setMismatch(err);
    if (err) return;
    signup.mutate(
      { token, name: name.trim(), password: pair.password },
      {
        onSuccess: (me) => {
          toast({ title: t.welcome(me.account?.name ?? name), tone: "success" });
          navigate(next, { replace: true });
        },
      },
    );
  };
  return (
    <AuthCard title={heading?.(link.data) ?? title} intro={intro(link.data)}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
        <input type="email" autoComplete="username" value={link.data.email} readOnly hidden />
        <Field
          label={t.name}
          autoComplete="name"
          required
          maxLength={60}
          value={name}
          onChange={(e) => setName(e.target.value)}
          hint={t.nameHint}
        />
        {pair.fields}
        <FormError>{mismatch ?? signup.error?.message}</FormError>
        <Button type="submit" disabled={signup.isPending} className="justify-center">
          {t.signupSubmit}
        </Button>
      </form>
    </AuthCard>
  );
}
