import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { ErrorBoundary } from "./ErrorBoundary";

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => {});
});
afterEach(() => vi.restoreAllMocks());

function Boom(): never {
  throw new Error("kaputt");
}

test("a crashing page shows a recoverable error instead of a blank screen", () => {
  render(
    <ErrorBoundary>
      <Boom />
    </ErrorBoundary>,
  );
  expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Hier ist etwas schiefgelaufen.");
  expect(screen.getByRole("button", { name: "Seite neu laden" })).toBeInTheDocument();
});

test("a new key (the shell keys it by path) clears the error", () => {
  const { rerender } = render(
    <ErrorBoundary key="/a">
      <Boom />
    </ErrorBoundary>,
  );
  rerender(
    <ErrorBoundary key="/b">
      <p>andere Seite</p>
    </ErrorBoundary>,
  );
  expect(screen.getByText("andere Seite")).toBeInTheDocument();
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
});
