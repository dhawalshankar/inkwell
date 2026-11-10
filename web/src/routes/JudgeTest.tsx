import { Send } from "lucide-react";
import { useState } from "react";
import { useLinkToken } from "../api/auth";
import { ApiError } from "../api/client";
import { useJudgeTest, useSubmitJudgeTest, type JudgeTest as Test, type JudgeTestQuestion, type JudgeTestResult } from "../api/judge";
import { ConfirmDialog } from "../features/admin/ConfirmDialog";
import { de } from "../i18n/de";
import { formatDateTime } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { Badge, Button, Card, CardBody, Dialog, DialogTrigger, EmptyState, Query, Skeleton } from "../ui";

const t = de.judge.test;

// JudgeTest is /judge-test#<token>, the quiz for someone who wants to judge.
// It needs no account: the link is the key, and it takes one submission.
export default function JudgeTest() {
  useTitle(t.title);
  const token = useLinkToken();
  const query = useJudgeTest(token);
  const [justSubmitted, setJustSubmitted] = useState(false);
  if (token === "" || (query.error instanceof ApiError && query.error.status === 404 && query.data === undefined)) {
    return (
      <EmptyState title={t.invalidTitle} titleAs="h1">
        <p>{t.invalidHint}</p>
      </EmptyState>
    );
  }
  return (
    <div className="mx-auto flex w-full max-w-2xl flex-col gap-6">
      <h1 className="text-3xl">{t.title}</h1>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(test) =>
          test.result ? (
            <Result result={test.result} before={!justSubmitted} />
          ) : (
            <TestForm token={token} test={test} onSubmitted={() => setJustSubmitted(true)} onConflict={() => void query.refetch()} />
          )
        }
      </Query>
    </div>
  );
}

function Result({ result, before }: { result: JudgeTestResult; before: boolean }) {
  return (
    <Card>
      <CardBody className="flex flex-col items-start gap-3">
        {before && <p className="text-sm text-muted">{t.submittedBefore}</p>}
        <h2 className="text-xl">{t.resultTitle}</h2>
        <p className="font-display text-4xl font-semibold tabular-nums">{t.score(result.score, result.maxScore)}</p>
        <Badge tone={result.passed ? "success" : "danger"}>{result.passed ? t.passed : t.failed}</Badge>
        <p className="text-sm">{result.passed ? t.passedHint : t.failedHint}</p>
      </CardBody>
    </Card>
  );
}

type Answers = Record<number, number[]>;

function TestForm({ token, test, onSubmitted, onConflict }: { token: string; test: Test; onSubmitted: () => void; onConflict: () => void }) {
  const submit = useSubmitJudgeTest(token);
  const [answers, setAnswers] = useState<Answers>({});
  const [confirming, setConfirming] = useState(false);
  const answered = test.questions.filter((q) => (answers[q.id] ?? []).length > 0);
  const open = test.questions.length - answered.length;
  const send = () =>
    submit.mutate(Object.fromEntries(answered.map((q) => [String(q.id), [...answers[q.id]].sort((a, b) => a - b)])), {
      onSuccess: onSubmitted,
      onError: (err) => {
        if (err instanceof ApiError && err.status === 409) onConflict();
      },
    });
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1">
        <p className="text-lg font-semibold">{t.hello(test.name)}</p>
        <p className="max-w-prose text-sm text-muted">{t.intro(test.questions.length)}</p>
        <p className="text-sm text-muted tabular-nums">{t.validUntil(formatDateTime(test.expiresAt) ?? "")}</p>
      </div>
      <ol className="flex flex-col gap-4">
        {test.questions.map((q, i) => (
          <li key={q.id}>
            <QuestionCard no={i + 1} question={q} value={answers[q.id] ?? []} onChange={(v) => setAnswers((a) => ({ ...a, [q.id]: v }))} />
          </li>
        ))}
      </ol>
      <Dialog open={confirming} onOpenChange={setConfirming}>
        <DialogTrigger asChild>
          <Button className="self-end">
            <Send />
            {t.submit}
          </Button>
        </DialogTrigger>
        <ConfirmDialog
          title={t.submitConfirm}
          description={open > 0 ? `${t.submitHint} ${t.unanswered(open)}` : t.submitHint}
          action={t.submit}
          tone="primary"
          pending={submit.isPending}
          error={submit.error?.message}
          onConfirm={send}
        />
      </Dialog>
    </div>
  );
}

function QuestionCard({ no, question: q, value, onChange }: { no: number; question: JudgeTestQuestion; value: number[]; onChange: (v: number[]) => void }) {
  const name = `question-${q.id}`;
  const pick = (i: number, checked: boolean) => {
    if (!q.multiple) onChange([i]);
    else onChange(checked ? [...value, i] : value.filter((x) => x !== i));
  };
  return (
    <Card>
      <CardBody>
        <fieldset>
          <legend className="mb-2">
            <span className="label-caps block text-muted">{t.question(no)}</span>
            <span className="mt-1 block font-medium break-words whitespace-pre-line">{q.prompt}</span>
          </legend>
          <p className="mb-2 text-xs text-muted">
            {t.points(q.points)} · {q.multiple ? t.multiple : t.single}
          </p>
          <div className="flex flex-col gap-1">
            {q.options.map((option, i) => (
              <label key={i} className="flex min-h-11 items-start gap-3 rounded-lg px-2 py-2 text-sm hover:bg-surface-2">
                <input
                  type={q.multiple ? "checkbox" : "radio"}
                  name={name}
                  className="mt-0.5 size-5 shrink-0 accent-[var(--accent)]"
                  checked={value.includes(i)}
                  onChange={(e) => pick(i, e.target.checked)}
                />
                <span className="break-words">{option}</span>
              </label>
            ))}
          </div>
        </fieldset>
      </CardBody>
    </Card>
  );
}
