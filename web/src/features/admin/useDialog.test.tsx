import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, test } from "vitest";
import { DialogContent, DropdownMenuItem } from "../../ui";
import { RowMenu } from "./AdminTable";
import { DialogSwitch, useDialog } from "./useDialog";

type Dialogs = { create: void; edit: { name: string } };

function Page() {
  const dialog = useDialog<Dialogs>();
  return (
    <>
      <button onClick={() => dialog.open("create")}>Neu</button>
      <RowMenu label="Aktionen für Kim">
        <DropdownMenuItem onSelect={() => dialog.open("edit", { name: "Kim" })}>Bearbeiten</DropdownMenuItem>
      </RowMenu>
      <p>Offen: {dialog.current?.kind ?? "nichts"}</p>
      <DialogSwitch
        dialog={dialog}
        views={{
          create: () => (
            <DialogContent title="Neu anlegen">
              <button onClick={dialog.close}>Fertig</button>
            </DialogContent>
          ),
          edit: (p) => <DialogContent title={`${p.name} bearbeiten`}>{p.name}</DialogContent>,
        }}
      />
    </>
  );
}

test("open shows the view for its kind, close hides it", async () => {
  const user = userEvent.setup();
  render(<Page />);
  expect(screen.getByText("Offen: nichts")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Neu" }));
  expect(await screen.findByRole("dialog", { name: "Neu anlegen" })).toBeInTheDocument();
  expect(screen.getByText("Offen: create")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Fertig" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(screen.getByText("Offen: nichts")).toBeInTheDocument();
});

test("a view gets the payload it was opened with", async () => {
  const user = userEvent.setup();
  render(<Page />);
  await user.click(screen.getByRole("button", { name: "Aktionen für Kim" }));
  await user.click(await screen.findByRole("menuitem", { name: "Bearbeiten" }));
  expect(await screen.findByRole("dialog", { name: "Kim bearbeiten" })).toHaveTextContent("Kim");
  expect(screen.getByText("Offen: edit")).toBeInTheDocument();
});

test("closing with Escape returns focus to the button that opened it", async () => {
  const user = userEvent.setup();
  render(<Page />);
  const trigger = screen.getByRole("button", { name: "Neu" });
  await user.click(trigger);
  await screen.findByRole("dialog", { name: "Neu anlegen" });
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(trigger).toHaveFocus();
});

test("a dialog opened from a row menu returns focus to the menu's button", async () => {
  const user = userEvent.setup();
  render(<Page />);
  const trigger = screen.getByRole("button", { name: "Aktionen für Kim" });
  trigger.focus();
  await user.keyboard("{Enter}");
  await screen.findByRole("menuitem", { name: "Bearbeiten" });
  await user.keyboard("{Enter}");
  await screen.findByRole("dialog", { name: "Kim bearbeiten" });
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  await waitFor(() => expect(trigger).toHaveFocus());
});
