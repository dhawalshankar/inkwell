import { Check, Copy, Link2, Plus, X } from "lucide-react";
import { useId, useState, type ReactNode } from "react";
import {
  useAdminJudgeTest,
  useCreateQuestion,
  useCreateTestLink,
  useDeleteQuestion,
  useDeleteTestLink,
  useTestLinkDetail,
  useUpdateQuestion,
  type AdminJudgeTest,
  type CreatedTestLink,
  type JudgeQuestion,
  type TestLink,
} from "../../api/adminJudges";
import { fieldError, formError } from "../../api/client";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { formatDateTime } from "../../lib/format";
import {
  Badge,
  Button,
  DialogCancel,
  DialogClose,
  DialogContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  EmptyState,
  Field,
  FormError,
  Query,
  Skeleton,
  TD,
  TH,
  TR,
  useToast,
} from "../../ui";

const t = de.admin.judgeTest;
const common = de.admin;

type Dialogs = {
  createLink: void;
  created: CreatedTestLink;
  result: TestLink;
  deleteLink: TestLink;
  createQuestion: void;
  editQuestion: JudgeQuestion;
  deleteQuestion: JudgeQuestion;
};

// JudgeTest is /admin/judge-test: the question pool and the links sent to
// candidates, with their results.
export default function JudgeTest() {
  const query = useAdminJudgeTest();
  const dialog = useDialog<Dialogs>();
  const hasActive = query.data?.questions.some((q) => q.active) ?? false;
  return (
    <div className="flex flex-col gap-6">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <Links data={data} dialog={dialog} />
            <Questions data={data} dialog={dialog} />
          </>
        )}
      </Query>
      <DialogSwitch
        dialog={dialog}
        views={{
          createLink: () => <LinkDialog hasActive={hasActive} onDone={(created) => dialog.open("created", created)} />,
          created: (created) => <CreatedDialog created={created} />,
          result: (link) => <ResultDialog link={link} />,
          deleteLink: (link) => <DeleteLinkDialog link={link} onDone={dialog.close} />,
          createQuestion: () => <QuestionDialog onDone={dialog.close} />,
          editQuestion: (q) => <QuestionDialog question={q} onDone={dialog.close} />,
          deleteQuestion: (q) => <DeleteQuestionDialog question={q} onDone={dialog.close} />,
        }}
      />
    </div>
  );
}

function Section({ title, action, children }: { title: string; action: ReactNode; children: ReactNode }) {
  const id = useId();
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id={id} className="text-xl">
          {title}
        </h2>
        {action}
      </div>
      {children}
    </section>
  );
}

function LinkStatus({ link }: { link: TestLink }) {
  if (link.submittedAt !== null) {
    return (
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-semibold tabular-nums">{t.score(link.score ?? 0, link.maxScore)}</span>
        <Badge tone={link.passed ? "success" : "danger"}>{link.passed ? t.passed : t.failed}</Badge>
      </div>
    );
  }
  return link.expired ? <Badge tone="steel">{t.expired}</Badge> : <Badge tone="accent">{t.open}</Badge>;
}

