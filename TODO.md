# ArrPilot implementation plan

## Phase 1 — functional installer

- [x] Project architecture, CLI/TUI shell, logging, docs, lint/test workflow, and CI.
- [x] Declarative configuration, environment scan, storage/port validation, and deterministic Compose generation.
- [x] Docker Compose deploy plan, transaction journal, secure redaction, service health/API checks, and rollback of generated resources.
- [x] Sonarr, Radarr, Prowlarr, and qBittorrent adapters with connection/configuration paths and mocked tests.
- [ ] Validate against live Docker containers for each supported image/version before a tagged release. Harness: `scripts/e2e-docker.sh <service> <image> <port> [path]` (add `MODE=job` for one-shot tools jobs). Live-validated 2026-12-12 (install verification + HTTP/TCP reachability unless noted): caddy (`caddy:latest`, HTTP 200), sonarr (`lscr.io/linuxserver/sonarr:latest`), radarr, prowlarr, qbittorrent (after Host-header/PBKDF2 preseed fixes), jellyfin, seerr, bazarr, lidarr, sabnzbd (after JSON version fix), plex, emby, requestrr (`lscr.io/linuxserver/requestrr:latest`, HTTP 200), configarr (`ghcr.io/raydak-labs/configarr:latest`, one-shot job `compose run --rm` exited 0), homarr (`ghcr.io/homarr-labs/homarr:latest`, HTTP 307 on `/`, healthy under `up --wait`).
  Gluetun (`qmcgaw/gluetun:latest`) is live-tested as far as credentials allow: the generated Compose validates (`docker compose config --quiet`), the container starts with `cap_add: NET_ADMIN` + `/dev/net/tun` and enables its firewall, then exits 1 with `ERROR VPN settings: OpenVPN settings: custom configuration file: filepath is missing` because no `VPN_SERVICE_PROVIDER`/VPN credentials are supplied. That is a user-secret blocker, not a generation bug.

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
- Requestrr and Homarr are deployed and reachability-probed only; ArrPilot
  does not create accounts or perform their first-run setup flows. Homarr v1
  requires `SECRET_ENCRYPTION_KEY`: ArrPilot generates one 64-hex key per
  installation into `compose/.env` and reuses it on redeploy (losing it makes
  the Homarr SQLite database under `config/homarr` unreadable). Set
  `ARRPILOT_HOMARR_SECRET_ENCRYPTION_KEY` to pin your own value.
- Configarr is a one-shot sync job, not a web service: it has no HTTP
  listener, so it is rendered in the `tools` Compose profile (`restart: no`,
  config at `/app/config`, no published ports) and started explicitly with
  `arrpilot configarr` (`docker compose run --rm configarr`). `arrpilot
  install` writes a starter `config/configarr/config.yml` with every instance
  disabled; add URLs/API keys there before the first sync. `compose up` only
  starts the long-running services, so a configarr-only install performs no
  `up`.
- Gluetun: qBittorrent and SABnzbd both listen on container port 8080 by
  default, so run only one download client through the Gluetun namespace
  unless you change ports. VPN credentials come from the generated `.env`
  (`ARRPILOT_VPN_SERVICE_PROVIDER` placeholder only; Gluetun reads the rest
  from its own configuration). Without a real provider/custom config the
  container starts, enables its firewall (proving `cap_add: NET_ADMIN` and
  `/dev/net/tun` work) and then exits 1 with `ERROR VPN settings: OpenVPN
  settings: custom configuration file: filepath is missing`, so `install`
  reports it unhealthy — supply VPN credentials before enabling Gluetun in a
  live install.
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
