import type { UseQueryResult } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { Query } from "./Query";

function result(partial: Partial<UseQueryResult<string>>) {
  return { data: undefined, isError: false, isFetching: false, error: null, refetch: async () => ({}), ...partial } as UseQueryResult<string>;
}

function renderQuery(q: UseQueryResult<string>) {
  render(
    <Query query={q} loading={<p>lädt</p>}>
      {(d) => <p>{d}</p>}
    </Query>,
  );
}

test("loading", () => {
  renderQuery(result({}));
  expect(screen.getByText("lädt")).toBeInTheDocument();
});

test("error without data", () => {
  renderQuery(result({ isError: true, error: new Error("weg") }));
  expect(screen.getByRole("alert")).toHaveTextContent("weg");
});

test("a retry after an error shows the loading state", () => {
  renderQuery(result({ isError: true, error: new Error("weg"), isFetching: true }));
  expect(screen.getByText("lädt")).toBeInTheDocument();
});

test("data survives a failed background refetch", () => {
  renderQuery(result({ data: "Tabelle", isError: true, error: new Error("weg") }));
  expect(screen.getByText("Tabelle")).toBeInTheDocument();
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
});
