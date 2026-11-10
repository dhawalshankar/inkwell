import { ArrowDown, ArrowUp, Download, Plus, Trash2 } from "lucide-react";
import { useRef, useState } from "react";
import {
  useAdminSurveys,
  useCloseSurvey,
  useCreateSurvey,
  useDeleteSurvey,
  useOpenSurvey,
  useSurveyResponses,
  useUpdateSurvey,
  type Answers,
  type Question,
  type QuestionKind,
  type Survey,
  type SurveySettings,
} from "../../api/adminSurveys";
import { fieldError, formError } from "../../api/client";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import {
  Badge,
  Button,
  Card,
  DialogCancel,
  DialogContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  EmptyState,
  Field,
  FormError,
  Query,
  Select,
  Skeleton,
  Table,
  TD,
  TH,
  TR,
  useToast,
} from "../../ui";
import { berlinLocal } from "./NewsAdmin";

const t = de.admin.surveys;
const common = de.admin;

type Dialogs = { create: void; edit: Survey; responses: Survey; open: Survey; close: Survey; delete: Survey };

const stateTone = { draft: "neutral", open: "success", closed: "warning" } as const;

export default function Surveys() {
  const query = useAdminSurveys();
  const dialog = useDialog<Dialogs>();
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <div className="flex justify-end">
              <Button onClick={() => dialog.open("create")}>
                <Plus />
                {t.add}
              </Button>
            </div>
            <SurveyTable surveys={data.surveys} dialog={dialog} />
            <DialogSwitch
              dialog={dialog}
              views={{
                create: () => <SurveyDialog seasons={data.seasons} onDone={dialog.close} />,
                edit: (survey) => <SurveyDialog seasons={data.seasons} survey={survey} onDone={dialog.close} />,
                responses: (survey) => <ResponsesDialog survey={survey} />,
                open: (survey) => <StateDialog survey={survey} onDone={dialog.close} />,
                close: (survey) => <StateDialog survey={survey} onDone={dialog.close} />,
                delete: (survey) => <DeleteDialog survey={survey} onDone={dialog.close} />,
              }}
            />
          </>
        )}
      </Query>
    </div>
  );
}

function SurveyTable({ surveys, dialog }: { surveys: Survey[]; dialog: DialogControl<Dialogs> }) {
  if (surveys.length === 0) return <EmptyState title={t.empty} />;
  return (
    <AdminTable
      head={
        <>
          <TH align="left">{t.titleCol}</TH>
          <TH align="left">{t.stateCol}</TH>
          <TH>{t.responsesCol}</TH>
        </>
      }
    >
      <tbody>
        {surveys.map((sv) => (
          <TR key={sv.id}>
            <TD align="left" wrap>
              <div className="font-medium">{sv.title}</div>
              <div className="text-xs text-muted">
                {[sv.season ? t.audienceSeason(sv.season.name) : t.audienceAll, t.questionCount(sv.questions.length)].join(" · ")}
              </div>
            </TD>
            <TD align="left" wrap>
              <Badge tone={stateTone[sv.state]}>{t.states[sv.state]}</Badge>
              {sv.state === "open" && sv.closesAt && <div className="mt-1 text-xs text-muted">{t.closesAt(formatDateTime(sv.closesAt) ?? "")}</div>}
            </TD>
            <TD>{sv.state === "draft" ? "–" : t.responseCount(sv.responses, sv.audience)}</TD>
            <TD>
              <RowMenu label={t.actionsFor(sv.title)}>
                <DropdownMenuItem onSelect={() => dialog.open("responses", sv)}>{t.viewResponses}</DropdownMenuItem>
                <DropdownMenuItem onSelect={() => dialog.open("edit", sv)}>{common.edit}</DropdownMenuItem>
                {sv.state === "open" ? (
                  <DropdownMenuItem onSelect={() => dialog.open("close", sv)}>{t.close}</DropdownMenuItem>
                ) : (
                  <DropdownMenuItem onSelect={() => dialog.open("open", sv)}>{sv.state === "closed" ? t.reopen : t.open}</DropdownMenuItem>
                )}
                <DropdownMenuSeparator />
                <DangerItem onSelect={() => dialog.open("delete", sv)}>{common.delete}</DangerItem>
              </RowMenu>
            </TD>
          </TR>
        ))}
      </tbody>
    </AdminTable>
  );
}

type Draft = { key: number; id?: string; kind: QuestionKind; label: string; optionsText: string; required: boolean };

const toDraft = (q: Question, key: number): Draft => ({ key, id: q.id, kind: q.kind, label: q.label, optionsText: q.options.join("\n"), required: q.required });

const hasOptions = (kind: QuestionKind) => kind === "choice" || kind === "multi";

