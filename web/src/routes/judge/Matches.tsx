import { Link, useSearchParams } from "react-router";
import { useClaimMatch, useJudgeMatches, type JudgeMatch } from "../../api/judge";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { formatMatchDate } from "../../lib/format";
import { Badge, Button, Query, Skeleton, useToast } from "../../ui";
import { Panel } from "../manager/scheduleParts";
import { MatchRow, pairing, startsSoon } from "./parts";

const t = de.judge.open;

// Matches is /judge/matches: the open matches to claim; ?passt=1 keeps only
// those inside one of the judge's windows.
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
  const onlyFitting = params.get("passt") === "1";
  const setOnlyFitting = (on: boolean) => setParams(on ? { passt: "1" } : {}, { replace: true });
  return (
    <div className="flex flex-col gap-6">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => {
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
                            <Button
                              size="sm"
                              variant={m.fits ? "primary" : "secondary"}
                              aria-label={t.claimLabel(pairing(m))}
                              disabled={claim.isPending}
                              onClick={() => (startsSoon(m) ? dialog.open("claimSoon", m) : claimNow(m))}
                            >
                              {t.claim}
                            </Button>
                          }
                        />
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </Panel>
          );
        }}
      </Query>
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
