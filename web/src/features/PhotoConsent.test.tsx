import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, test, vi } from "vitest";
import { renderWithProviders } from "../test/render";
import { PhotoConsent } from "./PhotoConsent";

test("recording the consent needs both statements", async () => {
  const user = userEvent.setup();
  const onChange = vi.fn();
  renderWithProviders(<PhotoConsent name="Mira Mond" consent={false} pending={false} onChange={onChange} />);
  const give = screen.getByRole("button", { name: "Foto freigeben" });
  expect(give).toBeDisabled();
  await user.click(screen.getByRole("checkbox", { name: /mindestens 16 Jahre alt/ }));
  expect(give).toBeDisabled();
  await user.click(screen.getByRole("checkbox", { name: /Mira Mond hat mir gegenüber zugestimmt/ }));
  await user.click(give);
  expect(onChange).toHaveBeenCalledWith(true, expect.any(Function));
});

test("a recorded consent can only be withdrawn", async () => {
  const user = userEvent.setup();
  const onChange = vi.fn();
  renderWithProviders(<PhotoConsent name="Mira Mond" consent pending={false} error="Geht gerade nicht." onChange={onChange} />);
  expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
  expect(screen.getByText("Geht gerade nicht.")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Einwilligung zurückziehen" }));
  expect(onChange).toHaveBeenCalledWith(false, expect.any(Function));
});
