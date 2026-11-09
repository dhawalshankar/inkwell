import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getJSON, postJSON } from "./client";

// The background jobs (/admin/jobs).

export type JobRun = {
  startedAt: string;
  finishedAt: string | null;
  status: "running" | "ok" | "error";
  error: string | null;
  detail: string | null;
  // Who started it by hand; null for a scheduled run.
  triggeredBy: string | null;
};

export type Job = {
  name: string;
  // Seconds between runs; null for a nightly job.
  every: number | null;
  nightly: boolean;
  running: boolean;
  // Newest first.
  runs: JobRun[];
};

export type AdminJobs = { jobs: Job[] };

const jobsKey = ["admin", "jobs"] as const;

export function useAdminJobs() {
  return useQuery({
    queryKey: jobsKey,
    queryFn: ({ signal }) => getJSON<AdminJobs>("/api/admin/jobs", signal),
    // A run started here usually ends within seconds.
    refetchInterval: (query) => (query.state.data?.jobs.some((j) => j.running) ? 2000 : 30000),
  });
}

export function useRunJob() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => postJSON<AdminJobs>(`/api/admin/jobs/${encodeURIComponent(name)}/run`, {}),
    onSuccess: (data) => client.setQueryData(jobsKey, data),
  });
}