function Links({ data, dialog }: { data: AdminJudgeTest; dialog: DialogControl<Dialogs> }) {
  return (
    <Section
      title={t.linksTitle}
      action={
        <Button onClick={() => dialog.open("createLink")}>
          <Link2 />
          {t.addLink}
        </Button>
      }
    >
      {data.links.length === 0 ? (
        <EmptyState title={t.linksEmpty} />
      ) : (
        <AdminTable
          head={
            <>
              <TH align="left">{t.candidateCol}</TH>
              <TH align="left" className="max-sm:hidden">
                {t.validCol}
              </TH>
              <TH align="left">{t.resultCol}</TH>
            </>
          }
        >
          <tbody>
            {data.links.map((l) => (
              <TR key={l.id}>
                <TD align="left" wrap>
                  <div className="font-medium">{l.name}</div>
                  {l.email && <div className="text-xs break-all text-muted">{l.email}</div>}
                  <div className="text-xs text-muted tabular-nums sm:hidden">{t.until(formatDateTime(l.expiresAt) ?? "")}</div>
                </TD>
                <TD align="left" className="text-sm tabular-nums max-sm:hidden">
                  <div>{t.until(formatDateTime(l.expiresAt) ?? "")}</div>
                  <div className="text-xs text-muted">{t.createdOn(formatDateTime(l.createdAt) ?? "")}</div>
                </TD>
                <TD align="left">
                  <LinkStatus link={l} />
                  <div className="mt-1 text-xs text-muted max-sm:hidden">{t.passPercent(l.passPercent)}</div>
                </TD>
                <TD>
                  <RowMenu label={t.linkActions(l.name)}>
                    <DropdownMenuItem disabled={l.submittedAt === null} hint={l.submittedAt === null ? t.notSubmitted : undefined} onSelect={() => dialog.open("result", l)}>
                      {t.showResult}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DangerItem onSelect={() => dialog.open("deleteLink", l)}>{t.deleteLink}</DangerItem>
                  </RowMenu>
                </TD>
              </TR>
            ))}
          </tbody>
        </AdminTable>
      )}
    </Section>
  );
}

function Questions({ data, dialog }: { data: AdminJudgeTest; dialog: DialogControl<Dialogs> }) {
  return (
    <Section
      title={t.questionsTitle}
      action={
        <Button variant="secondary" onClick={() => dialog.open("createQuestion")}>
          <Plus />
          {t.addQuestion}
        </Button>
      }
    >
      {data.questions.length === 0 ? (
        <EmptyState title={t.questionsEmpty} />
      ) : (
        <AdminTable
          head={
            <>
              <TH align="left">{t.questionCol}</TH>
              <TH align="left" className="max-sm:hidden">
                {t.answersCol}
              </TH>
              <TH>{t.pointsCol}</TH>
            </>
          }
        >
          <tbody>
            {data.questions.map((q, i) => (
              <TR key={q.id} className={cn(!q.active && "text-muted")}>
                <TD align="left" wrap>
                  <div className="font-medium break-words whitespace-pre-line">{q.prompt}</div>
                  {!q.active && <Badge className="mt-1">{t.inactive}</Badge>}
                </TD>
                <TD align="left" className="text-sm max-sm:hidden">
                  {t.answers(q.options.length, q.correct.length)}
                </TD>
                <TD className="tabular-nums">{t.points(q.points)}</TD>
                <TD>
                  <RowMenu label={t.questionActions(i + 1)}>
                    <DropdownMenuItem onSelect={() => dialog.open("editQuestion", q)}>{common.edit}</DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DangerItem onSelect={() => dialog.open("deleteQuestion", q)}>{common.delete}</DangerItem>
                  </RowMenu>
                </TD>
              </TR>
            ))}
          </tbody>
        </AdminTable>
      )}
    </Section>
  );
}

const linkFields = ["name", "email", "passPercent", "days"];

