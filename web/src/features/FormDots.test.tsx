import { render, screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { FormDots } from "./FormDots";

test("names each result and shows it as a letter", () => {
  render(<FormDots form={["W", "W", "D", "L", "W"]} />);
  const form = screen.getByRole("img", { name: "Letzte Spiele: Sieg, Sieg, Remis, Niederlage, Sieg" });
  expect(form).toHaveTextContent(/^SSRNS$/);
});
