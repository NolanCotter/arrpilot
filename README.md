# ArrPilot

ArrPilot is a terminal-first installer and manager for a self-hosted media-management stack. It deploys and connects a sixteen-service catalog (Sonarr, Radarr, Prowlarr, qBittorrent, Jellyfin, Seerr, Bazarr, Lidarr, SABnzbd, Plex, Emby, Requestrr, Configarr, Gluetun, Caddy, Homarr) using Docker Compose, consistent `/data` paths, API validation, and a rollback-safe transaction journal. The default configuration enables only the core four (Sonarr, Radarr, Prowlarr, qBittorrent).

> ArrPilot is for organizing media you are authorized to access. It does not discover sources, create accounts, or bypass access controls.

## Quick start

```bash
go run ./cmd/arrpilot init --config arrpilot.yaml
go run ./cmd/arrpilot plan --config arrpilot.yaml
go run ./cmd/arrpilot install --config arrpilot.yaml --non-interactive
```

Run `arrpilot` without a command for the interactive configuration editor. Docker is required only for `install`, `status`, and deployment verification.

`install` requires a qBittorrent account supplied without putting it in YAML:

```bash
export ARRPILOT_QBIT_USERNAME=admin
export ARRPILOT_QBIT_PASSWORD='your-strong-password'
arrpilot install --config arrpilot.yaml --non-interactive
```

Use a preconfigured qBittorrent password on the first run. ArrPilot authenticates through qBittorrent's supported cookie-based API, creates category paths, then reads Arr/Prowlarr schemas before writing their integration configuration. It does not scrape a Web UI or use private databases.

## Services

All sixteen catalog services above are supported for deployment. ArrPilot generates `compose.yaml`, `.env`, `.env.example`, and `README.generated.md` beneath the configured installation root. *arr and SABnzbd API keys are discovered from service configuration files after startup. Media-server/request tokens (Jellyfin, Emby, Plex, Bazarr, Seerr) are read from environment variables and are never written to YAML; when a token is unset that optional wiring is skipped with a warning. Requestrr, Configarr, and Homarr are deployed and health-probed but have no automated first-run setup (see limitations in [TODO.md](TODO.md)).

Read [architecture.md](docs/architecture.md) for boundaries and safety guarantees, and [TODO.md](TODO.md) for the delivery roadmap and remaining limitations.

## Commands

`init`, `plan`, `install`, `status`, `doctor`, `repair`, `configure`, `services`, `logs`, `backup`, `restore`, `update`, `rollback`, `export`, `import-encrypted`, `import`, `quality`, `recyclarr`, `configarr`, `support`, `uninstall`, and `version` are available.

- `import --from <root>` builds an `arrpilot.yaml` from an existing installation (Compose file and/or service config directories); it only reads the source.
- `backup [dir]` writes a checksummed config backup; `restore <dir> --force` verifies and restores it (`--dry-run` verifies only).
- `export <file>` writes an AES-256-GCM encrypted backup; the passphrase comes from `ARRPILOT_BACKUP_PASSPHRASE`. `import-encrypted <file>` restores one.
- `quality [preset]` lists or sets a quality preset (`balanced`, `web-1080p`, `remux-2160p`, `uhd-mixed`, `custom`); `recyclarr` runs a Recyclarr sync when enabled in config; `configarr` runs a one-off Configarr sync from `config/configarr/config.yml`.
- `support [file]` writes a redacted diagnostics bundle.
- `uninstall [--purge-config]` stops the project and removes ArrPilot-generated files; user data is never removed.
