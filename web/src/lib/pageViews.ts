import { useEffect, useRef } from "react";
import { useLocation } from "react-router";

// usePageViews tells the server about client-side navigations, so it can
// count them like the page loads it serves. The page the app started on was
// counted when its HTML was served, so it isn't sent. Only the path goes out:
// no cookies, no IDs.
export function usePageViews() {
  const { pathname } = useLocation();
  const last = useRef(pathname);
  useEffect(() => {
    if (pathname === last.current) return;
    last.current = pathname;
    // The server doesn't count the admin area; this saves it the requests.
    if (pathname === "/admin" || pathname.startsWith("/admin/")) return;
    fetch("/api/public/view", {
      method: "POST",
      keepalive: true,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path: pathname }),
    }).catch(() => {});
  }, [pathname]);
}
