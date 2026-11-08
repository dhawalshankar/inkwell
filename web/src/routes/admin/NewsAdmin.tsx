import { Pin, Plus } from "lucide-react";
import { useState } from "react";
import {
  useAdminNews,
  useCreateNews,
  useDeleteNews,
  useUpdateNews,
  type AdminNewsPost,
  type NewsSettings,
  type NewsState,
} from "../../api/adminContent";
import { fieldError, formError } from "../../api/client";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { ImportedBadge } from "../../features/admin/Imported";
import { MarkdownEditor } from "../../features/admin/MarkdownEditor";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDateTime, formatDay } from "../../lib/format";
import { slugify } from "../../lib/slug";
import {
  Badge,
  Button,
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
  TD,
  TH,
  TR,
  useToast,
  type BadgeTone,
} from "../../ui";

const t = de.admin.newsAdmin;
const common = de.admin;

const MAX_BODY = 100_000;

const tones: Record<NewsState, BadgeTone> = { draft: "neutral", scheduled: "warning", published: "success" };

type Dialogs = { create: void; edit: AdminNewsPost; delete: AdminNewsPost };
type Seasons = { id: number; name: string }[];

const berlinParts = new Intl.DateTimeFormat("sv-SE", {
  timeZone: "Europe/Berlin",
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  hourCycle: "h23",
});

// berlinLocal is a moment as a datetime-local field holds it: German time, "2026-11-10T18:00".
export function berlinLocal(value: string | null) {
  const d = value ? new Date(value) : null;
  return d && !Number.isNaN(d.getTime()) ? berlinParts.format(d).replace(" ", "T") : "";
}

type Choice = "draft" | "publish" | "scheduled";

const choiceOf = (post?: AdminNewsPost): Choice => (!post || post.state === "draft" ? "draft" : post.state === "scheduled" ? "scheduled" : "publish");

// NewsAdmin is /admin/news: the posts written by hand, drafts and scheduled ones too.
export default function NewsAdmin() {
  const query = useAdminNews();
  const dialog = useDialog<Dialogs>();
  const [filter, setFilter] = useState<"all" | NewsState>("all");
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => {
          const posts = data.posts.filter((p) => filter === "all" || p.state === filter);
          const seasonName = (id: number | null) => (id == null ? t.allSeasons : (data.seasons.find((s) => s.id === id)?.name ?? String(id)));
          return (
            <>
              <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
                <Select
                  label={t.filterLabel}
                  value={filter}
                  onValueChange={(v) => setFilter(v as "all" | NewsState)}
                  options={[
                    { value: "all", label: t.filterAll },
                    { value: "draft", label: t.states.draft },
                    { value: "scheduled", label: t.states.scheduled },
                    { value: "published", label: t.states.published },
                  ]}
                />
                <Button onClick={() => dialog.open("create")}>
                  <Plus />
                  {t.add}
                </Button>
              </div>
              {posts.length === 0 ? (
                <EmptyState title={data.posts.length === 0 ? t.empty : t.emptyFiltered} />
              ) : (
                <AdminTable
                  head={
                    <>
                      <TH align="left">{t.titleCol}</TH>
                      <TH align="left">{t.stateCol}</TH>
                      <TH align="left" className="max-sm:hidden">
                        {t.seasonCol}
                      </TH>
                    </>
                  }
                >
                  <tbody>
                    {posts.map((p) => (
                      <TR key={p.id}>
                        <TD align="left" wrap>
                          <div className="flex flex-wrap items-center gap-2 font-medium">
                            {p.title}
                            {p.pinned && (
                              <Badge tone="accent">
                                <Pin aria-hidden className="size-3" />
                                {t.pinned}
                              </Badge>
                            )}
                            {p.imported && <ImportedBadge hint={t.importedHint} />}
                          </div>
                          <div className="text-xs text-muted">/news/{p.slug}</div>
                        </TD>
                        <TD align="left" wrap className="text-sm">
                          <Badge tone={tones[p.state]}>{t.states[p.state]}</Badge>
                          {p.publishedAt && <div className="mt-1 text-xs text-muted">{formatDateTime(p.publishedAt)}</div>}
                        </TD>
                        <TD align="left" wrap className="text-sm max-sm:hidden">
                          {seasonName(p.season)}
                        </TD>
                        <TD>
                          <RowMenu label={t.actionsFor(p.title)}>
                            <DropdownMenuItem onSelect={() => dialog.open("edit", p)}>{common.edit}</DropdownMenuItem>
                            {p.state === "published" && (
                              <DropdownMenuItem asChild>
                                <a href={`/news/${p.slug}`} target="_blank" rel="noreferrer">
                                  {t.view}
                                </a>
                              </DropdownMenuItem>
                            )}
                            <DropdownMenuSeparator />
                            <DangerItem onSelect={() => dialog.open("delete", p)}>{common.delete}</DangerItem>
                          </RowMenu>
                        </TD>
                      </TR>
                    ))}
                  </tbody>
                </AdminTable>
              )}
              <DialogSwitch
                dialog={dialog}
                views={{
                  create: () => <PostDialog seasons={data.seasons} onDone={dialog.close} />,
                  edit: (p) => <PostDialog seasons={data.seasons} post={p} onDone={dialog.close} />,
                  delete: (p) => <DeleteDialog post={p} onDone={dialog.close} />,
                }}
              />
            </>
          );
        }}
      </Query>
    </div>
  );
}

