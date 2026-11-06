import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useLocation } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminAccount, AuditEntry } from "../api/admin";
import type { Account } from "../api/auth";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

const kim: Account = { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] };

type Call = { method: string; url: string; body: unknown };

// fakeAdmin answers the auth and admin API from a little state and records every call.
function fakeAdmin({ me = kim as Account | null, mail = false } = {}) {
  const calls: Call[] = [];
  const accounts: AdminAccount[] = [
    { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"], state: "active", createdAt: "2026-11-01T10:00:00Z" },
    { id: 2, email: "alex@example.org", name: "Alex", roles: ["manager"], state: "active", createdAt: "2026-11-02T10:00:00Z" },
  ];
  const audit: AuditEntry[] = [
    { id: 3, at: "2026-11-06T09:00:00Z", actor: { id: 1, email: "kim@example.org", name: "Kim" }, action: "account.roles", target: "alex@example.org", detail: { from: ["judge"], to: ["manager"] } },
    { id: 2, at: "2026-11-05T09:00:00Z", actor: null, action: "account.invite", target: "kim@example.org", detail: { roles: ["admin"] } },
  ];
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  const error = (status: number, code: string, message: string) => json({ error: { code, message } }, status);
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      const m = url.match(/^\/api\/admin\/accounts\/(\d+)\/(\w+)$/);
      const acc = m ? accounts.find((a) => a.id === Number(m[1])) : undefined;
      if (method === "POST" && acc && m) {
        if (m[2] === "roles") acc.roles = body.roles;
        if (m[2] === "disabled") acc.state = body.disabled ? "disabled" : "active";
        if (m[2] === "reset") return json({ account: acc, link: "https://liga.example/passwort-reset#neu", mailed: mail });
        return json(acc);
      }
      switch (`${method} ${url.replace(/\?.*/, "")}`) {
        case "GET /api/auth/me":
          return json({ account: me });
        case "GET /api/admin/accounts":
          return json({ accounts, roles: ["admin", "manager", "judge", "streamer"], mail });
        case "POST /api/admin/accounts/invite": {
          if (!body.email.includes("@")) return error(400, "bad_request", "Bitte gib eine E-Mail-Adresse ein.");
          const added: AdminAccount = { id: 3, email: body.email, name: "", roles: body.roles, state: "invited", createdAt: "2026-11-06T10:00:00Z" };
          accounts.push(added);
          return json({ account: added, link: "https://liga.example/account-signup#tok", mailed: mail });
        }
        case "GET /api/admin/audit":
          return json({ entries: url.includes("before=") ? [] : audit, next: url.includes("before=") ? null : 2 });
      }
      return error(404, "not_found", "Gibt es nicht");
    }),
  );
  return calls;
}

function Where() {
  const { pathname, search } = useLocation();
  return <span data-testid="where">{pathname + search}</span>;
}

const render = (route: string) =>
  renderWithProviders(
    <>
      <App />
      <Where />
    </>,
    { route },
  );

test("/admin sends visitors to the login and keeps others out", async () => {
  fakeAdmin({ me: null });
  const { unmount } = render("/admin/konten");
  await vi.waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/login?next=%2Fadmin%2Fkonten"));
  unmount();

  const calls = fakeAdmin({ me: { ...kim, roles: ["judge"] } });
  render("/admin");
  expect(await screen.findByRole("heading", { name: /der Ligaleitung vorbehalten/ })).toBeInTheDocument();
  expect(calls.some((c) => c.url.startsWith("/api/admin/"))).toBe(false);
});

test("/admin opens the accounts, and /konto links there for admins", async () => {
  fakeAdmin();
  const { unmount } = render("/admin");
  await vi.waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/admin/konten"));
  expect(await screen.findByText("alex@example.org")).toBeInTheDocument();
  unmount();

  fakeAdmin();
  render("/konto");
  expect(await screen.findByRole("link", { name: "Zur Verwaltung" })).toHaveAttribute("href", "/admin");
});

