import { useEffect } from "react";
import { de } from "../i18n/de";

export function useTitle(page?: string) {
  useEffect(() => {
    document.title = page ? `${page} · ${de.site.name}` : de.site.title;
  }, [page]);
}
