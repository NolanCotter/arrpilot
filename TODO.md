# ArrPilot implementation plan

## Phase 1 — functional installer

- [x] Project architecture, CLI/TUI shell, logging, docs, lint/test workflow, and CI.
- [x] Declarative configuration, environment scan, storage/port validation, and deterministic Compose generation.
- [x] Docker Compose deploy plan, transaction journal, secure redaction, service health/API checks, and rollback of generated resources.
- [x] Sonarr, Radarr, Prowlarr, and qBittorrent adapters with connection/configuration paths and mocked tests.
- [ ] Validate against live Docker containers for each supported image/version before a tagged release. Harness ready (`scripts/e2e-docker.sh`); live-validated 2026-12-12: caddy (`caddy:latest`) and sonarr (`lscr.io/linuxserver/sonarr:latest`) — install verification and HTTP reachability pass. Remaining 14 catalog services need the same live pass before a tagged release.

## Phase 2 — media experience

- [x] Jellyfin, Seerr, Bazarr, quality wizard, Recyclarr, and request/library connections.
  Quality presets (`arrpilot quality`) render a Recyclarr configuration;
  `arrpilot recyclarr` runs the sync. Media-server/request tokens are read
  from environment variables; missing tokens skip that wiring with a warning.

## Phase 3 — reliability

- [x] Import existing services, application-config backups, encrypted export, full repair, updates, and support bundles.
  `arrpilot import --from <root>`, `backup`/`restore`, `export`/`import-encrypted`
  (AES-256-GCM, passphrase in `ARRPILOT_BACKUP_PASSPHRASE`), `repair`, `update`,
  and `support` are implemented and covered by unit tests with mocked services.

## Phase 4 — extended services

- [x] SABnzbd, Lidarr, Requestrr, Plex, Emby, Configarr, Gluetun, Caddy, and Homarr.
  All sixteen catalog services deploy via generated Compose. SABnzbd is wired
  as a download client and Plex/Emby libraries are created when tokens are set.

## Remaining limitations

- Live-Docker validation is partial: caddy and sonarr are live-validated
  (see Phase 1); the remaining catalog images still need a real deploy
  check via `scripts/e2e-docker.sh` before a tagged release. All other
  integration tests use mocks/httptest servers.
- Requestrr, Configarr, and Homarr are deployed and reachability-probed only;
  ArrPilot does not create accounts or perform their first-run setup flows.
- Gluetun: qBittorrent and SABnzbd both listen on container port 8080 by
  default, so run only one download client through the Gluetun namespace
  unless you change ports. VPN credentials come from the generated `.env`
  (`ARRPILOT_VPN_SERVICE_PROVIDER` placeholder only; Gluetun reads the rest
  from its own configuration).
- Importer understands ArrPilot-style Compose files (list-form
  `environment`/`ports`/`volumes`). Map-form environment and long-syntax
  port/volume entries are not parsed; relative `/data` host paths are kept
  as written.
- Quality presets apply through the generated Recyclarr config, not by
  writing profiles into the *arr APIs directly. The Recyclarr schedule in
  `arrpilot.yaml` is recorded for an external scheduler; there is no daemon.
- Secrets stay out of YAML: qBittorrent credentials and media-server tokens
  come from environment variables, and *arr/SABnzbd API keys are discovered
  from service config files. Service tokens and the backup passphrase fall back to the OS keyring (`secret-tool`, service `arrpilot`) when their env vars are unset; see `internal/secrets`.
- `uninstall` removes only journal-listed generated files (the Compose
  project directory) unless `--purge-config` is given; user data under the
  data paths is never removed.
