import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { Job } from "../api/adminJobs";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string };

function fakeJobs() {
  const calls: Call[] = [];
  const jobs: Job[] = [
    {
      name: "backup",
      every: null,
      nightly: true,
      running: false,
      runs: [
        { startedAt: "2026-11-08T02:00:00Z", finishedAt: "2026-11-08T02:00:03Z", status: "error", error: "Kein Platz mehr", detail: null, triggeredBy: null },
        { startedAt: "2026-11-07T02:00:00Z", finishedAt: "2026-11-07T02:00:02Z", status: "ok", error: null, detail: "inkwell-20261107T020000Z.db geschrieben, alte entfernt: 0", triggeredBy: "Kim" },
      ],
    },
    { name: "schedule", every: 300, nightly: false, running: false, runs: [] },
  ];
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({ method, url });
      if (url === "/api/auth/me") return json({ account: { id: 1, email: "admin@example.org", name: "Kim", roles: ["admin"] } });
      if (method === "GET" && url === "/api/admin/jobs") return json({ jobs });
      const m = url.match(/^\/api\/admin\/jobs\/([a-z-]+)\/run$/);
      if (method === "POST" && m) {
        const job = jobs.find((j) => j.name === m[1])!;
        if (job.running) return json({ error: { code: "conflict", message: "Der Job läuft gerade schon." } }, 409);
        job.running = true;
        job.runs.unshift({ startedAt: "2026-11-08T12:00:00Z", finishedAt: null, status: "running", error: null, detail: null, triggeredBy: "Kim" });
        return json({ jobs });
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

test("/admin/jobs shows each job's schedule and last run, and runs one by hand", async () => {
  const calls = fakeJobs();
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/admin/jobs" });
  expect(await screen.findByRole("heading", { level: 1, name: "Jobs" })).toBeInTheDocument();

  const backup = within((await screen.findByRole("heading", { name: "Datensicherung" })).closest("li")!);
  expect(backup.getByText("Jede Nacht um 3 Uhr")).toBeInTheDocument();
  expect(backup.getByText("Fehlgeschlagen")).toBeInTheDocument();
  expect(backup.getByText("Kein Platz mehr")).toBeInTheDocument();
  expect(backup.getByText("08.11.2026, 03:00")).toBeInTheDocument();
  expect(backup.getByText("Letzte Läufe")).toBeInTheDocument();
  expect(backup.getByText("von Hand gestartet von Kim")).toBeInTheDocument();

  const schedule = within(screen.getByRole("heading", { name: "Verbindliche Termine" }).closest("li")!);
  expect(schedule.getByText("Alle 5 Minuten")).toBeInTheDocument();
  expect(schedule.getByText("Noch nicht gelaufen")).toBeInTheDocument();

  await user.click(backup.getByRole("button", { name: "Datensicherung jetzt ausführen" }));
  expect(await screen.findByText("Datensicherung läuft")).toBeInTheDocument();
  expect(calls).toContainEqual({ method: "POST", url: "/api/admin/jobs/backup/run" });
  expect(backup.getByText("Läuft")).toBeInTheDocument();
  expect(backup.getByRole("button", { name: "Datensicherung jetzt ausführen" })).toBeDisabled();
});

test("the jobs section is in the admin's System group", async () => {
  fakeJobs();
  renderWithProviders(<App />, { route: "/admin/jobs" });
  const nav = within(await screen.findByRole("navigation", { name: "Verwaltung" }));
  expect(nav.getByRole("link", { name: "Jobs" })).toHaveAttribute("aria-current", "page");
});
