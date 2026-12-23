import { ArrowLeft } from "lucide-react";
import { Link, useParams } from "react-router";
import { ApiError } from "../api/client";
import { useStreamerProfile, type StreamedMatch, type StreamerProfile as Profile } from "../api/streams";
import { ExternalLink } from "../features/ExternalLink";
import { StreamerLinks, StreamerPhoto } from "../features/Streamers";
import { de } from "../i18n/de";
import { formatShortDay } from "../lib/format";
import { useTitle } from "../lib/useTitle";
import { EmptyState, ErrorState, Skeleton, StatTile, Table, TD, TH, TR } from "../ui";

const t = de.streams;

function BackLink() {
  return (
    <Link to="/streamer-team" className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft className="size-4" /> {t.team.back}
    </Link>
  );
}

export default function StreamerProfile() {
  const { slug } = useParams();
  const query = useStreamerProfile(slug);
  const missing = query.error instanceof ApiError && query.error.status === 404;
  const d = query.data;
  useTitle(missing ? t.team.notFound : d?.name);
  if (missing) {
    return (
      <>
        <BackLink />
        <EmptyState titleAs="h1" title={t.team.notFound} />
      </>
    );
  }
  if (d) return <ProfileView profile={d} />;
  if (query.isError && !query.isFetching) return <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />;
  return <Skeleton className="h-96" />;
}

function MatchRow({ m }: { m: StreamedMatch }) {
  const where = [m.division !== null ? de.levels(m.dach2027).name(m.division) : null, m.spieltag !== null ? t.matchday(m.spieltag) : null].filter(Boolean).join(" · ");
  return (
    <TR>
      <TD align="left">{m.date ? formatShortDay(m.date) : t.noDate}</TD>
      <TD align="left" wrap>
        <Link to={`/match/${m.matchId}`}>{`${m.teamA} – ${m.teamB}`}</Link>
      </TD>
      <TD align="left" className="max-sm:hidden">
        {where}
      </TD>
      <TD align="left" className="max-sm:hidden">
        {m.channel ? t.channels[m.channel] : ""}
      </TD>
      <TD align="left">{m.vodUrl && <ExternalLink href={m.vodUrl} label={t.list.vod} />}</TD>
    </TR>
  );
}

function ProfileView({ profile: p }: { profile: Profile }) {
  return (
    <div className="flex flex-col gap-8">
      <div>
        <BackLink />
        <section className="frame hero-glow flex flex-col gap-6 bg-surface px-5 py-6 sm:flex-row sm:items-center sm:px-8">
          <StreamerPhoto slug={p.slug} name={p.name} photoUrl={p.photoUrl} size="lg" />
          <div className="flex min-w-0 flex-col gap-3">
            <p className="label-caps text-accent">{t.team.title}</p>
            <h1 className="text-4xl break-words">{p.name}</h1>
            {p.bio && <p className="max-w-prose break-words whitespace-pre-line">{p.bio}</p>}
            <StreamerLinks streamer={p} />
          </div>
        </section>
      </div>
      <dl className="grid grid-cols-2 gap-3 sm:max-w-md">
        <StatTile label={t.team.streamsTile} value={p.stats.streams} />
        <StatTile label={t.team.ltdTile} value={p.stats.ltdStreams} />
      </dl>
      <section aria-labelledby="streamed" className="flex flex-col gap-3">
        <h2 id="streamed" className="text-2xl">
          {t.team.matches}
        </h2>
        {p.stats.matches.length === 0 ? (
          <p className="text-muted">{t.team.noMatches}</p>
        ) : (
          <div className="frame bg-surface p-2">
            <Table>
              <thead>
                <tr>
                  <TH align="left">{t.cols.date}</TH>
                  <TH align="left">{t.cols.match}</TH>
                  <TH align="left" className="max-sm:hidden">
                    {t.cols.where}
                  </TH>
                  <TH align="left" className="max-sm:hidden">
                    {t.cols.channel}
                  </TH>
                  <TH align="left">
                    <span className="sr-only">{t.cols.vod}</span>
                  </TH>
                </tr>
              </thead>
              <tbody>
                {p.stats.matches.map((m) => (
                  <MatchRow key={m.matchId} m={m} />
                ))}
              </tbody>
            </Table>
          </div>
        )}
      </section>
    </div>
  );
}
