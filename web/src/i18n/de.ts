import { admin } from "./de/admin";
import { auth } from "./de/auth";
import { content } from "./de/content";
import { decks } from "./de/decks";
import { league } from "./de/league";
import { players } from "./de/players";
import { shell } from "./de/shell";
import { stats } from "./de/stats";
import { teams } from "./de/teams";

export const de = { ...shell, ...content, ...league, ...teams, ...players, ...decks, ...stats, auth, admin };
