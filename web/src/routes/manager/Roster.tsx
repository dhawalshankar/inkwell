import { useManagerTeam, type ManagerTeam } from "../../api/manager";
import { PlayerLink } from "../../features/NameLink";
import { de } from "../../i18n/de";
import { Badge, Card, EmptyState, Query, Skeleton, Table, TD, TH, TR, type BadgeTone } from "../../ui";
import { useManagerContext } from "./context";

const t = de.manager.roster;

const roleTone: Record<ManagerTeam["roster"][number]["role"], BadgeTone> = { captain: "accent", player: "neutral", sub: "steel" };

// Roster is /manager/kader: who plays for the team this season.
export default function Roster() {
  const { slug } = useManagerContext();
  const query = useManagerTeam(slug);
  return (
    <div className="flex flex-col gap-4">
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          !data.season ? (
            <EmptyState title={t.noSeason} />
          ) : (
            <>
              <p className="max-w-prose text-sm text-muted">{t.intro(data.season.name)}</p>
              {data.roster.length === 0 ? (
                <EmptyState title={t.empty} />
              ) : (
                <Card className="overflow-hidden">
                  <Table>
                    <thead>
                      <tr>
                        <TH align="left">{t.nameCol}</TH>
                        <TH align="left">{t.roleCol}</TH>
                      </tr>
                    </thead>
                    <tbody>
                      {data.roster.map((p) => (
                        <TR key={p.slug}>
                          <TD align="left" wrap>
                            <PlayerLink slug={p.slug}>{p.name}</PlayerLink>
                          </TD>
                          <TD align="left">
                            <Badge tone={roleTone[p.role]}>{de.roles[p.role]}</Badge>
                          </TD>
                        </TR>
                      ))}
                    </tbody>
                  </Table>
                </Card>
              )}
            </>
          )
        }
      </Query>
      <p className="max-w-prose text-sm text-muted">{t.next}</p>
    </div>
  );
}
