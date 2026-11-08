import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { ContactMessage } from "../api/adminAnalytics";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

function fakeInbox() {
  const calls: Call[] = [];
  const messages: ContactMessage[] = [
    {
      id: 2,
      createdAt: "2026-11-07T18:30:00Z",
      topic: "team",
      name: "Kim Mai",
      email: "kim@example.org",
      team: "Soot Crows",
      message: "Hallo,\n\n  wir wollen mitmachen. <b>fett</b> **nicht fett**",
      handledAt: null,
      handledBy: null,
    },
    {
      id: 1,
      createdAt: "2026-11-01T09:00:00Z",
      topic: "press",
      name: "Lou",
      email: "lou@example.org",
      team: null,
      message: "Eine Frage zur Presse.",
      handledAt: "2026-11-02T10:00:00Z",
      handledBy: "Admin",
    },
  ];
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      if (url === "/api/auth/me") return json({ account: { id: 1, email: "admin@example.org", name: "Admin", roles: ["admin"] } });
      const unread = messages.filter((m) => !m.handledAt).length;
      if (method === "GET" && url.startsWith("/api/admin/inbox")) {
        const status = new URL(url, "http://x").searchParams.get("status");
        const list = messages.filter((m) => (status === "alle" ? true : status === "erledigt" ? m.handledAt : !m.handledAt));
        return json({ messages: list, unread });
      }
      const m = url.match(/^\/api\/admin\/inbox\/(\d+)\/(handled|delete)$/);
      if (method === "POST" && m) {
        const msg = messages.find((x) => x.id === Number(m[1]))!;
        if (m[2] === "delete") messages.splice(messages.indexOf(msg), 1);
        else Object.assign(msg, { handledAt: body.handled ? "2026-11-08T12:00:00Z" : null, handledBy: body.handled ? "Admin" : null });
        return new Response(null, { status: 204 });
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

test("/admin/postfach lists the open messages as plain text and marks them handled", async () => {
  const calls = fakeInbox();
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/admin/postfach" });
  const item = (await screen.findByText("Kim Mai")).closest("li")!;
  expect(screen.getByText("1 offene Nachricht")).toBeInTheDocument();
  expect(screen.queryByText("Lou")).not.toBeInTheDocument();
  expect(within(item).getByText("Team anmelden")).toBeInTheDocument();
  expect(within(item).getByRole("link", { name: "kim@example.org" })).toHaveAttribute("href", "mailto:kim@example.org");
  expect(within(item).getByText("Team: Soot Crows")).toBeInTheDocument();
  const text = within(item).getByText(/wir wollen mitmachen/);
  expect(text.textContent).toBe("Hallo,\n\n  wir wollen mitmachen. <b>fett</b> **nicht fett**");
  expect(text.querySelector("b, strong")).toBeNull();

  await user.click(within(item).getByRole("button", { name: "Als erledigt markieren" }));
  expect(await screen.findByText("Nichts offen. Alle Nachrichten sind erledigt.")).toBeInTheDocument();
  expect(calls.find((c) => c.method === "POST")).toMatchObject({ url: "/api/admin/inbox/2/handled", body: { handled: true } });
});

test("handled messages can be reopened and deleted after a confirmation", async () => {
  const calls = fakeInbox();
  const user = userEvent.setup();
  renderWithProviders(<App />, { route: "/admin/postfach?status=erledigt" });
  const item = (await screen.findByText("Lou")).closest("li")!;
  expect(within(item).getByText(/Erledigt am 02\.11\.2026, 11:00 von Admin/)).toBeInTheDocument();

  await user.click(screen.getByLabelText("Anzeigen"));
  await user.click(await screen.findByRole("option", { name: "Alle" }));
  expect(await screen.findByText("Kim Mai")).toBeInTheDocument();

  await user.click(within(screen.getByText("Lou").closest("li")!).getByRole("button", { name: "Nachricht von Lou löschen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Nachricht von Lou löschen?" }));
  await user.click(dialog.getByRole("button", { name: "Löschen" }));
  await vi.waitFor(() => expect(screen.queryByText("Lou")).not.toBeInTheDocument());
  expect(calls.some((c) => c.method === "POST" && c.url === "/api/admin/inbox/1/delete")).toBe(true);

  await user.click(within(screen.getByText("Kim Mai").closest("li")!).getByRole("button", { name: "Als erledigt markieren" }));
  await user.click(await screen.findByRole("button", { name: "Wieder öffnen" }));
  expect(calls.filter((c) => c.url === "/api/admin/inbox/2/handled").map((c) => c.body)).toEqual([{ handled: true }, { handled: false }]);
});

test("the activity log names inbox actions", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return Response.json({ account: { id: 1, email: "a@example.org", name: "Admin", roles: ["admin"] } });
      if (url.startsWith("/api/admin/audit"))
        return Response.json({
          entries: [{ id: 1, at: "2026-11-08T10:00:00Z", actor: { id: 1, email: "a@example.org", name: "Admin" }, action: "inbox.handled", target: "Nachricht 2", detail: { topic: "team" } }],
          next: null,
        });
      return Response.json({ error: { code: "not_found", message: "Gibt es nicht" } }, { status: 404 });
    }),
  );
  renderWithProviders(<App />, { route: "/admin/aktivitaet" });
  expect(await screen.findByText("hat eine Nachricht erledigt")).toBeInTheDocument();
  expect(screen.getByText("Thema: team")).toBeInTheDocument();
});
