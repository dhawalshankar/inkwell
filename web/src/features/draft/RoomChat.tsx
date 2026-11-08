import { Send, Trash2 } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import type { ChatMessage } from "../../api/managerSchedule";
import { useDeleteRoomChat, usePostRoomChat, useRoomChat, type RoomView } from "../../api/room";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { formatDateTime } from "../../lib/format";
import { Button, Dialog, FormError, Query, Skeleton } from "../../ui";
import { ConfirmDialog } from "../admin/ConfirmDialog";
import { onSubmit } from "../AuthCard";
import { RoomPanel } from "./parts";

const t = de.room.chat;
const m = de.manager.schedule;

function author(msg: ChatMessage) {
  if (msg.mine) return m.chatYou;
  const name = msg.author.name ?? m.chatUnknown;
  return msg.author.team ? `${name} · ${msg.author.team.name}` : `${name} · ${m.chatAdmin}`;
}

export function RoomChat({ view }: { view: RoomView }) {
  const query = useRoomChat(view.matchId, true);
  const post = usePostRoomChat(view.matchId);
  const remove = useDeleteRoomChat(view.matchId);
  const isAdmin = view.viewer.role === "admin";
  const [body, setBody] = useState("");
  const [deleting, setDeleting] = useState<ChatMessage | null>(null);
  const inputId = useId();
  const list = useRef<HTMLOListElement>(null);
  const count = query.data?.messages.length ?? 0;
  useEffect(() => {
    const el = list.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [count]);
  const submit = () => post.mutate(body.trim(), { onSuccess: () => setBody("") });
  return (
    <RoomPanel title={t.title}>
      <Query query={query} loading={<Skeleton className="h-40" />}>
        {(chat) => (
          <div className="flex flex-col gap-4">
            <p className="text-sm text-muted">{t.intro}</p>
            {chat.messages.length === 0 ? (
              <p className="text-sm text-muted">{m.chatEmpty}</p>
            ) : (
              <ol ref={list} aria-label={t.title} tabIndex={0} className="flex max-h-80 flex-col gap-3 overflow-y-auto">
                {chat.messages.map((msg) => (
                  <li key={msg.id} className={cn("flex flex-col gap-1 rounded-xl border border-border px-3 py-2", msg.mine ? "bg-surface-2" : "bg-surface")}>
                    <div className="flex items-center gap-2 text-xs text-muted">
                      <span className="min-w-0 flex-1 break-words">{author(msg)}</span>
                      <time dateTime={msg.createdAt} className="shrink-0 tabular-nums">
                        {formatDateTime(msg.createdAt)}
                      </time>
                      {isAdmin && (
                        <Button variant="ghost" size="icon" className="-my-2 -mr-2" aria-label={m.chatDelete} onClick={() => setDeleting(msg)}>
                          <Trash2 />
                        </Button>
                      )}
                    </div>
                    <p className="text-sm break-words whitespace-pre-wrap">{msg.body}</p>
                  </li>
                ))}
              </ol>
            )}
            {chat.canWrite ? (
              <form className="flex flex-col gap-2" onSubmit={onSubmit(submit)}>
                <label htmlFor={inputId} className="text-sm font-medium">
                  {m.chatLabel}
                </label>
                <textarea
                  id={inputId}
                  rows={2}
                  maxLength={2000}
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                  className={cn(
                    "w-full rounded-xl border bg-surface px-3.5 py-2 placeholder:text-muted hover:bg-surface-2 focus-visible:border-accent focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-accent/15",
                    post.error ? "border-danger" : "border-border",
                  )}
                />
                <FormError>{post.error?.message}</FormError>
                <div className="flex justify-end">
                  <Button type="submit" disabled={post.isPending || body.trim() === ""} aria-busy={post.isPending || undefined}>
                    <Send />
                    {m.chatSend}
                  </Button>
                </div>
              </form>
            ) : (
              <p className="text-sm text-muted">{m.chatClosed}</p>
            )}
          </div>
        )}
      </Query>
      <Dialog open={deleting !== null} onOpenChange={(open) => !open && setDeleting(null)}>
        {deleting && (
          <ConfirmDialog
            title={m.chatDeleteConfirm}
            description={m.chatDeleteHint}
            action={m.chatDelete}
            pending={remove.isPending}
            error={remove.error?.message}
            onConfirm={() => remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
          />
        )}
      </Dialog>
    </RoomPanel>
  );
}
