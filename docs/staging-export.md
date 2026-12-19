# Sanitized staging export

Runbook for the second step of [season 4, phase 1](season-4.md): turning a local import of the original site into a database that staging may hold. The tool is `cmd/staging-export` (code in `internal/sanitize`). It is not an `inkwell` subcommand, so it never ships in the server image. Run it only on the machine that holds the archive.

## What it guarantees

- **Allowlist, fail closed.** `internal/sanitize/policy.go` lists every table as copied (a rule for each column), excluded (with the reason) or unsupported (see below). A table or column the policy doesn't cover stops the export before anything is written, and `TestPolicyCoversTheSchema` fails in CI. A migration that adds a table or column has to decide about it there.
- **Legacy seasons only (Saison 1–3).** Schema coverage was checked through migration 034, but the export carries only the `legacy` competition format. Season 4 (`dach2027`) results, rosters and calendars live in tables the export can't yet copy and check: `dach_results` and its tables and games, `roster_memberships`, `qualifier_bo3_submissions` and `qualifier_bo3_tables`, `dach_championships`, `season_events`, `league_transitions` with its qualifier places and ties. If any of them has a row, or a season, match or tournament isn't `legacy`, a tournament is rated for a season's ELO (`rating_season_id`), or a matchday has a `report_by` or `extended_by` from a season calendar, the export stops before it writes anything (`source holds season 4 data the export doesn't support yet`) and names what it found. It never drops such results silently. A fresh import from the archive holds none of it.
- **Copied:** seasons and their settings (with their format, always `legacy`), matchdays, teams (with their country), season teams, players, rosters with captains, matches, pairings, games, decklists (with inks), warnings and deductions (without notes or reasons), the qualifier tournament (renamed `Turnier <id>`, without info text or reporters), card and set data. Results and dates are preserved. Decklists retain card lines only. Custom season and warning category names are replaced.
- **Synthetic:** team names, slugs and short names (adjective + animal, chosen by `--seed`), player names and slugs (`Testspieler 001`…). Team and player ids are renumbered 1…n in their original order, with every reference remapped. Teams that had a logo get a generated placeholder logo; player photos are dropped.
- **Dropped:** handles, Discord names, nicknames, free-text roles, links, founding years, stream and VOD URLs, deck names, free text, photos, legacy `source_id`s, and who entered or approved anything. Accounts, sessions, tokens, aliases, team staff and deputies, player account links, age attestations, admin confirmations of duel results, streamers and streams, addresses, billing, logs, analytics, integration settings, chats, room events, news, pages, community and set champs data are never read into the export. The export keeps only the defaults that the migrations write themselves (default pages, warning categories, set champs points).
- **Read-only source.** The source is copied through a read-only connection into a private temporary snapshot (`--work-dir`, deleted afterwards). Only that snapshot is migrated, never the source file.
- **No demo mixing.** A source with `meta.demo_seed` is refused. The export carries `meta.sanitized_export = 1` and no demo marker, so `SEED=demo` never loads into it.
- **Repeatable.** The same source and seed give the same rows. Changing the seed changes team names, slugs and derived logo filenames and colours.

Before the tool keeps an export, it checks it. If any check fails, the export is deleted (unless you pass `--keep-failed`) and the command exits non-zero:

| Check | What it compares |
|---|---|
| integrity and foreign keys | `PRAGMA integrity_check` and `foreign_key_check` on the export |
| row counts | every copied table, source against export; excluded and unsupported tables against a fresh database |
| no legacy source ids | every `source_id` column is empty |
| fixture media | each logo file exists; no player photo is left |
| standings | every season and division, place by place: points, games, form, deductions, through the team mapping |
| playoffs and relegations | stage, teams, dates, scores, deciders and winner of every knockout |
| ELO games and players | each season's ELO games in replay order and its player list, through the player mapping |
| rosters, captains, match dates and results | raw rows of rosters, season teams, matches, pairings and games, remapped |
| public API parity | every public endpoint, including each season, team, player, match and deck page, answers the export with the same HTTP status as the source (bodies are compared only through the leak scan and the checks above); team logos are served |
| leaks | every identifying value of the source (team and player names, slugs, handles, links, emails, streamer and alias names, team staff display names, and others: `sensitive` in `leaks.go`) searched as whole words, case and white space aside, in every text value of the export database and in every public API response; for links also the handle, for homepages the host |

Synthetic names are handed out in the original alphabetical order, so standings and ELO ties break exactly as before. Values that are only a card name (from synced card data), or that an empty database already shows (the app's own name, for example), are not leak terms. The scan can't catch a value shorter than four characters, or part of a name on its own (a surname without the first name). Single words of names would flag every decklist that shares them with ink and card names. Without a synced card catalog, text that resembles a card line may survive. Record the [privacy checklist](staging-privacy.md) before transferring any export. Alphabetical ordering and public results can help identify teams and players. The report names only the class and place of a leak (`players.name in db tournaments.name (1)`), never the value.

The export is pseudonymous, not anonymous. Anyone who knows the public results can match them to the real teams. So it may go only to a staging stack behind SSO (step 3 of phase 1), never to a public one.

## Run it

1. Build the candidate revision and import into a fresh, private data directory (phase 1, step 1), without demo seeding. Sync only the public card catalogue before opening the private archive:

   ```sh
   umask 077
   export SRC=$(mktemp -d) ARCHIVE=~/inkwell-original-backups/2026-12-18
   export TMPDIR="$SRC"
   chmod 700 "$SRC"
   go build -o /tmp/inkwell . && go build -o /tmp/staging-export ./cmd/staging-export
   DATA_DIR="$SRC" /tmp/inkwell cards-sync
   # the alias pairs league staff approved, first
   DATA_DIR="$SRC" CARD_SYNC=off /tmp/inkwell alias add <alias> <canonical>   # once per pair
   DATA_DIR="$SRC" CARD_SYNC=off /tmp/inkwell import --from-archive "$ARCHIVE"
   ```

   The import must have verified without `--force`. For a transfer candidate, first populate the public card catalogue with `DATA_DIR="$SRC" /tmp/inkwell cards-sync` before importing. Keep the import offline. Without a catalogue, the export fails if any retained decklist contains a card line. Treat any “NOT checked” result as a failed release check. Use a fresh archive after the Season 3 final for cutover.

2. Export into a directory that doesn't exist yet, outside the repository:

   ```sh
   /tmp/staging-export --source "$SRC/inkwell.db" --out ~/inkwell-staging-export-$(date +%F) --seed 2027 --work-dir "$SRC"
   ```

   `--work-dir "$SRC"` keeps the private snapshot next to the raw import, so a crash leaves nothing in `/tmp`. This takes seconds. It prints the table counts and checks, and ends with `PASSED` or `FAILED`. Keep the seed: the same seed rebuilds the same export after a re-import.

3. Read the report.
   - `FAIL leaks`: a real value got through. Find the source row locally from the class and place (for example a real name in a tournament title). Then either change the policy to drop or replace that column, or correct the source. Never accept a leak.
   - Any other `FAIL`: a mapping or policy bug. Fix it in `internal/sanitize` with a synthetic test, never by editing the export.
   - An error that names a table or column the policy doesn't cover: decide in `policy.go`, add a test, run again.
   - `source holds season 4 data the export doesn't support yet`: the source has `dach2027` data (listed by table, with counts, never values). Don't delete it to get an export through, and don't hand-edit the source. Either export from a fresh archive import, which has none, or first extend `internal/sanitize` to copy and check that data (remapped players, teams and decks; no accounts, rulings or reasons) with synthetic tests.

