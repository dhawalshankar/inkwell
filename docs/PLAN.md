# Inkwell: plan to full feature parity with the original Teamliga site

Written 2026-11-03. Living document: update it as phases land or decisions change.

## Context

The original Lorcana Teamliga site (luminariteamliga.de) runs Germany's Disney Lorcana team league. Its maintainers have stopped supporting it, and the source was never published. Inkwell rebuilds the site's **functionality** under its own name, with its own design and its own copy. The league can then keep running on software Sebastian controls, deployed at `https://inkwell.siebert.ai` via doco-cd and Pangolin.

`main` already has a skeleton from PR #1: a Go + SQLite API, migration `001_init.sql`, the standings computation at `standings.go`, and a React/Vite SPA with `/tabelle`. This plan keeps that code and treats its decisions as revisable.

Decisions made with Sebastian:
- **Data:** a one-off importer pulls the existing league's public data. Player photos are downloaded and stored but **not served** until players agree.
- **Scope:** full parity with the original's ~55 routes, in phases. The league core comes first, extras last.
- **Stack:** my choice (below). VM limits can be raised later if needed.

## Ground rules

- **Copy functions, not the brand or the words.** Don't take the original's name, logo, artwork, page copy, rulebook text, or visual identity (its dark/gold Cinzel look). Route paths and JSON shapes are interfaces, so we keep them. Write every page text new. The rulebook comes from the league organisers as content they own, entered in the admin editor.
- **Lorcana IP:** add a fan-content disclaimer in the footer: unofficial; Disney Lorcana is a trademark of Disney and Ravensburger. Card data and images come from the Lorcast API (the original uses `cards.lorcast.io` too). Check Lorcast's usage terms before Phase 1 ships. Ink icons are the game's own symbols (Sebastian's call, 2026-11-05), self-hosted copies of dreamborn.ink's SVGs in `web/src/assets/inks/`, so no page requests them from a third party.
- **DSGVO by default:** self-hosted fonts, no third-party requests on page load (card images go through our cache proxy, and the map loads tiles only after a click), cookieless first-party analytics, minimal personal data, delete on request.
- **Player photos:** stored under `/data/private/` and served only when `players.image_consent_at` is set. Admin gets "delete photo" and "record consent" actions. The privacy policy states this.
- **Platform rules from `CLAUDE.md`** still apply: one reviewable PR per step, no host ports, hardening kept, arm64 images, bind mounts under `/opt/apps/inkwell/`, secrets in `/opt/doco-cd/secrets/<instance>.env`.
- **Staging first** (since 2026-11-05): feature PRs target `staging`, which deploys to `https://inkwell-staging.siebert.ai` (see the README's Staging section and the workflow under Phases).

## What the original does (survey, 2026-11-03)

Taken from the public HTML shell, the JS bundle's route table and API paths, and samples of the public JSON. The original is a React SPA (Tailwind, Radix-style dialogs, Recharts, Leaflet) with a Node/Drizzle/SQLite backend, behind nginx.

| Area | Routes (kept verbatim) |
|---|---|
| League (public) | `/` `/home` `/tabelle` `/kalender` `/match/:id` `/teamuebersicht` `/team/:slug` `/players` `/player/:slug` `/decklisten` `/deck/:id` `/statistik` `/ranking` `/news` `/rueckblick` |
| Info | `/regelwerk` `/mitmachen` `/ueber-uns` `/partner` `/sponsoren` `/sponsoren/:slug` `/mediakit` `/impressum` `/datenschutz` |
| Accounts | `/login` `/passwort-reset/:token` `/account-signup/:token` `/manager-signup/:token` `/roster/:token` `/r/:token` (recruit) |
| Dashboards | `/admin` `/manager` `/judge` `/judge-test/:token` `/streamer` `/caster/:token` |
| Streamers | `/streamer-team` `/streamer-team/:slug` |
| Tournaments | `/qualifikation` `/qualifikation/anmelden` `/quali-turnier` `/quali-turnier/decklisten` `/quali-turnier/team/:name` `/set-champs` `/set-champs/ergebnisse` `/set-champs/rangliste` |
| Community | `/community` `/community/termine` `/community/statistik` `/community/stores` `/community/stores/:id` `/community/events/:id` `/community/spieler/:id` |
| Giveaways | `/gewinnspiel` `/gewinnspiel/:slug` |

The live draft room is not its own route. `/match/:id` returns `mode` (`recap` for finished matches; preview/draft while a match is running) and renders the `DraftRoom` component, which uses `/api/room/:id/*` and an `EventSource`.

## League domain (as understood; open points at the end)

- **Teams** (§1.0, §1.2): 5–8 playing members (at most 10 people incl. manager and captain); players must be 18+ and live in Germany, which roster submission (Phase 3) asks them to confirm.
- **Season** (e.g. 2, 3; one is current) → **divisions** 1 and 2, about 10 teams each → **Spieltage** (matchdays) with a date range. Each matchday belongs to a Lorcana **set** (the stats filter by set).
- **Team match:** 3 **Tische** (tables), one player pair each, best-of-2 (game 1 and 2). Six games in total; the team with more games wins (3 points), 3:3 is a draw (1 point).
- **Rulebook:** `https://luminariteamliga.de/downloads/LTD-Regelwerk-Saison-3.pdf` (as of 28.07.2026). Section numbers below refer to it.
- **Overtime** (§3.2 (8)–(9)): 40 minutes per table, then 5 overtime turns. A game still unfinished after them is a **draw** (`games.winner = 'draw'`, neither player wins it), and a table can end after one game. So fewer than six games, and totals like 2:2, are **normal**, not only forfeits (e.g. 3:2 with Tisch 3 = one OT game).
- **Decider** (§3.2 (12)): a playoff match level after three tables gets a decider match (decks from the whole match's pool, picked hidden and revealed together), repeated until one is won. Stored as pairings 4, 5, …; `is_decider` is generated from `table_no`. Assumed, not stated: relegation matches use it too, and it is one game (the seed does both). That only knockout matches get deciders is checked by the app, not the schema.
- **Standings** (§3.5 (2)): points, then game difference, then **head-to-head**. Head to head is a mini table of the matches among all teams level on points and game difference (points, then game difference). After that, games won decide, as on the original (its Saison 3 table ranks two teams that drew 3:3 by games won); teams level on all of these share a rank. Playoff/relegation zones are marked. Judges can deduct table points (§1, Strafenkatalog S4), so the table needs per-team point adjustments (`point_deductions`: season, team, points, reason; with the sanctions in 010).
- **Postseason** (§2.2): top 4 → semis (1v4, 2v3; the higher seed starts), final, 3rd-place match (`stageLabel`). Both divisions play them (confirmed by Sebastian; the original's `/api/public/postseason` lists only Division 1). `seasons.playoff_divisions` (004, default 2) says how many divisions, from the top, have playoffs, so this stays a data change. A knockout match is won by games over all tables, deciders included.
- **Promotion/relegation** (§2.4) is one match per boundary, and the model changes by season, so it is per-season config (`seasons.direct_moves`, 004: 1 for the old model, 2 from the end of Saison 3):
  - old model, used through the end of the original's Saison 2 (§2.4 (3); the pairings are inferred from §1.1): Div 1 #10 down, Div 1 #9 vs Div 2 #2 (`div1_relegation`), Div 2 #1 up; Div 2 #10 out, Div 2 #9 vs a qualifier team (`qualifier_relegation`; assumed to be the qualifier tournament's runner-up, since its winner joins Div 2 directly per §1.1).
  - from the end of Saison 3: Div 1 #9–10 down, Div 1 #8 vs Div 2 #3, Div 2 #1–2 up; Div 2 #9–10 out, Div 2 #8 plays the qualifier relegation. The rulebook doesn't name #8's opponent either.
  - Both relegations are league matches managed here and belong to the season that ends. The qualifier team is entered in that season with `season_teams.is_qualifier`, which keeps it out of the table.
- **Decklists:** each player submits a deck per match. Under the **closed decklist** rule, decks are hidden until the reveal. `blind_mode` per match hides more in the draft room.
- **ELO** per single game: configurable start value and K-factor per season, unfinished (overtime) games count half, optional inclusion of playoffs, peak tracked, prizes for the top 3.
- **Ink combos** are named by sorted pair id (`amber_amethyst`, …) with six inks: Amber, Amethyst, Emerald, Ruby, Sapphire, Steel.
- **Qualifier tournament:** Swiss, with byes, drops, intentional draws, round timer, results reported by both sides with conflict detection, and tiebreakers OMW/GW/OGW. Decklists are published after the tournament.

## Architecture decisions

**Keep Go + SQLite + React.** One static binary and one SQLite file fit the shared arm64 VM. Go handles SSE fan-out and background jobs in-process with no extra services. The skeleton's migrations, SPA serving and standings code carry over. A Node rewrite would add nothing the product needs.

### Backend
- **Layout:** keep a small `main` at the root (wiring, config, `spa`). Domain code goes in `internal/`:
  - `store` (DB + migrations, moved from `store.go`)
  - `league` (standings from `standings.go`, postseason, relegation)
  - `elo`, `stats`, `swiss`
  - `decks` (parser/validator), `cards` (Lorcast sync + image cache)
  - `auth` (sessions, roles, tokens), `draft` (room state machine + SSE hub)
  - `jobs` (scheduler), `notify` (SMTP, Discord webhook), `twitch`
  - `importer`, `api` (handlers, one file per area)
  The Dockerfile's Go stage copies `*.go` and `internal/` (not `COPY . .`, so frontend changes don't invalidate the Go layers).
- **HTTP:** stdlib `ServeMux` method+pattern routing as now. JSON helpers grow from `writeJSON`/`fail` in `main.go` into `api/respond.go` with typed errors (`400`/`401`/`403`/`404`/`409`). Public GETs set an `ETag` based on a DB change counter (`meta.data_version`, bumped by every write), so caching is free.
- **DB:** keep hand-written SQL on `database/sql` + `modernc.org/sqlite` and the migration runner in `internal/store`. The schema is `001_schema.sql` (squashed, see Data model); new migrations are `002_…` onwards, and a deployed migration must not change. Use one writer connection (`SetMaxOpenConns` on a separate write handle) to avoid `SQLITE_BUSY`, and a pooled read handle.
- **Auth:** `accounts` (email, bcrypt hash via `golang.org/x/crypto/bcrypt`) with **roles**: admin, manager (team-bound), judge, streamer, caster. Sessions are a random 32-byte id in an `HttpOnly; Secure; SameSite=Lax` cookie, stored hashed, 30-day sliding expiry. CSRF protection: mutating requests must carry `X-Requested-With` plus a same-origin `Origin` check. Login is rate-limited per IP+email. Invite, reset, roster, caster, judge-test and recruit links are all one `tokens` table (kind, hash, subject, expiry, used_at).
- **Realtime:** a per-match SSE hub (`/api/room/:id/events`) with an in-memory broadcaster, `Last-Event-ID` replay from a `room_events` table and a heartbeat every 25 s. Writes go through REST and are then broadcast.
- **Jobs:** an in-process ticker scheduler with persisted `job_runs` so restarts don't double-send:
  - nightly Lorcast card sync
  - nightly `VACUUM INTO /data/backups/inkwell-YYYYMMDD.db` (keep 14)
  - matchday-morning and deck-reveal Discord announcements (`announce_*_sent_at` columns)
  - Twitch stream-title updates
  - session/token cleanup
- **Files:** `/data/uploads/{teams,sponsors,streamers}` (public), `/data/private/players` (consent-gated), `/data/cache/cards`. Uploads are decoded, size-capped (5 MB), re-encoded to PNG/JPEG at a max of 1024 px (`golang.org/x/image/draw`) and named by content hash.
- **Card data:** the `cards` table synced from the Lorcast API (`/v0/sets`, `/v0/sets/:id/cards`): name, version, cost, ink, inkable, type, set, rarity, core legality, Lorcast id, image URL. One row per printing; a deck line names a card, and shows its latest regular printing. `/media/cards/:id` proxies and caches images in `/data/cache/cards`, so visitors never hit a third party. The sync runs in-process once a day (until `internal/jobs` exists), and `go run . cards-sync [url|dir]` runs it by hand.
- **Deck PDFs:** `github.com/go-pdf/fpdf` (pure Go).
- **SEO:** `spa` stops serving `index.html` as a static file. It renders it as a template with per-route `<title>`, description, canonical and OpenGraph tags (team, player, match, deck pages look up names), plus `/sitemap.xml` and `/robots.txt`.
- **Security headers** like the original: strict CSP with `connect-src 'self'` and `img-src 'self' data: blob:` (no `https:`, since card images are proxied), `frame-ancestors 'self'`, nosniff, and a referrer policy. An audit log table records every admin/manager write.

### Frontend
- **Kept:** React 19, React Router, Vite, TypeScript, Vitest (all already in `web/package.json`).
- **Added:**
  - **Tailwind CSS v4** (CSS-first `@theme` tokens)
  - **Radix UI primitives** wrapped in our own `web/src/ui/` kit (Button, Card, Dialog, Sheet, Tabs, Select, Combobox, Tooltip, Toast, DropdownMenu, Table, Badge, Skeleton)
  - **TanStack Query** (replaces `useApi` in `web/src/api.ts`; keep its `Loadable` idea as `<Query>` boundary components)
  - **lucide-react** icons
  - **Recharts** (lazy-loaded) for stats
  - **Leaflet** (lazy, click-to-load) for the store map
  - **@fontsource** for self-hosted fonts
  - **Playwright** for e2e
  Exact versions and renovate-compatible pins go in the PR that adds each one.
- **Code organisation:**
  - `web/src/routes/` for pages, lazy-loaded per area (`admin`, `manager`, `judge`, `streamer`, `community`, `tournaments`)
  - `web/src/api/` for typed clients per area, one file mirroring each Go handler file
  - `web/src/features/` for shared domain components (MatchCard, TeamCrest, InkPair, StandingsTable, DeckView, Bracket)
- **i18n:** German only, but every string lives in `web/src/i18n/de.ts` so English can be added later.

## Design system: Inkwell's own look

Concept: **"ink on paper at night."** Deep blue-black ink surfaces in dark mode, warm paper in light mode. Accents are the six Lorcana ink colours in our own hues, applied as soft "wet ink" washes. The look deliberately avoids the original's black-and-gold fantasy style.

- **Tokens** (`web/src/styles/tokens.css`, Tailwind `@theme`): `--bg`, `--surface`, `--surface-2`, `--text`, `--muted`, `--border`, `--accent` (an ink blue, #3A67FF dark / #2448C9 light; #3D6BFF missed AA with white text) with `--accent-fg` and `--link`, `--success`, `--warning`, `--danger` (+ `--danger-fg`), plus `--ink-{amber,amethyst,emerald,ruby,sapphire,steel}` with matching `-soft` variants. Each token is one `light-dark()` value: the system scheme applies unless `data-theme` on `<html>` pins `color-scheme` (manual toggle, stored in `localStorage`). `contrast.test.ts` checks every text/background pair for WCAG AA in both themes.
- **Type:** *Fraunces* (variable, soft serif) for display and headings; *Inter* (variable) for UI and body text, with `tabular-nums` for every number. Scale: 12/14/16/18/22/28/36/48.
- **Shape and motion:** 12 px card radius, 1 px borders, layered soft shadows only in light mode. Motion is 150–250 ms ease-out and turns off under `prefers-reduced-motion`. A route-change top progress bar.
- **Signature components:**
  - **TeamCrest:** the logo, or a generated monogram on an ink-blob shape seeded by the slug when there is none.
  - **InkPair:** the two ink icons with the combo label.
  - **MatchCard:** two crests, score, status pill (geplant / live (pulsing) / beendet / OT marker), date, stream icon.
  - **StandingsTable:** coloured zone stripe (playoffs / relegation), last-5 form dots and a mobile card layout.
  - **Bracket:** semis, final and 3rd place, as SVG and responsive.
  - **DeckView:** cost-curve bar chart, card groups with hover preview, inkable split and copy-as-text.
  - **StatTile**, **EmptyState** (an illustrated ink drop), and **Skeleton** for every loading state.
- **Shell:**
  - Sticky top bar with grouped mega-menus: *Liga* (Tabelle, Kalender, Teams, Spieler, Ranking, Statistik, Decklisten, News, Rückblick), *Turniere* (Qualifikation, Quali-Turnier, Set Champs), *Community*, and *Über* (Regelwerk, Mitmachen, Über uns, Streamer-Team, Sponsoren, Partner, Mediakit).
  - **⌘K command palette** searching teams, players, decks and matches.
  - Live-match banner while a match is live.
  - Account menu with role dashboards.
  - Mobile: a bottom sheet nav, and tables become cards. The 16 px gutter stays, with no horizontal page scroll.
- **Home:** hero with the current matchday and live/next matches; standings snippets for both divisions; latest news; top ELO; featured stream; join call-to-action.
- **Dashboards** (admin/manager/judge/streamer) share an app layout: sidebar sections, dense tables, inline edit, optimistic updates with toasts, and confirm dialogs for destructive actions.

## Data model

Extend, don't rebuild, where possible. Every imported row keeps `source_id` for idempotent re-import.

**Squashed on 2026-11-05.** Before any database held real data, the skeleton's `001_init.sql` and Phase 0–1's `002_meta` … `007_content` were folded into one `001_schema.sql`. That dropped the conversions from the skeleton's schema (the table rebuilds in the old 003, the `decks` → `deck_submissions` rename and backfill in the old 005) and let `deck_submissions` get what `ALTER TABLE` couldn't add: `match_id`, `team_id` and `slot` are `NOT NULL`, and triggers check that the team plays in the match. A schema comparison against the old chain showed no other difference. The baseline writes `meta.schema_baseline`; `store.Open` refuses a database that has applied migrations without it (`ErrPreSquash`), so a database migrated by the old files fails loudly instead of being taken for the new schema. Staging and production each need their database deleted once when this deploys (README, Staging). The Phase steps below still name the old file numbers (003–007) for what they added.

- `001_schema.sql` ✅: what the old files added, by step:
  - Phase 0 step 2: `meta` (`data_version`, bumped by every `Store.Write`).
  - Phase 0 step 4: the league. `teams` (`short`, `logo_path`, `logo_scale`, `active`, `sort_order`, `discord`, `founded`), `players` (`nickname`, `discord`, `image_path`, `image_consent_at`, `role`), `rosters.role` (captain, player, sub), `matchdays` (season, no, date_from, date_to, set_no), `matches` (`matchday_id`, `stage` (`regular`, `semi1`, `semi2`, `final`, `third`, `div1_relegation`, `qualifier_relegation`), `stream_url`, `vod_url`, `is_live`, `featured`, `blind_mode`, `judge_id`, `streamer_id`), `pairings` (`is_decider` for table 4+, `ink_a`, `ink_b`), `games` (`overtime`, `recorded_by`, `recorded_at`, `winner` may be `draw`, overtime only), `season_teams.is_qualifier`.
  - Phase 1 step 1: `seasons.playoff_divisions` and `seasons.direct_moves`.
  - Phase 1 step 4: `sets`, `cards`, `deck_submissions` (match, team, slot, player, name, inks, list, submitted_at). The list text is the source of truth and is parsed when read, so decks resolve against cards synced later. Approval and reveal columns (`approved_by/at`, `rejected_reason`, `revealed_at`) come with Phase 3, once the review rules are settled (open question 2).
  - Phase 1 step 5: `seasons.start_elo`, `k_factor`, `elo_includes_playoffs`, `elo_prizes`.
  - Phase 1 step 6: `pages` (one row per static page, empty body), `news` (posts written by hand). Matchday recaps aren't stored. `calendar_events` and `seasons.decklists_public` come with the steps that use them.
  - `judge_id`, `streamer_id`, `games.recorded_by` and `pages.updated_by` stay plain integers until their tables exist.
- `002_import.sql`: for the importer, `games.a_on_play` becomes nullable (NULL = not recorded; the original site never recorded who was on the play) and `player_aliases` (old slug → canonical slug, as text, no chains) merges players who changed slug.
- `003_auth.sql` ✅: `accounts` (email stored lowercased, password hash NULL until the invite is used, `disabled_at`), `account_roles`, `sessions` and `tokens` (SHA-256 of the token as key), `audit_log` (actor, action, target, JSON detail; no foreign key, so entries outlive accounts).
- `004_player_photos.sql`: `players.image_set_at` (an admin uploaded or removed the photo, so the importer keeps its hands off). The planned files below each shift up by one number.
- `004_managers.sql`: `team_managers`, `onboarding_steps`, `schedule_slots`, `schedule_proposals`, `match_chat`, `team_billing` (status only, no payments), `surveys`.
- `005_draft.sql`: `room_events`, `warnings`, `warning_categories`, `point_deductions` (counted by the standings).
- `006_staff.sql`: `judges` (availability), `judge_tests`, `streamers` (channel, type, Twitch tokens encrypted with `INKWELL_SECRET_KEY`), `streamer_availability`, `streams`, `stream_stats`, `shipping_addresses` (encrypted, purged after use).
- `007_tournaments.sql`: `tournaments`, `participants`, `rounds`, `t_pairings`, `t_decks`, `quali_registrations`.
- `008_community.sql`: `stores` (lat/lng), `community_events`, `community_results`, `set_champs_events`, `set_champs_top8`, `contests`, `contest_entries`, `sponsors`, `recruit_links`, `page_views` (day, path, count).

## API surface

**Public, shape-compatible with the original** so tools like `teamliga-draft` can switch hosts. Fields are only added, never renamed. Team and division refs stay strings where the original uses strings, with slugs added alongside.

`/api/table/:division?season=`, `/api/teams`, `/api/public/matches`, `/api/public/match/:id`, `/api/public/decks`, `/api/public/deck/:id`, `/api/players/index`, `/api/player/:slug`, `/api/public/team/:slug`, `/api/public/elo?season=`, `/api/public/stats?division&spieltag&set&season`, `/api/public/news`, `/api/public/streams`, `/api/public/postseason?season=`, `/api/public/calendar-events`, `/api/public/decklists-status`, `/api/public/tournament-current[/decks]`, `/api/public/contest[s]`, `/api/set-champs/events`, `/api/set-champs/ranking`, `/api/public/community/{status,stats,upcoming,rankings,stores,store/:id,event/:id,player/:id}`.

Ours, with no counterpart on the original: `/api/public/page/:slug` (static pages) and `/api/public/recap?season=` (season recap).

The skeleton's `/api/public/table` is replaced by `/api/table/:division` in Phase 1, since only `Tabelle.tsx` uses it.

**Authenticated:** `/api/auth/*`, `/api/admin/*`, `/api/manager/*`, `/api/judge/*`, `/api/streamer/*`, `/api/room/:id/*`, `/api/roster/:token/*`, `/api/quali/*`, `/api/caster/:token`. Paths mirror the original's where they exist (listed per phase below); their shapes are ours.

Add `/calendar.ics` (all matches, or `?team=slug`) as an extra.

## Phases

Each phase is several PRs of reviewable size. From Phase 0 step 1 on, CI runs the checks on every PR: `go vet ./... && go test ./...`, `npm run lint && npm test && npm run build`, `docker compose config` and an image build. A PR is ready for review only once CI is green.

**Workflow** (since Phase 1 step 4):
1. Each step is a branch off `staging` and a PR into `staging`. Sebastian merges it, and doco-cd deploys the `inkwell-staging` stack.
2. The step is checked on `https://inkwell-staging.siebert.ai` (its demo data is the fixture league, cards synced from Lorcast), and its row below gets its ✅.
3. Sebastian promotes with one PR `staging` → `main`, which can carry several steps. Production deploys from `main` only.
4. Renovate's PRs target `main`, so `staging` falls behind. Merging `main` into `staging` (a PR `main` → `staging`) before the next promotion keeps the promotion PR free of conflicts and staging on the same pins as production.

A migration lands on staging before production. If a step adds one, test it on a copy of production data too (README, Staging) before promoting.

### Phase 0: foundations
1. ✅ **CI** (first PR, so everything after it is checked): `.gitea/workflows/ci.yml` on Gitea Actions, triggered by `pull_request` and pushes to `main` and `staging` only (so a PR branch doesn't run twice), with a `concurrency` group that cancels superseded PR runs (runs on `main` and `staging` are never cancelled). It follows the conventions that already work on this runner in `sebastian/ssh-oidc`:
   - The runner is `runs-on: ubuntu-latest`, linux/amd64, in docker mode. It has no Docker daemon for jobs and can't start privileged containers, so there is no `docker build`, Docker-in-Docker, buildx or QEMU.
   - Every job runs in a small `container:` image pinned by tag + digest. Renovate tracks those images, so workflow updates arrive like any other dependency.
   - No JS actions (`actions/checkout`, `setup-go`, `setup-node`, `cache`): they run on the job container's `node`, which the Go and Kaniko images don't have, and bare `actions/*` now resolve against github.com. Checkout is a shell step: `git init` + `git fetch --depth 1 origin "$GITHUB_REF"` with the job token sent as an `http.extraheader` via `GIT_CONFIG_*`, as in ssh-oidc. No module cache (the runner keeps no state between runs, and these builds are small).
   - `go` job (`golang:1.27-alpine`, as in the Dockerfile, `CGO_ENABLED=0`; the image's `GOTOOLCHAIN=local` is kept, so a go.mod needing a newer Go fails here just as the Dockerfile build would): `go vet ./...`, `go test ./...`
   - `web` job (`node:24-alpine`, like the Dockerfile): `npm ci`, `npm run lint`, `npm test`, `npm run build` in `web/`
   - `compose` job: `docker compose config -q` in a `docker:cli` container (needs no daemon).
   - `image` job: build the Dockerfile with Kaniko `--no-push --tar-path /tmp/image.tar`, passing `--ignore-path` for `/workspace`, the checkout dir and `/tmp`. Without those, Kaniko wipes the unmounted build context between stages. The stock Kaniko debug image can't be a job container (act_runner needs `/bin/sleep`), so the job reuses ssh-oidc's public `ci-kaniko-skopeo` wrapper image, pinned by digest. This is an amd64 smoke test of the Dockerfile: Kaniko can't emulate, so arm64 isn't built in CI. doco-cd still builds the deployed arm64 image on the VM. If a published image is wanted later, push it with skopeo, since Gitea's registry breaks go-containerregistry clients (see ssh-oidc's `publish.yml`).
   - The `go` and `web` jobs use the same image digests as the Dockerfile's build stages, so CI tests with the toolchain that ships.
   - later an `e2e` job: Playwright in the pinned `mcr.microsoft.com/playwright` image against `go run . seed`. It's added with the first Playwright tests in Phase 1. The app runs as a background process in the same job, not as a `services:` container, and is polled until ready, because act_runner doesn't wait for service health checks.
   - Sebastian makes the `ci` checks required in the branch protection of `main` and `staging`. Renovate's automerge then waits for them, so dependency updates are tested before they deploy.
2. ✅ Move the backend into `internal/` (no behaviour change). Typed JSON errors, ETag middleware, security headers, templated `index.html` meta. Migrations moved to `internal/store/migrations/` (`go:embed` can't reach a parent directory); `002_meta.sql` adds `meta.data_version`, which `Store.Write` bumps in the same transaction as every change. The canonical/OpenGraph base URL is `$PUBLIC_URL` (default `https://inkwell.siebert.ai`).
3. ✅ Frontend kit: Tailwind v4, tokens, fonts, `ui/` components, app shell (nav, mobile sheet, footer with disclaimer, theme toggle), TanStack Query, error boundaries, 404 restyled. The kit is on view at `/_kit` in dev builds and in builds with `VITE_KIT=1`; production bundles leave it out. Radix injects `<style>` elements, so HTML responses get a per-response style nonce (CSP + `<meta name="csp-nonce">`, see `web/src/lib/csp.ts`) instead of `'unsafe-inline'`. Deferred to their first users: Combobox (Phase 2 admin pickers), the route-change progress bar (once routes are lazy per area), and the mobile card layout of the standings (Phase 1 StandingsTable).
4. ✅ Migration `003_league.sql` and a fixture league (now `testdata/demo/001_league.sql`) (two divisions, one finished and one running season, OT and forfeit cases). `go run . seed` loads it for development, through `Store.Write`, and only into a database without seasons or teams. `matches` is rebuilt: `matchday_id` + `stage` replace `matchday` + `is_playoff`, and an old playoff row fails the migration because its stage is unknown. Imported tables get a unique `source_id`. `judge_id`, `streamer_id` and `games.recorded_by` stay plain integers until their tables exist (006/010). `pairings` and `games` are rebuilt for deciders (table 4+) and drawn overtime games. The seed follows the rulebook: deciders (one repeated after a drawn decider), drawn OT games, and relegation as one match per boundary in the old model, including the qualifier relegation.

### Phase 1: public league site
1. ✅ `/tabelle` with division tabs, season select (both in the URL: `?division=&saison=`), zones, form dots, postseason bracket and relegation preview. `league` gets the zones, the relegation plan and the knockout winner from the per-season rules (004); `/api/table/:division?season=` replaces `/api/public/table`, and `/api/public/postseason?season=` is added, both in the original's shape (`team` as a name, `logoSlug`, the fixed `relegationPreview` keys) plus our fields (`slug`, `form`, `playoffs`, `move`, `seasonOptions`, `relegationPreview.plan`). The standings' third tie-breaker is head to head (§3.5). On phones the standings drop the S/U/N, Games and Form columns rather than turning into cards: the remaining five columns fit 375 px and stay scannable. The bracket is cards with an SVG connector, stacked on phones.
2. ✅ `/kalender` (matchday list, filters, live badge, ICS) and `/match/:id` in recap mode (tables, games, OT, inks, decider tag, stream/VOD, decks once revealed). `/api/public/matches` and `/api/public/match/:id` follow the original's shapes (checked against its live endpoints): `matchDate` is German local time without a zone, `division` the bare number as a string, `spieltag` the matchday number or the knockout stage's label; ours are added (`slugA/B`, `status`, `scheduledAt`, `stage`, `matchdays`, `onPlay`, `awarded`, …). Without `?season=` the list covers every season like the original; `season=current` is accepted everywhere `season` is. Nothing of a result (score, games, lineup, inks) is public before `matches.published`; a live match is published while it runs and its page refetches every 30 s until SSE arrives in Phase 4. Decks show once the match is finished, which stands in for the reveal until Phase 3; the deck entries link nowhere until `/deck/:id` (step 4). `/calendar.ics[?team=slug]` blocks two hours per match. `/match/:id` gets its title and description from the match in the page head. Filters (`?saison=&division=&team=`) live in the URL. Not done here: `/api/public/postseason` still sends `matchDate` in RFC 3339 (the bracket parses it); player and team names link nowhere until step 3.
3. ✅ `/teamuebersicht` and `/team/:slug` (roster, season results, ink usage, history); `/players` (search, team filter) and `/player/:slug` (stats, ink play, recent results, team history, played decks). `/api/teams`, `/api/public/team/:slug`, `/api/players/index` and `/api/player/:slug` follow the original's shapes (checked against its live endpoints; its team slug is derived from the name, ours is `teams.slug`), plus ours (`slug`, `divisionNo`, `rosterRole`, `history`, `opponentPlayer`, draws, …). `/api/teams` stays a bare array; a team outside the current season is `"Archiv"`. A team page shows the roster, rank and record of the team's latest season, and matches, inks and placings of every season. Player and ink stats count only finished, published matches and leave out awarded games; drawn games count as played, so win rates are wins per game played. `discord` and `imageUrl` stay `null` for players (contact data and photos aren't published). Player avatars are monograms. The overview shows the current season only; `/players` has a season select. Team and player names now link from the table, the bracket, the relegation preview and `/match/:id`, and both detail pages get their title and description in the page head.
4. ✅ Cards sync and image cache, deck parser, `/decklisten` (filters: ink, team, matchday, division, text) and `/deck/:id` (curve, groups, copy list). `internal/cards` syncs Lorcast daily into `sets`/`cards` (one transaction; a failed sync keeps the old catalogue and retries hourly) and serves `/media/cards/{id}`: fetched once from `cards.lorcast.io` only, at most four at a time, size-capped, cached on disk and dropped when the sync sees a new image URL. `internal/decks` parses the export format (`4 Name - Version`, `4x …`) and matches names folded for case, accents, typographic quotes and spacing; unknown lines are shown as unknown, not dropped. `/api/public/decks?season=` (current season by default), `/api/public/deck/:id` and `/api/public/decklists-status` follow the original's shapes (checked against its live endpoints) plus ours (slugs, `ink` combo id, `stage`, `slot`, `cardId`, `song`, `counts.unknown`, …); `playerImage` stays `null`, `imageUrl` points at our proxy. A deck belongs to a match and team side; its `slot` is the submission order (the original's `slotIndex`), not the table. Decks are public once their match is finished and published, which stays the reveal until Phase 3; `/match/:id` and `/player/:slug` now list and link submissions. The seed has decks for every played table, built from the 81-printing fixture `testdata/lorcast` (`go run . cards-sync testdata/lorcast` loads it offline). Not done: the original's deck image and PDF (`imageUrl`/`pdfUrl` on match decks), which come with Phase 3's PDFs.
5. ✅ `/statistik` (ink combo winrates with a minimum-deck threshold, OT per matchday, filters) and `/ranking` (ELO tables per division, peak, prizes, explanation) using `internal/elo`. ELO is replayed deterministically on every request, ordered by date, match, table and game. The rules were checked by replaying the original's archived Saison 3 matches against its live `/api/public/elo`: all 142 ratings, peaks and game counts match with start 1200, K 32, a drawn overtime game scoring ½ (an overtime game with a winner counts fully), and ratings kept exact, rounded only for display. Its Saison 2 replays to within 1–3 points for 12 of 144 players; the rest of the difference comes from player identities (renamed `iconic-*`/`hlc-*` slugs, duplicates like `player`/`player`) that the importer has to merge. The list is ordered by the displayed (rounded) rating, then games played, then name, as on the original. Per-season settings are migration `006_elo.sql` (`start_elo`, `k_factor`, `elo_includes_playoffs`, for the playoffs only: relegation matches never count, as on the original, whose Saison 2 leaves them out, and `elo_prizes` as a JSON array; prizes go per division). `/api/public/elo?season=` and `/api/public/stats?season&division&spieltag&set` follow the original's shapes (checked against its live endpoints) plus ours (`draws`, `teamSlug`, `divisionNo`, `prize`, `seasonOptions`, `divisions`, `summary.drawnSingleGames`). Stats count finished, published regular-season matches only (as the original: its Saison 2 lists 90 of 94 results), leave out awarded games, and count draws as played. Ink combo ids stay alphabetical (`amethyst_ruby`); the original orders inks amber, emerald, ruby, sapphire, amethyst, steel (`ruby_amethyst`), so the importer re-sorts them, and aggregation normalises them anyway (`league.Combo`). The overtime chart is an SVG drawn by hand, not Recharts, so the page needs no new dependency. The desktop nav now starts at the `lg` breakpoint, since seven items no longer fit at 768 px.
6. ✅ `/news`, `/rueckblick`, Home and the static pages. `/api/public/news?season=` follows the original's shape (checked against its live endpoint: `season`, `items` per matchday with `spieltag`, `dateFrom/To`, `headline`, `intro`, `matches`, and `generatedAt`) plus ours (`posts`, `seasonOptions`, per item `matchdayId`, `headlineMatchId`, `draws`, `scheduled`, per match `id`, slugs, `overtime`, `awarded`). A recap covers each matchday with at least one finished, published regular match, newest first; its headline is about the clearest win (the earliest of equally clear ones, as the original picks), in our own wording, and the intro says how much of a running matchday is played. Posts written by hand (`news`, 007) are listed pinned first, then newest; a post with a season shows only in that season, one without in every season. Since a scheduled post goes live with time, not with a write, news isn't ETag-cached. `/api/public/recap?season=` is ours (the original's `/rueckblick` is a placeholder): champions, finalist and 3rd place from the final and 3rd-place match, the table leader, top 3 ELO per division, totals (matches, games, players, OT share, drawn games, deciders; every stage), the most played and the best ink combo (regular matches, ≥ 5 tables as in `/statistik`) and the three clearest wins (awarded results left out). The ELO ranking moved into `eloDivisions` so both endpoints share it. Static pages (`/regelwerk`, `/mitmachen`, `/ueber-uns`, `/partner`, `/mediakit`, `/impressum`, `/datenschutz`) come from `/api/public/page/:slug`; their titles are fixed in the frontend, and an empty body shows "Dieser Text folgt in Kürze." until the league writes the text (Phase 2 editor). Markdown is rendered by a small subset renderer of our own (`features/Markdown.tsx`: headings, lists, quotes, rules, bold, italics, code, links to our paths, https, http and mailto only), which builds React elements and never HTML, so no dependency and no injection path. Home leads with the current matchday's live matches (with the stream link), else the next ones, else the latest results; then standings top 5 per division, latest news, top 3 ELO and a join card linking `/mitmachen`. `/home` is an alias of `/`. News and Rückblick are in the nav (nine items still fit at 1024 px); the static pages are in the footer. Demo content is `testdata/demo/002_content.sql`: text for `/ueber-uns` and `/mitmachen`, and posts (pinned, per season, scheduled, draft). The seed became numbered files with this step: `SEED=demo` fills an empty database and marks it (`meta.demo_seed`), and later starts load only newer files into a marked database, so new demo data reaches staging on deploy; a database without the marker (real data) is never touched, and nothing is deleted. Not done: the featured-stream block (streams come with Phase 5), single post pages.

### Phase 2: importer and admin
1. `go run . import --from https://luminariteamliga.de` (also a subcommand of the image binary):
   - reads the public endpoints above for seasons 2 and 3: teams, players, rosters (from team history), matches, tables, games, OT, decks, streams, calendar, set champs, community
   - rate-limited to about 2 req/s with an honest User-Agent
   - upserts by `source_id`; `--dry-run` prints a diff
   - downloads player photos to `/data/private/players` with no consent recorded; team logos to `/data/uploads/teams`
   - can read from a local archive instead (`--from-archive DIR`), in case the original is gone by then. On 2026-11-05 the original's photos, logos and public JSON were archived on Sebastian's machine, in `projects/inkwell-original-assets/` (git-ignored, never committed). It holds 201 player photos (44 of them former players found only in match lineups), 21 logos, and a `manifest.json` with each file's source URL and sha256. Its README lists what the importer has to handle: five people who have two slugs each, and a team slug that differs from its `logoSlug`.
   - ends with a report comparing our standings and ELO against the original's `/api/table` and `/api/public/elo`; they must match
2. ✅ Auth: `/login`, logout, `/api/auth/me`, change password, `/passwort-reset/:token` (SMTP), `/account-signup/:token` invites, roles. Accounts exist only by invite (no open registration); roles are `admin`, `manager`, `judge`, `streamer`, and an admin passes every role check (`api.authed`). Passwords are Argon2id (`golang.org/x/crypto`, 19 MiB × 2 passes, at most two at a time for the 512 MB limit), 10 to 256 bytes, no other rules. Sessions are a random token in an `HttpOnly`, `SameSite=Lax`, `__Host-` cookie, stored as SHA-256, ending after 14 days idle or 90 days; invite (7 days) and reset (1 hour) links are single-use and stored the same way. CSRF protection is `Sec-Fetch-Site`/`Origin` plus JSON-only POSTs, no tokens. Failed logins are rate-limited per email and per address in memory. `/api/auth/me` answers `{"account": null}` for visitors rather than 401, and the token of a link travels in a POST body (`/api/auth/link`), not a path. Reset requests answer the same whether or not the account exists, and the mail goes out in the background. Account tables don't bump `data_version` (`Store.writeAuth`). Mail is SMTP from the per-instance env file (`env_file`, optional, so nothing breaks before Sebastian adds it), off without `SMTP_HOST`, written to the log with `MAIL_LOG=1` (staging). The first admin comes from `ADMIN_BOOTSTRAP_EMAIL` (an invite link printed once to the log); accounts are also managed with `inkwell account invite|reset|roles|disable|enable|list`. Visitors find "Anmelden" in the footer; a logged-in account gets a header link to `/konto`. Not done here: `pages.updated_by` still a plain integer.
3. `/admin`, in several PRs; each sub-item gets its ✅ when it's on staging:
   - ✅ the admin shell (`/admin`, lazily loaded, admins only), accounts and roles, invites, the audit log viewer. `/admin/konten` lists accounts with roles and state (invited, active, disabled) and invites with roles, changes roles, makes a new link (an invite for an invited account, a reset link for an active one) and locks or unlocks. A link is mailed when mail is on and always returned to the admin, who sees it once and can pass it on (`mailed` says whether a mail went out; unlike the "forgot password" form, the admin waits for the send). An admin can't drop their own admin role or lock themselves, so one admin always remains. `/admin/aktivitaet` pages through `audit_log` newest first (`?before=id`, 100 a page), with successful logins hidden by default (`?logins=0`; failed ones stay); the actor is resolved to the account, or shown as the command line. API: `GET /api/admin/accounts`, `POST /api/admin/accounts/invite`, `POST /api/admin/accounts/{id}/roles|disabled|reset`, `GET /api/admin/audit`. The `account` command stays, for when no admin can log in. `/konto` links to the admin area for admins.
   - ✅ seasons and config. `/admin/saisons` lists every season with its rules (`playoff_divisions`, `direct_moves`), ELO settings (`start_elo`, `k_factor`, `elo_includes_playoffs`, `elo_prizes`) and what belongs to it (teams, matchdays, matches, news). An admin creates a season (prefilled from the newest one; optionally made current at once), edits all of its settings, makes another season current (the one the public pages show without `?season=`), and deletes a season only while nothing belongs to it. Every setting is required on each save, so a missing field can't reset one; the bounds (name ≤ 60 characters, start date, 0–10 playoff divisions, 1 or 2 direct moves, start ELO 1–5000, K 1–200, at most 10 prizes of 0–100000) are tighter than the schema's. Season names are unique, ignoring case. The changes go through `Store.Write`, so public ETags change, and are audited in the same transaction (`season.create|update|current|delete`; an update keeps only the settings that changed, before and after). An imported season is marked: the importer upserts seasons by `source_id` and would overwrite these settings on another run. No migration. API: `GET /api/admin/seasons`, `POST /api/admin/seasons`, `POST /api/admin/seasons/{id}`, `POST /api/admin/seasons/{id}/current|delete`.
   - ✅ matchdays (+ calendar import). `/admin/spieltage` shows one season's matchdays (`?saison=`, else the current one) with dates, set and match count. An admin adds a matchday (suggested: the next number, starting the day after the last one ends, as long, same set), edits number, dates and set, and deletes one only while it has no matches. The calendar import takes over the original site's calendar: `importer.FetchCalendar` reads `/api/public/calendar-events` (matchday entries of one season, split entries merged as in the full import) and that season's `/api/public/stats` for the sets, from `ORIGINAL_URL` (default the original; a recorded directory works; `off` disables it). The original's season defaults to the one the importer wrote this season from (`source_id` `season:N`), else the number in its name ("Saison 4"), else the original's newest; the admin can pick another. A season the original's calendar lacks shows nothing to apply rather than falling back to another. The import updates matchdays whose number exists, creates the others, and leaves the ones the calendar doesn't list alone (the original drops old entries: on 2026-11-06 its Saison 2 lists only matchdays 8 and 9); a matchday the original names no set for keeps its set. A preview (`dryRun`) shows each change before it is applied in one transaction. In a season the importer wrote from the same original season, created matchdays (and listed ones without a source) get the importer's `source_id` (`matchday:N:no`), so a later import run updates them instead of clashing on their numbers. Every save checks the whole season: numbers unique, dates required, end not before start, at most 62 days, set 1–99, no two matchdays overlapping, and numbers in the order of the dates (matchdays without dates, which only the importer can leave, are skipped). An imported matchday is marked. The set choice lists the main sets from the card sync. Changes go through `Store.Write` and are audited in the same transaction (`matchday.create|update|delete|import`; an update keeps only what changed, an import the original's season and the numbers created and updated). No migration. API: `GET /api/admin/matchdays?season=`, `POST /api/admin/matchdays`, `POST /api/admin/matchdays/import` (`season`, optional `original`, `dryRun`), `POST /api/admin/matchdays/{id}`, `POST /api/admin/matchdays/{id}/delete`. The original's other calendar events (playoffs, relegation, set releases; `calendar_events`) aren't imported here.
   - ✅ teams (logos, meta). `/admin/teams` lists every team with its entry in one season (`?saison=`, else the current one): division, qualifier, roster size and matches. An admin creates a team (the address is derived from the name, umlauts spelled out, and can be edited), edits name, slug, short name (≤ 8), founded (≤ 20), Discord link (https only), logo scale (0.25–4), sort order (±999) and whether it's active, and deletes a team only while it plays no season. Slug and name (ignoring case) are unique; changing the slug breaks old `/team/` links, which the form says. A team is entered in a season with a division (1–10) and the qualifier flag; the division can change only while the team has no matches in that season, and the entry goes only without roster players and matches. Logos are uploaded as the request body (`image/png|jpeg|webp|gif`, at most 8 MB; the same same-site checks as JSON POSTs, and a cross-site form can't send these types without a preflight), re-encoded like the importer's files (`internal/imagefile`, moved out of the importer: decoded, at most 4096 × 4096, scaled to 1024 px, metadata dropped, named by content hash) into `uploads/teams/`, and served at `/media/teams/{slug}` with the hash as ETag; a replaced or removed logo file is deleted once no team uses it. An imported team is marked: another import run overwrites its name, slug, short name, logo and sort order. Changes go through `Store.Write` and are audited in the same transaction (`team.create|update|delete`, `team.logo|logo_delete`, `team.entry.create|update|delete`). No migration. API: `GET /api/admin/teams?season=`, `POST /api/admin/teams`, `POST /api/admin/teams/{id}`, `POST /api/admin/teams/{id}/delete`, `POST /api/admin/teams/{id}/logo`, `POST /api/admin/teams/{id}/logo/delete`, `POST /api/admin/teams/{id}/seasons/{season}`, `POST /api/admin/teams/{id}/seasons/{season}/delete`. Not done: the public pages still show the monogram crest, not the logo (`TeamCrest` at 22 places; a follow-up).
   - players (photo consent and delete), rosters. `/admin/spieler` lists every player by name with their roster entry in one season (`?saison=`, else the current one; `?team=slug` filters to one team's roster, `/admin/teams` links there as "Kader bearbeiten"), a search over name, nickname, address and old addresses, and per player tables played, decks, old addresses (`player_aliases`) and the photo state. An admin creates a player (address derived from the name like a team's), edits name (≤ 60), slug, nickname (≤ 40) and Discord name (≤ 40, a name, not a link; not public), and deletes a player only while they are on no roster and have neither played a table nor submitted a deck; the photo file and old addresses that led to them go too. Two players may share a name, not a slug, and a slug that is someone's old address is taken too; a new slug takes the old addresses along (the replaced slug doesn't become one). Rosters: a player is put on a team entered in the season with a role (`captain`, `player`, `sub`); once they have played or submitted a deck in that season, the team stays and only the role can change, and the entry can't be removed. In an imported season the page says that another import run replaces its rosters (the importer rewrites them per season). Photos: uploaded like logos (`internal/imagefile`) into `private/players/`, shown only to admins at `GET /api/admin/players/{id}/photo` (`private, no-store`); a file is deleted once no player uses it. Consent is recorded or withdrawn by the admin (`image_consent_at`) and needs a photo; a new or removed photo ends it, since it was given for the old one. Migration `004_player_photos.sql` adds `players.image_set_at`, set by an admin's upload or removal: from then on the importer leaves that player's photo alone, so a photo removed on request doesn't return with the next run; otherwise an imported photo that differs from the stored one ends the consent too. Changes go through `Store.Write` and are audited in the same transaction (`player.create|update|delete`, `player.photo|photo_delete`, `player.consent|consent_withdraw`, `roster.create|update|delete`). API: `GET /api/admin/players?season=` (with the season's teams and `seasonImported`), `POST /api/admin/players`, `POST /api/admin/players/{id}`, `POST /api/admin/players/{id}/delete`, `GET|POST /api/admin/players/{id}/photo`, `POST /api/admin/players/{id}/photo/delete`, `POST /api/admin/players/{id}/consent`, `POST /api/admin/players/{id}/seasons/{season}`, `POST /api/admin/players/{id}/seasons/{season}/delete`. Not done: public pages still show monograms, not consented photos (with the logo follow-up: `/media/players/{slug}` only with consent, `imageUrl` in `/api/player/:slug`); erasing a player who has played (anonymising their name in old results) has no button yet.
   - match schedule (+ sync from matchdays)
   - result entry per game with OT, publish/unpublish/reset/featured, assigning judge and streamer
   - playoffs (seed semis from the table, then final and 3rd place) and relegation
   - warnings and categories, content pages and news editor
   - analytics, inbox (contact form submissions)

### Phase 3: team managers
1. `/manager-signup/:token`, onboarding steps, team profile, `/manager` dashboard.
2. Roster submission links `/roster/:token`: players enter their own data and optionally upload a photo, with an explicit consent checkbox that sets `image_consent_at`.
3. Deck submission per match:
   - paste the standard export text; it is parsed against `cards`
   - validation: 60+ cards, max 4 copies, 1–2 inks, cards legal in the season's format (rotation config per season)
   - closed-decklist reveal at the configured time
   - own and opponent deck PDFs once revealed
4. Scheduling: slot overview, propose, confirm, withdraw, per-match chat, streamer-availability hint. Plus export, survey, and billing status (admin-set; no payment processing).

### Phase 4: live draft room
`/match/:id` in live mode is the `DraftRoom`. A server-side state machine per match: `scheduled → decks_submitted → reveal → review (approve/reject per deck, judge) → playing (live per-game reporting) → finished`. It includes blind mode, judge warnings, chat, and SSE updates for both teams, judge and spectators, using the original's `/api/room/:id/*` paths. **Confirm the exact draft rules with Sebastian before building** (see open questions). Includes `/api/admin/reconstruct-drafts` (rebuild room state from `room_events`).

### Phase 5: judges, casters, streamers
1. Judges: `/judge` (availability, claimable matches, claim, warnings issued, shipping address for judge kits); `/judge-test/:token` quiz with admin-defined questions and scoring.
2. Casters: `/caster/:token` briefing (teams, rosters, ink history, head-to-head, ELO, storylines), read-only.
3. Streamers:
   - `/streamer` (onboarding, availability, claim and activate matches, decks after reveal, stats, compensation, Discord link)
   - OBS overlays as browser-source pages `/overlay/:sid/{scoreboard,decks,lore}` that receive SSE updates
   - Twitch OAuth (admin connects; title updates, commercials, raids through the Helix API)
   - stream stats import
   - public `/streamer-team[/:slug]` and the streams list

### Phase 6: tournaments, community, extras
1. `/qualifikation` + `/qualifikation/anmelden` (team registration, roster, photos with consent).
2. `/quali-turnier`: `internal/swiss` (pairing by points avoiding rematches, bye to the lowest, drops, ID, round timer, dual reporting with conflict resolution, OMW/GW/OGW with the 33 % floor), the public standings and pairings live page, `/quali-turnier/decklisten`, `/quali-turnier/team/:name`. Includes manager check-in, decks and result reporting.
3. Set Champs: `/set-champs`, `/ergebnisse`, `/rangliste`. Admin imports event results (CSV/JSON); the ranking uses configurable points per placement.
4. Community: hub, `/termine`, `/statistik`, stores list and map (Leaflet, click-to-load OSM tiles), store and event detail, community player profiles and rankings (category, season, min events, search).
5. `/gewinnspiel[/:slug]` (contests, entry, random winner draw with an audit entry, shipping form for winners, addresses purged after shipping), `/sponsoren[/:slug]`, `/r/:token` recruit links, cookieless page-view counters.

### Go-live
Make production public (the app handles its own auth) while staging stays behind SSO: the label is shared by both stacks, so it becomes `auth.sso-enabled=${SSO:-false}`, with `SSO: "true"` in the staging stack's `environment` in `.doco-cd.yml`. Optionally move to a custom domain via `full-domain`. Final import run. Freeze the original's data. Redirect announcements to the new URL.

## Ops and secrets

`/opt/doco-cd/secrets/inkwell.env` for production and `/opt/doco-cd/secrets/inkwell-staging.env` for staging (Sebastian adds them; referenced as `env_file: /opt/doco-cd/secrets/${INSTANCE:-inkwell}.env` in the PR that first needs them). Staging gets its own values, never production's: its own `INKWELL_SECRET_KEY`, and no SMTP, Discord or Twitch credentials that reach real people or channels unless a step needs testing against them:
- `INKWELL_SECRET_KEY` (token/field encryption)
- `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `MAIL_FROM`
- `DISCORD_WEBHOOK_URL`
- `TWITCH_CLIENT_ID`, `TWITCH_CLIENT_SECRET`
- `PUBLIC_BASE_URL`
- `ADMIN_BOOTSTRAP_EMAIL` (first admin invite printed to logs once)

Calendar import (env, no secret): `ORIGINAL_URL` (default `https://luminariteamliga.de`, or a directory, or `off`); it needs outbound HTTPS to the original from the container.

Card sync settings (env, no secrets): `LORCAST_URL` (default `https://api.lorcast.com/v0`, or a directory) and `CARD_SYNC=off` to disable the daily sync. Outbound HTTPS to `api.lorcast.com` and `cards.lorcast.io` is needed from the container.

Backups in `/opt/apps/inkwell/data/backups` (staging's in `/opt/apps/inkwell/staging/backups`); copying them off the VM is Sebastian's call. Memory should stay well under 512 MB; revisit if SSE fan-out or PDF generation grows.

## Testing and verification

- **Go unit tests:**
  - standings (extend `standings_test.go`)
  - postseason/relegation seeding
  - ELO (hand-computed fixtures, OT half weight)
  - Swiss pairings and tiebreakers
  - deck parser/validator
  - stats aggregation
  - token/session expiry
  - room state machine transitions
- **API tests:** `httptest` with golden JSON files against the fixture league in `testdata/demo/` (pattern from `main_test.go`).
- **Importer:** recorded **synthetic** JSON fixtures in `testdata/import/` (not real player data). The live run's verification report must show standings and ELO identical to the original.
- **Frontend:** Vitest + Testing Library per page (pattern from `Tabelle.test.tsx`), plus Playwright e2e against `go run . seed`, run in CI's `e2e` job:
  - browse table → match → deck
  - admin enters a result → the table updates
  - manager submits a deck → reveal
  - two browser contexts in the draft room see each other's actions via SSE
- **Visual check per UI PR:** screenshots at 375 px and 1280 px, light and dark, attached to the PR.
- **After each merge into `staging`:** check the webhook delivery in Gitea, `https://inkwell-staging.siebert.ai/healthz`, and the changed pages on staging.
- **After each promotion to `main`:** the same on `https://inkwell.siebert.ai`. For a step with a migration, also check that production's existing data still renders.

## Open questions for Sebastian

1. ~~When is a table a **decider**?~~ Answered by §3.2 (12), see League domain. The remaining decider details are under question 3.
2. **Draft room** rules: §3.2 (5)–(7) covers the seeding (d20 roll for who starts; start deck, then counter and remaining deck, each picked hidden and revealed together; table 1 = start A vs counter B, 2 = counter A vs start B, 3 = remaining vs remaining) and §3.2 (1)–(2) the deck check (full lists 60 min before, inks shown 30 min before). Still open: what blind mode hides, the approve/reject criteria, and what "Spiel 3" in §3.2 (5) means with two games per table.
3. ~~Standings tie-breakers?~~ Points, game difference, head-to-head (§3.5 (2)). The rulebook calls a table a "Match", so "Matchdifferenz" is read as game-point difference ("Matchpunkte zählen für Tie-Breaks", §3.2 (11)), not tables won minus lost; confirm with the league. Still open: what if head-to-head is level too, or involves three teams? Tie order confirmed: mini table, then games won. Still open: re-applying head to head to a subgroup still level after a 3+ team mini table (now games won decide). Also: who plays Div 2's relegation spot (#9 in the old model, #8 in the new one) from the qualifier side, and does a decider apply to relegation matches and have one game or two?
4. Do the league organisers want the league's name on Inkwell, or does Inkwell stay its own brand? Who supplies the rulebook, imprint and privacy texts?
5. SMTP provider and the Discord/Twitch accounts to connect.
6. ~~Is there a CI runner?~~ Yes: a Gitea Actions runner labelled `ubuntu-latest`, linux/amd64, docker mode, without Docker or privileged containers for jobs. CI follows `sebastian/ssh-oidc`'s workflows (see Phase 0 step 1).