function LinkDialog({ hasActive, onDone }: { hasActive: boolean; onDone: (created: CreatedTestLink) => void }) {
  const create = useCreateTestLink();
  const initial = { name: "", email: "", passPercent: "80", days: "14" };
  const [form, setForm] = useState(initial);
  const set = (key: keyof typeof initial) => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [key]: e.target.value }));
  const dirty = (Object.keys(initial) as (keyof typeof initial)[]).some((k) => form[k] !== initial[k]);
  const err = create.error;
  const save = () =>
    create.mutate(
      { name: form.name.trim(), email: form.email.trim() || undefined, passPercent: Number(form.passPercent), days: Number(form.days) },
      { onSuccess: onDone },
    );
  return (
    <DialogContent title={t.linkTitle} description={t.linkIntro} dirty={dirty}>
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field label={t.nameLabel} required maxLength={100} autoComplete="off" value={form.name} error={fieldError(err, "name")} onChange={set("name")} />
        <Field label={t.emailLabel} type="email" autoComplete="off" hint={t.emailHint} value={form.email} error={fieldError(err, "email")} onChange={set("email")} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.passLabel} type="number" inputMode="numeric" min={1} max={100} required value={form.passPercent} error={fieldError(err, "passPercent")} onChange={set("passPercent")} />
          <Field label={t.daysLabel} type="number" inputMode="numeric" min={1} max={365} required value={form.days} error={fieldError(err, "days")} onChange={set("days")} />
        </div>
        {!hasActive && <p className="text-sm text-muted">{t.noActive}</p>}
        <FormError>{formError(err, linkFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={create.isPending || !hasActive}>
            {common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function CreatedDialog({ created }: { created: CreatedTestLink }) {
  const toast = useToast();
  const copy = () =>
    void navigator.clipboard
      ?.writeText(created.url)
      .then(() => toast({ title: t.linkCopied, tone: "success" }))
      .catch(() => undefined);
  return (
    <DialogContent title={t.linkCreated} description={t.linkCreatedFor(created.link.name)}>
      <div className="flex flex-col gap-3">
        <div className="flex items-end gap-2">
          <Field label={t.linkLabel} readOnly value={created.url} className="min-w-0 flex-1" onFocus={(e) => e.currentTarget.select()} hint={t.linkOnce} />
          <Button variant="secondary" size="icon" aria-label={t.copy} onClick={copy} className="mb-5">
            <Copy />
          </Button>
        </div>
        <DialogClose asChild>
          <Button className="self-end">{common.done}</Button>
        </DialogClose>
      </div>
    </DialogContent>
  );
}

function ResultDialog({ link }: { link: TestLink }) {
  const query = useTestLinkDetail(link.id);
  return (
    <DialogContent
      title={t.resultTitle(link.name)}
      description={t.resultSummary(link.score ?? 0, link.maxScore, link.passPercent)}
      className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
    >
      <Query query={query} loading={<Skeleton className="h-40" />}>
        {(detail) => (
          <ol className="flex flex-col divide-y divide-border">
            {detail.answers.map((a, i) => (
              <li key={i} className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0">
                <div className="flex items-start gap-3">
                  <p className="min-w-0 flex-1 font-medium break-words whitespace-pre-line">{a.prompt}</p>
                  <span className="shrink-0 font-semibold tabular-nums">{t.earned(a.earned, a.points)}</span>
                </div>
                {a.chosen === null && <p className="text-xs text-muted">{t.unanswered}</p>}
                <ul className="flex flex-col gap-1 text-sm">
                  {a.options.map((option, j) => {
                    const correct = a.correct.includes(j);
                    const chosen = a.chosen?.includes(j) ?? false;
                    return (
                      <li key={j} className="flex flex-wrap items-center gap-2">
                        {correct ? <Check aria-hidden className="size-4 shrink-0 text-ink-emerald" /> : <X aria-hidden className="size-4 shrink-0 text-muted" />}
                        <span className="break-words">{option}</span>
                        {chosen && <Badge tone={correct ? "success" : "danger"}>{t.chosen}</Badge>}
                        {correct && <span className="sr-only">{t.correct}</span>}
                      </li>
                    );
                  })}
                </ul>
              </li>
            ))}
          </ol>
        )}
      </Query>
    </DialogContent>
  );
}

function DeleteLinkDialog({ link, onDone }: { link: TestLink; onDone: () => void }) {
  const remove = useDeleteTestLink();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteLinkConfirm(link.name)}
      description={t.deleteLinkHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(link.id, {
          onSuccess: () => {
            toast({ title: t.linkDeleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

const questionFields = ["prompt", "options", "correct", "points"];
const maxOptions = 8;
const minOptions = 2;

function QuestionDialog({ question, onDone }: { question?: JudgeQuestion; onDone: () => void }) {
  const create = useCreateQuestion();
  const update = useUpdateQuestion();
  const toast = useToast();
  const initial = {
    prompt: question?.prompt ?? "",
    options: question?.options ?? ["", ""],
    correct: question?.correct ?? [],
    points: String(question?.points ?? 1),
    active: question?.active ?? true,
  };
  const [prompt, setPrompt] = useState(initial.prompt);
  const [options, setOptions] = useState(initial.options);
  const [correct, setCorrect] = useState<number[]>(initial.correct);
  const [points, setPoints] = useState(initial.points);
  const [active, setActive] = useState(initial.active);
  const err = question ? update.error : create.error;
  const pending = create.isPending || update.isPending;
  const dirty =
    prompt !== initial.prompt ||
    points !== initial.points ||
    active !== initial.active ||
    options.join("\n") !== initial.options.join("\n") ||
    [...correct].sort().join() !== [...initial.correct].sort().join();

  const setOption = (i: number, value: string) => setOptions((o) => o.map((x, j) => (j === i ? value : x)));
  const toggleCorrect = (i: number, on: boolean) => setCorrect((c) => (on ? [...c, i] : c.filter((x) => x !== i)));
  const removeOption = (i: number) => {
    setOptions((o) => o.filter((_, j) => j !== i));
    setCorrect((c) => c.filter((x) => x !== i).map((x) => (x > i ? x - 1 : x)));
  };
  const save = () => {
    const settings = { prompt: prompt.trim(), options: options.map((o) => o.trim()), correct: [...correct].sort((a, b) => a - b), points: Number(points), active };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (question) update.mutate({ id: question.id, ...settings }, { onSuccess: done(t.questionSaved) });
    else create.mutate(settings, { onSuccess: done(t.questionCreated) });
  };
  const optionsError = fieldError(err, "options") ?? fieldError(err, "correct");
  return (
    <DialogContent
      title={question ? t.editQuestion : t.createQuestion}
      description={t.questionHint}
      dirty={dirty}
      className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <TextArea label={t.promptLabel} required maxLength={1000} value={prompt} error={fieldError(err, "prompt")} onChange={(e) => setPrompt(e.target.value)} />
        <div className="flex flex-col gap-3">
          {options.map((option, i) => (
            <div key={i} className="flex items-end gap-2">
              <Field label={t.optionLabel(i + 1)} required maxLength={300} value={option} className="min-w-0 flex-1" onChange={(e) => setOption(i, e.target.value)} />
              <label className="flex h-11 shrink-0 items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  aria-label={t.correctLabel(i + 1)}
                  className="size-5 accent-[var(--accent)]"
                  checked={correct.includes(i)}
                  onChange={(e) => toggleCorrect(i, e.target.checked)}
                />
                <span aria-hidden>{t.correct}</span>
              </label>
              <Button variant="ghost" size="icon" aria-label={t.removeOption(i + 1)} disabled={options.length <= minOptions} onClick={() => removeOption(i)}>
                <X />
              </Button>
            </div>
          ))}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-xs text-muted">{correct.length === 0 ? t.needCorrect : t.optionsHint}</p>
            <Button variant="secondary" size="sm" disabled={options.length >= maxOptions} onClick={() => setOptions((o) => [...o, ""])}>
              <Plus />
              {t.addOption}
            </Button>
          </div>
          {optionsError && (
            <p role="alert" className="text-xs text-danger">
              {optionsError}
            </p>
          )}
        </div>
        <Field label={t.pointsLabel} type="number" inputMode="numeric" min={1} max={100} required value={points} error={fieldError(err, "points")} onChange={(e) => setPoints(e.target.value)} />
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-5 accent-[var(--accent)]" checked={active} onChange={(e) => setActive(e.target.checked)} />
          {t.activeLabel}
        </label>
        <FormError>{formError(err, questionFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={pending || correct.length === 0}>
            {question ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteQuestionDialog({ question, onDone }: { question: JudgeQuestion; onDone: () => void }) {
  const remove = useDeleteQuestion();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteQuestionConfirm}
      description={t.deleteQuestionHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(question.id, {
          onSuccess: () => {
            toast({ title: t.questionDeleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
