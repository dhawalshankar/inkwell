import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, test, vi } from "vitest";
import { Dialog } from "../../ui";
import { ConfirmDialog } from "./ConfirmDialog";

type Props = Partial<Parameters<typeof ConfirmDialog>[0]>;

function renderConfirm(props: Props = {}) {
  const onConfirm = vi.fn();
  render(
    <Dialog open>
      <ConfirmDialog title="Kim löschen?" description="Das lässt sich nicht rückgängig machen." action="Löschen" pending={false} onConfirm={onConfirm} {...props} />
    </Dialog>,
  );
  return onConfirm;
}

test("it says what follows and confirms with a destructive button", async () => {
  const onConfirm = renderConfirm();
  const dialog = screen.getByRole("dialog", { name: "Kim löschen?" });
  expect(dialog).toHaveAccessibleDescription("Das lässt sich nicht rückgängig machen.");
  const button = screen.getByRole("button", { name: "Löschen" });
  expect(button).toHaveClass("bg-danger");
  await userEvent.setup().click(button);
  expect(onConfirm).toHaveBeenCalledOnce();
});

test("an action that destroys nothing gets the primary button", () => {
  renderConfirm({ tone: "primary", action: "Übernehmen" });
  const button = screen.getByRole("button", { name: "Übernehmen" });
  expect(button).toHaveClass("bg-accent");
  expect(button).not.toHaveClass("bg-danger");
});

test("while the action runs, the button is disabled and busy", () => {
  renderConfirm({ pending: true });
  const button = screen.getByRole("button", { name: "Löschen" });
  expect(button).toBeDisabled();
  expect(button).toHaveAttribute("aria-busy", "true");
});

test("an error is shown in the dialog", () => {
  renderConfirm({ error: "Geht gerade nicht" });
  expect(screen.getByRole("alert")).toHaveTextContent("Geht gerade nicht");
});

test("a typed confirmation unlocks the button only for the exact text", async () => {
  const onConfirm = renderConfirm({ typed: { label: "Zur Bestätigung „Kim“ eingeben", value: "Kim" } });
  const user = userEvent.setup();
  const button = screen.getByRole("button", { name: "Löschen" });
  expect(button).toBeDisabled();
  const input = screen.getByLabelText("Zur Bestätigung „Kim“ eingeben");
  await user.type(input, "Ki");
  expect(button).toBeDisabled();
  await user.type(input, "m ");
  expect(button).toBeEnabled();
  await user.click(button);
  expect(onConfirm).toHaveBeenCalledOnce();
});
