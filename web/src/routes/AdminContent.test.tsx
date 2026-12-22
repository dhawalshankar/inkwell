import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import App from "../App";
import type { AdminNewsPost, AdminPage } from "../api/adminContent";
import { renderWithProviders } from "../test/render";
import { berlinLocal } from "./admin/NewsAdmin";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: any };

const seasons = [
  { id: 3, name: "Saison 3", current: true },
  { id: 2, name: "Saison 2", current: false },
];

function fakeContent() {
  const calls: Call[] = [];
  const pages: AdminPage[] = [
    { slug: "regelwerk", title: "Regelwerk", body: "## Regeln\n\nSpielt fair.", bodyLength: 21, updatedAt: "2026-11-01T10:00:00Z", updatedBy: "Kim", hasDraft: false },
    { slug: "partner", title: "Partner", body: "", bodyLength: 0, updatedAt: null, updatedBy: null, hasDraft: false },
    { slug: "impressum", title: "Impressum", body: "", bodyLength: 0, updatedAt: null, updatedBy: null, hasDraft: true },
  ];
  const posts: AdminNewsPost[] = [
    { id: 1, slug: "saisonstart", title: "Saisonstart", body: "Es geht los.", season: 3, publishedAt: "2026-09-01T08:00:00Z", state: "published", pinned: true, createdAt: "2026-08-30T08:00:00Z", updatedAt: null, imported: false },
    { id: 2, slug: "bald", title: "Bald mehr", body: "Plan", season: null, publishedAt: "2099-07-01T16:30:00Z", state: "scheduled", pinned: false, createdAt: "2026-08-31T08:00:00Z", updatedAt: null, imported: false },
    { id: 3, slug: "idee", title: "Idee", body: "", season: null, publishedAt: null, state: "draft", pinned: false, createdAt: "2026-09-02T08:00:00Z", updatedAt: null, imported: false },
  ];
  const json = (body: unknown, status = 200) => Response.json(body, { status });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      if (url === "/api/admin/pages/impressum/draft") return json({ body: "## Angaben\n\n[[Name]]" });
      const page = url.match(/^\/api\/admin\/pages\/([\w-]+)$/);
      if (page) {
        const p = pages.find((x) => x.slug === page[1])!;
        if (method === "POST") Object.assign(p, body, { bodyLength: body.body.length, updatedAt: "2026-11-08T09:00:00Z", updatedBy: "Kim" });
        return json(p);
      }
      const post = url.match(/^\/api\/admin\/news\/(\d+)(\/delete)?$/);
      if (post && method === "POST") {
        const p = posts.find((x) => x.id === Number(post[1]))!;
        if (post[2]) {
          posts.splice(posts.indexOf(p), 1);
          return new Response(null, { status: 204 });
        }
        Object.assign(p, body);
        return json(p);
      }
      switch (`${method} ${url}`) {
        case "GET /api/auth/me":
          return json({ account: { id: 1, email: "kim@example.org", name: "Kim", roles: ["admin"] } });
        case "GET /api/admin/pages":
          return json({ pages: pages.map(({ body: _, ...row }) => row) });
        case "GET /api/admin/news":
          return json({ posts, seasons });
        case "POST /api/admin/news": {
          const created: AdminNewsPost = { id: 9, ...body, state: body.publishedAt ? "published" : "draft", createdAt: "", updatedAt: null, imported: false };
          posts.push(created);
          return json(created);
        }
      }
      return json({ error: { code: "not_found", message: "Gibt es nicht" } }, 404);
    }),
  );
  return calls;
}

const render = (route: string) => renderWithProviders(<App />, { route });

test("berlinLocal writes a moment as German local time", () => {
  expect(berlinLocal("2099-07-01T16:30:00Z")).toBe("2099-07-01T18:30");
  expect(berlinLocal("2026-11-10T17:00:00Z")).toBe("2026-11-10T18:00");
  expect(berlinLocal(null)).toBe("");
});

test("/admin/seiten lists the pages and saves an edited body after a preview", async () => {
  const calls = fakeContent();
  const user = userEvent.setup();
  render("/admin/seiten");
  const row = (await screen.findByRole("link", { name: "/regelwerk" }, { timeout: 4000 })).closest("tr")!;
  expect(within(row).getAllByText("01.11.2026, 11:00 von Kim").length).toBeGreaterThan(0);
  expect(within(row).getByRole("link", { name: "/regelwerk" })).toHaveAttribute("href", "/regelwerk");
  expect(within(screen.getByRole("link", { name: "/partner" }).closest("tr")!).getAllByText("Noch nie geändert").length).toBeGreaterThan(0);

  await user.click(screen.getByRole("button", { name: "Aktionen für Regelwerk" }));
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Regelwerk bearbeiten" }));
  const text = await dialog.findByLabelText("Text");
  expect(text).toHaveValue("## Regeln\n\nSpielt fair.");
  expect(dialog.getByText(/Unterstützt: Überschriften/)).toBeInTheDocument();

  await user.clear(text);
  await user.type(text, "Neu: **fett**");
  await user.click(dialog.getByRole("tab", { name: "Vorschau" }));
  expect(await dialog.findByText("fett")).toHaveProperty("tagName", "STRONG");

  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.method === "POST")).toMatchObject({
    url: "/api/admin/pages/regelwerk",
    body: { title: "Regelwerk", body: "Neu: **fett**" },
  });
});

test("an edited page asks before the dialog is closed", async () => {
  fakeContent();
  const user = userEvent.setup();
  render("/admin/seiten");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Partner" }));
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Partner bearbeiten" }));
  await user.type(await dialog.findByLabelText("Text"), "Hallo");
  await user.keyboard("{Escape}");
  expect(await screen.findByText("Deine Änderungen sind noch nicht gespeichert.")).toBeInTheDocument();
  expect(screen.getByRole("dialog", { name: "Partner bearbeiten" })).toBeInTheDocument();
});

