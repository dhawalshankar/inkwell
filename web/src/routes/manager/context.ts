import { useOutletContext } from "react-router";

// The team a manager page is about, and the query that keeps it on links.
export type ManagerContext = { slug: string; search: string };

export const useManagerContext = () => useOutletContext<ManagerContext>();
