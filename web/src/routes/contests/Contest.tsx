import { ArrowLeft } from "lucide-react";
import { useId, useState } from "react";
import { Link, useParams } from "react-router";
import { ApiError, fieldError, formError } from "../../api/client";
import { useContest, useEnterContest, type PublicContest } from "../../api/contests";
import { onSubmit } from "../../features/AuthCard";
import { Markdown } from "../../features/Markdown";
import { de } from "../../i18n/de";
import { useTitle } from "../../lib/useTitle";
import { Button, Card, CardBody, EmptyState, ErrorState, Field, FormError, Skeleton } from "../../ui";
import { contestWhen, PhaseBadge } from "./Contests";

const t = de.contests;

function BackLink() {
  return (
    <Link to="/gewinnspiel" className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft className="size-4" /> {t.back}
    </Link>
  );
}

// Contest is /gewinnspiel/:slug: what there is to win and, while it runs,
// the entry form.
export default function Contest() {
  const { slug } = useParams();
  const query = useContest(slug);
  const missing = query.error instanceof ApiError && query.error.status === 404;
  const c = query.data?.contest;
  useTitle(missing ? t.notFound : c?.title);
  if (missing) {
    return (
      <>
        <BackLink />
        <EmptyState titleAs="h1" title={t.notFound} />
      </>
    );
  }
  if (c) {
    return (
      <div>
        <BackLink />
        <div className="grid items-start gap-8 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
          <article className="flex flex-col gap-4">
            <div className="flex flex-wrap items-center gap-2">
              <PhaseBadge phase={c.phase} />
              <span className="text-sm text-muted tabular-nums">{contestWhen(c)}</span>
            </div>
            <h1 className="text-4xl break-words">{c.title}</h1>
            {c.prize && (
              <p>
                <span className="label-caps text-muted">{t.prize}</span> {c.prize} · {t.winners(c.winners)}
              </p>
            )}
            {c.description && <Markdown source={c.description} />}
          </article>
          {c.phase === "open" ? <EntryForm contest={c} /> : <Closed contest={c} />}
        </div>
      </div>
    );
  }
  if (query.isError && !query.isFetching) return <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />;
  return <Skeleton className="h-96" />;
}

function Closed({ contest: c }: { contest: PublicContest }) {
  const text = c.phase === "upcoming" ? t.closedUpcoming : c.phase === "drawn" ? t.closedDrawn : t.closedEnded;
  return (
    <Card>
      <CardBody>
        <p>{text}</p>
      </CardBody>
    </Card>
  );
}

const fields = ["name", "email", "answer", "consent"];

function EntryForm({ contest: c }: { contest: PublicContest }) {
  const f = t.form;
  const enter = useEnterContest(c.slug);
  const consentId = useId();
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [answer, setAnswer] = useState("");
  const [consent, setConsent] = useState(false);
  const [website, setWebsite] = useState("");
  const err = enter.error;
  if (enter.isSuccess) {
    return (
      <Card role="status">
        <CardBody className="flex flex-col gap-2">
          <h2 className="text-xl">{f.sentTitle}</h2>
          <p>{f.sentBody}</p>
        </CardBody>
      </Card>
    );
  }
  const consentError = fieldError(err, "consent");
  return (
    <Card>
      <CardBody>
        <h2 className="mb-4 text-xl">{f.title}</h2>
        <form className="relative flex flex-col gap-4" noValidate onSubmit={onSubmit(() => enter.mutate({ name, email, answer, consent, website }))}>
          <Field label={f.nameLabel} autoComplete="name" required maxLength={80} value={name} error={fieldError(err, "name")} onChange={(e) => setName(e.target.value)} />
          <Field
            label={f.emailLabel}
            type="email"
            autoComplete="email"
            required
            hint={f.emailHint}
            value={email}
            error={fieldError(err, "email")}
            onChange={(e) => setEmail(e.target.value)}
          />
          {c.question && (
            <Field label={`${f.answerLabel}: ${c.question}`} required maxLength={200} value={answer} error={fieldError(err, "answer")} onChange={(e) => setAnswer(e.target.value)} />
          )}
          <div aria-hidden className="absolute -left-[9999px] size-px overflow-hidden">
            <label>
              {f.honeypot}
              <input type="text" name="website" tabIndex={-1} autoComplete="off" value={website} onChange={(e) => setWebsite(e.target.value)} />
            </label>
          </div>
          <div className="flex flex-col gap-1">
            <div className="flex items-start gap-3">
              <input
                id={consentId}
                type="checkbox"
                className="mt-0.5 size-5 shrink-0 accent-[var(--accent)]"
                checked={consent}
                aria-invalid={consentError ? true : undefined}
                aria-describedby={consentError ? `${consentId}-error` : undefined}
                onChange={(e) => setConsent(e.target.checked)}
              />
              <label htmlFor={consentId} className="text-sm">
                {f.consent} <Link to="/datenschutz" className="underline">{f.consentLink}</Link>.
              </label>
            </div>
            {consentError && (
              <p id={`${consentId}-error`} role="alert" className="text-xs text-danger">
                {consentError}
              </p>
            )}
          </div>
          <p className="text-xs text-muted">{f.retention}</p>
          <FormError>{formError(err, fields)}</FormError>
          <div>
            <Button type="submit" disabled={enter.isPending} aria-busy={enter.isPending || undefined}>
              {enter.isPending ? f.sending : f.send}
            </Button>
          </div>
        </form>
      </CardBody>
    </Card>
  );
}
