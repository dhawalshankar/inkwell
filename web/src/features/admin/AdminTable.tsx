import { MoreHorizontal } from "lucide-react";
import type { ReactNode } from "react";
import { de } from "../../i18n/de";
import { Button, Card, DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger, Table, TH } from "../../ui";

// AdminTable is an admin list: a card with the table, its head row and, unless
// actions is off, a last column for each row's menu. children are the tbodies.
export function AdminTable({ head, actions = true, children }: { head: ReactNode; actions?: boolean; children: ReactNode }) {
  return (
    <Card className="overflow-hidden">
      <Table>
        <thead>
          <tr>
            {head}
            {actions && (
              <TH>
                <span className="sr-only">{de.admin.actionsCol}</span>
              </TH>
            )}
          </tr>
        </thead>
        {children}
      </Table>
    </Card>
  );
}

// RowMenu is a row's actions behind one button; label names the row, e.g. "Aktionen für Kim".
export function RowMenu({ label, children }: { label: string; children: ReactNode }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={label}>
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent>{children}</DropdownMenuContent>
    </DropdownMenu>
  );
}

// DangerItem is a menu item that destroys something. blocked is why it can't, shown below its label.
export function DangerItem({ blocked, onSelect, children }: { blocked?: string; onSelect: () => void; children: ReactNode }) {
  if (blocked) {
    return (
      <DropdownMenuItem disabled hint={blocked}>
        {children}
      </DropdownMenuItem>
    );
  }
  return (
    <DropdownMenuItem className="text-danger" onSelect={onSelect}>
      {children}
    </DropdownMenuItem>
  );
}
