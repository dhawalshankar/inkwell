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
];
