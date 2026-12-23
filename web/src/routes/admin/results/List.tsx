import { Link, useSearchParams } from "react-router";
import { useAdminResults, type ResultRow, type ResultStatus } from "../../../api/adminResults";
import { DecisionHint } from "../../../features/DecisionHint";
import { ImportedBadge } from "../../../features/admin/Imported";
import { SeasonPicker, useSeasonParam } from "../../../features/admin/SeasonPicker";
import { de } from "../../../i18n/de";
import { formatMatchDate } from "../../../lib/format";
import { Badge, Card, EmptyState, Query, Select, Skeleton, Table, TD, TH, TR, type BadgeTone } from "../../../ui";

const t = de.admin.results;

const statuses: ResultStatus[] = ["alle", "offen", "unveroeffentlicht"];

function useStatusParam(): [ResultStatus, (s: ResultStatus) => void] {
  const [params, setParams] = useSearchParams();
  const raw = params.get("status");
  const status = statuses.find((s) => s === raw) ?? "alle";
  const set = (s: ResultStatus) => {
    const next = new URLSearchParams(params);
    if (s === "alle") next.delete("status");
    else next.set("status", s);
    setParams(next, { replace: true });
  };
  return [status, set];
}

export function rowState(m: ResultRow): { label: string; tone?: BadgeTone } {
  if (m.inReview) return { label: de.status.review, tone: "warning" };
  if (m.isLive) return { label: t.state.live, tone: "danger" };
  if (m.todo === "open") return { label: t.state.open, tone: "warning" };
  if (m.todo === "unpublished") return { label: t.state.unpublished, tone: "accent" };
  if (m.hasResult && m.published) return { label: t.state.published, tone: "success" };
  return { label: t.state.scheduled };
}

const where = (m: ResultRow) => m.stageLabel ?? t.matchday(m.matchdayNo);

export function ResultList() {
  const [status, setStatus] = useStatusParam();
  const query = useAdminResults(useSeasonParam(), status);
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          !data.season ? (
            <EmptyState title={t.noSeason} />
          ) : (
            <>
              <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
                <SeasonPicker seasons={data.seasons} value={data.season.id} />
                <Select
                  label={t.statusLabel}
                  value={status}
                  onValueChange={(v) => setStatus(v as ResultStatus)}
                  options={[
                    { value: "alle", label: t.status.alle(data.counts.all) },
                    { value: "offen", label: t.status.offen(data.counts.open) },
                    { value: "unveroeffentlicht", label: t.status.unveroeffentlicht(data.counts.unpublished) },
                  ]}
                />
              </div>
              {data.matches.length === 0 ? (
                <EmptyState title={data.counts.all === 0 ? t.empty : t.emptyFilter} />
              ) : (
                <Card className="overflow-hidden">
                  <Table>
                    <thead>
                      <tr>
                        <TH align="left">{t.matchCol}</TH>
                        <TH align="left" className="max-sm:hidden">
                          {t.whenCol}
                        </TH>
                        <TH align="left">{t.stateCol}</TH>
                        <TH>{t.scoreCol}</TH>
                      </tr>
                    </thead>
                    <tbody>
                      {data.matches.map((m) => (
                        <ResultListRow key={m.id} m={m} dach={data.season?.dach2027} />
                      ))}
                    </tbody>
                  </Table>
                </Card>
              )}
            </>
          )
        }
      </Query>
    </div>
  );
}

function ResultListRow({ m, dach }: { m: ResultRow; dach: boolean | undefined }) {
  const state = rowState(m);
  const date = m.scheduledAt ? formatMatchDate(m.scheduledAt) : null;
  const shown = m.hasResult || m.isLive || m.gamesA + m.gamesB > 0;
  return (
    <TR>
      <TD align="left" wrap>
        <div className="flex flex-wrap items-center gap-2">
          <Link to={`/admin/ergebnisse/${m.id}`} className="font-medium" aria-label={t.edit(m.teamA.name, m.teamB.name)}>
            {m.teamA.name} – {m.teamB.name}
          </Link>
          {m.imported && <ImportedBadge hint={t.importedHint} />}
        </div>
        <div className="text-xs text-muted">
          {where(m)} · {de.levels(dach).name(m.division)}
          <span className="sm:hidden">{date && ` · ${date}`}</span>
        </div>
      </TD>
      <TD align="left" wrap className="text-sm max-sm:hidden">
        {date ?? "–"}
      </TD>
      <TD align="left" wrap>
        <Badge tone={state.tone}>{state.label}</Badge>
      </TD>
      <TD className="text-sm tabular-nums">
        {shown ? `${m.gamesA}:${m.gamesB}` : "–"}
        {shown && <DecisionHint by={m.decidedBy} className="block" />}
        {shown && m.official && !m.decidedBy && <div className="text-xs text-muted">{t.official}</div>}
      </TD>
    </TR>
  );
}
