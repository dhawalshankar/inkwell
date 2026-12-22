import { RotateCcw } from "lucide-react";
import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useMe } from "../api/auth";
import { useDemo, useResetDemo, useResetFailed, type Demo as DemoData, type DemoStep } from "../api/demo";
import { ConfirmDialog } from "../features/admin/ConfirmDialog";
import { demoAccountName, demoGroup, useDemoLogins } from "../features/demoLogins";
import { de } from "../i18n/de";
import { formatDateTime } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Button, Card, CardBody, CardTitle, Dialog, DialogTrigger, FormError, Query, Select, Skeleton, Tabs, TabsContent, TabsList, TabsTrigger } from "../ui";

const t = de.demo;

// Demo is /demo on a test site: the prepared steps of each test group, the
// accounts to take them with, and the reset.
export default function Demo() {
  useTitle(t.title);
  const query = useDemo();
  const failed = useResetFailed(query.data);
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h1 className="text-3xl">{t.title}</h1>
        <p className="max-w-prose text-muted">{t.intro}</p>
        <p className="max-w-prose text-sm text-muted">{t.shared}</p>
      </div>
      <Query query={query} loading={<Skeleton className="h-96" />}>
        {(demo) => (
          <>
            {demo.groups.length > 0 && <Groups demo={demo} />}
            <Reset demo={demo} failed={failed} />
          </>
        )}
      </Query>
    </div>
  );
}

function Groups({ demo }: { demo: DemoData }) {
  const [params, setParams] = useSearchParams();
  const names = demo.groups.map((g) => g.name);
  const wanted = params.get("gruppe") ?? demoGroup.get();
  // By index: Radix makes ids of the values, which mustn't have spaces.
  const group = Math.max(0, wanted ? names.indexOf(wanted) : 0);
  const pick = (index: string) => {
    const name = names[Number(index)];
    demoGroup.set(name);
    setParams({ gruppe: name }, { replace: true });
  };
  return (
    <Tabs value={String(group)} onValueChange={pick}>
      <TabsList aria-label={t.groups} className="flex-wrap max-sm:rounded-2xl">
        {names.map((name, i) => (
          <TabsTrigger key={name} value={String(i)}>
            {name}
          </TabsTrigger>
        ))}
      </TabsList>
      {demo.groups.map((g, i) => (
        <TabsContent key={g.name} value={String(i)}>
          <Card className="overflow-hidden">
            <ol className="divide-y divide-border">
              {g.steps.map((s) => (
                <Step key={s.title + s.path} step={s} disabled={demo.resetting} />
              ))}
            </ol>
          </Card>
        </TabsContent>
      ))}
    </Tabs>
  );
}

function Step({ step, disabled }: { step: DemoStep; disabled: boolean }) {
  const { account } = useMe();
  const demo = useDemoLogins();
  const logins = step.logins.flatMap((email) => demo.logins.filter((l) => l.email === email));
  return (
    <li className="flex flex-col gap-3 px-4 py-4 sm:px-6 md:flex-row md:items-center md:justify-between md:gap-6">
      <div className="flex min-w-0 flex-col gap-1">
        <h2 className="text-base font-semibold">{step.title}</h2>
        <p className="max-w-prose text-sm text-muted">{step.text}</p>
        <FormError>{demo.error?.message}</FormError>
      </div>
      <div className="flex shrink-0 flex-wrap gap-2">
        {logins.map((l) => {
          const name = demoAccountName(l);
          if (l.email === account?.email) {
            return (
              <Button key={l.email} asChild size="sm">
                <Link to={step.path} aria-label={t.openStep(step.title, t.open(name))}>
                  {t.open(name)}
                </Link>
              </Button>
            );
          }
          return (
            <Button
              key={l.email}
              variant="secondary"
              size="sm"
              disabled={disabled || demo.isPending}
              aria-label={t.openStep(step.title, t.openAs(name))}
              onClick={() => demo.login(l, { to: step.path })}
            >
              {t.openAs(name)}
            </Button>
          );
        })}
      </div>
    </li>
  );
}

function Reset({ demo, failed }: { demo: DemoData; failed: boolean }) {
  const { account } = useMe();
  const accounts = useDemoLogins();
  const reset = useResetDemo();
  const [open, setOpen] = useState(false);
  const [picked, setPicked] = useState<string>();
  const now = demo.scenarios.find((s) => s.id === demo.scenario);
  const next = demo.scenarios.find((s) => s.id === picked) ?? now ?? demo.scenarios[0];
  const isAdmin = account?.roles.includes("admin");
  const admin = accounts.logins.find((l) => !l.group);
  return (
    <Card>
      <CardBody className="flex flex-col gap-4">
        <CardTitle>{t.reset.title}</CardTitle>
        {now && <p className="text-sm">{t.state(now.name, formatDateTime(demo.builtAt) ?? demo.builtAt)}</p>}
        <p className="max-w-prose text-sm text-muted">{t.reset.hint}</p>
        <div role="status">{demo.resetting && <p className="text-sm font-medium">{t.reset.running}</p>}</div>
        {isAdmin && next ? (
          <>
            <div className="flex flex-wrap items-end gap-3">
              <Select
                label={t.reset.scenario}
                value={next.id}
                onValueChange={setPicked}
                options={demo.scenarios.map((s) => ({ value: s.id, label: s.name }))}
                disabled={demo.resetting}
              />
              <Dialog open={open} onOpenChange={setOpen}>
                <DialogTrigger asChild>
                  <Button variant="danger" disabled={demo.resetting}>
                    <RotateCcw />
                    {t.reset.action}
                  </Button>
                </DialogTrigger>
                <ConfirmDialog
                  title={t.reset.confirmTitle}
                  description={t.reset.confirm(next.name)}
                  action={t.reset.action}
                  pending={reset.isPending}
                  error={reset.error?.message}
                  onConfirm={() => reset.mutate(next.id, { onSuccess: () => setOpen(false) })}
                />
              </Dialog>
            </div>
            <p className="max-w-prose text-sm text-muted">{next.description}</p>
          </>
        ) : (
          admin && (
            <div className="flex flex-wrap items-center gap-3">
              <p className="text-sm text-muted">{t.reset.adminOnly}</p>
              <Button variant="secondary" size="sm" disabled={demo.resetting || accounts.isPending} onClick={() => accounts.login(admin, { to: "/demo" })}>
                {t.reset.asAdmin}
              </Button>
            </div>
          )
        )}
        <FormError>{failed ? t.reset.failed : undefined}</FormError>
      </CardBody>
    </Card>
  );
}