function SurveyDialog({ seasons, survey, onDone }: { seasons: { id: number; name: string }[]; survey?: Survey; onDone: () => void }) {
  const create = useCreateSurvey();
  const update = useUpdateSurvey();
  const toast = useToast();
  const nextKey = useRef(survey?.questions.length ?? 0);
  const [title, setTitle] = useState(survey?.title ?? "");
  const [intro, setIntro] = useState(survey?.intro ?? "");
  const [season, setSeason] = useState(survey?.season ? String(survey.season.id) : "all");
  const [closes, setCloses] = useState(berlinLocal(survey?.closesAt ?? null));
  const [drafts, setDrafts] = useState<Draft[]>(survey?.questions.map(toDraft) ?? []);
  const locked = (survey?.responses ?? 0) > 0;
  const err = survey ? update.error : create.error;
  const pending = create.isPending || update.isPending;
  const snapshot = () => JSON.stringify([title, intro, season, closes, drafts.map((d) => [d.id, d.kind, d.label, d.optionsText, d.required])]);
  const [initial] = useState(snapshot);
  const dirty = snapshot() !== initial;

  const change = (key: number, patch: Partial<Draft>) => setDrafts((list) => list.map((d) => (d.key === key ? { ...d, ...patch } : d)));
  const move = (from: number, by: number) =>
    setDrafts((list) => {
      const next = [...list];
      [next[from], next[from + by]] = [next[from + by], next[from]];
      return next;
    });
  const add = () => setDrafts((list) => [...list, { key: nextKey.current++, kind: "text", label: "", optionsText: "", required: false }]);

  const save = () => {
    const settings: SurveySettings = {
      season: season === "all" ? null : Number(season),
      title,
      intro,
      closesAt: survey && survey.state !== "draft" && closes ? new Date(closes).toISOString() : null,
      questions: drafts.map((d) => ({
        id: d.id,
        kind: d.kind,
        label: d.label,
        options: hasOptions(d.kind) ? d.optionsText.split("\n").map((o) => o.trim()).filter(Boolean) : [],
        required: d.required,
      })),
    };
    const done = (message: string) => () => {
      toast({ title: message, tone: "success" });
      onDone();
    };
    if (survey) update.mutate({ id: survey.id, ...settings }, { onSuccess: done(t.saved) });
    else create.mutate(settings, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent
      title={survey ? t.editTitle(survey.title) : t.createTitle}
      description={survey ? t.editIntro : t.createIntro}
      dirty={dirty}
      className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-2xl"
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field label={t.titleLabel} required maxLength={120} value={title} error={fieldError(err, "title")} onChange={(e) => setTitle(e.target.value)} />
        <TextArea label={t.introLabel} maxLength={2000} value={intro} error={fieldError(err, "intro")} onChange={(e) => setIntro(e.target.value)} />
        <Select
          label={t.audienceLabel}
          value={season}
          onValueChange={setSeason}
          className="w-full"
          options={[{ value: "all", label: t.audienceAll }, ...seasons.map((s) => ({ value: String(s.id), label: t.audienceSeason(s.name) }))]}
        />
        {survey && survey.state !== "draft" && (
          <Field label={t.closesLabel} type="datetime-local" hint={t.closesHint} value={closes} error={fieldError(err, "closesAt")} onChange={(e) => setCloses(e.target.value)} />
        )}
        <fieldset className="flex flex-col gap-3">
          <legend className="mb-1 text-sm font-medium">{t.questions}</legend>
          {locked && <p className="text-sm text-muted">{t.locked}</p>}
          {drafts.length === 0 && <p className="text-sm text-muted">{t.noQuestions}</p>}
          {drafts.map((d, i) => (
            <Card key={d.key} className="flex flex-col gap-3 p-3">
              <div className="flex items-center justify-between gap-2">
                <span className="font-medium">{t.questionLabel(i + 1)}</span>
                {!locked && (
                  <div className="flex gap-1">
                    <Button type="button" variant="ghost" size="icon" aria-label={t.moveUp(i + 1)} disabled={i === 0} onClick={() => move(i, -1)}>
                      <ArrowUp />
                    </Button>
                    <Button type="button" variant="ghost" size="icon" aria-label={t.moveDown(i + 1)} disabled={i === drafts.length - 1} onClick={() => move(i, 1)}>
                      <ArrowDown />
                    </Button>
                    <Button type="button" variant="ghost" size="icon" aria-label={t.remove(i + 1)} onClick={() => setDrafts((list) => list.filter((x) => x.key !== d.key))}>
                      <Trash2 />
                    </Button>
                  </div>
                )}
              </div>
              <Field label={`${t.labelLabel} (${i + 1})`} maxLength={300} disabled={locked} value={d.label} onChange={(e) => change(d.key, { label: e.target.value })} />
              <div className="flex flex-wrap items-end gap-4">
                <Select
                  label={`${t.kindLabel} (${i + 1})`}
                  value={d.kind}
                  disabled={locked}
                  onValueChange={(v) => change(d.key, { kind: v as QuestionKind })}
                  options={Object.entries(t.kinds).map(([value, label]) => ({ value, label }))}
                />
                <label className="flex h-11 items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    className="size-5 accent-[var(--accent)]"
                    checked={d.required}
                    disabled={locked}
                    onChange={(e) => change(d.key, { required: e.target.checked })}
                  />
                  {t.requiredLabel} ({i + 1})
                </label>
              </div>
              {hasOptions(d.kind) && (
                <TextArea
                  label={`${t.optionsLabel} (${i + 1})`}
                  hint={t.optionsHint}
                  disabled={locked}
                  value={d.optionsText}
                  onChange={(e) => change(d.key, { optionsText: e.target.value })}
                />
              )}
            </Card>
          ))}
          {!locked && (
            <div>
              <Button type="button" variant="secondary" onClick={add}>
                <Plus />
                {t.addQuestion}
              </Button>
            </div>
          )}
          <FormError>{fieldError(err, "questions")}</FormError>
        </fieldset>
        <FormError>{formError(err, ["title", "intro", "closesAt", "questions"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={pending}>
            {survey ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function StateDialog({ survey, onDone }: { survey: Survey; onDone: () => void }) {
  const open = useOpenSurvey();
  const close = useCloseSurvey();
  const toast = useToast();
  const opening = survey.state !== "open";
  const mutation = opening ? open : close;
  return (
    <ConfirmDialog
      title={opening ? t.openTitle(survey.title) : t.closeTitle(survey.title)}
      description={opening ? [t.openText(survey.audience), survey.state === "closed" && t.reopenText].filter(Boolean).join(" ") : t.closeText}
      action={opening ? t.open : t.close}
      tone={opening ? "primary" : "danger"}
      pending={mutation.isPending}
      error={mutation.error?.message}
      onConfirm={() =>
        mutation.mutate(survey.id, {
          onSuccess: () => {
            toast({ title: opening ? t.opened : t.closed, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function DeleteDialog({ survey, onDone }: { survey: Survey; onDone: () => void }) {
  const remove = useDeleteSurvey();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteTitle(survey.title)}
      description={t.deleteText(survey.responses)}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(survey.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function answerText(q: Question, answers: Answers) {
  const v = answers[q.id];
  if (v === undefined) return t.noAnswer;
  if (typeof v === "boolean") return v ? t.yes : t.no;
  return Array.isArray(v) ? v.join(", ") : v;
}

function ResponsesDialog({ survey }: { survey: Survey }) {
  const query = useSurveyResponses(survey.id);
  return (
    <DialogContent title={t.responsesTitle(survey.title)} description={t.responsesIntro(survey.responses, survey.audience)} className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-4xl">
      <Query query={query} loading={<Skeleton className="h-40" />}>
        {({ responses, missing }) => (
          <div className="flex flex-col gap-4">
            {responses.length === 0 ? (
              <p className="text-sm">{t.noResponses}</p>
            ) : (
              <Card className="overflow-hidden">
                <Table>
                  <thead>
                    <tr>
                      <TH align="left" wrap>
                        {t.teamCol}
                      </TH>
                      {survey.questions.map((q) => (
                        <TH key={q.id} align="left" wrap>
                          {q.label}
                        </TH>
                      ))}
                      <TH align="left">{t.submittedCol}</TH>
                    </tr>
                  </thead>
                  <tbody>
                    {responses.map((r) => (
                      <TR key={r.team.slug}>
                        <TD align="left" wrap className="font-medium">
                          {r.team.name}
                        </TD>
                        {survey.questions.map((q) => (
                          <TD key={q.id} align="left" wrap className="whitespace-pre-wrap break-words">
                            {answerText(q, r.answers)}
                          </TD>
                        ))}
                        <TD align="left">
                          {formatDateTime(r.submittedAt)}
                          {r.submittedBy && <div className="text-xs text-muted">{r.submittedBy}</div>}
                        </TD>
                      </TR>
                    ))}
                  </tbody>
                </Table>
              </Card>
            )}
            {missing.length > 0 && (
              <p className="text-sm">
                <span className="font-medium">{t.missing}</span> {missing.map((m) => m.name).join(", ")}
              </p>
            )}
            <div>
              <Button variant="secondary" asChild>
                <a href={`/api/admin/surveys/${survey.id}/responses.csv`} download>
                  <Download />
                  {t.csv}
                </a>
              </Button>
            </div>
          </div>
        )}
      </Query>
    </DialogContent>
  );
}
