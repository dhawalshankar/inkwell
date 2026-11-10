import { render, screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { InkPair } from "./InkPair";

test("names both inks next to their gems, in German", () => {
  const { container } = render(<InkPair combo="amethyst_ruby" />);
  const name = screen.getByText("Amethyst · Rubin");
  expect(name).not.toHaveClass("sr-only");
  expect(name).not.toHaveClass("max-sm:sr-only");
  expect(container.querySelectorAll("svg")).toHaveLength(2);
});

test("an ink alone is named too", () => {
  render(<InkPair combo="amber" />);
  expect(screen.getByText("Bernstein")).toBeInTheDocument();
});

test("unknown inks show nothing", () => {
  const { container } = render(<InkPair combo="glitter" />);
  expect(container).toBeEmptyDOMElement();
});
