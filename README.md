# ArrPilot

ArrPilot is a terminal-first installer and manager for a self-hosted media-management stack. The Phase 1 release deploys and connects Sonarr, Radarr, Prowlarr, and qBittorrent using Docker Compose, consistent `/data` paths, API validation, and a rollback-safe transaction journal.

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

## Phase 1 services

Sonarr, Radarr, Prowlarr, and qBittorrent are supported. ArrPilot generates `compose.yaml`, `.env`, `.env.example`, and `README.generated.md` beneath the configured installation root. API keys are discovered from service configuration files after startup and are stored in a local encrypted-at-rest secret store (or the OS keyring in a later release).

Read [architecture.md](docs/architecture.md) for boundaries and safety guarantees, and [TODO.md](TODO.md) for the delivery roadmap.

## Commands

`init`, `plan`, `install`, `status`, `doctor`, `repair`, `configure`, `services`, `logs`, `backup`, `restore`, `update`, `rollback`, `export`, `uninstall`, and `version` are available. Commands which are not yet fully implemented fail explicitly rather than pretending to succeed.
