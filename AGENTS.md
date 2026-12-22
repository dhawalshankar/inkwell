# Working on Inkwell

For coding agents of any kind, and useful for people too. [README.md](README.md) explains the code, [CONTRIBUTING.md](CONTRIBUTING.md) the rules for changes, [docs/PLAN.md](docs/PLAN.md) what is built and why, [docs/DESIGN.md](docs/DESIGN.md) the design.

## Branches and pull requests

- The code lives at [github.com/teamliga/inkwell](https://github.com/teamliga/inkwell). Start every branch from its `staging` branch, not from `main`, and open the pull request against `staging`.
- `main` only takes promotions: a pull request from `staging`, merged with a merge commit.
- Nobody can push to `main` or `staging` directly, and nothing merges before CI is green. Only organization owners can merge into `staging`. Don't loosen these rules to get something in.
- A pull request that changes only docs skips the slow CI jobs.

## Before you open a pull request

- Run `go vet ./... && go test ./...`, and in `web/`: `npm ci`, then `npm run lint && npm test && npm run build`. They need no accounts or secrets.
- For a visible change, look at it in a browser. `SEED=demo go run .` starts with a made-up league and accounts to log in with (README, Development).
- Browser tests: `npx playwright install chromium` once, then `npm run e2e` in `web/`. CI runs them too.
- Interface text is German and lives in `web/src/i18n/de.ts` and its parts. Code, comments and commits are English.
- Comments are rare: only for a reason the code can't show.
- Never edit a migration or a `testdata/demo/` file that is already merged. Add a new one.

## Deployment

- Merging deploys nothing. The staging site updates when the maintainer syncs a Gitea mirror by hand, and production has no deployment yet ([docs/deployment.md](docs/deployment.md)).
- The mirror is read-only: never push to Gitea, and don't open pull requests there.

## Older references

- The project moved from Gitea on 22 December 2026 with a rewritten history. `gitea-42` in a commit message, and pull request numbers in docs/PLAN.md, mean the old Gitea repository, not a pull request on GitHub.
- Clones from before the move don't fit this history. Clone again instead of merging or pushing their branches.

This repository is public: no real players' data, no secrets and no private addresses in code, commits or pull requests.
