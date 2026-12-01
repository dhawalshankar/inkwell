import { Download } from "lucide-react";
import { asKit, exportPath, useDeleteTeamAddress, useSaveTeamAddress, useTeamAddresses, type AddressKind, type TeamAddresses } from "../../api/managerData";
import { AddressForm } from "../../features/KitAddress";
import { de } from "../../i18n/de";
import { Button, Card, EmptyState, Query, Skeleton } from "../../ui";
import { useManagerContext } from "./context";
import { Panel } from "./scheduleParts";

const t = de.manager.shipping;

// Shipping is /manager/versand: the team's shipping address for prizes, its
// billing address for the season fee, and the download of everything stored
// about the account and the team.
export default function Shipping() {
  const { slug } = useManagerContext();
  const query = useTeamAddresses(slug);
  return (
    <div className="flex flex-col gap-6">
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(all) =>
          !all.enabled ? (
            <Card className="max-w-2xl">
              <EmptyState title={t.disabledTitle}>
                <p>{t.disabledHint}</p>
              </EmptyState>
            </Card>
          ) : (
            <>
              <p className="max-w-prose text-sm text-muted">{t.intro}</p>
              <div className="grid grid-cols-[minmax(0,1fr)] gap-6 xl:grid-cols-2 xl:items-start">
                <TeamAddress slug={slug} kind="shipping" all={all} />
                <TeamAddress slug={slug} kind="billing" all={all} />
              </div>
            </>
          )
        }
      </Query>
      <div className="max-w-2xl">
        <Panel title={t.exportTitle}>
          <div className="flex flex-col items-start gap-3">
            <p className="text-sm">{t.exportIntro}</p>
            <Button variant="secondary" asChild>
              <a href={exportPath(slug)} download>
                <Download />
                {t.exportDownload}
              </a>
            </Button>
            <p className="text-xs text-muted">{t.exportHint}</p>
          </div>
        </Panel>
      </div>
    </div>
  );
}

function TeamAddress({ slug, kind, all }: { slug: string; kind: AddressKind; all: TeamAddresses }) {
  const save = useSaveTeamAddress(slug, kind);
  const remove = useDeleteTeamAddress(slug, kind);
  const kit = asKit(all, kind);
  return <AddressForm key={`${slug}-${kit.updatedAt ?? "none"}`} kit={kit} save={save} remove={remove} t={{ ...t, ...t.kinds[kind], intro: t.intro }} />;
}
