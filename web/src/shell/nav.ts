import { de } from "../i18n/de";

export const navItems = [
  { to: "/tabelle", label: de.nav.table },
  { to: "/kalender", label: de.nav.calendar },
  { to: "/teamuebersicht", label: de.nav.teams },
  { to: "/players", label: de.nav.players },
  { to: "/decklisten", label: de.nav.decks },
  { to: "/statistik", label: de.nav.stats },
  { to: "/ranking", label: de.nav.ranking },
  { to: "/news", label: de.nav.news },
  { to: "/rueckblick", label: de.nav.recap },
];

// The static pages, in the footer. Their slugs are the API's page slugs.
export const pageSlugs = ["regelwerk", "mitmachen", "ueber-uns", "partner", "mediakit", "impressum", "datenschutz"] as const;
export type PageSlug = (typeof pageSlugs)[number];
