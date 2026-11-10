import { ShieldAlert } from "lucide-react";
import { useState } from "react";
import { useIssueWarning, useWarningOptions, type RoomSide, type RoomView } from "../../api/room";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Badge, Button, FormError, Query, Select, Skeleton, useToast } from "../../ui";
import { onSubmit } from "../AuthCard";
import { TextArea } from "../TextArea";
import { RoomPanel, sides } from "./parts";

const t = de.room.warnings;
const wholeTeam = "team";

export function JudgeWarnings({ view }: { view: RoomView }) {
  const options = useWarningOptions(view.matchId, true);
  const issue = useIssueWarning(view.matchId);
  const toast = useToast();
  const empty = { team: "a" as RoomSide, player: wholeTeam, category: "", note: "" };
  const [form, setForm] = useState(empty);
  const set = <K extends keyof typeof form>(key: K, value: (typeof form)[K]) => setForm((f) => ({ ...f, [key]: value }));
  const warnings = view.warnings ?? [];
  return (
    <RoomPanel title={t.title}>
      {warnings.length === 0 ? (
        <p className="text-sm text-muted">{t.empty}</p>
      ) : (
        <ul className="flex flex-col gap-2 text-sm">
          {warnings.map((w) => (
            <li key={w.seq} className="flex flex-col gap-0.5 rounded-xl border border-border bg-surface-2 px-3 py-2">
              <span className="flex flex-wrap items-center gap-2">
                <Badge tone="warning">{w.category}</Badge>
                <span className="font-medium break-words">{w.player ?? view.teams[w.team].name}</span>
                <span className="ml-auto text-xs text-muted tabular-nums">{formatDateTime(w.at)}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
      <Query query={options} loading={<Skeleton className="h-32" />}>
        {(o) => (
          <form
            className="flex flex-col gap-3"
            onSubmit={onSubmit(() =>
              issue.mutate(
                {
                  team: form.team,
                  ...(form.player !== wholeTeam ? { player: Number(form.player) } : {}),
                  category: Number(form.category),
                  note: form.note.trim(),
                },
                {
                  onSuccess: () => {
                    setForm(empty);
                    toast({ title: t.sent, tone: "success" });
                  },
                },
              ),
            )}
          >
            <h4 className="text-sm font-medium">{t.add}</h4>
            <div className="grid gap-3 sm:grid-cols-2">
              <Select
                label={t.team}
                value={form.team}
                onValueChange={(v) => setForm((f) => ({ ...f, team: v as RoomSide, player: wholeTeam }))}
                options={sides.map((s) => ({ value: s, label: view.teams[s].name }))}
                className="w-full"
              />
              <Select
                label={t.player}
                value={form.player}
                onValueChange={(v) => set("player", v)}
                options={[{ value: wholeTeam, label: t.wholeTeam }, ...o.rosters[form.team].map((p) => ({ value: String(p.id), label: p.name }))]}
                className="w-full"
              />
            </div>
            <Select
              label={t.category}
              placeholder={t.pickCategory}
              value={form.category}
              onValueChange={(v) => set("category", v)}
              options={o.categories.map((c) => ({ value: String(c.id), label: c.name }))}
              className="w-full"
            />
            <TextArea label={t.note} rows={2} maxLength={1000} value={form.note} onChange={(e) => set("note", e.target.value)} />
            <FormError>{issue.error?.message}</FormError>
            <div className="flex justify-end">
              <Button type="submit" variant="secondary" disabled={form.category === "" || issue.isPending} aria-busy={issue.isPending || undefined}>
                <ShieldAlert />
                {t.send}
              </Button>
            </div>
          </form>
        )}
      </Query>
    </RoomPanel>
  );
}
