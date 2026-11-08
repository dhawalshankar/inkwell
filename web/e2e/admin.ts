import { de } from "../src/i18n/de";

// testdata/demo/003_admin.sql
export const demoAdmin = { email: "admin@example.org", password: "inkwell-demo-admin" };

export const adminState = "e2e/.auth/admin.json";

export const adminPages = [
  { path: "/admin", title: de.admin.sections.overview },
  { path: "/admin/saisons", title: de.admin.sections.seasons },
  { path: "/admin/spieltage", title: de.admin.sections.matchdays },
  { path: "/admin/teams", title: de.admin.sections.teams },
  { path: "/admin/spieler", title: de.admin.sections.players },
  { path: "/admin/konten", title: de.admin.sections.accounts },
  { path: "/admin/aktivitaet", title: de.admin.sections.activity },
  { path: "/admin/spielplan", title: de.admin.sections.schedule },
  { path: "/admin/ergebnisse", title: de.admin.sections.results },
  { path: "/admin/ergebnisse/105", title: de.admin.sections.results },
  { path: "/admin/playoffs", title: de.admin.sections.playoffs },
  { path: "/admin/verwarnungen", title: de.admin.sections.warnings },
  { path: "/admin/seiten", title: de.admin.sections.pages },
  { path: "/admin/news", title: de.admin.sections.newsAdmin },
  { path: "/admin/postfach", title: de.admin.sections.inbox },
  { path: "/admin/analyse", title: de.admin.sections.analytics },
  { path: "/admin/umfragen", title: de.admin.sections.surveys },
  { path: "/admin/beitraege", title: de.admin.sections.billing },
  { path: "/admin/judges", title: de.admin.sections.judges },
  { path: "/admin/judge-test", title: de.admin.sections.judgeTest },
];

// testdata/demo: linked to one team of the current season, "rules" ticked.
export const demoManager = { email: "manager@example.org", password: "inkwell-demo-manager" };

export const managerState = "e2e/.auth/manager.json";

export const managerPages = [
  { path: "/manager", title: de.manager.sections.overview },
  { path: "/manager/profil", title: de.manager.sections.profile },
  { path: "/manager/kader", title: de.manager.sections.roster },
  { path: "/manager/decks", title: de.manager.sections.decks },
  { path: "/manager/decks/132", title: de.manager.sections.decks },
  { path: "/manager/termine", title: de.manager.sections.schedule },
  { path: "/manager/termine/132", title: de.manager.sections.schedule },
  { path: "/manager/umfragen", title: de.manager.sections.surveys },
  { path: "/manager/beitrag", title: de.manager.sections.billing },
];

// testdata/demo/008_draft.sql: the judge of match 126, and the manager of its team B.
export const demoJudge = { email: "judge@example.org", password: "inkwell-demo-judge" };

export const judgeState = "e2e/.auth/judge.json";

export const judgePages = [
  { path: "/judge", title: de.judge.sections.overview },
  { path: "/judge/matches", title: de.judge.sections.matches },
  { path: "/judge/verfuegbarkeit", title: de.judge.sections.slots },
  { path: "/judge/verwarnungen", title: de.judge.sections.warnings },
  { path: "/judge/versand", title: de.judge.sections.kit },
];

// testdata/demo: the unsubmitted test link for "Demo Kandidat".
export const demoJudgeTest = "/judge-test#inkwell-demo-judge-test";

export const demoManager2 = { email: "manager2@example.org", password: "inkwell-demo-manager2" };

export const manager2State = "e2e/.auth/manager2.json";
