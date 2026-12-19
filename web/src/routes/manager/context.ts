import { useOutletContext } from "react-router";

// The team a manager page is about, and the query that keeps it on links.
// base is where the team's pages live: /manager, or /stellvertretung for a
// deputy.
export type ManagerContext = { slug: string; search: string; base?: string };

export const useManagerContext = () => useOutletContext<ManagerContext>();
