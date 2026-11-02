# inkwell



Live at https://inkwell.siebert.ai. Every merge to `main` is deployed automatically by doco-cd.

## Conventions

- **`.doco-cd.yml`**: `name` is the compose project name on the host. Don't change it after the first deploy, or you'll end up with a second stack.
- **Network**: the web-facing service joins the external network `pangolin-apps` with alias `inkwell`. Don't publish host ports.
- **Pangolin labels** (in `compose.yaml`):
  - Port: set `targets[0].port` to the port the container listens on.
  - Public: delete the `auth.sso-enabled` label, or set it to `false`.
  - Different hostname: change `full-domain`.
- **Hardening**: the service drops all Linux capabilities, can't gain privileges, and is capped at 512 MB RAM and 1 CPU. Images should run as a non-root user. If something needs a capability (e.g. binding a port below 1024), add just that one via `cap_add`. Never use `privileged`, the docker socket, or bind mounts outside `/opt/apps/inkwell/` in an app.
- **Architecture**: the apps VM is arm64. Base images and binaries need arm64 builds.
- **Shared VM**: other services run on the same VM. Pick a repo name that doesn't clash with an existing compose project there, and keep the hardening and limits so the app can't starve them.
- **Data**: bind mounts only, no named volumes. Keep everything under `/opt/apps/inkwell/` on the VM, with absolute paths. Relative paths like `./data` resolve inside doco-cd's container and end up in the wrong place. Uncomment the volume, `depends_on`, and `init-data` blocks in `compose.yaml` together. `init-data` makes the directory writable for the app's non-root user.
- **Secrets**: never commit them. Sebastian puts them on the VM as `/opt/doco-cd/secrets/inkwell.env` (mode 600), and the service loads them with `env_file: /opt/doco-cd/secrets/inkwell.env`. SOPS-encrypted files (doco-cd supports age) are the alternative if secrets should live in the repo.
- **Extra services** (db, worker): put them in the same compose file. Only the web service needs the `pangolin-apps` network.
