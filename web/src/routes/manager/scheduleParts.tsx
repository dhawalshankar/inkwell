import { useId, type ReactNode } from "react";
import type { ScheduleSlot } from "../../api/managerSchedule";
import { formatMatchDate } from "../../lib/format";
import { Card, CardBody, CardHeader, CardTitle } from "../../ui";

export function Panel({ title, aside, children }: { title: string; aside?: ReactNode; children: ReactNode }) {
  const id = useId();
  return (
    <section aria-labelledby={id}>
      <Card>
        <CardHeader className="flex-wrap">
          <CardTitle id={id}>{title}</CardTitle>
          {aside}
        </CardHeader>
        <CardBody>{children}</CardBody>
      </Card>
    </section>
  );
}

const endTime = new Intl.DateTimeFormat("de-DE", { hour: "2-digit", minute: "2-digit", timeZone: "Europe/Berlin" });

export function slotText(s: ScheduleSlot) {
  const end = new Date(s.endsAt);
  return `${formatMatchDate(s.startsAt) ?? ""}–${Number.isNaN(end.getTime()) ? "" : endTime.format(end)}`;
}
