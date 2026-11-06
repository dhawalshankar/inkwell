import { useEffect, useState, useSyncExternalStore } from "react";
import { de } from "../i18n/de";
import { routesLoading, subscribeLoading } from "../lib/lazyRoute";

// RouteProgress is a bar along the top while a page's code loads. It waits a
// moment first, so a quick load doesn't flash it.
export function RouteProgress() {
  const loading = useSyncExternalStore(subscribeLoading, routesLoading);
  const [shown, setShown] = useState(false);
  useEffect(() => {
    if (!loading) return setShown(false);
    const timer = setTimeout(() => setShown(true), 150);
    return () => clearTimeout(timer);
  }, [loading]);
  if (!shown) return null;
  return (
    <div role="progressbar" aria-label={de.common.pageLoading} className="fixed inset-x-0 top-0 z-[70] h-0.5 overflow-hidden">
      <div className="h-full w-2/5 animate-progress bg-accent motion-reduce:w-full motion-reduce:animate-none motion-reduce:opacity-60" />
    </div>
  );
}
