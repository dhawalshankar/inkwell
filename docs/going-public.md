# Going public

Two separate switches: the **site** loses the login in front of it, and the **repository** moves to GitHub. Neither needs the other. Status: 22 December 2026.

## Decisions

| Question | Answer |
|---|---|
| Who runs the site? | A private person for now, the repository's owner (2026-12-22). Their name and a postal address where they can be served go into the imprint, a PO box isn't enough, and they are the controller under the GDPR. If an association takes over, both legal pages change and the players are told. |
| Is `docs/season-4.md` public? | Yes (2026-12-22). It lists proposals the council hasn't decided, and says so. |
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
8. [ ] Give production its own server and its block in `.doco-cd.yml` ([deployment.md](deployment.md)), first with `SSO: "true"`. Setting it to `"false"` is the go-live.
9. [ ] Look at the site from a private window: both links are in the footer, and there are no cookies.

Later changes to integrations or retention periods mean updating the published policy by hand.

## The repository

It lives at [teamliga/inkwell](https://github.com/teamliga/inkwell) since 22 December 2026, in an organization on GitHub's free plan. The organization can later get a second owner or pass to an association without moving the repository. The history was rewritten for the move, so clones of the old Gitea repository don't fit it.

How it is set up:

- **`main` and `staging`** take pull requests with green CI only, from everyone, owners included: no direct pushes, no force pushes, no deletion (ruleset "Protected branches").
- **`staging`** can only be merged into by an organization owner, because it deploys to the maintainer's machine (ruleset "Staging: owners only"). Contributors open pull requests against it.
- **Nothing deploys from `main`** ([deployment.md](deployment.md)).
- No approvals are required while there is one maintainer, since nobody can approve their own pull request.
- Secret scanning with push protection and private vulnerability reporting are on. Workflow runs of outside contributors need an approval.

Still to do:

1. [ ] Organization: name a second owner so that one lost account doesn't lock everyone out. Two-factor login is required since 2026-12-22.
2. [ ] Switch the staging deploy to a Gitea mirror ([deployment.md](deployment.md)): rename the old Gitea repository, remove its webhook and archive it, then create a pull mirror of the GitHub repository under the old name. Set its interval to 0, so that it syncs only by hand. Turn Actions off there, or Gitea runs `.github/workflows` on its own runner. Give the mirror the webhook to doco-cd.
3. [ ] After the first sync, check that doco-cd deployed `staging`: the rewritten history shares no commits with the old one.
4. [ ] Renovate: install the GitHub app for this repository.

A coding agent that uses an owner's login can change these rules. Give it a fine-grained token of its own that has "Pull requests: write" and "Contents: write", but not "Administration".
