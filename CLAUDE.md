# Working on Inkwell

The code lives at [github.com/teamliga/inkwell](https://github.com/teamliga/inkwell) (remote `origin`). [README.md](README.md) explains the code, [CONTRIBUTING.md](CONTRIBUTING.md) the rules for changes, [docs/PLAN.md](docs/PLAN.md) what is built and planned, [docs/DESIGN.md](docs/DESIGN.md) the design.

## Branches and pull requests

- Start every branch from `origin/staging`, not from the default branch `main`, and open the pull request against `staging`.
- `main` only takes promotions: a pull request from `staging`, merged with a merge commit.
- Nobody can push to `main` or `staging` directly, and nothing merges before CI is green. Only organization owners can merge into `staging`. Don't loosen these rules to get something in.
- A pull request that changes only docs skips the slow CI jobs.

## Deployment

- Merging deploys nothing. The staging site updates when the maintainer syncs a Gitea mirror by hand, and production has no deployment yet ([docs/deployment.md](docs/deployment.md)).
- The mirror is read-only: never push to Gitea, and don't open pull requests there.

## Older references

- The project moved from Gitea on 22 December 2026 with a rewritten history. `gitea-42` in a commit message, and pull request numbers in docs/PLAN.md, mean the old Gitea repository, not a pull request on GitHub.
- Clones from before the move don't fit this history. Clone again instead of merging or pushing their branches.

This repository is public: no real players' data, no secrets and no private addresses in code, commits or pull requests.