4. The output directory is a complete `DATA_DIR`: `inkwell.db` (one file, no WAL), `uploads/teams/*.png` and `sanitized-export.json` (counts and check results, no values). Look at it locally before it goes anywhere:

   ```sh
   DATA_DIR=~/inkwell-staging-export-… CARD_SYNC=off ORIGINAL_URL=off PORT=8099 /tmp/inkwell
   ```

   It has no accounts. Create local test accounts with `/tmp/inkwell account …`, never real addresses.

5. Clean up: delete `$SRC` once the export is checked. The archive stays where it is, read-only.

## Rules

- Raw data (the archive, `$SRC`, `--keep-failed` exports) stays on this machine: never in Git, CI, a pastebin, an issue or a remote host. Only a passed export may leave it, and only in step 3.
- Synthetic tests only. `internal/sanitize/export_test.go` uses the demo league with its marker removed, plus planted canary values, as the "real" source. Never add real data to `testdata/`.
- Staging keeps deterministic demo fixtures for CI (`testdata/demo`). The export never replaces them, and they are never loaded into an export.
- Repeat the export after every re-import (after the season 3 finals and before cutover), from a fresh import, with the same seed.

## Not covered here

Everything after the export belongs to phase 1, step 3, and needs the server: Pangolin SSO in front of staging, test accounts, isolated secrets, blocked mail, Discord and Twitch, the volume snapshot and switch, migration, smoke test and rollback. The simulation on top of the baseline is step 4.

Season 4 data is not covered either: the export refuses it (see above) until `internal/sanitize` can copy duel results, dated rosters, qualifier Bo3s, calendars, transitions and championship records with checks of their own.
