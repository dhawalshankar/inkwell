import { DoorOpen } from "lucide-react";
import type { ReactNode } from "react";
import { Link, useSearchParams } from "react-router";
import { useClaimMatch, useJudgeMatches, type JudgeMatch, type JudgeMatches } from "../../api/judge";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { formatMatchDate } from "../../lib/format";
import { Badge, Button, Query, Skeleton, Tabs, TabsContent, TabsList, TabsTrigger, useToast } from "../../ui";
import { Panel } from "../manager/scheduleParts";
import { MatchRow, pairing, startsSoon } from "./parts";

const t = de.judge.open;

const views = ["vergeben", "terminiert", "offen", "veroeffentlicht"] as const;
type View = (typeof views)[number];
type BoardView = Exclude<View, "vergeben">;

const isView = (s: string | null): s is View => (views as readonly string[]).includes(s ?? "");

// What each view of the season's calendar shows; played ones newest first.
const board: Record<BoardView, (all: JudgeMatch[]) => JudgeMatch[]> = {
  terminiert: (all) => all.filter((m) => m.scheduledAt !== null && !m.hasResult),
  offen: (all) => all.filter((m) => !m.hasResult),
  veroeffentlicht: (all) => all.filter((m) => m.hasResult && m.published).reverse(),
};

// Matches is /judge/matches. ?ansicht= picks the list: the matches still to
// claim (the default; ?passt=1 keeps only those inside one of the judge's
// windows), every dated one, everything still to play, or the published
// results. Every match leads to its draft room, claimed or not.
export default function Matches() {
  const query = useJudgeMatches();
  const claim = useClaimMatch();
  const toast = useToast();
  const dialog = useDialog<{ claimSoon: JudgeMatch }>();
  const claimNow = (m: JudgeMatch, onDone?: () => void) =>
    claim.mutate(m.id, {
      onSuccess: () => {
        toast({ title: t.claimed, tone: "success" });
        onDone?.();
      },
      onError: (err) => {
        if (!onDone) toast({ title: err.message, tone: "danger" });
      },
    });
  const [params, setParams] = useSearchParams();
  const asked = params.get("ansicht");
  const view: View = isView(asked) ? asked : "vergeben";
  const onlyFitting = params.get("passt") === "1";
  const setOnlyFitting = (on: boolean) => setParams(on ? { passt: "1" } : {}, { replace: true });
  const claimButton = (m: JudgeMatch) => (
    <Button
      size="sm"
      variant={m.fits ? "primary" : "secondary"}
      aria-label={t.claimLabel(pairing(m))}
      disabled={claim.isPending}
      onClick={() => (startsSoon(m) ? dialog.open("claimSoon", m) : claimNow(m))}
    >
      {t.claim}
    </Button>
  );
  return (
    <div className="flex flex-col gap-6">
      <Tabs value={view} onValueChange={(v) => setParams(v === "vergeben" ? {} : { ansicht: v }, { replace: true })}>
        <TabsList aria-label={t.viewsLabel} className="max-w-full flex-wrap rounded-2xl">
          {views.map((v) => (
            <TabsTrigger key={v} value={v}>
              {t.views[v]}
            </TabsTrigger>
          ))}
        </TabsList>
        {views.map((v) => (
          <TabsContent key={v} value={v} className="flex flex-col gap-6">
            {v === view && (
              <>
                <p className="max-w-prose text-sm text-muted">{v === "vergeben" ? t.intro : t.viewIntro[v]}</p>
                <Query query={query} loading={<Skeleton className="h-64" />}>
                  {(data) =>
                    v === "vergeben" ? (
                      <ToClaim data={data} onlyFitting={onlyFitting} setOnlyFitting={setOnlyFitting} claimButton={claimButton} />
                    ) : (
                      <Board title={t.views[v]} none={t.viewNone[v]} matches={board[v](data.all)} claimButton={claimButton} />
                    )
                  }
                </Query>
              </>
            )}
          </TabsContent>
        ))}
      </Tabs>
      <DialogSwitch
        dialog={dialog}
        views={{
          claimSoon: (m) => (
            <ConfirmDialog
              title={t.claimSoonConfirm}
              description={t.claimSoonHint(pairing(m), formatMatchDate(m.scheduledAt ?? "") ?? "")}
              action={t.claim}
              tone="primary"
              pending={claim.isPending}
              error={claim.error?.message}
              onConfirm={() => claimNow(m, dialog.close)}
            />
          ),
        }}
      />
    </div>
  );
}

