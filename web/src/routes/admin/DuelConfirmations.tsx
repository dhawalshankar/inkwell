import { useDuelAdminConfirmations, type DuelAdminConfirmation } from "../../api/adminDuelConfirmations";
import { AdminTable } from "../../features/admin/AdminTable";
import { de } from "../../i18n/de";
import { adminDuelConfirmations as t } from "../../i18n/de/adminDuelConfirmations";
import { formatDateTime } from "../../lib/format";
import { EmptyState, Query, Skeleton, TD, TH, TR } from "../../ui";

// DuelConfirmations is /admin/admin-bestaetigungen: every duel result a
// league admin confirmed for a team this season, with the reason.
export default function DuelConfirmations() {
  const query = useDuelAdminConfirmations();
  return (
    <Query query={query} loading={<Skeleton className="h-64" />}>
      {(data) =>
        !data.season ? (
          <EmptyState title={t.noSeason} />
        ) : (
          <div className="flex flex-col gap-4">
            <div className="flex flex-col gap-1">
              <p className="max-w-prose text-sm text-muted">{t.intro(data.season.name)}</p>
              <p className="max-w-prose text-xs text-muted">{t.provisional}</p>
            </div>
            {data.entries.length === 0 ? (
              <EmptyState title={t.empty} />
            ) : (
              <AdminTable
                actions={false}
                head={
                  <>
                    <TH align="left">{t.whenCol}</TH>
                    <TH align="left">{t.matchCol}</TH>
                    <TH align="left">{t.teamCol}</TH>
                    <TH align="left">{t.adminCol}</TH>
                    <TH align="left">{t.reasonCol}</TH>
                  </>
                }
              >
                <tbody>
                  {data.entries.map((c) => (
                    <TR key={c.id}>
                      <TD align="left" className="align-top text-muted">
                        {formatDateTime(c.confirmedAt)}
                      </TD>
                      <TD align="left" wrap className="align-top">
                        <MatchCell c={c} />
                      </TD>
                      <TD align="left" wrap className="align-top">
                        {c.team.name}
                      </TD>
                      <TD align="left" wrap className="align-top">
                        {c.admin || t.unnamedAdmin(c.adminId)}
                      </TD>
                      <TD align="left" wrap className="align-top whitespace-pre-line">
                        {c.reason}
                      </TD>
                    </TR>
                  ))}
                </tbody>
              </AdminTable>
            )}
          </div>
        )
      }
    </Query>
  );
}

function MatchCell({ c }: { c: DuelAdminConfirmation }) {
  const stage = c.stage === "regular" ? (c.matchdayNo !== null ? t.matchday(c.matchdayNo) : null) : (de.admin.overview.stage[c.stage] ?? c.stage);
  return (
    <div className="flex flex-col">
      <span>{de.admin.overview.pairing(c.teamA.name, c.teamB.name)}</span>
      <span className="text-xs text-muted">{[stage, t.revision(c.revision)].filter(Boolean).join(" · ")}</span>
    </div>
  );
}
