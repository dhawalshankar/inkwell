# Going public

Two separate switches: the **site** loses the login in front of it, and the **repository** moves to GitHub. Neither needs the other. Status: 22 December 2026.

## Decisions

| Question | Why it matters | Suggestion |
|---|---|---|
| Who runs the site: a private person or an association? | Name and postal address go into the imprint, and that person or association is the controller under the GDPR. Everything below waits for it. | Settle it with the council before anything else. |
| Which license? | Without one, nobody may use or change the code. | AGPL-3.0 if hosted copies should stay open, MIT if anything goes. |
| With or without the git history? | The old commits hold no secrets (gitleaks over `main` and `staging`), but they do hold email addresses of the authors and earlier versions of internal planning notes. They can't be taken back later. | Without: one first commit. Gitea keeps the full history. |
| Are the planning documents public? | `docs/ligakonzept-2027.md` is the league's document, and `docs/season-4.md` lists proposals the council hasn't decided. | Ask the council, or move both out of the repository first. |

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

1. [ ] `.doco-cd.yml`: `SSO: "true"` for staging, merged and checked **before** the repository is public. The demo admin's password is in `testdata/demo/003_admin.sql`, and an admin can point the server at any mail host or webhook.
2. [ ] Add `LICENSE`. Check the card data in `testdata/lorcast`: it is third-party text the license can't cover.
3. [ ] Create the empty GitHub repository, private at first.
4. [ ] Push from a **fresh clone**. A working copy can hold local-only refs (editor checkpoints, stashes, old branches), and `git push --mirror` would publish them all.

   ```bash
   git clone git-claude:apps/inkwell.git inkwell-public && cd inkwell-public
   git switch --orphan public && git checkout origin/main -- . && git commit -m "Inkwell"
   docker run --rm --network none -v "$PWD:/repo:ro" ghcr.io/gitleaks/gitleaks:v8.30.1 dir /repo --redact
   git push git@github.com:<owner>/inkwell.git public:main public:staging
   ```

   To keep the history instead, push `origin/main:refs/heads/main` and `origin/staging:refs/heads/staging`.
5. [ ] On GitHub: protect `main` and `staging` (pull request and green CI required), turn on secret scanning with push protection and private vulnerability reporting, and require approval for workflow runs of outside contributors.
6. [ ] Check that `.github/workflows/ci.yml` is green, then delete `.gitea/`.
7. [ ] Renovate: install the GitHub app, or point the existing bot at the new repository.
8. [ ] **Switch the deploy.** Add a GitHub webhook for push events to the same doco-cd endpoint and secret as Gitea's, and remove Gitea's in the same step so that only one repository deploys. The project names stay, so the data and containers stay too. doco-cd's docs don't say how it treats a stack whose repository changes: do it with staging first. If GitHub can't reach the endpoint, doco-cd can poll instead (`POLL_CONFIG`).
9. [ ] Make the Gitea repository read-only, and the GitHub one public.

Anyone who can merge to `main` deploys to production, on GitHub as on Gitea today.
