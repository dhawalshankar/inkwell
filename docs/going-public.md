# Going public

Two separate switches: the **site** loses the login in front of it, and the **repository** moves to GitHub. Neither needs the other. Status: 22 December 2026.

## Decisions

| Question | Answer |
|---|---|
| Who runs the site? | A private person for now, the repository's owner (2026-12-22). Their name and a postal address where they can be served go into the imprint, a PO box isn't enough, and they are the controller under the GDPR. If an association takes over, both legal pages change and the players are told. |
| Is `docs/season-4.md` public? | **Open.** It lists proposals the council hasn't decided, and says so. Published history keeps it even if the file is deleted later. |
| License | AGPL-3.0 (2026-12-22). |
| Git history | Published, with the authors rewritten to the owner's GitHub account. The models stay as co-authors (2026-12-22). |
| `docs/ligakonzept-2027.md` | Not secret, stays (2026-12-22). |

## The site

1. [ ] Contract with the host for processing personal data (Art. 28 GDPR), and with the mail provider.
2. [ ] Find out what Pangolin logs and for how long. The app itself writes no access log.
3. [ ] In `/admin/integrationen`, set up mail (and Discord, if used). Do this before the next step: the draft covers what is set up.
4. [ ] In `/admin/seiten`, open Impressum and Datenschutz, insert the draft and fill in every `[[placeholder]]`. Have a lawyer or a data protection officer read both. They are drafts, not legal advice.
5. [ ] Write the record of processing activities (Art. 30); the privacy policy's sections are a good outline.
6. [ ] Tell the players: their names and results come from the old site (Art. 14 GDPR). A message through the managers with a link to the policy does it.
7. [ ] Final import, backups copied off the VM, one test restore (`docs/PLAN.md`, Go-live).
8. [ ] `.doco-cd.yml`: `SSO: "false"` for production. **Merging that to `main` is the go-live.**
9. [ ] Look at the site from a private window: both links are in the footer, and there are no cookies.

Later changes to integrations or retention periods mean updating the published policy by hand.

## The repository

It belongs to a GitHub organization on the free plan, owned by a personal account. The organization can later get a second owner or pass to an association without moving the repository.

1. [ ] `.doco-cd.yml`: `SSO: "true"` for staging, merged and checked **before** the repository is public. The demo admin's password is in `testdata/demo/003_admin.sql`, and an admin can point the server at any mail host or webhook.
2. [ ] Personal account: two-factor login; under Settings → Emails, keep the address private and block pushes that expose it. The noreply address there is the one for the commits.
3. [ ] Organization: require two-factor login, base permission "Read", and name a second owner so that one lost account doesn't lock everyone out.
4. [ ] Merge or close the open pull requests on Gitea, and stop merging there until step 9 is done: the rewrite gives every commit a new hash.
5. [ ] Create the empty repository, private. Rewrite the history with the script kept outside this repository (it lists the old addresses). It works on its own fresh clone, because a working copy can hold local-only refs that a mirror push would publish. Check the result, then push the two branches:

   ```bash
   docker run --rm --network none -v "$PWD:/repo:ro" ghcr.io/gitleaks/gitleaks:v8.30.1 git /repo --redact
   git push git@github.com:<org>/inkwell.git main staging
   ```
6. [ ] Check that `.github/workflows/ci.yml` is green, then delete `.gitea/`.
7. [ ] Make the repository public and set it up right away; on the free plan, branch rules only work on public repositories. A ruleset for `main` and `staging`: pull request and green CI required, no force pushes, no bypass. Leave the required approvals at 0 while there is one maintainer, since nobody can approve their own pull request. Turn on secret scanning with push protection and private vulnerability reporting, and require approval for workflow runs of outside contributors.
8. [ ] Renovate: install the GitHub app for this repository, or point the existing bot at it.
9. [ ] **Switch the deploy.** Add a GitHub webhook for push events to the same doco-cd endpoint and secret as Gitea's, and remove Gitea's in the same step so that only one repository deploys. The project names stay, so the data and containers stay too. doco-cd's docs don't say how it treats a stack whose repository changes: do it with staging first. If GitHub can't reach the endpoint, doco-cd can poll instead (`POLL_CONFIG`).
10. [ ] Make the Gitea repository read-only, and clone from GitHub again everywhere: old clones have the old history.
11. [ ] Link the source code in the site's footer. The AGPL asks everyone who runs a modified copy to offer its users the source.

Coding agents push with a deploy key for this repository and open pull requests with a fine-grained token that has "Pull requests: write" and "Contents: read". Merging needs "Contents: write", so they can't merge.

Anyone who can merge to `main` deploys to production, on GitHub as on Gitea today.