type Form = { title: string; slug: string; body: string; season: string; choice: Choice; at: string; pinned: boolean };

const toForm = (post?: AdminNewsPost): Form => ({
  title: post?.title ?? "",
  slug: post?.slug ?? "",
  body: post?.body ?? "",
  season: post?.season == null ? "none" : String(post.season),
  choice: choiceOf(post),
  at: post?.state === "scheduled" ? berlinLocal(post.publishedAt) : "",
  pinned: post?.pinned ?? false,
});

function PostDialog({ seasons, post, onDone }: { seasons: Seasons; post?: AdminNewsPost; onDone: () => void }) {
  const create = useCreateNews();
  const update = useUpdateNews();
  const toast = useToast();
  const [initial] = useState(() => toForm(post));
  const [form, setForm] = useState(initial);
  const [slugTouched, setSlugTouched] = useState(Boolean(post));
  const err = post ? update.error : create.error;
  const pending = create.isPending || update.isPending;
  const dirty = JSON.stringify(form) !== JSON.stringify(initial);
  const set = <K extends keyof Form>(key: K, value: Form[K]) => setForm((f) => ({ ...f, [key]: value }));

  const save = () => {
    const publishedAt =
      form.choice === "draft"
        ? null
        : form.choice === "scheduled"
          ? form.at
          : post?.state === "published"
            ? post.publishedAt
            : new Date().toISOString();
    const settings: NewsSettings = {
      title: form.title,
      slug: form.slug,
      body: form.body,
      season: form.season === "none" ? null : Number(form.season),
      publishedAt,
      pinned: form.pinned,
    };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (post) update.mutate({ id: post.id, ...settings }, { onSuccess: done(t.saved) });
    else create.mutate(settings, { onSuccess: done(t.created) });
  };

  const published = post?.state === "published" && post.publishedAt ? formatDay(post.publishedAt) : null;
  const choices = [
    { value: "draft", label: t.stateDraft },
    { value: "publish", label: published ? t.statePublished(published) : t.statePublish },
    { value: "scheduled", label: t.stateScheduled },
  ];

  return (
    <DialogContent
      title={post ? t.editTitle : t.createTitle}
      description={post ? t.editIntro : t.createIntro}
      dirty={dirty}
      className="max-h-[calc(100dvh-2rem)] max-w-3xl overflow-y-auto"
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field
          label={t.titleLabel}
          required
          maxLength={120}
          value={form.title}
          error={fieldError(err, "title")}
          onChange={(e) => {
            const title = e.target.value;
            setForm((f) => ({ ...f, title, slug: slugTouched ? f.slug : slugify(title) }));
          }}
        />
        <Field
          label={t.slugLabel}
          required
          maxLength={80}
          pattern="[a-z0-9]+(-[a-z0-9]+)*"
          value={form.slug}
          error={fieldError(err, "slug")}
          onChange={(e) => {
            setSlugTouched(true);
            set("slug", e.target.value);
          }}
          hint={post && form.slug !== post.slug ? t.slugChanged(post.slug) : t.slugHint(form.slug)}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <Select
            label={t.seasonLabel}
            value={form.season}
            onValueChange={(v) => set("season", v)}
            options={[{ value: "none", label: t.allSeasons }, ...seasons.map((s) => ({ value: String(s.id), label: s.name }))]}
            className="w-full"
          />
          <Select label={t.stateLabel} value={form.choice} onValueChange={(v) => set("choice", v as Choice)} options={choices} className="w-full" />
        </div>
        {form.choice === "scheduled" && (
          <Field
            label={t.atLabel}
            type="datetime-local"
            required
            value={form.at}
            error={fieldError(err, "publishedAt")}
            hint={t.atHint}
            onChange={(e) => set("at", e.target.value)}
          />
        )}
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={form.pinned} onChange={(e) => set("pinned", e.target.checked)} />
          {t.pinnedLabel}
        </label>
        <MarkdownEditor label={t.bodyLabel} value={form.body} onChange={(body) => set("body", body)} max={MAX_BODY} error={err} />
        <FormError>{formError(err, ["title", "slug", "body", "publishedAt"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={pending}>
            {post ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function DeleteDialog({ post, onDone }: { post: AdminNewsPost; onDone: () => void }) {
  const remove = useDeleteNews();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteConfirm(post.title)}
      description={t.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(post.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
