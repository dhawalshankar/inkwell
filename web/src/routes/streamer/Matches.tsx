import { Link, useSearchParams } from "react-router";
import { useStreamMatches, type StreamMatch } from "../../api/streamer";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { Badge, Button, Query, Skeleton } from "../../ui";
import { MatchRow, pairing } from "../judge/parts";
import { Panel } from "../manager/scheduleParts";
import { useStreamerContext } from "./context";
import { ClaimDialog } from "./streamParts";

const t = de.streamer.open;

// Matches is /streamer/matches: the open matches to stream; ?passt=1 keeps
// only those inside one of the streamer's windows.
export default function Matches() {
  const { sel, search } = useStreamerContext();
  const query = useStreamMatches(sel);
  const dialog = useDialog<{ claim: StreamMatch }>();
  const [params, setParams] = useSearchParams();
  const onlyFitting = params.get("passt") === "1";
  const setOnlyFitting = (on: boolean) => {
    const next = new URLSearchParams(params);
    if (on) next.set("passt", "1");
    else next.delete("passt");
    setParams(next, { replace: true });
  };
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
                      <Link to={`/streamer/verfuegbarkeit${search}`} className="text-sm font-semibold">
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
                            <Button size="sm" variant={m.fits ? "primary" : "secondary"} aria-label={t.claimLabel(pairing(m))} onClick={() => dialog.open("claim", m)}>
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
      <DialogSwitch dialog={dialog} views={{ claim: (m) => <ClaimDialog sel={sel} match={m} onDone={dialog.close} /> }} />
    </div>
  );
}
