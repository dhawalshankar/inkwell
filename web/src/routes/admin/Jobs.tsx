import { Play } from "lucide-react";
import { useAdminJobs, useRunJob, type Job, type JobRun } from "../../api/adminJobs";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Badge, Button, Card, EmptyState, FormError, Query, Skeleton, useToast, type BadgeTone } from "../../ui";

const t = de.admin.jobs;

const statusTone: Record<JobRun["status"], BadgeTone> = { running: "accent", ok: "success", error: "danger" };

const jobName = (name: string) => t.names[name] ?? name;

// Jobs is /admin/jobs: each background job's schedule and latest runs, and
// a button to run one now.
export default function Jobs() {
  const query = useAdminJobs();
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          data.jobs.length === 0 ? (
            <EmptyState title={t.empty} />
          ) : (
            <Card className="overflow-hidden">
              <ul className="divide-y divide-border">
                {data.jobs.map((job) => (
                  <JobItem key={job.name} job={job} />
                ))}
              </ul>
            </Card>
          )
        }
      </Query>
    </div>
  );
}

function RunLine({ run }: { run: JobRun }) {
  return (
    <>
      <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <Badge tone={statusTone[run.status]}>{t.status[run.status]}</Badge>
        <time dateTime={run.startedAt} className="text-muted tabular-nums">
          {formatDateTime(run.startedAt)}
        </time>
        {run.triggeredBy !== null && <span className="text-muted">{t.byHand(run.triggeredBy)}</span>}
      </span>
      {run.error && <span className="break-words text-danger">{run.error}</span>}
      {!run.error && run.detail && <span className="break-words text-muted">{run.detail}</span>}
    </>
  );
}

function JobItem({ job }: { job: Job }) {
  const run = useRunJob();
  const toast = useToast();
  const name = jobName(job.name);
  const last = job.runs[0];
  const start = () => run.mutate(job.name, { onSuccess: () => toast({ title: t.started(name), tone: "success" }) });
  return (
    <li className="flex flex-col gap-2 px-4 py-3">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between sm:gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          <h2 className="font-medium">{name}</h2>
          <p className="max-w-prose text-sm text-muted">{t.descriptions[job.name]}</p>
          <p className="text-xs text-muted">{job.nightly || job.every === null ? t.nightly : t.every(job.every)}</p>
        </div>
        <Button
          variant="secondary"
          size="sm"
          className="self-start"
          aria-label={t.runNowFor(name)}
          onClick={start}
          disabled={job.running || run.isPending}
        >
          <Play />
          {t.runNow}
        </Button>
      </div>
      <div className="flex flex-col gap-1 text-sm">
        {last ? <RunLine run={last} /> : <span className="text-muted">{t.neverRan}</span>}
      </div>
      <FormError>{run.error?.message}</FormError>
      {job.runs.length > 1 && (
        <details className="text-sm">
          <summary className="cursor-pointer text-link">{t.history}</summary>
          <ul className="mt-2 flex flex-col gap-2">
            {job.runs.slice(1).map((r) => (
              <li key={r.startedAt} className="flex flex-col gap-1">
                <RunLine run={r} />
              </li>
            ))}
          </ul>
        </details>
      )}
    </li>
  );
}
