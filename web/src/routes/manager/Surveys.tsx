import { useId, useState } from "react";
import type { Answers, Question } from "../../api/adminSurveys";
import { fieldError, formError } from "../../api/client";
import { useAnswerSurvey, useManagerSurveys, type ManagerSurvey } from "../../api/managerSurveys";
import { onSubmit } from "../../features/AuthCard";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, EmptyState, FormError, Query, Skeleton, useToast } from "../../ui";
import { useManagerContext } from "./context";

const t = de.manager.surveys;

export default function Surveys() {
  const { slug } = useManagerContext();
  const query = useManagerSurveys(slug);
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {({ surveys }) =>
          surveys.length === 0 ? (
            <EmptyState title={t.empty} />
          ) : (
            <div className="flex flex-col gap-6">
              {surveys.map((sv) => (
                <SurveyCard key={`${slug}-${sv.id}`} slug={slug} survey={sv} />
              ))}
            </div>
          )
        }
      </Query>
    </div>
  );
}

function SurveyCard({ slug, survey }: { slug: string; survey: ManagerSurvey }) {
  const headingId = useId();
  const open = survey.state === "open";
  return (
    <section aria-labelledby={headingId}>
      <Card>
        <CardHeader className="flex-wrap">
          <CardTitle id={headingId}>{survey.title}</CardTitle>
          <div className="flex flex-wrap items-center gap-2">
            <Badge tone={!open ? "neutral" : survey.submittedAt ? "success" : "warning"}>{!open ? t.closed : survey.submittedAt ? t.answered : t.notAnswered}</Badge>
            {open && survey.closesAt && <span className="text-sm text-muted">{t.closesAt(formatDateTime(survey.closesAt) ?? "")}</span>}
          </div>
        </CardHeader>
        <CardBody className="flex flex-col gap-4">
          {survey.intro && <p className="max-w-prose text-sm whitespace-pre-line">{survey.intro}</p>}
          {survey.submittedAt && <p className="text-sm text-muted">{t.submittedAt(formatDateTime(survey.submittedAt) ?? "")}</p>}
          {open ? <AnswerForm slug={slug} survey={survey} /> : <ClosedAnswers survey={survey} />}
        </CardBody>
      </Card>
    </section>
  );
}

function ClosedAnswers({ survey }: { survey: ManagerSurvey }) {
  return (
    <dl className="flex flex-col gap-3 text-sm">
      {survey.questions.map((q) => {
        const v = survey.answers?.[q.id];
        return (
          <div key={q.id}>
            <dt className="font-medium">{q.label}</dt>
            <dd className="whitespace-pre-wrap break-words text-muted">
              {v === undefined ? t.noAnswer : typeof v === "boolean" ? (v ? t.yes : t.no) : Array.isArray(v) ? v.join(", ") : v}
            </dd>
          </div>
        );
      })}
    </dl>
  );
}

function AnswerForm({ slug, survey }: { slug: string; survey: ManagerSurvey }) {
  const answer = useAnswerSurvey(slug);
  const toast = useToast();
  const [answers, setAnswers] = useState<Answers>(survey.answers ?? {});
  const set = (id: string, value: Answers[string]) => setAnswers((a) => ({ ...a, [id]: value }));
  const submit = () => answer.mutate({ id: survey.id, answers }, { onSuccess: () => toast({ title: t.saved, tone: "success" }) });
  return (
    <form className="flex flex-col gap-5" onSubmit={onSubmit(submit)}>
      {survey.questions.map((q) => (
        <QuestionInput key={q.id} question={q} value={answers[q.id]} error={fieldError(answer.error, q.id)} onChange={(v) => set(q.id, v)} />
      ))}
      <FormError>{formError(answer.error, survey.questions.map((q) => q.id))}</FormError>
      <div className="flex justify-end">
        <Button type="submit" disabled={answer.isPending} aria-busy={answer.isPending || undefined}>
          {survey.submittedAt ? t.update : t.save}
        </Button>
      </div>
    </form>
  );
}

const inputClass = "mt-0.5 size-5 shrink-0 accent-[var(--accent)]";

function QuestionInput({ question: q, value, error, onChange }: { question: Question; value: Answers[string] | undefined; error?: string; onChange: (v: Answers[string]) => void }) {
  const id = useId();
  const label = (
    <>
      {q.label}
      {q.required && <span className="ml-2 text-xs font-normal text-muted">{t.required}</span>}
    </>
  );
  const errorText = error && (
    <p role="alert" className="text-xs text-danger">
      {error}
    </p>
  );
  if (q.kind === "text") {
    return <TextArea label={q.label} hint={q.required ? t.required : undefined} maxLength={2000} value={typeof value === "string" ? value : ""} error={error} onChange={(e) => onChange(e.target.value)} />;
  }
  const choices = q.kind === "yesno" ? [t.yes, t.no] : q.options;
  const picked = (c: string) => (q.kind === "multi" ? Array.isArray(value) && value.includes(c) : q.kind === "yesno" ? value === (c === t.yes) && typeof value === "boolean" : value === c);
  const pick = (c: string, checked: boolean) => {
    if (q.kind === "multi") {
      const current = Array.isArray(value) ? value : [];
      onChange(checked ? [...current, c] : current.filter((x) => x !== c));
    } else onChange(q.kind === "yesno" ? c === t.yes : c);
  };
  return (
    <fieldset className="flex flex-col gap-2" aria-describedby={error ? `${id}-error` : undefined}>
      <legend className="mb-1 text-sm font-medium">{label}</legend>
      {choices.map((c) => (
        <label key={c} className="flex items-start gap-2 text-sm">
          <input type={q.kind === "multi" ? "checkbox" : "radio"} name={`${id}-${q.id}`} className={inputClass} checked={picked(c)} onChange={(e) => pick(c, e.target.checked)} />
          {c}
        </label>
      ))}
      {errorText && <div id={`${id}-error`}>{errorText}</div>}
    </fieldset>
  );
}

