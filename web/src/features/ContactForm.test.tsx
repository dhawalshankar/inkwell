import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import ContentPage from "../routes/ContentPage";
import { renderWithProviders } from "../test/render";

afterEach(() => vi.unstubAllGlobals());

type Call = { method: string; url: string; body: unknown };

function fakeContact(answer: (body: Record<string, unknown>) => Response) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(init.body as string) : undefined;
      calls.push({ method, url, body });
      if (url === "/api/public/page/mitmachen") return Response.json({ slug: "mitmachen", title: "Mitmachen", body: "So geht's.", updatedAt: null });
      if (method === "POST" && url === "/api/public/contact") return answer(body);
      return Response.json({ error: { code: "not_found", message: "Gibt es nicht" } }, { status: 404 });
    }),
  );
  return calls;
}

test("/mitmachen sends the contact form and thanks", async () => {
  const calls = fakeContact(() => Response.json({ ok: true }));
  const user = userEvent.setup();
  renderWithProviders(<ContentPage slug="mitmachen" />, { route: "/mitmachen" });
  expect(await screen.findByText("So geht's.")).toBeInTheDocument();

  expect(screen.getByLabelText("Worum geht's?")).toHaveTextContent("Team anmelden / mitmachen");
  await user.type(screen.getByLabelText("Dein Name"), "Kim");
  await user.type(screen.getByLabelText("Deine E-Mail-Adresse"), "kim@example.org");
  await user.type(screen.getByLabelText("Name deines Teams"), "Soot Crows");
  await user.type(screen.getByLabelText("Deine Nachricht"), "Wir wollen mitmachen!{Enter}Bis bald");
  expect(screen.getByRole("link", { name: "Datenschutzerklärung" })).toHaveAttribute("href", "/datenschutz");
  await user.click(screen.getByRole("button", { name: "Absenden" }));

  expect(await screen.findByText("Danke für deine Nachricht!")).toBeInTheDocument();
  expect(calls.find((c) => c.method === "POST")?.body).toEqual({
    topic: "team",
    name: "Kim",
    email: "kim@example.org",
    team: "Soot Crows",
    message: "Wir wollen mitmachen!\nBis bald",
    website: "",
  });
});

test("the team name is only asked for joining, and server errors show at their field", async () => {
  const calls = fakeContact(() =>
    Response.json({ error: { code: "bad_request", message: "Bitte gib eine E-Mail-Adresse ein, unter der wir dir antworten können.", field: "email" } }, { status: 400 }),
  );
  const user = userEvent.setup();
  renderWithProviders(<ContentPage slug="mitmachen" />, { route: "/mitmachen" });
  await user.click(await screen.findByLabelText("Worum geht's?"));
  await user.click(await screen.findByRole("option", { name: "Presse" }));
  expect(screen.queryByLabelText("Name deines Teams")).not.toBeInTheDocument();

  await user.type(screen.getByLabelText("Dein Name"), "Lou");
  await user.type(screen.getByLabelText("Deine E-Mail-Adresse"), "lou");
  await user.type(screen.getByLabelText("Deine Nachricht"), "Eine Frage zur Presse.");
  await user.click(screen.getByRole("button", { name: "Absenden" }));
  expect(await screen.findByText(/unter der wir dir antworten können/)).toBeInTheDocument();
  expect(screen.getByLabelText("Deine E-Mail-Adresse")).toHaveAttribute("aria-invalid", "true");
  expect(calls.find((c) => c.method === "POST")?.body).toMatchObject({ topic: "press", team: "" });
});

test("other static pages have no contact form", async () => {
  fakeContact(() => Response.json({ ok: true }));
  renderWithProviders(<ContentPage slug="impressum" />, { route: "/impressum" });
  expect(screen.queryByRole("button", { name: "Absenden" })).not.toBeInTheDocument();
});
