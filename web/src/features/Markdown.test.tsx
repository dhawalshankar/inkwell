import { screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { renderWithProviders } from "../test/render";
import { Markdown, parseMarkdown, safeHref } from "./Markdown";

test("parses headings, lists, quotes, rules and paragraphs", () => {
  expect(parseMarkdown("# Titel\n\nZeile eins\nZeile zwei\n- a\n- b\n  weiter\n\n1. x\n2) y\n> zitat\n---")).toEqual([
    { kind: "heading", level: 2, text: "Titel" },
    { kind: "paragraph", lines: ["Zeile eins", "Zeile zwei"] },
    { kind: "list", ordered: false, items: ["a", "b weiter"] },
    { kind: "list", ordered: true, items: ["x", "y"] },
    { kind: "quote", blocks: [{ kind: "paragraph", lines: ["zitat"] }] },
    { kind: "rule" },
  ]);
  expect(parseMarkdown("#### tief ##")).toEqual([{ kind: "heading", level: 4, text: "tief" }]);
});

test("links only to our paths, https, http and mailto", () => {
  expect(safeHref("/tabelle")).toEqual({ internal: true, href: "/tabelle" });
  expect(safeHref("https://example.org/a")).toEqual({ internal: false, href: "https://example.org/a" });
  expect(safeHref("mailto:liga@example.org")).toEqual({ internal: false, href: "mailto:liga@example.org" });
  for (const bad of ["javascript:alert(1)", "//evil.example", "/\\evil.example", "data:text/html,x", "JaVaScRiPt:x"]) {
    expect(safeHref(bad)).toBeNull();
  }
});

test("renders inline marks as elements, never as HTML", () => {
  renderWithProviders(
    <Markdown
      source={"Ein **fetter** und *kursiver* Text mit `code`, [intern](/kalender), [extern](https://example.org) und [böse](javascript:alert(1)).\n\n<b>kein html</b> \\*kein Stern\\*"}
    />,
  );
  expect(screen.getByText("fetter").tagName).toBe("STRONG");
  expect(screen.getByText("kursiver").tagName).toBe("EM");
  expect(screen.getByText("code").tagName).toBe("CODE");
  expect(screen.getByRole("link", { name: "intern" })).toHaveAttribute("href", "/kalender");
  expect(screen.getByRole("link", { name: "extern" })).toHaveAttribute("rel", "noopener noreferrer");
  expect(screen.queryByRole("link", { name: "böse" })).not.toBeInTheDocument();
  expect(screen.getByText(/böse/).closest("a")).toBeNull();
  expect(screen.getByText("<b>kein html</b> *kein Stern*")).toBeInTheDocument();
  expect(document.querySelector("b")).toBeNull();
});

test("a line ending in two spaces breaks", () => {
  const { container } = renderWithProviders(<Markdown source={"eins  \nzwei\ndrei"} />);
  expect(container.querySelectorAll("br")).toHaveLength(1);
  expect(container.querySelector("p")).toHaveTextContent("einszwei drei");
});
