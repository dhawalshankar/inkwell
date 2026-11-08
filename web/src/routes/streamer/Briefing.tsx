import { ArrowLeft, Copy, Link2, Trash2 } from "lucide-react";
import { useState } from "react";
import { Link, useParams } from "react-router";
import { fieldError, formError } from "../../api/client";
import {
  useCasterLinks,
  useCreateCasterLink,
  useDeleteCasterLink,
  useStreamMatches,
  useTwitchCommercial,
  useTwitchRaid,
  useTwitchTitle,
  type CasterLink,
  type CommercialLength,
  type CreatedCasterLink,
  type StreamMatch,
} from "../../api/streamer";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { CasterBriefing } from "../../features/CasterBriefing";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Button, Dialog, DialogClose, DialogContent, Field, FormError, Query, Select, Skeleton, useToast } from "../../ui";
import { Panel } from "../manager/scheduleParts";
import { useStreamerContext } from "./context";

const t = de.streamer.briefing;

// Briefing is /streamer/briefing/:matchId: the caster briefing for one of the
// streamer's matches, the read-only links for casters, and Twitch actions
// when the match runs on a connected league channel.
export default function Briefing() {
  const { sel, search, isAdmin } = useStreamerContext();
  const matchId = Number(useParams().matchId);
  const matches = useStreamMatches(sel);
  const match = matches.data?.mine.find((m) => m.id === matchId);
  return (
    <div className="flex flex-col gap-6">
      <Link to={`/streamer${search}`} className="flex items-center gap-1 self-start text-sm">
        <ArrowLeft aria-hidden className="size-4" />
        {t.back}
      </Link>
      <CasterBriefing matchId={matchId} />
      {matches.isPending ? (
        <Skeleton className="h-32" />
      ) : match || isAdmin ? (
        <div className="grid grid-cols-[minmax(0,1fr)] gap-6 xl:grid-cols-2 xl:items-start">
          <CasterLinks sel={sel} matchId={matchId} />
          {match?.twitch.connected && match.channel && match.channel !== "own" && <Twitch sel={sel} match={match} />}
        </div>
      ) : (
        <p className="text-sm text-muted">{t.notMine}</p>
      )}
    </div>
  );
}

type Dialogs = { created: CreatedCasterLink; remove: CasterLink };

function CasterLinks({ sel, matchId }: { sel: string; matchId: number }) {
  const query = useCasterLinks(sel, matchId);
  const create = useCreateCasterLink(sel, matchId);
  const dialog = useDialog<Dialogs>();
  const [label, setLabel] = useState("");
  const submit = () => {
    const trimmed = label.trim();
    create.mutate(trimmed ? { label: trimmed } : {}, {
      onSuccess: (body) => {
        setLabel("");
        dialog.open("created", body);
      },
    });
  };
  return (
    <Panel title={t.castersTitle}>
      <div className="flex flex-col gap-4">
        <p className="text-sm text-muted">{t.castersIntro}</p>
        <Query query={query} loading={<Skeleton className="h-20" />}>
          {(links) =>
            links.length === 0 ? (
              <p className="text-sm text-muted">{t.castersNone}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-border">
                {links.map((l) => (
                  <li key={l.id} className="flex items-center gap-3 py-2">
                    <div className="min-w-0 flex-1">
                      <p className="text-sm font-medium break-words">{l.label || t.unnamed}</p>
                      <p className="text-xs text-muted tabular-nums">{t.until(formatDateTime(l.expiresAt) ?? "")}</p>
                    </div>
                    <Button variant="ghost" size="icon" aria-label={t.deleteLabel(l.label || t.unnamed)} onClick={() => dialog.open("remove", l)}>
                      <Trash2 />
                    </Button>
                  </li>
                ))}
              </ul>
            )
          }
        </Query>
        <form className="flex flex-col gap-3" onSubmit={onSubmit(submit)}>
          <Field label={t.labelLabel} maxLength={100} autoComplete="off" hint={t.labelHint} value={label} error={fieldError(create.error, "label")} onChange={(e) => setLabel(e.target.value)} />
          <FormError>{formError(create.error, ["label"])}</FormError>
          <div className="flex justify-end">
            <Button type="submit" disabled={create.isPending} aria-busy={create.isPending || undefined}>
              <Link2 />
              {t.create}
            </Button>
          </div>
        </form>
      </div>
      <DialogSwitch
        dialog={dialog}
        views={{
          created: (body) => <CreatedDialog created={body} />,
          remove: (l) => <RemoveDialog sel={sel} matchId={matchId} link={l} onDone={dialog.close} />,
        }}
      />
    </Panel>
  );
}