test("/admin/news lists all states and filters by one", async () => {
  fakeContent();
  const user = userEvent.setup();
  render("/admin/news");
  const row = (await screen.findByText("Bald mehr")).closest("tr")!;
  expect(within(row).getByText("Geplant")).toBeInTheDocument();
  expect(within(screen.getByText("Idee").closest("tr")!).getByText("Entwurf")).toBeInTheDocument();
  expect(within(screen.getByText("Saisonstart").closest("tr")!).getByText("Angeheftet")).toBeInTheDocument();

  await user.click(screen.getByLabelText("Status"));
  await user.click(await screen.findByRole("option", { name: "Entwurf" }));
  expect(screen.queryByText("Saisonstart")).not.toBeInTheDocument();
  expect(screen.getByText("Idee")).toBeInTheDocument();
});

test("a new post gets its slug from the title and is saved as a draft", async () => {
  const calls = fakeContent();
  const user = userEvent.setup();
  render("/admin/news");
  await user.click(await screen.findByRole("button", { name: "Neuer Beitrag" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Neuer Beitrag" }));
  await user.type(dialog.getByLabelText("Titel"), "Größe Neuigkeit!");
  expect(dialog.getByLabelText("Adresse")).toHaveValue("groesse-neuigkeit");
  await user.type(dialog.getByLabelText("Text"), "Hallo *Liga*");
  await user.click(dialog.getByRole("tab", { name: "Vorschau" }));
  expect((await dialog.findByText("Liga")).tagName).toBe("EM");
  await user.click(dialog.getByRole("button", { name: "Anlegen" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.method === "POST")?.body).toEqual({
    title: "Größe Neuigkeit!",
    slug: "groesse-neuigkeit",
    body: "Hallo *Liga*",
    season: null,
    publishedAt: null,
    pinned: false,
  });
});

test("a scheduled post keeps its German time; publishing now sends the current time", async () => {
  const calls = fakeContent();
  const user = userEvent.setup();
  render("/admin/news");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Bald mehr" }));
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  let dialog = within(await screen.findByRole("dialog", { name: "Beitrag bearbeiten" }));
  expect(dialog.getByLabelText("Datum und Uhrzeit")).toHaveValue("2099-07-01T18:30");
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(calls.find((c) => c.url === "/api/admin/news/2")?.body).toMatchObject({ publishedAt: "2099-07-01T18:30", slug: "bald" });

  await user.click(screen.getByRole("button", { name: "Aktionen für Idee" }));
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  dialog = within(await screen.findByRole("dialog", { name: "Beitrag bearbeiten" }));
  await user.click(dialog.getByLabelText("Veröffentlichung"));
  await user.click(await screen.findByRole("option", { name: "Jetzt veröffentlichen" }));
  const before = Date.now();
  await user.click(dialog.getByRole("button", { name: "Speichern" }));
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  const sent = calls.find((c) => c.url === "/api/admin/news/3")?.body.publishedAt;
  expect(Date.parse(sent)).toBeGreaterThanOrEqual(before - 1000);
});

test("deleting a post asks first", async () => {
  const calls = fakeContent();
  const user = userEvent.setup();
  render("/admin/news");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Idee" }));
  await user.click(await screen.findByRole("menuitem", { name: "Löschen" }));
  await user.click(within(await screen.findByRole("dialog", { name: "„Idee“ löschen?" })).getByRole("button", { name: "Löschen" }));
  await vi.waitFor(() => expect(calls.some((c) => c.url === "/api/admin/news/3/delete")).toBe(true));
});

test("/news/:slug shows the post, and a missing one says so", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) =>
      url === "/api/public/news/saisonstart"
        ? Response.json({ id: 1, slug: "saisonstart", title: "Saisonstart", body: "Es geht **los**.", season: 3, seasonName: "Saison 3", publishedAt: "2026-09-01T08:00:00Z", pinned: false })
        : Response.json({ error: { code: "not_found", message: "Unbekannter Beitrag" } }, { status: 404 }),
    ),
  );
  const first = render("/news/saisonstart");
  expect(await screen.findByRole("heading", { level: 1, name: "Saisonstart" })).toBeInTheDocument();
  expect(screen.getByText("Es geht", { exact: false })).toBeInTheDocument();
  expect(screen.getByText("los").tagName).toBe("STRONG");
  expect(screen.getByText("Veröffentlicht am 1. September 2026")).toBeInTheDocument();
  expect(screen.getByText("Saison: Saison 3")).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Alle News" })).toHaveAttribute("href", "/news");
  expect(document.title).toBe("Saisonstart · Inkwell");
  first.unmount();

  render("/news/weg");
  expect(await screen.findByRole("heading", { level: 1, name: "Diesen Beitrag gibt es nicht (mehr)." })).toBeInTheDocument();
});

test("an empty imprint offers a draft, which only fills the editor", async () => {
  const calls = fakeContent();
  const user = userEvent.setup();
  render("/admin/seiten");
  await user.click(await screen.findByRole("button", { name: "Aktionen für Impressum" }));
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  const dialog = within(await screen.findByRole("dialog"));
  await user.click(await dialog.findByRole("button", { name: "Vorlage einfügen" }));
  expect(await dialog.findByDisplayValue(/\[\[Name\]\]/)).toBeInTheDocument();
  expect(dialog.queryByRole("button", { name: "Vorlage einfügen" })).not.toBeInTheDocument();
  expect(calls.filter((c) => c.method === "POST")).toEqual([]);
});
