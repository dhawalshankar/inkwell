import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { StrictMode } from "react";
import { Link, MemoryRouter } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { usePageViews } from "./pageViews";

afterEach(() => vi.unstubAllGlobals());

function Pages() {
  usePageViews();
  return (
    <>
      <Link to="/tabelle?division=2">Tabelle</Link>
      <Link to="/tabelle?division=1">Division 1</Link>
      <Link to="/admin/postfach">Postfach</Link>
      <Link to="/caster#tok">Caster</Link>
      <Link to="/">Start</Link>
    </>
  );
}

test("client-side navigations are counted once each, the first page not", async () => {
  const fetch = vi.fn(async () => new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", fetch);
  const user = userEvent.setup();
  render(
    <StrictMode>
      <MemoryRouter initialEntries={["/"]}>
        <Pages />
      </MemoryRouter>
    </StrictMode>,
  );
  expect(fetch).not.toHaveBeenCalled();
  await user.click(screen.getByText("Tabelle"));
  await user.click(screen.getByText("Division 1"));
  await user.click(screen.getByText("Postfach"));
  await user.click(screen.getByText("Caster"));
  await user.click(screen.getByText("Start"));
  const paths = fetch.mock.calls.map((c) => {
    const [url, init] = c as unknown as [string, RequestInit];
    expect(url).toBe("/api/public/view");
    expect(init).toMatchObject({ method: "POST", keepalive: true, headers: { "Content-Type": "application/json" } });
    return JSON.parse(init.body as string).path;
  });
  expect(paths).toEqual(["/tabelle", "/"]);
});
