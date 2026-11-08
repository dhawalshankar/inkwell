import { useId, type ReactNode } from "react";
import type { RoomAction, RoomSide, RoomSlot, RoomView } from "../../api/room";
import { cn } from "../../lib/cn";
import { Card, CardBody, CardHeader } from "../../ui";

export const sides: RoomSide[] = ["a", "b"];

export function RoomPanel({ title, aside, strong, children }: { title: string; aside?: ReactNode; strong?: boolean; children: ReactNode }) {
  const id = useId();
  return (
    <section aria-labelledby={id}>
      <Card className={cn(strong && "frame-strong")}>
        <CardHeader className="flex-wrap items-center">
          <h3 id={id} className="text-xl">
            {title}
          </h3>
          {aside}
        </CardHeader>
        <CardBody className="flex flex-col gap-4">{children}</CardBody>
      </Card>
    </section>
  );
}

const haltedWhileStopped: RoomAction[] = ["game", "void", "table_end", "pick", "finish", "award"];

export const can = (view: RoomView, action: RoomAction) =>
  view.viewer.can.includes(action) && !(view.stopped && haltedWhileStopped.includes(action));

// The sides the viewer acts for: a manager their own, an admin either (the
// server takes it as `team`).
export function actingSides(view: RoomView): RoomSide[] {
  if (view.viewer.side) return [view.viewer.side];
  return view.viewer.role === "admin" ? sides : [];
}

export const teamBody = (view: RoomView, side: RoomSide) => (view.viewer.side ? {} : { team: side });

export function findSlot(view: RoomView, side: RoomSide, slot: number | undefined): RoomSlot | undefined {
  return slot === undefined ? undefined : view.decks[side].find((s) => s.slot === slot);
}
