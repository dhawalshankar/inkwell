import { useState } from "react";
import { Link, Navigate, useNavigate, useSearchParams } from "react-router";
import { safeNext, useLogin, useMe } from "../api/auth";
import { AuthCard, onSubmit } from "../features/AuthCard";
import { demoAccountName, demoGroups, useDemoLogins } from "../features/demoLogins";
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
  const demo = useDemoLogins(params.has("next") ? next : undefined);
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
      {demo.logins.length > 0 && (
        <section aria-labelledby="demo-logins" className="flex flex-col gap-3 border-t border-border pt-4">
          <h2 id="demo-logins" className="text-lg">
            {t.demoLogins}
          </h2>
          <p className="text-sm text-muted">{t.demoHint}</p>
          {demoGroups(demo.logins).map((g) => (
            <div key={g.name} className="flex flex-col gap-2">
              {g.name && <h3 className="text-sm font-semibold">{g.name}</h3>}
              <div className="flex flex-wrap gap-2">
                {g.logins.map((l) => (
                  <Button key={l.email} variant="secondary" size="sm" disabled={demo.isPending} aria-label={l.name} onClick={() => demo.login(l)}>
                    {demoAccountName(l)}
                  </Button>
                ))}
              </div>
            </div>
          ))}
          <FormError>{demo.error?.message}</FormError>
        </section>
      )}
    </AuthCard>
  );
}
