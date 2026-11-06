import type { ReactNode } from "react";
import { de } from "../../i18n/de";
import { Badge } from "../../ui";

// ImportedBadge marks a row from the old site; hint says what another import overwrites.
export function ImportedBadge({ hint }: { hint: string }) {
  return <Badge title={hint}>{de.admin.imported}</Badge>;
}

// ImportedNotice says what another import does to the whole list shown.
export function ImportedNotice({ children }: { children: ReactNode }) {
  return <p className="text-sm text-muted">{children}</p>;
}