function CreatedDialog({ created }: { created: CreatedCasterLink }) {
  const toast = useToast();
  const copy = () =>
    void navigator.clipboard
      ?.writeText(created.url)
      .then(() => toast({ title: t.copied, tone: "success" }))
      .catch(() => undefined);
  return (
    <DialogContent title={t.createdTitle} description={t.createdHint}>
      <div className="flex flex-col gap-3">
        <div className="flex items-end gap-2">
          <Field label={t.linkLabel} readOnly value={created.url} className="min-w-0 flex-1" onFocus={(e) => e.currentTarget.select()} hint={t.linkOnce} />
          <Button variant="secondary" size="icon" aria-label={t.copy} onClick={copy} className="mb-5">
            <Copy />
          </Button>
        </div>
        <DialogClose asChild>
          <Button className="self-end">{de.admin.done}</Button>
        </DialogClose>
      </div>
    </DialogContent>
  );
}

function RemoveDialog({ sel, matchId, link, onDone }: { sel: string; matchId: number; link: CasterLink; onDone: () => void }) {
  const remove = useDeleteCasterLink(sel, matchId);
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteConfirm}
      description={t.deleteHint}
      action={de.admin.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(link.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

const lengths: CommercialLength[] = [30, 60, 90, 120, 150, 180];

function Twitch({ sel, match }: { sel: string; match: StreamMatch }) {
  const title = useTwitchTitle(sel, match.id);
  const commercial = useTwitchCommercial(sel, match.id);
  const raid = useTwitchRaid(sel, match.id);
  const toast = useToast();
  const [titleText, setTitleText] = useState("");
  const [length, setLength] = useState<CommercialLength>(60);
  const [raidTo, setRaidTo] = useState("");
  const [confirmRaid, setConfirmRaid] = useState(false);
  const fail = (err: Error) => toast({ title: err.message, tone: "danger" });
  const setTitle = () => {
    const text = titleText.trim();
    title.mutate(text ? { title: text } : {}, { onSuccess: (body) => toast({ title: t.titleSet(body.title), tone: "success" }) });
  };
  const runCommercial = () => commercial.mutate(length, { onSuccess: (body) => toast({ title: t.commercialRun(body.retryAfter), tone: "success" }), onError: fail });
  const startRaid = () =>
    raid.mutate(raidTo.trim(), {
      onSuccess: () => {
        setConfirmRaid(false);
        setRaidTo("");
        toast({ title: t.raidStarted, tone: "success" });
      },
    });
  return (
    <Panel title={t.twitchTitle}>
      <div className="flex flex-col gap-5">
        <p className="text-sm text-muted">{t.twitchIntro(de.streamer.channels[match.channel ?? "ltd1"])}</p>
        <form className="flex flex-col gap-3" onSubmit={onSubmit(setTitle)}>
          <Field label={t.titleLabel} maxLength={140} hint={t.titleHint} value={titleText} error={fieldError(title.error, "title")} onChange={(e) => setTitleText(e.target.value)} />
          <FormError>{formError(title.error, ["title"])}</FormError>
          <Button type="submit" variant="secondary" className="self-end" disabled={title.isPending}>
            {t.setTitle}
          </Button>
        </form>
        <div className="flex flex-wrap items-end gap-3">
          <Select
            label={t.commercialLabel}
            value={String(length)}
            onValueChange={(v) => setLength(Number(v) as CommercialLength)}
            className="w-full sm:w-48"
            options={lengths.map((n) => ({ value: String(n), label: t.seconds(n) }))}
          />
          <Button variant="secondary" disabled={commercial.isPending} onClick={runCommercial}>
            {t.runCommercial}
          </Button>
        </div>
        <form className="flex flex-col gap-3" onSubmit={onSubmit(() => raidTo.trim() && setConfirmRaid(true))}>
          <Field label={t.raidLabel} required maxLength={25} autoComplete="off" value={raidTo} onChange={(e) => setRaidTo(e.target.value)} />
          <Button type="submit" variant="secondary" className="self-end" disabled={raid.isPending}>
            {t.raid}
          </Button>
        </form>
      </div>
      <Dialog open={confirmRaid} onOpenChange={setConfirmRaid}>
        {confirmRaid && (
          <ConfirmDialog title={t.raidConfirm(raidTo.trim())} description={t.raidHint} action={t.raid} tone="primary" pending={raid.isPending} error={raid.error?.message} onConfirm={startRaid} />
        )}
      </Dialog>
    </Panel>
  );
}
