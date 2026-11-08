import { useId, type ReactNode } from "react";
import type { DeckEditable, DeckMatchRef } from "../../api/managerDecks";
import { de } from "../../i18n/de";
import { Card, CardBody, CardHeader, CardTitle, type BadgeTone } from "../../ui";

const t = de.manager.decks;

export function DeckPanel({ title, aside, children }: { title: string; aside?: ReactNode; children: ReactNode }) {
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

export function stageText(m: DeckMatchRef) {
  if (m.stage !== "regular") return de.admin.overview.stage[m.stage] ?? m.stage;
  return m.matchdayNo !== null ? t.matchday(m.matchdayNo) : null;
}

export const editableTone: Record<DeckEditable, BadgeTone> = { full: "success", empty_only: "warning", none: "neutral" };
