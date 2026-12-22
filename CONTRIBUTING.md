# Contributing

Issues and pull requests are welcome, in German or English. For anything larger than a fix, open an issue first.

1. Branch off `staging` and open the pull request against `staging`, not `main`. Without write access, fork the repository first, with all its branches. The maintainer merges it, because `staging` deploys to their own server; `main` only takes promotions from `staging`.
2. Run the checks: `go vet ./... && go test ./...`, and in `web/`: `npm run lint && npm test && npm run build`. CI also runs the browser tests; locally that is `npx playwright install chromium` once, then `npm run e2e`.
3. The interface is German, and every string lives in `web/src/i18n/de.ts` and its parts. Code, comments and commits are English.
4. A new table or column needs a new migration (never edit an existing one) and a decision in `internal/sanitize/policy.go`.
5. Storing something new about a person, or loading something from another host, also changes `internal/legal/datenschutz.md`.

Contributions are under the repository's license, the [GNU AGPL, version 3](LICENSE).

Coding agents are welcome. Their instructions are in [AGENTS.md](AGENTS.md), which most of them read by themselves; point yours there if it doesn't. You answer for what you submit, so read it first.

Never put real players' data in tests, fixtures, issues or screenshots. `testdata/` is made up.

How to run the site with demo data and how the code is organised is in the [README](README.md), the design in [docs/DESIGN.md](docs/DESIGN.md).
