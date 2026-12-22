import { Copy, KeyRound, Minus, Plus } from "lucide-react";
import { useState } from "react";
import { useLore, useRotateOverlaySecret, useSetLore, useStreamerMe, useStreamMatches, type LoreTable, type OverlaySecret, type StreamMatch } from "../../api/streamer";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { de } from "../../i18n/de";
import { Button, Dialog, Field, FormError, Query, Skeleton, useToast } from "../../ui";
import { MatchRow } from "../judge/parts";
import { Panel } from "../manager/scheduleParts";
import { useStreamerContext } from "./context";

const t = de.streamer.overlay;

const loreMax = 20;

const clampLore = (n: number) => Math.min(loreMax, Math.max(0, n));

// Overlay is /streamer/overlay: the OBS browser-source links, shown once
// when made, and the lore counter for the active match.
export default function Overlay() {
  const { sel } = useStreamerContext();
  const me = useStreamerMe(sel);
  const matches = useStreamMatches(sel);
  return (
    <div className="flex flex-col gap-6">
      <div className="max-w-prose space-y-2 text-sm text-muted">
        <p>{t.intro}</p>
        <p>{t.timerHint}</p>
      </div>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-6 xl:grid-cols-2 xl:items-start">
        <Query query={me} loading={<Skeleton className="h-48" />}>
          {(profile) => <Links key={profile.slug} sel={sel} hasSecret={profile.overlay.hasSecret} />}
        </Query>
        <Query query={matches} loading={<Skeleton className="h-48" />}>
          {(data) => <Lore sel={sel} match={data.mine.find((m) => m.active) ?? null} />}
        </Query>
      </div>
    </div>
  );
}

const urlKeys = ["scoreboard", "decks", "lore", "timer", "timerNumber"] as const;

function Links({ sel, hasSecret }: { sel: string; hasSecret: boolean }) {
  const rotate = useRotateOverlaySecret(sel);
  const toast = useToast();
  const [created, setCreated] = useState<OverlaySecret | null>(null);
  const [confirming, setConfirming] = useState(false);
  const make = () =>
    rotate.mutate(undefined, {
      onSuccess: (body) => {
        setCreated(body);
        setConfirming(false);
      },
      onError: (err) => !confirming && toast({ title: err.message, tone: "danger" }),
    });
  const copy = (url: string) =>
    void navigator.clipboard
      ?.writeText(url)
      .then(() => toast({ title: t.copied, tone: "success" }))
      .catch(() => undefined);
  return (
    <Panel title={t.linksTitle}>
      <div className="flex flex-col gap-4">
        {created ? (
          <>
            <p className="text-sm font-medium">{t.once}</p>
            {urlKeys.map((k) => (
              <div key={k} className="flex items-end gap-2">
                <Field label={t.urls[k]} readOnly value={created.urls[k]} className="min-w-0 flex-1" onFocus={(e) => e.currentTarget.select()} />
                <Button variant="secondary" size="icon" aria-label={t.copy(t.urls[k])} onClick={() => copy(created.urls[k])}>
                  <Copy />
                </Button>
              </div>
            ))}
            <p className="text-xs text-muted">{t.sizeHint}</p>
          </>
        ) : (
          <p className="text-sm text-muted">{hasSecret ? t.hasSecret : t.noSecret}</p>
        )}
        <div className="flex justify-end">
          <Button
            variant={hasSecret || created ? "secondary" : "primary"}
            disabled={rotate.isPending}
            aria-busy={rotate.isPending || undefined}
            onClick={() => (hasSecret || created ? setConfirming(true) : make())}
          >
            <KeyRound />
            {hasSecret || created ? t.rotate : t.create}
          </Button>
        </div>
      </div>
      <Dialog open={confirming} onOpenChange={setConfirming}>
        {confirming && (
          <ConfirmDialog title={t.rotateConfirm} description={t.rotateHint} action={t.rotate} pending={rotate.isPending} error={rotate.error?.message} onConfirm={make} />
        )}
      </Dialog>
    </Panel>
  );
}

function Lore({ sel, match }: { sel: string; match: StreamMatch | null }) {
  return (
    <Panel title={t.loreTitle}>
      {match ? (
        <div className="flex flex-col gap-4">
          <MatchRow match={match} />
          <p className="text-sm text-muted">{t.loreIntro}</p>
          <LoreTables sel={sel} match={match} />
        </div>
      ) : (
        <p className="text-sm text-muted">{t.noActive}</p>
      )}
    </Panel>
  );
}

function LoreTables({ sel, match }: { sel: string; match: StreamMatch }) {
  const query = useLore(sel, match.id);
  const set = useSetLore(sel, match.id);
  const change = (row: LoreTable, side: "a" | "b", by: number) => set.mutate({ ...row, [side]: clampLore(row[side] + by) });
  return (
    <Query query={query} loading={<Skeleton className="h-32" />}>
      {(data) =>
        data.tables.length === 0 ? (
          <p className="text-sm text-muted">{t.noTables}</p>
        ) : (
          <div className="flex flex-col gap-3">
            <ul className="flex flex-col divide-y divide-border">
              {data.tables.map((row) => (
                <li key={row.table} className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0">
                  <p className="label-caps text-muted">{match.format === "dach2027" ? de.duel.tables.table(row.table) : t.table(row.table)}</p>
                  <div className="grid grid-cols-[minmax(0,1fr)] gap-3 sm:grid-cols-2">
                    <Counter team={match.teamA.name} table={row.table} value={row.a} pending={set.isPending} onChange={(by) => change(row, "a", by)} />
                    <Counter team={match.teamB.name} table={row.table} value={row.b} pending={set.isPending} onChange={(by) => change(row, "b", by)} />
                  </div>
                </li>
              ))}
            </ul>
            <FormError>{set.error?.message}</FormError>
          </div>
        )
      }
    </Query>
  );
}

function Counter({ team, table, value, pending, onChange }: { team: string; table: number; value: number; pending: boolean; onChange: (by: number) => void }) {
  return (
    <div className="flex items-center gap-2">
      <span className="min-w-0 flex-1 truncate text-sm">{team}</span>
      <Button variant="secondary" size="icon" aria-label={t.less(team, table)} disabled={pending || value <= 0} onClick={() => onChange(-1)}>
        <Minus />
      </Button>
      <output aria-label={t.value(team, value)} className="w-8 text-center font-display text-xl font-semibold tabular-nums">
        {value}
      </output>
      <Button variant="secondary" size="icon" aria-label={t.more(team, table)} disabled={pending || value >= loreMax} onClick={() => onChange(1)}>
        <Plus />
      </Button>
    </div>
  );
}
