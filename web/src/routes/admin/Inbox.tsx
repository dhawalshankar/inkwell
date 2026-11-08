import { Check, RotateCcw, Trash2 } from "lucide-react";
import { useSearchParams } from "react-router";
import { inboxStatuses, useDeleteMessage, useInbox, useSetHandled, type ContactMessage, type InboxStatus } from "../../api/adminAnalytics";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Badge, Button, Card, EmptyState, FormError, Query, Select, Skeleton, useToast, type BadgeTone } from "../../ui";

const t = de.admin.inbox;

const topicTones: Record<string, BadgeTone> = { team: "accent", question: "amethyst", press: "warning", other: "neutral" };

type Dialogs = { delete: ContactMessage };

// useStatus is the status in ?status=, the open messages without one.
function useStatus(): [InboxStatus, (s: InboxStatus) => void] {
  const [params, setParams] = useSearchParams();
  const status = inboxStatuses.find((s) => s === params.get("status")) ?? "offen";
  const set = (s: InboxStatus) => {
    const next = new URLSearchParams(params);
    if (s === "offen") next.delete("status");
    else next.set("status", s);
    setParams(next, { replace: true });
  };
  return [status, set];
}

// Inbox is /admin/postfach: the contact form's messages, newest first.
export default function Inbox() {
  const [status, setStatus] = useStatus();
  const query = useInbox(status);
  const dialog = useDialog<Dialogs>();
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <div className="flex flex-wrap items-end gap-3">
        <Select
          label={t.statusLabel}
          value={status}
          onValueChange={(v) => setStatus(v as InboxStatus)}
          options={inboxStatuses.map((s) => ({ value: s, label: t.status[s] }))}
        />
        {query.data && <p className="pb-2 text-sm text-muted">{t.unread(query.data.unread)}</p>}
      </div>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          data.messages.length === 0 ? (
            <EmptyState title={t.empty[status]} />
          ) : (
            <Card className="overflow-hidden">
              <ul className="divide-y divide-border">
                {data.messages.map((m) => (
                  <Message key={m.id} message={m} dialog={dialog} />
                ))}
              </ul>
            </Card>
          )
        }
      </Query>
      <DialogSwitch dialog={dialog} views={{ delete: (m) => <DeleteDialog message={m} onDone={dialog.close} /> }} />
    </div>
  );
}

function Message({ message: m, dialog }: { message: ContactMessage; dialog: DialogControl<Dialogs> }) {
  const setHandled = useSetHandled();
  const toast = useToast();
  const handled = m.handledAt !== null;
  const toggle = () =>
    setHandled.mutate(
      { id: m.id, handled: !handled },
      { onSuccess: () => toast({ title: handled ? t.markedOpen : t.markedHandled, tone: "success" }) },
    );
  return (
    <li className="flex flex-col gap-2 px-4 py-3">
      <div className="flex flex-col gap-1 sm:flex-row sm:items-baseline sm:justify-between sm:gap-4">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <Badge tone={topicTones[m.topic]}>{t.topics[m.topic] ?? m.topic}</Badge>
          <span className="font-medium">{m.name}</span>
          <a href={`mailto:${m.email}`} className="break-all text-sm">
            {m.email}
          </a>
        </div>
        <time dateTime={m.createdAt} className="shrink-0 text-xs text-muted tabular-nums">
          {formatDateTime(m.createdAt)}
        </time>
      </div>
      {m.team && <p className="text-sm text-muted">{t.team(m.team)}</p>}
      <details className="text-sm" open={!handled}>
        <summary className="cursor-pointer text-link">{t.showMessage}</summary>
        <p className="mt-2 max-w-prose break-words whitespace-pre-wrap">{m.message}</p>
      </details>
      {handled && m.handledAt && <p className="text-xs text-muted">{t.handledBy(formatDateTime(m.handledAt) ?? m.handledAt, m.handledBy)}</p>}
      <FormError>{setHandled.error?.message}</FormError>
      <div className="flex flex-wrap gap-2">
        <Button variant="secondary" size="sm" onClick={toggle} disabled={setHandled.isPending}>
          {handled ? <RotateCcw /> : <Check />}
          {handled ? t.markOpen : t.markHandled}
        </Button>
        <Button variant="ghost" size="sm" aria-label={t.deleteFor(m.name)} onClick={() => dialog.open("delete", m)}>
          <Trash2 />
          {de.admin.delete}
        </Button>
      </div>
    </li>
  );
}

function DeleteDialog({ message, onDone }: { message: ContactMessage; onDone: () => void }) {
  const deleteMessage = useDeleteMessage();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteConfirm(message.name)}
      description={t.deleteHint}
      action={de.admin.delete}
      pending={deleteMessage.isPending}
      error={deleteMessage.error?.message}
      onConfirm={() =>
        deleteMessage.mutate(message.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
