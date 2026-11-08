import { admin } from "./de/admin";
import { adminSchedule } from "./de/adminSchedule";
import { adminResults } from "./de/adminResults";
import { adminPlayoffs } from "./de/adminPlayoffs";
import { adminWarnings } from "./de/adminWarnings";
import { adminContent } from "./de/adminContent";
import { adminAnalytics } from "./de/adminAnalytics";
import { auth } from "./de/auth";
import { contact } from "./de/contact";
import { content } from "./de/content";
import { decks } from "./de/decks";
import { league } from "./de/league";
import { players } from "./de/players";
import { shell } from "./de/shell";
import { stats } from "./de/stats";
import { teams } from "./de/teams";

export const de = { ...shell, ...content, ...contact, ...league, ...teams, ...players, ...decks, ...stats, auth, admin: { ...admin, ...adminSchedule, ...adminResults, ...adminPlayoffs, ...adminWarnings, ...adminContent, ...adminAnalytics } };
