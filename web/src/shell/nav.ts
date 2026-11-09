import { de } from "../i18n/de";

const t = de.nav;
const c = de.community.menu;

export type NavItem = { to: string; label: string; description: string };
export type NavColumn = { label?: string; items: NavItem[] };

// A section is either a mega-menu (columns) or a direct link (to). Detail
// routes under `detail` count as the section's pages too.
export type NavSection = {
  id: string;
  label: string;
  to?: string;
  columns?: NavColumn[];
  detail?: string[];
};

export const sections: NavSection[] = [
  {
    id: "league",
    label: t.sections.league,
    detail: ["/team", "/player", "/match"],
    columns: [
      {
        label: t.columns.competition,
        items: [
          { to: "/tabelle", label: t.table, description: t.descriptions.table },
          { to: "/kalender", label: t.calendar, description: t.descriptions.calendar },
          { to: "/rueckblick", label: t.recap, description: t.descriptions.recap },
        ],
      },
      {
        label: t.columns.people,
        items: [
          { to: "/teamuebersicht", label: t.teams, description: t.descriptions.teams },
          { to: "/players", label: t.players, description: t.descriptions.players },
          { to: "/streamer-team", label: t.streamerTeam, description: t.descriptions.streamerTeam },
        ],
      },
      {
        label: t.columns.takePart,
        items: [
          { to: "/regelwerk", label: t.rules, description: t.descriptions.rules },
          { to: "/mitmachen", label: t.join, description: t.descriptions.join },
          { to: "/gewinnspiel", label: t.contests, description: t.descriptions.contests },
        ],
      },
    ],
  },
  {
    id: "decks",
    label: t.sections.decks,
    detail: ["/deck"],
    columns: [
      {
        items: [
          { to: "/decklisten", label: t.decks, description: t.descriptions.decks },
          { to: "/statistik", label: t.stats, description: t.descriptions.stats },
          { to: "/ranking", label: t.ranking, description: t.descriptions.ranking },
        ],
      },
    ],
  },
  {
    id: "tournaments",
    label: t.sections.tournaments,
    columns: [
      {
        items: [
          { to: "/set-champs", label: t.setChamps, description: t.descriptions.setChamps },
          { to: "/set-champs/ergebnisse", label: t.setChampsResults, description: t.descriptions.setChampsResults },
          { to: "/set-champs/rangliste", label: t.setChampsRanking, description: t.descriptions.setChampsRanking },
        ],
      },
      {
        label: t.columns.qualifier,
        items: [
          { to: "/qualifikation", label: t.qualifier, description: t.descriptions.qualifier },
          { to: "/quali-turnier", label: t.qualifierLive, description: t.descriptions.qualifierLive },
        ],
      },
    ],
  },
  {
    id: "community",
    label: c.section,
    columns: [
      {
        items: [
          { to: "/community", label: c.hub, description: c.descriptions.hub },
          { to: "/community/termine", label: c.events, description: c.descriptions.events },
          { to: "/community/statistik", label: c.stats, description: c.descriptions.stats },
          { to: "/community/stores", label: c.stores, description: c.descriptions.stores },
        ],
      },
    ],
  },
  { id: "news", label: t.sections.news, to: "/news" },
];

export const sectionItems = (s: NavSection) => s.columns?.flatMap((c) => c.items) ?? [];

const under = (pathname: string, prefix: string) => pathname === prefix || pathname.startsWith(`${prefix}/`);

export function sectionFor(pathname: string): NavSection | undefined {
  return sections.find(
    (s) =>
      (s.to && under(pathname, s.to)) ||
      sectionItems(s).some((i) => under(pathname, i.to)) ||
      s.detail?.some((d) => pathname.startsWith(`${d}/`)),
  );
}

// The static pages, in the footer. Their slugs are the API's page slugs.
export const pageSlugs = ["regelwerk", "mitmachen", "ueber-uns", "partner", "mediakit", "impressum", "datenschutz"] as const;
export type PageSlug = (typeof pageSlugs)[number];
