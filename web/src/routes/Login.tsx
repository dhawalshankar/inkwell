import { useState } from "react";
import { Link, Navigate, useNavigate, useSearchParams } from "react-router";
import { safeNext, useLogin, useMe } from "../api/auth";
import { AuthCard, onSubmit } from "../features/AuthCard";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Button, Field, FormError } from "../ui";

export default function Login() {
  const t = de.auth;
  useTitle(t.login);
  const [params] = useSearchParams();
  const next = safeNext(params.get("next"));
  const navigate = useNavigate();
  const { account } = useMe();
  const login = useLogin();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");

  if (account && !login.isSuccess) return <Navigate to={next} replace />;
  const submit = () => login.mutate({ email, password }, { onSuccess: () => navigate(next, { replace: true }) });

  return (
    <AuthCard title={t.login} intro={t.loginIntro}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
        <Field label={t.email} type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} />
        <Field
          label={t.password}
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <FormError>{login.error?.message}</FormError>
        <Button type="submit" disabled={login.isPending} className="justify-center">
          {t.login}
        </Button>
      </form>
      <Link to="/passwort-reset" className="text-sm">
        {t.forgot}
      </Link>
    </AuthCard>
  );
}
