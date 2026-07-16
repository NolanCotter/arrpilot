# Architecture

ArrPilot separates user interaction from operations that alter a host. `cmd/arrpilot` parses commands and owns process exit codes. `internal/tui` edits a typed installation configuration; `internal/config` validates and persists it atomically. The TUI never invokes Docker or service APIs directly.

`internal/discovery` gathers local platform, Docker, port, and path facts. `internal/deploy` turns a validated configuration into deterministic Compose assets and applies them through Compose v2. `internal/integrations` contains small API adapters behind a shared interface. All HTTP calls receive caller context and fixed timeouts. `internal/validation` runs an end-to-end report only after deployment/configuration operations have succeeded.

## Configuration ownership

`arrpilot.yaml` is the source of intent. Generated Compose assets are owned by ArrPilot and carry labels. User media and download paths are never removed. Existing containers are only inspected in Phase 1; importing and mutating them is deferred until Phase 3.

## Paths

Compatible services mount one host data root at `/data`. This prevents remote-path-mapping drift and permits hardlinks when the host filesystem supports them. Validation rejects overlapping library/download roots and checks paths before changes.

## Secrets

Secrets are accepted through environment variables or protected local state, never written into generated Compose files or structured logs. The redactor is centralized. Phase 1 discovers Arr API keys from mounted configuration only after service health succeeds. Exportable encrypted secret backups and OS keyring support are Phase 3 work.

## Transactions and rollback

Before a deployment, ArrPilot writes a JSON transaction journal that records generated paths, Compose project name, and image intent. If a deploy or configuration stage fails, it stops subsequent stages and offers rollback. Phase 1 rollback removes only ArrPilot-labeled/generated Compose resources and leaves data paths untouched.

## TUI state

The Bubble Tea model holds a copy of configuration and an active field. It emits a validated configuration file, then delegates planning/installing to the command layer. This keeps it testable and safe for non-interactive usage.