test("inviting shows the link to pass on when no mail goes out", async () => {
  const calls = fakeAdmin();
  const user = userEvent.setup();
  render("/admin/konten");
  await user.click(await screen.findByRole("button", { name: "Einladen" }));
  const dialog = within(await screen.findByRole("dialog"));
  await user.type(dialog.getByLabelText("E-Mail-Adresse"), "neu@example.org");
  await user.click(dialog.getByLabelText("Judge"));
  await user.click(dialog.getByRole("button", { name: "Einladung erstellen" }));

  const linkDialog = within(await screen.findByRole("dialog", { name: "Link erstellt" }));
  expect(linkDialog.getByLabelText("Link")).toHaveValue("https://liga.example/account-signup#tok");
  expect(linkDialog.getByText(/Es wird keine Mail verschickt/)).toBeInTheDocument();
  expect(calls.find((c) => c.url === "/api/admin/accounts/invite")?.body).toEqual({ email: "neu@example.org", roles: ["judge"] });
  await user.click(linkDialog.getByRole("button", { name: "Fertig" }));
  expect(await screen.findByText("neu@example.org")).toBeInTheDocument();
  expect(screen.getByText("Eingeladen")).toBeInTheDocument();
});

test("roles are changed and an account is locked after a confirmation", async () => {
  const calls = fakeAdmin();
  const user = userEvent.setup();
  render("/admin/konten");

  await user.click(await screen.findByRole("button", { name: "Aktionen für Alex" }));
  await user.click(await screen.findByRole("menuitem", { name: "Rollen ändern" }));
  let dialog = within(await screen.findByRole("dialog", { name: "Rollen von Alex" }));
  expect(dialog.getByLabelText("Teammanager")).toBeChecked();
  await user.click(dialog.getByLabelText("Streamer"));
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.url === "/api/admin/accounts/2/roles")?.body).toEqual({ roles: ["manager", "streamer"] });

  await user.click(screen.getByRole("button", { name: "Aktionen für Alex" }));
  await user.click(await screen.findByRole("menuitem", { name: "Sperren" }));
  dialog = within(await screen.findByRole("dialog", { name: "Alex sperren?" }));
  await user.click(dialog.getByRole("button", { name: "Sperren" }));
  expect(await screen.findByText("Gesperrt")).toBeInTheDocument();
  expect(calls.find((c) => c.url === "/api/admin/accounts/2/disabled")?.body).toEqual({ disabled: true });

  // Your own account can't be locked, nor given a new link, from here.
  await user.click(screen.getByRole("button", { name: "Aktionen für Kim" }));
  const menu = within(await screen.findByRole("menu"));
  expect(menu.queryByRole("menuitem", { name: "Sperren" })).not.toBeInTheDocument();
  expect(menu.queryByRole("menuitem", { name: "Link zum Zurücksetzen" })).not.toBeInTheDocument();
});

test("a new reset link says whether it was mailed", async () => {
  fakeAdmin({ mail: true });
  const user = userEvent.setup();
  render("/admin/konten");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Alex" }));
  await user.click(await screen.findByRole("menuitem", { name: "Link zum Zurücksetzen" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Link erstellt" }));
  expect(dialog.getByText(/Eine Mail mit dem Link ist an alex@example.org unterwegs/)).toBeInTheDocument();
});

test("the activity log hides logins by default and pages back", async () => {
  const calls = fakeAdmin();
  const user = userEvent.setup();
  render("/admin/aktivitaet");
  expect(await screen.findByText("Judge → Teammanager")).toBeInTheDocument();
  expect(screen.getByText("Kommandozeile")).toBeInTheDocument();
  expect(screen.getByText("Rollen: Ligaleitung")).toBeInTheDocument();
  expect(calls.find((c) => c.url.startsWith("/api/admin/audit"))?.url).toBe("/api/admin/audit?logins=0");

  await user.click(screen.getByRole("button", { name: "Ältere laden" }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/audit?before=2&logins=0")).toBe(true));
  await vi.waitFor(() => expect(screen.queryByRole("button", { name: "Ältere laden" })).not.toBeInTheDocument());

  await user.click(screen.getByLabelText("Erfolgreiche Anmeldungen ausblenden"));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/audit")).toBe(true));
});
