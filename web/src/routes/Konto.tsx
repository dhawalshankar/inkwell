import { Download } from "lucide-react";
import { useState } from "react";
import { Link, Navigate, useNavigate } from "react-router";
import { useChangePassword, useLogout, useMe } from "../api/auth";
import { useDeputyTeams } from "../api/managerDachDeputies";
import { onSubmit, usePasswordPair } from "../features/AuthCard";
import { de } from "../i18n/de";
import { managerDachDeputies } from "../i18n/de/managerDachDeputies";
import { useTitle } from "../lib/useTitle";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, Field, FormError, Skeleton, useToast } from "../ui";

const t = de.auth;

// Konto is /konto: who is logged in, a password change and logout.
export default function Konto() {
  useTitle(t.account);
  const { account, isPending } = useMe();
  const logout = useLogout();
  const navigate = useNavigate();
  const toast = useToast();
  const deputyTeams = useDeputyTeams(!!account && !account.roles.includes("admin"));

  if (isPending) return <Skeleton className="h-64" />;
  if (!account) return logout.isSuccess ? <Navigate to="/" replace /> : <Navigate to="/login?next=/konto" replace />;

  const doLogout = () =>
    logout.mutate({}, {
      onSuccess: () => {
        toast({ title: t.loggedOut });
        navigate("/", { replace: true });
      },
    });
  return (
    <div className="mx-auto flex w-full max-w-xl flex-col gap-6">
      <h1 className="text-3xl">{t.account}</h1>
      <Card>
        <CardBody className="flex flex-col gap-4">
          <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
            <dt className="text-muted">{t.name}</dt>
            <dd>{account.name}</dd>
            <dt className="text-muted">{t.email}</dt>
            <dd className="break-all">{account.email}</dd>
            <dt className="text-muted">{t.roles}</dt>
            <dd className="flex flex-wrap gap-1.5">
              {account.roles.length === 0 ? t.noRoles : account.roles.map((r) => <Badge key={r}>{t.roleNames[r]}</Badge>)}
            </dd>
          </dl>
          <div className="flex flex-wrap gap-2">
            {account.roles.includes("admin") && (
              <Button asChild>
                <Link to="/admin">{de.admin.toAdmin}</Link>
              </Button>
            )}
            {account.roles.includes("manager") && (
              <Button asChild variant={account.roles.includes("admin") ? "secondary" : undefined}>
                <Link to="/manager">{de.manager.toManager}</Link>
              </Button>
            )}
            {(deputyTeams.data?.length ?? 0) > 0 && (
              <Button asChild variant={account.roles.length > 0 ? "secondary" : undefined}>
                <Link to="/stellvertretung">{managerDachDeputies.page.toPage}</Link>
              </Button>
            )}
            {account.roles.includes("judge") && (
              <Button asChild variant={account.roles.includes("admin") || account.roles.includes("manager") ? "secondary" : undefined}>
                <Link to="/judge">{de.judge.toJudge}</Link>
              </Button>
            )}
            {account.roles.includes("streamer") && (
              <Button asChild variant={account.roles.some((r) => r !== "streamer") ? "secondary" : undefined}>
                <Link to="/streamer">{de.streamer.toStreamer}</Link>
              </Button>
            )}
            <Button variant="secondary" onClick={doLogout} disabled={logout.isPending}>
              {t.logout}
            </Button>
          </div>
        </CardBody>
      </Card>
      <ChangePassword email={account.email} />
      <Card>
        <CardHeader>
          <CardTitle>{t.dataTitle}</CardTitle>
        </CardHeader>
        <CardBody className="flex flex-col items-start gap-4">
          <p className="text-sm text-muted">{t.dataIntro}</p>
          <Button variant="secondary" asChild>
            <a href="/api/auth/export" download>
              <Download />
              {t.dataDownload}
            </a>
          </Button>
        </CardBody>
      </Card>
    </div>
  );
}

function ChangePassword({ email }: { email: string }) {
  const change = useChangePassword();
  const pair = usePasswordPair();
  const [current, setCurrent] = useState("");
  const [mismatch, setMismatch] = useState<string | null>(null);
  const toast = useToast();

  const submit = () => {
    const err = pair.check();
    setMismatch(err);
    if (err) return;
    change.mutate(
      { current, password: pair.password },
      {
        onSuccess: () => {
          setCurrent("");
          pair.reset();
          toast({ title: t.passwordChanged, tone: "success" });
        },
      },
    );
  };
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.changePassword}</CardTitle>
      </CardHeader>
      <CardBody>
        <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
          <p className="text-sm text-muted">{t.changePasswordHint}</p>
          <input type="email" autoComplete="username" value={email} readOnly hidden />
          <Field
            label={t.currentPassword}
            type="password"
            autoComplete="current-password"
            required
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
          />
          {pair.fields}
          <FormError>{mismatch ?? change.error?.message}</FormError>
          <Button type="submit" disabled={change.isPending} className="self-start">
            {t.changePassword}
          </Button>
        </form>
      </CardBody>
    </Card>
  );
}
