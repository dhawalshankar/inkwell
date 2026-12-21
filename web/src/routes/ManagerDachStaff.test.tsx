import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import type { DachStaff as Staff } from "../api/managerDachStaff";
import { renderWithProviders } from "../test/render";
import { DachStaff } from "./manager/DachStaff";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const base = "/api/manager/team/crows/dach-staff";
const season = { id: 4, name: "Saison 4" };

function fake(initial: Staff, post?: (url: string, body: unknown) => Response) {
  const calls: Call[] = [];
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      if (method === "GET" && url === base) return json(initial);
      if (method === "POST" && post) return post(url, body);
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return { calls, json };
}

test("a manager designates staff by account email without showing it", async () => {
  const { calls } = fake({ season, staff: [], canEdit: true }, () =>
    new Response(JSON.stringify({ season, canEdit: true, staff: [{ accountId: 50, role: "deputy", name: "Coach Eins", designatedAt: "2027-02-01T12:00:00Z" }] }), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );
  const user = userEvent.setup();
  renderWithProviders(<DachStaff slug="crows" />);
  expect(await screen.findByText("Noch niemand benannt.")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Person benennen" }));
  const dialog = await screen.findByRole("dialog");
  await user.type(within(dialog).getByLabelText(/E-Mail-Adresse des Kontos/), "coach@example.org");
  await user.type(within(dialog).getByLabelText(/^Anzeigename/), "Coach Eins");
  await user.click(within(dialog).getByRole("combobox", { name: "Rolle" }));
  await user.click(await screen.findByRole("option", { name: "Stellvertretung (nur Beobachten)" }));
  await user.click(within(dialog).getByRole("button", { name: "Benennen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")).toEqual({
    method: "POST",
    url: base,
    body: { email: "coach@example.org", name: "Coach Eins", role: "deputy" },
  });
  expect(await screen.findByRole("cell", { name: "Coach Eins" })).toBeInTheDocument();
  expect(screen.queryByText(/coach@example\.org/)).not.toBeInTheDocument();
});

test("a refused address is shown at the email field", async () => {
  fake({ season, staff: [], canEdit: true }, () =>
    new Response(JSON.stringify({ error: { code: "conflict", message: "Diese Person gehört in dieser Saison zu einem anderen Team.", field: "email" } }), {
      status: 409,
      headers: { "Content-Type": "application/json" },
    }),
  );
  const user = userEvent.setup();
  renderWithProviders(<DachStaff slug="crows" />);
  await user.click(await screen.findByRole("button", { name: "Person benennen" }));
  const dialog = await screen.findByRole("dialog");
  await user.type(within(dialog).getByLabelText(/E-Mail-Adresse des Kontos/), "r@example.org");
  await user.type(within(dialog).getByLabelText(/^Anzeigename/), "Rival");
  await user.click(within(dialog).getByRole("button", { name: "Benennen" }));
  expect(await within(dialog).findByText("Diese Person gehört in dieser Saison zu einem anderen Team.")).toBeInTheDocument();
});

test("revoking asks first and a read-only viewer can't change anything", async () => {
  const coach = { accountId: 50, role: "staff" as const, name: "Coach", designatedAt: "2027-02-01T12:00:00Z" };
  const { calls } = fake({ season, staff: [coach], canEdit: true }, () =>
    new Response(JSON.stringify({ season, canEdit: true, staff: [] }), { status: 200, headers: { "Content-Type": "application/json" } }),
  );
  const user = userEvent.setup();
  renderWithProviders(<DachStaff slug="crows" />);
  await user.click(await screen.findByRole("button", { name: "Aktionen für Coach" }));
  await user.click(await screen.findByRole("menuitem", { name: "Benennung aufheben" }));
  const dialog = await screen.findByRole("dialog");
  await user.click(within(dialog).getByRole("button", { name: "Benennung aufheben" }));
  await vi.waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
  expect(calls.find((c) => c.method === "POST")?.url).toBe(`${base}/50/revoke`);
  expect(await screen.findByText("Noch niemand benannt.")).toBeInTheDocument();
});

test("without the right to designate the list is read-only", async () => {
  fake({ season, staff: [{ accountId: 50, role: "staff", name: "Coach", designatedAt: "2027-02-01T12:00:00Z" }], canEdit: false });
  renderWithProviders(<DachStaff slug="crows" />);
  expect(await screen.findByText("Coach")).toBeInTheDocument();
  expect(screen.getByText("Benennen können nur die Manager des Teams und die Ligaleitung.")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Person benennen" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Aktionen für Coach" })).not.toBeInTheDocument();
});
