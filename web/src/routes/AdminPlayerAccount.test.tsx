import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminPlayer } from "../api/admin";
import type { PlayerAccount } from "../api/adminPlayerAccount";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

const mira: AdminPlayer = {
  id: 1,
  slug: "mira-tinte",
  name: "Mira Tinte",
  nickname: null,
  discord: null,
  photo: null,
  photoConsent: false,
  imported: false,
  aliases: [],
  erased: false,
  seasons: 0,
  games: 0,
  decks: 0,
  roster: null,
  seasonGames: 0,
  seasonPlayed: 0,
};

const linked: PlayerAccount = {
  accountId: 7,
  email: "mira@example.org",
  name: "Mira",
  disabled: false,
  reason: "auf Discord bestätigt",
  verifiedAt: "2026-12-01T10:00:00Z",
  verifiedBy: "Kim",
};

function fakeLink(start: PlayerAccount | null) {
  const calls: Call[] = [];
  let account = start;
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = typeof init?.body === "string" ? JSON.parse(init.body) : undefined;
      calls.push({ method, url, body });
      switch (`${method} ${url}`) {
        case "GET /api/auth/me":
          return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
        case "GET /api/admin/players/1/account":
          return json({ account });
        case "POST /api/admin/players/1/account":
          if (body.email === "vergeben@example.org") {
            return json({ error: { code: "conflict", message: "Die Person oder das Konto ist schon mit jemand anderem verknüpft.", field: "email" } }, 409);
          }
          account = { ...linked, email: body.email, reason: body.reason };
          return json({ account });
        case "POST /api/admin/players/1/account/revoke":
          account = null;
          return json({ account });
      }
      if (method === "GET" && url.startsWith("/api/admin/players")) {
        const season = { id: 3, name: "Saison 3", current: true };
        return json({ season, seasonImported: false, seasons: [season], teams: [], players: [mira], minRoster: 5, maxRoster: 8 });
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

async function openDialog(user: ReturnType<typeof userEvent.setup>) {
  renderWithProviders(<App />, { route: "/admin/spieler" });
  await user.click(await screen.findByRole("button", { name: "Aktionen für Mira Tinte" }));
  await user.click(await screen.findByRole("menuitem", { name: "Eigenes Konto …" }));
  return within(await screen.findByRole("dialog", { name: "Eigenes Konto von Mira Tinte" }));
}

test("an admin verifies a player's account with a reason, and a conflict shows at the email", async () => {
  const calls = fakeLink(null);
  const user = userEvent.setup();
  const dialog = await openDialog(user);
  expect(await dialog.findByText("Noch kein Konto bestätigt.")).toBeInTheDocument();
  await user.type(dialog.getByLabelText("E-Mail-Adresse des Kontos"), "vergeben@example.org");
  await user.type(dialog.getByLabelText("Wie wurde das bestätigt?"), "persönlich");
  await user.click(dialog.getByRole("button", { name: "Konto bestätigen" }));
  const email = dialog.getByLabelText("E-Mail-Adresse des Kontos");
  await vi.waitFor(() => expect(email).toHaveAttribute("aria-invalid", "true"));
  expect(email).toHaveAccessibleDescription(/schon mit jemand anderem verknüpft/);

  await user.clear(email);
  await user.type(email, "mira@example.org");
  await user.click(dialog.getByRole("button", { name: "Konto bestätigen" }));
  expect(await screen.findByText("Konto von Mira Tinte bestätigt")).toBeInTheDocument();
  expect(calls.filter((c) => c.method === "POST").at(-1)?.body).toEqual({ email: "mira@example.org", reason: "persönlich" });
});

test("a verified link shows how it was verified and is revoked with a reason", async () => {
  const calls = fakeLink(linked);
  const user = userEvent.setup();
  const dialog = await openDialog(user);
  expect(await dialog.findByText("auf Discord bestätigt")).toBeInTheDocument();
  expect(dialog.getByText("mira@example.org")).toBeInTheDocument();
  expect(dialog.getByText(/Bestätigt am 01\.12\.2026.*von Kim/)).toBeInTheDocument();
  await user.type(dialog.getByLabelText("Warum wird die Verknüpfung gelöst?"), "Konto verkauft");
  await user.click(dialog.getByRole("button", { name: "Verknüpfung lösen" }));
  expect(await screen.findByText("Verknüpfung für Mira Tinte gelöst")).toBeInTheDocument();
  expect(calls.find((c) => c.url.endsWith("/revoke"))?.body).toEqual({ accountId: 7, reason: "Konto verkauft" });
});
