import { useLinkToken } from "../api/auth";
import { useCasterBriefing } from "../api/caster";
import { ApiError } from "../api/client";
import { BriefingView } from "../features/CasterBriefing";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { EmptyState, Query, Skeleton } from "../ui";

const t = de.caster;

// Caster is /caster#<token>, the read-only briefing a streamer hands to the
// people commentating a match. The link is the key; it needs no account.
export default function Caster() {
  useTitle(t.title);
  const token = useLinkToken();
  const query = useCasterBriefing(token);
  if (token === "" || (query.error instanceof ApiError && query.error.status === 404 && query.data === undefined)) {
    return (
      <EmptyState title={t.invalidTitle} titleAs="h1">
        <p>{t.invalidHint}</p>
      </EmptyState>
    );
  }
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1">
        <h1 className="text-3xl">{t.title}</h1>
        <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      </div>
      <Query query={query} loading={<Skeleton className="h-96" />}>
        {(briefing) => <BriefingView briefing={briefing} />}
      </Query>
    </div>
  );
}
