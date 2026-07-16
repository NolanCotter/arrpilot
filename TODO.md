# ArrPilot implementation plan

## Phase 1 — functional installer

- [x] Project architecture, CLI/TUI shell, logging, docs, lint/test workflow, and CI.
- [x] Declarative configuration, environment scan, storage/port validation, and deterministic Compose generation.
- [x] Docker Compose deploy plan, transaction journal, secure redaction, service health/API checks, and rollback of generated resources.
- [x] Sonarr, Radarr, Prowlarr, and qBittorrent adapters with connection/configuration paths and mocked tests.
- [ ] Validate against live Docker containers for each supported image/version before a tagged release.

## Phase 2 — media experience

- [ ] Jellyfin, Seerr, Bazarr, quality wizard, Recyclarr, and request/library connections.

## Phase 3 — reliability

- [ ] Import existing services, application-config backups, encrypted export, full repair, updates, and support bundles.

## Phase 4 — extended services

- [ ] SABnzbd, Lidarr, Requestrr, Plex, Emby, Configarr, Gluetun, Caddy, and Homarr.