type ClaimButton = (m: JudgeMatch) => ReactNode;

function Watch({ match: m }: { match: JudgeMatch }) {
  return (
    <Button variant="ghost" size="sm" asChild>
      <Link to={`/match/${m.id}`} aria-label={t.watchLabel(pairing(m))}>
        <DoorOpen />
        {t.watch}
      </Link>
    </Button>
  );
}

function ToClaim({ data, onlyFitting, setOnlyFitting, claimButton }: { data: JudgeMatches; onlyFitting: boolean; setOnlyFitting: (on: boolean) => void; claimButton: ClaimButton }) {
  const shown = onlyFitting ? data.open.filter((m) => m.fits) : data.open;
  return (
    <Panel title={t.title}>
      <div className="flex flex-col gap-4">
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-5 shrink-0 accent-[var(--accent)]" checked={onlyFitting} onChange={(e) => setOnlyFitting(e.target.checked)} />
          {t.fitsFilter}
        </label>
        {shown.length === 0 ? (
          <div className="flex flex-col items-start gap-3">
            <p className="text-sm text-muted">{onlyFitting && data.open.length > 0 ? t.noneFitting : t.none}</p>
            {onlyFitting && (
              <Link to="/judge/verfuegbarkeit" className="text-sm font-semibold">
                {t.toSlots}
              </Link>
            )}
          </div>
        ) : (
          <ul className="flex flex-col gap-2">
            {shown.map((m) => (
              <li key={m.id} className={cn("rounded-xl border bg-surface px-3 py-2.5", m.fits ? "border-accent" : "border-border")}>
                <MatchRow
                  match={m}
                  badge={m.fits && <Badge tone="success">{t.fits}</Badge>}
                  actions={
                    <>
                      <Watch match={m} />
                      {claimButton(m)}
                    </>
                  }
                />
              </li>
            ))}
          </ul>
        )}
      </div>
    </Panel>
  );
}

// Crew is who judges and streams a match, with the way to the stream.
function Crew({ match: m }: { match: JudgeMatch }) {
  const link = m.hasResult ? (m.vodUrl ?? m.streamUrl) : m.streamUrl;
  return (
    <p className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
      <span className={cn(!m.judge && !m.hasResult && "font-semibold text-warning")}>
        {m.judge ? (m.judge.mine ? t.judgedByMe : t.judgedBy(m.judge.name)) : t.noJudge}
      </span>
      <span className="text-muted">{m.streamer ? t.streamedBy(m.streamer) : t.noStreamer}</span>
      {link && (
        <a href={link} target="_blank" rel="noreferrer" className="font-semibold">
          {m.hasResult && m.vodUrl ? t.toVod : t.toStream}
        </a>
      )}
    </p>
  );
}

function Board({ title, none, matches, claimButton }: { title: string; none: string; matches: JudgeMatch[]; claimButton: ClaimButton }) {
  return (
    <Panel title={title}>
      {matches.length === 0 ? (
        <p className="text-sm text-muted">{none}</p>
      ) : (
        <ul className="flex flex-col divide-y divide-border">
          {matches.map((m) => (
            <li key={m.id} className="py-3 first:pt-0 last:pb-0">
              <MatchRow
                match={m}
                badge={m.fits && m.claimable && <Badge tone="success">{t.fits}</Badge>}
                actions={
                  <>
                    <Watch match={m} />
                    {m.claimable && claimButton(m)}
                  </>
                }
              >
                <Crew match={m} />
              </MatchRow>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}
