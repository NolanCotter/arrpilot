# Architecture

ArrPilot separates user interaction from operations that alter a host. `cmd/arrpilot` parses commands and owns process exit codes. `internal/tui` edits a typed installation configuration; `internal/config` validates and persists it atomically. The TUI never invokes Docker or service APIs directly.

`internal/discovery` gathers local platform, Docker, port, and path facts. `internal/deploy` turns a validated configuration into deterministic Compose assets and applies them through Compose v2. `internal/integrations` contains small API adapters behind a shared interface. All HTTP calls receive caller context and fixed timeouts. `internal/validation` runs an end-to-end report only after deployment/configuration operations have succeeded.

## Configuration ownership

`arrpilot.yaml` is the source of intent. Generated Compose assets are owned by ArrPilot and carry labels. User media and download paths are never removed. `internal/importer` can read an existing installation (its Compose file and service config directories) and produce an equivalent declarative configuration without modifying the source; after import, ArrPilot manages the stack through its own generated Compose project.

## Paths

Compatible services mount one host data root at `/data`. This prevents remote-path-mapping drift and permits hardlinks when the host filesystem supports them. Validation rejects overlapping library/download roots and checks paths before changes.

## Secrets

Secrets are accepted through environment variables or protected local state, never written into generated Compose files or structured logs. The redactor is centralized. Arr API keys are discovered from mounted configuration only after service health succeeds; SABnzbd's key is discovered the same way, and media-server/request tokens come from environment variables. `internal/backup` provides checksummed config backups and AES-256-GCM encrypted export/import. OS keyring integration is not implemented.

## Transactions and rollback

Before a deployment, ArrPilot writes a JSON transaction journal that records generated paths, Compose project name, and image intent. If a deploy or configuration stage fails, it stops subsequent stages and offers rollback. Phase 1 rollback removes only ArrPilot-labeled/generated Compose resources and leaves data paths untouched.

## TUI state

The Bubble Tea model holds a copy of configuration and an active field. It emits a validated configuration file, then delegates planning/installing to the command layer. This keeps it testable and safe for non-interactive usage.
