import { useState } from "react";
import { useAdminPage, useAdminPages, usePageDraft, useUpdatePage, type AdminPage, type AdminPageRow } from "../../api/adminContent";
import { fieldError, formError } from "../../api/client";
import { AdminTable, RowMenu } from "../../features/admin/AdminTable";
import { MarkdownEditor } from "../../features/admin/MarkdownEditor";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Button, DialogCancel, DialogContent, DropdownMenuItem, Field, FormError, Query, Skeleton, TD, TH, TR, useToast } from "../../ui";

const t = de.admin.pages;
const common = de.admin;

const MAX_BODY = 100_000;

type Dialogs = { edit: AdminPageRow };

export default function Pages() {
  const query = useAdminPages();
  const dialog = useDialog<Dialogs>();
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {({ pages }) => (
          <AdminTable
            head={
              <>
                <TH align="left">{t.pageCol}</TH>
                <TH align="left" className="max-sm:hidden">
                  {t.changedCol}
                </TH>
                <TH className="max-sm:hidden">{t.lengthCol}</TH>
              </>
            }
          >
            <tbody>
              {pages.map((p) => (
                <TR key={p.slug}>
                  <TD align="left" wrap>
                    <div className="font-medium">{p.title}</div>
                    <div className="text-xs text-muted">
                      <a href={`/${p.slug}`} target="_blank" rel="noreferrer" className="underline">
                        /{p.slug}
                      </a>
                      <span className="sm:hidden"> · {changed(p)}</span>
                    </div>
                  </TD>
                  <TD align="left" wrap className="text-sm max-sm:hidden">
                    {changed(p)}
                  </TD>
                  <TD className="text-sm text-muted max-sm:hidden">{p.bodyLength === 0 ? t.empty : t.length(p.bodyLength)}</TD>
                  <TD>
                    <RowMenu label={t.actionsFor(p.title)}>
                      <DropdownMenuItem onSelect={() => dialog.open("edit", p)}>{common.edit}</DropdownMenuItem>
                      <DropdownMenuItem asChild>
                        <a href={`/${p.slug}`} target="_blank" rel="noreferrer">
                          {t.view}
                        </a>
                      </DropdownMenuItem>
                    </RowMenu>
                  </TD>
                </TR>
              ))}
            </tbody>
          </AdminTable>
        )}
      </Query>
      <DialogSwitch dialog={dialog} views={{ edit: (p) => <EditDialog row={p} onDone={dialog.close} /> }} />
    </div>
  );
}

function changed(p: AdminPageRow) {
  const date = p.updatedAt ? formatDateTime(p.updatedAt) : null;
  return date ? t.changed(date, p.updatedBy) : t.neverChanged;
}

function EditDialog({ row, onDone }: { row: AdminPageRow; onDone: () => void }) {
  const query = useAdminPage(row.slug);
  return query.data ? (
    <EditForm page={query.data} onDone={onDone} />
  ) : (
    <DialogContent title={t.editTitle(row.title)} description={t.editIntro}>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {() => null}
      </Query>
    </DialogContent>
  );
}

function EditForm({ page, onDone }: { page: AdminPage; onDone: () => void }) {
  const update = useUpdatePage();
  const draft = usePageDraft();
  const toast = useToast();
  const [title, setTitle] = useState(page.title);
  const [body, setBody] = useState(page.body);
  const dirty = title !== page.title || body !== page.body;
  const err = update.error;

  const save = () =>
    update.mutate(
      { slug: page.slug, title, body },
      {
        onSuccess: () => {
          toast({ title: t.saved, tone: "success" });
          onDone();
        },
      },
    );

  return (
    <DialogContent title={t.editTitle(page.title)} description={t.editIntro} dirty={dirty} className="max-h-[calc(100dvh-2rem)] max-w-3xl overflow-y-auto">
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field label={t.titleLabel} required maxLength={80} value={title} error={fieldError(err, "title")} onChange={(e) => setTitle(e.target.value)} />
        {page.hasDraft && body.trim() === "" && (
          <div className="flex flex-col items-start gap-2 rounded-lg border border-border p-3">
            <p className="text-sm text-muted">{t.draftHint}</p>
            <Button type="button" variant="secondary" disabled={draft.isPending} onClick={() => draft.mutate(page.slug, { onSuccess: (d) => setBody(d.body) })}>
              {t.insertDraft}
            </Button>
            <FormError>{draft.error?.message}</FormError>
          </div>
        )}
        <MarkdownEditor label={t.bodyLabel} value={body} onChange={setBody} max={MAX_BODY} error={err} />
        <FormError>{formError(err, ["title", "body"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={update.isPending}>
            {common.save}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}
