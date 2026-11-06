import { useState } from "react";
import { useAudit, type AuditEntry } from "../../api/admin";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Button, Card, EmptyState, ErrorState, Skeleton, Table, TD, TH, TR } from "../../ui";

const t = de.admin;

// Activity is /admin/aktivitaet: the audit log, newest first, paged.
export default function Activity() {
  const [hideLogins, setHideLogins] = useState(true);
  const query = useAudit(hideLogins);
  const entries = query.data?.pages.flatMap((p) => p.entries) ?? [];
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <p className="max-w-prose text-sm text-muted">{t.activityIntro}</p>
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            className="size-4 accent-[var(--accent)]"
            checked={hideLogins}
            onChange={(e) => setHideLogins(e.target.checked)}
          />
          {t.hideLogins}
        </label>
      </div>
      {query.isPending ? (
        <Skeleton className="h-64" />
      ) : query.isError && entries.length === 0 ? (
        <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />
      ) : entries.length === 0 ? (
        <EmptyState title={t.noActivity} />
      ) : (
        <Card className="overflow-hidden">
          <Table>
            <thead>
              <tr>
                <TH align="left">{t.when}</TH>
                <TH align="left">{t.who}</TH>
                <TH align="left">{t.what}</TH>
              </tr>
            </thead>
            <tbody>
              {entries.map((e) => (
                <TR key={e.id}>
                  <TD align="left" className="align-top text-muted">
                    {formatDateTime(e.at)}
                  </TD>
                  <TD align="left" wrap className="align-top">
                    <Actor entry={e} />
                  </TD>
                  <TD align="left" wrap className="align-top">
                    <What entry={e} />
                  </TD>
                </TR>
              ))}
            </tbody>
          </Table>
        </Card>
      )}
      {query.hasNextPage && (
        <Button variant="secondary" className="self-center" onClick={() => void query.fetchNextPage()} disabled={query.isFetchingNextPage}>
          {t.more}
        </Button>
      )}
    </div>
  );
}

function Actor({ entry }: { entry: AuditEntry }) {
  if (entry.actor) return <span title={entry.actor.email}>{entry.actor.name || entry.actor.email}</span>;
  return <span className="text-muted">{t.cli}</span>;
}

// What is the action in words, its target and the details worth reading.
function What({ entry }: { entry: AuditEntry }) {
  const label = t.actions[entry.action] ?? entry.action;
  return (
    <div className="flex flex-col gap-0.5">
      <span>
        {label}
        {entry.target && <span className="break-all text-muted">: {entry.target}</span>}
      </span>
      <Detail entry={entry} />
    </div>
  );
}

function roleList(v: unknown) {
  if (!Array.isArray(v) || v.length === 0) return de.auth.noRoles;
  return v.map((r) => de.auth.roleNames[r as keyof typeof de.auth.roleNames] ?? String(r)).join(", ");
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
const field = (k: string) => t.seasonFields[k] ?? k;
const value = (v: unknown) => (typeof v === "boolean" ? (v ? de.common.yes : de.common.no) : typeof v === "string" ? v : JSON.stringify(v));

function Detail({ entry }: { entry: AuditEntry }) {
  const d = entry.detail;
  if (!d) return null;
  let text: string;
  if (entry.action === "account.roles") text = `${roleList(d.from)} → ${roleList(d.to)}`;
  else if (entry.action === "account.invite") text = `${t.rolesLabel}: ${roleList(d.roles)}`;
  else if (entry.action.endsWith(".update") && isRecord(d.from) && isRecord(d.to)) {
    const from = d.from;
    text = Object.entries(d.to)
      .map(([k, v]) => `${field(k)}: ${value(from[k])} → ${value(v)}`)
      .join(", ");
  } else text = Object.entries(d)
    .map(([k, v]) => `${field(k)}: ${value(v)}`)
    .join(", ");
  return <span className="text-xs text-muted">{text}</span>;
}
