# Staging export: privacy limits and manual review

Companion to [staging-export.md](staging-export.md). That runbook covers how to run `cmd/staging-export`. This page covers what the tool can't guarantee, and what a person has to read before an export leaves the machine.

## What the code does about free text

| Value | In the export | Where |
|---|---|---|
| Decklists (`deck_submissions.list`, `t_decks.list`) | Rewritten to card lines only (`4 Name - Version`), in their original order, with the copies of duplicate lines added up. Comments (`#`, `//`), section headers, notes and anything else that isn't a card line are dropped. Card counts stay the same. A list that isn't text stops the export. | `canonicalDecklist` in `internal/sanitize/privacy.go` |
| Decklist card names | Check `decklists card-only`: every card line must name a known card (`cards.match_key`), or the check fails. If any kept list has card lines but the source has no card data, the check fails too (fail closed), so the report can't end with `PASSED`. Lists without card lines need no card data. The check reports the exported deck id, card line number in the cleaned list and counts, never the text. | `checkDecklists` |
| Season names | Kept only if they are nothing but `Saison`/`Season`/`Spielzeit`, a number and optionally years (`Saison 3`, `Season 4 2027/28`). Anything else becomes `Saison <id>`. | `seasonName` rule |
| Warning category names | Kept only if a fresh database has the same name (the migration defaults). Custom categories become `Kategorie <id>`. Descriptions are always emptied. | `categoryName` rule |
| Qualifier result reports (`t_pairings.report_a/b`) | Only `gamesA`, `gamesB`, `intentionalDraw` and `at` are kept. `by` (the reporting account) and any other field are dropped. | `sanitizeReport` in `export.go` |
| API error logs during the parity check | Both APIs (source and export) run with the standard logger redirected. Only the number of lines reaches the output, and any line at all fails `public API parity`, because a logged line means a request failed. Without this, a failing source page would print its path, with the real slug, and the error to stderr. | `withholdLog` |

## Limits

- **Without card data, decklists fail the export.** A line like `1 Erika Musterfrau` is a well-formed card line, and only a card catalogue tells it apart from a card. The leak scan alone finds a full name, but not a surname or a first name on its own, a nickname under four characters, or a phone number or address. So if the source has no card data (the runbook imports with `CARD_SYNC=off`) and any kept decklist has a card line, `decklists card-only` fails with `NOT checked: no card data, sync cards and export again`. Reading the lists by hand doesn't replace the check. Sync card data into the source and export again.
- **With card data, a typo or an unreleased card fails the export.** That is on purpose (fail closed). Correct the source list, or sync newer card data, then run the export again. Don't relax the check.
- **The leak scan only knows values the source holds in a structured column.** A name that appears only in free text (a reference to a person who has no player row) can't be a leak term.
- **Season names that fit the pattern pass as they are.** `Saison 3` is fine. The pattern doesn't allow free words, so a dedication or a sponsor is replaced.
- **Errors that stop the export are printed as they are.** Errors from SQLite and the store name tables and columns. A scan error from a malformed source value (text in a number column) can quote that value. Such an error stops the export before anything is kept, but the message reaches the terminal. Don't paste the output of a failed run anywhere outside the machine without reading it first.
- **Pseudonymous, not anonymous.** Results, dates, card choices and the order of teams can be matched to the public original site. That's why the export may go only to a staging stack behind SSO.
- **New free-text columns** need a rule in `policy.go`, enforced by `TestPolicyCoversTheSchema`. The policy can't tell whether a column it keeps (`keep`) later starts holding free text. Review the `keep` rules whenever a column changes meaning.

## Manual review before an export leaves the machine

1. The report ends with `PASSED`. Every check is `ok`, including `decklists card-only` and `public API parity`, and there's no `FAIL leaks`.
2. If `decklists card-only` fails with `NOT checked: no card data`, the export must not leave the machine. Sync card data into the source and export again, so the check runs.
3. Read the season names and warning category names once:

   ```sh
   sqlite3 ~/inkwell-staging-export-…/inkwell.db "SELECT name FROM seasons; SELECT name FROM warning_categories"
   ```

4. Start the export locally (step 4 of the runbook) and click through a team page, a player page, a match page and a deck page.
5. Never paste a report, a log or an error of a failed run into Git, an issue, a chat or CI. The report of a passed run is safe to share: it holds counts and places, never values.

## 19 December 2026 rehearsal

The 18 December archive imported with 23 candidate aliases in a disposable database. Verification returned 366 checks, zero failures and 106 expected differences. With no catalogue, the leak scan flagged possible names and aliases. A second rehearsal with 3,519 public cards across 27 sets checked 11,900 deck lines against 2,741 card names. The export still failed, including six reported unknown-card lines. Neither run authorizes a transfer. All temporary data was removed.

Before retrying, classify unknown lines locally against verified card data. Keep raw text out of reports. Never whitelist an unknown string solely to pass the check. Repeat every privacy and parity check before considering staging.
